package integration_test

// CODE_FIRST / NOT_RUN. Native SQL synthetic fixtures exercise real transaction
// boundaries; they do not qualify independent hardware measurements or funds.
import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/rental"
	"p11.local/compute/shared/ids"
)

func stoppedUnstartedMeter(t *testing.T) (rentalFixture, rental.View, rental.MeterStatementView) {
	t.Helper()
	f := newRentalFixture(t, "SETTLED", "SANDBOX")
	v := f.reserve(t)
	v, e := f.s.Stop(ctx, f.p, v.ID, rental.StopWrite{Expected: v.Version, Reason: "BUYER_REQUEST"}, ids.New("stop"))
	if e != nil {
		t.Fatal(e)
	}
	calc, e := f.s.CalculateMeter(ctx, f.p, v.ID, rental.MeterCalculateWrite{Expected: v.Version}, ids.New("calculate"))
	if e != nil {
		t.Fatal(e)
	}
	if calc.Summary.Status != "PENDING_BUYER" || calc.Summary.Charge == nil || *calc.Summary.Charge != 0 || calc.Summary.Refund == nil || calc.Summary.CandidateCount != 0 {
		t.Fatal("unstarted known zero differs", calc)
	}
	return f, v, calc
}
func originalMeterDecision(calc rental.MeterStatementView, accept bool) rental.MeterDecisionWrite {
	decision, reason := "REJECT", "ORIGINAL_DURATION_DISPUTED"
	if accept {
		decision = "ACCEPT"
		reason = "ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED"
	}
	return rental.MeterDecisionWrite{Calculation: calc.ID, Revision: calc.Revision, CalculationHash: calc.CalculationHash, HistoryHash: calc.Summary.HistoryHash, Decision: decision, Reason: reason, Reviewed: true}
}
func TestCompleteRentalMeterCalculationOriginalKeyReplayAndHistoricalReceipt(t *testing.T) {
	f := newRentalFixture(t, "SETTLED", "SANDBOX")
	v := f.reserve(t)
	key := ids.New("calculate")
	input := rental.MeterCalculateWrite{Expected: v.Version}
	first, e := f.s.CalculateMeter(ctx, f.p, v.ID, input, key)
	if e != nil {
		t.Fatal(e)
	}
	again, e := f.s.CalculateMeter(ctx, f.p, v.ID, input, key)
	if e != nil || !again.Replayed || again.ID != first.ID || again.CalculationHash != first.CalculationHash {
		t.Fatal("original calculation replay", again, e)
	}
	v, e = f.s.Stop(ctx, f.p, v.ID, rental.StopWrite{Expected: v.Version, Reason: "BUYER_REQUEST"}, ids.New("stop"))
	if e != nil {
		t.Fatal(e)
	}
	again, e = f.s.CalculateMeter(ctx, f.p, v.ID, input, key)
	if e != nil || again.ID != first.ID || !again.Replayed {
		t.Fatal("historic receipt recreated after stop", e)
	}
	read, e := f.s.GetMeterStatement(ctx, f.p, v.ID, first.ID)
	if e != nil || read.OriginalCurrent {
		t.Fatal("old version appears current", e)
	}
	input.Expected = v.Version
	if _, e = f.s.CalculateMeter(ctx, f.p, v.ID, input, key); e == nil {
		t.Fatal("same original key changed body")
	}
}
func TestCompleteRentalMeterNeverStartedBuyerAcceptanceConsumesQualifiedZeroOnly(t *testing.T) {
	f, v, calc := stoppedUnstartedMeter(t)
	key := ids.New("decision")
	in := originalMeterDecision(calc, true)
	decision, e := f.s.DecideMeter(ctx, f.p, v.ID, in, key)
	if e != nil || decision.Settlement == nil || decision.Settlement.Gross != 0 || decision.Settlement.Journal != "" || decision.Settlement.RefundDue != f.in.Budget {
		t.Fatal("known zero accepted outcome", decision, e)
	}
	again, e := f.s.DecideMeter(ctx, f.p, v.ID, in, key)
	if e != nil || !again.Replayed || again.ID != decision.ID {
		t.Fatal("exact decision replay", again, e)
	}
	var state, owner, phase string
	var bills, meters, qualifications int
	e = db.Pool.QueryRow(ctx, `SELECT b.state,l.owner_session_id,l.phase,(SELECT count(*) FROM p11.accepted_rental_settlements WHERE session_id=$1),(SELECT count(*) FROM p11.meter_statements WHERE session_id=$1 AND is_final),(SELECT count(*) FROM p11.trade_qualifications WHERE order_id=$2) FROM p11.budget_reservations b JOIN p11.rental_sessions s ON s.id=b.purpose_ref JOIN p11.resource_locks l ON l.resource_id=s.resource_id WHERE s.id=$1`, v.ID, f.in.Order).Scan(&state, &owner, &phase, &bills, &meters, &qualifications)
	if e != nil || state != "RELEASED" || owner != v.ID || phase == "FREE" || bills != 1 || meters != 1 || qualifications != 1 {
		t.Fatal("acceptance changed physical owner or duplicated financial source", e, state, owner, phase)
	}
	if _, e = f.s.DecideMeter(ctx, f.p, v.ID, in, ids.New("newdecision")); e == nil {
		t.Fatal("accepted twice under new key")
	}
	if _, e = f.s.CalculateMeter(ctx, f.p, v.ID, rental.MeterCalculateWrite{Expected: v.Version}, ids.New("recalculate")); e == nil {
		t.Fatal("accepted outcome recalculated")
	}
}
func TestCompleteRentalMeterUnknownDurationKeepsReservationAndMonetaryFieldsAbsent(t *testing.T) {
	f := newRentalFixture(t, "SETTLED", "SANDBOX")
	active := f.activate(t)
	stopped, e := f.s.Stop(ctx, f.p, active.ID, rental.StopWrite{Expected: active.Version, Reason: "BUYER_REQUEST"}, ids.New("stop"))
	if e != nil {
		t.Fatal(e)
	}
	calc, e := f.s.CalculateMeter(ctx, f.p, active.ID, rental.MeterCalculateWrite{Expected: stopped.Version}, ids.New("calculate"))
	if e != nil || calc.Summary.Status != "AWAITING_INDEPENDENT_EVIDENCE" || calc.Summary.Charge != nil || calc.Summary.Refund != nil || calc.Summary.VerifiedMS != nil {
		t.Fatal("no independent reports inferred zero", calc, e)
	}
	if _, e = f.s.DecideMeter(ctx, f.p, active.ID, originalMeterDecision(calc, true), ids.New("accept")); e == nil {
		t.Fatal("unknown duration accepted")
	}
	var state string
	if e = db.Pool.QueryRow(ctx, `SELECT state FROM p11.budget_reservations WHERE purpose_ref=$1`, active.ID).Scan(&state); e != nil || state != "RESERVED" {
		t.Fatal("unknown outcome released reservation", e, state)
	}
}
func TestCompleteRentalMeterIndependentSourceWithdrawalChangesOnlyCurrentEligibility(t *testing.T) {
	f := intervalOriginal(t, true)
	verified := f.review(t, f.submit(t))
	var state rental.Session
	var raw []byte
	if e := db.Pool.QueryRow(ctx, `SELECT authority_snapshot FROM p11.rental_sessions WHERE id=$1`, verified.Session).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if json.Unmarshal(raw, &state) != nil {
		t.Fatal("original session")
	}
	stopped, e := f.rental.s.Stop(ctx, f.rental.p, verified.Session, rental.StopWrite{Expected: state.Version, Reason: "BUYER_REQUEST"}, ids.New("stop"))
	if e != nil {
		t.Fatal(e)
	}
	calc, e := f.rental.s.CalculateMeter(ctx, f.rental.p, verified.Session, rental.MeterCalculateWrite{Expected: stopped.Version}, ids.New("calculate"))
	if e != nil {
		t.Fatal(e)
	}
	items, e := f.rental.s.ListMeterItems(ctx, f.rental.p, verified.Session, calc.ID, "")
	if e != nil || len(items.Items) != 1 || items.Items[0].Interval != f.candidate.ID {
		t.Fatal("complete original item history", items, e)
	}
	if _, e = f.rental.s.RevokeIntervalSource(ctx, f.reviewer, f.source.Digest(), rental.IntervalSourceRevokeWrite{Reason: "MEASUREMENT_QUALIFICATION_WITHDRAWN"}, ids.New("withdraw")); e != nil {
		t.Fatal(e)
	}
	read, e := f.rental.s.GetMeterStatement(ctx, f.rental.p, verified.Session, calc.ID)
	if e != nil || read.OriginalCurrent || read.CalculationHash != calc.CalculationHash {
		t.Fatal("withdrawal lost historical calculation or current flag", read, e)
	}
	fresh, e := f.rental.s.CalculateMeter(ctx, f.rental.p, verified.Session, rental.MeterCalculateWrite{Expected: stopped.Version}, ids.New("fresh"))
	if e != nil || fresh.Summary.QualifiedCount != 0 || fresh.Summary.Charge != nil || fresh.Summary.Refund != nil {
		t.Fatal("withdrawn signed appearance created monetary value", fresh, e)
	}
}
func TestCompleteRentalMeterConcurrentBuyerAcceptRejectHasOneDecisionAndAtMostOneQualification(t *testing.T) {
	f, v, calc := stoppedUnstartedMeter(t)
	inputs := []rental.MeterDecisionWrite{originalMeterDecision(calc, true), originalMeterDecision(calc, false)}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range inputs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = f.s.DecideMeter(ctx, f.p, v.ID, inputs[i], ids.New("decision"))
		}(i)
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatal("one winner required", errs)
	}
	var count, bills int
	if e := db.Pool.QueryRow(ctx, `SELECT(SELECT count(*) FROM p11.rental_meter_decisions WHERE calculation_id=$1),(SELECT count(*) FROM p11.accepted_rental_settlements WHERE calculation_id=$1)`, calc.ID).Scan(&count, &bills); e != nil || count != 1 || bills > 1 {
		t.Fatal("buyer decision history forked", e, count, bills)
	}
}
func TestCompleteRentalMeterRejectsSellerOutsiderAndChangedOriginalCalculation(t *testing.T) {
	f, v, calc := stoppedUnstartedMeter(t)
	for _, actor := range []identity.Principal{f.f.Seller, f.device, user(t)} {
		if _, e := f.s.DecideMeter(ctx, actor, v.ID, originalMeterDecision(calc, true), ids.New("decision")); e == nil {
			t.Fatal("non-original buyer accepted hourly bill")
		}
	}
	bad := originalMeterDecision(calc, true)
	bad.CalculationHash = strings.Repeat("0", 64)
	if _, e := f.s.DecideMeter(ctx, f.p, v.ID, bad, ids.New("tampered")); e == nil {
		t.Fatal("changed digest accepted")
	}
	newer, e := f.s.CalculateMeter(ctx, f.p, v.ID, rental.MeterCalculateWrite{Expected: v.Version}, ids.New("recalc"))
	if e != nil || newer.Revision != calc.Revision+1 {
		t.Fatal(e)
	}
	if _, e = f.s.DecideMeter(ctx, f.p, v.ID, originalMeterDecision(calc, true), ids.New("old")); e == nil {
		t.Fatal("older calculation accepted after new revision")
	}
}
func TestCompleteRentalMeterHistoryReadsRejectCrossOwnerAndInvalidCursors(t *testing.T) {
	f, v, calc := stoppedUnstartedMeter(t)
	if _, e := f.s.GetMeterStatement(ctx, user(t), v.ID, calc.ID); e == nil {
		t.Fatal("cross-owner statement read")
	}
	for _, cursor := range []string{"01", "-1", "1", "65537"} {
		if _, e := f.s.ListMeterItems(ctx, f.p, v.ID, calc.ID, cursor); e == nil {
			t.Fatal("invalid or excessive original cursor", cursor)
		}
	}
	page, e := f.s.ListMeterItems(ctx, f.p, v.ID, calc.ID, "0")
	if e != nil || len(page.Items) != 0 || page.Next != nil {
		t.Fatal("empty original zero calculation", page, e)
	}
}
func TestCompleteRentalMeterSQLCannotRewriteHistoryOrInsertFinalBillWithoutBuyerDecision(t *testing.T) {
	f, v, calc := stoppedUnstartedMeter(t)
	for _, statement := range []string{`UPDATE p11.rental_meter_calculations SET history_digest=repeat('0',64) WHERE id=$1`, `DELETE FROM p11.rental_meter_calculations WHERE id=$1`} {
		e := db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error { _, e := tx.Exec(ctx, statement, calc.ID); return e })
		if e == nil {
			t.Fatal("calculation history mutation accepted")
		}
	}
	e := db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `INSERT INTO p11.meter_statements(id,session_id,revision,confirmed_duration_ms,amount_fen,evidence_hash,is_final,authority_profile) VALUES($1,$2,1,0,0,repeat('a',64),true,'LEGACY_UNVERIFIED')`, ids.New("meter"), v.ID)
		return e
	})
	if e == nil {
		t.Fatal("legacy final meter qualified original rental")
	}
	var state string
	if e = db.Pool.QueryRow(ctx, `SELECT state FROM p11.budget_reservations WHERE purpose_ref=$1`, v.ID).Scan(&state); e != nil || state != "RESERVED" {
		t.Fatal("failed SQL side effect consumed budget", e, state)
	}
}
