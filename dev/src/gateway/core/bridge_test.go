package core

// SOURCE_ONLY. Native loopback definitions are not executed in CODE_FIRST.
import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func bridgeProfiles() []Profile {
	return []Profile{ChatToResponsesBuffered, ChatToMessagesBuffered, ResponsesToChatBuffered, ResponsesToMessagesBuffered, MessagesToChatBuffered, MessagesToResponsesBuffered}
}
func bridgeInput(p Profile, stream bool) string {
	raw := requestBody(p.clientProfile(), stream)
	if p.clientProfile() == MessagesText {
		raw = `{"model":"mesh-local-text","messages":[{"role":"user","content":"你好"}],"max_tokens":128,"stream":` + map[bool]string{true: "true", false: "false"}[stream] + `}`
	}
	return raw
}
func bridgeRequest(c *Core, raw string) *http.Request {
	r := httptest.NewRequest("POST", c.binding.Profile.path(), strings.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	if c.binding.Profile.clientProfile() == MessagesText {
		r.Header.Set("x-api-key", "buyer-secret")
		r.Header.Set("anthropic-version", AnthropicVersion)
	} else {
		r.Header.Set("Authorization", "Bearer buyer-secret")
	}
	return r
}
func conversionFixture(t *testing.T, p Profile, handler http.HandlerFunc) (*Core, *atomic.Int32) {
	t.Helper()
	up := httptest.NewServer(handler)
	t.Cleanup(up.Close)
	b := testBinding(p, up.URL)
	b.Endpoint = up.URL + p.backendProfile().path()
	admissions := &atomic.Int32{}
	c, e := New(Config{Domain: PlatformPlain, Binding: b, Authorizer: admitFunc(func(_ context.Context, cred Credential, in Intent) (Grant, error) {
		admissions.Add(1)
		if cred.Value != "buyer-secret" || in.Binding != b || in.MaxOutputTokens != 128 {
			return Grant{}, ErrForbidden
		}
		return testGrant(b), nil
	}), Secrets: secretFunc(func(_ context.Context, seller, ref string) (string, error) {
		if seller != b.SellerID || ref != b.SecretRef {
			return "", ErrForbidden
		}
		return "upstream-secret", nil
	})})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(c.Close)
	return c, admissions
}
func TestBridgedPreflightKeepsOriginalSdkBodyAndRequestDigest(t *testing.T) {
	for _, p := range bridgeProfiles() {
		raw := []byte(bridgeInput(p, true))
		before := append([]byte(nil), raw...)
		model, m, e := Inspect(p, raw)
		if e != nil || model != "mesh-local-text" || !m.Stream || m.MaxOutputTokens != 128 || !bytes.Equal(raw, before) {
			t.Fatal(p, model, m, e)
		}
		native, e := Preflight(p.clientProfile(), model, raw)
		if e != nil || native.Digest != m.Digest {
			t.Fatal("conversion changed original idempotency identity", e)
		}
	}
}
func TestBridgedHttpPinsOriginalSellerGrantEndpointAndBackendCredential(t *testing.T) {
	for _, p := range bridgeProfiles() {
		t.Run(string(p), func(t *testing.T) {
			calls := atomic.Int32{}
			c, admissions := conversionFixture(t, p, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				raw, _ := io.ReadAll(io.LimitReader(r.Body, 256<<10))
				defer clear(raw)
				var m map[string]json.RawMessage
				_ = json.Unmarshal(raw, &m)
				if r.URL.Path != p.backendProfile().path() || string(m["stream"]) != "false" || string(m["model"]) != "\"engine-local-text\"" || r.Header.Get("Cookie") != "" || r.Header.Get("Payment-Proof") != "" {
					t.Error("unbound request or implicit streaming")
					w.WriteHeader(400)
					return
				}
				if p.backendProfile() == MessagesText {
					if r.Header.Get("x-api-key") != "upstream-secret" || r.Header.Get("Authorization") != "" {
						t.Error("buyer credential forwarded")
					}
				} else if r.Header.Get("Authorization") != "Bearer upstream-secret" || r.Header.Get("x-api-key") != "" {
					t.Error("wrong authentication domain")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, jsonResponse(p.backendProfile()))
			})
			w := &capture{header: http.Header{}}
			out := c.Forward(w, bridgeRequest(c, bridgeInput(p, false)))
			if !out.Delivered || !out.TerminalValidated || out.Terminal != "COMPLETED" || out.Usage == nil || out.Usage.InputTokens != 3 || out.Usage.OutputTokens != 2 || calls.Load() != 1 || admissions.Load() != 1 || w.status != 200 || strings.Contains(w.body.String(), "engine-local-text") {
				t.Fatal(out, w.status, w.body.String())
			}
		})
	}
}
func TestConvertedJsonAndSseUseSameRealUsageAndNativeTerminal(t *testing.T) {
	for _, p := range bridgeProfiles() {
		t.Run(string(p), func(t *testing.T) {
			c, _ := conversionFixture(t, p, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, jsonResponse(p.backendProfile()))
			})
			w := &capture{header: http.Header{}}
			out := c.Forward(w, bridgeRequest(c, bridgeInput(p, true)))
			if !out.Delivered || out.Usage == nil || out.Usage.InputTokens != 3 || out.Usage.OutputTokens != 2 || w.header.Get("Content-Type") != "text/event-stream" {
				t.Fatal(p, out, w.status, w.body.String())
			}
			state := streamState{b: nativeBinding(c.binding, false)}
			state.b.BackendModel = state.b.PublicModel
			reader := newEventReader(strings.NewReader(w.body.String()), 64<<10)
			for !state.terminal {
				name, data, e := reader.next()
				if e != nil {
					t.Fatal(e)
				}
				if _, e = state.event(name, data); e != nil {
					t.Fatal("invalid converted native stream", e)
				}
			}
			if state.terminalKind != "COMPLETED" {
				t.Fatal("terminal meaning changed")
			}
		})
	}
}
func TestUnsupportedConversionFieldsNeverReachAdmissionOrBackend(t *testing.T) {
	calls := atomic.Int32{}
	c, admit := conversionFixture(t, ChatToResponsesBuffered, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
	for _, extra := range []string{`,"upstream_url":"http://127.0.0.1/other"}`, `,"tools":[{"type":"function","function":{"name":"shell"}}]}`, `,"stop":["END"]}`} {
		raw := strings.TrimSuffix(bridgeInput(c.binding.Profile, false), "}") + extra
		w := &capture{header: http.Header{}}
		out := c.Forward(w, bridgeRequest(c, raw))
		if out.SubmissionAttempted || w.status != 400 {
			t.Fatal(out, w.status)
		}
	}
	if calls.Load() != 0 || admit.Load() != 0 {
		t.Fatal("preflight rejection reserved or submitted work")
	}
}
func TestMissingOriginalUsageOrMalformedSuccessCannotProduceBridgedSuccess(t *testing.T) {
	for _, body := range []string{`{"id":"chat_1","object":"chat.completion","model":"engine-local-text","choices":[{"index":0,"message":{"role":"assistant","content":"x"},"finish_reason":"stop"}]}`, `{"id":"chat_1","object":"chat.completion","model":"engine-local-text","choices":[],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`} {
		c, _ := conversionFixture(t, ResponsesToChatBuffered, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, body)
		})
		w := &capture{header: http.Header{}}
		out := c.Forward(w, bridgeRequest(c, bridgeInput(c.binding.Profile, true)))
		if out.Delivered || out.TerminalValidated || w.status != 502 || strings.Contains(w.body.String(), "response.completed") {
			t.Fatal("manufactured terminal from incomplete source", out, w.status)
		}
	}
}

type bridgeHeaderCapture struct {
	*capture
	once sync.Once
	sent chan struct{}
}

func (w *bridgeHeaderCapture) WriteHeader(code int) {
	w.once.Do(func() { close(w.sent) })
	w.capture.WriteHeader(code)
}
func TestBufferedProfileDoesNotExposeHeadersBeforeOriginalDocumentCompletes(t *testing.T) {
	prefix := make(chan struct{})
	proceed := make(chan struct{})
	var release sync.Once
	c, _ := conversionFixture(t, MessagesToChatBuffered, func(w http.ResponseWriter, r *http.Request) {
		raw := jsonResponse(ChatText)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, raw[:len(raw)/2])
		w.(http.Flusher).Flush()
		close(prefix)
		select {
		case <-proceed:
			_, _ = io.WriteString(w, raw[len(raw)/2:])
		case <-r.Context().Done():
		}
	})
	t.Cleanup(func() { release.Do(func() { close(proceed) }) })
	w := &bridgeHeaderCapture{capture: &capture{header: http.Header{}}, sent: make(chan struct{})}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r := bridgeRequest(c, bridgeInput(c.binding.Profile, true)).WithContext(ctx)
	result := make(chan Outcome, 1)
	go func() { result <- c.Forward(w, r) }()
	select {
	case <-prefix:
	case out := <-result:
		t.Fatal("ended before original source", out)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-w.sent:
		t.Fatal("success headers exposed before complete source")
	default:
	}
	release.Do(func() { close(proceed) })
	out := <-result
	if !out.Delivered {
		t.Fatal(out)
	}
}
func TestBridgeCancellationKeepsOneOriginalSubmissionWithoutSuccessfulTail(t *testing.T) {
	started := make(chan struct{})
	stopped := make(chan struct{})
	calls := atomic.Int32{}
	c, _ := conversionFixture(t, ResponsesToChatBuffered, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		close(started)
		<-r.Context().Done()
		close(stopped)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	w := &capture{header: http.Header{}}
	result := make(chan Outcome, 1)
	go func() {
		result <- c.Forward(w, bridgeRequest(c, bridgeInput(c.binding.Profile, true)).WithContext(ctx))
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancel()
	out := <-result
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("original request not canceled")
	}
	if calls.Load() != 1 || out.Delivered || out.TerminalValidated || strings.Contains(w.body.String(), "response.completed") {
		t.Fatal("cancellation retried or fabricated terminal", out)
	}
}
func TestBridgeEndpointCannotBeReplacedByClientDialectPathOrArbitrarySuffix(t *testing.T) {
	for _, p := range bridgeProfiles() {
		b := testBinding(p, "http://127.0.0.1:1")
		for _, path := range []string{p.clientProfile().path(), p.backendProfile().path() + "/../admin", p.backendProfile().path() + "?target=other"} {
			b.Endpoint = "http://127.0.0.1:1" + path
			if c, e := New(Config{Domain: PlatformPlain, Binding: b, Authorizer: admitFunc(func(context.Context, Credential, Intent) (Grant, error) { return Grant{}, ErrNotReady }), Secrets: secretFunc(func(context.Context, string, string) (string, error) { return "", ErrNotReady })}); e == nil {
				c.Close()
				t.Fatal("unbound endpoint accepted")
			}
		}
	}
}
