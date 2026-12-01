package integration_test

// SOURCE_ONLY. Original native SQL and synthetic authenticated identities.
// These definitions have not been compiled or executed under CODE_FIRST.
import (
	"p11.local/compute/client/protocol/devicecontrol"
	"testing"
)

func blindPoll(t *testing.T, f *blindExecutionFixture, sequence uint64) devicecontrol.LeaseClaim {
	t.Helper()
	var version int64
	var capability string
	if err := db.Pool.QueryRow(ctx, `SELECT d.version,c.capability_id FROM p11.blind_calls c JOIN p11.devices d ON d.id=c.device_id WHERE c.id=$1`, f.f.call.ID).Scan(&version, &capability); err != nil {
		t.Fatal(err)
	}
	key, err := devicecontrol.BlindPollKey(capability, sequence)
	if err != nil {
		t.Fatal(err)
	}
	return devicecontrol.LeaseClaim{Device: f.f.provider.DeviceID, Capability: capability, Version: version, ClaimKey: key}
}
func TestBlindEmptyPollCannotBecomeAChangedBodyOrLaterExecution(t *testing.T) {
	f := newBlindExecution(t)
	in := blindPoll(t, f, 1)
	first, err := f.e.Claim(ctx, f.f.provider, in, in.ClaimKey)
	if err != nil || first.Action != "NO_ORIGINAL_LEASE" || first.Lease != nil {
		t.Fatal(first, err)
	}
	f.issue(t)
	same, err := f.e.Claim(ctx, f.f.provider, in, in.ClaimKey)
	if err != nil || !same.Replayed || same.Action != "NO_ORIGINAL_LEASE" || same.Lease != nil {
		t.Fatal("empty original poll rebound", same, err)
	}
	changed := in
	changed.Version++
	if _, err = f.e.Claim(ctx, f.f.provider, changed, changed.ClaimKey); err == nil {
		t.Fatal("empty original body replaced")
	}
	next := blindPoll(t, f, 2)
	offer, err := f.e.Claim(ctx, f.f.provider, next, next.ClaimKey)
	if err != nil || offer.Lease == nil || offer.Lease.ID != f.delivery.Lease.ID {
		t.Fatal("next explicit poll lost original offer", offer, err)
	}
}
func TestBlindIdleStructuredPollsUseOneCursorWithoutGrowingEmptyReceiptRows(t *testing.T) {
	f := newBlindExecution(t)
	for n := uint64(1); n <= 12; n++ {
		in := blindPoll(t, f, n)
		v, err := f.e.Claim(ctx, f.f.provider, in, in.ClaimKey)
		if err != nil || v.Action != "NO_ORIGINAL_LEASE" {
			t.Fatal(n, v, err)
		}
	}
	var rows, cursors int
	var last int64
	err := db.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM p11.blind_claim_receipts WHERE device_id=$1),(SELECT count(*) FROM p11.blind_claim_cursors WHERE device_id=$1),(SELECT last_sequence FROM p11.blind_claim_cursors WHERE device_id=$1)`, f.f.provider.DeviceID).Scan(&rows, &cursors, &last)
	if err != nil || rows != 0 || cursors != 1 || last != 12 {
		t.Fatal("idle polling grew unbounded retained history", rows, cursors, last, err)
	}
	old := blindPoll(t, f, 1)
	if _, err = f.e.Claim(ctx, f.f.provider, old, old.ClaimKey); err == nil {
		t.Fatal("retired empty key revived")
	}
}
func TestBlindPollCursorCannotSkipSequenceOrChangeCapability(t *testing.T) {
	f := newBlindExecution(t)
	in := blindPoll(t, f, 2)
	if _, err := f.e.Claim(ctx, f.f.provider, in, in.ClaimKey); err == nil {
		t.Fatal("cursor skipped first original poll")
	}
	in = blindPoll(t, f, 1)
	in.Capability = "different_capability"
	if _, err := f.e.Claim(ctx, f.f.provider, in, in.ClaimKey); err == nil {
		t.Fatal("reserved poll key changed capability")
	}
}
func TestBlindBoundPollCursorRetainsOriginalLeaseUntilActualCleanup(t *testing.T) {
	f := newBlindExecution(t)
	f.issue(t)
	in := blindPoll(t, f, 1)
	v, err := f.e.Claim(ctx, f.f.provider, in, in.ClaimKey)
	if err != nil || v.Lease == nil {
		t.Fatal(v, err)
	}
	next := blindPoll(t, f, 2)
	if _, err = f.e.Claim(ctx, f.f.provider, next, next.ClaimKey); err == nil {
		t.Fatal("next poll bypassed unfinished original owner")
	}
	ack := f.report(t, 1, 1, "RUNNING")
	if ack.Lease == nil {
		t.Fatal(ack)
	}
	if ack = f.report(t, 2, ack.Lease.Revision, "CLEANED"); ack.Action != "CLEANED" {
		t.Fatal(ack)
	}
	v, err = f.e.Claim(ctx, f.f.provider, next, next.ClaimKey)
	if err != nil || v.Action != "NO_ORIGINAL_LEASE" {
		t.Fatal("actual cleanup did not release next poll", v, err)
	}
}
func TestBlindPollDirectSQLCannotEraseCursorOrRebindOriginalReceipt(t *testing.T) {
	f := newBlindExecution(t)
	f.issue(t)
	in := blindPoll(t, f, 1)
	if _, err := f.e.Claim(ctx, f.f.provider, in, in.ClaimKey); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `DELETE FROM p11.blind_claim_cursors WHERE device_id=$1`, in.Device); err == nil {
		t.Fatal("original high-water mark erased")
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE p11.blind_claim_receipts SET claim_body_hash=repeat('f',64) WHERE device_id=$1`, in.Device); err == nil {
		t.Fatal("original bound body replaced")
	}
}
