package rentalaccess_test

// CODE_FIRST source definitions only. Synthetic keys/receipts are not physical
// cleanup, meter, payment or independent production evidence.
import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
)

func cleanupFixture(t *testing.T) (ed25519.PrivateKey, rentalaccess.CleanupScope, rentalaccess.CleanupWrite) {
	t.Helper()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{53}, 32))
	s := rentalaccess.CleanupScope{Session: "session_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: "resource_original", Generation: "7", Environment: "environment_original", EnvironmentHash: strings.Repeat("a", 64), ExecutionManifestHash: strings.Repeat("b", 64)}
	in, e := rentalaccess.SignCleanup(key, s, rentalaccess.CleanupWrite{Expected: 9, Generation: s.Generation, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: strings.Repeat("c", 64), Profile: rentalaccess.CleanupProfile})
	if e != nil {
		t.Fatal(e)
	}
	return key, s, in
}
func pendingCleanup(t *testing.T, s rentalaccess.CleanupScope, in rentalaccess.CleanupWrite) rentalaccess.CleanupReceipt {
	t.Helper()
	raw, _ := json.Marshal(in)
	sum := sha256.Sum256(raw)
	return rentalaccess.CleanupReceipt{Profile: rentalaccess.CleanupReportProfile, ID: "report_original", Scope: s, State: "PENDING", ManifestHash: in.ManifestHash, ReportDigest: hex.EncodeToString(sum[:]), Created: time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC), Session: rentalaccess.SessionView{ID: s.Session, Order: s.Order, Seller: s.Seller, Device: s.Device, Environment: s.Environment, Version: in.Expected + 1, State: "CLEANING", Cleanup: "PENDING", Budget: 500}}
}
func TestRentalCleanupFixedMessageAndDeterministicOriginalSignature(t *testing.T) {
	key, s, in := cleanupFixture(t)
	defer clear(key)
	message, e := rentalaccess.CleanupMessage(s, in)
	want := strings.Join([]string{rentalaccess.CleanupProfile, s.Session, s.Order, s.Buyer, s.Seller, s.Device, s.Resource, "7", s.Environment, s.EnvironmentHash, s.ExecutionManifestHash, "9", "WORK_STOPPED", "TOKENS_REVOKED", "WORKSPACE_CLEARED", in.ManifestHash, ""}, "\n")
	if e != nil || string(message) != want || rentalaccess.VerifyCleanup(key.Public().(ed25519.PublicKey), s, in) != nil {
		t.Fatal("fixed original signature domain", e)
	}
	next, e := rentalaccess.SignCleanup(key, s, in)
	if e != nil || next != in {
		t.Fatal("original retry signature drift", e)
	}
	raw, _ := json.MarshalIndent(in, "", " ")
	var reformatted rentalaccess.CleanupWrite
	if json.Unmarshal(raw, &reformatted) != nil || rentalaccess.VerifyCleanup(key.Public().(ed25519.PublicKey), s, reformatted) != nil {
		t.Fatal("business signature depended on JSON spacing")
	}
}
func TestRentalCleanupEveryScopeFieldAndAssertionIsBound(t *testing.T) {
	key, s, in := cleanupFixture(t)
	defer clear(key)
	changes := []func(*rentalaccess.CleanupScope){func(v *rentalaccess.CleanupScope) { v.Session = "session_other" }, func(v *rentalaccess.CleanupScope) { v.Order = "order_other" }, func(v *rentalaccess.CleanupScope) { v.Buyer = "buyer_other" }, func(v *rentalaccess.CleanupScope) { v.Seller = "seller_other" }, func(v *rentalaccess.CleanupScope) { v.Device = "device_other" }, func(v *rentalaccess.CleanupScope) { v.Resource = "resource_other" }, func(v *rentalaccess.CleanupScope) { v.Generation = "8" }, func(v *rentalaccess.CleanupScope) { v.Environment = "environment_other" }, func(v *rentalaccess.CleanupScope) { v.EnvironmentHash = strings.Repeat("d", 64) }, func(v *rentalaccess.CleanupScope) { v.ExecutionManifestHash = strings.Repeat("e", 64) }}
	for i, change := range changes {
		other := s
		change(&other)
		if rentalaccess.VerifyCleanup(key.Public().(ed25519.PublicKey), other, in) == nil {
			t.Fatal("unbound scope", i)
		}
	}
	for _, name := range []string{"version", "hash", "stopped", "revoked", "cleared", "profile", "signature"} {
		v := in
		switch name {
		case "version":
			v.Expected++
		case "hash":
			v.ManifestHash = strings.Repeat("f", 64)
		case "stopped":
			v.WorkStopped = false
		case "revoked":
			v.TokensRevoked = false
		case "cleared":
			v.WorkspaceCleared = false
		case "profile":
			v.Profile = "other_profile"
		case "signature":
			v.Signature = in.Signature[:len(in.Signature)-1] + "!"
		}
		if rentalaccess.VerifyCleanup(key.Public().(ed25519.PublicKey), s, v) == nil {
			t.Fatal("unbound assertion", name)
		}
	}
}
func TestRentalCleanupRejectsOverflowAliasesAndInconsistentSigningKey(t *testing.T) {
	key, s, in := cleanupFixture(t)
	defer clear(key)
	for _, n := range []int64{0, -1, math.MaxInt64, math.MaxInt64 - 1, rentalaccess.CleanupMaximumVersion, rentalaccess.CleanupMaximumVersion - 1} {
		v := in
		v.Expected = n
		if v.Validate() == nil {
			t.Fatal("unsafe revision", n)
		}
	}
	for _, g := range []string{"0", "07", "+7", "9223372036854775808", "-1"} {
		v := in
		v.Generation = g
		if v.Validate() == nil {
			t.Fatal("noncanonical generation", g)
		}
	}
	v := in
	v.Signature += "="
	if v.Validate() == nil {
		t.Fatal("padded signature alias")
	}
	bad := bytes.Clone(key)
	bad[63] ^= 1
	if _, e := rentalaccess.SignCleanup(bad, s, in); e == nil {
		t.Fatal("inconsistent key accepted")
	}
	clear(bad)
}
func TestRentalCleanupReceiptCannotReleaseFundsOrPendingPhysicalOwner(t *testing.T) {
	key, s, in := cleanupFixture(t)
	defer clear(key)
	r := pendingCleanup(t, s, in)
	if r.Bind(s, in) != nil {
		t.Fatal("valid pending")
	}
	for _, name := range []string{"funds", "physical", "scope", "digest", "charge", "zero", "version"} {
		v := r
		switch name {
		case "funds":
			v.BudgetReleased = true
		case "physical":
			v.PhysicalReleased = true
		case "scope":
			v.Scope.Resource = "resource_other"
		case "digest":
			v.ReportDigest = strings.Repeat("f", 64)
		case "charge":
			n := int64(0)
			v.Session.VerifiedMS = &n
		case "zero":
			v.Session.Budget = 0
		case "version":
			v.Session.Version++
		}
		if v.Bind(s, in) == nil {
			t.Fatal("invalid pending", name)
		}
	}
	r.State = "CONFIRMED"
	r.DecisionID = "decision_original"
	r.PhysicalReleased = true
	r.Session.Version++
	r.Session.State = "CLOSED"
	r.Session.Cleanup = "ACKED"
	if r.Bind(s, in) != nil {
		t.Fatal("valid original confirmation")
	}
	r.BudgetReleased = true
	if r.Bind(s, in) == nil {
		t.Fatal("cleanup released budget")
	}
}
func TestRentalCleanupReceiptStrictDecodeRequiresFalseAuthorityFields(t *testing.T) {
	key, s, in := cleanupFixture(t)
	defer clear(key)
	r := pendingCleanup(t, s, in)
	raw, _ := json.Marshal(r)
	if _, e := rentalaccess.DecodeCleanupReceipt(raw, s, in); e != nil {
		t.Fatal(e)
	}
	for _, field := range []string{"physical_released", "budget_released", "scope", "report_digest", "reported_at"} {
		var value map[string]any
		_ = json.Unmarshal(raw, &value)
		delete(value, field)
		altered, _ := json.Marshal(value)
		if _, e := rentalaccess.DecodeCleanupReceipt(altered, s, in); e == nil {
			t.Fatal("missing field", field)
		}
	}
	duplicate := bytes.Replace(raw, []byte("\"budget_released\":false"), []byte("\"budget_released\":false,\"budget_released\":false"), 1)
	if _, e := rentalaccess.DecodeCleanupReceipt(duplicate, s, in); e == nil {
		t.Fatal("duplicate authority")
	}
}
func TestRentalCleanupContextIsStoppedOriginalMetadataNotExecution(t *testing.T) {
	key, s, _ := cleanupFixture(t)
	defer clear(key)
	c := rentalaccess.CleanupContext{Profile: rentalaccess.CleanupContextProfile, Scope: s, Version: 9, State: "STOPPING", Cleanup: "PENDING", Stopped: "2026-12-02T01:00:00Z"}
	if c.Bind(s) != nil {
		t.Fatal("valid stopped context")
	}
	for _, state := range []string{"ACTIVE", "PREPARING", "CLEANING", "CLOSED"} {
		other := c
		other.State = state
		if other.Bind(s) == nil {
			t.Fatal("context grants or bypasses state", state)
		}
	}
	c.Scope.ExecutionManifestHash = strings.Repeat("f", 64)
	if c.Bind(s) == nil {
		t.Fatal("context changed original plan")
	}
}
