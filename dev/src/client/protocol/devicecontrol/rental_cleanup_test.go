package devicecontrol_test

// SOURCE_ONLY / NOT_RUN. Synthetic transport checks original business identity
// with fresh authentication nonces; it does not prove real stopped work.
import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/rentalaccess"
	"strings"
	"testing"
	"time"
)

func cleanupControlScope() rentalaccess.CleanupScope {
	return rentalaccess.CleanupScope{Session: "session_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_native", Resource: "resource_original", Generation: "7", Environment: "environment_original", EnvironmentHash: strings.Repeat("a", 64), ExecutionManifestHash: strings.Repeat("b", 64)}
}
func TestNativeCleanupOriginalSignatureBodyKeyAndFreshTransportNonce(t *testing.T) {
	private := key()
	scope := cleanupControlScope()
	nonces := map[string]bool{}
	var original []byte
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, e := io.ReadAll(io.LimitReader(r.Body, 4097))
		if e != nil || len(body) > 4096 {
			t.Error("bounded body")
			return
		}
		proof, e := devicecontrol.Parse(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), time.Now())
		if e != nil {
			t.Error(e)
			w.WriteHeader(401)
			return
		}
		binding := devicecontrol.Binding{Method: r.Method, Authority: r.Host, URI: r.RequestURI, ContentType: r.Header.Get("Content-Type"), IdempotencyKey: r.Header.Get("Idempotency-Key")}
		message, e := devicecontrol.Message(proof, binding, body)
		if e != nil || !ed25519.Verify(private.Public().(ed25519.PublicKey), message, proof.Signature) || nonces[proof.Nonce] {
			t.Error("original request proof or nonce")
		}
		nonces[proof.Nonce] = true
		var in rentalaccess.CleanupWrite
		if json.Unmarshal(body, &in) != nil || rentalaccess.VerifyCleanup(private.Public().(ed25519.PublicKey), scope, in) != nil || binding.IdempotencyKey != "cleanup_original" || r.Method != "POST" || r.URL.Path != "/v1/p11/rental-sessions/session_original/cleanup" || r.Header.Get("Cookie") != "" {
			t.Error("changed original business identity")
		}
		if count == 0 {
			original = bytes.Clone(body)
		} else if !bytes.Equal(original, body) {
			t.Error("retry changed original signed body")
		}
		count++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(503)
		io.WriteString(w, "{}")
	}))
	defer server.Close()
	client, e := devicecontrol.NewClient(server.URL, scope.Device, private)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	assertion, e := client.SignRentalCleanup(scope, rentalaccess.CleanupWrite{Expected: 9, Generation: "7", WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: strings.Repeat("c", 64), Profile: rentalaccess.CleanupProfile})
	if e != nil {
		t.Fatal(e)
	}
	prepared, e := client.PrepareRentalCleanup(scope, assertion, "cleanup_original")
	if e != nil {
		t.Fatal(e)
	}
	assertion.ManifestHash = strings.Repeat("d", 64)
	for i := 0; i < 2; i++ {
		reply, e := client.SendBounded(context.Background(), prepared, 16384)
		if e != nil || reply.Status != 503 {
			t.Fatal("bounded original retry", e)
		}
	}
	if count != 2 || len(nonces) != 2 {
		t.Fatal("transport repeated original proof", count, len(nonces))
	}
	if _, e = client.PrepareRentalCleanup(scope, assertion, "cleanup_original"); e == nil {
		t.Fatal("modified assertion reused business signature")
	}
}
func TestNativeCleanupContextRejectsChangedOriginalScope(t *testing.T) {
	scope := cleanupControlScope()
	bad := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/p11/runner/rental-sessions/session_original/cleanup-context" {
			t.Error("context route")
		}
		value := rentalaccess.CleanupContext{Profile: rentalaccess.CleanupContextProfile, Scope: scope, Version: 9, State: "STOPPING", Cleanup: "PENDING", Stopped: "2026-12-02T01:00:00Z"}
		if bad {
			value.Scope.Resource = "resource_other"
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(value)
	}))
	defer server.Close()
	client, e := devicecontrol.NewClient(server.URL, scope.Device, key())
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	if _, e = client.RentalCleanupContext(context.Background(), scope); e != nil {
		t.Fatal(e)
	}
	bad = true
	if _, e = client.RentalCleanupContext(context.Background(), scope); e == nil {
		t.Fatal("changed original context")
	}
	client.Close()
	if _, e = client.SignRentalCleanup(scope, rentalaccess.CleanupWrite{}); e == nil {
		t.Fatal("closed device identity signed cleanup")
	}
}
