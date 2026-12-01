package integration_test

// SOURCE_ONLY. Synthetic signatures/opaque ciphertext and original native SQL.
// No private AEAD, model, GPU, real payment or trusted usage is asserted here.
import (
	"crypto/ed25519"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"testing"
	"time"
)

func runningBlindOutput(t *testing.T) (*blindExecutionFixture, blinddelivery.View, int64) {
	t.Helper()
	f := newBlindExecution(t)
	f.issue(t)
	f.claimOriginal(t)
	ack := f.report(t, 1, 1, "RUNNING")
	if ack.Lease == nil {
		t.Fatal(ack)
	}
	v, err := f.e.ReserveDelivery(ctx, f.f.provider, f.f.call.ID, ids.New("reserve_output"))
	if err != nil {
		t.Fatal(err)
	}
	return f, v, ack.Lease.Revision
}
func uploadBlindOutput(t *testing.T, f *blindExecutionFixture, v blinddelivery.View, seal bool) ([]byte, cipherwire.Manifest) {
	t.Helper()
	o := v.Output
	l, err := o.Limits.Parse("OUTPUT")
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := o.Buyer.Content.Bytes("X25519_SEALED_BOX")
	raw, m := testsupport.OpaqueCipherObject(t, cipherwire.Expected{Context: o.Context, SenderPublic: f.f.sellerKey.Public().(ed25519.PublicKey), RecipientPublic: pub, Limits: l}, f.f.sellerKey, true)
	if _, err = f.f.s.Begin(ctx, f.f.provider, v.Call, o.Context.Object, blindwire.Begin{Manifest: m}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < blindwire.Chunks(int64(len(raw))); i++ {
		if _, err = f.f.s.Put(ctx, f.f.provider, v.Call, o.Context.Object, blindChunk(raw, i)); err != nil {
			t.Fatal(err)
		}
	}
	if seal {
		if _, err = f.f.s.Seal(ctx, f.f.provider, v.Call, o.Context.Object, blindwire.Seal{ManifestHash: m.Hash()}); err != nil {
			t.Fatal(err)
		}
	}
	return raw, m
}
func outputReceipt(t *testing.T, f *blindExecutionFixture, outcome string) blinddelivery.Receipt {
	t.Helper()
	v, err := f.f.s.GetDelivery(ctx, f.f.buyer, f.f.call.ID)
	if err != nil {
		t.Fatal(err)
	}
	r, err := blinddelivery.NewReceipt(v.Output, ids.New("receipt"), outcome, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	r, err = blinddelivery.Sign(r, f.f.receiptKey)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestBlindOutputReservesBeforeEncryptionWithoutPlaceholderDelivery(t *testing.T) {
	f, v, _ := runningBlindOutput(t)
	var count int
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM p11.deliveries WHERE id=$1`, v.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("fake digest delivery exists", count, err)
	}
	same, err := f.e.ReserveDelivery(ctx, f.f.provider, v.Call, ids.New("recover_output"))
	if err != nil || same.ID != v.ID || same.Output.Context != v.Output.Context {
		t.Fatal("output context regenerated", same, err)
	}
	if _, err = f.e.ReserveDelivery(ctx, f.f.buyer, v.Call, ids.New("buyer_output")); err == nil {
		t.Fatal("buyer minted seller output")
	}
	if _, err = f.f.s.AuthorizeObject(ctx, f.f.provider, v.Call, blindwire.ObjectRequest{Purpose: "OUTPUT", Delivery: ids.New("wrong_delivery")}, ids.New("wrong_output")); err == nil {
		t.Fatal("different original delivery accepted")
	}
}
func TestBlindOutputSealAtomicallyRegistersRealCipherAssetEnvelopeAndDelivery(t *testing.T) {
	f, v, _ := runningBlindOutput(t)
	raw, m := uploadBlindOutput(t, f, v, true)
	ready, err := f.f.s.GetDelivery(ctx, f.f.buyer, v.Call)
	if err != nil || ready.State != "READY" || ready.Asset == "" || ready.Envelope == "" {
		t.Fatal(ready, err)
	}
	var manifest, digest, visibility, recipient string
	var size int64
	err = db.Pool.QueryRow(ctx, `SELECT d.manifest_hash,a.storage_digest,a.visibility,e.recipient_id,a.bytes FROM p11.deliveries d JOIN p11.blind_delivery_intents i ON i.id=d.id JOIN p11.assets a ON a.id=i.asset_id JOIN p11.envelopes e ON e.id=i.envelope_id WHERE d.id=$1`, v.ID).Scan(&manifest, &digest, &visibility, &recipient, &size)
	if err != nil || manifest != m.Hash() || digest != m.CipherHash || visibility != "CIPHERTEXT" || recipient != v.Output.Buyer.Content.ID || size != int64(len(raw)) {
		t.Fatal("original complete wire not retained", err)
	}
	if _, err = f.f.s.Seal(ctx, f.f.provider, v.Call, v.Output.Context.Object, blindwire.Seal{ManifestHash: m.Hash()}); err != nil {
		t.Fatal("exact seal recovery", err)
	}
}
func TestBlindOutputCannotPublishMissingTailOrWrongOriginalManifest(t *testing.T) {
	f, v, _ := runningBlindOutput(t)
	o := v.Output
	l, _ := o.Limits.Parse("OUTPUT")
	pub, _ := o.Buyer.Content.Bytes("X25519_SEALED_BOX")
	raw, m := testsupport.OpaqueCipherObject(t, cipherwire.Expected{Context: o.Context, SenderPublic: f.f.sellerKey.Public().(ed25519.PublicKey), RecipientPublic: pub, Limits: l}, f.f.sellerKey, true)
	if _, err := f.f.s.Begin(ctx, f.f.provider, v.Call, o.Context.Object, blindwire.Begin{Manifest: m}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.f.s.Put(ctx, f.f.provider, v.Call, o.Context.Object, blindChunk(raw, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.f.s.Seal(ctx, f.f.provider, v.Call, o.Context.Object, blindwire.Seal{ManifestHash: cipherwire.Hash([]byte("different original manifest"))}); err == nil {
		t.Fatal("different original manifest published")
	}
	if _, err := f.f.s.Seal(ctx, f.f.provider, v.Call, o.Context.Object, blindwire.Seal{ManifestHash: m.Hash()}); err == nil {
		t.Fatal("partial output published")
	}
	var count int
	_ = db.Pool.QueryRow(ctx, `SELECT count(*) FROM p11.deliveries WHERE id=$1`, v.ID).Scan(&count)
	if count != 0 {
		t.Fatal("partial delivery persisted")
	}
}
func TestBlindOutputSurvivesOriginalComputeCleanupAndNaturalCallExpiry(t *testing.T) {
	f, v, revision := runningBlindOutput(t)
	uploadBlindOutput(t, f, v, true)
	if ack := f.report(t, 2, revision, "CLEANED"); ack.Action != "CLEANED" {
		t.Fatal(ack)
	}
	exec(t, `UPDATE p11.blind_calls SET state='EXPIRED' WHERE id=$1`, v.Call)
	if _, err := f.f.s.GetDelivery(ctx, f.f.buyer, v.Call); err != nil {
		t.Fatal("produced output lost after compute cleanup", err)
	}
	if _, err := f.f.s.ReadChunk(ctx, f.f.buyer, v.Call, v.Output.Context.Object, "0"); err != nil {
		t.Fatal("original output grace lost", err)
	}
	if _, err := f.f.s.RetireExpired(ctx, 32); err != nil {
		t.Fatal(err)
	}
	if _, err := f.f.s.ReadChunk(ctx, f.f.buyer, v.Call, v.Output.Context.Object, "0"); err != nil {
		t.Fatal("retirement erased unexpired output", err)
	}
	var job, budget string
	err := db.Pool.QueryRow(ctx, `SELECT j.state,b.state FROM p11.jobs j JOIN p11.budget_reservations b ON b.purpose_ref=j.id WHERE j.id=$1`, v.Call).Scan(&job, &budget)
	if err != nil || job != "WAITING_BUYER" || budget != "RESERVED" {
		t.Fatal(job, budget, err)
	}
}
func TestBlindReservedOutputMayFinishAfterCleanupWithoutReacquiringGPU(t *testing.T) {
	f, v, revision := runningBlindOutput(t)
	if ack := f.report(t, 2, revision, "CLEANED"); ack.Action != "CLEANED" {
		t.Fatal(ack)
	}
	exec(t, `UPDATE p11.blind_calls SET state='EXPIRED' WHERE id=$1`, v.Call)
	uploadBlindOutput(t, f, v, true)
	var phase string
	var owner *string
	err := db.Pool.QueryRow(ctx, `SELECT phase,owner_attempt_id FROM p11.resource_locks WHERE resource_id=$1`, f.delivery.Lease.Resource).Scan(&phase, &owner)
	if err != nil || phase != "FREE" || owner != nil {
		t.Fatal("transport reacquired compute", phase, owner, err)
	}
}
func TestBlindReadReceiptIsOriginalFinalAndNeverBusinessAcceptance(t *testing.T) {
	f, v, _ := runningBlindOutput(t)
	uploadBlindOutput(t, f, v, true)
	r := outputReceipt(t, f, "READ_COMPLETE")
	key := ids.New("read_receipt")
	first, err := f.f.s.RecordReadReceipt(ctx, f.f.buyer, v.Call, r, key)
	if err != nil || first.State != "READ_COMPLETE" {
		t.Fatal(first, err)
	}
	same, err := f.f.s.RecordReadReceipt(ctx, f.f.buyer, v.Call, r, key)
	if err != nil || !same.Replayed || same.Receipt == nil || *same.Receipt != r {
		t.Fatal("original receipt recovery", same, err)
	}
	other := outputReceipt(t, f, "REJECTED")
	if _, err = f.f.s.RecordReadReceipt(ctx, f.f.buyer, v.Call, other, ids.New("different_receipt")); err == nil {
		t.Fatal("final receipt replaced")
	}
	var count int
	var job, budget string
	var accepted *string
	err = db.Pool.QueryRow(ctx, `SELECT j.state,j.accepted_delivery_id,b.state,(SELECT count(*) FROM p11.acceptances WHERE job_id=j.id) FROM p11.jobs j JOIN p11.budget_reservations b ON b.purpose_ref=j.id WHERE j.id=$1`, v.Call).Scan(&job, &accepted, &budget, &count)
	if err != nil || job != "WAITING_BUYER" || accepted != nil || budget != "RESERVED" || count != 0 {
		t.Fatal("private read claim became paid acceptance", job, budget, count, err)
	}
}
func TestBlindOutputRevocationCutsProducedCipherWithoutReleasingFunds(t *testing.T) {
	f, v, _ := runningBlindOutput(t)
	uploadBlindOutput(t, f, v, true)
	if _, err := f.f.s.Revoke(ctx, f.f.buyer, v.Call, blindwire.Revocation{Reason: "BUYER_CANCELED"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.f.s.ReadChunk(ctx, f.f.buyer, v.Call, v.Output.Context.Object, "0"); err == nil {
		t.Fatal("revoked output still readable")
	}
	var state string
	if err := db.Pool.QueryRow(ctx, `SELECT a.state FROM p11.assets a JOIN p11.blind_delivery_intents i ON i.asset_id=a.id WHERE i.id=$1`, v.ID).Scan(&state); err != nil || state != "DELETED" {
		t.Fatal("original cipher asset retirement not committed", state, err)
	}
	if _, err := f.f.s.RecordReadReceipt(ctx, f.f.provider, v.Call, blinddelivery.Receipt{}, ids.New("seller_receipt")); err == nil {
		t.Fatal("seller signed buyer claim")
	}
}
func TestBlindOutputDirectSQLCannotRetargetOrPromotePrivateReadIntoTrade(t *testing.T) {
	f, v, _ := runningBlindOutput(t)
	uploadBlindOutput(t, f, v, true)
	queries := []string{`UPDATE p11.blind_delivery_intents SET output_object_id='object_other' WHERE id=$1`, `UPDATE p11.deliveries SET manifest_hash=repeat('f',64) WHERE id=$1`, `UPDATE p11.blind_delivery_intents SET state='READ_COMPLETE' WHERE id=$1`, `UPDATE p11.jobs SET state='ACCEPTED',accepted_delivery_id=$1 WHERE id=(SELECT call_id FROM p11.blind_delivery_intents WHERE id=$1)`}
	for _, query := range queries {
		if _, err := db.Pool.Exec(ctx, query, v.ID); err == nil {
			t.Fatal("original output constraint bypassed", query)
		}
	}
}
func TestBlindOutputOtherBuyerAndSellerSessionCannotRetrieveOriginalResult(t *testing.T) {
	f, v, _ := runningBlindOutput(t)
	uploadBlindOutput(t, f, v, true)
	other, _ := directoryBuyer(t)
	for _, p := range []identity.Principal{other, {Kind: identity.UserSession, UserID: f.f.provider.UserID}} {
		if _, err := f.f.s.GetDelivery(ctx, p, v.Call); err == nil {
			t.Fatal("unrelated principal read original output")
		}
	}
}
func TestBlindProducedOutputRemainsRetrievableAfterFundingQualificationCloses(t *testing.T) {
	f, v, _ := runningBlindOutput(t)
	uploadBlindOutput(t, f, v, true)
	exec(t, `UPDATE p11.evidence SET decision='REVOKED' WHERE id=$1`, f.f.payment.policy.RefundEvidenceRef)
	if _, err := f.f.s.ReadChunk(ctx, f.f.buyer, v.Call, v.Output.Context.Object, "0"); err != nil {
		t.Fatal("produced immutable output requires a new sale", err)
	}
	if _, err := f.f.s.GetCall(ctx, f.f.buyer, v.Call); err == nil {
		t.Fatal("compute authority reopened by output entitlement")
	}
}
func TestBlindUnclaimedOrUnstartedExecutionCannotReserveOutput(t *testing.T) {
	f := newBlindExecution(t)
	f.issue(t)
	if _, err := f.e.ReserveDelivery(ctx, f.f.provider, f.f.call.ID, ids.New("unclaimed_output")); err == nil {
		t.Fatal("unclaimed lease reserved output")
	}
	f.claimOriginal(t)
	if _, err := f.e.ReserveDelivery(ctx, f.f.provider, f.f.call.ID, ids.New("unstarted_output")); err == nil {
		t.Fatal("metadata claim reserved output without running report")
	}
}
