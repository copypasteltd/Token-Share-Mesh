package reputation

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
)

func (s *Service) Appeal(ctx context.Context, p identity.Principal, id string, in AppealInput, key string) (Review, error) {
	if !ids.Valid(id) || in.Validate() != nil {
		return Review{}, invalid()
	}
	var o original
	auth := func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "review:appeal"); e != nil {
			return e
		}
		var e error
		o, e = orderForReview(ctx, tx, id)
		if e != nil {
			return e
		}
		return party(ctx, tx, p, o, "review:appeal")
	}
	return s.command(ctx, p, "createReviewAppeal", id, key, in, auth, func(tx pgx.Tx) (outbox.StoredResult, error) {
		v, e := reviewTx(ctx, tx, id)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if v.Version != in.ExpectedVersion {
			return outbox.StoredResult{}, conflict()
		}
		var duplicate bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.review_appeals WHERE review_id=$1 AND author_id=$2 AND decision_version=$3)`, id, p.UserID, v.Version).Scan(&duplicate); e != nil {
			return outbox.StoredResult{}, e
		}
		if duplicate {
			return outbox.StoredResult{}, conflict()
		}
		appeal := ids.New("reviewappeal")
		if _, e = tx.Exec(ctx, `INSERT INTO p11.review_appeals(id,review_id,author_id,decision_version,reason_code,statement) VALUES($1,$2,$3,$4,$5,$6)`, appeal, id, p.UserID, v.Version, in.Reason, in.Statement); e != nil {
			return outbox.StoredResult{}, e
		}
		if e = event(ctx, tx, p, id, v.Version, "REVIEW_APPEALED", appeal); e != nil {
			return outbox.StoredResult{}, e
		}
		v, e = reviewTx(ctx, tx, id)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		return stored(mask(v, p, false), 201)
	})
}

// This is a versioned manual governance decision, not an automatic fraud verdict.
// It has no payment, settlement, seller-role or device-qualification dependency.
func (s *Service) Decide(ctx context.Context, p identity.Principal, id string, in DecisionInput, key string) (Review, error) {
	target, e := in.target()
	if e != nil || !ids.Valid(id) {
		return Review{}, invalid()
	}
	var o original
	auth := func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "review:moderate"); e != nil {
			return e
		}
		var e error
		o, e = orderForReview(ctx, tx, id)
		if e != nil {
			return e
		}
		return moderator(ctx, tx, p, o)
	}
	return s.command(ctx, p, "decideReviewModeration", id, key, in, auth, func(tx pgx.Tx) (outbox.StoredResult, error) {
		v, e := reviewTx(ctx, tx, id)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if v.Version != in.ExpectedVersion {
			return outbox.StoredResult{}, conflict()
		}
		next := target
		if next == "UNCHANGED" {
			next = v.State
		}
		if in.Action != "CONFIRM" && next == v.State {
			return outbox.StoredResult{}, conflict()
		}
		if in.Appeal != "" {
			var appealedVersion int64
			var priorActor *string
			var answered bool
			e = tx.QueryRow(ctx, `SELECT a.decision_version,d.actor_id,EXISTS(SELECT 1 FROM p11.review_appeal_outcomes x WHERE x.appeal_id=a.id)
    FROM p11.review_appeals a LEFT JOIN p11.review_decisions d ON d.review_id=a.review_id AND d.version=a.decision_version WHERE a.id=$1 AND a.review_id=$2`, in.Appeal, id).Scan(&appealedVersion, &priorActor, &answered)
			if e == pgx.ErrNoRows {
				return outbox.StoredResult{}, missing()
			}
			if e != nil {
				return outbox.StoredResult{}, e
			}
			if answered || appealedVersion > v.Version {
				return outbox.StoredResult{}, conflict()
			}
			if priorActor != nil && *priorActor == p.UserID || v.LastDecision != nil && v.LastDecision.Actor == p.UserID {
				return outbox.StoredResult{}, fault.New(fault.Forbidden, "An appeal requires a different independent moderator")
			}
			if in.AppealOutcome == "UPHELD" && in.Action != "CONFIRM" || in.AppealOutcome == "OVERTURNED" && (in.Action == "CONFIRM" || next == v.State) {
				return outbox.StoredResult{}, invalid()
			}
		}
		decision := ids.New("reviewdecision")
		var evidence, digest *string
		if in.Reason == "PROVEN_MANIPULATION" {
			var raw []byte
			var hash string
			e = tx.QueryRow(ctx, `SELECT e.scope_snapshot,e.digest FROM p11.evidence e JOIN p11.users u ON u.id=e.reviewed_by AND u.state='ACTIVE'
    JOIN p11.role_grants g ON g.user_id=u.id AND g.role_code='AUDITOR' AND g.scope_ref='self' AND g.revoked_at IS NULL AND (g.expires_at IS NULL OR g.expires_at>clock_timestamp())
    WHERE e.id=$1 AND e.evidence_type='REPUTATION_ASSOCIATION_1' AND e.decision='APPROVED' AND e.reviewed_by NOT IN($2,$3,$4)
    AND e.valid_from<=clock_timestamp() AND e.valid_until>clock_timestamp() AND e.seller_id=$4 FOR SHARE OF e,u,g`, in.Evidence, p.UserID, o.buyer, o.seller).Scan(&raw, &hash)
			if e == pgx.ErrNoRows {
				return outbox.StoredResult{}, fault.New(fault.Forbidden, "Independent current association evidence is required")
			}
			if e != nil {
				return outbox.StoredResult{}, e
			}
			expected, _ := json.Marshal(map[string]string{"profile_id": "P11_REPUTATION_ASSOCIATION_1", "review_id": id, "order_id": o.id, "contract_hash": o.contract, "reason_code": "PROVEN_MANIPULATION"})
			var matches bool
			if e = tx.QueryRow(ctx, `SELECT $1::jsonb=$2::jsonb`, raw, expected).Scan(&matches); e != nil {
				return outbox.StoredResult{}, e
			}
			if !matches {
				return outbox.StoredResult{}, fault.New(fault.Forbidden, "Original association evidence scope does not match")
			}
			evidence = &in.Evidence
			digest = &hash
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.review_decisions(id,review_id,version,actor_id,action,reason_code,statement,from_state,to_state,evidence_id,evidence_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, decision, id, v.Version+1, p.UserID, in.Action, in.Reason, in.Statement, v.State, next, evidence, digest); e != nil {
			return outbox.StoredResult{}, e
		}
		if _, e = tx.Exec(ctx, `UPDATE p11.reviews SET state=$2 WHERE id=$1`, id, next); e != nil {
			return outbox.StoredResult{}, e
		}
		if _, e = tx.Exec(ctx, `UPDATE p11.review_contexts SET version=version+1,updated_at=clock_timestamp() WHERE review_id=$1 AND version=$2`, id, v.Version); e != nil {
			return outbox.StoredResult{}, e
		}
		if in.Appeal != "" {
			reason := "ORIGINAL_DECISION_CONFIRMED"
			if in.AppealOutcome == "OVERTURNED" {
				reason = "APPEAL_EVIDENCE_CONFIRMED"
			}
			if _, e = tx.Exec(ctx, `INSERT INTO p11.review_appeal_outcomes(id,appeal_id,review_id,decision_id,decision_version,actor_id,outcome,reason_code,statement) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, ids.New("reviewoutcome"), in.Appeal, id, decision, v.Version+1, p.UserID, in.AppealOutcome, reason, in.Statement); e != nil {
				return outbox.StoredResult{}, e
			}
		}
		if e = event(ctx, tx, p, id, v.Version+1, "REVIEW_GOVERNED"); e != nil {
			return outbox.StoredResult{}, e
		}
		v, e = reviewTx(ctx, tx, id)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		return stored(v, 200)
	})
}
func (s *Service) Queue(ctx context.Context, p identity.Principal, after string, limit int) (QueuePage, error) {
	v := QueuePage{Items: []Review{}}
	if e := s.configured(); e != nil {
		return v, e
	}
	if !page(after, limit) {
		return v, invalid()
	}
	e := s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if e := identity.RequireRoleTx(ctx, tx, p, "review:moderate", "SUPPORT", true); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT c.review_id FROM p11.review_contexts c JOIN p11.reviews r ON r.id=c.review_id
   WHERE c.review_id::text>$1 AND $2 NOT IN(c.buyer_id,c.seller_id) AND (r.state='HELD' OR EXISTS(SELECT 1 FROM p11.review_appeals a WHERE a.review_id=r.id AND NOT EXISTS(SELECT 1 FROM p11.review_appeal_outcomes x WHERE x.appeal_id=a.id))) ORDER BY c.review_id LIMIT $3`, after, p.UserID, limit+1)
		if e != nil {
			return e
		}
		names := []string{}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			names = append(names, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(names) > limit {
			next := names[limit-1]
			v.Next = &next
			names = names[:limit]
		}
		for _, id := range names {
			r, e := reviewTx(ctx, tx, id)
			if e != nil {
				return e
			}
			v.Items = append(v.Items, r)
		}
		return nil
	})
	return v, e
}
func (s *Service) History(ctx context.Context, p identity.Principal, id, after string, limit int) (HistoryPage, error) {
	v := HistoryPage{Review: id, Items: []HistoryEntry{}}
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(id) || !page(after, limit) {
		return v, invalid()
	}
	e := s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "review:read"); e != nil {
			return e
		}
		o, e := orderForReview(ctx, tx, id)
		if e != nil {
			return e
		}
		if _, e = access(ctx, tx, p, o); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT id,kind,version,action,reason_code,statement,appeal_id,created_at FROM (
   SELECT id,'DECISION' AS kind,version,action,reason_code,statement,''::text AS appeal_id,created_at FROM p11.review_decisions WHERE review_id=$1
   UNION ALL SELECT id,'APPEAL',decision_version,'APPEAL',reason_code,statement,id::text,created_at FROM p11.review_appeals WHERE review_id=$1
   UNION ALL SELECT id,'APPEAL_OUTCOME',decision_version,outcome,reason_code,statement,appeal_id::text,created_at FROM p11.review_appeal_outcomes WHERE review_id=$1
  ) h WHERE id::text>$2 ORDER BY id LIMIT $3`, id, after, limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var h HistoryEntry
			if e = rows.Scan(&h.ID, &h.Kind, &h.Version, &h.Action, &h.Reason, &h.Statement, &h.Appeal, &h.Created); e != nil {
				return e
			}
			v.Items = append(v.Items, h)
		}
		if len(v.Items) > limit {
			next := v.Items[limit-1].ID
			v.Next = &next
			v.Items = v.Items[:limit]
		}
		return rows.Err()
	})
	return v, e
}
