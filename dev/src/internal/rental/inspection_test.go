package rental

// SOURCE_ONLY / NOT_RUN. Pure receipt/state boundaries use synthetic manual
// records, not proof that a GPU/phone stopped or residuals were erased.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"p11.local/compute/client/protocol/rentalaccess"
	ri "p11.local/compute/client/protocol/rentalinspection"
	"p11.local/compute/internal/outbox"
	"strings"
	"testing"
	"time"
)

func inspectionReceiptFixture(t *testing.T) InspectionView {
	t.Helper()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{33}, 32))
	defer clear(key)
	now := time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC)
	source := ri.Source{Profile: ri.SourceProfile, ID: "source_original", KeyID: "key_original", Observer: "observer_original", ApprovedBy: "provisioner_original", ApprovalDigest: strings.Repeat("d", 64), PublicKey: base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)), Resource: "resource_original", EnvironmentHash: strings.Repeat("a", 64), Method: ri.Method, ValidFrom: now.Add(-time.Hour).Format(time.RFC3339Nano), ValidUntil: now.Add(time.Hour).Format(time.RFC3339Nano)}
	scope := ri.Scope{Original: rentalaccess.CleanupScope{Session: "session_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: source.Resource, Generation: "7", Environment: "environment_original", EnvironmentHash: source.EnvironmentHash, ExecutionManifestHash: strings.Repeat("b", 64)}, Report: "report_original", ReportDigest: strings.Repeat("c", 64), CleanupHash: strings.Repeat("e", 64), ReportedAt: now.Add(-time.Minute).Format(time.RFC3339Nano)}
	artifact := ri.Artifact{Profile: ri.ArtifactProfile, Method: ri.Method, Scope: scope, Observer: source.Observer, ObservedAt: now.Format(time.RFC3339Nano)}
	var witnesses []ri.Witness
	for _, code := range ri.RequiredChecks("RENTAL_WORK_STOPPED") {
		w := ri.Witness{Profile: ri.WitnessProfile, Scope: scope, Observer: source.Observer, ObservedAt: artifact.ObservedAt, CheckCode: code, Outcome: "CONFIRMED_CLEAR", RecordRef: "physical_" + code}
		raw, _ := json.Marshal(w)
		witnesses = append(witnesses, w)
		artifact.Checks = append(artifact.Checks, ri.Check{Code: code, Outcome: w.Outcome, WitnessHashes: []string{ri.Digest(raw)}})
	}
	bundle, e := ri.Sign(source, key, "inspection_original", "RENTAL_WORK_STOPPED", artifact, witnesses, now.Add(30*time.Minute))
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(bundle)
	return InspectionView{Profile: InspectionViewProfile, ID: bundle.Statement.ID, Session: scope.Original.Session, Report: scope.Report, Evidence: "evidence_original", Version: 1, State: "PENDING", BundleDigest: outbox.Digest(raw), Statement: bundle.Statement, Artifact: artifact, Witnesses: inspectionWitnesses(bundle), Source: source, SourceCurrent: true, SubmittedBy: source.Observer, Updated: now}
}
func TestInspectionReceiptBindsSignedRecordAndNeverGrantsRelease(t *testing.T) {
	v := inspectionReceiptFixture(t)
	if e := v.validate(); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*InspectionView){func(v *InspectionView) { v.PhysicalReleased = true }, func(v *InspectionView) { v.BudgetReleased = true }, func(v *InspectionView) { v.BundleDigest = strings.Repeat("f", 64) }, func(v *InspectionView) { v.Report = "report_other" }, func(v *InspectionView) { v.Version = 2 }, func(v *InspectionView) { v.SubmittedBy = "submitter_other" }, func(v *InspectionView) { v.Statement.Scope.Original.Generation = "8" }} {
		other := v
		change(&other)
		if other.validate() == nil {
			t.Fatal("receipt detached from original signed manual record")
		}
	}
}
func TestInspectionReceiptCurrentValidityIsSeparateFromImmutableApproval(t *testing.T) {
	v := inspectionReceiptFixture(t)
	v.Version = 2
	v.State = "APPROVED"
	v.ReviewedBy = "reviewer_original"
	v.SourceCurrent = false
	if e := v.validate(); e != nil {
		t.Fatal("historical signed approval must remain readable after source retires", e)
	}
	for _, id := range []string{v.Source.Observer, v.Source.ApprovedBy, v.Statement.Scope.Original.Buyer, v.Statement.Scope.Original.Seller} {
		other := v
		other.ReviewedBy = id
		if other.validate() == nil {
			t.Fatal("interested/self reviewer")
		}
	}
	v.State = "REVOKED"
	v.Version = 3
	if e := v.validate(); e != nil {
		t.Fatal(e)
	}
	v.Version = 2
	if v.validate() == nil {
		t.Fatal("revocation replaced approval revision")
	}
}
func TestInspectionDecisionRequiresExplicitWitnessReviewAndOriginalDigest(t *testing.T) {
	valid := InspectionReviewWrite{Expected: 1, BundleDigest: strings.Repeat("a", 64), Decision: "APPROVED", Reason: "INDEPENDENT_PHYSICAL_CHECK_CONFIRMED", WitnessesReviewed: true}
	if valid.validate(false) != nil {
		t.Fatal("valid decision")
	}
	for _, change := range []func(*InspectionReviewWrite){func(v *InspectionReviewWrite) { v.Expected = 0 }, func(v *InspectionReviewWrite) { v.BundleDigest = "" }, func(v *InspectionReviewWrite) { v.WitnessesReviewed = false }, func(v *InspectionReviewWrite) { v.Decision = "REVOKED" }, func(v *InspectionReviewWrite) { v.Reason = "INSUFFICIENT_WITNESSES" }} {
		v := valid
		change(&v)
		if v.validate(false) == nil {
			t.Fatal("implicit approval")
		}
	}
	valid.Decision = "REVOKED"
	valid.Reason = "EVIDENCE_WITHDRAWN"
	valid.WitnessesReviewed = false
	valid.Expected = 2
	if valid.validate(true) != nil {
		t.Fatal("explicit revoke")
	}
	if valid.validate(false) == nil {
		t.Fatal("review endpoint accepts revocation")
	}
}
