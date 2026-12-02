package integration_test

// CODE_FIRST source definitions only. Native SQL plus synthetic approved
// evidence and RSA2 payment transport is not real money or physical cleanup.
import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"

	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/internal/rental"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/internal/trade"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
)

type cleanupIntegration struct {
	service                 *rental.Service
	offer                   testsupport.Offer
	buyer, device, reviewer identity.Principal
	stopped                 rental.View
	scope                   rentalaccess.CleanupScope
	assertion               rentalaccess.CleanupWrite
}

func cleanupOriginalRental(t *testing.T) cleanupIntegration {
	t.Helper()
	requireDB(t)
	offer := testsupport.SeedNativeRentalOffer(t, ctx, db, ids.New("region"), "openai_nb1")
	payment := machineFixtureOffer(t, offer)
	paid := payment.paidOriginal(t)
	if worked, e := payment.machine.RecoverFundingOne(ctx); e != nil || !worked {
		t.Fatal("original signed funds allocation", worked, e)
	}
	var orderVersion int64
	var raw []byte
	if e := db.Pool.QueryRow(ctx, `SELECT version,contract_snapshot FROM p11.orders WHERE id=$1`, payment.order.ID).Scan(&orderVersion, &raw); e != nil {
		t.Fatal(e)
	}
	var contract trade.Contract
	if json.Unmarshal(raw, &contract) != nil {
		t.Fatal("original rental contract")
	}
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	defer clear(key)
	s, e := rental.NewService(rental.Config{DB: db, PaymentEnvironment: "SANDBOX", Issuer: "cleanup_test_issuer", KeyID: "cleanup_test_key", SigningKey: key, IssuerPins: map[string]ed25519.PublicKey{"cleanup_test_key": pub}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	principal := payment.buyer
	principal.Scopes = append(principal.Scopes, "rental:create", "rental:read", "rental:stop")
	reserved, e := s.Create(ctx, principal, rental.CreateWrite{Order: payment.order.ID, OrderVersion: orderVersion, Device: offer.Device, Environment: contract.Bindings[0].EnvironmentRef, MaximumMS: contract.Spec.DurationMS, Budget: contract.BudgetFen, Disconnect: "STOP_AFTER_GRACE"}, ids.New("reserve"))
	if e != nil {
		t.Fatal(e)
	}
	stopped, e := s.StopSession(ctx, principal, reserved.ID, rental.StopWrite{Expected: reserved.Version, Reason: "BUYER_REQUESTED_STOP"}, ids.New("stop"))
	if e != nil {
		t.Fatal(e)
	}
	device := identity.Principal{UserID: offer.Seller.UserID, Kind: identity.Device, DeviceID: offer.Device, DeviceFingerprint: outbox.Digest(offer.DeviceKey.Public().(ed25519.PublicKey)), Scopes: []string{"device:rental"}, Version: 1}
	context, e := s.CleanupContext(ctx, device, reserved.ID)
	if e != nil {
		t.Fatal(e)
	}
	assertion, e := rentalaccess.SignCleanup(offer.DeviceKey, context.Scope, rentalaccess.CleanupWrite{Expected: context.Version, Generation: context.Scope.Generation, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: strings.Repeat("d", 64), Profile: rentalaccess.CleanupProfile})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = currentOriginalFunds(payment.order.ID, paid.ID, "SANDBOX"); e != nil {
		t.Fatal("original funds were consumed by stop", e)
	}
	return cleanupIntegration{service: s, offer: offer, buyer: principal, device: device, reviewer: financeTestActor(t, "OPERATOR", "rental:cleanup:review"), stopped: stopped, scope: context.Scope, assertion: assertion}
}
func (f cleanupIntegration) report(t *testing.T) (rental.CleanupView, string) {
	t.Helper()
	key := ids.New("cleanup")
	r, e := f.service.RecordCleanup(ctx, f.device, f.stopped.ID, f.assertion, key)
	if e != nil {
		t.Fatal(e)
	}
	return r, key
}
func (f cleanupIntegration) evidence(t *testing.T, report rental.CleanupView) (string, string) {
	t.Helper()
	s := report.Scope
	raw, e := json.Marshal(map[string]string{"profile_id": "P11_RENTAL_CLEANUP_EVIDENCE_1", "session_id": s.Session, "order_id": s.Order, "buyer_id": s.Buyer, "seller_id": s.Seller, "device_id": s.Device, "resource_id": s.Resource, "resource_lock_generation": s.Generation, "environment_revision": s.Environment, "kernel_environment_digest": s.EnvironmentHash, "execution_manifest_hash": s.ExecutionManifestHash, "cleanup_manifest_hash": report.ManifestHash, "report_id": report.ID, "report_digest": report.ReportDigest})
	if e != nil {
		t.Fatal(e)
	}
	refs := []string{ids.New("ev"), ids.New("ev")}
	for i, kind := range []string{"RENTAL_WORK_STOPPED", "RENTAL_RESIDUALS_CLEARED"} {
		exec(t, `INSERT INTO p11.evidence(id,evidence_type,seller_id,device_id,content_ref,digest,scope_snapshot,decision,reviewed_by,valid_from,valid_until) VALUES($1,$2,$3,$4,'SYNTHETIC_NOT_PHYSICAL',repeat('e',64),$5,'APPROVED',$6,clock_timestamp()-interval '1 second',clock_timestamp()+interval '1 hour')`, refs[i], kind, s.Seller, s.Device, raw, f.reviewer.UserID)
	}
	return refs[0], refs[1]
}
func (f cleanupIntegration) physical(t *testing.T, phase string, released bool) {
	t.Helper()
	var p, g string
	var owner *string
	var reservation string
	var held, amount int64
	e := db.Pool.QueryRow(ctx, `SELECT l.phase,l.lock_generation::text,l.owner_session_id,b.state,o.budget_reserved_fen,b.amount_fen FROM p11.resource_locks l JOIN p11.rental_sessions s ON s.resource_id=l.resource_id JOIN p11.orders o ON o.id=s.order_id JOIN p11.budget_reservations b ON b.purpose_ref=s.id AND b.order_id=s.order_id WHERE s.id=$1`, f.stopped.ID).Scan(&p, &g, &owner, &reservation, &held, &amount)
	if e != nil || p != phase || g != f.scope.Generation || (released && owner != nil) || (!released && (owner == nil || *owner != f.stopped.ID)) || reservation != "RESERVED" || held != int64(f.stopped.Budget) || amount != held {
		t.Fatal("cleanup physical release and funds were conflated", p, g, owner, reservation, held, amount, e)
	}
}
func TestRentalCleanupReportIsImmutablePendingAndCannotUnlockOrReleaseBudget(t *testing.T) {
	f := cleanupOriginalRental(t)
	r, key := f.report(t)
	f.physical(t, "CLEANING", false)
	if r.State != "PENDING" || r.PhysicalReleased || r.BudgetReleased || r.Session.Started != nil || r.Session.Charge != nil || r.Session.VerifiedMS != nil || r.Bind(f.scope, f.assertion) != nil {
		t.Fatal("device assertion manufactured success")
	}
	replay, e := f.service.RecordCleanup(ctx, f.device, f.stopped.ID, f.assertion, key)
	if e != nil || !replay.Replayed || replay.ID != r.ID {
		t.Fatal("original cleanup receipt changed", e)
	}
	_, e = f.service.RecordCleanup(ctx, f.device, f.stopped.ID, f.assertion, ids.New("changed"))
	assertCode(t, e, fault.Conflict)
	changed := f.assertion
	changed.ManifestHash = strings.Repeat("f", 64)
	_, e = f.service.RecordCleanup(ctx, f.device, f.stopped.ID, changed, key)
	assertCode(t, e, fault.Forbidden)
	if _, e = db.Pool.Exec(ctx, `UPDATE p11.resource_locks SET phase='FREE',owner_session_id=NULL,expires_at=NULL,version=version+1 WHERE resource_id=$1`, f.scope.Resource); e == nil {
		t.Fatal("self-report released physical owner")
	}
	if _, e = db.Pool.Exec(ctx, `UPDATE p11.rental_cleanup_reports SET cleanup_manifest_hash=repeat('f',64) WHERE id=$1`, r.ID); e == nil {
		t.Fatal("signed report mutated")
	}
}
func TestRentalCleanupRequiresDistinctCurrentIndependentEvidenceBeforeExactPhysicalRelease(t *testing.T) {
	f := cleanupOriginalRental(t)
	r, _ := f.report(t)
	a, b := f.evidence(t, r)
	review := rental.CleanupReviewWrite{Expected: r.Session.Version, Report: r.ID, Decision: "CONFIRMED", Reason: "ORIGINAL_CLEANUP_CORROBORATED", StoppedEvidence: a, ResidualEvidence: b}
	exec(t, `UPDATE p11.evidence SET decision='REVOKED' WHERE id=$1`, b)
	_, e := f.service.ConfirmCleanup(ctx, f.reviewer, f.stopped.ID, review, ids.New("confirm"))
	assertCode(t, e, fault.Conflict)
	f.physical(t, "CLEANING", false)
	exec(t, `UPDATE p11.evidence SET decision='APPROVED' WHERE id=$1`, b)
	independent := f.buyer
	independent.Scopes = append(independent.Scopes, "rental:cleanup:review")
	exec(t, `INSERT INTO p11.role_grants(id,user_id,role_code,scope_ref) VALUES($1,$2,'OPERATOR','self')`, ids.New("role"), independent.UserID)
	_, e = f.service.ConfirmCleanup(ctx, independent, f.stopped.ID, review, ids.New("self"))
	assertCode(t, e, fault.Forbidden)
	key := ids.New("confirm")
	confirmed, e := f.service.ConfirmCleanup(ctx, f.reviewer, f.stopped.ID, review, key)
	if e != nil || confirmed.State != "CONFIRMED" || !confirmed.PhysicalReleased || confirmed.BudgetReleased || confirmed.Bind(f.scope, f.assertion) != nil {
		t.Fatal("independent original cleanup confirmation", e)
	}
	f.physical(t, "FREE", true)
	replay, e := f.service.ConfirmCleanup(ctx, f.reviewer, f.stopped.ID, review, key)
	if e != nil || !replay.Replayed || replay.DecisionID != confirmed.DecisionID {
		t.Fatal("decision replay", e)
	}
	status, e := f.service.CleanupStatus(ctx, f.device, f.stopped.ID)
	if e != nil || status.DecisionID != confirmed.DecisionID || status.Bind(f.scope, f.assertion) != nil {
		t.Fatal("original immutable status", e)
	}
	exec(t, `UPDATE p11.role_grants SET revoked_at=clock_timestamp() WHERE user_id=$1 AND role_code='OPERATOR'`, f.reviewer.UserID)
	if _, e = f.service.ConfirmCleanup(ctx, f.reviewer, f.stopped.ID, review, key); e == nil {
		t.Fatal("revoked reviewer replay bypassed current authority")
	}
}
func TestRentalCleanupRejectionRetainsOwnerAndNewOriginalReportNeedsNewVersion(t *testing.T) {
	f := cleanupOriginalRental(t)
	r, _ := f.report(t)
	rejected, e := f.service.ConfirmCleanup(ctx, f.reviewer, f.stopped.ID, rental.CleanupReviewWrite{Expected: r.Session.Version, Report: r.ID, Decision: "REJECTED", Reason: "ORIGINAL_RESIDUALS_UNRESOLVED"}, ids.New("reject"))
	if e != nil || rejected.State != "REJECTED" || rejected.PhysicalReleased || rejected.BudgetReleased {
		t.Fatal(e)
	}
	f.physical(t, "QUARANTINED", false)
	_, e = f.service.RecordCleanup(ctx, f.device, f.stopped.ID, f.assertion, ids.New("newkey"))
	assertCode(t, e, fault.Conflict)
	context, e := f.service.CleanupContext(ctx, f.device, f.stopped.ID)
	if e != nil || context.Version != rejected.Session.Version {
		t.Fatal(e)
	}
	next := f.assertion
	next.Expected = context.Version
	next, e = rentalaccess.SignCleanup(f.offer.DeviceKey, f.scope, next)
	if e != nil {
		t.Fatal(e)
	}
	reported, e := f.service.RecordCleanup(ctx, f.device, f.stopped.ID, next, ids.New("newreport"))
	if e != nil || reported.ID == r.ID || reported.State != "PENDING" || reported.Session.Version != context.Version+1 {
		t.Fatal("rejection tombstone overwritten or stale report revived", e)
	}
	f.physical(t, "CLEANING", false)
	var count int
	if e = db.Pool.QueryRow(ctx, `SELECT count(*) FROM p11.rental_cleanup_reports WHERE session_id=$1`, f.stopped.ID).Scan(&count); e != nil || count != 2 {
		t.Fatal("original reports lost", count, e)
	}
}
func TestRentalCleanupWrongOriginalSignatureAndLiveContextCannotEnterCleaning(t *testing.T) {
	f := cleanupOriginalRental(t)
	in := f.assertion
	in.Generation = "2"
	_, e := f.service.RecordCleanup(ctx, f.device, f.stopped.ID, in, ids.New("bad"))
	if e == nil {
		t.Fatal("wrong original generation accepted")
	}
	other := f.device
	other.DeviceID = ids.New("other")
	if _, e = f.service.RecordCleanup(ctx, other, f.stopped.ID, f.assertion, ids.New("bad")); e == nil {
		t.Fatal("unrelated device accepted")
	}
	f.physical(t, "STOPPING", false)
}
