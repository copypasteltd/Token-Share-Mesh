package payments

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"time"
)

func (s *SellerFinanceService) SubmitBatch(ctx context.Context, p identity.Principal, id string, in SellerFinanceVersion, key string) (SellerFinanceView, error) {
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return SellerFinanceView{}, e
	}
	defer end()
	if !ids.Valid(id) || !financeVersion(in.Version) {
		return SellerFinanceView{}, fault.New(fault.Invalid, "Original batch version required")
	}
	started := false
	authorize := func(ctx context.Context, tx pgx.Tx) (financeRecord, error) {
		r, e := financeRecordTx(ctx, tx, id)
		if e != nil {
			return r, e
		}
		if e = financeStaff(ctx, tx, p, r.Order, "finance:submit", "OPERATOR"); e != nil {
			return r, e
		}
		if p.UserID == r.Prepared || p.UserID == r.Approved {
			return r, fault.New(fault.Forbidden, "Separate finance submission actor required")
		}
		return r, nil
	}
	v, e := s.command(ctx, p, "submitSettlementBatch", id, key, in, authorize, func(ctx context.Context, tx pgx.Tx, r financeRecord) error {
		if r.Version != in.Version || r.State != "APPROVED" || r.Review != "APPROVED" || r.Dispatched != nil {
			return ErrConflict
		}
		reg, original, e := s.registration(r)
		if e != nil {
			return e
		}
		if e = s.requireRouteTx(ctx, tx, r.Order, original, reg); e != nil {
			return e
		}
		for actor, role := range map[string]string{r.Prepared: "FINANCE", r.Approved: "PAYMENT_REVIEWER"} {
			if e = financeActorStillCurrentTx(ctx, tx, actor, role, r.Order.Buyer, r.Order.Seller); e != nil {
				return e
			}
		}
		current, _, _, e := s.factsTx(ctx, tx, r.Order, r.Paid, reg)
		if e != nil {
			return e
		}
		if current.Digest() != r.Digest {
			return ErrConflict
		}
		if _, _, e = s.machine.reverifyOriginalPaidTx(ctx, tx, r.Paid, original, r.PaidReceipt); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.finance_dispatches(batch_id,submitted_by,prepared_by,approved_by,original_request_key,intent_digest) VALUES($1,$2,$3,$4,$5,$6)`, id, p.UserID, r.Prepared, r.Approved, r.Intent.RequestKey, r.Intent.Digest())
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE p11.finance_batch_contexts SET dispatched_by=$2,dispatched_at=clock_timestamp(),query_generation=1,next_query_at=clock_timestamp()+interval '15 seconds',updated_at=clock_timestamp() WHERE batch_id=$1`, id, p.UserID)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE p11.channel_requests SET state='SENT',version=version+1,next_query_at=clock_timestamp()+interval '15 seconds' WHERE id=$1 AND state='INTENT'`, r.ChannelRequest)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE p11.durable_jobs SET state='CLAIMED',claim_generation=claim_generation+1,claimed_until=clock_timestamp()+interval '15 seconds',tries=tries+1 WHERE id=$1`, r.Job)
		if e != nil {
			return e
		}
		if e = financeActionTx(ctx, tx, r, &p.UserID, "DISPATCH", "SUBMITTED", ""); e != nil {
			return e
		}
		started = true
		return nil
	})
	if e != nil || v.Replayed || !started {
		return v, e
	}
	return s.performFinance(ctx, id, 1, true)
}
func (s *SellerFinanceService) QueryBatch(ctx context.Context, p identity.Principal, id string, in SellerFinanceVersion, key string) (SellerFinanceView, error) {
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return SellerFinanceView{}, e
	}
	defer end()
	if !ids.Valid(id) || !financeVersion(in.Version) {
		return SellerFinanceView{}, fault.New(fault.Invalid, "Original batch version required")
	}
	var generation int64
	auth := func(ctx context.Context, tx pgx.Tx) (financeRecord, error) {
		r, e := financeRecordTx(ctx, tx, id)
		if e != nil {
			return r, e
		}
		return r, financeStaff(ctx, tx, p, r.Order, "finance:query", "FINANCE")
	}
	v, e := s.command(ctx, p, "querySettlementBatch", id, key, in, auth, func(ctx context.Context, tx pgx.Tx, r financeRecord) error {
		if r.Version != in.Version || r.Dispatched == nil || r.State == "SETTLED" || r.State == "FAILED" || r.Next != nil && r.Next.After(r.Order.Now) {
			return ErrConflict
		}
		reg, _, e := s.registration(r)
		if e != nil || !reg.Channel.route.ValidAt(r.Paid.Binding, r.Order.Now, false) {
			return ErrBinding
		}
		if e = claimFinanceQueryTx(ctx, tx, r, &p.UserID); e != nil {
			return e
		}
		generation = r.Generation + 1
		return nil
	})
	if e != nil || v.Replayed || generation == 0 {
		return v, e
	}
	return s.performFinance(ctx, id, generation, false)
}
func claimFinanceQueryTx(ctx context.Context, tx pgx.Tx, r financeRecord, actor *string) error {
	if !financeVersion(r.Generation) {
		return ErrConflict
	}
	_, e := tx.Exec(ctx, `UPDATE p11.finance_batch_contexts SET query_generation=query_generation+1,next_query_at=clock_timestamp()+interval '15 seconds',updated_at=clock_timestamp(),review_required=false WHERE batch_id=$1`, r.ID)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE p11.durable_jobs SET state='CLAIMED',claim_generation=claim_generation+1,claimed_until=clock_timestamp()+interval '15 seconds',tries=tries+1 WHERE id=$1`, r.Job)
	if e != nil {
		return e
	}
	return financeActionTx(ctx, tx, r, actor, "QUERY", r.State, "")
}
func (s *SellerFinanceService) RecoverFinanceOne(ctx context.Context) (bool, error) {
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return false, e
	}
	defer end()
	var id string
	var generation int64
	worked := false
	refs := make([]string, 0, len(s.registrations))
	for ref := range s.registrations {
		refs = append(refs, ref)
	}
	e = s.machine.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		e := tx.QueryRow(ctx, `SELECT c.batch_id FROM p11.finance_batch_contexts c JOIN p11.settlement_batches b ON b.id=c.batch_id JOIN p11.durable_jobs j ON j.id=c.durable_job_id WHERE c.route_ref=ANY($1::text[]) AND c.dispatched_at IS NOT NULL AND c.next_query_at<=clock_timestamp() AND b.state IN('SUBMITTED','UNKNOWN') AND j.state IN('PENDING','CLAIMED') AND (j.state='PENDING' OR j.claimed_until<=clock_timestamp()) ORDER BY c.next_query_at,c.batch_id LIMIT 1`, refs).Scan(&id)
		if e == pgx.ErrNoRows {
			return nil
		}
		if e != nil {
			return e
		}
		r, e := financeRecordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if r.Dispatched == nil || r.Next == nil || r.Next.After(r.Order.Now) || r.State != "SUBMITTED" && r.State != "UNKNOWN" {
			return nil
		}
		var tries int
		if e = tx.QueryRow(ctx, `SELECT tries FROM p11.durable_jobs WHERE id=$1 FOR UPDATE`, r.Job).Scan(&tries); e != nil {
			return e
		}
		worked = true
		reg, _, e := s.registration(r)
		if e != nil || !reg.Channel.route.ValidAt(r.Paid.Binding, r.Order.Now, false) || tries >= 128 {
			reason := "ORIGINAL_ROUTE_REVOKED"
			if e == nil {
				reason = "ORIGINAL_QUERY_HORIZON_EXCEEDED"
			}
			_, e = tx.Exec(ctx, `UPDATE p11.finance_batch_contexts SET review_required=true,updated_at=clock_timestamp() WHERE batch_id=$1`, id)
			if e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `UPDATE p11.durable_jobs SET state='DEAD',claimed_until=NULL,last_safe_error=$2 WHERE id=$1`, r.Job, reason)
			if e != nil {
				return e
			}
			if e = financeIssueTx(ctx, tx, r, reason, ""); e != nil {
				return e
			}
			return financeActionTx(ctx, tx, r, nil, "REQUIRE_REVIEW", r.State, "")
		}
		if e = claimFinanceQueryTx(ctx, tx, r, nil); e != nil {
			return e
		}
		generation = r.Generation + 1
		return nil
	})
	if e != nil || generation == 0 {
		return worked, e
	}
	_, e = s.performFinance(ctx, id, generation, false)
	return true, e
}
func (s *SellerFinanceService) performFinance(ctx context.Context, id string, generation int64, submit bool) (SellerFinanceView, error) {
	var r financeRecord
	e := s.machine.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error { var e error; r, e = financeRecordTx(ctx, tx, id); return e })
	if e != nil {
		return SellerFinanceView{}, e
	}
	reg, _, e := s.registration(r)
	if e != nil {
		return r.view(), e
	}
	if r.Generation != generation || r.Dispatched == nil {
		return r.view(), nil
	}
	call, cancel := context.WithTimeout(ctx, 10*time.Second)
	if submit {
		cancel()
		if time.Since(*r.Dispatched) > 3*time.Second {
			return r.view(), nil
		}
		call, cancel = context.WithTimeout(ctx, 3*time.Second)
	}
	defer cancel()
	var observation financeObservation
	if submit {
		observation, e = reg.Channel.Submit(call, r.Intent)
	} else {
		observation, e = reg.Channel.Query(call, r.Intent)
	}
	defer observation.Close()
	if observation.kind == "" {
		observation = reg.Channel.unresolved(r.Intent, "ORIGINAL_QUERY_UNRESOLVED")
	}
	save, end := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer end()
	v, saveErr := s.saveFinanceObservation(save, id, generation, observation)
	if saveErr != nil {
		return v, saveErr
	}
	return v, nil
}
func financeIssueTx(ctx context.Context, tx pgx.Tx, r financeRecord, reason, observation string) error {
	var ref *string
	if observation != "" {
		ref = &observation
	}
	_, e := tx.Exec(ctx, `INSERT INTO p11.finance_issues(id,batch_id,reason,observation_id,query_generation) VALUES($1,$2,$3,$4,$5) ON CONFLICT(batch_id,reason,query_generation) DO NOTHING`, ids.New("financeissue"), r.ID, reason, ref, r.Generation)
	return e
}
func (s *SellerFinanceService) saveFinanceObservation(ctx context.Context, id string, generation int64, o financeObservation) (SellerFinanceView, error) {
	var v SellerFinanceView
	e := s.machine.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := financeRecordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if o.intentHash != r.Intent.Digest() {
			return ErrBinding
		}
		ref := ""
		if o.receipt != nil {
			encoded, e := s.machine.receipts.sealFinanceReceipt(r.Intent, generation, o)
			if e != nil {
				return e
			}
			defer clear(encoded)
			ref = ids.New("financeobservation")
			_, e = tx.Exec(ctx, `INSERT INTO p11.finance_observations(id,batch_id,query_generation,intent_digest,kind,method,amount_fen,evidence_hash,encrypted_raw,encrypted_digest,observed_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(batch_id,query_generation,evidence_hash) DO NOTHING`, ref, id, generation, r.Intent.Digest(), o.kind, o.method, o.amount, o.evidence, encoded, outbox.Digest(encoded), o.observed)
			if e != nil {
				return e
			}
			if e = tx.QueryRow(ctx, `SELECT id FROM p11.finance_observations WHERE batch_id=$1 AND query_generation=$2 AND evidence_hash=$3`, id, generation, o.evidence).Scan(&ref); e != nil {
				return e
			}
		}
		if r.Generation != generation || r.State == "SETTLED" || r.State == "FAILED" {
			v = r.view()
			return nil
		}
		state, channel, job := "UNKNOWN", "UNKNOWN", "PENDING"
		review := false
		reason := ""
		switch o.kind {
		case "DIRECT_ORIGINAL_CREDIT_CONFIRMED", "SHARING_CONFIRMED":
			state, channel, job = "SETTLED", "SUCCEEDED", "DONE"
		case "SHARING_CONFIRMED_FAILED":
			state, channel, job = "FAILED", "FAILED", "DONE"
			review = true
			reason = "SHARING_FAILED"
		case "DIRECT_RECEIPT_DISCREPANCY":
			review = true
			reason = "DIRECT_RECEIPT_DISCREPANCY"
		case "SHARING_ACCEPTED_NOT_SETTLED", "SHARING_PROCESSING":
		default:
			reason = "ORIGINAL_QUERY_UNRESOLVED"
		}
		// A true original channel result remains recordable after a dispute or
		// authority revocation. New financial side effects are admitted elsewhere.
		if reason != "" {
			if e = financeIssueTx(ctx, tx, r, reason, ref); e != nil {
				return e
			}
		}
		var latest *string
		if ref != "" {
			latest = &ref
		}
		_, e = tx.Exec(ctx, `UPDATE p11.finance_batch_contexts SET last_observation_id=COALESCE($2,last_observation_id),next_query_at=clock_timestamp()+interval '15 seconds',review_required=$3,updated_at=clock_timestamp() WHERE batch_id=$1`, id, latest, review)
		if e != nil {
			return e
		}
		raw, _ := json.Marshal(map[string]string{"batch_id": id, "state": state, "evidence_hash": o.evidence})
		_, e = tx.Exec(ctx, `UPDATE p11.channel_requests SET state=$2,version=version+1,safe_result=$3,next_query_at=clock_timestamp()+interval '15 seconds' WHERE id=$1`, r.ChannelRequest, channel, raw)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE p11.durable_jobs SET state=$2,claimed_until=NULL,run_at=clock_timestamp()+interval '15 seconds',last_safe_error=NULLIF($3,'') WHERE id=$1`, r.Job, job, reason)
		if e != nil {
			return e
		}
		if state == "SETTLED" {
			_, e = tx.Exec(ctx, `UPDATE p11.settlement_items SET state='SETTLED' WHERE id IN(SELECT item_id FROM p11.batch_items WHERE batch_id=$1)`, id)
			if e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `UPDATE p11.settlements SET state='SETTLED',version=version+1 WHERE id IN(SELECT settlement_id FROM p11.settlement_items WHERE id IN(SELECT item_id FROM p11.batch_items WHERE batch_id=$1))`, id)
			if e != nil {
				return e
			}
		}
		if e = financeActionTx(ctx, tx, r, nil, "OBSERVE", state, ref); e != nil {
			return e
		}
		current, e := financeRecordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		v = current.view()
		return nil
	})
	return v, e
}
