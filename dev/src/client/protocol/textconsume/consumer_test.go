package textconsume

// SOURCE_ONLY: protocol fixtures; no native ABI, model, GPU or network run.
import (
	"bytes"
	"context"
	"io"
	"p11.local/compute/client/protocol/cipherstream"
	"p11.local/compute/client/protocol/textoutput"
	"p11.local/compute/client/supervisor"
	relay "p11.local/compute/gateway/core"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/canonicaljson"
	"strings"
	"testing"
	"time"
)

type fixtureSource struct {
	d    supervisor.BlindTextDescriptor
	read bool
}

func (s *fixtureSource) Descriptor() supervisor.BlindTextDescriptor { return s.d }
func (s *fixtureSource) Started(context.Context) (supervisor.TextStart, error) {
	return supervisor.TextStart{InputTokens: 3}, nil
}
func (s *fixtureSource) Read(context.Context) ([]byte, error) {
	if s.read {
		return nil, io.EOF
	}
	s.read = true
	return []byte("私有答案🙂"), nil
}
func (s *fixtureSource) Result(context.Context) (supervisor.TextResult, error) {
	return supervisor.TextResult{InputTokens: 3, OutputTokens: 2, Reason: "eog", StopIndex: supervisor.NoStopIndex}, nil
}
func (s *fixtureSource) StopSequence(context.Context, uint32) ([]byte, error) { return nil, io.EOF }
func (s *fixtureSource) Close(context.Context) error                          { return nil }

type bufferSink struct{ bytes.Buffer }

func (s *bufferSink) Write(ctx context.Context, b []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	_, e := s.Buffer.Write(b)
	return e
}
func encodedFixture(t *testing.T, p relay.Profile, stream, usage bool) (Spec, []byte) {
	t.Helper()
	f := testsupport.BlindText(t, string(p), time.Now().UTC())
	m := f.Admission.Manifest
	s := Spec{Protocol: p, Model: m.PublicModel, Call: m.Call, Stream: stream, IncludeUsage: usage, InputLimit: m.InputLimit, OutputLimit: 8}
	source := &fixtureSource{d: supervisor.BlindTextDescriptor{Work: supervisor.Work{RequestID: f.Admission.Lease.ID, Resource: m.Resource, Environment: m.Environment, LocalGeneration: "1"}, Manifest: m, Spec: supervisor.BlindTextSpec{Protocol: p, Model: m.PublicModel, Stream: stream, IncludeUsage: usage, MaxOutputTokens: 8}, ResultID: m.Call, CreatedUnix: time.Now().Unix()}}
	var sink bufferSink
	if _, e := textoutput.RenderBlind(context.Background(), &sink, source, textoutput.DefaultLimits()); e != nil {
		t.Fatal(e)
	}
	return s, append([]byte(nil), sink.Bytes()...)
}
func headers(t *testing.T, c *Consumer) {
	t.Helper()
	content := "application/json"
	if c.s.Stream {
		content = "text/event-stream"
	}
	raw, _ := canonicaljson.Encode(cipherstream.PrivateHeaders{Profile: "P11_PRIVATE_HEADERS_1", Status: 200, ContentType: content}, 4096)
	if e := c.Record(context.Background(), cipherstream.Record{Type: cipherstream.HeadersRecord, Payload: raw}); e != nil {
		t.Fatal(e)
	}
}
func end(t *testing.T, c *Consumer) {
	t.Helper()
	if e := c.Record(context.Background(), cipherstream.Record{Type: cipherstream.EndRecord, End: &cipherstream.End{Outcome: "SUCCESS"}}); e != nil {
		t.Fatal(e)
	}
}
func TestPrivateConsumerAcceptsAllThreeCompleteNativeJSONAndSSEProfiles(t *testing.T) {
	for _, p := range []relay.Profile{relay.ChatText, relay.ResponsesText, relay.MessagesText} {
		for _, stream := range []bool{false, true} {
			s, raw := encodedFixture(t, p, stream, p == relay.ChatText)
			var sink bufferSink
			c, e := New(s, &sink)
			if e != nil {
				t.Fatal(e)
			}
			headers(t, c)
			for at := 0; at < len(raw); {
				n := min(7, len(raw)-at)
				if e = c.Record(context.Background(), cipherstream.Record{Type: cipherstream.DataRecord, Payload: raw[at : at+n]}); e != nil {
					t.Fatal(p, stream, e)
				}
				at += n
			}
			end(t, c)
			if e = c.Finish(context.Background()); e != nil || !bytes.Equal(raw, sink.Bytes()) {
				t.Fatal(p, stream, "complete original protocol changed", e)
			}
			c.Abort()
		}
	}
}
func TestPrivateConsumerHoldsEverySuccessTailUntilFullCipherFinish(t *testing.T) {
	for _, p := range []relay.Profile{relay.ChatText, relay.ResponsesText, relay.MessagesText} {
		s, raw := encodedFixture(t, p, true, false)
		var sink bufferSink
		c, _ := New(s, &sink)
		headers(t, c)
		if e := c.Record(context.Background(), cipherstream.Record{Type: cipherstream.DataRecord, Payload: raw}); e != nil {
			t.Fatal(e)
		}
		for _, marker := range []string{"[DONE]", "event: message_stop", "event: response.completed"} {
			if strings.Contains(sink.String(), marker) {
				t.Fatal("success tail escaped before AEAD EOF", marker)
			}
		}
		if c.Finish(context.Background()) == nil {
			t.Fatal("missing cipher END accepted")
		}
		c.Abort()
	}
}
func TestPrivateConsumerRejectsTruncatedSSEAndClearsRetainedPrivateTail(t *testing.T) {
	s, raw := encodedFixture(t, relay.ChatText, true, false)
	c, _ := New(s, nil)
	headers(t, c)
	if e := c.Record(context.Background(), cipherstream.Record{Type: cipherstream.DataRecord, Payload: raw[:len(raw)-1]}); e != nil {
		t.Fatal(e)
	}
	end(t, c)
	if c.Finish(context.Background()) == nil {
		t.Fatal("truncated terminal frame accepted")
	}
	c.Abort()
	if len(c.buffer)+len(c.tail) != 0 {
		t.Fatal("private buffers retained")
	}
}
func TestPrivateConsumerRejectsDifferentOriginalModelAndExcessiveUsage(t *testing.T) {
	s, raw := encodedFixture(t, relay.ChatText, false, false)
	for _, changed := range [][]byte{bytes.ReplaceAll(raw, []byte(s.Model), []byte("other_model")), bytes.ReplaceAll(raw, []byte(`"completion_tokens":2`), []byte(`"completion_tokens":999`))} {
		c, _ := New(s, nil)
		headers(t, c)
		if e := c.Record(context.Background(), cipherstream.Record{Type: cipherstream.DataRecord, Payload: changed}); e != nil {
			t.Fatal(e)
		}
		end(t, c)
		if c.Finish(context.Background()) == nil {
			t.Fatal("unapproved model/count accepted")
		}
		c.Abort()
	}
}
func TestPrivateConsumerRejectsResponsesSequenceGapAndRepeatedTextSubstitution(t *testing.T) {
	s, raw := encodedFixture(t, relay.ResponsesText, true, false)
	for _, changed := range [][]byte{bytes.Replace(raw, []byte(`"sequence_number":1`), []byte(`"sequence_number":9`), 1), bytes.Replace(raw, []byte(`"text":"私有答案🙂"`), []byte(`"text":"替换内容"`), 1)} {
		c, _ := New(s, nil)
		headers(t, c)
		e := c.Record(context.Background(), cipherstream.Record{Type: cipherstream.DataRecord, Payload: changed})
		if e == nil {
			end(t, c)
			e = c.Finish(context.Background())
		}
		if e == nil {
			t.Fatal("sequence/text substitution accepted")
		}
		c.Abort()
	}
}
func TestPrivateConsumerRejectsEventsAfterSuccessOrErrorRecords(t *testing.T) {
	s, raw := encodedFixture(t, relay.ChatText, true, false)
	c, _ := New(s, nil)
	headers(t, c)
	extra := append(append([]byte(nil), raw...), []byte("data: [DONE]\n\n")...)
	if c.Record(context.Background(), cipherstream.Record{Type: cipherstream.DataRecord, Payload: extra}) == nil {
		t.Fatal("event after success accepted")
	}
	c.Abort()
	c, _ = New(s, nil)
	headers(t, c)
	if c.Record(context.Background(), cipherstream.Record{Type: cipherstream.ErrorRecord, Payload: []byte("private")}) == nil {
		t.Fatal("error record accepted as success")
	}
	c.Abort()
}
func TestPrivateConsumerRejectsDuplicateFieldsUnknownToolsAndUnpairedUnicode(t *testing.T) {
	s, _ := encodedFixture(t, relay.ChatText, false, false)
	for _, raw := range []string{`{"id":"one","id":"two"}`, `{"choices":[{"tool_calls":[]}]}`, `{"id":"\ud800"}`} {
		c, _ := New(s, nil)
		headers(t, c)
		_ = c.Record(context.Background(), cipherstream.Record{Type: cipherstream.DataRecord, Payload: []byte(raw)})
		end(t, c)
		if c.Finish(context.Background()) == nil {
			t.Fatal("ambiguous/unsupported private response accepted")
		}
		c.Abort()
	}
}
func TestPrivateConsumerCanceledFinishCannotReleaseJSON(t *testing.T) {
	s, raw := encodedFixture(t, relay.MessagesText, false, false)
	var sink bufferSink
	c, _ := New(s, &sink)
	headers(t, c)
	_ = c.Record(context.Background(), cipherstream.Record{Type: cipherstream.DataRecord, Payload: raw})
	end(t, c)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if c.Finish(ctx) == nil || sink.Len() != 0 {
		t.Fatal("canceled full response exported")
	}
	c.Abort()
}
