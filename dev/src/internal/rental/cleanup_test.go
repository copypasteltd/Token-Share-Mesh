package rental

// SOURCE_ONLY / NOT_RUN. These state assertions are not independent physical
// stopped-work or residual proof; production consumes separately reviewed facts.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"math"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/internal/outbox"
	"strings"
	"testing"
	"time"
)

func cleanupDomainFixture(t *testing.T) (Session, ResourceSnapshot, rentalaccess.CleanupWrite) {
	t.Helper()
	now := time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)
	s := Session{ID: "session_original", Generation: "7", Version: 9, State: "STOPPING", Cleanup: "PENDING", Terms: 1, TermsRef: "terms_original", TermsHash: strings.Repeat("a", 64), Budget: 500, Created: now, Stopped: now.Add(time.Minute), Contract: Contract{Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: "resource_original", Environment: "environment_original", EnvironmentHash: strings.Repeat("b", 64), ManifestHash: strings.Repeat("c", 64)}}
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{61}, 32))
	defer clear(key)
	in, e := rentalaccess.SignCleanup(key, cleanupScope(s), rentalaccess.CleanupWrite{Expected: s.Version, Generation: s.Generation, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: strings.Repeat("d", 64), Profile: rentalaccess.CleanupProfile})
	if e != nil {
		t.Fatal(e)
	}
	return s, ResourceSnapshot{Resource: s.Contract.Resource, Seller: s.Contract.Seller, Device: s.Contract.Device, Generation: s.Generation, Phase: "STOPPING", SessionOwner: s.ID}, in
}
func TestRentalCleanupReportOnlyEntersPendingAndPreservesClockBudget(t *testing.T) {
	s, r, in := cleanupDomainFixture(t)
	next, e := cleanupPending(s, r, in)
	if e != nil || next.State != "CLEANING" || next.Cleanup != "PENDING" || next.Version != s.Version+1 || next.Budget != s.Budget || !next.Stopped.Equal(s.Stopped) || s.State != "STOPPING" {
		t.Fatal("assertion released or changed original authority", e)
	}
	if _, e = cleanupPending(next, r, in); e == nil {
		t.Fatal("report created another session transition")
	}
	for _, state := range []string{"RESERVED", "PREPARING", "ACTIVE", "CLEANING", "CLOSED"} {
		other := s
		other.State = state
		if _, e = cleanupPending(other, r, in); e == nil {
			t.Fatal("report accepted non-original stopped state", state)
		}
	}
}
func TestRentalCleanupReportRejectsStaleAndWrongPhysicalOwner(t *testing.T) {
	s, r, in := cleanupDomainFixture(t)
	for _, field := range []string{"generation", "owner", "attempt", "phase", "device", "seller", "resource"} {
		other := r
		switch field {
		case "generation":
			other.Generation = "8"
		case "owner":
			other.SessionOwner = "session_other"
		case "attempt":
			other.AttemptOwner = "attempt_other"
		case "phase":
			other.Phase = "FREE"
		case "device":
			other.Device = "device_other"
		case "seller":
			other.Seller = "seller_other"
		case "resource":
			other.Resource = "resource_other"
		}
		if _, e := cleanupPending(s, other, in); e == nil {
			t.Fatal("wrong original physical identity", field)
		}
	}
	in.Expected--
	if _, e := cleanupPending(s, r, in); e == nil {
		t.Fatal("stale report")
	}
}
func TestRentalCleanupConfirmationBindsExecutionPlanSeparateFromCleanupDigest(t *testing.T) {
	s, r, _ := cleanupDomainFixture(t)
	proof := CleanupProof{Session: s.ID, Generation: s.Generation, ManifestHash: strings.Repeat("d", 64), ExecutionManifestHash: s.Contract.ManifestHash, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ResidualsVerified: true}
	next, e := CloseAfterCleanup(s, s.Version, r, proof)
	if e != nil || next.State != "CLOSED" || next.Cleanup != "ACKED" || next.Budget != s.Budget || proof.ManifestHash == proof.ExecutionManifestHash {
		t.Fatal("distinct original execution/cleanup scopes", e)
	}
	proof.ExecutionManifestHash = strings.Repeat("e", 64)
	if _, e = CloseAfterCleanup(s, s.Version, r, proof); e == nil {
		t.Fatal("different execution manifest")
	}
	proof.ExecutionManifestHash = s.Contract.ManifestHash
	proof.ResidualsVerified = false
	next, e = CloseAfterCleanup(s, s.Version, r, proof)
	if e != nil || next.State != "QUARANTINED" || next.Cleanup != "FAILED" || next.Budget != s.Budget {
		t.Fatal("unconfirmed cleanup did not retain original", e)
	}
}
func TestRentalCleanupIndependentDecisionRequiresDistinctEvidenceAndBoundReason(t *testing.T) {
	confirmed := CleanupReviewWrite{Expected: 10, Report: "report_original", Decision: "CONFIRMED", Reason: "ORIGINAL_CLEANUP_CORROBORATED", StoppedEvidence: "evidence_stopped", ResidualEvidence: "evidence_residual"}
	if confirmed.validate() != nil {
		t.Fatal("valid independent decision")
	}
	for _, field := range []string{"same", "missing", "reason", "state", "overflow", "version"} {
		v := confirmed
		switch field {
		case "same":
			v.ResidualEvidence = v.StoppedEvidence
		case "missing":
			v.StoppedEvidence = ""
		case "reason":
			v.Reason = "INSUFFICIENT_EVIDENCE"
		case "state":
			v.Decision = "PENDING"
		case "overflow":
			v.Expected = math.MaxInt64
		case "version":
			v.Expected = 0
		}
		if v.validate() == nil {
			t.Fatal("unsafe decision", field)
		}
	}
	reject := CleanupReviewWrite{Expected: 10, Report: "report_original", Decision: "REJECTED", Reason: "INSUFFICIENT_EVIDENCE"}
	if reject.validate() != nil {
		t.Fatal("explicit rejection")
	}
	reject.StoppedEvidence = "evidence_stopped"
	if reject.validate() == nil {
		t.Fatal("rejection silently consumes evidence")
	}
}
func TestRentalCleanupReceiptHasNoSyntheticUsageChargeOrFundRelease(t *testing.T) {
	s, _, in := cleanupDomainFixture(t)
	raw, _ := json.Marshal(in)
	r := CleanupView{Profile: CleanupReportProfile, Scope: cleanupScope(s), ID: "report_original", Session: viewOf(s), State: "PENDING", ManifestHash: in.ManifestHash, ReportDigest: outboxDigestForCleanupTest(raw), Created: s.Stopped}
	r.Session.Version++
	r.Session.State = "CLEANING"
	wire, e := json.Marshal(r)
	if e != nil || bytes.Contains(wire, []byte("verified_available_ms")) || bytes.Contains(wire, []byte("charge_fen")) || r.BudgetReleased || r.PhysicalReleased {
		t.Fatal("receipt manufactured business facts", e)
	}
	if _, e = rentalaccess.DecodeCleanupReceipt(wire, cleanupScope(s), in); e != nil {
		t.Fatal(e)
	}
}
func outboxDigestForCleanupTest(raw []byte) string { return outbox.Digest(raw) }
