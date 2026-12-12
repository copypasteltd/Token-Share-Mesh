package rental

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"strings"
	"time"
)

type GapContextPage struct {
	Profile string                   `json:"profile_id"`
	Session string                   `json:"session_id"`
	Items   []rentalmeter.GapContext `json:"items"`
	Next    *string                  `json:"next_sequence"`
}

func gapUpper(s Session) (time.Time, error) {
	if s.Started.IsZero() || s.Stopped.IsZero() || !historyStopped(s) || s.HardDeadline.IsZero() {
		return time.Time{}, fault.New(fault.Conflict, "Original started and stopped rental required for gap evidence")
	}
	return minTime(s.Stopped, s.HardDeadline).Round(0).UTC(), nil
}
func (s *Service) gapContextTx(ctx context.Context, tx pgx.Tx, r sessionRecord, left int64) (rentalmeter.GapContext, error) {
	var out rentalmeter.GapContext
	upper, e := gapUpper(r.Session)
	if e != nil {
		return out, e
	}
	var count int64
	var last, leftID, rightID string
	e = tx.QueryRow(ctx, `SELECT count(*),coalesce((SELECT report_digest FROM p11.rental_availability_reports WHERE session_id=$1 ORDER BY sequence DESC LIMIT 1),repeat('0',64)),coalesce((SELECT interval_id FROM p11.rental_availability_reports WHERE session_id=$1 AND sequence=$2),''),coalesce((SELECT interval_id FROM p11.rental_availability_reports WHERE session_id=$1 AND sequence=$2+1),'') FROM p11.rental_availability_reports WHERE session_id=$1`, r.Session.ID, left).Scan(&count, &last, &leftID, &rightID)
	if e != nil {
		return out, e
	}
	if count > MaximumAvailabilityCandidates || left < 0 || left > count || left > 0 && leftID == "" || left < count && rightID == "" {
		return out, ErrMeter
	}
	begin, end := r.Session.Started, upper
	leftHash, rightHash := strings.Repeat("0", 64), strings.Repeat("0", 64)
	if leftID != "" {
		v, e := s.loadAvailabilityTx(ctx, tx, r, leftID)
		if e != nil {
			return out, e
		}
		begin, e = time.Parse(time.RFC3339Nano, v.Report.Ends)
		if e != nil {
			return out, e
		}
		raw, _ := json.Marshal(v.Report)
		leftHash = av.Digest(raw)
	}
	if rightID != "" {
		v, e := s.loadAvailabilityTx(ctx, tx, r, rightID)
		if e != nil {
			return out, e
		}
		next, e := time.Parse(time.RFC3339Nano, v.Report.Begins)
		if e != nil {
			return out, e
		}
		end = minTime(next, upper)
		raw, _ := json.Marshal(v.Report)
		rightHash = av.Digest(raw)
	}
	if !end.After(begin) || begin.Before(r.Session.Started) || begin.After(upper) {
		return out, fault.New(fault.Conflict, "No unreported interval at that original boundary")
	}
	out = rentalmeter.GapContext{Profile: rentalmeter.GapContextProfile, Scope: cleanupScope(r.Session), Version: r.Session.Version, Started: r.Session.Started.UTC().Format(time.RFC3339Nano), Upper: upper.Format(time.RFC3339Nano), Hard: r.Session.HardDeadline.UTC().Format(time.RFC3339Nano), Count: strconv.FormatInt(count, 10), Last: last, Left: strconv.FormatInt(left, 10), LeftHash: leftHash, RightHash: rightHash, Begins: begin.UTC().Format(time.RFC3339Nano), Ends: end.UTC().Format(time.RFC3339Nano)}
	if out.Validate() != nil {
		return rentalmeter.GapContext{}, ErrMeter
	}
	return out, nil
}
func (s *Service) ListGapContexts(ctx context.Context, p identity.Principal, session, after string) (GapContextPage, error) {
	out := GapContextPage{Profile: "P11_RENTAL_GAP_CONTEXT_PAGE_1", Session: session, Items: []rentalmeter.GapContext{}}
	if e := s.configured(); e != nil {
		return out, e
	}
	if !ids.Valid(session) {
		return out, fault.New(fault.Invalid, "Original rental session required")
	}
	cursor := int64(-1)
	if after != "" {
		var e error
		cursor, e = avCounter(after)
		if e != nil {
			return out, fault.New(fault.Invalid, "Original canonical gap boundary cursor required")
		}
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := s.intervalReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		upper, e := gapUpper(r.Session)
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT slot.sequence FROM(SELECT 0::bigint AS sequence UNION ALL SELECT sequence FROM p11.rental_availability_reports WHERE session_id=$1)slot LEFT JOIN p11.rental_availability_reports l ON l.session_id=$1 AND l.sequence=slot.sequence LEFT JOIN p11.availability_intervals li ON li.id=l.interval_id LEFT JOIN p11.rental_availability_reports n ON n.session_id=$1 AND n.sequence=slot.sequence+1 LEFT JOIN p11.availability_intervals ni ON ni.id=n.interval_id WHERE slot.sequence>$2 AND coalesce(li.ends_at,$3)<least(coalesce(ni.begins_at,$4),$4) ORDER BY slot.sequence LIMIT 21`, session, cursor, r.Session.Started, upper)
		if e != nil {
			return e
		}
		positions := []int64{}
		for rows.Next() {
			var n int64
			if e = rows.Scan(&n); e != nil {
				rows.Close()
				return e
			}
			positions = append(positions, n)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		more := len(positions) > 20
		if more {
			positions = positions[:20]
		}
		for _, left := range positions {
			g, e := s.gapContextTx(ctx, tx, r, left)
			if e != nil {
				return e
			}
			out.Items = append(out.Items, g)
		}
		if more {
			v := strconv.FormatInt(positions[len(positions)-1], 10)
			out.Next = &v
		}
		return nil
	})
	return out, e
}
func (s *Service) GetGapVerification(ctx context.Context, p identity.Principal, session, id string) (rentalmeter.GapView, error) {
	var v rentalmeter.GapView
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(session) || !ids.Valid(id) {
		return v, fault.New(fault.Invalid, "Original gap verification required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := s.intervalReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		v, e = s.loadGapTx(ctx, tx, r, id)
		return e
	})
	return v, e
}

type GapVerificationPage struct {
	Items []rentalmeter.GapView `json:"items"`
	Next  *string               `json:"next_cursor"`
}

func (s *Service) ListGapVerifications(ctx context.Context, p identity.Principal, session, cursor string) (GapVerificationPage, error) {
	out := GapVerificationPage{Items: []rentalmeter.GapView{}}
	if e := s.configured(); e != nil {
		return out, e
	}
	if !ids.Valid(session) || cursor != "" && !ids.Valid(cursor) {
		return out, fault.New(fault.Invalid, "Original session and gap cursor required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := s.intervalReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT id FROM p11.rental_gap_verifications WHERE session_id=$1 AND($2='' OR id>$2) ORDER BY id LIMIT 11`, session, cursor)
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
		more := len(names) > 10
		if more {
			names = names[:10]
		}
		for _, id := range names {
			v, e := s.loadGapTx(ctx, tx, r, id)
			if e != nil {
				return e
			}
			out.Items = append(out.Items, v)
		}
		if more {
			v := names[len(names)-1]
			out.Next = &v
		}
		return nil
	})
	return out, e
}
