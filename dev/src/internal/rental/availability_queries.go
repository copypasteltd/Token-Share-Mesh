package rental

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/devicecontrol"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"time"
)

type CandidateView struct {
	Report  av.Report  `json:"report"`
	Receipt av.Receipt `json:"receipt"`
}
type CandidatePage struct {
	Items []CandidateView `json:"items"`
	Next  *string         `json:"next_sequence"`
}

func (s *Service) availabilityReaderTx(ctx context.Context, tx pgx.Tx, p identity.Principal, session string) (sessionRecord, error) {
	if p.Kind == identity.Device {
		if e := s.authorizeSession(ctx, p, session, "device:rental", true)(tx); e != nil {
			return sessionRecord{}, e
		}
		o, e := lockSessionOrder(ctx, tx, session, p, false)
		if e != nil {
			return sessionRecord{}, e
		}
		return loadSessionTx(ctx, tx, session, o)
	}
	var buyer, seller string
	e := tx.QueryRow(ctx, `SELECT buyer_id,seller_id FROM p11.rental_authority_contexts WHERE session_id=$1`, session).Scan(&buyer, &seller)
	if e == pgx.ErrNoRows {
		return sessionRecord{}, fault.New(fault.NotFound, "Original rental not found")
	}
	if e != nil {
		return sessionRecord{}, e
	}
	var order originalOrder
	if p.UserID == buyer || p.UserID == seller {
		if e = requireReaderRoleTx(ctx, tx, p, session); e != nil {
			return sessionRecord{}, e
		}
		order, e = lockSessionOrder(ctx, tx, session, p, true)
	} else {
		order, e = s.inspectionActorTx(ctx, tx, p, session, "rental:availability:read")
	}
	if e != nil {
		return sessionRecord{}, e
	}
	return loadSessionTx(ctx, tx, session, order)
}
func (s *Service) loadAvailabilityTx(ctx context.Context, tx pgx.Tx, record sessionRecord, id string) (CandidateView, error) {
	var out CandidateView
	var raw, safe []byte
	var public, digest, state string
	var sequence, remote, duration, mb, me int64
	var begins, ends, received time.Time
	e := tx.QueryRow(ctx, `SELECT r.report_raw,r.safe_response,r.device_public_key,r.report_digest,r.sequence,i.resource_lock_generation,i.begins_at,i.ends_at,i.duration_ms,i.local_monotonic_begin,i.local_monotonic_end,i.state,r.received_at FROM p11.rental_availability_reports r JOIN p11.availability_intervals i ON i.id=r.interval_id WHERE r.interval_id=$1 AND r.session_id=$2`, id, record.Session.ID).Scan(&raw, &safe, &public, &digest, &sequence, &remote, &begins, &ends, &duration, &mb, &me, &state, &received)
	if e == pgx.ErrNoRows {
		return out, fault.New(fault.NotFound, "Original sampled candidate not found")
	}
	if e != nil {
		return out, e
	}
	report, e := av.Decode(raw)
	if e != nil {
		return out, fault.New(fault.Unavailable, "Original candidate bytes require recovery")
	}
	receipt, e := av.DecodeReceipt(safe, report)
	key, ke := devicecontrol.PublicKey(public)
	canonical, _ := json.Marshal(report)
	b, _ := time.Parse(time.RFC3339Nano, report.Begins)
	end, _ := time.Parse(time.RFC3339Nano, report.Ends)
	if e != nil || ke != nil || av.Digest(raw) != digest || av.Digest(canonical) != digest || report.ID != id || receipt.Received != received.UTC().Format(time.RFC3339Nano) || receipt.Sequence != strconv.FormatInt(sequence, 10) || report.Scope.Generation != strconv.FormatInt(remote, 10) || !b.Equal(begins) || !end.Equal(ends) || duration != end.Sub(b).Milliseconds() || report.MonotonicBeginUS != strconv.FormatInt(mb, 10) || report.MonotonicEndUS != strconv.FormatInt(me, 10) || state != "CLAIMED" {
		return out, fault.New(fault.Unavailable, "Original candidate projection requires recovery")
	}
	if e = s.verifyAvailabilityTx(ctx, tx, record, report, key); e != nil {
		return out, e
	}
	return CandidateView{Report: report, Receipt: receipt}, nil
}
func (s *Service) GetAvailabilityCandidate(ctx context.Context, p identity.Principal, session, id string) (CandidateView, error) {
	var out CandidateView
	if e := s.configured(); e != nil {
		return out, e
	}
	if !ids.Valid(session) || !ids.Valid(id) {
		return out, fault.New(fault.Invalid, "Original session and interval required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		record, e := s.availabilityReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		out, e = s.loadAvailabilityTx(ctx, tx, record, id)
		return e
	})
	return out, e
}
func (s *Service) ListAvailabilityCandidates(ctx context.Context, p identity.Principal, session, after string) (CandidatePage, error) {
	out := CandidatePage{Items: []CandidateView{}}
	if e := s.configured(); e != nil {
		return out, e
	}
	sequence := int64(0)
	var e error
	if after != "" {
		sequence, e = av.Counter(after, false)
	}
	if !ids.Valid(session) || e != nil || sequence > MaximumAvailabilityCandidates {
		return out, fault.New(fault.Invalid, "Original session and canonical sequence cursor required")
	}
	e = s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		record, e := s.availabilityReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT interval_id FROM p11.rental_availability_reports WHERE session_id=$1 AND sequence>$2 ORDER BY sequence LIMIT 21`, session, sequence)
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
		more := len(names) > 20
		if more {
			names = names[:20]
		}
		size := 0
		for _, id := range names {
			v, e := s.loadAvailabilityTx(ctx, tx, record, id)
			if e != nil {
				return e
			}
			raw, _ := json.Marshal(v)
			if size+len(raw) > 131072 {
				more = true
				break
			}
			out.Items = append(out.Items, v)
			size += len(raw)
		}
		if more && len(out.Items) > 0 {
			next := out.Items[len(out.Items)-1].Report.Sequence
			out.Next = &next
		}
		return nil
	})
	return out, e
}
