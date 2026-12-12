package rental

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const MeterStatementProfile = "P11_RENTAL_METER_CALCULATION_1"

type MeterCalculateWrite struct {
	Expected int64 `json:"expected_session_version"`
}
type MeterDecisionWrite struct {
	Calculation     string `json:"calculation_id"`
	Revision        int64  `json:"expected_revision"`
	CalculationHash string `json:"calculation_sha256"`
	HistoryHash     string `json:"history_sha256"`
	Decision        string `json:"decision"`
	Reason          string `json:"reason_code"`
	Reviewed        bool   `json:"complete_history_reviewed"`
}
type MeterDecision struct {
	ID          string                `json:"decision_id"`
	Calculation string                `json:"calculation_id"`
	Decision    string                `json:"decision"`
	Reason      string                `json:"reason_code"`
	Actor       string                `json:"buyer_id"`
	Created     time.Time             `json:"created_at"`
	Settlement  *RentalBillingOutcome `json:"billing,omitempty"`
	Replayed    bool                  `json:"-"`
}
type MeterStatementView struct {
	Profile         string         `json:"profile_id"`
	ID              string         `json:"calculation_id"`
	Session         string         `json:"session_id"`
	Revision        int64          `json:"revision"`
	CalculationHash string         `json:"calculation_sha256"`
	Summary         HistorySummary `json:"summary"`
	OriginalCurrent bool           `json:"original_history_current"`
	Decision        *MeterDecision `json:"buyer_decision,omitempty"`
	Created         time.Time      `json:"created_at"`
	Replayed        bool           `json:"-"`
}
type CalculationPage struct {
	Calculation string            `json:"calculation_id"`
	Items       []CalculationItem `json:"items"`
	Next        *string           `json:"next_sequence"`
}

func meterViewStored(v MeterStatementView) (outbox.StoredResult, error) {
	raw, e := json.Marshal(v)
	if e != nil || v.Summary.Validate() != nil || len(raw) > 32768 || !ids.Valid(v.ID) || v.Profile != MeterStatementProfile || !isSHA(v.CalculationHash) {
		return outbox.StoredResult{}, ErrMeter
	}
	return outbox.StoredResult{Reference: v.ID, Body: raw, HTTPStatus: 200}, nil
}
func decodeMeterStatement(result outbox.StoredResult, e error) (MeterStatementView, error) {
	var v MeterStatementView
	if e != nil {
		return v, e
	}
	if strictjson.Decode(result.Body, &v, 32768) != nil || v.Summary.Validate() != nil || v.Profile != MeterStatementProfile || !ids.Valid(v.ID) || v.Session != v.Summary.Scope.Session || v.Revision < 1 || v.Revision > MaximumMeterRevisions || !isSHA(v.CalculationHash) {
		return v, fault.New(fault.Unavailable, "Original rental calculation receipt requires recovery")
	}
	raw, _ := json.Marshal(v.Summary)
	if outbox.Digest(raw) != v.CalculationHash || !v.Created.Equal(v.Summary.Observed) || !canonicalMeterTime(v.Created) {
		return v, ErrMeter
	}
	v.Replayed = result.Replayed
	return v, nil
}

// Recalculation is explicit and idempotent; a GET never creates a statement.
func (s *Service) CalculateMeter(ctx context.Context, p identity.Principal, session string, in MeterCalculateWrite, key string) (MeterStatementView, error) {
	var zero MeterStatementView
	if e := s.configured(); e != nil {
		return zero, e
	}
	if !ids.Valid(session) || in.Expected < 1 {
		return zero, fault.New(fault.Invalid, "Original session and version required")
	}
	cmd, e := command(p, "calculateRentalMeterStatement", session, key, in)
	if e != nil {
		return zero, e
	}
	var record sessionRecord
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, cmd, func(tx pgx.Tx) error {
		// A read-only metering role or device must not exhaust the revision
		// budget, or supersede the statement currently being reviewed.
		if err := requireReaderRoleTx(ctx, tx, p, session); err != nil {
			return err
		}
		order, err := lockSessionOrder(ctx, tx, session, p, true)
		if err != nil {
			return err
		}
		record, err = loadSessionTx(ctx, tx, session, order)
		return err
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		if record.Session.Version != in.Expected {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original session changed before metering")
		}
		var final bool
		var previous int64
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.accepted_rental_settlements WHERE session_id=$1),coalesce((SELECT max(revision) FROM p11.rental_meter_calculations WHERE session_id=$1),0)`, session).Scan(&final, &previous); e != nil {
			return outbox.StoredResult{}, e
		}
		if final || previous >= MaximumMeterRevisions || previous >= MaximumMeterRevisions-1 && (p.UserID != record.Session.Contract.Buyer || !historyStopped(record.Session)) {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original rental already accepted or calculation history capacity reached")
		}
		id := ids.New("calculation")
		revision := previous + 1
		// Items refer to a deferred parent because all bytes are one transaction. The
		// complete immutable summary is known only after the last original report.
		writer := meterItemWriter{ctx: ctx, tx: tx, calculation: id, session: session}
		summary, e := s.calculateHistoryTx(ctx, tx, record, writer.add, writer.addGap)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if revision == MaximumMeterRevisions && summary.Status != "PENDING_BUYER" {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Last calculation requires complete original evidence")
		}
		if e = writer.flush(); e != nil {
			return outbox.StoredResult{}, e
		}
		contextRaw, e := json.Marshal(historyContextOf(summary))
		if e != nil {
			return outbox.StoredResult{}, e
		}
		funds, e := meterFundsTx(ctx, tx, record)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		fundsRaw, _ := json.Marshal(funds)
		if outbox.Digest(fundsRaw) != summary.FundingHash {
			return outbox.StoredResult{}, ErrMeter
		}
		raw, e := json.Marshal(summary)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		v := MeterStatementView{Profile: MeterStatementProfile, ID: id, Session: session, Revision: revision, CalculationHash: outbox.Digest(raw), Summary: summary, OriginalCurrent: true, Created: summary.Observed}
		safe, e := meterViewStored(v)
		if e != nil {
			return safe, e
		}
		event := ids.New("event")
		payload, _ := json.Marshal(map[string]any{"calculation_id": id, "session_id": session, "revision": revision, "calculation_sha256": v.CalculationHash, "history_sha256": summary.HistoryHash, "state": summary.Status, "actor_id": p.UserID, "buyer_accepted": false, "budget_released": false})
		if _, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_METER_CALCULATION',$2,$3,'RentalMeterCalculated','1.0',$4,'PENDING')`, event, id, revision, payload); e != nil {
			return safe, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_meter_calculations(id,session_id,revision,session_version,summary_raw,summary_digest,history_digest,candidate_count,qualified_count,last_report_digest,available_ns,fault_ns,unknown_ns,unreported_ns,upper_bound,observed_at,state,charge_fen,confirmed_ms,created_by,key_digest,request_digest,safe_response,event_id,context_raw,context_digest,last_item_digest,funding_raw,gap_count,qualified_gap_count,gap_fault_ns,gap_history_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::bigint,$12::bigint,$13::bigint,$14::bigint,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31::bigint,$32)`, id, session, revision, record.Session.Version, raw, v.CalculationHash, summary.HistoryHash, summary.CandidateCount, summary.QualifiedCount, summary.LastReportHash, summary.AvailableNS, summary.FaultNS, summary.UnknownNS, summary.UnreportedNS, summary.Upper, summary.Observed, summary.Status, summary.Charge, summary.VerifiedMS, p.UserID, outbox.Digest([]byte(key)), outbox.Digest(cmd.Request), safe.Body, event, contextRaw, summary.AnchorHash, summary.TailHash, fundsRaw, summary.GapCount, summary.GapQualified, summary.GapFaultNS, summary.GapHistoryHash)
		return safe, e
	})
	v, e := decodeMeterStatement(stored, e)
	if e == nil && (v.Session != session || v.Summary.SessionVersion != in.Expected) {
		return zero, ErrMeter
	}
	return v, e
}
func optionalID(value string) *string {
	if value == "" {
		return nil
	}
	copy := value
	return &copy
}
func loadMeterCalculationTx(ctx context.Context, tx pgx.Tx, session, id string) (MeterStatementView, error) {
	var v MeterStatementView
	var safe, summary []byte
	var digest string
	var revision int64
	var created time.Time
	e := tx.QueryRow(ctx, `SELECT safe_response,summary_raw,summary_digest,revision,observed_at FROM p11.rental_meter_calculations WHERE id=$1 AND session_id=$2 FOR SHARE`, id, session).Scan(&safe, &summary, &digest, &revision, &created)
	if e == pgx.ErrNoRows {
		return v, fault.New(fault.NotFound, "Original rental calculation not found")
	}
	if e != nil {
		return v, e
	}
	v, e = decodeMeterStatement(outbox.StoredResult{Body: safe}, nil)
	canonical, _ := json.Marshal(v.Summary)
	if e != nil || v.ID != id || v.Session != session || v.Revision != revision || v.CalculationHash != digest || outbox.Digest(summary) != digest || !bytes.Equal(canonical, summary) || !v.Created.Equal(created) {
		return v, ErrMeter
	}
	var decisionRaw []byte
	e = tx.QueryRow(ctx, `SELECT safe_response FROM p11.rental_meter_decisions WHERE calculation_id=$1`, id).Scan(&decisionRaw)
	if e == nil {
		var decision MeterDecision
		if strictjson.Decode(decisionRaw, &decision, 8192) != nil || decision.Validate() != nil || decision.Calculation != id || !ids.Valid(decision.ID) {
			return v, ErrMeter
		}
		if decision.Actor != v.Summary.Scope.Buyer || decision.Created.Before(v.Created) {
			return v, ErrMeter
		}
		if bill := decision.Settlement; bill != nil {
			if v.Summary.Status != "PENDING_BUYER" || v.Summary.Charge == nil || v.Summary.Refund == nil || bill.Gross != *v.Summary.Charge || bill.RefundDue != *v.Summary.Refund {
				return v, ErrMeter
			}
			split, e := v.Summary.Price.SplitRetained(bill.Gross)
			if e != nil || split.CommissionFen != bill.Commission || split.SellerNetFen != bill.Seller {
				return v, ErrMeter
			}
		}
		v.Decision = &decision
	} else if e != pgx.ErrNoRows {
		return v, e
	}
	v.OriginalCurrent = false
	return v, nil
}
func (s *Service) GetMeterStatement(ctx context.Context, p identity.Principal, session, id string) (MeterStatementView, error) {
	var v MeterStatementView
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(session) || id != "" && !ids.Valid(id) {
		return v, fault.New(fault.Invalid, "Original calculation identifier required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		record, e := s.intervalReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		if id == "" {
			e = tx.QueryRow(ctx, `SELECT id FROM p11.rental_meter_calculations WHERE session_id=$1 ORDER BY revision DESC LIMIT 1`, session).Scan(&id)
			if e == pgx.ErrNoRows {
				return fault.New(fault.NotFound, "Original rental has no calculation; create one explicitly")
			}
			if e != nil {
				return e
			}
		}
		v, e = loadMeterCalculationTx(ctx, tx, session, id)
		if e != nil {
			return e
		}
		// Lock source identities first, then check both retained configuration
		// flags and the current database facts. Historical v1 remains readable,
		// but needs a new calculation before any new financial decision.
		v.OriginalCurrent = false
		if v.Summary.Profile != HistoryGapMeterProfile || record.Session.Version != v.Summary.SessionVersion {
			return nil
		}
		sources, _, e := s.meterSourcesTx(ctx, tx, record)
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT v.source_digest,i.source_configured FROM p11.rental_meter_calculation_items i JOIN p11.rental_interval_verifications v ON v.id=i.verification_id WHERE i.calculation_id=$1
          UNION SELECT v.source_digest,g.source_configured FROM p11.rental_meter_calculation_gaps g JOIN p11.rental_gap_verifications v ON v.id=g.verification_id WHERE g.calculation_id=$1 LIMIT 65`, id)
		if e != nil {
			return e
		}
		defer rows.Close()
		seen := map[string]bool{}
		for rows.Next() {
			var digest string
			var configured bool
			if e = rows.Scan(&digest, &configured); e != nil {
				return e
			}
			src, ok := sources[digest]
			if !ok || seen[digest] || len(seen) >= 64 {
				return ErrMeter
			}
			seen[digest] = true
			if src.configured != configured {
				return nil
			}
		}
		if e = rows.Err(); e != nil {
			return e
		}
		rows.Close()
		e = tx.QueryRow(ctx, `SELECT p11.rental_meter_calculation_current($1,clock_timestamp())`, id).Scan(&v.OriginalCurrent)
		if e != nil {
			return e
		}
		return nil
	})
	return v, e
}
func (s *Service) ListMeterItems(ctx context.Context, p identity.Principal, session, id, after string) (CalculationPage, error) {
	out := CalculationPage{Calculation: id, Items: []CalculationItem{}}
	if e := s.configured(); e != nil {
		return out, e
	}
	cursor := int64(0)
	var e error
	if after != "" {
		cursor, e = avCounter(after)
	}
	if e != nil || !ids.Valid(session) || !ids.Valid(id) {
		return out, fault.New(fault.Invalid, "Original calculation and numeric item cursor required")
	}
	e = s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if _, e := s.intervalReaderTx(ctx, tx, p, session); e != nil {
			return e
		}
		v, e := loadMeterCalculationTx(ctx, tx, session, id)
		if e != nil {
			return e
		}
		if cursor > v.Summary.CandidateCount {
			return fault.New(fault.Invalid, "Calculation cursor exceeds original count")
		}
		rows, e := tx.Query(ctx, `SELECT item_raw,item_digest,sequence FROM p11.rental_meter_calculation_items WHERE calculation_id=$1 AND sequence>$2 ORDER BY sequence LIMIT 33`, id, cursor)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var digest string
			var sequence int64
			if e = rows.Scan(&raw, &digest, &sequence); e != nil {
				return e
			}
			if len(out.Items) == 32 {
				next := out.Items[31].Sequence
				out.Next = &next
				break
			}
			var item CalculationItem
			if strictjson.Decode(raw, &item, 8192) != nil || outbox.Digest(raw) != digest || item.Profile != v.Summary.Profile || sequence != cursor+int64(len(out.Items))+1 || item.Sequence != strconv.FormatInt(sequence, 10) || item.Session != session {
				return ErrMeter
			}
			out.Items = append(out.Items, item)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if (out.Next == nil) != (cursor+int64(len(out.Items)) == v.Summary.CandidateCount) {
			return ErrMeter
		}
		return nil
	})
	return out, e
}
func avCounter(text string) (int64, error) {
	n, e := strconv.ParseInt(text, 10, 64)
	if e != nil || n < 0 || n > MaximumAvailabilityCandidates || strconv.FormatInt(n, 10) != text {
		return 0, ErrMeter
	}
	return n, nil
}
