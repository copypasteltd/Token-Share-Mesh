package blindbuyer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"p11.local/compute/shared/canonicaljson"
	"strings"
	"testing"
)

func TestBuyerAccountTransportPreservesWebCookieOriginAndCSRFOnlyAtOriginalControl(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://127.0.0.1:4188" || r.Header.Get("X-CSRF-Token") != "csrf-token-original-123" || r.Header.Get("Authorization") != "" {
			t.Error("WEB authorization changed")
		}
		cookie, e := r.Cookie("p11_session_dev")
		if e != nil || cookie.Value != "account-session-original-123" {
			t.Error("original account cookie missing")
		}
		w.Header().Set("Content-Type", "application/json")
		raw, _ := canonicaljson.Encode(map[string]string{"state": "SOURCE_FIXTURE"}, 4096)
		_, _ = w.Write(raw)
	}))
	defer server.Close()
	c, e := NewAccountClient(server.URL, Auth{ClientType: "WEB", Token: "account-session-original-123", Origin: "http://127.0.0.1:4188", CSRF: "csrf-token-original-123"})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	reply, e := c.Do(context.Background(), "POST", "/v1/p11/orders/order_original/blind-calls", "original-key", []byte(`{}`))
	if e != nil || reply.Status != 200 {
		t.Fatal(e)
	}
}
func TestBuyerAccountTransportPreservesNativeMiniappBearerWithoutCookie(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer native-session-original-123" || r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" {
			t.Error("MINIAPP authorization changed")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	c, e := NewAccountClient(server.URL, Auth{ClientType: "MINIAPP", Token: "native-session-original-123"})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.Do(context.Background(), "GET", "/v1/p11/blind-calls/call_original/delivery", "", nil); e != nil {
		t.Fatal(e)
	}
}
func TestBuyerAccountTransportRejectsRedirectsAndAmbiguousOriginOrCredential(t *testing.T) {
	for _, auth := range []Auth{{ClientType: "MINIAPP", Token: "p11k.sdk-key-original"}, {ClientType: "MINIAPP", Token: "native-session-original-123", Origin: "http://localhost"}, {ClientType: "WEB", Token: "account-session-original-123", Origin: "https://evil.example/path", CSRF: "csrf-token-original-123"}} {
		if c, e := NewAccountClient("http://127.0.0.1:4188", auth); e == nil {
			c.Close()
			t.Fatal("ambiguous account authorization accepted")
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Location", "http://127.0.0.1:1/leak")
		w.WriteHeader(307)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	c, e := NewAccountClient(server.URL, Auth{ClientType: "MINIAPP", Token: "native-session-original-123"})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	reply, e := c.Do(context.Background(), "GET", "/v1/p11/blind-calls/call_original/delivery", "", nil)
	if e != nil || reply.Status != 307 {
		t.Fatal("redirect followed or original response changed", e)
	}
}
func TestBuyerTransportCannotSendArbitraryContentOrPaymentToOtherPaths(t *testing.T) {
	for _, path := range []string{"/v1/chat/completions", "/v1/p11/payments", "/v1/p11/blind-calls/call_original/delivery?credential=private", "/v1/p11/blind-calls/call_original/objects/object_original/chunks/01", "/v1/p11/blind-calls/call_original/objects/object_original/chunks/2112", "https://evil.example/"} {
		if allowedPath("POST", path) {
			t.Fatal("outside original control path accepted", path)
		}
	}
	if !allowedPath("POST", "/v1/p11/blind-calls/call_original/objects/object_original/chunks/0") {
		t.Fatal("canonical original chunk rejected")
	}
}
func TestBuyerTransportErrorsDoNotIncludeCredentialOrReceivedBody(t *testing.T) {
	c, e := NewAccountClient("http://127.0.0.1:1", Auth{ClientType: "MINIAPP", Token: "native-session-private-marker"})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	_, e = c.Do(context.Background(), "POST", "/arbitrary/private-marker", "original-key", []byte(`{"secret":"private-marker"}`))
	if e == nil || strings.Contains(e.Error(), "private-marker") {
		t.Fatal("unsafe transport diagnostic", e)
	}
}
