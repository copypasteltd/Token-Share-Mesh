package blindexecution_test

// SOURCE_ONLY: public signatures/metadata, no native execution or decryption.
import (
	"crypto/ed25519"
	"encoding/json"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/canonicaljson"
	"testing"
	"time"
)

func historicalFixture(t *testing.T) (blindexecution.Evidence, testsupport.BlindTextFixture) {
	t.Helper()
	f := testsupport.BlindText(t, "P11_CHAT_TEXT_NATIVE_1", time.Now().UTC().Add(-3*time.Minute))
	raw, _ := json.Marshal(f.Admission.Lease)
	manifest, _ := f.Admission.Manifest.Bytes()
	deny := false
	return blindexecution.Evidence{Profile: blindexecution.EvidenceProfile, Call: f.Input.Call, LeaseID: f.Admission.Lease.ID, State: "EXPIRED", Action: "HISTORICAL_METADATA_ONLY", ExecutionPermitted: &deny, OriginalLease: raw, Manifest: manifest, Issuer: "issuer_original"}, f
}
func TestHistoricalEvidenceVerifiesExpiredOriginalWithoutReopeningExecution(t *testing.T) {
	e, f := historicalFixture(t)
	pin := f.Admission.Signer.Public().(ed25519.PublicKey)
	raw, _ := canonicaljson.Encode(e, blindexecution.MaximumEvidence)
	proof, err := blindexecution.ParseEvidence(raw, pin, f.Admission.Approval)
	if err != nil || proof.Manifest().Call != e.Call || proof.LeaseID() != e.LeaseID || proof.Digest() == "" {
		t.Fatal(err)
	}
	if _, err = blindexecution.Accept(proof.OriginalLease(), proof.ManifestBytes(), pin, f.Admission.Approval, time.Now().UTC()); err == nil {
		t.Fatal("historical proof became a current execution permit")
	}
}
func TestHistoricalEvidenceRejectsLiveFlagsMissingFlagsAndAdmissionProfileAlias(t *testing.T) {
	e, f := historicalFixture(t)
	pin := f.Admission.Signer.Public().(ed25519.PublicKey)
	yes := true
	for _, change := range []func(*blindexecution.Evidence){func(e *blindexecution.Evidence) { e.ExecutionPermitted = &yes }, func(e *blindexecution.Evidence) { e.ExecutionPermitted = nil }, func(e *blindexecution.Evidence) { e.Profile = blindexecution.Profile }, func(e *blindexecution.Evidence) { e.Action = "EXECUTION_REQUIRES_PRIVATE_INPUT_AND_LOCAL_POLICY" }} {
		copy := e
		change(&copy)
		if _, err := blindexecution.VerifyEvidence(copy, pin, f.Admission.Approval); err == nil {
			t.Fatal("live/profile alias accepted")
		}
	}
}
func TestHistoricalEvidenceCannotReplaceOriginalWithSignedContinuationOrOtherParty(t *testing.T) {
	e, f := historicalFixture(t)
	f.Admission.Lease.Revision = 2
	f.Admission.Sign(t)
	e.OriginalLease, _ = json.Marshal(f.Admission.Lease)
	if _, err := blindexecution.VerifyEvidence(e, f.Admission.Signer.Public().(ed25519.PublicKey), f.Admission.Approval); err == nil {
		t.Fatal("latest lease substituted for retained revision one")
	}
	e, f = historicalFixture(t)
	wrong := f.Admission.Approval
	wrong.Buyer = "other_buyer"
	if _, err := blindexecution.VerifyEvidence(e, f.Admission.Signer.Public().(ed25519.PublicKey), wrong); err == nil {
		t.Fatal("original buyer approval replaced")
	}
}
func TestHistoricalDigestDoesNotChangeWithObservedCurrentLeaseState(t *testing.T) {
	e, f := historicalFixture(t)
	pin := f.Admission.Signer.Public().(ed25519.PublicKey)
	first, err := blindexecution.VerifyEvidence(e, pin, f.Admission.Approval)
	if err != nil {
		t.Fatal(err)
	}
	e.State = "CLOSED"
	second, err := blindexecution.VerifyEvidence(e, pin, f.Admission.Approval)
	if err != nil || first.Digest() != second.Digest() {
		t.Fatal("historical original identity changed with observed state", err)
	}
}
