package blindbuyer

import (
	"context"
	"net/http"
	"net/http/httptest"
	relay "p11.local/compute/gateway/core"
	"strings"
	"testing"
)

type unusedRemote struct{ calls int }

func (r *unusedRemote) Do(context.Context, string, string, string, []byte) (Reply, error) {
	r.calls++
	return Reply{}, ErrScope
}
func TestBuyerLocalListenerRequiresLiteralLoopbackAndExactPort(t *testing.T) {
	for _, listen := range []string{"0.0.0.0:4189", "192.168.1.10:4189", "localhost:4189", "127.0.0.1:0", "127.0.0.1:04189", "[::]:4189"} {
		if (LocalConfig{Profile: LocalProfile, Listen: listen}).Validate() == nil {
			t.Fatal("unsafe implicit listener accepted", listen)
		}
	}
	if (LocalConfig{Profile: LocalProfile, Listen: "127.0.0.1:4189"}).Validate() != nil {
		t.Fatal("explicit loopback rejected")
	}
}
func TestBuyerLocalSDKRejectsBrowserRebindingAndQueryBeforeCallingRemote(t *testing.T) {
	s, _, _, token := buyerFixture(t)
	remote := &unusedRemote{}
	local, e := NewLocal(s, remote, LocalConfig{Profile: LocalProfile, Listen: "127.0.0.1:4189"})
	if e != nil {
		t.Fatal(e)
	}
	defer local.Close(context.Background())
	for _, change := range []func(*http.Request){func(r *http.Request) { r.Host = "evil.example" }, func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }, func(r *http.Request) { r.URL.RawQuery = "token=private-marker" }, func(r *http.Request) { r.RemoteAddr = "192.168.1.10:1234" }} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:4189/v1/chat/completions", strings.NewReader(string(requestBody())))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "original-key")
		change(r)
		w := httptest.NewRecorder()
		local.ServeHTTP(w, r)
		if w.Code < 400 || strings.Contains(w.Body.String(), "private-marker") || remote.calls != 0 {
			t.Fatal("untrusted browser request entered original transport")
		}
	}
}
func TestBuyerLocalSDKRejectsMixedCredentialsAndMissingAnthropicVersion(t *testing.T) {
	_, _, _, token := buyerFixture(t)
	h := http.Header{}
	h.Set("Authorization", "Bearer "+token)
	h.Set("X-Api-Key", token)
	if _, e := localToken(h, relay.ChatText); e == nil {
		t.Fatal("mixed credentials accepted")
	}
	h.Del("Authorization")
	if _, e := localToken(h, relay.MessagesText); e == nil {
		t.Fatal("implicit Anthropic version accepted")
	}
	h.Set("Anthropic-Version", relay.AnthropicVersion)
	if _, e := localToken(h, relay.MessagesText); e != nil {
		t.Fatal(e)
	}
	h.Set("Cookie", "private-marker")
	if _, e := localToken(h, relay.MessagesText); e == nil {
		t.Fatal("browser account cookie became SDK authority")
	}
}
func TestBuyerChunkCursorPermitsTerminalOffsetButNotAsChunkPath(t *testing.T) {
	if n, ok := decimalIndex("2112"); !ok || n != 2112 {
		t.Fatal("terminal offset unavailable")
	}
	if allowedPath("GET", "/v1/p11/blind-calls/call_original/objects/object_original/chunks/2112") {
		t.Fatal("terminal offset interpreted as real chunk")
	}
	for _, raw := range []string{"01", "-1", "+1", "2113", "18446744073709551615"} {
		if _, ok := decimalIndex(raw); ok {
			t.Fatal("noncanonical/excessive cursor admitted")
		}
	}
}
func TestBuyerClosedLocalHandlerCannotBeginAnotherOriginalCommand(t *testing.T) {
	s, _, _, token := buyerFixture(t)
	remote := &unusedRemote{}
	local, e := NewLocal(s, remote, LocalConfig{Profile: LocalProfile, Listen: "127.0.0.1:4189"})
	if e != nil {
		t.Fatal(e)
	}
	if e = local.Close(context.Background()); e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "http://127.0.0.1:4189/v1/chat/completions", strings.NewReader(string(requestBody())))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", "original-key")
	w := httptest.NewRecorder()
	local.ServeHTTP(w, r)
	if w.Code != 503 || remote.calls != 0 {
		t.Fatal("closed local host admitted request")
	}
}
