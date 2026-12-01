package integration_test

// SOURCE_ONLY. Disposable native SQL and synthetic public signatures/paid
// receipts only. Opaque fixtures do NOT prove AEAD, private END or real devices.
import (
	"crypto/ed25519"
	"encoding/base64"
	"p11.local/compute/internal/blindtransfer"
	"p11.local/compute/internal/dispatch/device"
	"p11.local/compute/internal/endpointregistry"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/endpointdirectory"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"testing"
)

type blindFixture struct {
	s                     *blindtransfer.Service
	payment               *machinePaymentFixture
	buyer, provider       identity.Principal
	request               blindwire.Prepare
	key                   ed25519.PrivateKey
	sellerKey, receiptKey ed25519.PrivateKey
	call                  blindwire.Call
}

func newBlindFixture(t *testing.T) *blindFixture {
	t.Helper()
	requireDB(t)
	p, _ := directoryBuyer(t)
	offer := testsupport.SeedNativeBlindDesktopOffer(t, ctx, db, ids.New("region"), "P11_CHAT_TEXT_NATIVE_1")
	payment := machineFixtureOfferBuyer(t, offer, &p)
	payment.paidOriginal(t)
	if worked, e := payment.machine.RecoverFundingOne(ctx); e != nil || !worked {
		t.Fatal("synthetic original allocation", worked, e)
	}
	dp, _, _ := signedDevice(t, device.View{ID: offer.Device}, offer.DeviceKey)
	registry := &endpointregistry.Service{DB: db}
	buyerKey := directoryInitial(t, p)
	sellerKey := directoryInitial(t, dp)
	directoryRegister(t, registry, p, buyerKey)
	directoryRegister(t, registry, dp, sellerKey)
	in := blindwire.Prepare{ClientCall: ids.New("original_call"), BuyerRecipient: buyerKey.Bundle.Content.ID, BuyerBundle: buyerKey.Bundle.Hash(), SellerRecipient: sellerKey.Bundle.Content.ID, SellerBundle: sellerKey.Bundle.Hash(), LocalPolicy: ids.New("policy")}
	return &blindFixture{s: &blindtransfer.Service{DB: db, PaymentEnvironment: "SANDBOX"}, payment: payment, buyer: p, provider: dp, request: in, key: buyerKey.Identity, sellerKey: sellerKey.Identity, receiptKey: buyerKey.Receipt}
}
func (f *blindFixture) prepare(t *testing.T) blindwire.Call {
	t.Helper()
	v, e := f.s.Prepare(ctx, f.buyer, f.payment.order.ID, f.request, ids.New("prepare"))
	if e != nil {
		t.Fatal(e)
	}
	f.call = v
	return v
}
func (f *blindFixture) opaque(t *testing.T) ([]byte, cipherwire.Manifest) {
	t.Helper()
	o := f.call.Input
	l, e := o.Limits.Parse("INPUT")
	if e != nil {
		t.Fatal(e)
	}
	pub, e := o.Seller.Content.Bytes("X25519_SEALED_BOX")
	if e != nil {
		t.Fatal(e)
	}
	x := cipherwire.Expected{Context: o.Context, SenderPublic: f.key.Public().(ed25519.PublicKey), RecipientPublic: pub, Limits: l}
	return testsupport.OpaqueCipherObject(t, x, f.key, true)
}
func blindChunk(raw []byte, index int) blindwire.Chunk {
	start := index * blindwire.ChunkBytes
	end := start + blindwire.ChunkBytes
	if end > len(raw) {
		end = len(raw)
	}
	part := raw[start:end]
	return blindwire.Chunk{Index: strconv.Itoa(index), Digest: cipherwire.Hash(part), Ciphertext: base64.RawURLEncoding.EncodeToString(part)}
}
func (f *blindFixture) upload(t *testing.T) ([]byte, cipherwire.Manifest) {
	t.Helper()
	raw, m := f.opaque(t)
	if _, e := f.s.Begin(ctx, f.buyer, f.call.ID, f.call.Input.Context.Object, blindwire.Begin{Manifest: m}); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < blindwire.Chunks(int64(len(raw))); i++ {
		if _, e := f.s.Put(ctx, f.buyer, f.call.ID, f.call.Input.Context.Object, blindChunk(raw, i)); e != nil {
			t.Fatal(e)
		}
	}
	return raw, m
}
func TestBlindPreparationOriginalBudgetAndNoExecutionLease(t *testing.T) {
	f := newBlindFixture(t)
	call := f.prepare(t)
	if call.ID != call.Input.Context.Job || call.Input.Context.Seller != f.provider.UserID || call.Input.Context.Privacy != "PLATFORM_BLIND" || !call.Input.IndependentTrustRequired {
		t.Fatal("original call binding lost", call)
	}
	var jobs, attempts, leases, reservations, locks int
	e := db.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM p11.jobs WHERE id=$1 AND state='INPUT_PENDING'),(SELECT count(*) FROM p11.attempts WHERE job_id=$1 AND state='PREPARED'),(SELECT count(*) FROM p11.execution_leases WHERE job_id=$1),(SELECT count(*) FROM p11.budget_reservations WHERE purpose_ref=$1 AND state='RESERVED'),(SELECT count(*) FROM p11.attempts WHERE job_id=$1 AND resource_lock_generation IS NOT NULL)`, call.ID).Scan(&jobs, &attempts, &leases, &reservations, &locks)
	if e != nil || jobs != 1 || attempts != 1 || leases != 0 || reservations != 1 || locks != 0 {
		t.Fatal("transport preparation granted execution or lost budget", jobs, attempts, leases, reservations, locks, e)
	}
}
func TestBlindOriginalClientCallRecoversAfterDifferentHTTPKeyWithoutAnotherBudget(t *testing.T) {
	f := newBlindFixture(t)
	original := f.prepare(t)
	got, e := f.s.Prepare(ctx, f.buyer, f.payment.order.ID, f.request, ids.New("unknown_retry"))
	if e != nil || got.ID != original.ID || got.Input.Context != original.Input.Context {
		t.Fatal("original client call replaced", got, e)
	}
	changed := f.request
	changed.LocalPolicy = ids.New("different")
	if _, e = f.s.Prepare(ctx, f.buyer, f.payment.order.ID, changed, ids.New("changed")); e == nil {
		t.Fatal("original public intent replaced")
	}
	var count int
	if e = db.Pool.QueryRow(ctx, `SELECT count(*) FROM p11.budget_reservations WHERE purpose_ref=$1`, original.ID).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
}
func TestBlindChunksResumeOriginalBytesAndRejectReplacement(t *testing.T) {
	f := newBlindFixture(t)
	f.prepare(t)
	raw, m := f.opaque(t)
	object := f.call.Input.Context.Object
	if _, e := f.s.Begin(ctx, f.buyer, f.call.ID, object, blindwire.Begin{Manifest: m}); e != nil {
		t.Fatal(e)
	}
	chunk := blindChunk(raw, 1)
	first, e := f.s.Put(ctx, f.buyer, f.call.ID, object, chunk)
	if e != nil || first.NextChunk != "0" {
		t.Fatal(first, e)
	}
	same, e := f.s.Put(ctx, f.buyer, f.call.ID, object, chunk)
	if e != nil || !same.Replayed {
		t.Fatal("original chunk retry", same, e)
	}
	chunk.Ciphertext = base64.RawURLEncoding.EncodeToString(make([]byte, blindwire.ChunkBytes))
	chunk.Digest = cipherwire.Hash(make([]byte, blindwire.ChunkBytes))
	_, e = f.s.Put(ctx, f.buyer, f.call.ID, object, chunk)
	assertCode(t, e, fault.Conflict)
	if _, e = f.s.ReadChunk(ctx, f.provider, f.call.ID, object, "1"); e == nil {
		t.Fatal("partial cipher object became readable")
	}
}
func TestBlindCompleteOpaqueObjectBecomesReadyWithoutPrivateEndOrMeterAuthority(t *testing.T) {
	f := newBlindFixture(t)
	f.prepare(t)
	raw, m := f.upload(t)
	id := f.call.Input.Context.Object
	ready, e := f.s.Seal(ctx, f.buyer, f.call.ID, id, blindwire.Seal{ManifestHash: m.Hash()})
	if e != nil || ready.State != "READY" {
		t.Fatal(ready, e)
	}
	for i := 0; i < blindwire.Chunks(int64(len(raw))); i++ {
		got, e := f.s.ReadChunk(ctx, f.provider, f.call.ID, id, strconv.Itoa(i))
		if e != nil || got != blindChunk(raw, i) {
			t.Fatal("original ciphertext differs", i, e)
		}
	}
	var state string
	var leases, usage int
	e = db.Pool.QueryRow(ctx, `SELECT state,(SELECT count(*) FROM p11.execution_leases WHERE job_id=$1),(SELECT count(*) FROM p11.usage_evidence WHERE job_id=$1) FROM p11.jobs WHERE id=$1`, f.call.ID).Scan(&state, &leases, &usage)
	if e != nil || state != "QUEUED" || leases != 0 || usage != 0 {
		t.Fatal("opaque readiness promoted to private execution or usage", state, leases, usage, e)
	}
}
func TestBlindCurrentEndpointRevocationCutsTransferAndOriginalReplay(t *testing.T) {
	f := newBlindFixture(t)
	f.prepare(t)
	f.upload(t)
	_, e := (&endpointregistry.Service{DB: db}).Revoke(ctx, f.buyer, f.request.BuyerRecipient, endpointdirectory.Revocation{BundleHash: f.request.BuyerBundle}, ids.New("revoke"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.GetCall(ctx, f.buyer, f.call.ID); e == nil {
		t.Fatal("revoked key still grants transfer")
	}
	if _, e = f.s.Prepare(ctx, f.buyer, f.payment.order.ID, f.request, ids.New("recover")); e == nil {
		t.Fatal("original replay resurrected revoked endpoint")
	}
	if _, e = f.s.Revoke(ctx, f.buyer, f.call.ID, blindwire.Revocation{Reason: "BUYER_CANCELED"}); e != nil {
		t.Fatal("withdrawal depended on revoked content key", e)
	}
}
func TestBlindCurrentFundingRevocationCutsAccessButAllowsWithdrawal(t *testing.T) {
	f := newBlindFixture(t)
	f.prepare(t)
	f.upload(t)
	exec(t, `UPDATE p11.evidence SET decision='REVOKED' WHERE id=$1`, f.payment.policy.RefundEvidenceRef)
	if _, e := f.s.GetCall(ctx, f.buyer, f.call.ID); e == nil {
		t.Fatal("revoked current funds allowed transfer")
	}
	if _, e := f.s.Revoke(ctx, f.buyer, f.call.ID, blindwire.Revocation{Reason: "BUYER_CANCELED"}); e != nil {
		t.Fatal(e)
	}
	var chunks int
	var reserved string
	e := db.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM p11.blind_chunks ch JOIN p11.blind_objects ob ON ob.id=ch.object_id WHERE ob.call_id=$1),(SELECT state FROM p11.budget_reservations WHERE purpose_ref=$1)`, f.call.ID).Scan(&chunks, &reserved)
	if e != nil || chunks != 0 || reserved != "RESERVED" {
		t.Fatal("withdrawal released financial obligations or retained cipher payload", chunks, reserved, e)
	}
}
func TestBlindOtherBuyerSellerSessionAndAPIKeyCannotReadOriginalCipher(t *testing.T) {
	f := newBlindFixture(t)
	f.prepare(t)
	other, _ := directoryBuyer(t)
	if _, e := f.s.GetCall(ctx, other, f.call.ID); e == nil {
		t.Fatal("another buyer read original call")
	}
	seller := f.provider
	seller.Kind = identity.UserSession
	if _, e := f.s.GetCall(ctx, seller, f.call.ID); e == nil {
		t.Fatal("seller account replaced device proof")
	}
	buyerKey := f.buyer
	buyerKey.Kind = identity.APIKey
	_, e := f.s.GetCall(ctx, buyerKey, f.call.ID)
	assertCode(t, e, fault.Forbidden)
}
func TestBlindDirectSQLCannotRetargetCallChunkOrRetrofitPlaintextJob(t *testing.T) {
	f := newBlindFixture(t)
	f.prepare(t)
	f.upload(t)
	id := f.call.ID
	for _, sql := range []string{`UPDATE p11.blind_calls SET seller_id=buyer_id WHERE id=$1`, `UPDATE p11.jobs SET blind_call_id=NULL WHERE id=$1`, `DELETE FROM p11.blind_calls WHERE id=$1`, `UPDATE p11.attempts SET recipient_id=NULL WHERE job_id=$1`, `UPDATE p11.blind_chunks SET ciphertext=ciphertext WHERE object_id IN (SELECT id FROM p11.blind_objects WHERE call_id=$1)`} {
		if _, e := db.Pool.Exec(ctx, sql, id); e == nil {
			t.Fatal("original binding was mutable", sql)
		}
	}
}
func TestBlindOriginalInputCannotBeUploadedByReceiverOrOtherBuyer(t *testing.T) {
	f := newBlindFixture(t)
	f.prepare(t)
	raw, m := f.opaque(t)
	id := f.call.Input.Context.Object
	if _, e := f.s.Begin(ctx, f.provider, f.call.ID, id, blindwire.Begin{Manifest: m}); e == nil {
		t.Fatal("receiver started original upload")
	}
	if _, e := f.s.Begin(ctx, f.buyer, f.call.ID, id, blindwire.Begin{Manifest: m}); e != nil {
		t.Fatal(e)
	}
	_, e := f.s.Put(ctx, f.provider, f.call.ID, id, blindChunk(raw, 0))
	assertCode(t, e, fault.Forbidden)
}
func TestBlindMissingChunksAndWrongManifestNeverQueueOriginalJob(t *testing.T) {
	f := newBlindFixture(t)
	f.prepare(t)
	raw, m := f.opaque(t)
	id := f.call.Input.Context.Object
	if _, e := f.s.Begin(ctx, f.buyer, f.call.ID, id, blindwire.Begin{Manifest: m}); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Put(ctx, f.buyer, f.call.ID, id, blindChunk(raw, 0)); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Seal(ctx, f.buyer, f.call.ID, id, blindwire.Seal{ManifestHash: m.Hash()}); e == nil {
		t.Fatal("missing original cipher tail queued work")
	}
	bad := m
	bad.CipherBytes = "128"
	if _, e := f.s.Begin(ctx, f.buyer, f.call.ID, id, blindwire.Begin{Manifest: bad}); e == nil {
		t.Fatal("new manifest replaced original")
	}
	var state string
	if e := db.Pool.QueryRow(ctx, `SELECT state FROM p11.jobs WHERE id=$1`, f.call.ID).Scan(&state); e != nil || state != "INPUT_PENDING" {
		t.Fatal(state, e)
	}
}
func TestBlindTransportPreparationCannotAuthorizeOutputOrRotateOriginalContext(t *testing.T) {
	f := newBlindFixture(t)
	f.prepare(t)
	if _, e := f.s.AuthorizeObject(ctx, f.provider, f.call.ID, blindwire.ObjectRequest{Purpose: "OUTPUT", Delivery: ids.New("delivery")}, ids.New("output")); e == nil {
		t.Fatal("preparation supplied output execution authority")
	}
	control, e := f.s.AuthorizeObject(ctx, f.provider, f.call.ID, blindwire.ObjectRequest{Purpose: "CONTROL"}, ids.New("control"))
	if e != nil {
		t.Fatal(e)
	}
	again, e := f.s.AuthorizeObject(ctx, f.provider, f.call.ID, blindwire.ObjectRequest{Purpose: "CONTROL"}, ids.New("same_control"))
	if e != nil || again.Context != control.Context {
		t.Fatal("original control stream/epoch regenerated", e)
	}
}
