package rental

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/money"
	"p11.local/compute/shared/strictjson"
	"strconv"
	"time"
)

// Original candidates and independent fault-gap items use separate chains. No
// gap field can add AVAILABLE time or change an original candidate signature.
type GapCalculationItem struct {
	Profile      string                 `json:"profile_id"`
	Session      string                 `json:"session_id"`
	Sequence     string                 `json:"sequence"`
	Verification string                 `json:"verification_id"`
	Version      int64                  `json:"verification_version"`
	BundleHash   string                 `json:"bundle_sha256"`
	SourceHash   string                 `json:"source_sha256"`
	Context      rentalmeter.GapContext `json:"context"`
	State        string                 `json:"verification_state"`
	Configured   bool                   `json:"source_configured"`
	Eligible     bool                   `json:"eligible"`
	Segments     []rentalmeter.Segment  `json:"segments"`
	FaultNS      string                 `json:"fault_ns"`
	UnknownNS    string                 `json:"unknown_ns"`
	Previous     string                 `json:"previous_item_sha256"`
}

func newGapHistoryMeter(s Session, upper, now time.Time, paid money.Fen, terms []string, funding string) (*historyMeter, error) {
	m, e := newHistoryMeter(s, upper, now, paid, terms, funding)
	if e != nil {
		return nil, e
	}
	m.profile = HistoryGapMeterProfile
	m.gapBoundaries = map[string]bool{}
	c := historyContext{Profile: m.profile, Scope: cleanupScope(s), Version: s.Version, Upper: m.upper, Started: timePointer(s.Started), Hard: timePointer(s.HardDeadline), Price: clonePrice(s.Contract.Price), Budget: s.Budget, Paid: paid, Terms: append([]string(nil), terms...), Funding: funding, Stopped: historyStopped(s)}
	raw, e := json.Marshal(c)
	if e != nil {
		return nil, e
	}
	m.anchorHash = outbox.Digest(raw)
	m.itemHash = m.anchorHash
	m.gapHash = m.anchorHash
	return m, nil
}
func (m *historyMeter) addGap(v rentalmeter.GapView, configured, current bool) (GapCalculationItem, error) {
	var empty GapCalculationItem
	g := v.Bundle.Statement.Context
	if m == nil || m.done || m.profile != HistoryGapMeterProfile || m.gapCount >= rentalmeter.MaximumGapHistory || v.Validate() != nil || v.Updated.After(m.now) || g.Scope != cleanupScope(m.session) || g.Version != m.session.Version || g.Count != strconv.FormatInt(m.count, 10) || m.session.Started.IsZero() || !historyStopped(m.session) || g.Started != m.session.Started.UTC().Format(time.RFC3339Nano) || g.Upper != m.upper.Format(time.RFC3339Nano) || g.Hard != m.session.HardDeadline.UTC().Format(time.RFC3339Nano) {
		return empty, ErrMeter
	}
	expectedLast := ""
	if m.last == nil {
		expectedLast = zeroDigest
	} else {
		raw, _ := json.Marshal(m.last)
		expectedLast = outbox.Digest(raw)
	}
	if g.Last != expectedLast || m.gapBoundaries[g.Left] {
		return empty, ErrMeter
	}
	m.gapBoundaries[g.Left] = true
	begin, _ := time.Parse(time.RFC3339Nano, g.Begins)
	end, _ := time.Parse(time.RFC3339Nano, g.Ends)
	item := GapCalculationItem{Profile: "P11_RENTAL_GAP_CALCULATION_ITEM_1", Session: m.session.ID, Sequence: strconv.FormatInt(m.gapCount+1, 10), Verification: v.ID, Version: v.Version, BundleHash: v.BundleHash, SourceHash: v.Source.Digest(), Context: g, State: v.State, Configured: configured, Eligible: configured && current && v.SourceCurrent && v.ContextCurrent && v.State == "APPROVED", Segments: append([]rentalmeter.Segment(nil), v.Bundle.Statement.Segments...), Previous: m.gapHash}
	fault := int64(0)
	if item.Eligible {
		for _, segment := range item.Segments {
			if segment.State == "FAULT" {
				a, _ := time.Parse(time.RFC3339Nano, segment.Begins)
				b, _ := time.Parse(time.RFC3339Nano, segment.Ends)
				fault += b.Sub(a).Nanoseconds()
			}
		}
		m.gapQualified++
	} else if item.State == "APPROVED" {
		item.State = "APPROVED_NOT_CURRENT"
	}
	item.FaultNS = strconv.FormatInt(fault, 10)
	item.UnknownNS = strconv.FormatInt(end.Sub(begin).Nanoseconds()-fault, 10)
	raw, e := json.Marshal(item)
	if e != nil {
		return empty, e
	}
	m.gapHash = outbox.Digest(raw)
	m.gapFault += fault
	m.gapCount++
	return item, nil
}

const zeroDigest = "0000000000000000000000000000000000000000000000000000000000000000"

func (s *Service) meterGapsTx(ctx context.Context, tx pgx.Tx, r sessionRecord, m *historyMeter, sources map[string]historySource, emit func(GapCalculationItem) error) error {
	rows, e := tx.Query(ctx, `SELECT v.id FROM p11.rental_gap_verifications v WHERE v.session_id=$1 AND p11.rental_gap_context_current(convert_from(v.context_raw,'UTF8')::jsonb) AND NOT EXISTS(SELECT 1 FROM p11.rental_gap_verifications newer WHERE newer.gap_digest=v.gap_digest AND newer.gap_revision>v.gap_revision) ORDER BY(convert_from(v.context_raw,'UTF8')::jsonb->>'left_sequence')::bigint,v.id LIMIT 65`, r.Session.ID)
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
	if len(names) > 64 {
		return ErrMeter
	}
	for _, id := range names {
		v, e := s.loadGapTx(ctx, tx, r, id)
		if e != nil {
			return e
		}
		source, ok := sources[v.Source.Digest()]
		if !ok || source.source != v.Source {
			return ErrMeter
		}
		v.SourceCurrent = source.current
		var current bool
		if e = tx.QueryRow(ctx, `SELECT p11.rental_gap_verification_current($1,$2)`, id, m.now).Scan(&current); e != nil {
			return e
		}
		actual, e := s.gapContextTx(ctx, tx, r, mustGapSequence(v.Bundle.Statement.Context.Left))
		if e != nil || actual != v.Bundle.Statement.Context {
			return ErrMeter
		}
		item, e := m.addGap(v, source.configured, current)
		if e != nil {
			return e
		}
		if emit != nil {
			if e = emit(item); e != nil {
				return e
			}
		}
	}
	return nil
}
func mustGapSequence(text string) int64 {
	n, e := avCounter(text)
	if e != nil {
		return -1
	}
	return n
}
func (w *meterItemWriter) addGap(item GapCalculationItem) error {
	raw, e := json.Marshal(item)
	if e != nil {
		return e
	}
	contextRaw, _ := json.Marshal(item.Context)
	segments, _ := json.Marshal(item.Segments)
	_, e = w.tx.Exec(w.ctx, `INSERT INTO p11.rental_meter_calculation_gaps(calculation_id,session_id,sequence,verification_id,verification_version,gap_digest,source_configured,eligible,context_raw,segments,item_raw,item_digest,previous_item_digest,fault_ns,unknown_ns) VALUES($1,$2,$3::bigint,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14::bigint,$15::bigint)`, w.calculation, w.session, item.Sequence, item.Verification, item.Version, item.Context.Digest(), item.Configured, item.Eligible, contextRaw, segments, raw, outbox.Digest(raw), item.Previous, item.FaultNS, item.UnknownNS)
	return e
}

type GapCalculationPage struct {
	Calculation string               `json:"calculation_id"`
	Items       []GapCalculationItem `json:"items"`
	Next        *string              `json:"next_sequence"`
}

func decodeGapCalculationItem(raw []byte, digest string) (GapCalculationItem, error) {
	var v GapCalculationItem
	if strictjson.Decode(raw, &v, 12288) != nil || outbox.Digest(raw) != digest || v.Context.Validate() != nil {
		return v, ErrMeter
	}
	if v.Profile != "P11_RENTAL_GAP_CALCULATION_ITEM_1" || v.Session != v.Context.Scope.Session || !ids.Valid(v.Verification) || v.Version < 1 || v.Version > 3 || !isSHA(v.BundleHash) || !isSHA(v.SourceHash) || !isSHA(v.Previous) {
		return v, ErrMeter
	}
	if n, e := avCounter(v.Sequence); e != nil || n < 1 || n > 64 {
		return v, ErrMeter
	}
	fault, fe := nanoCounter(v.FaultNS)
	unknown, ue := nanoCounter(v.UnknownNS)
	begin, _ := time.Parse(time.RFC3339Nano, v.Context.Begins)
	end, _ := time.Parse(time.RFC3339Nano, v.Context.Ends)
	if fe != nil || ue != nil || fault+unknown != end.Sub(begin).Nanoseconds() || len(v.Segments) < 1 || len(v.Segments) > 5 {
		return v, ErrMeter
	}
	previous := v.Context.Begins
	expectedFault := int64(0)
	for i, part := range v.Segments {
		a, ae := time.Parse(time.RFC3339Nano, part.Begins)
		b, be := time.Parse(time.RFC3339Nano, part.Ends)
		if ae != nil || be != nil || part.Begins != previous || !b.After(a) || part.State != "FAULT" && part.State != "UNKNOWN" || i > 0 && v.Segments[i-1].State == part.State {
			return v, ErrMeter
		}
		previous = part.Ends
		if v.Eligible && part.State == "FAULT" {
			expectedFault += b.Sub(a).Nanoseconds()
		}
	}
	if (v.State == "APPROVED") != v.Eligible || previous != v.Context.Ends || fault != expectedFault || v.Eligible && (!v.Configured || v.State != "APPROVED" || v.Version != 2) {
		return v, ErrMeter
	}
	switch v.State {
	case "PENDING":
		if v.Version != 1 {
			return v, ErrMeter
		}
	case "APPROVED", "APPROVED_NOT_CURRENT", "REJECTED":
		if v.Version != 2 {
			return v, ErrMeter
		}
	case "REVOKED":
		if v.Version != 3 {
			return v, ErrMeter
		}
	default:
		return v, ErrMeter
	}
	canonical, _ := json.Marshal(v)
	if !bytes.Equal(canonical, raw) {
		return v, ErrMeter
	}
	return v, nil
}
func (s *Service) ListMeterGaps(ctx context.Context, p identity.Principal, session, id, after string) (GapCalculationPage, error) {
	out := GapCalculationPage{Calculation: id, Items: []GapCalculationItem{}}
	if e := s.configured(); e != nil {
		return out, e
	}
	cursor := int64(0)
	if after != "" {
		var e error
		cursor, e = avCounter(after)
		if e != nil {
			return out, fault.New(fault.Invalid, "Original gap item cursor required")
		}
	}
	if !ids.Valid(session) || !ids.Valid(id) || cursor > 64 {
		return out, fault.New(fault.Invalid, "Original calculation and gap item cursor required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if _, e := s.intervalReaderTx(ctx, tx, p, session); e != nil {
			return e
		}
		v, e := loadMeterCalculationTx(ctx, tx, session, id)
		if e != nil {
			return e
		}
		count := int64(0)
		if v.Summary.GapCount != nil {
			count = *v.Summary.GapCount
		}
		if cursor > count {
			return fault.New(fault.Invalid, "Gap item cursor exceeds original count")
		}
		rows, e := tx.Query(ctx, `SELECT item_raw,item_digest,sequence FROM p11.rental_meter_calculation_gaps WHERE calculation_id=$1 AND sequence>$2 ORDER BY sequence LIMIT 17`, id, cursor)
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
			if len(out.Items) == 16 {
				next := out.Items[15].Sequence
				out.Next = &next
				break
			}
			item, e := decodeGapCalculationItem(raw, digest)
			if e != nil || item.Session != session || item.Sequence != strconv.FormatInt(sequence, 10) || sequence != cursor+int64(len(out.Items))+1 {
				return ErrMeter
			}
			out.Items = append(out.Items, item)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if (out.Next == nil) != (cursor+int64(len(out.Items)) == count) {
			return ErrMeter
		}
		return nil
	})
	return out, e
}
