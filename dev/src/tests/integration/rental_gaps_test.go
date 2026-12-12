package integration_test

// CODE_FIRST/NOT_RUN. Synthetic signatures/native SQL transactions only.
import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/rental"
	"p11.local/compute/shared/ids"
	"strings"
	"testing"
)

type originalGapFixture struct {
	f                   rentalFixture
	authority, reviewer identity.Principal
	source              rm.Source
	key                 ed25519.PrivateKey
	stopped             rental.View
	gap                 rm.GapContext
}

func stoppedGapFixture(t *testing.T, prequalify bool) originalGapFixture {
	t.Helper()
	requireDB(t)
	authority := financeTestActor(t, "METER_AUTHORITY", "rental:meter:submit")
	reviewer := financeTestActor(t, "METER_REVIEWER", "rental:meter:review")
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { clear(key) })
	var source rm.Source
	f := newRentalFixtureWithMeter(t, "SETTLED", "SANDBOX", func(c *rental.Config) {
		ready := c.ReadinessSources[0]
		source = rm.Source{Profile: rm.SourceProfile, ID: ids.New("source"), KeyID: ids.New("meterkey"), Authority: authority.UserID, Reviewer: reviewer.UserID, Evidence: ids.New("meterevidence"), PublicKey: base64.RawURLEncoding.EncodeToString(pub), DevicePublicKey: ready.DevicePublicKey, Resource: ready.Resource, PhysicalHash: ready.PhysicalHash, EnvironmentHash: ready.EnvironmentHash, Method: rm.GapMethod, ValidFrom: ready.ValidFrom, ValidUntil: ready.ValidUntil}
		raw, _ := json.Marshal(source.ApprovalScope())
		source.EvidenceHash = av.Digest(raw)
		c.MeterSources = []rm.Source{source}
	})
	v := f.reserve(t)
	prepared, e := f.s.ClaimPreparation(ctx, f.device, v.ID, rental.PreparationWrite{Expected: v.Version}, ids.New("prepare"))
	if e != nil {
		t.Fatal(e)
	}
	connection, ready := f.proofs(t, v.ID, f.f.Seller.UserID, "RENTAL_DEVICE_READY")
	deviceReady, e := f.s.DeviceReady(ctx, f.device, v.ID, rental.DeviceReadyWrite{Expected: prepared.Session.Version, Environment: f.in.Environment, Generation: prepared.Generation, Connection: connection, Readiness: ready}, ids.New("ready"))
	if e != nil {
		t.Fatal(e)
	}
	qualify := func() {
		app, e := f.s.ApplyIntervalSource(ctx, authority, v.ID, rental.IntervalSourceApplyWrite{SourceHash: source.Digest(), QualificationRecord: ids.New("qualification"), QualificationHash: strings.Repeat("a", 64), MethodConfirmed: true}, ids.New("sourceapply"))
		if e != nil {
			t.Fatal(e)
		}
		_, e = f.s.ReviewIntervalSource(ctx, reviewer, source.Digest(), rental.IntervalSourceReviewWrite{Expected: app.Version, SourceHash: source.Digest(), Decision: "APPROVED", Reason: "INDEPENDENT_METHOD_QUALIFIED", QualificationReviewed: true}, ids.New("sourcereview"))
		if e != nil {
			t.Fatal(e)
		}
	}
	if prequalify {
		qualify()
	}
	connection, ready = f.proofs(t, v.ID, f.p.UserID, "RENTAL_BUYER_READY")
	active, e := f.s.ConfirmReady(ctx, f.p, v.ID, rental.ReadyWrite{Expected: deviceReady.Version, Environment: f.in.Environment, Connection: connection, Readiness: ready, Budget: f.in.Budget}, ids.New("buyerready"))
	if e != nil {
		t.Fatal(e)
	}
	stopped, e := f.s.Stop(ctx, f.p, v.ID, rental.StopWrite{Expected: active.Version, Reason: "BUYER_REQUEST"}, ids.New("stop"))
	if e != nil {
		t.Fatal(e)
	}
	if !prequalify {
		qualify()
	}
	page, e := f.s.ListGapContexts(ctx, f.p, v.ID, "")
	if e != nil || len(page.Items) != 1 || page.Items[0].Count != "0" || page.Next != nil {
		t.Fatal("whole original unreported window", page, e)
	}
	return originalGapFixture{f, authority, reviewer, source, key, stopped, page.Items[0]}
}
func (f originalGapFixture) sign(t *testing.T, state string) rm.GapBundle {
	t.Helper()
	g := f.gap
	owner, endpoint := "ORIGINAL_OWNER_VERIFIED", "ENDPOINT_UNAVAILABLE"
	if state == "UNKNOWN" {
		owner, endpoint = "UNRESOLVED", "UNRESOLVED"
	}
	record := rm.GapRecord{Profile: rm.GapRecordProfile, ID: ids.New("gaprecord"), Authority: f.authority.UserID, ContextHash: g.Digest(), Recorded: g.Ends, Segments: []rm.MeasurementSegment{{Segment: rm.Segment{Begins: g.Begins, Ends: g.Ends, State: state}, Owner: owner, OwnerRecord: ids.New("ownerrecord"), OwnerHash: strings.Repeat("b", 64), Endpoint: endpoint, EndpointRecord: ids.New("endpointrecord"), EndpointHash: strings.Repeat("c", 64)}}}
	raw, _ := json.Marshal(record)
	statement, e := rm.SignGap(f.key, f.source, rm.GapStatement{ID: ids.New("gapverification"), Context: g, Record: record.ID, RecordHash: av.Digest(raw), Recorded: record.Recorded, Segments: []rm.Segment{record.Segments[0].Segment}})
	if e != nil {
		t.Fatal(e)
	}
	return rm.GapBundle{Statement: statement, Record: record}
}
func (f originalGapFixture) submit(t *testing.T, state string) rm.GapView {
	t.Helper()
	v, e := f.f.s.SubmitGapVerification(ctx, f.authority, f.stopped.ID, f.sign(t, state), ids.New("gapsubmit"))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func (f originalGapFixture) approve(t *testing.T, v rm.GapView) rm.GapView {
	t.Helper()
	v, e := f.f.s.ReviewGapVerification(ctx, f.reviewer, v.ID, rental.GapReviewWrite{Expected: 1, BundleHash: v.BundleHash, Decision: "APPROVED", Reason: "INDEPENDENT_GAP_FAULT_RECORDS_REVIEWED", Reviewed: true}, ids.New("gapreview"), false)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestGapFaultOriginalPrequalificationReviewThenBuyerKnownZeroKeepsPhysicalOwner(t *testing.T) {
	f := stoppedGapFixture(t, true)
	pending := f.submit(t, "FAULT")
	before, e := f.f.s.CalculateMeter(ctx, f.f.p, f.stopped.ID, rental.MeterCalculateWrite{Expected: f.stopped.Version}, ids.New("calculate"))
	if e != nil || before.Summary.Charge != nil || before.Summary.Status != "AWAITING_INDEPENDENT_EVIDENCE" {
		t.Fatal("pending gap changed amount", before, e)
	}
	approved := f.approve(t, pending)
	bill, e := f.f.s.CalculateMeter(ctx, f.f.p, f.stopped.ID, rental.MeterCalculateWrite{Expected: f.stopped.Version}, ids.New("calculate"))
	if e != nil || bill.Summary.Status != "PENDING_BUYER" || bill.Summary.AvailableNS != "0" || bill.Summary.UnknownNS != "0" || bill.Summary.UnreportedNS != "0" || bill.Summary.Charge == nil || *bill.Summary.Charge != 0 || bill.Summary.GapQualified == nil || *bill.Summary.GapQualified != 1 {
		t.Fatal("original gap fault not reconciled", bill, e)
	}
	page, e := f.f.s.ListMeterGaps(ctx, f.f.p, f.stopped.ID, bill.ID, "")
	if e != nil || len(page.Items) != 1 || page.Items[0].Verification != approved.ID || !page.Items[0].Eligible {
		t.Fatal("original gap item archive", page, e)
	}
	decision, e := f.f.s.DecideMeter(ctx, f.f.p, f.stopped.ID, originalMeterDecision(bill, true), ids.New("accept"))
	if e != nil || decision.Settlement == nil || decision.Settlement.Gross != 0 || decision.Settlement.RefundDue != f.f.in.Budget {
		t.Fatal("original buyer known zero", decision, e)
	}
	projected, err := f.f.s.Get(ctx, f.f.p, f.stopped.ID)
	if err != nil || projected.Charge == nil || *projected.Charge != 0 || projected.VerifiedMS == nil || *projected.VerifiedMS != 0 {
		t.Fatal("qualified zero must not be omitted", projected, err)
	}
	var owner, phase string
	if e = db.Pool.QueryRow(ctx, `SELECT owner_session_id,phase FROM p11.resource_locks WHERE resource_id=$1`, f.f.f.Resource).Scan(&owner, &phase); e != nil || owner != f.stopped.ID || phase == "FREE" {
		t.Fatal("gap billing released physical owner", e, owner, phase)
	}
}
func TestGapOriginalKeyRecoveryNeverCreatesSecondRecordOrDecision(t *testing.T) {
	f := stoppedGapFixture(t, true)
	bundle := f.sign(t, "FAULT")
	key := ids.New("gapsubmit")
	first, e := f.f.s.SubmitGapVerification(ctx, f.authority, f.stopped.ID, bundle, key)
	if e != nil {
		t.Fatal(e)
	}
	again, e := f.f.s.SubmitGapVerification(ctx, f.authority, f.stopped.ID, bundle, key)
	if e != nil || !again.Replayed || again.ID != first.ID {
		t.Fatal("exact original gap receipt", again, e)
	}
	in := rental.GapReviewWrite{Expected: 1, BundleHash: first.BundleHash, Decision: "APPROVED", Reason: "INDEPENDENT_GAP_FAULT_RECORDS_REVIEWED", Reviewed: true}
	reviewKey := ids.New("gapreview")
	decision, e := f.f.s.ReviewGapVerification(ctx, f.reviewer, first.ID, in, reviewKey, false)
	if e != nil {
		t.Fatal(e)
	}
	again, e = f.f.s.ReviewGapVerification(ctx, f.reviewer, first.ID, in, reviewKey, false)
	if e != nil || !again.Replayed || again.Version != decision.Version {
		t.Fatal("original gap decision recovery", again, e)
	}
	if _, e = f.f.s.SubmitGapVerification(ctx, f.authority, f.stopped.ID, bundle, ids.New("newkey")); e == nil {
		t.Fatal("same gap identity accepted another key")
	}
}
func TestGapSourceApprovedAfterMissingPeriodCannotRetroactivelyQualify(t *testing.T) {
	f := stoppedGapFixture(t, false)
	if _, e := f.f.s.SubmitGapVerification(ctx, f.authority, f.stopped.ID, f.sign(t, "FAULT"), ids.New("submit")); e == nil {
		t.Fatal("post-period source approval admitted")
	}
}
func TestGapWithdrawalInvalidatesUnacceptedBillAndRestoresUnknown(t *testing.T) {
	f := stoppedGapFixture(t, true)
	v := f.approve(t, f.submit(t, "FAULT"))
	bill, e := f.f.s.CalculateMeter(ctx, f.f.p, f.stopped.ID, rental.MeterCalculateWrite{Expected: f.stopped.Version}, ids.New("calculate"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.f.s.ReviewGapVerification(ctx, f.reviewer, v.ID, rental.GapReviewWrite{Expected: 2, BundleHash: v.BundleHash, Decision: "REVOKED", Reason: "GAP_RECORD_QUALIFICATION_WITHDRAWN"}, ids.New("revoke"), true)
	if e != nil {
		t.Fatal(e)
	}
	historical, e := f.f.s.GetMeterStatement(ctx, f.f.p, f.stopped.ID, bill.ID)
	if e != nil || historical.OriginalCurrent || historical.CalculationHash != bill.CalculationHash {
		t.Fatal("gap revocation lost history/currentness", e)
	}
	if _, e = f.f.s.DecideMeter(ctx, f.f.p, f.stopped.ID, originalMeterDecision(bill, true), ids.New("accept")); e == nil {
		t.Fatal("revoked gap accepted")
	}
	fresh, e := f.f.s.CalculateMeter(ctx, f.f.p, f.stopped.ID, rental.MeterCalculateWrite{Expected: f.stopped.Version}, ids.New("newcalculation"))
	if e != nil || fresh.Summary.Charge != nil || fresh.Summary.Refund != nil || fresh.Summary.UnknownNS == "0" || *fresh.Summary.GapQualified != 0 {
		t.Fatal("revoked gap inferred zero", fresh, e)
	}
}
func TestGapIncompleteEvidenceKeepsFullBudgetAndReviewerSeparation(t *testing.T) {
	f := stoppedGapFixture(t, true)
	v := f.submit(t, "UNKNOWN")
	in := rental.GapReviewWrite{Expected: 1, BundleHash: v.BundleHash, Decision: "APPROVED", Reason: "INDEPENDENT_GAP_FAULT_RECORDS_REVIEWED", Reviewed: true}
	for _, actor := range []identity.Principal{f.authority, f.f.p, f.f.device, f.f.f.Seller} {
		if _, e := f.f.s.ReviewGapVerification(ctx, actor, v.ID, in, ids.New("review"), false); e == nil {
			t.Fatal("non-independent original reviewer admitted")
		}
	}
	f.approve(t, v)
	bill, e := f.f.s.CalculateMeter(ctx, f.f.p, f.stopped.ID, rental.MeterCalculateWrite{Expected: f.stopped.Version}, ids.New("calculate"))
	if e != nil || bill.Summary.UnknownNS == "0" || bill.Summary.Charge != nil || bill.Summary.VerifiedMS != nil || bill.Summary.Refund != nil {
		t.Fatal("unresolved gap erased", e)
	}
	if _, e = f.f.s.DecideMeter(ctx, f.f.p, f.stopped.ID, originalMeterDecision(bill, true), ids.New("accept")); e == nil {
		t.Fatal("unknown gap accepted")
	}
	var state string
	if e = db.Pool.QueryRow(ctx, `SELECT state FROM p11.budget_reservations WHERE purpose_ref=$1`, f.stopped.ID).Scan(&state); e != nil || state != "RESERVED" {
		t.Fatal("unknown gap budget changed", e, state)
	}
}
func TestGapReadCursorsAndImmutableArchivesRejectCrossOwnerMutation(t *testing.T) {
	f := stoppedGapFixture(t, true)
	v := f.submit(t, "FAULT")
	if _, e := f.f.s.GetGapVerification(ctx, user(t), f.stopped.ID, v.ID); e == nil {
		t.Fatal("cross-owner gap read")
	}
	for _, after := range []string{"00", "-1", "65537"} {
		if _, e := f.f.s.ListGapContexts(ctx, f.f.p, f.stopped.ID, after); e == nil {
			t.Fatal("invalid gap cursor", after)
		}
	}
	e := db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `UPDATE p11.rental_gap_verifications SET submitted_at=submitted_at+interval '1 second' WHERE id=$1`, v.ID)
		return e
	})
	if e == nil {
		t.Fatal("gap original archive rewritten")
	}
	page, e := f.f.s.ListGapVerifications(ctx, f.reviewer, f.stopped.ID, "")
	if e != nil || len(page.Items) != 1 || page.Items[0].ID != v.ID {
		t.Fatal("original gap history page", page, e)
	}
}
