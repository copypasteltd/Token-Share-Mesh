package payments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"hash"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/money"
	"p11.local/compute/shared/strictjson"
	"time"
)

type financeRecord struct {
	SellerFinanceView
	Order                                      machineOrder
	Paid                                       machineRecord
	Intent                                     SellerFinanceIntent
	Frozen                                     SellerFinanceRoute
	PaidReceipt, ChannelRequest, Job, Decision string
	Generation                                 int64
	Next                                       *time.Time
	Dispatched                                 *time.Time
	LastKind                                   string
	LastAmount                                 money.Fen
}

func (r financeRecord) view() SellerFinanceView {
	v := r.SellerFinanceView
	v.Meaning = "EARNED_MIRROR_NOT_WALLET_OR_BANK_CREDIT"
	if r.LastKind == "DIRECT_ORIGINAL_CREDIT_CONFIRMED" {
		v.Credit = r.LastAmount
		v.Meaning = "ORIGINAL_ALIPAY_SELLER_CREDIT_REFUNDS_SEPARATE_NO_SECOND_PAYOUT"
	}
	if r.LastKind == "SHARING_CONFIRMED" {
		v.Sharing = r.LastAmount
		v.Meaning = "ORIGINAL_PLATFORM_COMMISSION_SHARED_NOT_NEW_SELLER_OR_BANK_PAYOUT"
	}
	return v
}
func financeRecordTx(ctx context.Context, tx pgx.Tx, id string) (financeRecord, error) {
	var r financeRecord
	var payment string
	e := tx.QueryRow(ctx, `SELECT payment_id FROM p11.finance_batch_contexts WHERE batch_id=$1`, id).Scan(&payment)
	if e == pgx.ErrNoRows {
		return r, fault.New(fault.NotFound, "Original seller finance not found")
	}
	if e != nil {
		return r, e
	}
	r.Order, r.Paid, e = loadMachineTx(ctx, tx, payment)
	if e != nil {
		return r, e
	}
	var route, intent, snapshot []byte
	var routeHash, intentHash string
	e = tx.QueryRow(ctx, `SELECT b.id,c.order_id,c.seller_id,c.payment_id,b.version,b.state,c.review_state,c.route_ref,c.route_raw,c.route_digest,c.intent_raw,c.intent_digest,c.snapshot_raw,c.snapshot_digest,b.prepared_by,COALESCE(b.approved_by,''),COALESCE(c.dispatched_by,''),c.review_required,c.updated_at,c.paid_receipt_id,c.channel_request_id,c.durable_job_id,COALESCE(c.decision_id,''),c.query_generation,c.next_query_at,c.dispatched_at,COALESCE(x.kind,''),COALESCE(x.amount_fen,0),(SELECT min(i.settlement_id::text) FROM p11.batch_items bi JOIN p11.settlement_items i ON i.id=bi.item_id WHERE bi.batch_id=b.id),b.environment
 FROM p11.finance_batch_contexts c JOIN p11.settlement_batches b ON b.id=c.batch_id LEFT JOIN p11.finance_observations x ON x.id=c.last_observation_id AND x.batch_id=c.batch_id WHERE c.batch_id=$1 FOR UPDATE OF c,b`, id).Scan(&r.ID, &r.SellerFinanceView.Order, &r.Seller, &r.Payment, &r.Version, &r.State, &r.Review, &r.Route, &route, &routeHash, &intent, &intentHash, &snapshot, &r.Digest, &r.Prepared, &r.Approved, &r.Submitted, &r.ReviewRequired, &r.Updated, &r.PaidReceipt, &r.ChannelRequest, &r.Job, &r.Decision, &r.Generation, &r.Next, &r.Dispatched, &r.LastKind, &r.LastAmount, &r.Settlement, &r.Environment)
	if e != nil {
		return r, e
	}
	if outbox.Digest(route) != routeHash || outbox.Digest(intent) != intentHash || outbox.Digest(snapshot) != r.Digest || strictjson.Decode(route, &r.Frozen, 8192) != nil || strictjson.Decode(intent, &r.Intent, 8192) != nil || strictjson.Decode(snapshot, &r.Snapshot, 8192) != nil || r.Frozen.Digest() != routeHash || r.Intent.Digest() != intentHash || r.Snapshot.Digest() != r.Digest || r.Intent.SnapshotHash != r.Digest || r.Intent.Batch != id || r.Intent.Original != r.Paid.Intent.Scope || !r.Intent.bound(r.Frozen, r.Paid.Binding) || r.Snapshot.Payment != r.Payment || r.Snapshot.Collected != r.Intent.Collected || r.Snapshot.SellerNet != r.Intent.SellerNet || r.Seller != r.Order.Seller || r.SellerFinanceView.Order != r.Order.ID || r.Snapshot.Order != r.Order.ID || r.Snapshot.Buyer != r.Order.Buyer || r.Snapshot.Seller != r.Order.Seller || r.Snapshot.Contract != r.Order.Hash || r.Snapshot.Gross != r.Intent.Gross || r.Snapshot.Commission != r.Intent.Commission || r.Snapshot.Refund != r.Intent.ConfirmedRefund {
		return r, ErrConflict
	}
	r.Kind = r.Frozen.Kind
	return r, nil
}

type financeSource struct {
	ID, Journal, Qualification, Acceptance, Usage, Evidence string
	Rental                                                  bool `json:",omitempty"`
	Gross, Commission, Net                                  money.Fen
}
type financeRefund struct {
	ID, Evidence string
	Amount       money.Fen
}

func hashFinanceRow(h hash.Hash, v any) {
	raw, _ := json.Marshal(v)
	_, _ = h.Write(raw)
	_, _ = h.Write([]byte{0})
}
func financeIdleTx(ctx context.Context, tx pgx.Tx, o machineOrder) error {
	var busy bool
	var reserved, unverified int64
	e := tx.QueryRow(ctx, `SELECT o.budget_reserved_fen,o.budget_unverified_fen,
 EXISTS(SELECT 1 FROM p11.jobs j WHERE j.order_id=o.id AND j.state NOT IN('ACCEPTED','FAILED','CANCELED')) OR
 EXISTS(SELECT 1 FROM p11.attempts a JOIN p11.jobs j ON j.id=a.job_id WHERE j.order_id=o.id AND a.resource_lock_generation IS NOT NULL AND a.state<>'CLEANED') OR
 EXISTS(SELECT 1 FROM p11.execution_leases l JOIN p11.jobs j ON j.id=l.job_id WHERE j.order_id=o.id AND l.state NOT IN('CLOSED','REVOKED','EXPIRED')) OR
 EXISTS(SELECT 1 FROM p11.blind_execution_leases b JOIN p11.execution_leases l ON l.id=b.id JOIN p11.blind_calls c ON c.id=b.call_id WHERE c.order_id=o.id AND l.state NOT IN('CLOSED','REVOKED','EXPIRED')) OR
 EXISTS(SELECT 1 FROM p11.rental_sessions r WHERE r.order_id=o.id AND r.state<>'CLOSED') OR
 EXISTS(SELECT 1 FROM p11.budget_reservations r WHERE r.order_id=o.id AND (r.state='RESERVED' OR r.resolved_at IS NULL)) OR
 EXISTS(SELECT 1 FROM p11.resource_locks l LEFT JOIN p11.attempts a ON a.id=l.owner_attempt_id LEFT JOIN p11.jobs j ON j.id=a.job_id LEFT JOIN p11.rental_sessions r ON r.id=l.owner_session_id WHERE (j.order_id=o.id OR r.order_id=o.id) AND l.phase<>'FREE')
 FROM p11.orders o WHERE o.id=$1`, o.ID).Scan(&reserved, &unverified, &busy)
	if e != nil {
		return e
	}
	if busy || reserved != 0 || unverified != 0 {
		return ErrConflict
	}
	return nil
}
func financeNotHeldTx(ctx context.Context, tx pgx.Tx, o machineOrder) error {
	var held bool
	e := tx.QueryRow(ctx, `SELECT p11.current_dispute_hold($1) OR EXISTS(SELECT 1 FROM p11.refunds WHERE order_id=$1 AND state NOT IN('SUCCEEDED','FAILED')) OR EXISTS(SELECT 1 FROM p11.refund_applications WHERE order_id=$1 AND review_state IN('PENDING','APPROVED') AND NOT EXISTS(SELECT 1 FROM p11.refunds r WHERE r.id=p11.refund_applications.id AND r.state IN('SUCCEEDED','FAILED')))`, o.ID).Scan(&held)
	if e != nil {
		return e
	}
	if held {
		return ErrConflict
	}
	return nil
}
func (s *SellerFinanceService) factsTx(ctx context.Context, tx pgx.Tx, o machineOrder, p machineRecord, r SellerFinanceRegistration) (SellerFinanceSnapshot, []financeSource, []financeRefund, error) {
	snap := SellerFinanceSnapshot{Order: o.ID, Payment: p.Intent.Scope.Payment, Buyer: o.Buyer, Seller: o.Seller, OrderVersion: o.Version, Contract: o.Hash, Collected: p.Snapshot.Amount}
	if o.State != "CLOSED" || p.Snapshot.State != "SETTLED" || p.Intent.Scope.Purpose != "ORDER" || p.Snapshot.Amount != o.Maximum || o.Contract.BuyerFeeFen != 0 || o.Contract.Price.CommissionBPS == nil || int64(*o.Contract.Price.CommissionBPS) != r.Channel.route.CommissionBPS {
		return snap, nil, nil, ErrUnsupported
	}
	// Existing Machine Pay registration deliberately only sells direct/no-fee
	// SKUs. A formal royalty adapter is not permission to widen that sale profile.
	if r.Channel.route.Kind != SellerDirectReceipt || p.Policy.Collection != "SELLER_DIRECT_NO_FEE" || r.Channel.route.CommissionBPS != 0 {
		return snap, nil, nil, ErrUnsupported
	}
	if e := financeIdleTx(ctx, tx, o); e != nil {
		return snap, nil, nil, e
	}
	if e := financeNotHeldTx(ctx, tx, o); e != nil {
		return snap, nil, nil, e
	}
	rows, e := tx.Query(ctx, `SELECT original.id,original.journal_id,original.qualification_id,original.acceptance_id,original.usage_id,original.evidence_hash,original.gross_fen,original.commission_fen,original.provisional_seller_fen,original.rental FROM (
 SELECT u.id,u.journal_id,u.qualification_id,u.acceptance_id,u.usage_id,u.evidence_hash,u.gross_fen,u.commission_fen,u.provisional_seller_fen,false AS rental FROM p11.accepted_usage_settlements u JOIN p11.trade_qualifications q ON q.id=u.qualification_id AND q.order_id=u.order_id AND q.gross_fen=u.gross_fen AND q.evidence_hash=u.evidence_hash JOIN p11.journal_transactions j ON j.id=u.journal_id AND j.order_id=u.order_id AND j.source_type='P11_ACCEPTED_USAGE_1' AND j.source_id=q.id WHERE u.order_id=$1 AND u.gross_fen>0
 UNION ALL SELECT u.id,u.journal_id,u.qualification_id,u.decision_id,u.meter_id,u.evidence_hash,u.gross_fen,u.commission_fen,u.provisional_seller_fen,true FROM p11.accepted_rental_settlements u JOIN p11.trade_qualifications q ON q.id=u.qualification_id AND q.order_id=u.order_id AND q.gross_fen=u.gross_fen AND q.evidence_hash=u.evidence_hash JOIN p11.journal_transactions j ON j.id=u.journal_id AND j.order_id=u.order_id AND j.source_type='P11_ACCEPTED_RENTAL_HISTORY_1' AND j.source_id=q.id WHERE u.order_id=$1 AND u.gross_fen>0)original ORDER BY original.id LIMIT 5001`, o.ID)
	if e != nil {
		return snap, nil, nil, e
	}
	sources := []financeSource{}
	h := sha256.New()
	_, _ = h.Write([]byte("P11/FINANCE/QUALIFICATIONS/1\x00"))
	for rows.Next() {
		var x financeSource
		if e = rows.Scan(&x.ID, &x.Journal, &x.Qualification, &x.Acceptance, &x.Usage, &x.Evidence, &x.Gross, &x.Commission, &x.Net, &x.Rental); e != nil {
			rows.Close()
			return snap, nil, nil, e
		}
		if x.Gross < 1 || x.Commission != 0 || x.Net != x.Gross || snap.Gross > 5000-x.Gross || len(sources) >= 5000 {
			rows.Close()
			return snap, nil, nil, ErrConflict
		}
		snap.Gross += x.Gross
		snap.Commission += x.Commission
		sources = append(sources, x)
		hashFinanceRow(h, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return snap, nil, nil, e
	}
	snap.SourceCount = len(sources)
	snap.SourceHash = hex.EncodeToString(h.Sum(nil))
	snap.SellerNet = snap.Gross - snap.Commission
	var consumed, qualified, accounted int64
	var unmatched bool
	e = tx.QueryRow(ctx, `SELECT o.budget_consumed_fen,COALESCE((SELECT sum(gross_fen::numeric) FROM p11.trade_qualifications WHERE order_id=o.id),0)::bigint,COALESCE((SELECT sum(consumed_fen::numeric) FROM p11.budget_reservations WHERE order_id=o.id AND accounting_profile='ORDER_CAPACITY_1' AND state IN('CONSUMED','RELEASED')),0)::bigint,EXISTS(SELECT 1 FROM p11.trade_qualifications q WHERE q.order_id=o.id AND NOT EXISTS(SELECT 1 FROM p11.accepted_usage_settlements a WHERE a.qualification_id=q.id) AND NOT EXISTS(SELECT 1 FROM p11.accepted_rental_settlements a WHERE a.qualification_id=q.id)) FROM p11.orders o WHERE o.id=$1`, o.ID).Scan(&consumed, &qualified, &accounted, &unmatched)
	if e != nil {
		return snap, nil, nil, e
	}
	if snap.Gross < 1 || snap.Gross > snap.Collected || consumed != int64(snap.Gross) || qualified != consumed || accounted != consumed || unmatched {
		return snap, nil, nil, ErrConflict
	}
	refunds, e := s.financeRefundsTx(ctx, tx, o, p)
	if e != nil {
		return snap, nil, nil, e
	}
	rh := sha256.New()
	_, _ = rh.Write([]byte("P11/FINANCE/REFUNDS/1\x00"))
	for _, v := range refunds {
		if v.Amount > snap.Collected-snap.Refund {
			return snap, nil, nil, ErrConflict
		}
		snap.Refund += v.Amount
		hashFinanceRow(rh, v)
	}
	snap.RefundCount = len(refunds)
	snap.RefundHash = hex.EncodeToString(rh.Sum(nil))
	if snap.Refund != snap.Collected-snap.Gross {
		return snap, nil, nil, ErrConflict
	}
	return snap, sources, refunds, nil
}
