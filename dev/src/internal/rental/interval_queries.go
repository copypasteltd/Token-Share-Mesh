package rental

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

type IntervalVerificationPage struct {
	Items []rentalmeter.View `json:"items"`
	Next  *string            `json:"next_cursor"`
}

func (s *Service) GetIntervalVerification(ctx context.Context, p identity.Principal, session, id string) (rentalmeter.View, error) {
	var v rentalmeter.View
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(session) || !ids.Valid(id) {
		return v, fault.New(fault.Invalid, "Original interval verification required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := s.intervalReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		v, e = s.loadIntervalTx(ctx, tx, r, id)
		return e
	})
	return v, e
}
func (s *Service) ListIntervalVerifications(ctx context.Context, p identity.Principal, session, cursor string) (IntervalVerificationPage, error) {
	v := IntervalVerificationPage{Items: []rentalmeter.View{}}
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(session) || cursor != "" && !ids.Valid(cursor) {
		return v, fault.New(fault.Invalid, "Original session and verification cursor required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := s.intervalReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT id FROM p11.rental_interval_verifications WHERE session_id=$1 AND ($2='' OR id>$2) ORDER BY id LIMIT 21`, session, cursor)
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
			item, e := s.loadIntervalTx(ctx, tx, r, id)
			if e != nil {
				return e
			}
			raw, _ := json.Marshal(item)
			if size+len(raw) > 131072 {
				more = true
				break
			}
			v.Items = append(v.Items, item)
			size += len(raw)
		}
		if more && len(v.Items) > 0 {
			next := v.Items[len(v.Items)-1].ID
			v.Next = &next
		}
		return nil
	})
	return v, e
}

type IntervalMeterSourceItem struct {
	Source      rentalmeter.Source         `json:"source"`
	Digest      string                     `json:"source_sha256"`
	Application *IntervalSourceApplication `json:"application,omitempty"`
	Current     bool                       `json:"current"`
}
type IntervalMeterSourcePage struct {
	Session string                    `json:"session_id"`
	Items   []IntervalMeterSourceItem `json:"items"`
}

func (s *Service) GetIntervalSourceApplication(ctx context.Context, p identity.Principal, session, digest string) (IntervalSourceApplication, error) {
	var v IntervalSourceApplication
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(session) || !isSHA(digest) {
		return v, fault.New(fault.Invalid, "Original source application required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := s.intervalReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		v, e = s.loadIntervalSourceApplicationTx(ctx, tx, digest, false)
		if e != nil {
			return e
		}
		if v.Source.Resource != r.Session.Contract.Resource || v.Source.EnvironmentHash != r.Session.Contract.EnvironmentHash {
			return fault.New(fault.NotFound, "Original resource source not found")
		}
		v.SourceCurrent, e = s.intervalSourceCurrentTx(ctx, tx, v.Source, session)
		return e
	})
	return v, e
}
func (s *Service) ListIntervalSources(ctx context.Context, p identity.Principal, session string) (IntervalMeterSourcePage, error) {
	v := IntervalMeterSourcePage{Session: session, Items: []IntervalMeterSourceItem{}}
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(session) {
		return v, fault.New(fault.Invalid, "Original session required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := s.intervalReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		sources := map[string]rentalmeter.Source{}
		for digest, source := range s.meterSources {
			if source.Resource == r.Session.Contract.Resource && source.EnvironmentHash == r.Session.Contract.EnvironmentHash {
				sources[digest] = source
			}
		}
		rows, e := tx.Query(ctx, `SELECT source_raw FROM p11.rental_interval_meter_sources WHERE resource_id=$1 ORDER BY source_digest LIMIT 65`, r.Session.Contract.Resource)
		if e != nil {
			return e
		}
		count := 0
		for rows.Next() {
			var raw []byte
			if e = rows.Scan(&raw); e != nil {
				rows.Close()
				return e
			}
			var source rentalmeter.Source
			if strictjson.Decode(raw, &source, 4096) != nil || source.Validate() != nil {
				rows.Close()
				return fault.New(fault.Unavailable, "Original source archive invalid")
			}
			count++
			if source.EnvironmentHash == r.Session.Contract.EnvironmentHash {
				sources[source.Digest()] = source
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if count > 64 {
			return fault.New(fault.Unavailable, "Source archive exceeds bounded history")
		}
		names := make([]string, 0, len(sources))
		for name := range sources {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, digest := range names {
			source := sources[digest]
			item := IntervalMeterSourceItem{Source: source, Digest: digest}
			var exists bool
			if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_interval_meter_sources WHERE source_digest=$1)`, digest).Scan(&exists); e != nil {
				return e
			}
			if exists {
				application, e := s.loadIntervalSourceApplicationTx(ctx, tx, digest, false)
				if e != nil {
					return e
				}
				item.Application = &application
				item.Current, e = s.intervalSourceCurrentTx(ctx, tx, source, session)
				if e != nil {
					return e
				}
				item.Application.SourceCurrent = item.Current
			}
			v.Items = append(v.Items, item)
		}
		return nil
	})
	return v, e
}

type IntervalSourceRevokeWrite struct {
	Reason string `json:"reason_code"`
}
type IntervalSourceRevocation struct {
	ID       string    `json:"revocation_id"`
	Digest   string    `json:"source_sha256"`
	Revoked  bool      `json:"revoked"`
	Created  time.Time `json:"created_at"`
	Replayed bool      `json:"-"`
}

func (s *Service) RevokeIntervalSource(ctx context.Context, p identity.Principal, digest string, in IntervalSourceRevokeWrite, key string) (IntervalSourceRevocation, error) {
	var v IntervalSourceRevocation
	if e := s.configured(); e != nil {
		return v, e
	}
	if !isSHA(digest) || (in.Reason != "SOURCE_KEY_COMPROMISED" && in.Reason != "MEASUREMENT_QUALIFICATION_WITHDRAWN") {
		return v, fault.New(fault.Invalid, "Explicit original source withdrawal required")
	}
	cmd, e := command(p, "revokeRentalIntervalMeterSource", digest, key, in)
	if e != nil {
		return v, e
	}
	result, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, cmd, func(tx pgx.Tx) error {
		if e := identity.RequireRoleTx(ctx, tx, p, "rental:meter:review", "METER_REVIEWER", true); e != nil {
			return e
		}
		var session string
		e := tx.QueryRow(ctx, `SELECT application_session_id FROM p11.rental_interval_meter_sources WHERE source_digest=$1`, digest).Scan(&session)
		if e == pgx.ErrNoRows {
			return fault.New(fault.NotFound, "Original meter source not found")
		}
		if e != nil {
			return e
		}
		if _, e = s.intervalActorTx(ctx, tx, p, session, "rental:meter:review", "METER_REVIEWER"); e != nil {
			return e
		}
		application, e := s.loadIntervalSourceApplicationTx(ctx, tx, digest, true)
		if e != nil {
			return e
		}
		if p.UserID == application.Source.Authority {
			return fault.New(fault.Forbidden, "Independent source withdrawal reviewer required")
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		var exists bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_revocations WHERE source_digest=$1)`, digest).Scan(&exists); e != nil {
			return outbox.StoredResult{}, e
		}
		if exists {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Source already withdrawn; recover original revocation")
		}
		var now time.Time
		if e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return outbox.StoredResult{}, e
		}
		now = now.Round(0).UTC()
		v = IntervalSourceRevocation{ID: ids.New("imrevocation"), Digest: digest, Revoked: true, Created: now}
		raw, _ := json.Marshal(v)
		event := ids.New("event")
		payload, _ := json.Marshal(map[string]any{"revocation_id": v.ID, "source_sha256": digest, "revoked": true})
		if _, e := tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_INTERVAL_SOURCE_REVOCATION',$2,1,'RentalIntervalSourceRevoked','1.0',$3,'PENDING')`, event, v.ID, payload); e != nil {
			return outbox.StoredResult{}, e
		}
		_, e := tx.Exec(ctx, `INSERT INTO p11.rental_interval_meter_source_revocations(id,source_digest,actor_id,reason_code,key_digest,request_digest,safe_response,event_id,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, v.ID, digest, p.UserID, in.Reason, outbox.Digest([]byte(key)), outbox.Digest(cmd.Request), raw, event, now)
		return outbox.StoredResult{Reference: v.ID, Body: raw, HTTPStatus: 200}, e
	})
	if e != nil {
		return v, e
	}
	if strictjson.Decode(result.Body, &v, 4096) != nil || !ids.Valid(v.ID) || v.Digest != digest || !v.Revoked || v.Created.IsZero() {
		return IntervalSourceRevocation{}, fault.New(fault.Unavailable, "Original source withdrawal receipt differs")
	}
	v.Replayed = result.Replayed
	return v, nil
}

// VerifiedIntervalPage is only a bounded, current read of measured subintervals.
// Nanoseconds remain unrounded across pages. Clients must not sum independently
// floored milliseconds or turn this page into an accepted bill or funds fact.
type VerifiedIntervalItem struct {
	Sequence     string            `json:"sequence"`
	Interval     string            `json:"interval_id"`
	Begins       string            `json:"starts_at"`
	Ends         string            `json:"ends_at"`
	State        string            `json:"verification_state"`
	Verification *rentalmeter.View `json:"verification,omitempty"`
	AvailableNS  int64             `json:"available_ns"`
	FaultNS      int64             `json:"fault_ns"`
	UnknownNS    int64             `json:"unknown_ns"`
}
type VerifiedIntervalPage struct {
	Profile        string                 `json:"profile_id"`
	Session        string                 `json:"session_id"`
	Generation     string                 `json:"resource_lock_generation"`
	Through        string                 `json:"through_sequence"`
	Next           *string                `json:"next_sequence"`
	Items          []VerifiedIntervalItem `json:"items"`
	AvailableNS    int64                  `json:"page_available_ns"`
	FaultNS        int64                  `json:"page_fault_ns"`
	UnknownNS      int64                  `json:"page_unknown_ns"`
	Observed       time.Time              `json:"observed_at"`
	PageOnly       bool                   `json:"page_only"`
	BuyerAccepted  bool                   `json:"buyer_accepted"`
	BudgetReleased bool                   `json:"budget_released"`
}

// Re-evaluate all included sources at ONE final database snapshot/time. Earlier
// per-item projections may expire while another original source lock is awaited.
func (s *Service) refreshVerifiedIntervalPageTx(ctx context.Context, tx pgx.Tx, page *VerifiedIntervalPage) error {
	names := []string{}
	for _, item := range page.Items {
		if v := item.Verification; v != nil && v.State == "APPROVED" {
			if configured, ok := s.meterSources[v.Source.Digest()]; ok && configured == v.Source {
				names = append(names, v.ID)
			}
		}
	}
	var current []string
	if e := tx.QueryRow(ctx, `WITH stamp AS MATERIALIZED(SELECT clock_timestamp() AS at_time) SELECT stamp.at_time,ARRAY(SELECT v.id::text FROM p11.rental_interval_verifications v WHERE v.id::text=ANY($1::text[]) AND p11.rental_interval_verification_current(v.id,stamp.at_time)) FROM stamp`, names).Scan(&page.Observed, &current); e != nil {
		return e
	}
	page.Observed = page.Observed.Round(0).UTC()
	valid := map[string]bool{}
	for _, id := range current {
		valid[id] = true
	}
	page.AvailableNS = 0
	page.FaultNS = 0
	page.UnknownNS = 0
	for i := range page.Items {
		item := &page.Items[i]
		if v := item.Verification; v != nil && v.State == "APPROVED" && !valid[v.ID] {
			begin, _ := rentalaccess.ReadyTimestamp(item.Begins)
			end, _ := rentalaccess.ReadyTimestamp(item.Ends)
			item.AvailableNS = 0
			item.FaultNS = 0
			item.UnknownNS = end.Sub(begin).Nanoseconds()
			item.State = "APPROVED_NOT_CURRENT"
			v.SourceCurrent = false
		}
		page.AvailableNS += item.AvailableNS
		page.FaultNS += item.FaultNS
		page.UnknownNS += item.UnknownNS
	}
	return nil
}
func (s *Service) GetVerifiedAvailability(ctx context.Context, p identity.Principal, session, after, through string) (VerifiedIntervalPage, error) {
	out := VerifiedIntervalPage{Profile: "P11_RENTAL_CURRENT_VERIFIED_INTERVAL_PAGE_1", Session: session, Items: []VerifiedIntervalItem{}, PageOnly: true}
	if e := s.configured(); e != nil {
		return out, e
	}
	cursor := int64(0)
	upper := int64(0)
	var e error
	if after != "" {
		cursor, e = av.Counter(after, false)
	}
	if e != nil || cursor > MaximumAvailabilityCandidates || !ids.Valid(session) {
		return out, fault.New(fault.Invalid, "Original sequence cursor required")
	}
	if through != "" {
		upper, e = av.Counter(through, true)
		if e != nil || upper > MaximumAvailabilityCandidates || upper < cursor {
			return out, fault.New(fault.Invalid, "Original numeric upper sequence required")
		}
	}
	e = s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		record, e := s.intervalReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		var high int64
		if e = tx.QueryRow(ctx, `SELECT coalesce(max(sequence),0) FROM p11.rental_availability_reports WHERE session_id=$1`, session).Scan(&high); e != nil {
			return e
		}
		if through == "" {
			upper = high
		} else if upper > high {
			return fault.New(fault.Invalid, "Upper sequence exceeds original archive")
		}
		if cursor > upper {
			return fault.New(fault.Invalid, "Cursor exceeds original upper sequence")
		}
		out.Through = strconv.FormatInt(upper, 10)
		out.Generation = record.Session.Generation
		rows, e := tx.Query(ctx, `SELECT interval_id FROM p11.rental_availability_reports WHERE session_id=$1 AND sequence>$2 AND sequence<=$3 ORDER BY sequence LIMIT 21`, session, cursor, upper)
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
			candidate, e := s.loadAvailabilityTx(ctx, tx, record, id)
			if e != nil {
				return e
			}
			r := candidate.Report
			begin, _ := rentalaccess.ReadyTimestamp(r.Begins)
			end, _ := rentalaccess.ReadyTimestamp(r.Ends)
			item := VerifiedIntervalItem{Sequence: r.Sequence, Interval: id, Begins: r.Begins, Ends: r.Ends, State: "UNVERIFIED", UnknownNS: end.Sub(begin).Nanoseconds()}
			var verification string
			e = tx.QueryRow(ctx, `SELECT id FROM p11.rental_interval_verifications WHERE interval_id=$1 ORDER BY candidate_revision DESC LIMIT 1`, id).Scan(&verification)
			if e == nil {
				v, e := s.loadIntervalTx(ctx, tx, record, verification)
				if e != nil {
					return e
				}
				item.Verification = &v
				item.State = v.State
				eligible := v.State == "APPROVED" && v.SourceCurrent
				if eligible {
					boundErr := availabilityBoundsTx(ctx, tx, record.Session, r)
					if boundErr != nil {
						var f *fault.Error
						if errors.As(boundErr, &f) && f.Code == fault.Conflict {
							eligible = false
						} else {
							return boundErr
						}
					}
				}
				if eligible {
					item.UnknownNS = 0
					for _, segment := range v.Bundle.Statement.Segments {
						a, _ := rentalaccess.ReadyTimestamp(segment.Begins)
						b, _ := rentalaccess.ReadyTimestamp(segment.Ends)
						duration := b.Sub(a).Nanoseconds()
						switch segment.State {
						case "AVAILABLE":
							item.AvailableNS += duration
						case "FAULT":
							item.FaultNS += duration
						default:
							item.UnknownNS += duration
						}
					}
				} else if v.State == "APPROVED" {
					item.State = "APPROVED_NOT_CURRENT"
				}
			} else if e != pgx.ErrNoRows {
				return e
			}
			raw, _ := json.Marshal(item)
			if size+len(raw) > 131072 {
				more = true
				break
			}
			size += len(raw)
			out.Items = append(out.Items, item)
			out.AvailableNS += item.AvailableNS
			out.FaultNS += item.FaultNS
			out.UnknownNS += item.UnknownNS
		}
		if more && len(out.Items) > 0 {
			next := out.Items[len(out.Items)-1].Sequence
			out.Next = &next
		}
		return s.refreshVerifiedIntervalPageTx(ctx, tx, &out)
	})
	return out, e
}
