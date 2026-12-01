package integration_test

// SOURCE_ONLY: native SQL with synthetic identity/issuer/channel fixtures.
import (
	"encoding/json"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/ids"
	"strings"
	"testing"
)

func TestBlindHistoricalEvidenceRetainsFirstSignatureAfterLiveRenewal(t *testing.T) {
	f := newBlindExecution(t)
	first := f.issue(t)
	f.claimOriginal(t)
	ack := f.report(t, 1, 1, "RUNNING")
	if ack.Lease == nil || ack.Lease.Revision < 2 {
		t.Fatal(ack)
	}
	proof, e := f.e.Evidence(ctx, f.f.buyer, f.f.call.ID)
	var original executionlease.Lease
	if e != nil || proof.ExecutionPermitted == nil || *proof.ExecutionPermitted || json.Unmarshal(proof.OriginalLease, &original) != nil || original.Revision != 1 || original.Signature != first.Lease.Signature || original.ID != first.Lease.ID {
		t.Fatal("first payload replaced by renewal", e)
	}
}
func TestBlindHistoricalEvidenceSurvivesFundingClosureWithoutReacquiringResource(t *testing.T) {
	f := newBlindExecution(t)
	first := f.issue(t)
	f.claimOriginal(t)
	exec(t, `UPDATE p11.evidence SET decision='REVOKED' WHERE id=$1`, f.f.payment.policy.RefundEvidenceRef)
	if _, e := f.e.Evidence(ctx, f.f.buyer, f.f.call.ID); e != nil {
		t.Fatal("historical proof required new funding", e)
	}
	var generation, owner, budget string
	e := db.Pool.QueryRow(ctx, `SELECT r.lock_generation::text,r.owner_attempt_id,b.state FROM p11.resource_locks r JOIN p11.budget_reservations b ON b.purpose_ref=$1 WHERE r.resource_id=$2`, f.f.call.ID, first.Lease.Resource).Scan(&generation, &owner, &budget)
	if e != nil || generation != first.Lease.Generation || owner != first.Lease.Attempt || budget != "RESERVED" {
		t.Fatal("historical read changed resource/funds", e)
	}
}
func TestBlindHistoricalEvidenceRemainsReadOnlyAfterOriginalCleanup(t *testing.T) {
	f := newBlindExecution(t)
	first := f.issue(t)
	f.claimOriginal(t)
	running := f.report(t, 1, 1, "RUNNING")
	if running.Lease == nil {
		t.Fatal("original running revision absent")
	}
	f.report(t, 2, running.Lease.Revision, "CLEANED")
	proof, e := f.e.Evidence(ctx, f.f.buyer, f.f.call.ID)
	if e != nil || proof.State != "CLOSED" || proof.Action != "HISTORICAL_METADATA_ONLY" {
		t.Fatal(proof, e)
	}
	var count int
	var phase, generation string
	e = db.Pool.QueryRow(ctx, `SELECT r.phase,r.lock_generation::text,(SELECT count(*) FROM p11.execution_leases WHERE job_id=$1) FROM p11.resource_locks r WHERE r.resource_id=$2`, f.f.call.ID, first.Lease.Resource).Scan(&phase, &generation, &count)
	if e != nil || phase != "FREE" || generation != first.Lease.Generation || count != 1 {
		t.Fatal("proof created another original execution", e)
	}
}
func TestBlindHistoricalEvidenceRejectsOtherBuyerOrChangedDeviceFingerprint(t *testing.T) {
	f := newBlindExecution(t)
	f.issue(t)
	other := f.f.buyer
	other.UserID = ids.New("other_buyer")
	if _, e := f.e.Evidence(ctx, other, f.f.call.ID); e == nil {
		t.Fatal("another buyer read original proof")
	}
	device := f.f.provider
	device.DeviceFingerprint = strings.Repeat("e", 64)
	if _, e := f.e.Evidence(ctx, device, f.f.call.ID); e == nil {
		t.Fatal("different device fingerprint read original proof")
	}
}
