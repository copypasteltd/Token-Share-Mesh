package integration_test

// SOURCE_ONLY / NOT_RUN. Native database plus synthetic independent manual
// records. No real cleanup witness, funds or device qualification is supplied.
import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/internal/rental"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
)

func inspectionDecision(v rental.InspectionView, decision string) rental.InspectionReviewWrite {
	reason := "INDEPENDENT_PHYSICAL_CHECK_CONFIRMED"
	if decision == "REJECTED" {
		reason = "INSUFFICIENT_WITNESSES"
	}
	if decision == "REVOKED" {
		reason = "EVIDENCE_WITHDRAWN"
	}
	return rental.InspectionReviewWrite{Expected: v.Version, BundleDigest: v.BundleDigest, Decision: decision, Reason: reason, WitnessesReviewed: decision == "APPROVED"}
}
func TestInspectionPendingSubmitFreezesOriginalBundleKeyAndCannotApproveItself(t *testing.T) {
	f := cleanupOriginalRental(t)
	r, _ := f.report(t)
	bundle := f.inspectionBundle(t, r, "RENTAL_WORK_STOPPED", true)
	key := ids.New("submit")
	v, e := f.service.SubmitCleanupInspection(ctx, f.observer, r.Scope.Session, bundle, key)
	if e != nil || v.State != "PENDING" || v.Version != 1 || v.PhysicalReleased || v.BudgetReleased {
		t.Fatal("pending original manual record", e)
	}
	f.physical(t, "CLEANING", false)
	replay, e := f.service.SubmitCleanupInspection(ctx, f.observer, r.Scope.Session, bundle, key)
	if e != nil || !replay.Replayed || replay.ID != v.ID {
		t.Fatal("submission replay", e)
	}
	if _, e = f.service.SubmitCleanupInspection(ctx, f.observer, r.Scope.Session, bundle, ids.New("newkey")); e == nil {
		t.Fatal("new key silently replaced original submission")
	}
	for _, actor := range []string{"observer", "provisioner"} {
		principal := f.observer
		if actor == "provisioner" {
			principal = f.provisioner
		}
		principal.Scopes = append(principal.Scopes, "rental:cleanup:review")
		_, e = f.service.ReviewCleanupInspection(ctx, principal, v.ID, inspectionDecision(v, "APPROVED"), ids.New("self"), false)
		assertCode(t, e, fault.Forbidden)
	}
	if _, e = db.Pool.Exec(ctx, `UPDATE p11.evidence SET decision='APPROVED',reviewed_by=$2 WHERE id=$1`, v.Evidence, f.reviewer.UserID); e == nil {
		t.Fatal("direct evidence update bypassed immutable action")
	}
	if _, e = db.Pool.Exec(ctx, `UPDATE p11.rental_cleanup_inspections SET all_clear=false WHERE id=$1`, v.ID); e == nil {
		t.Fatal("original bundle overwritten")
	}
}
func TestInspectionUnresolvedWitnessCannotBecomeApprovedOrUnlockOriginal(t *testing.T) {
	f := cleanupOriginalRental(t)
	r, _ := f.report(t)
	bundle := f.inspectionBundle(t, r, "RENTAL_RESIDUALS_CLEARED", false)
	v, e := f.service.SubmitCleanupInspection(ctx, f.observer, r.Scope.Session, bundle, ids.New("submit"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.service.ReviewCleanupInspection(ctx, f.reviewer, v.ID, inspectionDecision(v, "APPROVED"), ids.New("approve"), false)
	assertCode(t, e, fault.Conflict)
	rejected, e := f.service.ReviewCleanupInspection(ctx, f.reviewer, v.ID, inspectionDecision(v, "REJECTED"), ids.New("reject"), false)
	if e != nil || rejected.State != "REJECTED" {
		t.Fatal(e)
	}
	if _, e = f.service.ReviewCleanupInspection(ctx, f.reviewer, v.ID, inspectionDecision(rejected, "APPROVED"), ids.New("change"), false); e == nil {
		t.Fatal("rejected record reused as new approval")
	}
	f.physical(t, "CLEANING", false)
}
func TestInspectionSourceRevocationInvalidatesExistingApprovalAndIsIrreversible(t *testing.T) {
	f := cleanupOriginalRental(t)
	r, _ := f.report(t)
	a := f.inspection(t, r, "RENTAL_WORK_STOPPED", true)
	b := f.inspection(t, r, "RENTAL_RESIDUALS_CLEARED", true)
	revoker := financeTestActor(t, "OPERATOR", "rental:cleanup:review")
	key := ids.New("revoke")
	in := rental.SourceRevokeWrite{Reason: "SOURCE_KEY_COMPROMISED"}
	revoked, e := f.service.RevokeInspectionSource(ctx, revoker, f.inspectionSource.Digest(), in, key)
	if e != nil || !revoked.Revoked {
		t.Fatal(e)
	}
	repeated, e := f.service.RevokeInspectionSource(ctx, revoker, f.inspectionSource.Digest(), in, key)
	if e != nil || !repeated.Replayed || repeated.ID != revoked.ID {
		t.Fatal("revocation identity changed", e)
	}
	sources, e := f.service.ListInspectionSources(ctx, f.reviewer, r.Scope.Session)
	if e != nil || len(sources.Items) != 1 || sources.Items[0].Current {
		t.Fatal("revoked source still current", e)
	}
	current, e := f.service.GetCleanupInspection(ctx, f.reviewer, a.ID)
	if e != nil || current.SourceCurrent || current.State != "APPROVED" {
		t.Fatal("old approval rewritten instead of invalidated", e)
	}
	_, e = f.service.ConfirmCleanup(ctx, f.reviewer, r.Scope.Session, rental.CleanupReviewWrite{Expected: r.Session.Version, Report: r.ID, Decision: "CONFIRMED", Reason: "ORIGINAL_CLEANUP_CORROBORATED", StoppedEvidence: a.Evidence, ResidualEvidence: b.Evidence}, ids.New("confirm"))
	assertCode(t, e, fault.Conflict)
	f.physical(t, "CLEANING", false)
	if _, e = db.Pool.Exec(ctx, `DELETE FROM p11.rental_cleanup_inspection_source_revocations WHERE id=$1`, revoked.ID); e == nil {
		t.Fatal("source revocation deleted")
	}
}
func TestInspectionTamperedWitnessAndUnknownSourceCreateNoEvidence(t *testing.T) {
	f := cleanupOriginalRental(t)
	r, _ := f.report(t)
	bundle := f.inspectionBundle(t, r, "RENTAL_WORK_STOPPED", true)
	bundle.WitnessesUTF8[0] = strings.Replace(bundle.WitnessesUTF8[0], "physical_", "other_", 1)
	if _, e := f.service.SubmitCleanupInspection(ctx, f.observer, r.Scope.Session, bundle, ids.New("bad")); e == nil {
		t.Fatal("altered witness authenticated")
	}
	bundle = f.inspectionBundle(t, r, "RENTAL_WORK_STOPPED", true)
	bundle.Statement.Source = "source_unknown"
	if _, e := f.service.SubmitCleanupInspection(ctx, f.observer, r.Scope.Session, bundle, ids.New("bad")); e == nil {
		t.Fatal("submitted key chose trust root")
	}
	var count int
	if e := db.Pool.QueryRow(ctx, `SELECT count(*) FROM p11.rental_cleanup_inspections WHERE report_id=$1`, r.ID).Scan(&count); e != nil || count != 0 {
		t.Fatal("rejected signature left evidence", count, e)
	}
}
func TestInspectionActionCannotCommitWithoutOriginalEvidenceAndEvent(t *testing.T) {
	f := cleanupOriginalRental(t)
	r, _ := f.report(t)
	v := f.inspection(t, r, "RENTAL_WORK_STOPPED", false)
	e := db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		next := v
		next.Version = 2
		next.State = "APPROVED"
		next.ReviewedBy = f.reviewer.UserID
		if e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&next.Updated); e != nil {
			return e
		}
		raw, _ := json.Marshal(next)
		_, e := tx.Exec(ctx, `INSERT INTO p11.rental_cleanup_inspection_actions(id,inspection_id,version,actor_id,decision,reason_code,witnesses_reviewed,bundle_digest,key_digest,request_digest,safe_response,created_at) VALUES($1,$2,2,$3,'APPROVED','INDEPENDENT_PHYSICAL_CHECK_CONFIRMED',true,$4,$5,$6,$7,$8)`, ids.New("action"), v.ID, f.reviewer.UserID, v.BundleDigest, outbox.Digest([]byte("original_key")), strings.Repeat("a", 64), raw, next.Updated)
		return e
	})
	if e == nil {
		t.Fatal("inspection action committed without evidence/event")
	}
	current, e := f.service.GetCleanupInspection(ctx, f.reviewer, v.ID)
	if e != nil || current.Version != 1 || current.State != "PENDING" {
		t.Fatal("failed atomic action changed evidence", e)
	}
}

func TestInspectionApprovalWaitingForSourceLockObservesCommittedRevocation(t *testing.T) {
	f := cleanupOriginalRental(t)
	report, _ := f.report(t)
	v := f.inspection(t, report, "RENTAL_WORK_STOPPED", false)
	revoker := financeTestActor(t, "OPERATOR", "rental:cleanup:review")
	race, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	writer, e := db.Pool.BeginTx(race, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if e != nil {
		t.Fatal(e)
	}
	defer writer.Rollback(ctx)
	if _, e = writer.Exec(race, `SELECT source_digest FROM p11.rental_cleanup_inspection_sources WHERE source_digest=$1 FOR UPDATE`, f.inspectionSource.Digest()); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		_, e := f.service.ReviewCleanupInspection(race, f.reviewer, v.ID, inspectionDecision(v, "APPROVED"), ids.New("approve"), false)
		done <- e
	}()
	// A separate connection establishes the actual blocked source lock. No sleep
	// supplies authority or hides a failure; a timeout is a failing test outcome.
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	waiting := false
	for !waiting {
		if e = db.Pool.QueryRow(race, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%rental_cleanup_inspection_sources%FOR SHARE%')`).Scan(&waiting); e != nil {
			t.Fatal(e)
		}
		if waiting {
			break
		}
		select {
		case e := <-done:
			t.Fatal("approval completed before held source lock", e)
		case <-race.Done():
			t.Fatal("source lock wait not observed", race.Err())
		case <-tick.C:
		}
	}
	var now time.Time
	if e = writer.QueryRow(race, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		t.Fatal(e)
	}
	revocationID := ids.New("revocation")
	safe, _ := json.Marshal(rental.SourceRevocation{ID: revocationID, Digest: f.inspectionSource.Digest(), Revoked: true, Created: now})
	if _, e = writer.Exec(race, `INSERT INTO p11.rental_cleanup_inspection_source_revocations(id,source_digest,actor_id,reason_code,key_digest,request_digest,safe_response,created_at) VALUES($1,$2,$3,'SOURCE_KEY_COMPROMISED',$4,$5,$6,$7)`, revocationID, f.inspectionSource.Digest(), revoker.UserID, outbox.Digest([]byte("original_source_revoke")), strings.Repeat("f", 64), safe, now); e != nil {
		t.Fatal(e)
	}
	payload, _ := json.Marshal(map[string]string{"source_digest": f.inspectionSource.Digest(), "revocation_id": revocationID, "reason_code": "SOURCE_KEY_COMPROMISED"})
	if _, e = writer.Exec(race, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_INSPECTION_SOURCE',$2,1,'RentalInspectionSourceRevoked','1.0',$3,'PENDING')`, ids.New("evt"), revocationID, payload); e != nil {
		t.Fatal(e)
	}
	if e = writer.Commit(race); e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-done:
		assertCode(t, e, fault.Conflict)
	case <-race.Done():
		t.Fatal("blocked approval did not finish", race.Err())
	}
	actual, e := f.service.GetCleanupInspection(ctx, f.reviewer, v.ID)
	if e != nil || actual.State != "PENDING" || actual.SourceCurrent {
		t.Fatal("approval ignored concurrent source revocation", e)
	}
	f.physical(t, "CLEANING", false)
}

func TestInspectionReadAndReplayStillRequireCurrentIndependentRoles(t *testing.T) {
	f := cleanupOriginalRental(t)
	r, _ := f.report(t)
	v := f.inspection(t, r, "RENTAL_WORK_STOPPED", false)
	if _, e := f.service.GetCleanupInspection(ctx, f.buyer, v.ID); e == nil {
		t.Fatal("buyer read independent witness desk")
	}
	key := ids.New("approve")
	approved, e := f.service.ReviewCleanupInspection(ctx, f.reviewer, v.ID, inspectionDecision(v, "APPROVED"), key, false)
	if e != nil || approved.Version != 2 {
		t.Fatal(e)
	}
	exec(t, `UPDATE p11.role_grants SET revoked_at=clock_timestamp() WHERE user_id=$1 AND role_code='OPERATOR'`, f.reviewer.UserID)
	if _, e = f.service.ReviewCleanupInspection(ctx, f.reviewer, v.ID, inspectionDecision(v, "APPROVED"), key, false); e == nil {
		t.Fatal("old idempotency key bypassed reviewer revocation")
	}
}
