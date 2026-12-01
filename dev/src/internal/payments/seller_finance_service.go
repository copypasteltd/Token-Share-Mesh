package payments

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"io"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/internal/persistence"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/money"
	"p11.local/compute/shared/strictjson"
	"sync"
	"time"
)

type SellerFinanceRegistration struct {
	Ref, OriginalCapability string
	Channel                 *AlipaySellerFinance
}
type SellerFinanceService struct {
	machine       *Machine
	refunds       *RefundService
	registrations map[string]SellerFinanceRegistration
	mu            sync.Mutex
	life          context.Context
	cancel        context.CancelFunc
	operations    sync.WaitGroup
	closed        bool
	done          chan struct{}
}

func (s *SellerFinanceService) Format(w fmt.State, _ rune) {
	_, _ = io.WriteString(w, "[original seller finance service redacted]")
}
func (s *SellerFinanceService) MarshalJSON() ([]byte, error) { return []byte(`{"redacted":true}`), nil }
func NewSellerFinanceService(m *Machine, refunds *RefundService, rs []SellerFinanceRegistration) (*SellerFinanceService, error) {
	if m == nil || m.db == nil || m.db.Pool == nil || len(rs) < 1 || len(rs) > 128 || refunds != nil && !refunds.UsesMachine(m) {
		return nil, ErrBinding
	}
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return nil, ErrBinding
	}
	byID := map[string]SellerFinanceRegistration{}
	seen := map[string]bool{}
	for _, r := range rs {
		o, ok := m.registrations[r.OriginalCapability]
		if !ok || !ids.Valid(r.Ref) || r.Channel == nil || r.Channel.channel == nil || r.Channel.channel.binding.Digest() != o.Channel.binding.Digest() || r.Channel.channel.financeOnly != r.Channel.route.Kind || byID[r.Ref].Channel != nil || seen[r.OriginalCapability+":"+r.Channel.route.Digest()] {
			return nil, ErrBinding
		}
		byID[r.Ref] = r
		seen[r.OriginalCapability+":"+r.Channel.route.Digest()] = true
	}
	life, cancel := context.WithCancel(context.Background())
	return &SellerFinanceService{machine: m, refunds: refunds, registrations: byID, life: life, cancel: cancel, done: make(chan struct{})}, nil
}
func (s *SellerFinanceService) UsesMachine(m *Machine) bool { return s != nil && s.machine == m }
func (s *SellerFinanceService) UsesDB(db *persistence.DB) bool {
	return s != nil && s.machine != nil && s.machine.db == db
}
func (s *SellerFinanceService) enter(ctx context.Context) (context.Context, func(), error) {
	if s == nil {
		return nil, nil, ErrUnknown
	}
	child, end, e := s.machine.enter(ctx)
	if e != nil {
		return nil, nil, e
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		end()
		return nil, nil, ErrUnknown
	}
	s.operations.Add(1)
	s.mu.Unlock()
	work, cancel := context.WithCancel(child)
	stop := context.AfterFunc(s.life, cancel)
	return work, func() { stop(); cancel(); s.operations.Done(); end() }, nil
}
func (s *SellerFinanceService) Close(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if ctx == nil {
		return ErrUnknown
	}
	s.mu.Lock()
	first := !s.closed
	if first {
		s.closed = true
		s.cancel()
	}
	s.mu.Unlock()
	if first {
		go func() { s.operations.Wait(); close(s.done) }()
	}
	select {
	case <-ctx.Done():
		return ErrUnknown
	case <-s.done:
		return nil
	}
}

type SellerFinanceVersion struct {
	Version int64 `json:"expected_version"`
}
type SellerFinancePrepare struct {
	Order        string `json:"order_id"`
	OrderVersion int64  `json:"expected_order_version"`
	Route        string `json:"finance_route_ref"`
}
type SellerFinanceReview struct {
	Version  int64  `json:"expected_version"`
	Snapshot string `json:"snapshot_digest"`
	Decision string `json:"decision"`
	Reason   string `json:"reason_code"`
}
type SellerFinanceClosure struct {
	Order   string `json:"order_id"`
	Version int64  `json:"order_version"`
	Closed  bool   `json:"closed"`
	Meaning string `json:"meaning"`
}
type SellerFinanceSnapshot struct {
	Order        string    `json:"order_id"`
	Payment      string    `json:"payment_id"`
	Buyer        string    `json:"buyer_id"`
	Seller       string    `json:"seller_id"`
	OrderVersion int64     `json:"order_version"`
	Contract     string    `json:"contract_hash"`
	Collected    money.Fen `json:"collected_fen"`
	Gross        money.Fen `json:"gross_fen"`
	Commission   money.Fen `json:"commission_fen"`
	SellerNet    money.Fen `json:"seller_net_fen"`
	Refund       money.Fen `json:"confirmed_refund_fen"`
	SourceCount  int       `json:"positive_qualification_count"`
	SourceHash   string    `json:"qualification_digest"`
	RefundCount  int       `json:"confirmed_refund_count"`
	RefundHash   string    `json:"refund_digest"`
}

func (v SellerFinanceSnapshot) Digest() string { raw, _ := json.Marshal(v); return outbox.Digest(raw) }

type SellerFinanceView struct {
	Environment    string                `json:"environment"`
	ID             string                `json:"batch_id"`
	Settlement     string                `json:"settlement_id"`
	Order          string                `json:"order_id"`
	Seller         string                `json:"seller_id"`
	Payment        string                `json:"payment_id"`
	Version        int64                 `json:"version"`
	State          string                `json:"state"`
	Review         string                `json:"review_state"`
	Kind           string                `json:"finance_kind"`
	Route          string                `json:"finance_route_ref"`
	Snapshot       SellerFinanceSnapshot `json:"snapshot"`
	Digest         string                `json:"snapshot_digest"`
	Prepared       string                `json:"prepared_by"`
	Approved       string                `json:"approved_by,omitempty"`
	Submitted      string                `json:"submitted_by,omitempty"`
	ReviewRequired bool                  `json:"review_required"`
	Credit         money.Fen             `json:"confirmed_original_credit_fen"`
	Sharing        money.Fen             `json:"confirmed_commission_fen"`
	Meaning        string                `json:"financial_meaning"`
	Updated        time.Time             `json:"updated_at"`
	Replayed       bool                  `json:"-"`
}
type SellerFinancePage struct {
	Items []SellerFinanceView `json:"items"`
	Next  *string             `json:"next_cursor"`
}
type SellerFinanceRouteView struct {
	Ref           string    `json:"finance_route_ref"`
	Kind          string    `json:"finance_kind"`
	Seller        string    `json:"seller_id"`
	CommissionBPS int64     `json:"commission_bps"`
	NewUse        bool      `json:"new_batch_supported"`
	ValidUntil    time.Time `json:"valid_until"`
}

func financeVersion(v int64) bool { return v > 0 && v < 2147483646 }
func financeAccount(ctx context.Context, tx pgx.Tx, p identity.Principal, scope string) error {
	if e := p.RequireUser(scope); e != nil {
		return e
	}
	return identity.RequireCurrentTx(ctx, tx, p)
}
func financeStaff(ctx context.Context, tx pgx.Tx, p identity.Principal, o machineOrder, scope, role string) error {
	if e := identity.RequireRoleTx(ctx, tx, p, scope, role, true); e != nil {
		return e
	}
	if p.UserID == o.Buyer || p.UserID == o.Seller {
		return fault.New(fault.Forbidden, "Independent original seller finance actor required")
	}
	return nil
}
func financeRead(ctx context.Context, tx pgx.Tx, p identity.Principal, o machineOrder) error {
	if e := financeAccount(ctx, tx, p, "finance:read"); e != nil {
		return e
	}
	if p.UserID == o.Buyer || p.UserID == o.Seller {
		return nil
	}
	for _, r := range []string{"FINANCE", "PAYMENT_REVIEWER", "OPERATOR", "AUDITOR"} {
		if identity.RequireRoleTx(ctx, tx, p, "finance:read", r, true) == nil {
			return nil
		}
	}
	return fault.New(fault.NotFound, "Original seller finance not found")
}
func (s *SellerFinanceService) registration(r financeRecord) (SellerFinanceRegistration, Registration, error) {
	v, ok := s.registrations[r.Route]
	if !ok || v.Channel.route.Digest() != r.Intent.RouteHash || v.OriginalCapability != r.Paid.Capability {
		return SellerFinanceRegistration{}, Registration{}, ErrBinding
	}
	o, e := s.machine.registration(r.Paid)
	if e != nil || !r.Intent.bound(v.Channel.route, o.Channel.binding) {
		return v, o, ErrBinding
	}
	return v, o, nil
}
func financeAuditTx(ctx context.Context, tx pgx.Tx, actor *string, batch string, version int64, action, reference string) error {
	raw, _ := json.Marshal(map[string]any{"batch_id": batch, "version": version, "action": action, "reference_id": reference})
	_, e := tx.Exec(ctx, `INSERT INTO p11.audit_events(id,actor_id,action,target_ref,request_id,safe_facts) VALUES($1,$2,$3,$4,$5,$6)`, ids.New("audit"), actor, "SELLER_FINANCE_"+action, batch, ids.New("req"), raw)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'SELLER_FINANCE',$2,$3,$4,'3.0',$5,'PENDING')`, ids.New("evt"), batch, version, "SellerFinance"+action, raw)
	return e
}
func financeActionTx(ctx context.Context, tx pgx.Tx, r financeRecord, actor *string, action, state, reference string) error {
	if !financeVersion(r.Version) {
		return ErrConflict
	}
	_, e := tx.Exec(ctx, `UPDATE p11.settlement_batches SET state=$2,version=version+1,approved_by=CASE WHEN $4='REVIEW' THEN (SELECT reviewer_id FROM p11.finance_batch_decisions WHERE id::text=$5 AND decision='APPROVED') ELSE approved_by END WHERE id=$1 AND version=$3`, r.ID, state, r.Version, action, reference)
	if e != nil {
		return e
	}
	parentState := "CHANNEL_ELIGIBLE"
	switch state {
	case "SUBMITTED", "UNKNOWN", "SETTLED", "FAILED":
		parentState = state
	case "DRAFT":
		if action == "REVIEW" {
			parentState = "PENDING_EVIDENCE"
		}
	}
	_, e = tx.Exec(ctx, `UPDATE p11.settlements SET state=$2,version=version+1 WHERE id IN(SELECT DISTINCT i.settlement_id FROM p11.batch_items b JOIN p11.settlement_items i ON i.id=b.item_id WHERE b.batch_id=$1) AND state IS DISTINCT FROM $2`, r.ID, parentState)
	if e != nil {
		return e
	}
	var ref *string
	if reference != "" {
		ref = &reference
	}
	_, e = tx.Exec(ctx, `INSERT INTO p11.finance_actions(id,batch_id,actor_id,case_version,action,state,reference_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, ids.New("financeaction"), r.ID, actor, r.Version+1, action, state, ref)
	if e != nil {
		return e
	}
	return financeAuditTx(ctx, tx, actor, r.ID, r.Version+1, action, reference)
}
func (s *SellerFinanceService) command(ctx context.Context, p identity.Principal, op, resource, key string, in any, authorize func(context.Context, pgx.Tx) (financeRecord, error), run func(context.Context, pgx.Tx, financeRecord) error) (SellerFinanceView, error) {
	var v SellerFinanceView
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	raw, _ := json.Marshal(in)
	var r financeRecord
	result, e := (outbox.Idempotency{DB: s.machine.db}).DoAuthorized(ctx, outbox.Command{Principal: p.UserID, PrincipalVersion: p.Version, Operation: op, Resource: resource, Key: key, Request: raw}, func(tx pgx.Tx) error { var e error; r, e = authorize(ctx, tx); return e }, func(tx pgx.Tx) (outbox.StoredResult, error) {
		if e := run(ctx, tx, r); e != nil {
			return outbox.StoredResult{}, e
		}
		next, e := financeRecordTx(ctx, tx, r.ID)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		v = next.view()
		body, _ := json.Marshal(v)
		return outbox.StoredResult{Reference: v.ID, HTTPStatus: 200, Body: body}, nil
	})
	if e != nil {
		return v, e
	}
	if strictjson.Decode(result.Body, &v, 65536) != nil {
		return v, ErrConflict
	}
	v.Replayed = result.Replayed
	return v, nil
}
