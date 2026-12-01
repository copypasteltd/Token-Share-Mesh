package textoutput

import (
	"bytes"
	"context"
	"io"
	"p11.local/compute/client/supervisor"
	relay "p11.local/compute/gateway/core"
	"p11.local/compute/internal/testsupport"
	"strings"
	"testing"
	"time"
)

type blindSource struct {
	d      supervisor.BlindTextDescriptor
	at     int
	closed bool
	failed bool
}

func (s *blindSource) Descriptor() supervisor.BlindTextDescriptor { return s.d }
func (s *blindSource) Started(context.Context) (supervisor.TextStart, error) {
	return supervisor.TextStart{InputTokens: 3}, nil
}
func (s *blindSource) Read(context.Context) ([]byte, error) {
	if s.at > 0 {
		return nil, io.EOF
	}
	s.at++
	return []byte("私有输出"), nil
}
func (s *blindSource) Result(context.Context) (supervisor.TextResult, error) {
	if s.failed {
		return supervisor.TextResult{}, ErrOutput
	}
	return supervisor.TextResult{InputTokens: 3, OutputTokens: 2, Reason: "eog", StopIndex: supervisor.NoStopIndex}, nil
}
func (s *blindSource) StopSequence(context.Context, uint32) ([]byte, error) { return nil, ErrOutput }
func (s *blindSource) Close(context.Context) error                          { s.closed = true; return nil }

type blindSink struct{ bytes.Buffer }

func (s *blindSink) Write(ctx context.Context, b []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	_, err := s.Buffer.Write(b)
	return err
}
func newBlindSource(t *testing.T, protocol relay.Profile, stream bool) *blindSource {
	t.Helper()
	f := testsupport.BlindText(t, string(protocol), time.Now().UTC())
	m := f.Admission.Manifest
	return &blindSource{d: supervisor.BlindTextDescriptor{Work: supervisor.Work{RequestID: f.Admission.Lease.ID, Resource: m.Resource, LocalGeneration: "1", Environment: m.Environment}, Manifest: m, Spec: supervisor.BlindTextSpec{Protocol: protocol, Model: m.PublicModel, Stream: stream, MaxOutputTokens: 8, IncludeUsage: true}, ResultID: m.Call, CreatedUnix: time.Now().Unix()}}
}
func TestBlindTextRendererUsesE2ECapabilityForAllThreeProtocols(t *testing.T) {
	for _, protocol := range []relay.Profile{relay.ChatText, relay.ResponsesText, relay.MessagesText} {
		for _, stream := range []bool{false, true} {
			source := newBlindSource(t, protocol, stream)
			sink := &blindSink{}
			r, err := RenderBlind(context.Background(), sink, source, DefaultLimits())
			if err != nil || !source.closed || r.Terminal != "COMPLETED" || !strings.Contains(sink.String(), "私有输出") {
				t.Fatal(protocol, stream, r, err)
			}
			if source.d.Manifest.Input.Context.Mode != "E2E" || source.d.Manifest.Input.Context.Privacy != "PLATFORM_BLIND" {
				t.Fatal("renderer changed admission mode")
			}
		}
	}
}
func TestBlindTextRendererRejectsDifferentOriginalModelBeforeOutput(t *testing.T) {
	source := newBlindSource(t, relay.ChatText, false)
	source.d.Spec.Model = "other_model"
	sink := &blindSink{}
	if _, err := RenderBlind(context.Background(), sink, source, DefaultLimits()); err == nil || sink.Len() != 0 || !source.closed {
		t.Fatal("unapproved private model rendered")
	}
}
func TestBlindTextRendererFailureHasNoSuccessfulTerminalTail(t *testing.T) {
	source := newBlindSource(t, relay.ChatText, true)
	source.failed = true
	sink := &blindSink{}
	if _, err := RenderBlind(context.Background(), sink, source, DefaultLimits()); err == nil || strings.Contains(sink.String(), "[DONE]") || !source.closed {
		t.Fatal("failed native result emitted success")
	}
}
func TestBlindTextRendererCanceledCallerStillClosesPrivateReader(t *testing.T) {
	source := newBlindSource(t, relay.MessagesText, true)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RenderBlind(ctx, &blindSink{}, source, DefaultLimits()); err == nil || !source.closed {
		t.Fatal("canceled private reader escaped ownership")
	}
}
