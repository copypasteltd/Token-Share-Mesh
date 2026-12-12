package rental

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/budget"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/money"
	"p11.local/compute/shared/strictjson"
)

const RentalBillingProfile = "P11_ACCEPTED_RENTAL_HISTORY_1"

type RentalBillingOutcome struct {
	Profile       string    `json:"profile_id"`
	Qualification string    `json:"qualification_id"`
	Meter         string    `json:"final_meter_id"`
	Journal       string    `json:"journal_id,omitempty"`
	Gross         money.Fen `json:"gross_fen"`
	Commission    money.Fen `json:"commission_fen"`
	Seller        money.Fen `json:"provisional_seller_fen"`
	RefundDue     money.Fen `json:"refund_due_fen"`
	Meaning       string    `json:"meaning"`
}

func (in MeterDecisionWrite) valid() bool {
	if !ids.Valid(in.Calculation) || in.Revision < 1 || in.Revision > MaximumMeterRevisions || !isSHA(in.CalculationHash) || !isSHA(in.HistoryHash) || !in.Reviewed {
		return false
	}
	return in.Decision == "ACCEPT" && in.Reason == "ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED" || in.Decision == "REJECT" && (in.Reason == "ORIGINAL_DURATION_DISPUTED" || in.Reason == "INDEPENDENT_EVIDENCE_DISPUTED")
}

// Original buyer decision, final meter, qualification, mirrors, reservation
// resolution and event commit together. A rejected/unknown statement cannot
// consume capacity or request a refund/settlement. No channel request is sent.
func (s *Service) DecideMeter(ctx context.Context, p identity.Principal, session string, in MeterDecisionWrite, key string) (MeterDecision, error) {
	var out MeterDecision
	if e := s.configured(); e != nil {
		return out, e
	}
	if !ids.Valid(session) || !in.valid() {
		return out, fault.New(fault.Invalid, "Explicit original complete hourly calculation decision required")
	}
	cmd, e := command(p, "decideRentalMeterStatement", session, key, in)
	if e != nil {
		return out, e
	}
	var record sessionRecord
	result, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, cmd, func(tx pgx.Tx) error {
		if e := identity.RequireRoleTx(ctx, tx, p, "rental:meter:decide", "BUYER", true); e != nil {
			return e
		}
		order, e := lockSessionOrder(ctx, tx, session, p, true)
		if e != nil {
			return e
		}
		if order.Buyer != p.UserID {
			return fault.New(fault.Forbidden, "Original hourly buyer required")
		}
		record, e = loadSessionTx(ctx, tx, session, order)
		if e != nil {
			return e
		}
		v, e := loadMeterCalculationTx(ctx, tx, session, in.Calculation)
		if e != nil {
			return e
		}
		if v.CalculationHash != in.CalculationHash || v.Summary.HistoryHash != in.HistoryHash || v.Revision != in.Revision {
			return fault.New(fault.Conflict, "Exact original hourly calculation required")
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		original, e := loadMeterCalculationTx(ctx, tx, session, in.Calculation)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if original.Decision != nil {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Calculation already decided; recover original request")
		}
		var final bool
		var latest int64
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.accepted_rental_settlements WHERE session_id=$1),coalesce((SELECT max(revision) FROM p11.rental_meter_calculations WHERE session_id=$1),0)`, session).Scan(&final, &latest); e != nil {
			return outbox.StoredResult{}, e
		}
		if final {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original rental has already been accepted")
		}
		if latest != in.Revision {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Newer original calculation exists; review that statement")
		}
		now := time.Time{}
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return outbox.StoredResult{}, e
		}
		now = now.Round(0).UTC()
		out = MeterDecision{ID: ids.New("meterdecision"), Calculation: in.Calculation, Decision: in.Decision, Reason: in.Reason, Actor: p.UserID, Created: now}
		if in.Decision == "ACCEPT" {
			current, e := s.calculateHistoryTx(ctx, tx, record, nil, nil)
			if e != nil {
				return outbox.StoredResult{}, e
			}
			if current.HistoryHash != in.HistoryHash || current.Status != "PENDING_BUYER" || !current.Stopped || current.Charge == nil || current.VerifiedMS == nil || current.Refund == nil || current.UnknownNS != "0" || current.UnreportedNS != "0" || current.BuyerAccepted || current.BudgetReleased {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Complete current independently corroborated hourly outcome required")
			}
			funds, e := meterFundsTx(ctx, tx, record)
			if e != nil {
				return outbox.StoredResult{}, e
			}
			if funds.RefundCount != 0 {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Original refund or financial review prevents new consumption")
			}
			var held bool
			if e = tx.QueryRow(ctx, `SELECT p11.current_dispute_hold($1) OR EXISTS(SELECT 1 FROM p11.refund_applications WHERE order_id=$1 AND review_state IN('PENDING','APPROVED'))`, record.Session.Contract.Order).Scan(&held); e != nil {
				return outbox.StoredResult{}, e
			}
			if held {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Original financial dispute/refund needs resolution")
			}
			billing, e := settleRentalMeterTx(ctx, tx, record, original, current, out)
			if e != nil {
				return outbox.StoredResult{}, e
			}
			out.Settlement = &billing
			out.Created = current.Observed
		}
		safe, _ := json.Marshal(out)
		event := ids.New("event")
		payload, _ := json.Marshal(map[string]any{"decision_id": out.ID, "calculation_id": out.Calculation, "session_id": session, "decision": in.Decision, "buyer_id": p.UserID, "calculation_sha256": in.CalculationHash, "history_sha256": in.HistoryHash, "has_billing_qualification": out.Settlement != nil, "physical_resource_released": false})
		if _, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_METER_DECISION',$2,1,'RentalMeterBuyerDecided','1.0',$3,'PENDING')`, event, out.ID, payload); e != nil {
			return outbox.StoredResult{}, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_meter_decisions(id,calculation_id,session_id,buyer_id,decision,reason_code,calculation_digest,history_digest,key_digest,request_digest,safe_response,event_id,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, out.ID, out.Calculation, session, p.UserID, out.Decision, out.Reason, in.CalculationHash, in.HistoryHash, outbox.Digest([]byte(key)), outbox.Digest(cmd.Request), safe, event, out.Created)
		return outbox.StoredResult{Reference: out.ID, Body: safe, HTTPStatus: 200}, e
	})
	if e != nil {
		return out, e
	}
	if strictjson.Decode(result.Body, &out, 8192) != nil || out.Validate() != nil || !ids.Valid(out.ID) || out.Calculation != in.Calculation || out.Actor != p.UserID || out.Decision != in.Decision || out.Reason != in.Reason || (out.Settlement != nil) != (in.Decision == "ACCEPT") {
		return MeterDecision{}, fault.New(fault.Unavailable, "Original hourly decision receipt requires recovery")
	}
	out.Replayed = result.Replayed
	return out, nil
}
func settleRentalMeterTx(ctx context.Context, tx pgx.Tx, r sessionRecord, v MeterStatementView, current HistorySummary, decision MeterDecision) (RentalBillingOutcome, error) {
	var out RentalBillingOutcome
	c := r.Session.Contract
	// Lock the original reservation before writing any qualification/ledger rows.
	reservation, e := budget.LookupTx(ctx, tx, budget.Scope{OrderID: c.Order, BuyerID: c.Buyer, SellerID: c.Seller, ContractHash: c.ContractHash}, r.Session.ID)
	if e != nil {
		return out, e
	}
	if reservation.Reservation.State != "RESERVED" || reservation.Reservation.MaximumFen != current.Budget || reservation.Reservation.PurposeKind != "RENTAL_SESSION" {
		return out, fault.New(fault.Conflict, "Original hourly reservation must remain completely held until acceptance")
	}
	split, e := current.Price.SplitRetained(*current.Charge)
	if e != nil {
		return out, e
	}
	out = RentalBillingOutcome{Profile: RentalBillingProfile, Qualification: ids.New("qualification"), Meter: ids.New("meter"), Gross: *current.Charge, Commission: split.CommissionFen, Seller: split.SellerNetFen, RefundDue: *current.Refund, Meaning: "ACCEPTED_EARNED_MIRROR_REFUND_AND_CHANNEL_CREDIT_SEPARATE"}
	evidenceRaw, _ := json.Marshal(struct{ Profile, Calculation, CalculationHash, HistoryHash, Decision, OrderHash string }{RentalBillingProfile, v.ID, v.CalculationHash, current.HistoryHash, decision.ID, c.ContractHash})
	evidence := outbox.Digest(evidenceRaw)
	if _, e = tx.Exec(ctx, `INSERT INTO p11.meter_statements(id,session_id,revision,confirmed_duration_ms,amount_fen,evidence_hash,is_final,created_at,authority_profile,calculation_id,buyer_decision_id) VALUES($1,$2,$3,$4,$5,$6,true,$7,$8,$9,$10)`, out.Meter, r.Session.ID, v.Revision, *current.VerifiedMS, out.Gross, evidence, current.Observed, RentalBillingProfile, v.ID, decision.ID); e != nil {
		return RentalBillingOutcome{}, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO p11.trade_qualifications(id,order_id,source_type,source_id,gross_fen,evidence_hash) VALUES($1,$2,'FINAL_RENTAL_METER',$3,$4,$5)`, out.Qualification, c.Order, out.Meter, out.Gross, evidence); e != nil {
		return RentalBillingOutcome{}, e
	}
	if out.Gross > 0 {
		out.Journal = ids.New("journal")
		if _, e = tx.Exec(ctx, `INSERT INTO p11.journal_transactions(id,order_id,source_type,source_id) VALUES($1,$2,'P11_ACCEPTED_RENTAL_HISTORY_1',$3)`, out.Journal, c.Order, out.Qualification); e != nil {
			return RentalBillingOutcome{}, e
		}
		lines := []struct {
			code   string
			amount money.Fen
		}{{"SERVICE_CONSUMED_MIRROR", out.Gross}, {"SELLER_EARNED_PROVISIONAL_MIRROR", -out.Seller}, {"PLATFORM_COMMISSION_ACCRUED_MIRROR", -out.Commission}}
		number := 0
		for _, line := range lines {
			if line.amount == 0 {
				continue
			}
			number++
			var account string
			e = tx.QueryRow(ctx, `INSERT INTO p11.ledger_accounts(id,account_code,classification) VALUES($1,$2,'NON_CUSTODIAL_MIRROR') ON CONFLICT(account_code) DO NOTHING RETURNING id`, ids.New("account"), line.code).Scan(&account)
			if e == pgx.ErrNoRows {
				e = tx.QueryRow(ctx, `SELECT id FROM p11.ledger_accounts WHERE account_code=$1 AND classification='NON_CUSTODIAL_MIRROR' AND currency='CNY' FOR SHARE`, line.code).Scan(&account)
			}
			if e != nil {
				return RentalBillingOutcome{}, e
			}
			if _, e = tx.Exec(ctx, `INSERT INTO p11.journal_entries(id,journal_id,account_id,amount_fen,line_number) VALUES($1,$2,$3,$4,$5)`, ids.New("entry"), out.Journal, account, line.amount, number); e != nil {
				return RentalBillingOutcome{}, e
			}
		}
	}
	raw, _ := json.Marshal(out)
	if _, e = tx.Exec(ctx, `INSERT INTO p11.accepted_rental_settlements(id,session_id,order_id,calculation_id,decision_id,meter_id,qualification_id,journal_id,verified_ms,gross_fen,commission_fen,provisional_seller_fen,refund_due_fen,evidence_hash,safe_outcome,accepted_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, ids.New("rentalbill"), r.Session.ID, c.Order, v.ID, decision.ID, out.Meter, out.Qualification, optionalID(out.Journal), *current.VerifiedMS, out.Gross, out.Commission, out.Seller, out.RefundDue, evidence, raw, current.Observed); e != nil {
		return RentalBillingOutcome{}, e
	}
	if _, e = budget.CompleteTx(ctx, tx, budget.Scope{OrderID: c.Order, BuyerID: c.Buyer, SellerID: c.Seller, ContractHash: c.ContractHash}, r.Session.ID, out.Qualification); e != nil {
		return RentalBillingOutcome{}, e
	}
	return out, nil
}
