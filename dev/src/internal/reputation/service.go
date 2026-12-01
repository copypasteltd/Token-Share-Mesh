package reputation

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/internal/persistence"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

type Service struct{ DB *persistence.DB }

func (s *Service) UsesDB(db *persistence.DB) bool { return s != nil && s.DB != nil && s.DB == db }
func (s *Service) configured() error {
	if s == nil || s.DB == nil {
		return fault.New(fault.Unavailable, "Original trade reputation is unavailable")
	}
	return nil
}
func account(ctx context.Context, tx pgx.Tx, p identity.Principal, scope string) error {
	if e := p.RequireUser(scope); e != nil {
		return e
	}
	return identity.RequireCurrentTx(ctx, tx, p)
}

type original struct {
	id, buyer, seller, contract string
	version                     int64
}

func orderTx(ctx context.Context, tx pgx.Tx, id string) (original, error) {
	var o original
	e := tx.QueryRow(ctx, `SELECT id,buyer_id,seller_id,contract_hash,version FROM p11.orders WHERE id=$1 FOR UPDATE`, id).Scan(&o.id, &o.buyer, &o.seller, &o.contract, &o.version)
	if e == pgx.ErrNoRows {
		return o, missing()
	}
	return o, e
}
func party(ctx context.Context, tx pgx.Tx, p identity.Principal, o original, scope string) error {
	role := "BUYER"
	if p.UserID == o.seller {
		role = "SELLER"
	} else if p.UserID != o.buyer {
		return missing()
	}
	// Withdrawing supply permission must not erase a former party's right to
	// inspect or appeal its original trade. Creation still needs a current role.
	if scope != "review:create" {
		return account(ctx, tx, p, scope)
	}
	return identity.RequireRoleTx(ctx, tx, p, scope, role, true)
}
func orderForReview(ctx context.Context, tx pgx.Tx, id string) (original, error) {
	var order string
	if e := tx.QueryRow(ctx, `SELECT order_id FROM p11.review_contexts WHERE review_id=$1`, id).Scan(&order); e != nil {
		if e == pgx.ErrNoRows {
			return original{}, missing()
		}
		return original{}, e
	}
	return orderTx(ctx, tx, order)
}
func moderator(ctx context.Context, tx pgx.Tx, p identity.Principal, o original) error {
	if e := identity.RequireRoleTx(ctx, tx, p, "review:moderate", "SUPPORT", true); e != nil {
		return e
	}
	if p.UserID == o.buyer || p.UserID == o.seller {
		return fault.New(fault.Forbidden, "An independent review moderator is required")
	}
	return nil
}
func access(ctx context.Context, tx pgx.Tx, p identity.Principal, o original) (bool, error) {
	if p.UserID == o.buyer || p.UserID == o.seller {
		return false, party(ctx, tx, p, o, "review:read")
	}
	return true, moderator(ctx, tx, p, o)
}
func event(ctx context.Context, tx pgx.Tx, p identity.Principal, id string, v int64, action string, reference ...string) error {
	raw, e := json.Marshal(map[string]any{"review_id": id, "version": v, "policy_id": Policy})
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO p11.audit_events(id,actor_id,action,target_ref,request_id,safe_facts) VALUES($1,$2,$3,$4,$5,$6)`, ids.New("aud"), p.UserID, action, id, ids.New("req"), raw); e != nil {
		return e
	}
	aggregate, kind := id, "REVIEW"
	if len(reference) == 1 {
		aggregate = reference[0]
		kind = "REVIEW_APPEAL"
	}
	_, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,$2,$3,$4,$5,'3.0',$6,'PENDING')`, ids.New("evt"), kind, aggregate, v, action, raw)
	return e
}
func stored(v Review, status int) (outbox.StoredResult, error) {
	raw, e := json.Marshal(v)
	return outbox.StoredResult{Reference: v.ID, Body: raw, HTTPStatus: status}, e
}
func (s *Service) command(ctx context.Context, p identity.Principal, op, resource, key string, in any, authorize func(pgx.Tx) error, run func(pgx.Tx) (outbox.StoredResult, error)) (Review, error) {
	var v Review
	if e := s.configured(); e != nil {
		return v, e
	}
	raw, e := json.Marshal(in)
	if e != nil {
		return v, e
	}
	r, e := (outbox.Idempotency{DB: s.DB}).DoAuthorized(ctx, outbox.Command{Principal: p.UserID, PrincipalVersion: p.Version, Operation: op, Resource: resource, Key: key, Request: raw}, authorize, run)
	if e != nil {
		return v, e
	}
	if strictjson.Decode(r.Body, &v, 32768) != nil {
		return v, fault.New(fault.Unavailable, "Retain the original review journal")
	}
	v.Replayed = r.Replayed
	return v, nil
}
func reviewTx(ctx context.Context, tx pgx.Tx, id string) (Review, error) {
	var v Review
	e := tx.QueryRow(ctx, `SELECT id,order_id,author_id,subject_id,author_role,version,rating,safe_text,reliability,communication,description_accuracy,state,sample_class,transaction_environment,financial_state,dispute_open,signals,policy_id,created_at FROM p11.review_sample_facts WHERE id=$1`, id).Scan(&v.ID, &v.Order, &v.Author, &v.Subject, &v.AuthorRole, &v.Version, &v.Rating, &v.Comment, &v.Dimensions.Reliability, &v.Dimensions.Communication, &v.Dimensions.Description, &v.State, &v.Class, &v.Environment, &v.Financial, &v.Disputed, &v.Signals, &v.Policy, &v.Created)
	if e != nil {
		if e == pgx.ErrNoRows {
			return v, missing()
		}
		return v, e
	}
	var d Decision
	if v.Signals == nil {
		v.Signals = []string{}
	}
	e = tx.QueryRow(ctx, `SELECT id,version,actor_id,action,reason_code,statement,from_state,to_state,created_at FROM p11.review_decisions WHERE review_id=$1 ORDER BY version DESC LIMIT 1`, id).Scan(&d.ID, &d.Version, &d.Actor, &d.Action, &d.Reason, &d.Statement, &d.From, &d.To, &d.Created)
	if e != nil && e != pgx.ErrNoRows {
		return v, e
	}
	if e == nil {
		v.LastDecision = &d
	}
	v.OpenAppeals = []Appeal{}
	rows, e := tx.Query(ctx, `SELECT a.id,a.review_id,a.decision_version,a.author_id,a.reason_code,a.statement,a.created_at FROM p11.review_appeals a WHERE a.review_id=$1 AND NOT EXISTS(SELECT 1 FROM p11.review_appeal_outcomes x WHERE x.appeal_id=a.id) ORDER BY a.id LIMIT 10`, id)
	if e != nil {
		return v, e
	}
	defer rows.Close()
	for rows.Next() {
		var a Appeal
		if e = rows.Scan(&a.ID, &a.Review, &a.Version, &a.Author, &a.Reason, &a.Statement, &a.Created); e != nil {
			return v, e
		}
		v.OpenAppeals = append(v.OpenAppeals, a)
	}
	return v, rows.Err()
}
func mask(v Review, p identity.Principal, staff bool) Review {
	if v.State != "VISIBLE" && v.Author != p.UserID && !staff {
		v.Comment = ""
	}
	// Staff identities are audit data, not a public identity directory.
	if !staff && v.LastDecision != nil {
		copy := *v.LastDecision
		copy.Actor = ""
		v.LastDecision = &copy
	}
	return v
}
func (s *Service) Get(ctx context.Context, p identity.Principal, id string) (Review, error) {
	var v Review
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(id) {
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
		staff, e := access(ctx, tx, p, o)
		if e != nil {
			return e
		}
		v, e = reviewTx(ctx, tx, id)
		v = mask(v, p, staff)
		return e
	})
	return v, e
}
func (s *Service) Order(ctx context.Context, p identity.Principal, id string) (OrderReviews, error) {
	var v OrderReviews
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(id) {
		return v, invalid()
	}
	e := s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "review:read"); e != nil {
			return e
		}
		o, e := orderTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if e = party(ctx, tx, p, o, "review:read"); e != nil {
			return e
		}
		v = OrderReviews{Order: o.id, OrderVersion: o.version, Policy: Policy, Consent: Consent, Reasons: []string{}, Items: []Review{}}
		_, v.Reasons, e = qualificationTx(ctx, tx, o)
		if e != nil {
			return e
		}
		var own bool
		rows, e := tx.Query(ctx, `SELECT review_id FROM p11.review_contexts WHERE order_id=$1 ORDER BY review_id`, id)
		if e != nil {
			return e
		}
		names := []string{}
		for rows.Next() {
			var name string
			if e = rows.Scan(&name); e != nil {
				rows.Close()
				return e
			}
			names = append(names, name)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, name := range names {
			r, e := reviewTx(ctx, tx, name)
			if e != nil {
				return e
			}
			own = own || r.Author == p.UserID
			v.Items = append(v.Items, mask(r, p, false))
		}
		if own {
			v.Reasons = append(v.Reasons, "ALREADY_REVIEWED")
		}
		v.Eligible = len(v.Reasons) == 0
		return nil
	})
	return v, e
}
func qualificationTx(ctx context.Context, tx pgx.Tx, o original) (string, []string, error) {
	var qualification string
	var paid, refunded, qualified string
	var environments int64
	e := tx.QueryRow(ctx, `SELECT COALESCE((SELECT min(id::text) FROM p11.trade_qualifications WHERE order_id=$1 AND gross_fen>0),''),
 COALESCE((SELECT sum(gross_fen)::text FROM p11.trade_qualifications WHERE order_id=$1),'0'),
 COALESCE((SELECT sum(amount_fen)::text FROM p11.payments WHERE order_id=$1 AND state='SETTLED'),'0'),
 (SELECT count(DISTINCT environment) FROM p11.payments WHERE order_id=$1 AND state='SETTLED'),
 COALESCE((SELECT sum(amount_fen)::text FROM p11.refunds WHERE order_id=$1 AND state='SUCCEEDED'),'0')`, o.id).Scan(&qualification, &qualified, &paid, &environments, &refunded)
	if e != nil {
		return "", nil, e
	}
	reasons := []string{}
	if qualification == "" || qualified == "0" {
		reasons = append(reasons, "NO_QUALIFIED_TRADE")
	}
	if paid == "0" || environments != 1 {
		reasons = append(reasons, "NO_CONFIRMED_ORIGINAL_PAYMENT")
	}
	var valid bool
	if e = tx.QueryRow(ctx, `SELECT $1::numeric >= $2::numeric AND $1::numeric>0 AND $3::numeric>0`, paid, refunded, qualified).Scan(&valid); e != nil {
		return "", nil, e
	}
	if !valid && paid != "0" {
		reasons = append(reasons, "FINANCIAL_FACTS_REQUIRE_REVIEW")
	}
	return qualification, reasons, nil
}
func (s *Service) Create(ctx context.Context, p identity.Principal, id string, in Write, key string) (Review, error) {
	if !ids.Valid(id) || in.Validate() != nil {
		return Review{}, invalid()
	}
	var o original
	auth := func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "review:create"); e != nil {
			return e
		}
		var e error
		o, e = orderTx(ctx, tx, id)
		if e != nil {
			return e
		}
		return party(ctx, tx, p, o, "review:create")
	}
	return s.command(ctx, p, "createReview", id, key, in, auth, func(tx pgx.Tx) (outbox.StoredResult, error) {
		if o.version != in.ExpectedVersion {
			return outbox.StoredResult{}, conflict()
		}
		q, reasons, e := qualificationTx(ctx, tx, o)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if len(reasons) != 0 {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Only the original qualified paid trade can be reviewed")
		}
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.reviews WHERE order_id=$1 AND author_id=$2)`, id, p.UserID).Scan(&exists); e != nil {
			return outbox.StoredResult{}, e
		}
		if exists {
			return outbox.StoredResult{}, conflict()
		}
		subject := o.seller
		if p.UserID == o.seller {
			subject = o.buyer
		}
		rid := ids.New("review")
		if _, e = tx.Exec(ctx, `INSERT INTO p11.reviews(id,order_id,author_id,rating,safe_text,state) VALUES($1,$2,$3,$4,$5,'VISIBLE')`, rid, id, p.UserID, in.Rating, in.Comment); e != nil {
			return outbox.StoredResult{}, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.review_contexts(review_id,order_id,buyer_id,seller_id,subject_id,contract_hash,qualification_id,policy_id,visibility_consent_version,relationship_declared,reliability,communication,description_accuracy) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, rid, id, o.buyer, o.seller, subject, o.contract, q, Policy, in.Consent, *in.Related, in.Dimensions.Reliability, in.Dimensions.Communication, in.Dimensions.Description); e != nil {
			return outbox.StoredResult{}, e
		}
		if e = event(ctx, tx, p, rid, 1, "REVIEW_CREATED"); e != nil {
			return outbox.StoredResult{}, e
		}
		v, e := reviewTx(ctx, tx, rid)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		return stored(v, 201)
	})
}
