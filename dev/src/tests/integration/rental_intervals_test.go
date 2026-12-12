package integration_test

// CODE_FIRST / NOT_RUN. Disposable native-SQL fixtures only. Synthetic signed
// independent records do not qualify a physical meter, hardware or payment.
import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/rental"
	"p11.local/compute/shared/ids"
)

type intervalFixture struct {
	rental              rentalFixture
	authority, reviewer identity.Principal
	source              rm.Source
	key                 ed25519.PrivateKey
	pins                *rentalaccess.Verifier
	candidate           av.Report
	bundle              rm.Bundle
	application         rental.IntervalSourceApplication
}

func intervalOriginal(t *testing.T, qualifyBefore bool) intervalFixture {
	return intervalOriginalMethod(t, qualifyBefore, rm.Method)
}
func intervalOriginalMethod(t *testing.T, qualifyBefore bool, method string) intervalFixture {
	t.Helper()
	requireDB(t)
	authority := financeTestActor(t, "METER_AUTHORITY", "rental:meter:submit")
	reviewer := financeTestActor(t, "METER_REVIEWER", "rental:meter:review")
	public, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { clear(key) })
	var source rm.Source
	var pins *rentalaccess.Verifier
	f := newRentalFixtureWithMeter(t, "SETTLED", "SANDBOX", func(c *rental.Config) {
		ready := c.ReadinessSources[0]
		source = rm.Source{Profile: rm.SourceProfile, ID: ids.New("metersource"), KeyID: ids.New("meterkey"), Authority: authority.UserID, Reviewer: reviewer.UserID, Evidence: ids.New("meterevidence"), PublicKey: base64.RawURLEncoding.EncodeToString(public), DevicePublicKey: ready.DevicePublicKey, Resource: ready.Resource, PhysicalHash: ready.PhysicalHash, EnvironmentHash: ready.EnvironmentHash, Method: method, ValidFrom: ready.ValidFrom, ValidUntil: ready.ValidUntil}
		raw, _ := json.Marshal(source.ApprovalScope())
		source.EvidenceHash = av.Digest(raw)
		c.MeterSources = []rm.Source{source}
		var e error
		pins, e = rentalaccess.NewVerifier(c.IssuerPins)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(pins.Close)
	})
	active := f.activate(t)
	result := intervalFixture{rental: f, authority: authority, reviewer: reviewer, source: source, key: key, pins: pins}
	qualify := func() {
		app, e := f.s.ApplyIntervalSource(ctx, authority, active.ID, rental.IntervalSourceApplyWrite{SourceHash: source.Digest(), QualificationRecord: ids.New("qualification"), QualificationHash: strings.Repeat("a", 64), MethodConfirmed: true}, ids.New("meterapply"))
		if e != nil {
			t.Fatal("source apply", e)
		}
		if app.State != "PENDING" || app.SourceCurrent {
			t.Fatal("source application self-approved")
		}
		app, e = f.s.ReviewIntervalSource(ctx, reviewer, source.Digest(), rental.IntervalSourceReviewWrite{Expected: 1, SourceHash: source.Digest(), Decision: "APPROVED", Reason: "INDEPENDENT_METHOD_QUALIFIED", QualificationReviewed: true}, ids.New("meterreview"))
		if e != nil || app.State != "APPROVED" {
			t.Fatal("independent source review", e)
		}
		result.application = app
	}
	if qualifyBefore {
		qualify()
	}
	controlRequest, _ := rentalControlGrant(t, f, active)
	controlReply, e := f.s.ConfirmControl(ctx, f.device, active.ID, controlRequest, ids.New("control"))
	if e != nil {
		t.Fatal(e)
	}
	var control rentalaccess.Control
	if json.Unmarshal(controlReply.Receipt, &control) != nil || control.Decision != "ALLOW" {
		t.Fatal("original ALLOW")
	}
	begin, _ := rentalaccess.ReadyTimestamp(control.Issued)
	end := begin.Add(time.Millisecond)
	wait, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		var now time.Time
		if e = db.Pool.QueryRow(wait, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			t.Fatal(e)
		}
		if !now.Before(end) {
			break
		}
		select {
		case <-wait.Done():
			t.Fatal(wait.Err())
		case <-ticker.C:
		}
	}
	var stateRaw []byte
	if e = db.Pool.QueryRow(ctx, `SELECT authority_snapshot FROM p11.rental_sessions WHERE id=$1`, active.ID).Scan(&stateRaw); e != nil {
		t.Fatal(e)
	}
	var state rental.Session
	if json.Unmarshal(stateRaw, &state) != nil {
		t.Fatal("original session")
	}
	c := state.Contract
	scope := rentalaccess.CleanupScope{Session: state.ID, Order: c.Order, Buyer: c.Buyer, Seller: c.Seller, Device: c.Device, Resource: c.Resource, Generation: state.Generation, Environment: c.Environment, EnvironmentHash: c.EnvironmentHash, ExecutionManifestHash: c.ManifestHash}
	candidate, e := av.Sign(f.f.DeviceKey, av.Report{ID: ids.New("interval"), Scope: scope, Local: "1", PhysicalHash: source.PhysicalHash, ApprovalHash: strings.Repeat("d", 64), Capture: ids.New("capture"), Sequence: "1", PreviousHash: strings.Repeat("0", 64), Begins: begin.Format(time.RFC3339Nano), Ends: end.Format(time.RFC3339Nano), MonotonicBeginUS: "0", MonotonicEndUS: "1000", Samples: 2, MaximumGapUS: 1000, Control: control})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.RecordAvailability(ctx, f.device, active.ID, candidate, ids.New("candidate")); e != nil {
		t.Fatal(e)
	}
	result.candidate = candidate
	if !qualifyBefore {
		qualify()
	}
	result.bundle = result.sign(t, candidate, "AVAILABLE")
	return result
}
func (f intervalFixture) sign(t *testing.T, r av.Report, state string) rm.Bundle {
	t.Helper()
	raw, _ := json.Marshal(r)
	m := rm.Measurement{Profile: rm.MeasurementProfile, ID: ids.New("measurement"), Authority: f.authority.UserID, Interval: r.ID, ReportHash: av.Digest(raw), Recorded: r.Ends}
	owner, endpoint := "ORIGINAL_OWNER_VERIFIED", "BOUNDED_ENDPOINT_AVAILABLE"
	if state == "FAULT" {
		endpoint = "ENDPOINT_UNAVAILABLE"
	}
	if state == "UNKNOWN" {
		owner = "UNRESOLVED"
	}
	m.Segments = []rm.MeasurementSegment{{Segment: rm.Segment{Begins: r.Begins, Ends: r.Ends, State: state}, Owner: owner, OwnerRecord: ids.New("ownerrecord"), OwnerHash: strings.Repeat("b", 64), Endpoint: endpoint, EndpointRecord: ids.New("endpointrecord"), EndpointHash: strings.Repeat("c", 64)}}
	raw, _ = json.Marshal(m)
	statement, e := rm.Sign(f.key, f.source, r, f.pins, rm.Statement{ID: ids.New("verification"), Scope: r.Scope, Interval: r.ID, ReportHash: m.ReportHash, Record: m.ID, RecordHash: av.Digest(raw), Recorded: m.Recorded, Segments: []rm.Segment{m.Segments[0].Segment}})
	if e != nil {
		t.Fatal(e)
	}
	return rm.Bundle{Statement: statement, Measurement: m}
}
func (f intervalFixture) submit(t *testing.T) rm.View {
	t.Helper()
	v, e := f.rental.s.SubmitIntervalVerification(ctx, f.authority, f.candidate.Scope.Session, f.bundle, ids.New("iversubmit"))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func (f intervalFixture) review(t *testing.T, v rm.View) rm.View {
	t.Helper()
	v, e := f.rental.s.ReviewIntervalVerification(ctx, f.reviewer, v.ID, rental.IntervalReviewWrite{Expected: 1, BundleHash: v.BundleHash, Decision: "APPROVED", Reason: "INDEPENDENT_INTERVAL_RECORDS_REVIEWED", RecordsReviewed: true}, ids.New("iverreview"), false)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestIntervalVerificationArchiveReviewAndEventNeverCreateBillOrRelease(t *testing.T) {
	f := intervalOriginal(t, true)
	key := ids.New("originalverify")
	v, e := f.rental.s.SubmitIntervalVerification(ctx, f.authority, f.candidate.Scope.Session, f.bundle, key)
	if e != nil || v.State != "PENDING" || v.Version != 1 || v.BuyerAccepted || v.BudgetReleased {
		t.Fatal(v, e)
	}
	again, e := f.rental.s.SubmitIntervalVerification(ctx, f.authority, v.Session, f.bundle, key)
	if e != nil || !again.Replayed || again.BundleHash != v.BundleHash {
		t.Fatal("exact submission replay", e)
	}
	if _, e = f.rental.s.SubmitIntervalVerification(ctx, f.authority, v.Session, f.bundle, ids.New("otherkey")); e == nil {
		t.Fatal("same signed record rebound to new key")
	}
	v = f.review(t, v)
	page, e := f.rental.s.GetVerifiedAvailability(ctx, f.rental.p, v.Session, "", "")
	if e != nil || page.AvailableNS != 1000000 || page.UnknownNS != 0 || page.FaultNS != 0 || !page.PageOnly || page.BuyerAccepted || page.BudgetReleased {
		t.Fatal("current measured page", page, e)
	}
	var candidates, verifications, actions, events, meters, qualifications int
	var state, owner string
	e = db.Pool.QueryRow(ctx, `SELECT(SELECT count(*) FROM p11.rental_availability_reports WHERE session_id=$1),(SELECT count(*) FROM p11.rental_interval_verifications WHERE session_id=$1),(SELECT count(*) FROM p11.rental_interval_verification_actions WHERE verification_id=$2),(SELECT count(*) FROM p11.outbox_events WHERE aggregate_id=$2),(SELECT count(*) FROM p11.meter_statements WHERE session_id=$1),(SELECT count(*) FROM p11.trade_qualifications WHERE order_id=$3),b.state,l.owner_session_id FROM p11.budget_reservations b JOIN p11.rental_sessions s ON s.id=b.purpose_ref JOIN p11.resource_locks l ON l.resource_id=s.resource_id WHERE s.id=$1`, v.Session, v.ID, f.candidate.Scope.Order).Scan(&candidates, &verifications, &actions, &events, &meters, &qualifications, &state, &owner)
	if e != nil || candidates != 1 || verifications != 1 || actions != 1 || events != 2 || meters != 0 || qualifications != 0 || state != "RESERVED" || owner != v.Session {
		t.Fatal("verification created bill/qualification/release", e, state, owner)
	}
}
func TestIntervalSourceCannotRetrospectivelyQualifyEarlierCandidate(t *testing.T) {
	f := intervalOriginal(t, false)
	if _, e := f.rental.s.SubmitIntervalVerification(ctx, f.authority, f.candidate.Scope.Session, f.bundle, ids.New("latequalify")); e == nil {
		t.Fatal("retrospective source approval accepted")
	}
}
func TestIntervalReviewConcurrentDecisionsHaveOneImmutableWinner(t *testing.T) {
	f := intervalOriginal(t, true)
	v := f.submit(t)
	decisions := []rental.IntervalReviewWrite{{Expected: 1, BundleHash: v.BundleHash, Decision: "APPROVED", Reason: "INDEPENDENT_INTERVAL_RECORDS_REVIEWED", RecordsReviewed: true}, {Expected: 1, BundleHash: v.BundleHash, Decision: "REJECTED", Reason: "INSUFFICIENT_INDEPENDENT_RECORDS"}}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range decisions {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = f.rental.s.ReviewIntervalVerification(ctx, f.reviewer, v.ID, decisions[i], ids.New("decision"), false)
		}(i)
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatal("concurrent review did not have exactly one winner", errs)
	}
	var count int
	if e := db.Pool.QueryRow(ctx, `SELECT count(*) FROM p11.rental_interval_verification_actions WHERE verification_id=$1`, v.ID).Scan(&count); e != nil || count != 1 {
		t.Fatal("review history forked", e, count)
	}
}
func TestIntervalSourceWithdrawalInvalidatesDurationButRetainsSignedHistory(t *testing.T) {
	f := intervalOriginal(t, true)
	v := f.review(t, f.submit(t))
	key := ids.New("sourcerevoke")
	input := rental.IntervalSourceRevokeWrite{Reason: "MEASUREMENT_QUALIFICATION_WITHDRAWN"}
	rev, e := f.rental.s.RevokeIntervalSource(ctx, f.reviewer, f.source.Digest(), input, key)
	if e != nil || !rev.Revoked {
		t.Fatal(e)
	}
	replay, e := f.rental.s.RevokeIntervalSource(ctx, f.reviewer, f.source.Digest(), input, key)
	if e != nil || !replay.Replayed || replay.ID != rev.ID {
		t.Fatal("withdrawal replay", e)
	}
	read, e := f.rental.s.GetIntervalVerification(ctx, f.rental.p, v.Session, v.ID)
	if e != nil || read.State != "APPROVED" || read.SourceCurrent || read.BundleHash != v.BundleHash {
		t.Fatal("withdrawal erased history", e)
	}
	page, e := f.rental.s.GetVerifiedAvailability(ctx, f.rental.p, v.Session, "", "")
	if e != nil || page.AvailableNS != 0 || page.UnknownNS != 1000000 || page.Items[0].State != "APPROVED_NOT_CURRENT" {
		t.Fatal("withdrawn source still counted", page, e)
	}
	if _, e = f.rental.s.ReviewIntervalVerification(ctx, f.reviewer, v.ID, rental.IntervalReviewWrite{Expected: 2, BundleHash: v.BundleHash, Decision: "REVOKED", Reason: "INDEPENDENT_RECORD_WITHDRAWN"}, ids.New("recordrevoke"), true); e != nil {
		t.Fatal("withdrawal blocked historical record revocation", e)
	}
}
func TestIntervalRecordRevocationAndFaultCorrectionPreserveAllOriginalVersions(t *testing.T) {
	f := intervalOriginal(t, true)
	v := f.review(t, f.submit(t))
	rev, e := f.rental.s.ReviewIntervalVerification(ctx, f.reviewer, v.ID, rental.IntervalReviewWrite{Expected: 2, BundleHash: v.BundleHash, Decision: "REVOKED", Reason: "MEASUREMENT_INTEGRITY_UNRESOLVED"}, ids.New("revoke"), true)
	if e != nil || rev.Version != 3 {
		t.Fatal(e)
	}
	correction := f.sign(t, f.candidate, "FAULT")
	corrected, e := f.rental.s.SubmitIntervalVerification(ctx, f.authority, v.Session, correction, ids.New("correction"))
	if e != nil {
		t.Fatal(e)
	}
	corrected = f.review(t, corrected)
	page, e := f.rental.s.GetVerifiedAvailability(ctx, f.rental.p, v.Session, "", "")
	if e != nil || page.AvailableNS != 0 || page.FaultNS != 1000000 || page.UnknownNS != 0 || page.Items[0].Verification.ID != corrected.ID {
		t.Fatal("fault correction did not replace only current eligibility", page, e)
	}
	old, e := f.rental.s.GetIntervalVerification(ctx, f.rental.p, v.Session, v.ID)
	if e != nil || old.State != "REVOKED" || old.BundleHash != v.BundleHash {
		t.Fatal("old record rewritten", e)
	}
}
func TestIntervalReviewerMustBeCurrentDistinctOriginalReviewer(t *testing.T) {
	f := intervalOriginal(t, true)
	v := f.submit(t)
	input := rental.IntervalReviewWrite{Expected: 1, BundleHash: v.BundleHash, Decision: "APPROVED", Reason: "INDEPENDENT_INTERVAL_RECORDS_REVIEWED", RecordsReviewed: true}
	for _, p := range []identity.Principal{f.authority, f.rental.p, f.rental.device, financeTestActor(t, "METER_REVIEWER", "rental:meter:review")} {
		if _, e := f.rental.s.ReviewIntervalVerification(ctx, p, v.ID, input, ids.New("review"), false); e == nil {
			t.Fatal("non-original reviewer accepted")
		}
	}
	exec(t, `UPDATE p11.role_grants SET revoked_at=clock_timestamp() WHERE user_id=$1 AND role_code='METER_REVIEWER' AND revoked_at IS NULL`, f.reviewer.UserID)
	if _, e := f.rental.s.ReviewIntervalVerification(ctx, f.reviewer, v.ID, input, ids.New("revokedrole"), false); e == nil {
		t.Fatal("revoked reviewer authority reused")
	}
}
func TestIntervalReadsKeepOriginalScopeAndRejectNoncanonicalOrImpossibleCursors(t *testing.T) {
	f := intervalOriginal(t, true)
	v := f.review(t, f.submit(t))
	outsider := user(t)
	if _, e := f.rental.s.GetIntervalVerification(ctx, outsider, v.Session, v.ID); e == nil {
		t.Fatal("cross-owner interval read")
	}
	for _, pair := range [][2]string{{"01", ""}, {"2", "1"}, {"", "2"}, {"65537", ""}, {"-1", ""}} {
		if _, e := f.rental.s.GetVerifiedAvailability(ctx, f.rental.p, v.Session, pair[0], pair[1]); e == nil {
			t.Fatal("invalid sequence range", pair)
		}
	}
	page, e := f.rental.s.GetVerifiedAvailability(ctx, f.rental.p, v.Session, "1", "1")
	if e != nil || len(page.Items) != 0 || page.Next != nil {
		t.Fatal("exhausted original cursor", page, e)
	}
}
func TestIntervalSQLHistoryCannotBeRewrittenOrDirectlyPromoted(t *testing.T) {
	f := intervalOriginal(t, true)
	v := f.submit(t)
	for _, statement := range []string{`UPDATE p11.rental_interval_verifications SET bundle_digest=repeat('0',64) WHERE id=$1`, `DELETE FROM p11.rental_interval_verifications WHERE id=$1`, `UPDATE p11.evidence SET decision='APPROVED',reviewed_by=$1 WHERE id=(SELECT approval_evidence_id FROM p11.rental_interval_meter_sources WHERE source_digest=$2)`} {
		e := db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
			if strings.Contains(statement, "p11.evidence") {
				_, e := tx.Exec(ctx, statement, f.reviewer.UserID, f.source.Digest())
				return e
			}
			_, e := tx.Exec(ctx, statement, v.ID)
			return e
		})
		if e == nil {
			t.Fatal("immutable original archive/approval mutated")
		}
	}
}
