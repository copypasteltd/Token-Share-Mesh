package integration_test

// CODE_FIRST / NOT_RUN. These original-signature/native-SQL fixtures are not
// independent hardware observations, accepted hours, payment or settlement QA.
import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/internal/rental"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"strings"
	"testing"
	"time"
)

func candidateFixture(t *testing.T) (rentalFixture, rentalaccess.ControlRequest, av.Report) {
	t.Helper()
	f := newRentalFixture(t, "SETTLED", "SANDBOX")
	active := f.activate(t)
	request, _ := rentalControlGrant(t, f, active)
	reply, e := f.s.ConfirmControl(ctx, f.device, active.ID, request, ids.New("control"))
	if e != nil {
		t.Fatal(e)
	}
	var control rentalaccess.Control
	var state rental.Session
	var raw []byte
	if json.Unmarshal(reply.Receipt, &control) != nil || control.Decision != "ALLOW" {
		t.Fatal("original control fixture")
	}
	if e = db.Pool.QueryRow(ctx, `SELECT authority_snapshot FROM p11.rental_sessions WHERE id=$1`, active.ID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if json.Unmarshal(raw, &state) != nil {
		t.Fatal("original state")
	}
	begin, e := rentalaccess.ReadyTimestamp(control.Issued)
	if e != nil {
		t.Fatal(e)
	}
	// Observe the database's clock, not a guessed local sleep/caller timestamp.
	wait, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		var now time.Time
		if e = db.Pool.QueryRow(wait, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			t.Fatal(e)
		}
		if !now.Before(begin.Add(100 * time.Millisecond)) {
			break
		}
		select {
		case <-wait.Done():
			t.Fatal("original database clock did not advance", wait.Err())
		case <-ticker.C:
		}
	}
	c := state.Contract
	scope := rentalaccess.CleanupScope{Session: state.ID, Order: c.Order, Buyer: c.Buyer, Seller: c.Seller, Device: c.Device, Resource: c.Resource, Generation: state.Generation, Environment: c.Environment, EnvironmentHash: c.EnvironmentHash, ExecutionManifestHash: c.ManifestHash}
	report := av.Report{ID: ids.New("interval"), Scope: scope, Local: "1", PhysicalHash: f.readySource.PhysicalHash, ApprovalHash: strings.Repeat("d", 64), Capture: ids.New("capture"), Sequence: "1", PreviousHash: strings.Repeat("0", 64), Begins: begin.Format(time.RFC3339Nano), Ends: begin.Add(time.Millisecond).Format(time.RFC3339Nano), MonotonicBeginUS: "0", MonotonicEndUS: "1000", Samples: 2, MaximumGapUS: 1000, Control: control}
	report, e = av.Sign(f.f.DeviceKey, report)
	if e != nil {
		t.Fatal(e)
	}
	return f, request, report
}
func candidateNext(t *testing.T, f rentalFixture, previous av.Report, newCapture bool) av.Report {
	t.Helper()
	r := previous
	n, _ := av.Counter(previous.Sequence, false)
	r.ID = ids.New("interval")
	r.Sequence = strconv.FormatInt(n+1, 10)
	raw, _ := json.Marshal(previous)
	r.PreviousHash = av.Digest(raw)
	begin, _ := time.Parse(time.RFC3339Nano, previous.Ends)
	r.Begins = begin.Add(time.Millisecond).Format(time.RFC3339Nano)
	r.Ends = begin.Add(2 * time.Millisecond).Format(time.RFC3339Nano)
	end, _ := av.Counter(previous.MonotonicEndUS, true)
	r.MonotonicBeginUS = strconv.FormatInt(end+1000, 10)
	r.MonotonicEndUS = strconv.FormatInt(end+2000, 10)
	if newCapture {
		r.Capture = ids.New("capture")
		r.MonotonicBeginUS = "0"
		r.MonotonicEndUS = "1000"
	}
	r, e := av.Sign(f.f.DeviceKey, r)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestAvailabilityCandidateArchiveIsAtomicOriginalReceiptOnly(t *testing.T) {
	f, grant, r := candidateFixture(t)
	key := ids.New("candidate")
	result, e := f.s.RecordAvailability(ctx, f.device, r.Scope.Session, r, key)
	if e != nil {
		t.Fatal(e)
	}
	if result.Receipt.State != "CLAIMED" || result.Receipt.Billable || result.Receipt.BudgetReleased || result.Replayed {
		t.Fatal("candidate manufactured accepted hours or release")
	}
	var reports, intervals, events, meters, qualifications int
	var owner, budgetState, phase string
	if e = db.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM p11.rental_availability_reports WHERE session_id=$1),(SELECT count(*) FROM p11.availability_intervals WHERE session_id=$1),(SELECT count(*) FROM p11.outbox_events WHERE aggregate_id=$2 AND event_type='RentalAvailabilityClaimed'),(SELECT count(*) FROM p11.meter_statements WHERE session_id=$1),(SELECT count(*) FROM p11.trade_qualifications WHERE order_id=$3),l.owner_session_id,l.phase,b.state FROM p11.rental_sessions s JOIN p11.resource_locks l ON l.resource_id=s.resource_id JOIN p11.budget_reservations b ON b.purpose_ref=s.id WHERE s.id=$1`, r.Scope.Session, r.ID, r.Scope.Order).Scan(&reports, &intervals, &events, &meters, &qualifications, &owner, &phase, &budgetState); e != nil {
		t.Fatal(e)
	}
	if reports != 1 || intervals != 1 || events != 1 || meters != 0 || qualifications != 0 || owner != r.Scope.Session || phase != "ACTIVE" || budgetState != "RESERVED" {
		t.Fatal("candidate changed accounting/owner", reports, intervals, events, meters, qualifications, budgetState)
	}
	view, e := f.s.Get(ctx, f.p, r.Scope.Session)
	if e != nil || view.Version != grant.ExpectedVersion || view.VerifiedMS != nil || view.Charge != nil {
		t.Fatal("candidate changed active session", e)
	}
	original, e := f.s.GetAvailabilityCandidate(ctx, f.p, r.Scope.Session, r.ID)
	if e != nil || original.Report != r || original.Receipt != result.Receipt {
		t.Fatal("original report retrieval", e)
	}
	again, e := f.s.RecordAvailability(ctx, f.device, r.Scope.Session, r, key)
	if e != nil || !again.Replayed || again.Receipt != result.Receipt {
		t.Fatal("exact key changed original receipt", e)
	}
	if _, e = f.s.RecordAvailability(ctx, f.device, r.Scope.Session, r, ids.New("otherkey")); e == nil {
		t.Fatal("same original report rebound to another key")
	}
	changed := r
	changed.Samples++
	changed, e = av.Sign(f.f.DeviceKey, changed)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.RecordAvailability(ctx, f.device, r.Scope.Session, changed, key); e == nil {
		t.Fatal("original key accepted another signed body")
	}
}
func TestAvailabilityCandidateRetainsHistoryButCannotCrossLaterStopCutoff(t *testing.T) {
	f, grant, r := candidateFixture(t)
	key := ids.New("candidate")
	received, e := f.s.RecordAvailability(ctx, f.device, r.Scope.Session, r, key)
	if e != nil {
		t.Fatal(e)
	}
	stopped, e := f.s.Stop(ctx, f.p, r.Scope.Session, rental.StopWrite{Expected: grant.ExpectedVersion, Reason: "BUYER_STOP"}, ids.New("stop"))
	if e != nil || stopped.State != "STOPPING" {
		t.Fatal(e)
	}
	old, e := f.s.RecordAvailability(ctx, f.device, r.Scope.Session, r, key)
	if e != nil || !old.Replayed || old.Receipt != received.Receipt {
		t.Fatal("stop destroyed historical original receipt", e)
	}
	history, e := f.s.GetAvailabilityCandidate(ctx, f.p, r.Scope.Session, r.ID)
	if e != nil || history.Report != r || history.Receipt.State != "CLAIMED" {
		t.Fatal("history became accepted/unreadable", e)
	}
	next := candidateNext(t, f, r, true)
	var cutoff time.Time
	if e = db.Pool.QueryRow(ctx, `SELECT stopped_at FROM p11.rental_sessions WHERE id=$1`, r.Scope.Session).Scan(&cutoff); e != nil {
		t.Fatal(e)
	}
	next.Begins = cutoff.Format(time.RFC3339Nano)
	next.Ends = cutoff.Add(time.Millisecond).Format(time.RFC3339Nano)
	next, e = av.Sign(f.f.DeviceKey, next)
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.s.RecordAvailability(ctx, f.device, r.Scope.Session, next, ids.New("candidate"))
	assertCode(t, e, fault.Conflict)
}
func TestAvailabilityCandidateOriginalSequenceHashAndCaptureCannotRewind(t *testing.T) {
	f, _, first := candidateFixture(t)
	if _, e := f.s.RecordAvailability(ctx, f.device, first.Scope.Session, first, ids.New("candidate")); e != nil {
		t.Fatal(e)
	}
	second := candidateNext(t, f, first, false)
	if _, e := f.s.RecordAvailability(ctx, f.device, second.Scope.Session, second, ids.New("candidate")); e != nil {
		t.Fatal(e)
	}
	third := candidateNext(t, f, second, true)
	if _, e := f.s.RecordAvailability(ctx, f.device, third.Scope.Session, third, ids.New("candidate")); e != nil {
		t.Fatal(e)
	}
	rewind := candidateNext(t, f, third, true)
	rewind.Capture = first.Capture
	rewind, e := av.Sign(f.f.DeviceKey, rewind)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.RecordAvailability(ctx, f.device, rewind.Scope.Session, rewind, ids.New("candidate")); e == nil {
		t.Fatal("original capture identity reused after another capture")
	}
	gap := candidateNext(t, f, third, false)
	gap.Sequence = "5"
	gap, e = av.Sign(f.f.DeviceKey, gap)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.RecordAvailability(ctx, f.device, gap.Scope.Session, gap, ids.New("candidate")); e == nil {
		t.Fatal("unknown original sequence filled")
	}
	if _, e = db.Pool.Exec(ctx, `UPDATE p11.availability_intervals SET state='CONFIRMED' WHERE id=$1`, first.ID); e == nil {
		t.Fatal("device candidate directly promoted to billable fact")
	}
	if _, e = db.Pool.Exec(ctx, `DELETE FROM p11.rental_availability_reports WHERE interval_id=$1`, first.ID); e == nil {
		t.Fatal("original signed history deleted")
	}
}
func TestAvailabilityCandidateForeignOrAlteredPreparedIdentityCannotEnterArchive(t *testing.T) {
	f, _, r := candidateFixture(t)
	for _, kind := range []string{"physical", "local", "approval", "control"} {
		x := r
		switch kind {
		case "physical":
			x.PhysicalHash = strings.Repeat("e", 64)
		case "local":
			x.Local = "2"
		case "approval":
			x.ApprovalHash = strings.Repeat("e", 64)
		case "control":
			x.Control.Sequence = "2"
		}
		x, e := av.Sign(f.f.DeviceKey, x)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.s.RecordAvailability(ctx, f.device, x.Scope.Session, x, ids.New("candidate")); e == nil {
			t.Fatal("foreign original candidate admitted", kind)
		}
	}
	foreign := buyer(t)
	foreign.Scopes = append(foreign.Scopes, "rental:read")
	if _, e := f.s.ListAvailabilityCandidates(ctx, foreign, r.Scope.Session, ""); e == nil {
		t.Fatal("foreign buyer read original candidate list")
	}
	if _, e := f.s.RecordAvailability(ctx, f.device, r.Scope.Session, r, ids.New("candidate")); e != nil {
		t.Fatal(e)
	}
	operator := financeTestActor(t, "OPERATOR", "rental:availability:read")
	if _, e := f.s.GetAvailabilityCandidate(ctx, operator, r.Scope.Session, r.ID); e != nil {
		t.Fatal("independent reader", e)
	}
	exec(t, `UPDATE p11.role_grants SET revoked_at=clock_timestamp() WHERE user_id=$1 AND role_code='OPERATOR'`, operator.UserID)
	if _, e := f.s.GetAvailabilityCandidate(ctx, operator, r.Scope.Session, r.ID); e == nil {
		t.Fatal("old read principal bypassed revoked role")
	}
}
func TestAvailabilityCandidatePendingArchiveCannotCommitWithoutReportAndEvent(t *testing.T) {
	f, _, r := candidateFixture(t)
	begin, _ := time.Parse(time.RFC3339Nano, r.Begins)
	end, _ := time.Parse(time.RFC3339Nano, r.Ends)
	raw, _ := json.Marshal(r)
	e := db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `INSERT INTO p11.availability_intervals(id,session_id,sequence,resource_lock_generation,begins_at,ends_at,duration_ms,local_monotonic_begin,local_monotonic_end,state,evidence_hash,authority_profile) VALUES($1,$2,1,$3::bigint,$4,$5,1,0,1000,'CLAIMED',$6,'P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1')`, r.ID, r.Scope.Session, r.Scope.Generation, begin, end, av.Digest(raw))
		return e
	})
	if e == nil {
		t.Fatal("candidate committed without original archive/event")
	}
	var count int
	if e = db.Pool.QueryRow(ctx, `SELECT count(*) FROM p11.availability_intervals WHERE id=$1`, r.ID).Scan(&count); e != nil || count != 0 {
		t.Fatal("candidate missing archive leaked projection", e)
	}
	if _, e = db.Pool.Exec(ctx, `INSERT INTO p11.availability_intervals(id,session_id,sequence,resource_lock_generation,begins_at,ends_at,duration_ms,local_monotonic_begin,local_monotonic_end,state,evidence_hash) VALUES($1,$2,1,$3::bigint,$4,$5,1,0,1000,'CONFIRMED',$6)`, r.ID, r.Scope.Session, r.Scope.Generation, begin, end, av.Digest(raw)); e == nil {
		t.Fatal("new original session inherited direct legacy CONFIRMED authority")
	}
	if _, e = f.s.RecordAvailability(ctx, f.device, r.Scope.Session, r, ids.New("candidate")); e != nil {
		t.Fatal("known failed insert poisoned original sequence", e)
	}
}
func TestAvailabilityCandidateConcurrentOriginalSequenceHasOneArchiveAndEvent(t *testing.T) {
	f, _, r := candidateFixture(t)
	other := r
	other.ID = ids.New("interval")
	other, e := av.Sign(f.f.DeviceKey, other)
	if e != nil {
		t.Fatal(e)
	}
	begin := make(chan struct{})
	done := make(chan error, 2)
	for _, candidate := range []av.Report{r, other} {
		candidate := candidate
		go func() {
			<-begin
			_, e := f.s.RecordAvailability(ctx, f.device, candidate.Scope.Session, candidate, ids.New("candidate"))
			done <- e
		}()
	}
	close(begin)
	ok, bad := 0, 0
	for i := 0; i < 2; i++ {
		e := <-done
		if e == nil {
			ok++
		} else {
			assertCode(t, e, fault.Conflict)
			bad++
		}
	}
	if ok != 1 || bad != 1 {
		t.Fatal("concurrent candidate duplicated sequence")
	}
	var rows, events int
	if e = db.Pool.QueryRow(ctx, `SELECT count(*),(SELECT count(*) FROM p11.outbox_events WHERE aggregate_type='RENTAL_AVAILABILITY' AND safe_payload->>'session_id'=$1) FROM p11.rental_availability_reports WHERE session_id=$1`, r.Scope.Session).Scan(&rows, &events); e != nil || rows != 1 || events != 1 {
		t.Fatal("original sequence event atomicity", e)
	}
}
func TestAvailabilityCandidatePaginationUsesOriginalNumericSequence(t *testing.T) {
	f, _, r := candidateFixture(t)
	for i := 0; i < 22; i++ {
		if _, e := f.s.RecordAvailability(ctx, f.device, r.Scope.Session, r, ids.New("candidate")); e != nil {
			t.Fatal(e)
		}
		r = candidateNext(t, f, r, false)
	}
	first, e := f.s.ListAvailabilityCandidates(ctx, f.p, r.Scope.Session, "")
	if e != nil || len(first.Items) != 20 || first.Next == nil || *first.Next != "20" {
		t.Fatal("bounded original page", e)
	}
	last, e := f.s.ListAvailabilityCandidates(ctx, f.p, r.Scope.Session, *first.Next)
	if e != nil || len(last.Items) != 2 || last.Next != nil || last.Items[0].Report.Sequence != "21" {
		t.Fatal("original sequence continuation", e)
	}
	for _, cursor := range []string{"0", "01", "-1", "65537", "9223372036854775808"} {
		if _, e = f.s.ListAvailabilityCandidates(ctx, f.p, r.Scope.Session, cursor); e == nil {
			t.Fatal("noncanonical cursor accepted", cursor)
		}
	}
}
func TestAvailabilityCandidateOldKeyCannotBypassCurrentDeviceSellerAuthority(t *testing.T) {
	f, _, r := candidateFixture(t)
	key := ids.New("candidate")
	if _, e := f.s.RecordAvailability(ctx, f.device, r.Scope.Session, r, key); e != nil {
		t.Fatal(e)
	}
	exec(t, `UPDATE p11.role_grants SET revoked_at=clock_timestamp() WHERE user_id=$1 AND role_code='SELLER'`, f.f.Seller.UserID)
	if _, e := f.s.RecordAvailability(ctx, f.device, r.Scope.Session, r, key); e == nil {
		t.Fatal("old candidate key bypassed revoked device owner role")
	}
}
