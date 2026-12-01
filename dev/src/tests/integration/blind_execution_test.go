package integration_test

// SOURCE_ONLY. Native SQL + synthetic channel/identity/signature fixtures.
// These definitions do not prove private decryption, GPU execution or payment.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/internal/blindtransfer"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/ids"
	"strconv"
	"testing"
)

type blindExecutionFixture struct {
	f        *blindFixture
	e        *blindtransfer.Execution
	delivery blindexecution.Delivery
	claim    devicecontrol.LeaseClaim
}

func newBlindExecution(t *testing.T) *blindExecutionFixture {
	t.Helper()
	f := newBlindFixture(t)
	f.prepare(t)
	_, m := f.upload(t)
	if _, err := f.s.Seal(ctx, f.buyer, f.call.ID, f.call.Input.Context.Object, blindwire.Seal{ManifestHash: m.Hash()}); err != nil {
		t.Fatal(err)
	}
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{81}, 32))
	e, err := blindtransfer.NewExecution(blindtransfer.ExecutionConfig{Transfer: f.s, SignerID: "issuer_e2e_test", Signer: key, Verifiers: map[string]ed25519.PublicKey{"issuer_e2e_test": key.Public().(ed25519.PublicKey)}})
	clear(key)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return &blindExecutionFixture{f: f, e: e}
}
func (f *blindExecutionFixture) issue(t *testing.T) blindexecution.Delivery {
	t.Helper()
	v, err := f.e.Issue(ctx, f.f.buyer, f.f.call.ID, ids.New("issue"))
	if err != nil || v.Lease == nil {
		t.Fatal(v, err)
	}
	f.delivery = v
	return v
}
func (f *blindExecutionFixture) claimOriginal(t *testing.T) blindexecution.Delivery {
	t.Helper()
	var version int64
	if err := db.Pool.QueryRow(ctx, `SELECT version FROM p11.devices WHERE id=$1`, f.f.provider.DeviceID).Scan(&version); err != nil {
		t.Fatal(err)
	}
	var capability string
	if err := db.Pool.QueryRow(ctx, `SELECT capability_id FROM p11.blind_calls WHERE id=$1`, f.f.call.ID).Scan(&capability); err != nil {
		t.Fatal(err)
	}
	in := devicecontrol.LeaseClaim{Device: f.f.provider.DeviceID, Capability: capability, Version: version, ClaimKey: ids.New("original_claim")}
	f.claim = in
	v, err := f.e.Claim(ctx, f.f.provider, in, in.ClaimKey)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func (f *blindExecutionFixture) report(t *testing.T, seq int, revision int64, phase string) blindexecution.Ack {
	t.Helper()
	in := blindexecution.Report{Lease: f.delivery.Lease.ID, Revision: revision, Sequence: strconv.Itoa(seq), LocalGeneration: "1", Phase: phase}
	if phase == "CLEANED" {
		in.Cleanup = &blindexecution.Cleanup{Request: in.Lease, ManifestHash: f.delivery.Lease.ManifestHash, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true}
	}
	v, err := f.e.Report(ctx, f.f.provider, in, ids.New("report"))
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestBlindExecutionIssuesOriginalResourceAndNeverReissuesThroughNewKey(t *testing.T) {
	f := newBlindExecution(t)
	first := f.issue(t)
	second, err := f.e.Issue(ctx, f.f.buyer, f.f.call.ID, ids.New("recover"))
	if err != nil || second.Lease == nil || second.Lease.ID != first.Lease.ID || second.Lease.Generation != first.Lease.Generation {
		t.Fatal("new original resource generation minted", second, err)
	}
	var count int
	var owner, generation string
	err = db.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM p11.execution_leases WHERE job_id=$1),rl.owner_attempt_id,rl.lock_generation::text FROM p11.resource_locks rl WHERE rl.resource_id=$2`, first.Call, first.Lease.Resource).Scan(&count, &owner, &generation)
	if err != nil || count != 1 || owner != first.Lease.Attempt || generation != first.Lease.Generation {
		t.Fatal(count, owner, generation, err)
	}
	var admission string
	if err = db.Pool.QueryRow(ctx, `SELECT admission_profile FROM p11.execution_leases WHERE id=$1`, first.Lease.ID).Scan(&admission); err != nil || admission != "UNBOUND_LEASE" {
		t.Fatal("plaintext T1 admission reused", admission, err)
	}
}
func TestBlindExecutionClaimPermanentlyBindsOriginalDeviceCommand(t *testing.T) {
	f := newBlindExecution(t)
	issued := f.issue(t)
	first := f.claimOriginal(t)
	same, err := f.e.Claim(ctx, f.f.provider, f.claim, f.claim.ClaimKey)
	if err != nil || !same.Replayed || same.Lease == nil || same.Lease.ID != issued.Lease.ID || first.Lease.ID != issued.Lease.ID {
		t.Fatal("original claim not recoverable", same, err)
	}
	changed := f.claim
	changed.Capability = ids.New("different_capability")
	if _, err = f.e.Claim(ctx, f.f.provider, changed, changed.ClaimKey); err == nil {
		t.Fatal("original command retargeted")
	}
}
func TestBlindExecutionProgressCommitsNextSignatureResourceExpiryAndOriginalReplay(t *testing.T) {
	f := newBlindExecution(t)
	f.issue(t)
	f.claimOriginal(t)
	ack := f.report(t, 1, 1, "RUNNING")
	if ack.Action != "CONTINUE" || ack.Lease == nil {
		t.Fatal(ack)
	}
	in := blindexecution.Report{Lease: f.delivery.Lease.ID, Revision: 1, Sequence: "1", LocalGeneration: "1", Phase: "RUNNING"}
	replay, err := f.e.Report(ctx, f.f.provider, in, ids.New("retry"))
	if err != nil || !replay.Replayed || replay.Lease == nil || replay.Lease.Revision != ack.Lease.Revision {
		t.Fatal("progress retry renewed again", replay, err)
	}
	var revision int64
	var sameExpiry bool
	var reports int
	err = db.Pool.QueryRow(ctx, `SELECT l.lease_revision,l.expires_at=rl.expires_at,(SELECT count(*) FROM p11.blind_execution_reports WHERE lease_id=l.id) FROM p11.execution_leases l JOIN p11.resource_locks rl ON rl.resource_id=l.resource_id WHERE l.id=$1`, in.Lease).Scan(&revision, &sameExpiry, &reports)
	if err != nil || revision != ack.Lease.Revision || !sameExpiry || reports != 1 {
		t.Fatal(revision, sameExpiry, reports, err)
	}
}
func TestBlindExecutionFundingRevocationStopsWithoutFreeingOriginalGPUOrBudget(t *testing.T) {
	f := newBlindExecution(t)
	f.issue(t)
	f.claimOriginal(t)
	exec(t, `UPDATE p11.evidence SET decision='REVOKED' WHERE id=$1`, f.f.payment.policy.RefundEvidenceRef)
	ack := f.report(t, 1, 1, "RUNNING")
	if ack.Action != "STOP" || ack.Lease != nil {
		t.Fatal("revoked funds renewed", ack)
	}
	var phase, budget string
	var owner *string
	err := db.Pool.QueryRow(ctx, `SELECT rl.phase,rl.owner_attempt_id,b.state FROM p11.resource_locks rl JOIN p11.budget_reservations b ON b.purpose_ref=$1 WHERE rl.resource_id=$2`, f.f.call.ID, f.delivery.Lease.Resource).Scan(&phase, &owner, &budget)
	if err != nil || phase != "STOPPING" || owner == nil || *owner != f.delivery.Lease.Attempt || budget != "RESERVED" {
		t.Fatal("revocation released original obligations", phase, owner, budget, err)
	}
}
func TestBlindExecutionCleanupRequiresOriginalGenerationAndRetainsFinancialHold(t *testing.T) {
	f := newBlindExecution(t)
	f.issue(t)
	f.claimOriginal(t)
	running := f.report(t, 1, 1, "RUNNING")
	if running.Lease == nil {
		t.Fatal(running)
	}
	cleaned := f.report(t, 2, running.Lease.Revision, "CLEANED")
	if cleaned.Action != "CLEANED" {
		t.Fatal(cleaned)
	}
	var phase, budget string
	var owner *string
	err := db.Pool.QueryRow(ctx, `SELECT rl.phase,rl.owner_attempt_id,b.state FROM p11.resource_locks rl JOIN p11.budget_reservations b ON b.purpose_ref=$1 WHERE rl.resource_id=$2`, f.f.call.ID, f.delivery.Lease.Resource).Scan(&phase, &owner, &budget)
	if err != nil || phase != "FREE" || owner != nil || budget != "RESERVED" {
		t.Fatal("cleanup/funding conflated", phase, owner, budget, err)
	}
}
func TestBlindExecutionNewBodyCannotReuseProgressOrLocalGeneration(t *testing.T) {
	f := newBlindExecution(t)
	f.issue(t)
	f.claimOriginal(t)
	ack := f.report(t, 1, 1, "RUNNING")
	bad := blindexecution.Report{Lease: f.delivery.Lease.ID, Revision: 1, Sequence: "1", LocalGeneration: "2", Phase: "RUNNING"}
	if _, err := f.e.Report(ctx, f.f.provider, bad, ids.New("changed")); err == nil {
		t.Fatal("local generation rebound")
	}
	bad.LocalGeneration = "1"
	bad.Phase = "ACKED"
	if _, err := f.e.Report(ctx, f.f.provider, bad, ids.New("changed_body")); err == nil {
		t.Fatal("original sequence body replaced")
	}
	if ack.Lease != nil {
		bad.Sequence = "3"
		bad.Revision = ack.Lease.Revision
		if _, err := f.e.Report(ctx, f.f.provider, bad, ids.New("gap")); err == nil {
			t.Fatal("sequence gap accepted")
		}
	}
}
func TestBlindExecutionCompanionManifestAndLeaseCannotBeRetargetedInSQL(t *testing.T) {
	f := newBlindExecution(t)
	d := f.issue(t)
	for _, sql := range []string{`UPDATE p11.blind_execution_leases SET input_manifest_hash=repeat('0',64) WHERE id=$1`, `UPDATE p11.execution_leases SET blind_admission_id=NULL WHERE id=$1`, `DELETE FROM p11.blind_execution_leases WHERE id=$1`, `UPDATE p11.execution_leases SET expires_at=expires_at+interval '1 second' WHERE id=$1`} {
		if _, err := db.Pool.Exec(ctx, sql, d.Lease.ID); err == nil {
			t.Fatal("immutable original admission changed", sql)
		}
	}
	var m blindexecution.Manifest
	if json.Unmarshal(d.Manifest, &m) != nil || m.Input.Context.Purpose != "INPUT" || m.Input.Context.Mode != "E2E" {
		t.Fatal("wrong companion manifest")
	}
}
