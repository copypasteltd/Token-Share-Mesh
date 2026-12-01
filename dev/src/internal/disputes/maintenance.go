package disputes

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// RetireOne is owned by the native host's bounded maintenance loop. SQL alone
// enforces a hold deadline even if the host was down; this records retirement.
// No timeout manufactures a verdict, payment, refund or channel receipt.
func (s *Service) RetireOne(ctx context.Context) (bool, error) {
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return false, e
	}
	defer end()
	worked := false
	e = s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		var id string
		e := tx.QueryRow(ctx, `SELECT c.dispute_id FROM p11.dispute_contexts c JOIN p11.disputes d ON d.id=c.dispute_id JOIN p11.dispute_holds h ON h.dispute_id=c.dispute_id
   WHERE (d.state='DECIDED' AND c.appeal_due_at<=clock_timestamp()) OR (h.state='ACTIVE' AND h.expires_at<=clock_timestamp()) OR
    (d.state<>'CLOSED' AND NOT c.escalated AND (c.decision_due_at<=clock_timestamp() OR c.assigned_to IS NULL AND c.response_due_at<=clock_timestamp())) OR
    EXISTS(SELECT 1 FROM p11.dispute_copy_grants g WHERE g.dispute_id=c.dispute_id AND g.state='ACTIVE' AND (g.expires_at<=clock_timestamp() OR EXISTS(SELECT 1 FROM p11.evidence_grants e WHERE e.id=g.grant_id AND e.revoked_at IS NOT NULL) OR d.state='CLOSED' OR g.reviewer_id IS DISTINCT FROM c.assigned_to OR g.assignment_version<>c.assignment_version OR NOT EXISTS(SELECT 1 FROM p11.users u JOIN p11.role_grants r ON r.user_id=u.id AND r.role_code='SUPPORT' AND r.scope_ref='self' AND r.revoked_at IS NULL AND (r.expires_at IS NULL OR r.expires_at>clock_timestamp()) WHERE u.id=g.reviewer_id AND u.state='ACTIVE'))) ORDER BY c.dispute_id LIMIT 1`).Scan(&id)
		if e == pgx.ErrNoRows {
			return nil
		}
		if e != nil {
			return e
		}
		r, e := recordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		now, e := nowTx(ctx, tx)
		if e != nil {
			return e
		}
		if r.State == "DECIDED" && r.AppealDue != nil && !r.AppealDue.After(now) {
			worked = true
			return closeTx(ctx, tx, r, nil)
		}
		var copy string
		e = tx.QueryRow(ctx, `SELECT g.grant_id FROM p11.dispute_copy_grants g WHERE g.dispute_id=$1 AND g.state='ACTIVE' AND (g.expires_at<=clock_timestamp() OR EXISTS(SELECT 1 FROM p11.evidence_grants e WHERE e.id=g.grant_id AND e.revoked_at IS NOT NULL) OR $2='CLOSED' OR g.reviewer_id IS DISTINCT FROM NULLIF($3,'') OR g.assignment_version<>$4 OR NOT EXISTS(SELECT 1 FROM p11.users u JOIN p11.role_grants a ON a.user_id=u.id AND a.role_code='SUPPORT' AND a.scope_ref='self' AND a.revoked_at IS NULL AND (a.expires_at IS NULL OR a.expires_at>clock_timestamp()) WHERE u.id=g.reviewer_id AND u.state='ACTIVE')) ORDER BY g.grant_id LIMIT 1 FOR UPDATE`, id, r.State, r.Reviewer, r.Assignment).Scan(&copy)
		if e != nil && e != pgx.ErrNoRows {
			return e
		}
		if e == nil {
			if _, e = tx.Exec(ctx, `UPDATE p11.evidence_grants SET revoked_at=clock_timestamp() WHERE id=$1 AND revoked_at IS NULL`, copy); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `UPDATE p11.dispute_copy_grants SET state=CASE WHEN expires_at<=clock_timestamp() THEN 'EXPIRED' ELSE 'REVOKED' END,cipher_body=NULL,version=version+1,updated_at=clock_timestamp() WHERE grant_id=$1`, copy); e != nil {
				return e
			}
			worked = true
			return actionTx(ctx, tx, r, nil, "COPY_RETIRED", "EXPIRED_OR_REVIEWER_NO_LONGER_AUTHORIZED", copy, r.State, "")
		}
		tag, e := tx.Exec(ctx, `UPDATE p11.dispute_holds SET state='EXPIRED',case_version=$2,updated_at=clock_timestamp() WHERE dispute_id=$1 AND state='ACTIVE' AND expires_at<=clock_timestamp()`, id, r.Version+1)
		if e != nil {
			return e
		}
		if tag.RowsAffected() == 1 {
			worked = true
			return actionTx(ctx, tx, r, nil, "HOLD_EXPIRED", "PUBLISHED_ORIGINAL_ORDER_HOLD_LIMIT", "", r.State, "")
		}
		if r.State != "CLOSED" && !r.Escalated && (!r.DecisionDue.After(now) || r.Reviewer == "" && !r.ResponseDue.After(now)) {
			if _, e = tx.Exec(ctx, `UPDATE p11.dispute_contexts SET escalated=true WHERE dispute_id=$1`, id); e != nil {
				return e
			}
			worked = true
			return actionTx(ctx, tx, r, nil, "ESCALATE", "PUBLISHED_RESPONSE_OR_DECISION_OVERDUE", "", r.State, "")
		}
		return nil
	})
	return worked, e
}
