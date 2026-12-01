package disputes

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/internal/persistence"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"sync"
	"time"
)

type Config struct {
	DB            *persistence.DB
	Policy        Policy
	ActiveCopyKey string
	CopyKeys      map[string][]byte
}
type Service struct {
	db        *persistence.DB
	policy    Policy
	keys      map[string][]byte
	activeKey string
	mu        sync.Mutex
	closed    bool
	life      context.Context
	cancel    context.CancelFunc
	work      sync.WaitGroup
	closeOnce sync.Once
	keyMu     sync.RWMutex
}

func New(c Config) (*Service, error) {
	if c.DB == nil || c.Policy.Validate() != nil || len(c.CopyKeys) > 3 || c.ActiveCopyKey != "" && !ids.Valid(c.ActiveCopyKey) {
		return nil, unavailable()
	}
	for id, key := range c.CopyKeys {
		if !ids.Valid(id) || len(key) != 32 {
			return nil, unavailable()
		}
	}
	if c.ActiveCopyKey != "" && len(c.CopyKeys[c.ActiveCopyKey]) != 32 {
		return nil, unavailable()
	}
	life, cancel := context.WithCancel(context.Background())
	s := &Service{db: c.DB, policy: c.Policy, keys: map[string][]byte{}, activeKey: c.ActiveCopyKey, life: life, cancel: cancel}
	for id, key := range c.CopyKeys {
		s.keys[id] = append([]byte(nil), key...)
	}
	return s, nil
}
func (s *Service) UsesDB(db *persistence.DB) bool { return s != nil && s.db != nil && s.db == db }
func (s *Service) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.cancel()
		s.mu.Unlock()
		s.work.Wait()
		s.keyMu.Lock()
		defer s.keyMu.Unlock()
		for id, k := range s.keys {
			clear(k)
			delete(s.keys, id)
		}
	})
}
func (s *Service) enter(parent context.Context) (context.Context, func(), error) {
	if s == nil || parent == nil || parent.Err() != nil {
		return nil, nil, unavailable()
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, nil, unavailable()
	}
	s.work.Add(1)
	s.mu.Unlock()
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(s.life, cancel)
	return ctx, func() { stop(); cancel(); s.work.Done() }, nil
}
func account(ctx context.Context, tx pgx.Tx, p identity.Principal, scope string) error {
	if e := p.RequireUser(scope); e != nil {
		return e
	}
	return identity.RequireCurrentTx(ctx, tx, p)
}

type original struct {
	id, buyer, seller, contract, state, mode, privacy string
	version                                           int64
	deadline                                          time.Time
}
type record struct {
	Case
	o               original
	created         time.Time
	holdLimit       time.Time
	priorReviewer   string
	currentDecision string
	decisionRound   int
}

func orderTx(ctx context.Context, tx pgx.Tx, id string) (original, error) {
	var o original
	e := tx.QueryRow(ctx, `SELECT id,buyer_id,seller_id,contract_hash,state,mode,privacy,version,deadline FROM p11.orders WHERE id=$1 FOR UPDATE`, id).Scan(&o.id, &o.buyer, &o.seller, &o.contract, &o.state, &o.mode, &o.privacy, &o.version, &o.deadline)
	if e == pgx.ErrNoRows {
		return o, missing()
	}
	return o, e
}
func member(p identity.Principal, o original) error {
	if p.UserID != o.buyer && p.UserID != o.seller {
		return missing()
	}
	return nil
}
func staff(ctx context.Context, tx pgx.Tx, p identity.Principal, o original) error {
	if e := identity.RequireRoleTx(ctx, tx, p, "admin:dispute", "SUPPORT", true); e != nil {
		return e
	}
	if p.UserID == o.buyer || p.UserID == o.seller {
		return fault.New(fault.Forbidden, "Independent support reviewer required")
	}
	return nil
}
func access(ctx context.Context, tx pgx.Tx, p identity.Principal, o original) error {
	if p.UserID == o.buyer || p.UserID == o.seller {
		return nil
	}
	if e := staff(ctx, tx, p, o); e != nil {
		return missing()
	}
	return nil
}
func recordTx(ctx context.Context, tx pgx.Tx, id string) (record, error) {
	var r record
	var order string
	e := tx.QueryRow(ctx, `SELECT order_id FROM p11.dispute_contexts WHERE dispute_id=$1`, id).Scan(&order)
	if e == pgx.ErrNoRows {
		return r, missing()
	}
	if e != nil {
		return r, e
	}
	r.o, e = orderTx(ctx, tx, order)
	if e != nil {
		return r, e
	}
	var raw []byte
	var policyDigest string
	e = tx.QueryRow(ctx, `SELECT d.id,d.order_id,c.buyer_id,c.seller_id,d.opened_by,d.version,d.state,d.reason_code,c.requested_resolution,c.policy_raw,c.policy_digest,COALESCE(c.assigned_to,''),c.assignment_version,c.appeal_round,c.response_due_at,c.decision_due_at,c.appeal_due_at,c.escalated,c.hold_limit_at,COALESCE(c.current_decision_id,''),c.created_at,c.updated_at
 FROM p11.disputes d JOIN p11.dispute_contexts c ON c.dispute_id=d.id WHERE d.id=$1 FOR UPDATE OF d,c`, id).Scan(&r.ID, &r.Order, &r.Buyer, &r.Seller, &r.OpenedBy, &r.Version, &r.State, &r.Reason, &r.RequestedResolution, &raw, &policyDigest, &r.Reviewer, &r.Assignment, &r.Round, &r.ResponseDue, &r.DecisionDue, &r.AppealDue, &r.Escalated, &r.holdLimit, &r.currentDecision, &r.created, &r.Updated)
	if e != nil {
		return r, e
	}
	if strictjson.Decode(raw, &r.Policy, 65536) != nil || r.Policy.Validate() != nil || r.Policy.Digest() != policyDigest || r.Order != r.o.id || r.Buyer != r.o.buyer || r.Seller != r.o.seller {
		return r, unavailable()
	}
	r.Mode, r.Privacy = r.o.mode, r.o.privacy
	if r.currentDecision != "" {
		e = tx.QueryRow(ctx, `SELECT reviewer_id,appeal_round FROM p11.dispute_decisions WHERE id=$1 AND dispute_id=$2`, r.currentDecision, id).Scan(&r.priorReviewer, &r.decisionRound)
	}
	return r, e
}
func nowTx(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var t time.Time
	e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&t)
	return t.UTC(), e
}
func (s *Service) publishedTx(ctx context.Context, tx pgx.Tx) error {
	var raw []byte
	var digest string
	e := tx.QueryRow(ctx, `SELECT e.scope_snapshot,e.digest FROM p11.evidence e JOIN p11.users u ON u.id=e.reviewed_by AND u.state='ACTIVE' JOIN p11.role_grants g ON g.user_id=u.id AND g.role_code='AUDITOR' AND g.scope_ref='self' AND g.revoked_at IS NULL AND (g.expires_at IS NULL OR g.expires_at>clock_timestamp())
 WHERE e.id=$1 AND e.evidence_type='DISPUTE_POLICY_1' AND e.decision='APPROVED' AND e.seller_id IS NULL AND e.device_id IS NULL AND e.valid_from<=clock_timestamp() AND e.valid_until>clock_timestamp() FOR SHARE OF e,u,g`, s.policy.Evidence).Scan(&raw, &digest)
	if e == pgx.ErrNoRows {
		return unavailable()
	}
	if e != nil {
		return e
	}
	expected := snapshotBytes(map[string]string{"profile_id": "P11_DISPUTE_POLICY_PUBLICATION_1", "policy_id": s.policy.ID, "policy_digest": s.policy.Digest()})
	var matches bool
	if e = tx.QueryRow(ctx, `SELECT $1::jsonb=$2::jsonb`, raw, expected).Scan(&matches); e != nil {
		return e
	}
	if !matches || digest != s.policy.Digest() {
		return unavailable()
	}
	return nil
}
func (s *Service) Policy(ctx context.Context, p identity.Principal) (PolicyView, error) {
	var v PolicyView
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	e = s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "dispute:read"); e != nil {
			return e
		}
		if e := s.publishedTx(ctx, tx); e != nil {
			return e
		}
		v = PolicyView{Policy: s.policy, Digest: s.policy.Digest(), CopiesAvailable: s.activeKey != ""}
		return nil
	})
	return v, e
}
func actionTx(ctx context.Context, tx pgx.Tx, r record, p *identity.Principal, action, reason, ref, state, decisionCode string) error {
	var actor *string
	if p != nil {
		actor = &p.UserID
	}
	var reference *string
	if ref != "" {
		reference = &ref
	}
	var decision *string
	if decisionCode != "" {
		decision = &decisionCode
	}
	tag, e := tx.Exec(ctx, `UPDATE p11.disputes SET state=$2,version=version+1,decision_code=COALESCE($3,decision_code) WHERE id=$1 AND version=$4`, r.ID, state, decision, r.Version)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return conflict()
	}
	if _, e = tx.Exec(ctx, `UPDATE p11.dispute_contexts SET updated_at=clock_timestamp() WHERE dispute_id=$1`, r.ID); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_actions(id,dispute_id,case_version,actor_id,action,reason_code,reference_id,state) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, ids.New("disputeaction"), r.ID, r.Version+1, actor, action, reason, reference, state); e != nil {
		return e
	}
	return auditTx(ctx, tx, actor, r.ID, r.Version+1, "DISPUTE_"+action, ref)
}
func auditTx(ctx context.Context, tx pgx.Tx, actor *string, id string, version int64, action, ref string) error {
	raw := snapshotBytes(map[string]any{"dispute_id": id, "version": version, "reference_id": ref})
	if _, e := tx.Exec(ctx, `INSERT INTO p11.audit_events(id,actor_id,action,target_ref,request_id,safe_facts) VALUES($1,$2,$3,$4,$5,$6)`, ids.New("aud"), actor, action, id, ids.New("req"), raw); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'DISPUTE',$2,$3,$4,'3.0',$5,'PENDING')`, ids.New("evt"), id, version, action, raw)
	return e
}
func (s *Service) command(ctx context.Context, p identity.Principal, op, id, key string, in any, authorize func(context.Context, pgx.Tx) (record, error), run func(context.Context, pgx.Tx, record) error) (Case, error) {
	var v Case
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	var r record
	raw := snapshotBytes(in)
	defer clear(raw)
	result, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, outbox.Command{Principal: p.UserID, PrincipalVersion: p.Version, Operation: op, Resource: id, Key: key, Request: raw}, func(tx pgx.Tx) error { var e error; r, e = authorize(ctx, tx); return e }, func(tx pgx.Tx) (outbox.StoredResult, error) {
		if e := run(ctx, tx, r); e != nil {
			return outbox.StoredResult{}, e
		}
		current, e := recordTx(ctx, tx, r.ID)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		v, e = s.viewTx(ctx, tx, current, p.UserID)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		b := snapshotBytes(v)
		status := 200
		if one(op, "createDispute", "replyDispute", "createAppeal", "createDisputeCopy") {
			status = 201
		}
		return outbox.StoredResult{Reference: v.ID, Body: b, HTTPStatus: status}, nil
	})
	if e != nil {
		return v, e
	}
	if strictjson.Decode(result.Body, &v, 65536) != nil {
		return v, unavailable()
	}
	v.Replayed = result.Replayed
	return v, nil
}
func authorization(ctx context.Context, p identity.Principal, id, scope string, requireStaff bool) func(context.Context, pgx.Tx) (record, error) {
	return func(ctx context.Context, tx pgx.Tx) (record, error) {
		if e := account(ctx, tx, p, scope); e != nil {
			return record{}, e
		}
		r, e := recordTx(ctx, tx, id)
		if e != nil {
			return r, e
		}
		if requireStaff {
			e = staff(ctx, tx, p, r.o)
		} else {
			e = member(p, r.o)
		}
		return r, e
	}
}
func factsTx(ctx context.Context, tx pgx.Tx, o original) (Facts, error) {
	now, e := nowTx(ctx, tx)
	f := Facts{Order: o.id, Contract: o.contract, Observed: now, Items: []Fact{{Ref: o.id, Kind: "CONTRACT", State: o.state}}}
	if e != nil {
		return f, e
	}
	rows, e := tx.Query(ctx, `SELECT id,kind,state,amount,environment FROM (
 SELECT id::text,'PAYMENT' AS kind,state,amount_fen::bigint AS amount,environment FROM p11.payments WHERE order_id=$1
 UNION ALL SELECT id::text,'REFUND',state,amount_fen::bigint,'' FROM p11.refunds WHERE order_id=$1
 UNION ALL SELECT id::text,'JOB',state,0::bigint,'' FROM p11.jobs WHERE order_id=$1
 UNION ALL SELECT d.id::text,'DELIVERY',d.state,0::bigint,'' FROM p11.deliveries d JOIN p11.jobs j ON j.id=d.job_id WHERE j.order_id=$1
 UNION ALL SELECT id::text,'RENTAL',state,0::bigint,'' FROM p11.rental_sessions WHERE order_id=$1
 ) x ORDER BY id LIMIT 32`, o.id)
	if e != nil {
		return f, e
	}
	defer rows.Close()
	for rows.Next() {
		var x Fact
		if e = rows.Scan(&x.Ref, &x.Kind, &x.State, &x.Amount, &x.Environment); e != nil {
			return f, e
		}
		if len(f.Items) >= 32 {
			f.Truncated = true
			break
		}
		f.Items = append(f.Items, x)
	}
	return f, rows.Err()
}
func (s *Service) viewTx(ctx context.Context, tx pgx.Tx, r record, viewer string) (Case, error) {
	v := r.Case
	v.CopiesAvailable = s.activeKey != ""
	var e error
	v.Facts, e = factsTx(ctx, tx, r.o)
	if e != nil {
		return v, e
	}
	v.Hold = Hold{Limit: r.holdLimit, Meaning: "BOUNDED_ORIGINAL_ORDER_NEW_SELLER_SETTLEMENT_ONLY"}
	e = tx.QueryRow(ctx, `SELECT state,expires_at FROM p11.dispute_holds WHERE dispute_id=$1`, r.ID).Scan(&v.Hold.State, &v.Hold.Expires)
	if e != nil {
		return v, e
	}
	if v.Hold.State == "ACTIVE" && !v.Hold.Expires.After(v.Facts.Observed) {
		v.Hold.State = "EXPIRED"
	}
	v.Statements = []StatementPreview{}
	rows, e := tx.Query(ctx, `SELECT id,CASE WHEN actor_id=$2 THEN 'BUYER' ELSE 'SELLER' END,left(statement,384),created_at FROM p11.dispute_statements WHERE dispute_id=$1 ORDER BY case_version DESC LIMIT 2`, r.ID, r.Buyer)
	if e != nil {
		return v, e
	}
	for rows.Next() {
		var p StatementPreview
		if e = rows.Scan(&p.ID, &p.Actor, &p.Text, &p.Created); e != nil {
			rows.Close()
			return v, e
		}
		v.Statements = append(v.Statements, p)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return v, e
	}
	v.Copies = []Copy{}
	rows, e = tx.Query(ctx, `SELECT grant_id,owner_id,reviewer_id,assignment_version,version,kind,field_label,state,expires_at,cipher_bytes FROM p11.dispute_copy_grants WHERE dispute_id=$1 AND state='ACTIVE' ORDER BY grant_id LIMIT 8`, r.ID)
	if e != nil {
		return v, e
	}
	for rows.Next() {
		var c Copy
		if e = rows.Scan(&c.ID, &c.Owner, &c.Reviewer, &c.Assignment, &c.Version, &c.Kind, &c.Label, &c.State, &c.Expires, &c.Bytes); e != nil {
			rows.Close()
			return v, e
		}
		if !c.Expires.After(v.Facts.Observed) {
			c.State = "EXPIRED"
		}
		if c.Owner != viewer && c.Reviewer != viewer {
			c.Label = "私有选定副本"
		}
		v.Copies = append(v.Copies, c)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return v, e
	}
	if r.currentDecision != "" {
		var d Decision
		var refs []byte
		e = tx.QueryRow(ctx, `SELECT id,case_version,appeal_round,decision_code,responsibility,finding_scope,reason_code,statement,evidence_refs,facts_digest,COALESCE(appeal_resolution,''),created_at FROM p11.dispute_decisions WHERE id=$1 AND dispute_id=$2`, r.currentDecision, r.ID).Scan(&d.ID, &d.Version, &d.Round, &d.Code, &d.Responsibility, &d.Scope, &d.Reason, &d.Statement, &refs, &d.FactsDigest, &d.AppealResolution, &d.Created)
		if e != nil {
			return v, e
		}
		if json.Unmarshal(refs, &d.Evidence) != nil {
			return v, unavailable()
		}
		var q Recommendation
		e = tx.QueryRow(ctx, `SELECT id,order_id,decision_id,financial_authorization FROM p11.dispute_refund_recommendations WHERE decision_id=$1`, d.ID).Scan(&q.ID, &q.Order, &q.Decision, &q.FinancialAuthorization)
		if e != nil && e != pgx.ErrNoRows {
			return v, e
		}
		if e == nil {
			q.State = "INDEPENDENT_REFUND_REVIEW_REQUIRED"
			if r.State == "APPEALED" || r.Round > d.Round {
				q.State = "HISTORICAL_RECOMMENDATION_UNDER_APPEAL"
			}
			d.Recommendation = &q
		}
		v.Decision = &d
	}
	return v, nil
}
func (s *Service) Get(ctx context.Context, p identity.Principal, id string) (Case, error) {
	var v Case
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	if !ids.Valid(id) {
		return v, invalid()
	}
	e = s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "dispute:read"); e != nil {
			return e
		}
		r, e := recordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if e = access(ctx, tx, p, r.o); e != nil {
			return e
		}
		v, e = s.viewTx(ctx, tx, r, p.UserID)
		return e
	})
	return v, e
}
func factsDigest(f Facts) string {
	raw, _ := canonicaljson.Encode(f, 65536)
	return canonicaljson.Digest("P11/DISPUTE/METADATA_FACTS/1\x00", raw)
}
