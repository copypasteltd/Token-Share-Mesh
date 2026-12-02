package main

// CODE_FIRST / NOT_RUN. Native loopback TLS fixture only, not an approved
// independent buyer path, prepared model/GPU or paid availability measurement.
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
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
	rr "p11.local/compute/client/protocol/rentalready"
)

func readinessCLIFixture(t *testing.T) ([]string, *atomic.Int32, string, rr.Source) {
	t.Helper()
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{61}, 32))
	device := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{62}, 32))
	observer := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{63}, 32))
	t.Cleanup(func() { clear(platform); clear(device); clear(observer) })
	now := time.Now().UTC().Truncate(time.Microsecond)
	requests := &atomic.Int32{}
	var source rr.Source
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != "POST" || r.URL.Path != rr.ProbePath || r.Header.Get("Authorization") != "" {
			t.Error("unexpected probe authority")
		}
		raw, _ := io.ReadAll(r.Body)
		c, e := rentalaccess.DecodeReadyChallenge(raw)
		if e != nil {
			w.WriteHeader(400)
			return
		}
		observed := time.Now().UTC().Truncate(time.Microsecond)
		reply, e := rentalaccess.SignReadyReply(device, c, rentalaccess.ReadyReply{LocalGeneration: "1", PhysicalHash: source.PhysicalHash, ApprovalHash: strings.Repeat("e", 64), Engine: "COMFYUI", Release: "ComfyUI-v0.44.0", ModelHash: strings.Repeat("f", 64), RecipeHash: strings.Repeat("1", 64), PreparedUntil: now.Add(time.Minute).Format(time.RFC3339Nano), Observed: observed.Format(time.RFC3339Nano)})
		if e != nil {
			t.Error(e)
			w.WriteHeader(409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reply)
	}))
	t.Cleanup(server.Close)
	sum := sha256.Sum256(server.Certificate().Raw)
	source = rr.Source{Profile: rr.SourceProfile, ID: "source_original", KeyID: "key_original", Observer: "observer_original", Provisioner: "provisioner_original", ProvisioningHash: strings.Repeat("a", 64), PublicKey: base64.RawURLEncoding.EncodeToString(observer.Public().(ed25519.PublicKey)), DevicePublicKey: base64.RawURLEncoding.EncodeToString(device.Public().(ed25519.PublicKey)), Resource: "resource_original", PhysicalHash: strings.Repeat("b", 64), EnvironmentHash: strings.Repeat("c", 64), CertificateHash: hex.EncodeToString(sum[:]), ValidFrom: now.Add(-time.Minute).Format(time.RFC3339Nano), ValidUntil: now.Add(time.Hour).Format(time.RFC3339Nano)}
	scope := rentalaccess.ReadyScope{Original: rentalaccess.CleanupScope{Session: "session_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: source.Resource, Generation: "4", Environment: "environment_original", EnvironmentHash: source.EnvironmentHash, ExecutionManifestHash: strings.Repeat("d", 64)}, Connection: "connection_original", Actor: "seller_original"}
	signer, e := rentalaccess.NewSigner("issuer_original", "platform_original", platform)
	if e != nil {
		t.Fatal(e)
	}
	defer signer.Close()
	challenge, e := signer.SignReadyChallenge(rentalaccess.ReadyChallenge{ID: "challenge_original", Scope: scope, Version: 2, Phase: "PREPARING", SourceHash: source.Digest(), CertificateHash: source.CertificateHash, Issued: now.Format(time.RFC3339Nano), Expires: now.Add(30 * time.Second).Format(time.RFC3339Nano)})
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	write := func(name string, v any) string {
		t.Helper()
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		path := filepath.Join(dir, name)
		if e = os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
		return path
	}
	src := write("source.json", source)
	key := write("signer.json", map[string]string{"profile_id": "P11_RENTAL_READINESS_SIGNER_1", "source_id": source.ID, "key_id": source.KeyID, "private_key": base64.RawURLEncoding.EncodeToString(observer)})
	pins := write("pins.json", map[string]any{"profile_id": "P11_RENTAL_VERIFIERS_1", "issuer_id": "issuer_original", "keys": map[string]string{"platform_original": base64.RawURLEncoding.EncodeToString(platform.Public().(ed25519.PublicKey))}})
	original := write("challenge.json", challenge)
	out := filepath.Join(dir, "observation.json")
	return []string{"-source", src, "-signer", key, "-pins", pins, "-challenge", original, "-endpoint", server.URL, "-output", out, "-observation-id", "observation_original", "-confirm-endpoint"}, requests, out, source
}
func TestPreparationProbeCLIExplicitConfirmationAndCreateNewBeforeConnecting(t *testing.T) {
	args, calls, path, source := readinessCLIFixture(t)
	if manageReadinessProbe(context.Background(), args[:len(args)-1], &bytes.Buffer{}, &bytes.Buffer{}) == 0 || calls.Load() != 0 {
		t.Fatal("unconfirmed probe contacted endpoint")
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("unconfirmed probe wrote an output")
	}
	var output bytes.Buffer
	if code := manageReadinessProbe(context.Background(), args, &output, &bytes.Buffer{}); code != 0 {
		t.Fatal("explicit probe", code)
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	bundle, e := rr.Decode(raw)
	if e != nil || bundle.Verify(source) != nil {
		t.Fatal("original observed bundle", e)
	}
	original := bytes.Clone(raw)
	if !bytes.Contains(output.Bytes(), []byte("CONNECTION_OBSERVATION_ONLY_NOT_START_HOURS_OR_FUNDS")) || bytes.Contains(output.Bytes(), []byte("private_key")) {
		t.Fatal("CLI claimed wrong authority or leaked signer")
	}
	if manageReadinessProbe(context.Background(), args, &output, &bytes.Buffer{}) == 0 || calls.Load() != 1 {
		t.Fatal("existing output was overwritten/reprobed")
	}
	raw, _ = os.ReadFile(path)
	if !bytes.Equal(raw, original) {
		t.Fatal("original signed observation changed")
	}
}
func TestPreparationProbeCLIInterruptedOutputNeverSilentlyReprobes(t *testing.T) {
	args, calls, path, _ := readinessCLIFixture(t)
	if e := os.WriteFile(path, nil, 0600); e != nil {
		t.Fatal(e)
	}
	if manageReadinessProbe(context.Background(), args, &bytes.Buffer{}, &bytes.Buffer{}) == 0 || calls.Load() != 0 {
		t.Fatal("interrupted output reused as fresh intent")
	}
	raw, e := os.ReadFile(path)
	if e != nil || len(raw) != 0 {
		t.Fatal("interrupted record changed")
	}
}
func TestPreparationProbeCLIRejectsMalformedSignerWithoutNetwork(t *testing.T) {
	args, calls, _, _ := readinessCLIFixture(t)
	signer := args[3]
	if e := os.WriteFile(signer, []byte("{\"profile_id\":\"P11_RENTAL_READINESS_SIGNER_1\",\"private_key\":\"secret\",\"private_key\":\"other\"}"), 0600); e != nil {
		t.Fatal(e)
	}
	if manageReadinessProbe(context.Background(), args, &bytes.Buffer{}, &bytes.Buffer{}) == 0 || calls.Load() != 0 {
		t.Fatal("malformed signer reached network")
	}
}
