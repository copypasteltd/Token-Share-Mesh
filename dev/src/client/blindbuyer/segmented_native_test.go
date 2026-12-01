//go:build p11_sodium && cgo && (windows || linux)

package blindbuyer

// SOURCE_ONLY / NOT_EXECUTED: native original secretstream + AES local cache
// + three real protocol encoders/consumers, with a synthetic platform/source.
import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"p11.local/compute/client/protocol/textoutput"
	"p11.local/compute/client/segmentedcache"
	"p11.local/compute/client/supervisor"
	relay "p11.local/compute/gateway/core"
	"p11.local/compute/internal/testsupport"
)

type segmentFixtureFiles struct{ testCipherFiles }

func (f segmentFixtureFiles) Create(name string) (segmentedcache.File, error) {
	return f.testCipherFiles.Create(name)
}
func (f segmentFixtureFiles) Open(name string) (segmentedcache.File, error) {
	return f.testCipherFiles.Open(name)
}

type segmentFixtureJournal struct {
	memoryJournal
	commits   int
	failReady bool
}

func (j *segmentFixtureJournal) Commit(raw []byte) error {
	j.commits++
	if j.failReady && j.commits == 3 {
		return errors.New("constructed unknown cache READY")
	}
	return j.memoryJournal.Commit(raw)
}
func attachSegmentFixture(t *testing.T, s *Store) (*segmentedcache.Store, *segmentFixtureJournal) {
	t.Helper()
	j := &segmentFixtureJournal{}
	policy := segmentedcache.Policy{Profile: segmentedcache.Profile, Bytes: "8388608", Objects: 4}
	cache, e := segmentedcache.OpenOwned(j, segmentFixtureFiles{testCipherFiles{t.TempDir()}}, bytes.Repeat([]byte{23}, 32), strings.Repeat("5", 64), &policy)
	if e != nil {
		t.Fatal(e)
	}
	s.segments = cache
	t.Cleanup(cache.Close)
	return cache, j
}

type segmentNativeText struct {
	d    supervisor.BlindTextDescriptor
	read bool
}

func (s *segmentNativeText) Descriptor() supervisor.BlindTextDescriptor { return s.d }
func (s *segmentNativeText) Started(context.Context) (supervisor.TextStart, error) {
	return supervisor.TextStart{InputTokens: 3}, nil
}
func (s *segmentNativeText) Read(context.Context) ([]byte, error) {
	if s.read {
		return nil, io.EOF
	}
	s.read = true
	return []byte("private fixed fixture"), nil
}
func (s *segmentNativeText) Result(context.Context) (supervisor.TextResult, error) {
	return supervisor.TextResult{InputTokens: 3, OutputTokens: 2, Reason: "eog", StopIndex: supervisor.NoStopIndex}, nil
}
func (s *segmentNativeText) StopSequence(context.Context, uint32) ([]byte, error) { return nil, io.EOF }
func (s *segmentNativeText) Close(context.Context) error                          { return nil }
func segmentProtocolFixture(t *testing.T, f testsupport.BlindAdmissionFixture) []byte {
	t.Helper()
	m := f.Manifest
	source := &segmentNativeText{d: supervisor.BlindTextDescriptor{Work: supervisor.Work{RequestID: f.Lease.ID, Resource: m.Resource, Environment: m.Environment, LocalGeneration: "1"}, Manifest: m, Spec: supervisor.BlindTextSpec{Protocol: relay.Profile(m.Protocol), Model: m.PublicModel, Stream: true, MaxOutputTokens: 8}, ResultID: m.Call, CreatedUnix: time.Now().Unix()}}
	var out fixtureOutput
	if _, e := textoutput.RenderBlind(context.Background(), &out, source, textoutput.DefaultLimits()); e != nil {
		t.Fatal(e)
	}
	return bytes.Clone(out.Bytes())
}
func segmentStreamRequest(p relay.Profile) []byte {
	switch p {
	case relay.ChatText:
		return []byte(`{"model":"public_model","messages":[{"role":"user","content":"private-marker"}],"max_tokens":8,"stream":true}`)
	case relay.ResponsesText:
		return []byte(`{"model":"public_model","input":"private-marker","max_output_tokens":8,"stream":true,"store":false}`)
	case relay.MessagesText:
		return []byte(`{"model":"public_model","messages":[{"role":"user","content":"private-marker"}],"max_tokens":8,"stream":true}`)
	}
	return nil
}
func TestBuyerNativeSegmentReplayDoesNotOpenOriginalCipherOrCreateAnotherReceipt(t *testing.T) {
	s, j, token, remote := fixtureBuyer(t)
	cache, _ := attachSegmentFixture(t, s)
	remote.unknownOnce = false
	var first fixtureOutput
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &first); e != nil {
		t.Fatal(e)
	}
	snap, _ := cache.Snapshot()
	if len(snap.Objects) != 1 || snap.Objects[0].State != "READY" {
		t.Fatal("SDK success before cache READY")
	}
	s.cipher.Close()
	var replay fixtureOutput
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &replay); e != nil || !bytes.Equal(replay.Bytes(), first.Bytes()) {
		t.Fatal("READY retry reread original cipher", e)
	}
	if remote.prepares != 1 || remote.issues != 1 || remote.posts != 1 {
		t.Fatal("local replay altered original inference or read receipt")
	}
	meta, _ := j.Read()
	if bytes.Contains(meta, []byte("private fixed fixture")) {
		t.Fatal("plaintext persisted in buyer journal")
	}
}
func TestBuyerNativeThreeSSETailsWaitForDurableSegmentCacheThenReplayExactly(t *testing.T) {
	for _, p := range []relay.Profile{relay.ChatText, relay.ResponsesText, relay.MessagesText} {
		t.Run(string(p), func(t *testing.T) {
			s, _, token, remote := fixtureBuyerProfile(t, p)
			cache, j := attachSegmentFixture(t, s)
			remote.unknownOnce = false
			remote.stream = true
			body := segmentStreamRequest(p)
			sink := &segmentBarrierSink{t: t, cache: cache, journal: j}
			if e := s.Invoke(context.Background(), token, p, "original-key", body, remote, sink); e != nil || sink.tailWrites != 1 || sink.prefixWrites == 0 {
				t.Fatal("prefix/tail barrier missing", e)
			}
			s.cipher.Close()
			var replay fixtureOutput
			if e := s.Invoke(context.Background(), token, p, "original-key", body, remote, &replay); e != nil || !bytes.Equal(replay.Bytes(), sink.Bytes()) {
				t.Fatal("SSE retry changed bytes", e)
			}
			if remote.issues != 1 || remote.posts != 1 {
				t.Fatal("SSE replay changed execution/receipt")
			}
		})
	}
}

type segmentBarrierSink struct {
	fixtureOutput
	t                        *testing.T
	cache                    *segmentedcache.Store
	journal                  *segmentFixtureJournal
	prefixWrites, tailWrites int
}

func (s *segmentBarrierSink) Write(ctx context.Context, raw []byte) error {
	tail := bytes.Contains(raw, []byte("[DONE]")) || bytes.Contains(raw, []byte("event: message_stop")) || bytes.Contains(raw, []byte("event: response.completed"))
	snapshot, e := s.cache.Snapshot()
	if e != nil {
		return e
	}
	if tail {
		if len(snapshot.Objects) != 1 || snapshot.Objects[0].State != "READY" || s.journal.commits != 3 {
			s.t.Fatal("successful SDK tail preceded durable cache READY")
		}
		s.tailWrites++
	} else {
		s.prefixWrites++
	}
	return s.fixtureOutput.Write(ctx, raw)
}
func TestBuyerNativeUnknownSegmentREADYNeverReleasesJSONOrSSESuccessfulTail(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(map[bool]string{false: "json", true: "sse"}[stream], func(t *testing.T) {
			s, _, token, remote := fixtureBuyer(t)
			_, j := attachSegmentFixture(t, s)
			j.failReady = true
			remote.unknownOnce = false
			remote.stream = stream
			body := requestBody()
			if stream {
				body = segmentStreamRequest(relay.ChatText)
			}
			var out fixtureOutput
			if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", body, remote, &out); e == nil {
				t.Fatal("unknown cache commit reported success")
			}
			if (!stream && out.Len() != 0) || strings.Contains(out.String(), "[DONE]") {
				t.Fatal("successful JSON/SSE tail escaped unknown commit")
			}
			before := out.Len()
			if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", body, remote, &out); e == nil || out.Len() != before || remote.issues != 1 || remote.posts != 1 {
				t.Fatal("poisoned cache silently downgraded/reexecuted")
			}
		})
	}
}
func TestBuyerNativeSegmentReplayStillRequiresCurrentPeerAndOriginalRemoteReceipt(t *testing.T) {
	for _, kind := range []string{"revoked_peer", "changed_receipt", "missing_receipt"} {
		t.Run(kind, func(t *testing.T) {
			s, _, token, remote := fixtureBuyer(t)
			attachSegmentFixture(t, s)
			remote.unknownOnce = false
			var out fixtureOutput
			if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &out); e != nil {
				t.Fatal(e)
			}
			switch kind {
			case "revoked_peer":
				if e := s.keys.RevokePeer(remote.input.Seller.Hash()); e != nil {
					t.Fatal(e)
				}
			case "changed_receipt":
				changed := *remote.view.Receipt
				changed.ID = "different_original_receipt"
				remote.view.Receipt = &changed
			case "missing_receipt":
				remote.view.Receipt = nil
			}
			out.Reset()
			if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &out); e == nil || out.Len() != 0 {
				t.Fatal("cached bytes bypassed current original authority")
			}
		})
	}
}
func TestBuyerNativeExplicitLocalRetirementRebuildsOnlySameOriginalOutput(t *testing.T) {
	s, _, token, remote := fixtureBuyer(t)
	cache, _ := attachSegmentFixture(t, s)
	remote.unknownOnce = false
	var out fixtureOutput
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &out); e != nil {
		t.Fatal(e)
	}
	first := bytes.Clone(out.Bytes())
	snapshot, _ := cache.Snapshot()
	old := snapshot.Objects[0].Handle
	if e := cache.Retire(context.Background(), segmentedcache.RetireRequest{Handle: old, Decision: "RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD"}); e != nil {
		t.Fatal(e)
	}
	out.Reset()
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &out); e != nil || !bytes.Equal(first, out.Bytes()) {
		t.Fatal("same original rebuild failed", e)
	}
	snapshot, _ = cache.Snapshot()
	if len(snapshot.Objects) != 2 || snapshot.Objects[1].Handle.ID == old.ID || snapshot.Objects[1].Handle.Generation != 2 || remote.issues != 1 || remote.posts != 1 {
		t.Fatal("local rebuild reused nonce domain or original business execution")
	}
}
func TestBuyerNativeClosedSegmentCacheFailsWithoutNewExecutionOrPlainFallback(t *testing.T) {
	s, _, token, remote := fixtureBuyer(t)
	cache, _ := attachSegmentFixture(t, s)
	remote.unknownOnce = false
	var out fixtureOutput
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &out); e != nil {
		t.Fatal(e)
	}
	cache.Close()
	out.Reset()
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &out); e == nil || out.Len() != 0 || remote.issues != 1 {
		t.Fatal("closed cache fell back to original decrypt/reexecution")
	}
}

type segmentDisconnectedSink struct{}

func (segmentDisconnectedSink) Write(context.Context, []byte) error { return io.ErrClosedPipe }
func TestBuyerNativeSDKDisconnectAfterREADYKeepsExactLocalReplayAndOriginalReceipt(t *testing.T) {
	s, _, token, remote := fixtureBuyer(t)
	cache, _ := attachSegmentFixture(t, s)
	remote.unknownOnce = false
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, segmentDisconnectedSink{}); e == nil {
		t.Fatal("disconnected SDK reported success")
	}
	snapshot, e := cache.Snapshot()
	if e != nil || len(snapshot.Objects) != 1 || snapshot.Objects[0].State != "READY" {
		t.Fatal("disconnect destroyed original completed cache", e)
	}
	s.cipher.Close()
	var out fixtureOutput
	if e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &out); e != nil || !strings.Contains(out.String(), "private fixed fixture") || remote.issues != 1 || remote.posts != 1 {
		t.Fatal("SDK retry reexecuted/re-signed after local disconnect", e)
	}
}
func TestBuyerSegmentMaintenanceWorkerIsOwnedAndJoinedWithoutStartingListener(t *testing.T) {
	s, _, _, _ := fixtureBuyer(t)
	attachSegmentFixture(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	stop := s.startSegmentMaintenance(ctx)
	cancel()
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("cache maintenance did not join")
	}
}

// Keep the test's file boundary explicit: no HTTP asset URL or alternate root
// can be substituted by the fixture adapter.
var _ segmentedcache.File = (*os.File)(nil)
