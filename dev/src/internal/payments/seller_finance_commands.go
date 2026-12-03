package payments

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

func financeCloseTx(ctx context.Context, tx pgx.Tx, o machineOrder, actor *string) (machineOrder, error) {
	var exists bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.finance_order_closures WHERE order_id=$1)`, o.ID).Scan(&exists); e != nil {
		return o, e
	}
	if exists {
		if o.State != "CLOSED" {
			return o, ErrConflict
		}
		return o, nil
	}
	if o.State != "READY" && o.State != "FULFILLING" {
		return o, ErrConflict
	}
	if actor != nil && *actor != o.Buyer || actor == nil && o.Now.Before(o.Deadline) || !financeVersion(o.Version) {
		return o, ErrConflict
	}
	if e := financeIdleTx(ctx, tx, o); e != nil {
		return o, e
	}
	reason := "ORIGINAL_DEADLINE_COMPLETED"
	if actor != nil {
		reason = "BUYER_CONFIRMED_END"
	}
	_, e := tx.Exec(ctx, `UPDATE p11.orders SET state='CLOSED',version=version+1 WHERE id=$1 AND version=$2`, o.ID, o.Version)
	if e != nil {
		return o, e
	}
	o.Version++
	o.State = "CLOSED"
	_, e = tx.Exec(ctx, `INSERT INTO p11.finance_order_closures(order_id,buyer_id,seller_id,contract_hash,closed_by,reason,order_version) VALUES($1,$2,$3,$4,$5,$6,$7)`, o.ID, o.Buyer, o.Seller, o.Hash, actor, reason, o.Version)
	if e != nil {
		return o, e
	}
	raw, _ := json.Marshal(map[string]any{"order_id": o.ID, "order_version": o.Version, "reason": reason})
	_, e = tx.Exec(ctx, `INSERT INTO p11.audit_events(id,actor_id,action,target_ref,request_id,safe_facts) VALUES($1,$2,'FINANCE_ORIGINAL_ORDER_CLOSED',$3,$4,$5)`, ids.New("audit"), actor, o.ID, ids.New("req"), raw)
	return o, e
}
func (s *SellerFinanceService) CloseOrder(ctx context.Context, p identity.Principal, order string, in SellerFinanceVersion, key string) (SellerFinanceClosure, error) {
	var v SellerFinanceClosure
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	if !ids.Valid(order) || !financeVersion(in.Version) {
		return v, fault.New(fault.Invalid, "Original order/version required")
	}
	raw, _ := json.Marshal(in)
	var o machineOrder
	result, e := (outbox.Idempotency{DB: s.machine.db}).DoAuthorized(ctx, outbox.Command{Principal: p.UserID, PrincipalVersion: p.Version, Operation: "closeSellerFinanceOrder", Resource: order, Key: key, Request: raw}, func(tx pgx.Tx) error {
		if e := financeAccount(ctx, tx, p, "finance:close"); e != nil {
			return e
		}
		var e error
		o, e = machineOrderTx(ctx, tx, order)
		if e != nil {
			return e
		}
		if o.Buyer != p.UserID {
			return fault.New(fault.NotFound, "Original buyer order not found")
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		if o.Version != in.Version {
			return outbox.StoredResult{}, ErrConflict
		}
		closed, e := financeCloseTx(ctx, tx, o, &p.UserID)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		v = SellerFinanceClosure{Order: order, Version: closed.Version, Closed: true, Meaning: "ORIGINAL_ORDER_CLOSED_NO_AUTOMATIC_REFUND_OR_PAYOUT"}
		body, _ := json.Marshal(v)
		return outbox.StoredResult{Reference: order, Body: body, HTTPStatus: 200}, nil
	})
	if e != nil {
		return v, e
	}
	if strictjson.Decode(result.Body, &v, 8192) != nil {
		return v, ErrConflict
	}
	return v, nil
}
func (s *SellerFinanceService) Prepare(ctx context.Context, p identity.Principal, in SellerFinancePrepare, key string) (SellerFinanceView, error) {
	if !ids.Valid(in.Order) || !ids.Valid(in.Route) || !financeVersion(in.OrderVersion) {
		return SellerFinanceView{}, fault.New(fault.Invalid, "Original finance preparation required")
	}
	id := ids.New("financebatch")
	authorize := func(ctx context.Context, tx pgx.Tx) (financeRecord, error) {
		o, paid, e := originalRefundPaymentTx(ctx, tx, in.Order)
		r := financeRecord{SellerFinanceView: SellerFinanceView{ID: id, Route: in.Route}, Order: o, Paid: paid}
		if e != nil {
			return r, e
		}
		return r, financeStaff(ctx, tx, p, o, "finance:prepare", "FINANCE")
	}
	return s.command(ctx, p, "createSettlementBatch", in.Order, key, in, authorize, func(ctx context.Context, tx pgx.Tx, r financeRecord) error {
		reg, ok := s.registrations[in.Route]
		if !ok || reg.OriginalCapability != r.Paid.Capability || r.Order.Version != in.OrderVersion {
			return ErrBinding
		}
		original, e := s.machine.registration(r.Paid)
		if e != nil {
			return e
		}
		if e = s.requireRouteTx(ctx, tx, r.Order, original, reg); e != nil {
			return e
		}
		o := r.Order
		if o.State != "CLOSED" {
			o, e = financeCloseTx(ctx, tx, o, nil)
			if e != nil {
				return e
			}
		}
		snap, sources, refunds, e := s.factsTx(ctx, tx, o, r.Paid, reg)
		if e != nil {
			return e
		}
		_, paidReceipt, e := s.machine.reverifyOriginalPaidTx(ctx, tx, r.Paid, original, "")
		if e != nil {
			return e
		}
		if e = financeRefundMirrorsTx(ctx, tx, o, r.Paid, refunds); e != nil {
			return e
		}
		number, e := NewOutTradeNo()
		if e != nil {
			return e
		}
		i := SellerFinanceIntent{Original: r.Paid.Intent.Scope, Batch: r.ID, Kind: reg.Channel.route.Kind, RouteHash: reg.Channel.route.Digest(), RequestKey: number, Trade: r.Paid.Snapshot.ChannelReference, Collected: snap.Collected, Gross: snap.Gross, Commission: snap.Commission, SellerNet: snap.SellerNet, ConfirmedRefund: snap.Refund, SnapshotHash: snap.Digest()}
		if !i.bound(reg.Channel.route, r.Paid.Binding) {
			return ErrBinding
		}
		channel, job, settlement := ids.New("ch"), ids.New("bg"), ids.New("settlement")
		intent, _ := json.Marshal(i)
		route, _ := json.Marshal(reg.Channel.route)
		snapshot, _ := json.Marshal(snap)
		_, e = tx.Exec(ctx, `INSERT INTO p11.settlement_batches(id,state,prepared_by,original_request_key,provider,environment) VALUES($1,'DRAFT',$2,$3,'ALIPAY',$4)`, r.ID, p.UserID, number, r.Paid.Binding.Environment)
		if e != nil {
			return e
		}
		operation := "QUERY"
		if i.Kind == SellerOriginalRoyalty && i.Commission > 0 {
			operation = "SETTLEMENT"
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.channel_requests(id,operation,target_ref,provider,environment,original_request_key,request_digest,state) VALUES($1,$2,$3,'ALIPAY',$4,$5,$6,'INTENT')`, channel, operation, r.ID, r.Paid.Binding.Environment, number, i.Digest())
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.durable_jobs(id,kind,dedupe_key,target_ref,state,run_at) VALUES($1,'RESOLVE_SELLER_FINANCE',$2,$3,'PENDING',clock_timestamp())`, job, "seller-finance:"+r.ID, r.ID)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.finance_batch_contexts(batch_id,order_id,payment_id,buyer_id,seller_id,contract_hash,route_ref,route_digest,route_raw,intent_digest,intent_raw,snapshot_digest,snapshot_raw,paid_receipt_id,channel_request_id,durable_job_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, r.ID, o.ID, i.Original.Payment, o.Buyer, o.Seller, o.Hash, in.Route, i.RouteHash, route, i.Digest(), intent, snap.Digest(), snapshot, paidReceipt, channel, job)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.settlements(id,seller_id,state) VALUES($1,$2,'CHANNEL_ELIGIBLE')`, settlement, o.Seller)
		if e != nil {
			return e
		}
		for _, x := range sources {
			item := ids.New("settlementitem")
			_, e = tx.Exec(ctx, `INSERT INTO p11.settlement_items(id,settlement_id,seller_id,order_id,journal_id,gross_fen,commission_fen,channel_cost_fen,seller_net_fen,state) VALUES($1,$2,$3,$4,$5,$6,$7,0,$8,'BATCHED')`, item, settlement, o.Seller, o.ID, x.Journal, x.Gross, x.Commission, x.Net)
			if e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `INSERT INTO p11.batch_items(batch_id,item_id) VALUES($1,$2)`, r.ID, item)
			if e != nil {
				return e
			}
			var usage, rental *string
			if x.Rental {
				rental = &x.ID
			} else {
				usage = &x.ID
			}
			_, e = tx.Exec(ctx, `INSERT INTO p11.finance_item_contexts(item_id,batch_id,order_id,qualification_id,accepted_usage_id,accepted_rental_id) VALUES($1,$2,$3,$4,$5,$6)`, item, r.ID, o.ID, x.Qualification, usage, rental)
			if e != nil {
				return e
			}
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.finance_actions(id,batch_id,actor_id,case_version,action,state) VALUES($1,$2,$3,1,'PREPARE','DRAFT')`, ids.New("financeaction"), r.ID, p.UserID)
		if e != nil {
			return e
		}
		return financeAuditTx(ctx, tx, &p.UserID, r.ID, 1, "PREPARE", "")
	})
}
func (s *SellerFinanceService) ReviewBatch(ctx context.Context, p identity.Principal, id string, in SellerFinanceReview, key string) (SellerFinanceView, error) {
	if !ids.Valid(id) || !financeVersion(in.Version) || !hashPattern.MatchString(in.Snapshot) || (in.Decision != "APPROVED" && in.Decision != "REJECTED") || in.Decision == "APPROVED" && in.Reason != "ORIGINAL_FACTS_CONFIRMED" || in.Decision == "REJECTED" && in.Reason != "INSUFFICIENT_EVIDENCE" && in.Reason != "ORIGINAL_ROUTE_UNAVAILABLE" && in.Reason != "REQUIRES_RECONCILIATION" {
		return SellerFinanceView{}, fault.New(fault.Invalid, "Explicit original finance review required")
	}
	authorize := func(ctx context.Context, tx pgx.Tx) (financeRecord, error) {
		r, e := financeRecordTx(ctx, tx, id)
		if e != nil {
			return r, e
		}
		if e = financeStaff(ctx, tx, p, r.Order, "finance:review", "PAYMENT_REVIEWER"); e != nil {
			return r, e
		}
		if p.UserID == r.Prepared {
			return r, fault.New(fault.Forbidden, "Different finance reviewer required")
		}
		return r, nil
	}
	return s.command(ctx, p, "approveSettlementBatch", id, key, in, authorize, func(ctx context.Context, tx pgx.Tx, r financeRecord) error {
		if r.Version != in.Version || r.Digest != in.Snapshot || r.Dispatched != nil || r.State != "DRAFT" && r.State != "APPROVED" {
			return ErrConflict
		}
		if in.Decision == "APPROVED" {
			reg, original, e := s.registration(r)
			if e != nil {
				return e
			}
			if e = s.requireRouteTx(ctx, tx, r.Order, original, reg); e != nil {
				return e
			}
			current, _, _, e := s.factsTx(ctx, tx, r.Order, r.Paid, reg)
			if e != nil {
				return e
			}
			if current.Digest() != r.Digest {
				return ErrConflict
			}
			if e = financeActorStillCurrentTx(ctx, tx, r.Prepared, "FINANCE", r.Order.Buyer, r.Order.Seller); e != nil {
				return e
			}
		}
		decision := ids.New("financedecision")
		_, e := tx.Exec(ctx, `INSERT INTO p11.finance_batch_decisions(id,batch_id,reviewer_id,case_version,decision,reason,snapshot_digest) VALUES($1,$2,$3,$4,$5,$6,$7)`, decision, id, p.UserID, r.Version+1, in.Decision, in.Reason, in.Snapshot)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE p11.finance_batch_contexts SET review_state=$2,decision_id=$3,review_required=false,updated_at=clock_timestamp() WHERE batch_id=$1`, id, in.Decision, decision)
		if e != nil {
			return e
		}
		state := "DRAFT"
		if in.Decision == "APPROVED" {
			state = "APPROVED"
		}
		return financeActionTx(ctx, tx, r, &p.UserID, "REVIEW", state, decision)
	})
}
