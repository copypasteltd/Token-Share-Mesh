package integration_test

// CODE_FIRST / NOT_RUN. Synthetic device/observer records exercise original
// metadata transactions, not actual GPU preparation or independently paid hours.
import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/internal/rental"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strings"
	"testing"
	"time"
)

func preparedOriginalRental(t *testing.T) (rentalFixture, rental.Preparation) {
	t.Helper()
	f := newRentalFixture(t, "SETTLED", "SANDBOX")
	v := f.reserve(t)
	p, e := f.s.ClaimPreparation(ctx, f.device, v.ID, rental.PreparationWrite{Expected: v.Version}, ids.New("prepare"))
	if e != nil {
		t.Fatal(e)
	}
	return f, p
}
func readyDecision(v rental.ReadinessView, decision string) rental.ReadinessReviewWrite {
	reason := "ORIGINAL_PREPARATION_PROBE_REVIEWED"
	if decision == "REJECTED" {
		reason = "INSUFFICIENT_PROBE"
	}
	if decision == "REVOKED" {
		reason = "PROBE_WITHDRAWN"
	}
	return rental.ReadinessReviewWrite{Expected: v.Version, BundleDigest: v.BundleDigest, Decision: decision, Reason: reason, ProbeReviewed: decision == "APPROVED"}
}
func deviceReadyInput(f rentalFixture, p rental.Preparation, v rental.ReadinessView) rental.DeviceReadyWrite {
	return rental.DeviceReadyWrite{Expected: p.Session.Version, Environment: f.in.Environment, Generation: p.Generation, Connection: v.ConnectionEvidence, Readiness: v.ReadinessEvidence}
}
func TestReadinessChallengeOriginalKeyReturnsIdenticalBytesAndDoesNotStartClock(t *testing.T) {
	f, p := preparedOriginalRental(t)
	in := rental.ReadinessChallengeWrite{Expected: p.Session.Version, Actor: f.f.Seller.UserID, SourceHash: f.readySource.Digest()}
	key := ids.New("challenge")
	a, replay, e := f.s.CreateReadinessChallenge(ctx, f.observer, p.Session.ID, in, key)
	if e != nil || replay {
		t.Fatal(e)
	}
	b, replay, e := f.s.CreateReadinessChallenge(ctx, f.observer, p.Session.ID, in, key)
	if e != nil || !replay || a != b {
		t.Fatal("challenge replay changed original deadline/signature", e)
	}
	state, e := f.s.Get(ctx, f.p, p.Session.ID)
	if e != nil || state.State != "PREPARING" || state.Started != nil || state.Charge != nil {
		t.Fatal("challenge started work/accounting", e)
	}
	in.Actor = f.p.UserID
	if _, _, e = f.s.CreateReadinessChallenge(ctx, f.observer, p.Session.ID, in, key); e == nil {
		t.Fatal("challenge key rebound to a different actor")
	}
}
func TestReadinessPendingArchiveCannotBeSelfReviewedOrDirectlyApproved(t *testing.T) {
	f, p := preparedOriginalRental(t)
	v := f.observation(t, p.Session.ID, f.f.Seller.UserID, false)
	if v.State != "PENDING" || v.Started || v.BudgetReleased {
		t.Fatal("pending observation authority")
	}
	if _, e := f.s.DeviceReady(ctx, f.device, p.Session.ID, deviceReadyInput(f, p, v), ids.New("ready")); e == nil {
		t.Fatal("pending record started device")
	}
	for _, actor := range []string{"observer", "provisioner"} {
		principal := f.observer
		if actor == "provisioner" {
			principal = f.provisioner
		}
		principal.Scopes = append(principal.Scopes, "rental:readiness:review")
		_, e := f.s.ReviewReadinessObservation(ctx, principal, v.ID, readyDecision(v, "APPROVED"), ids.New("self"), false)
		assertCode(t, e, fault.Forbidden)
	}
	if _, e := db.Pool.Exec(ctx, `UPDATE p11.evidence SET decision='APPROVED',reviewed_by=$2 WHERE id=$1`, v.ConnectionEvidence, f.reviewer.UserID); e == nil {
		t.Fatal("direct evidence mutation bypassed immutable review")
	}
	if _, e := db.Pool.Exec(ctx, `UPDATE p11.rental_readiness_observations SET valid_until=valid_until+interval '1 minute' WHERE id=$1`, v.ID); e == nil {
		t.Fatal("original observed deadline changed")
	}
}
func TestReadinessOriginalSubmissionAndApprovalReplayDoNotDuplicatePair(t *testing.T) {
	f, p := preparedOriginalRental(t)
	submitKey := ids.New("submit")
	v := f.observationWithKey(t, p.Session.ID, f.f.Seller.UserID, submitKey, false)
	repeat, e := f.s.SubmitReadinessObservation(ctx, f.observer, p.Session.ID, v.Bundle, submitKey)
	if e != nil || !repeat.Replayed || repeat.ID != v.ID || repeat.ConnectionEvidence != v.ConnectionEvidence || repeat.ReadinessEvidence != v.ReadinessEvidence {
		t.Fatal("submission replay changed original evidence pair", e)
	}
	key := ids.New("approve")
	in := readyDecision(v, "APPROVED")
	a, e := f.s.ReviewReadinessObservation(ctx, f.reviewer, v.ID, in, key, false)
	if e != nil {
		t.Fatal(e)
	}
	b, e := f.s.ReviewReadinessObservation(ctx, f.reviewer, v.ID, in, key, false)
	if e != nil || !b.Replayed || a.ID != b.ID || a.Version != b.Version || a.ConnectionEvidence != b.ConnectionEvidence {
		t.Fatal("approval replay duplicated original pair", e)
	}
	_, e = f.s.ReviewReadinessObservation(ctx, f.reviewer, v.ID, readyDecision(a, "REVOKED"), ids.New("revoke"), true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.ReviewReadinessObservation(ctx, f.reviewer, v.ID, in, key, false); e == nil {
		t.Fatal("revoked observation revived by old approval key")
	}
}
func TestReadinessSourceRevokedBetweenPartiesCannotStartPaidClock(t *testing.T) {
	f, p := preparedOriginalRental(t)
	device := f.observation(t, p.Session.ID, f.f.Seller.UserID, true)
	ready, e := f.s.DeviceReady(ctx, f.device, p.Session.ID, deviceReadyInput(f, p, device), ids.New("ready"))
	if e != nil {
		t.Fatal(e)
	}
	buyer := f.observation(t, p.Session.ID, f.p.UserID, true)
	revoker := financeTestActor(t, "OPERATOR", "rental:readiness:review")
	in := rental.SourceRevokeWrite{Reason: "READINESS_SOURCE_WITHDRAWN"}
	key := ids.New("revoke")
	revoked, e := f.s.RevokeReadinessSource(ctx, revoker, f.readySource.Digest(), in, key)
	if e != nil || !revoked.Revoked {
		t.Fatal(e)
	}
	again, e := f.s.RevokeReadinessSource(ctx, revoker, f.readySource.Digest(), in, key)
	if e != nil || !again.Replayed || again.ID != revoked.ID {
		t.Fatal(e)
	}
	_, e = f.s.ConfirmReady(ctx, f.p, p.Session.ID, rental.ReadyWrite{Expected: ready.Version, Environment: f.in.Environment, Connection: buyer.ConnectionEvidence, Readiness: buyer.ReadinessEvidence, Budget: f.in.Budget}, ids.New("start"))
	assertCode(t, e, fault.Conflict)
	state, e := f.s.Get(ctx, f.p, p.Session.ID)
	if e != nil || state.State != "READY_WAIT_BUYER" || state.Started != nil {
		t.Fatal("source revocation ignored", e)
	}
	current, e := f.s.GetReadinessObservation(ctx, f.p, p.Session.ID, buyer.ID)
	if e != nil || current.SourceCurrent || current.State != "APPROVED" {
		t.Fatal("history was rewritten or revoked source remained valid", e)
	}
}
func TestReadinessCannotMixEvidencePairsOrRewriteSignedObservation(t *testing.T) {
	f, p := preparedOriginalRental(t)
	a := f.observation(t, p.Session.ID, f.f.Seller.UserID, true)
	b := f.observation(t, p.Session.ID, f.f.Seller.UserID, true)
	in := deviceReadyInput(f, p, a)
	in.Readiness = b.ReadinessEvidence
	if _, e := f.s.DeviceReady(ctx, f.device, p.Session.ID, in, ids.New("mixed")); e == nil {
		t.Fatal("mixed archives admitted as one probe")
	}
	changed := a.Bundle
	changed.Reply.Scope.Original.Generation = "99"
	if _, e := f.s.SubmitReadinessObservation(ctx, f.observer, p.Session.ID, changed, ids.New("altered")); e == nil {
		t.Fatal("altered signed original scope accepted")
	}
	if _, e := f.s.SubmitReadinessObservation(ctx, f.observer, p.Session.ID, a.Bundle, ids.New("otherkey")); e == nil {
		t.Fatal("same original observation accepted under another key")
	}
}
func TestReadinessActionWithoutBothEvidenceChangesAndEventRollsBack(t *testing.T) {
	f, p := preparedOriginalRental(t)
	v := f.observation(t, p.Session.ID, f.f.Seller.UserID, false)
	e := db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		next := v
		next.State = "APPROVED"
		next.Version = 2
		next.ReviewedBy = f.reviewer.UserID
		if e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&next.Updated); e != nil {
			return e
		}
		raw, _ := json.Marshal(next)
		_, e := tx.Exec(ctx, `INSERT INTO p11.rental_readiness_actions(id,observation_id,version,actor_id,decision,reason_code,probe_reviewed,bundle_digest,key_digest,request_digest,safe_response,created_at) VALUES($1,$2,2,$3,'APPROVED','ORIGINAL_PREPARATION_PROBE_REVIEWED',true,$4,$5,$6,$7,$8)`, ids.New("action"), v.ID, f.reviewer.UserID, v.BundleDigest, outbox.Digest([]byte("originalkey")), strings.Repeat("a", 64), raw, next.Updated)
		return e
	})
	if e == nil {
		t.Fatal("review committed without pair/event")
	}
	actual, e := f.s.GetReadinessObservation(ctx, f.p, p.Session.ID, v.ID)
	if e != nil || actual.State != "PENDING" || actual.Version != 1 {
		t.Fatal("atomic rollback did not retain original pending state", e)
	}
}
func TestReadinessCurrentRolesStillRequiredOnReadsAndOldKeys(t *testing.T) {
	f, p := preparedOriginalRental(t)
	v := f.observation(t, p.Session.ID, f.f.Seller.UserID, false)
	key := ids.New("approve")
	in := readyDecision(v, "APPROVED")
	if _, e := f.s.ReviewReadinessObservation(ctx, f.reviewer, v.ID, in, key, false); e != nil {
		t.Fatal(e)
	}
	exec(t, `UPDATE p11.role_grants SET revoked_at=clock_timestamp() WHERE user_id=$1 AND role_code='OPERATOR'`, f.reviewer.UserID)
	if _, e := f.s.ReviewReadinessObservation(ctx, f.reviewer, v.ID, in, key, false); e == nil {
		t.Fatal("old key bypassed revoked role")
	}
	foreign := buyer(t)
	foreign.Scopes = append(foreign.Scopes, "rental:read")
	if _, e := f.s.GetReadinessObservation(ctx, foreign, p.Session.ID, v.ID); e == nil {
		t.Fatal("foreign participant read original observation")
	}
}
func TestReadinessSourceLockWaitObservesCommittedRevocation(t *testing.T) {
	f, p := preparedOriginalRental(t)
	v := f.observation(t, p.Session.ID, f.f.Seller.UserID, false)
	revoker := financeTestActor(t, "OPERATOR", "rental:readiness:review")
	race, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	writer, e := db.Pool.BeginTx(race, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if e != nil {
		t.Fatal(e)
	}
	defer writer.Rollback(ctx)
	if _, e = writer.Exec(race, `SELECT source_digest FROM p11.rental_readiness_sources WHERE source_digest=$1 FOR UPDATE`, f.readySource.Digest()); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		_, e := f.s.ReviewReadinessObservation(race, f.reviewer, v.ID, readyDecision(v, "APPROVED"), ids.New("approve"), false)
		done <- e
	}()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	waiting := false
	for !waiting {
		if e = db.Pool.QueryRow(race, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%rental_readiness_sources%FOR SHARE%')`).Scan(&waiting); e != nil {
			t.Fatal(e)
		}
		if waiting {
			break
		}
		select {
		case e := <-done:
			t.Fatal("approval escaped source lock", e)
		case <-race.Done():
			t.Fatal("source wait unobserved", race.Err())
		case <-tick.C:
		}
	}
	var now time.Time
	if e = writer.QueryRow(race, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		t.Fatal(e)
	}
	rid := ids.New("revocation")
	safe, _ := json.Marshal(rental.SourceRevocation{ID: rid, Digest: f.readySource.Digest(), Revoked: true, Created: now})
	if _, e = writer.Exec(race, `INSERT INTO p11.rental_readiness_source_revocations(id,source_digest,actor_id,reason_code,key_digest,request_digest,safe_response,created_at) VALUES($1,$2,$3,'SOURCE_KEY_COMPROMISED',$4,$5,$6,$7)`, rid, f.readySource.Digest(), revoker.UserID, outbox.Digest([]byte("originalrevocation")), strings.Repeat("e", 64), safe, now); e != nil {
		t.Fatal(e)
	}
	payload, _ := json.Marshal(map[string]string{"revocation_id": rid, "source_digest": f.readySource.Digest()})
	if _, e = writer.Exec(race, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_READY_SOURCE',$2,1,'RentalReadinessSourceRevoked','1.0',$3,'PENDING')`, ids.New("evt"), rid, payload); e != nil {
		t.Fatal(e)
	}
	if e = writer.Commit(race); e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-done:
		assertCode(t, e, fault.Conflict)
	case <-race.Done():
		t.Fatal("approval did not join", race.Err())
	}
	actual, e := f.s.GetReadinessObservation(ctx, f.p, p.Session.ID, v.ID)
	if e != nil || actual.State != "PENDING" || actual.SourceCurrent {
		t.Fatal("source lock waiter used stale revocation snapshot", e)
	}
}
