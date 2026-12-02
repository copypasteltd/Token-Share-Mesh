package rentalinspection_test

// CODE_FIRST definitions only. Synthetic witnesses authenticate test records,
// not actual stopped work, residual erasure, trusted hours or funds.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"p11.local/compute/client/protocol/rentalaccess"
	ri "p11.local/compute/client/protocol/rentalinspection"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, kind string, clear bool) (ri.Source, ed25519.PrivateKey, ri.Bundle) {
	t.Helper()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{67}, 32))
	now := time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)
	source := ri.Source{Profile: ri.SourceProfile, ID: "source_original", KeyID: "key_original", Observer: "observer_original", ApprovedBy: "provisioner_original", ApprovalDigest: strings.Repeat("d", 64), PublicKey: base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)), Resource: "resource_original", EnvironmentHash: strings.Repeat("a", 64), Method: ri.Method, ValidFrom: now.Add(-time.Hour).Format(time.RFC3339Nano), ValidUntil: now.Add(2 * time.Hour).Format(time.RFC3339Nano)}
	scope := ri.Scope{Original: rentalaccess.CleanupScope{Session: "session_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: source.Resource, Generation: "7", Environment: "environment_original", EnvironmentHash: source.EnvironmentHash, ExecutionManifestHash: strings.Repeat("b", 64)}, Report: "report_original", ReportDigest: strings.Repeat("c", 64), CleanupHash: strings.Repeat("e", 64), ReportedAt: now.Add(-time.Minute).Format(time.RFC3339Nano)}
	a := ri.Artifact{Profile: ri.ArtifactProfile, Method: ri.Method, Scope: scope, Observer: source.Observer, ObservedAt: now.Format(time.RFC3339Nano)}
	var witnesses []ri.Witness
	for _, code := range ri.RequiredChecks(kind) {
		outcome := "CONFIRMED_CLEAR"
		if !clear {
			outcome = "UNRESOLVED"
		}
		w := ri.Witness{Profile: ri.WitnessProfile, Scope: scope, Observer: source.Observer, ObservedAt: a.ObservedAt, CheckCode: code, Outcome: outcome, RecordRef: "physical_" + code}
		raw, _ := json.Marshal(w)
		witnesses = append(witnesses, w)
		a.Checks = append(a.Checks, ri.Check{Code: code, Outcome: outcome, WitnessHashes: []string{ri.Digest(raw)}})
	}
	b, e := ri.Sign(source, key, "inspection_original", kind, a, witnesses, now.Add(30*time.Minute))
	if e != nil {
		t.Fatal(e)
	}
	return source, key, b
}
func clone(t *testing.T, b ri.Bundle) ri.Bundle {
	t.Helper()
	raw, _ := json.Marshal(b)
	out, e := ri.Decode(raw)
	if e != nil {
		t.Fatal(e)
	}
	return out
}
func TestInspectionDeterministicSignatureAndStrictRoundtrip(t *testing.T) {
	for _, kind := range []string{"RENTAL_WORK_STOPPED", "RENTAL_RESIDUALS_CLEARED"} {
		s, key, b := fixture(t, kind, true)
		a, e := b.Verify(s)
		if e != nil || !a.Clear() {
			t.Fatal(e)
		}
		raw, _ := json.Marshal(b)
		restored, e := ri.Decode(raw)
		if e != nil {
			t.Fatal(e)
		}
		wire, _ := json.Marshal(restored)
		if !bytes.Equal(raw, wire) {
			t.Fatal("non-deterministic roundtrip")
		}
		message, e := b.Statement.Message()
		if e != nil || !bytes.HasPrefix(message, []byte(ri.Profile+"\n")) || message[len(message)-1] != '\n' {
			t.Fatal("signature domain")
		}
		sig, _ := base64.RawURLEncoding.DecodeString(b.Statement.Signature)
		if !ed25519.Verify(key.Public().(ed25519.PublicKey), message, sig) {
			t.Fatal("signature")
		}
		clear(key)
	}
}
func TestInspectionBindsAllOriginalScopeSourceAndWitnessBytes(t *testing.T) {
	source, key, b := fixture(t, "RENTAL_WORK_STOPPED", true)
	defer clear(key)
	mutations := []func(*ri.Bundle){func(v *ri.Bundle) { v.Statement.Scope.Original.Generation = "8" }, func(v *ri.Bundle) { v.Statement.Scope.Original.Resource = "resource_other" }, func(v *ri.Bundle) { v.Statement.Scope.Original.Device = "device_other" }, func(v *ri.Bundle) { v.Statement.Scope.Original.ExecutionManifestHash = strings.Repeat("f", 64) }, func(v *ri.Bundle) { v.Statement.Scope.Report = "report_other" }, func(v *ri.Bundle) { v.Statement.Scope.ReportDigest = strings.Repeat("f", 64) }, func(v *ri.Bundle) { v.Statement.SourceDigest = strings.Repeat("f", 64) }, func(v *ri.Bundle) { v.Statement.Observer = "observer_other" }, func(v *ri.Bundle) { v.ArtifactUTF8 += " " }, func(v *ri.Bundle) {
		v.WitnessesUTF8[0] = strings.Replace(v.WitnessesUTF8[0], "physical_", "altered_", 1)
	}, func(v *ri.Bundle) { v.WitnessesUTF8[0], v.WitnessesUTF8[1] = v.WitnessesUTF8[1], v.WitnessesUTF8[0] }, func(v *ri.Bundle) { v.Statement.Signature += "=" }}
	for i, change := range mutations {
		v := clone(t, b)
		change(&v)
		if _, e := v.Verify(source); e == nil {
			t.Fatal("unbound mutation", i)
		}
	}
}
func TestInspectionCannotUsePlatformLikeSourceOrSelfProvisioning(t *testing.T) {
	source, key, b := fixture(t, "RENTAL_RESIDUALS_CLEARED", true)
	defer clear(key)
	for _, mutate := range []func(*ri.Source){func(s *ri.Source) { s.ApprovedBy = s.Observer }, func(s *ri.Source) { s.Observer = b.Statement.Scope.Original.Seller }, func(s *ri.Source) { s.Resource = "resource_other" }, func(s *ri.Source) { s.EnvironmentHash = strings.Repeat("f", 64) }, func(s *ri.Source) { s.PublicKey += "=" }} {
		s := source
		mutate(&s)
		if _, e := b.Verify(s); e == nil {
			t.Fatal("source alias or self approval")
		}
	}
}
func TestInspectionUnresolvedRecordsNeverMeanClear(t *testing.T) {
	s, key, b := fixture(t, "RENTAL_WORK_STOPPED", false)
	defer clear(key)
	a, e := b.Verify(s)
	if e != nil || a.Clear() {
		t.Fatal("unresolved record fabricated stopped-work", e)
	}
}
func TestInspectionRejectsTimeAliasesFutureRangeAndUnknownFields(t *testing.T) {
	s, key, b := fixture(t, "RENTAL_WORK_STOPPED", true)
	defer clear(key)
	for _, text := range []string{"2026-12-02T01:00:00+00:00", "2026-12-02T01:00:00.000Z", "1999-12-02T01:00:00Z", "2026-12-02T01:00:00.1234567Z"} {
		if _, e := ri.Timestamp(text); e == nil {
			t.Fatal("time alias", text)
		}
	}
	v := clone(t, b)
	v.Statement.ValidUntil = "2026-12-02T03:00:00Z"
	if _, e := v.Verify(s); e == nil {
		t.Fatal("unbounded lifetime")
	}
	raw, _ := json.Marshal(b)
	raw = append([]byte("{\"private_key\":\"forbidden\","), raw[1:]...)
	if _, e := ri.Decode(raw); e == nil {
		t.Fatal("unknown private field")
	}
	duplicate := bytes.Replace(raw, []byte("\"private_key\":\"forbidden\","), nil, 1)
	duplicate = bytes.Replace(duplicate, []byte("\"artifact_utf8\":"), []byte("\"artifact_utf8\":\"\",\"artifact_utf8\":"), 1)
	if _, e := ri.Decode(duplicate); e == nil {
		t.Fatal("duplicate signed content")
	}
}
func TestInspectionWitnessSetMustBeCompleteAndExclusive(t *testing.T) {
	s, key, b := fixture(t, "RENTAL_RESIDUALS_CLEARED", true)
	defer clear(key)
	for _, change := range []func(*ri.Bundle){func(v *ri.Bundle) { v.WitnessesUTF8 = v.WitnessesUTF8[:1] }, func(v *ri.Bundle) { v.WitnessesUTF8 = append(v.WitnessesUTF8, v.WitnessesUTF8[0]) }, func(v *ri.Bundle) {
		v.WitnessesUTF8[0] = strings.Replace(v.WitnessesUTF8[0], "CONFIRMED_CLEAR", "UNRESOLVED", 1)
	}} {
		v := clone(t, b)
		change(&v)
		if _, e := v.Verify(s); e == nil {
			t.Fatal("incomplete/extra witness accepted")
		}
	}
}
