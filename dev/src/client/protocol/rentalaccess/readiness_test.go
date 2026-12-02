package rentalaccess_test

// CODE_FIRST / NOT_RUN. Signatures authenticate fixture statements only.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"p11.local/compute/client/protocol/rentalaccess"
	"strings"
	"testing"
	"time"
)

func readyFixture(t testing.TB) (rentalaccess.ReadyChallenge, rentalaccess.ReadyReply, *rentalaccess.Verifier, ed25519.PublicKey) {
	t.Helper()
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{31}, 32))
	device := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{32}, 32))
	defer clear(platform)
	defer clear(device)
	signer, e := rentalaccess.NewSigner("issuer_original", "key_original", platform)
	if e != nil {
		t.Fatal(e)
	}
	defer signer.Close()
	verifier, e := rentalaccess.NewVerifier(map[string]ed25519.PublicKey{"key_original": platform.Public().(ed25519.PublicKey)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(verifier.Close)
	now := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	scope := rentalaccess.ReadyScope{Original: rentalaccess.CleanupScope{Session: "session_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: "resource_original", Generation: "4", Environment: "environment_original", EnvironmentHash: strings.Repeat("a", 64), ExecutionManifestHash: strings.Repeat("b", 64)}, Connection: "connection_original", Actor: "seller_original"}
	c, e := signer.SignReadyChallenge(rentalaccess.ReadyChallenge{ID: "challenge_original", Scope: scope, Version: 2, Phase: "PREPARING", SourceHash: strings.Repeat("c", 64), CertificateHash: strings.Repeat("d", 64), Issued: now.Format(time.RFC3339Nano), Expires: now.Add(30 * time.Second).Format(time.RFC3339Nano)})
	if e != nil {
		t.Fatal(e)
	}
	r, e := rentalaccess.SignReadyReply(device, c, rentalaccess.ReadyReply{LocalGeneration: "1", PhysicalHash: strings.Repeat("e", 64), ApprovalHash: strings.Repeat("f", 64), Engine: "LLAMA_CPP_NATIVE", Release: "llama.cpp-b11960", ModelHash: strings.Repeat("1", 64), RecipeHash: strings.Repeat("2", 64), PreparedUntil: now.Add(time.Minute).Format(time.RFC3339Nano), Observed: now.Add(time.Second).Format(time.RFC3339Nano)})
	if e != nil {
		t.Fatal(e)
	}
	return c, r, verifier, device.Public().(ed25519.PublicKey)
}
func TestPreparationProbeFixedSignatureDomainAndStrictRoundtrip(t *testing.T) {
	c, r, v, pub := readyFixture(t)
	now := time.Date(2026, 12, 3, 1, 0, 2, 0, time.UTC)
	if v.VerifyReadyChallenge(c, c.Scope, now) != nil || rentalaccess.VerifyReadyReply(pub, c, r) != nil {
		t.Fatal("signed preparation fixture")
	}
	for _, value := range []any{c, r} {
		raw, _ := json.Marshal(value)
		if len(raw) > rentalaccess.MaximumReadyBytes {
			t.Fatal("fixture size")
		}
	}
	raw, _ := json.Marshal(c)
	copy, e := rentalaccess.DecodeReadyChallenge(raw)
	if e != nil || copy != c {
		t.Fatal("challenge roundtrip", e)
	}
	raw, _ = json.Marshal(r)
	reply, e := rentalaccess.DecodeReadyReply(raw)
	if e != nil || reply != r {
		t.Fatal("reply roundtrip", e)
	}
	cm, _ := c.Message()
	rm, _ := r.Message()
	if !bytes.HasPrefix(cm, []byte(rentalaccess.ReadyChallengeProfile+"\n")) || !bytes.HasSuffix(cm, []byte("\n")) || !bytes.HasPrefix(rm, []byte(rentalaccess.ReadyReplyProfile+"\n")) {
		t.Fatal("signature domains")
	}
}
func TestPreparationProbeChallengeBindsScopeActorCertificateAndSource(t *testing.T) {
	c, r, v, pub := readyFixture(t)
	now := time.Date(2026, 12, 3, 1, 0, 2, 0, time.UTC)
	mutations := []func(*rentalaccess.ReadyChallenge){func(c *rentalaccess.ReadyChallenge) { c.Scope.Original.Generation = "5" }, func(c *rentalaccess.ReadyChallenge) { c.Scope.Connection = "connection_other" }, func(c *rentalaccess.ReadyChallenge) { c.Scope.Actor = c.Scope.Original.Buyer }, func(c *rentalaccess.ReadyChallenge) { c.Scope.Original.EnvironmentHash = strings.Repeat("0", 64) }, func(c *rentalaccess.ReadyChallenge) { c.CertificateHash = strings.Repeat("0", 64) }, func(c *rentalaccess.ReadyChallenge) { c.SourceHash = strings.Repeat("0", 64) }, func(c *rentalaccess.ReadyChallenge) { c.Version++ }, func(c *rentalaccess.ReadyChallenge) { c.Signature += "=" }}
	for i, mutate := range mutations {
		other := c
		mutate(&other)
		if v.VerifyReadyChallenge(other, other.Scope, now) == nil || rentalaccess.VerifyReadyReply(pub, other, r) == nil {
			t.Fatal("unbound original challenge", i)
		}
	}
}
func TestPreparationProbeReplyCannotChangePreparedOwnerOrExtendDeadline(t *testing.T) {
	c, r, _, pub := readyFixture(t)
	for i, mutate := range []func(*rentalaccess.ReadyReply){func(r *rentalaccess.ReadyReply) { r.LocalGeneration = "2" }, func(r *rentalaccess.ReadyReply) { r.PhysicalHash = strings.Repeat("0", 64) }, func(r *rentalaccess.ReadyReply) { r.ApprovalHash = strings.Repeat("0", 64) }, func(r *rentalaccess.ReadyReply) { r.PreparedUntil = "2026-12-03T01:02:02Z" }, func(r *rentalaccess.ReadyReply) { r.ModelHash = strings.Repeat("0", 64) }, func(r *rentalaccess.ReadyReply) { r.Scope.Original.Device = "device_other" }, func(r *rentalaccess.ReadyReply) { r.Observed = "2026-12-03T01:00:30Z" }, func(r *rentalaccess.ReadyReply) { r.PreparedUntil = "2026-12-03T01:01:00Z\nINVOKE" }} {
		other := r
		mutate(&other)
		if rentalaccess.VerifyReadyReply(pub, c, other) == nil {
			t.Fatal("unbound prepared reply", i)
		}
	}
}
func TestPreparationProbeRefusesUnknownFieldsClockAliasesAndExpiredChallenge(t *testing.T) {
	c, r, v, _ := readyFixture(t)
	for _, value := range []string{"2026-12-03T01:00:00.000Z", "2026-12-03T01:00:00+00:00", "2026-12-03T01:00:00.1234567Z"} {
		if _, e := rentalaccess.ReadyTimestamp(value); e == nil {
			t.Fatal("noncanonical database time")
		}
	}
	raw, _ := json.Marshal(c)
	raw = append([]byte("{\"invoke\":true,"), raw[1:]...)
	if _, e := rentalaccess.DecodeReadyChallenge(raw); e == nil {
		t.Fatal("unknown execution field")
	}
	raw, _ = json.Marshal(r)
	raw = bytes.Replace(raw, []byte("\"local_generation\":\"1\""), []byte("\"local_generation\":\"1\",\"local_generation\":\"2\""), 1)
	if _, e := rentalaccess.DecodeReadyReply(raw); e == nil {
		t.Fatal("duplicate field")
	}
	if v.VerifyReadyChallenge(c, c.Scope, time.Date(2026, 12, 3, 1, 0, 30, 0, time.UTC)) == nil {
		t.Fatal("deadline equality allowed")
	}
}
func FuzzPreparationProbeSignedScopeCannotBeChanged(f *testing.F) {
	f.Add(uint64(1), "connection_other")
	f.Add(uint64(9223372036854775807), "connection_original")
	f.Fuzz(func(t *testing.T, g uint64, connection string) {
		c, r, v, pub := readyFixture(t)
		original := c
		raw, _ := json.Marshal(c)
		decoded, e := rentalaccess.DecodeReadyChallenge(raw)
		if e != nil || decoded != c {
			t.Fatal("valid roundtrip", e)
		}
		if g > 0 && g <= 9223372036854775807 {
			c.Scope.Original.Generation = fmtGeneration(g)
		}
		if len(connection) <= 128 && connection != "" {
			c.Scope.Connection = connection
		}
		if c != original {
			if v.VerifyReadyChallenge(c, c.Scope, time.Date(2026, 12, 3, 1, 0, 2, 0, time.UTC)) == nil || rentalaccess.VerifyReadyReply(pub, c, r) == nil {
				t.Fatal("scope mutation authenticated")
			}
		}
	})
}
func fmtGeneration(v uint64) string {
	if v == 0 {
		return "0"
	}
	var digits [20]byte
	n := len(digits)
	for v > 0 {
		n--
		digits[n] = byte('0' + v%10)
		v /= 10
	}
	return string(digits[n:])
}
