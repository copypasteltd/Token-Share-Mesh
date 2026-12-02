package rentalready_test

// CODE_FIRST / NOT_RUN. Loopback TLS and synthetic signatures are not actual
// GPU/phone preparation, independent deployment or billable availability.
import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
	rr "p11.local/compute/client/protocol/rentalready"
)

func probeFixture(t testing.TB, certificate string) (rr.Source, ed25519.PrivateKey, ed25519.PrivateKey, *rentalaccess.Signer, *rentalaccess.Verifier) {
	t.Helper()
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{81}, 32))
	device := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{82}, 32))
	observer := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{83}, 32))
	defer clear(platform)
	t.Cleanup(func() { clear(device); clear(observer) })
	signer, e := rentalaccess.NewSigner("issuer_original", "platform_original", platform)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(signer.Close)
	verifier, e := rentalaccess.NewVerifier(map[string]ed25519.PublicKey{"platform_original": platform.Public().(ed25519.PublicKey)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(verifier.Close)
	now := time.Now().UTC().Truncate(time.Microsecond)
	source := rr.Source{Profile: rr.SourceProfile, ID: "source_original", KeyID: "key_original", Observer: "observer_original", Provisioner: "provisioner_original", ProvisioningHash: strings.Repeat("a", 64), PublicKey: base64.RawURLEncoding.EncodeToString(observer.Public().(ed25519.PublicKey)), DevicePublicKey: base64.RawURLEncoding.EncodeToString(device.Public().(ed25519.PublicKey)), Resource: "resource_original", PhysicalHash: strings.Repeat("b", 64), EnvironmentHash: strings.Repeat("c", 64), CertificateHash: certificate, ValidFrom: now.Add(-time.Minute).Format(time.RFC3339Nano), ValidUntil: now.Add(time.Hour).Format(time.RFC3339Nano)}
	return source, observer, device, signer, verifier
}
func challenge(t testing.TB, source rr.Source, signer *rentalaccess.Signer) rentalaccess.ReadyChallenge {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	scope := rentalaccess.ReadyScope{Original: rentalaccess.CleanupScope{Session: "session_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: source.Resource, Generation: "4", Environment: "environment_original", EnvironmentHash: source.EnvironmentHash, ExecutionManifestHash: strings.Repeat("d", 64)}, Connection: "connection_original", Actor: "seller_original"}
	c, e := signer.SignReadyChallenge(rentalaccess.ReadyChallenge{ID: "challenge_original", Scope: scope, Version: 2, Phase: "PREPARING", SourceHash: source.Digest(), CertificateHash: source.CertificateHash, Issued: now.Format(time.RFC3339Nano), Expires: now.Add(30 * time.Second).Format(time.RFC3339Nano)})
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func reply(t testing.TB, source rr.Source, key ed25519.PrivateKey, c rentalaccess.ReadyChallenge) rentalaccess.ReadyReply {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	r, e := rentalaccess.SignReadyReply(key, c, rentalaccess.ReadyReply{LocalGeneration: "1", PhysicalHash: source.PhysicalHash, ApprovalHash: strings.Repeat("e", 64), Engine: "COMFYUI", Release: "ComfyUI-v0.44.0", ModelHash: strings.Repeat("f", 64), RecipeHash: strings.Repeat("1", 64), PreparedUntil: now.Add(time.Minute).Format(time.RFC3339Nano), Observed: now.Format(time.RFC3339Nano)})
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestPreparationProbeActuallyConnectsFixedTLSAndBindsOriginalSignatures(t *testing.T) {
	var requests atomic.Int32
	var source rr.Source
	var device ed25519.PrivateKey
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != "POST" || r.URL.Path != rr.ProbePath || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected connection authority")
		}
		raw, _ := io.ReadAll(r.Body)
		c, e := rentalaccess.DecodeReadyChallenge(raw)
		if e != nil {
			t.Error(e)
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reply(t, source, device, c))
	}))
	server.StartTLS()
	defer server.Close()
	sum := sha256.Sum256(server.Certificate().Raw)
	var observer ed25519.PrivateKey
	var signer *rentalaccess.Signer
	var verifier *rentalaccess.Verifier
	source, observer, device, signer, verifier = probeFixture(t, hex.EncodeToString(sum[:]))
	c := challenge(t, source, signer)
	b, e := rr.Probe(context.Background(), rr.Target{Base: server.URL, CertificateHash: source.CertificateHash}, source, observer, verifier, c, "observation_original")
	if e != nil || b.Verify(source) != nil || verifier.VerifyReadyChallenge(b.Challenge, c.Scope, time.Now()) != nil || requests.Load() != 1 {
		t.Fatal("fixed original probe", requests.Load(), e)
	}
	raw, _ := json.Marshal(b)
	restored, e := rr.Decode(raw)
	if e != nil || restored != b {
		t.Fatal("original bundle roundtrip", e)
	}
	for _, mutate := range []func(*rr.Bundle){func(b *rr.Bundle) { b.Reply.Scope.Original.Generation = "5" }, func(b *rr.Bundle) { b.Observation.ReplyHash = strings.Repeat("0", 64) }, func(b *rr.Bundle) { b.Observation.Observer = "observer_other" }, func(b *rr.Bundle) { b.Observation.CertificateHash = strings.Repeat("0", 64) }} {
		other := b
		mutate(&other)
		if other.Verify(source) == nil {
			t.Fatal("unbound independent observation")
		}
	}
}
func TestPreparationProbeRefusesWrongCertificateOrSigningKeyBeforeHTTP(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(500) }))
	defer server.Close()
	source, key, _, signer, pins := probeFixture(t, strings.Repeat("a", 64))
	c := challenge(t, source, signer)
	if _, e := rr.Probe(context.Background(), rr.Target{Base: server.URL, CertificateHash: source.CertificateHash}, source, key, pins, c, "observation_original"); e == nil {
		t.Fatal("wrong leaf accepted")
	}
	if requests.Load() != 0 {
		t.Fatal("challenge sent before certificate verification")
	}
	sum := sha256.Sum256(server.Certificate().Raw)
	source.CertificateHash = hex.EncodeToString(sum[:])
	c = challenge(t, source, signer)
	wrong := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{84}, 32))
	defer clear(wrong)
	if _, e := rr.Probe(context.Background(), rr.Target{Base: server.URL, CertificateHash: source.CertificateHash}, source, wrong, pins, c, "observation_original"); e == nil || requests.Load() != 0 {
		t.Fatal("mismatched observer contacted endpoint")
	}
}
func TestPreparationProbeRejectsRedirectTruncatedAndUnboundedBodiesWithoutRetry(t *testing.T) {
	for _, kind := range []string{"redirect", "truncated", "too_large", "wrong_scope"} {
		t.Run(kind, func(t *testing.T) {
			var requests atomic.Int32
			var source rr.Source
			var device ed25519.PrivateKey
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.Header().Set("Content-Type", "application/json")
				switch kind {
				case "redirect":
					w.Header().Set("Location", "https://127.0.0.1:1/")
					w.WriteHeader(307)
				case "truncated":
					_, _ = w.Write([]byte("{"))
				case "too_large":
					_, _ = w.Write(bytes.Repeat([]byte{'x'}, rentalaccess.MaximumReadyBytes+1))
				default:
					raw, _ := io.ReadAll(r.Body)
					c, _ := rentalaccess.DecodeReadyChallenge(raw)
					v := reply(t, source, device, c)
					v.Scope.Original.Resource = "resource_other"
					_ = json.NewEncoder(w).Encode(v)
				}
			}))
			defer server.Close()
			sum := sha256.Sum256(server.Certificate().Raw)
			var observer ed25519.PrivateKey
			var signer *rentalaccess.Signer
			var pins *rentalaccess.Verifier
			source, observer, device, signer, pins = probeFixture(t, hex.EncodeToString(sum[:]))
			c := challenge(t, source, signer)
			if _, e := rr.Probe(context.Background(), rr.Target{Base: server.URL, CertificateHash: source.CertificateHash}, source, observer, pins, c, "observation_original"); e == nil || requests.Load() != 1 {
				t.Fatal("failed probe retried or accepted", kind, requests.Load(), e)
			}
		})
	}
}
func TestPreparationProbeTargetRejectsUnapprovedNetworkAliases(t *testing.T) {
	for _, base := range []string{"http://127.0.0.1:4443", "https://localhost:4443", "https://0.0.0.0:4443", "https://8.8.8.8:4443", "https://127.0.0.1:04443", "https://127.0.0.1:4443/other", "https://127.0.0.1:4443?x=1", "https://127.0.0.1:4443?", "https://user@127.0.0.1:4443", "https://[::ffff:127.0.0.1]:4443"} {
		if (rr.Target{Base: base, CertificateHash: strings.Repeat("a", 64)}).Validate() == nil {
			t.Fatal("unapproved destination", base)
		}
	}
}
func TestPreparationProbeCancellationStopsOriginalNetworkRead(t *testing.T) {
	entered := make(chan struct{})
	stopped := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(stopped)
		_, _ = io.Copy(io.Discard, r.Body)
		close(entered)
		<-r.Context().Done()
	}))
	defer server.Close()
	sum := sha256.Sum256(server.Certificate().Raw)
	source, key, _, signer, pins := probeFixture(t, hex.EncodeToString(sum[:]))
	c := challenge(t, source, signer)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, e := rr.Probe(ctx, rr.Target{Base: server.URL, CertificateHash: source.CertificateHash}, source, key, pins, c, "observation_original")
		done <- e
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("original request not entered")
	}
	cancel()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("cancelled probe succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("probe ignored cancellation")
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("original remote request did not exit")
	}
}
