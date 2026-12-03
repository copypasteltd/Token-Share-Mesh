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
	"p11.local/compute/shared/strictjson"
	"time"
)

const MaximumIntervalCorrections = 4

func intervalPreapprovedTx(ctx context.Context, tx pgx.Tx, digest, begins string) error {
	var approved bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_reviews WHERE source_digest=$1 AND decision='APPROVED' AND created_at<=$2::timestamptz)`, digest, begins).Scan(&approved)
	if e != nil {
		return e
	}
	if !approved {
		return fault.New(fault.Conflict, "Independent meter source must be approved before the original interval begins")
	}
	return nil
}

func meterStored(v rentalmeter.View) (outbox.StoredResult, error) {
	if v.Validate() != nil {
		return outbox.StoredResult{}, fault.New(fault.Unavailable, "Original interval verification receipt invalid")
	}
	raw, e := json.Marshal(v)
	if e != nil || len(raw) > rentalmeter.MaximumViewBytes {
		return outbox.StoredResult{}, fault.New(fault.Unavailable, "Bounded original interval verification receipt required")
	}
	return outbox.StoredResult{Reference: v.ID, HTTPStatus: 200, Body: raw}, nil
}
func meterDecoded(stored outbox.StoredResult, e error) (rentalmeter.View, error) {
	if e != nil {
		return rentalmeter.View{}, e
	}
	v, e := rentalmeter.DecodeView(stored.Body)
	if e != nil {
		return v, fault.New(fault.Unavailable, "Original interval verification receipt requires recovery")
	}
	v.Replayed = stored.Replayed
	return v, nil
}
func meterEventTx(ctx context.Context, tx pgx.Tx, v rentalmeter.View, actor, event string) (string, error) {
	id := ids.New("event")
	raw, _ := json.Marshal(map[string]any{"verification_id": v.ID, "session_id": v.Session, "interval_id": v.Interval, "version": v.Version, "state": v.State, "bundle_sha256": v.BundleHash, "actor_id": actor, "buyer_accepted": false, "budget_released": false})
	_, e := tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_INTERVAL_VERIFICATION',$2,$3,$4,'1.0',$5,'PENDING')`, id, v.ID, v.Version, event, raw)
	return id, e
}
func (s *Service) SubmitIntervalVerification(ctx context.Context, p identity.Principal, session string, b rentalmeter.Bundle, key string) (rentalmeter.View, error) {
	if e := s.configured(); e != nil {
		return rentalmeter.View{}, e
	}
	if !ids.Valid(session) || b.Statement.Scope.Session != session || p.RequireUser("rental:meter:submit") != nil {
		return rentalmeter.View{}, fault.New(fault.Invalid, "Original independent interval verification required")
	}
	source, e := s.intervalSource(b.Statement.SourceHash)
	if e != nil {
		return rentalmeter.View{}, e
	}
	if source.Authority != p.UserID {
		return rentalmeter.View{}, fault.New(fault.Forbidden, "Original independent meter authority required")
	}
	cmd, e := command(p, "submitRentalIntervalVerification", session, key, b)
	if e != nil {
		return rentalmeter.View{}, e
	}
	frozen, decodeErr := rentalmeter.DecodeBundle(cmd.Request)
	if decodeErr != nil {
		return rentalmeter.View{}, fault.New(fault.Invalid, "Original bounded independent bundle required")
	}
	b = frozen
	if len(cmd.Request) > rentalmeter.MaximumBundleBytes {
		return rentalmeter.View{}, fault.New(fault.Invalid, "Bounded independent record bundle required")
	}
	var record sessionRecord
	var candidate CandidateView
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, cmd, func(tx pgx.Tx) error {
		var e error
		record, e = s.intervalActorTx(ctx, tx, p, session, "rental:meter:submit", "METER_AUTHORITY")
		if e != nil {
			return e
		}
		candidate, e = s.loadAvailabilityTx(ctx, tx, record, b.Statement.Interval)
		if e != nil {
			return e
		}
		if b.Verify(source, candidate.Report) != nil {
			return fault.New(fault.Forbidden, "Original independent record and signed candidate must bind")
		}
		// Even receipt replays must recheck the
		// current original actor and signed archive. A retired source never revives.
		if e = s.intervalSourceTx(ctx, tx, source, b.Statement.Scope); e != nil {
			return e
		}
		return intervalPreapprovedTx(ctx, tx, source.Digest(), candidate.Report.Begins)
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		var exists bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_interval_verifications WHERE id=$1 OR(source_digest=$2 AND independent_record_ref=$3))`, b.Statement.ID, source.Digest(), b.Statement.Record).Scan(&exists); e != nil {
			return outbox.StoredResult{}, e
		}
		if exists {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original independent verification cannot change its key or identity")
		}
		var revision int
		var latestState string
		e := tx.QueryRow(ctx, `SELECT v.candidate_revision,coalesce((SELECT a.decision FROM p11.rental_interval_verification_actions a WHERE a.verification_id=v.id ORDER BY a.version DESC LIMIT 1),'PENDING') FROM p11.rental_interval_verifications v WHERE interval_id=$1 ORDER BY candidate_revision DESC LIMIT 1`, candidate.Report.ID).Scan(&revision, &latestState)
		if e != nil && e != pgx.ErrNoRows {
			return outbox.StoredResult{}, e
		}
		if revision >= MaximumIntervalCorrections || revision > 0 && latestState != "REJECTED" && latestState != "REVOKED" {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original interval correction requires prior rejection/revocation and bounded history")
		}
		var now time.Time
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return outbox.StoredResult{}, e
		}
		now = now.Round(0).UTC()
		at, _ := time.Parse(time.RFC3339Nano, b.Statement.Recorded)
		end, _ := time.Parse(time.RFC3339Nano, candidate.Report.Ends)
		if at.After(now) || now.Sub(end) > 24*time.Hour {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Independent interval record exceeds original review window")
		}
		if e = availabilityBoundsTx(ctx, tx, record.Session, candidate.Report); e != nil {
			return outbox.StoredResult{}, e
		}
		v := rentalmeter.View{Profile: rentalmeter.ViewProfile, ID: b.Statement.ID, Session: session, Interval: candidate.Report.ID, Version: 1, State: "PENDING", BundleHash: outbox.Digest(cmd.Request), Bundle: b, Candidate: candidate.Report, Source: source, SourceCurrent: true, SubmittedBy: p.UserID, Updated: now}
		safe, e := meterStored(v)
		if e != nil {
			return safe, e
		}
		event, e := meterEventTx(ctx, tx, v, p.UserID, "RentalIntervalVerificationSubmitted")
		if e != nil {
			return safe, e
		}
		measurementRaw, _ := json.Marshal(b.Measurement)
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_interval_verifications(id,session_id,interval_id,candidate_revision,source_digest,bundle_raw,bundle_digest,independent_record_ref,independent_record_digest,submitted_by,safe_response,event_id,submitted_at,key_digest,request_digest,measurement_raw) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, v.ID, session, v.Interval, revision+1, source.Digest(), cmd.Request, v.BundleHash, b.Statement.Record, b.Statement.RecordHash, p.UserID, safe.Body, event, now, outbox.Digest([]byte(key)), outbox.Digest(cmd.Request), measurementRaw)
		return safe, e
	})
	v, e := meterDecoded(stored, e)
	if e == nil && (v.ID != b.Statement.ID || v.BundleHash != outbox.Digest(cmd.Request) || v.Session != session) {
		return rentalmeter.View{}, fault.New(fault.Unavailable, "Original interval submission receipt mismatch")
	}
	return v, e
}

// Read-after-lock avoids a joined stale action snapshot after a reviewer wait.
func (s *Service) loadIntervalTx(ctx context.Context, tx pgx.Tx, record sessionRecord, id string) (rentalmeter.View, error) {
	var locked string
	e := tx.QueryRow(ctx, `SELECT id FROM p11.rental_interval_verifications WHERE id=$1 AND session_id=$2 FOR UPDATE`, id, record.Session.ID).Scan(&locked)
	if e == pgx.ErrNoRows {
		return rentalmeter.View{}, fault.New(fault.NotFound, "Original interval verification not found")
	}
	if e != nil {
		return rentalmeter.View{}, e
	}
	var safe, bundleRaw, sourceRaw []byte
	var interval string
	var version int64
	var state, reviewer string
	var updated time.Time
	e = tx.QueryRow(ctx, `SELECT coalesce(a.safe_response,v.safe_response),v.bundle_raw,s.source_raw,v.interval_id,coalesce(a.version,1),coalesce(a.decision,'PENDING'),coalesce((SELECT actor_id FROM p11.rental_interval_verification_actions first_action WHERE first_action.verification_id=v.id AND first_action.version=2),''),coalesce(a.created_at,v.submitted_at) FROM p11.rental_interval_verifications v JOIN p11.rental_interval_meter_sources s ON s.source_digest=v.source_digest LEFT JOIN LATERAL(SELECT * FROM p11.rental_interval_verification_actions x WHERE x.verification_id=v.id ORDER BY version DESC LIMIT 1)a ON true WHERE v.id=$1`, id).Scan(&safe, &bundleRaw, &sourceRaw, &interval, &version, &state, &reviewer, &updated)
	if e != nil {
		return rentalmeter.View{}, e
	}
	v, e := rentalmeter.DecodeView(safe)
	var source rentalmeter.Source
	b, be := rentalmeter.DecodeBundle(bundleRaw)
	canonical, _ := json.Marshal(b)
	if e != nil || strictjson.Decode(sourceRaw, &source, 4096) != nil || source.Validate() != nil || be != nil || !bytes.Equal(canonical, bundleRaw) || v.ID != id || v.Session != record.Session.ID || v.Interval != interval || v.BundleHash != outbox.Digest(bundleRaw) || v.Source != source || v.State != state || v.Version != version || v.ReviewedBy != reviewer || !v.Updated.Equal(updated) {
		return rentalmeter.View{}, fault.New(fault.Unavailable, "Original interval archive and action require recovery")
	}
	original, _ := json.Marshal(v.Bundle)
	if !bytes.Equal(original, bundleRaw) {
		return rentalmeter.View{}, fault.New(fault.Unavailable, "Original independent record bytes differ")
	}
	candidate, e := s.loadAvailabilityTx(ctx, tx, record, interval)
	if e != nil {
		return rentalmeter.View{}, e
	}
	if candidate.Report != v.Candidate || v.Bundle.Verify(source, candidate.Report) != nil {
		return rentalmeter.View{}, fault.New(fault.Unavailable, "Original candidate and independent verification differ")
	}
	v.SourceCurrent, e = s.intervalSourceCurrentTx(ctx, tx, source, record.Session.ID)
	return v, e
}

type IntervalReviewWrite struct {
	Expected        int64  `json:"expected_version"`
	BundleHash      string `json:"bundle_sha256"`
	Decision        string `json:"decision"`
	Reason          string `json:"reason_code"`
	RecordsReviewed bool   `json:"records_reviewed"`
}

func (in IntervalReviewWrite) valid(revoke bool) bool {
	if !isSHA(in.BundleHash) {
		return false
	}
	if revoke {
		return in.Expected == 2 && in.Decision == "REVOKED" && !in.RecordsReviewed && (in.Reason == "INDEPENDENT_RECORD_WITHDRAWN" || in.Reason == "MEASUREMENT_INTEGRITY_UNRESOLVED")
	}
	return in.Expected == 1 && (in.Decision == "APPROVED" && in.RecordsReviewed && in.Reason == "INDEPENDENT_INTERVAL_RECORDS_REVIEWED" || in.Decision == "REJECTED" && !in.RecordsReviewed && (in.Reason == "INSUFFICIENT_INDEPENDENT_RECORDS" || in.Reason == "ORIGINAL_SCOPE_MISMATCH" || in.Reason == "SOURCE_UNAVAILABLE"))
}
func (s *Service) ReviewIntervalVerification(ctx context.Context, p identity.Principal, id string, in IntervalReviewWrite, key string, revoke bool) (rentalmeter.View, error) {
	if e := s.configured(); e != nil {
		return rentalmeter.View{}, e
	}
	if !ids.Valid(id) || !in.valid(revoke) {
		return rentalmeter.View{}, fault.New(fault.Invalid, "Explicit original independent interval decision required")
	}
	operation := "reviewRentalIntervalVerification"
	if revoke {
		operation = "revokeRentalIntervalVerification"
	}
	cmd, e := command(p, operation, id, key, in)
	if e != nil {
		return rentalmeter.View{}, e
	}
	var record sessionRecord
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, cmd, func(tx pgx.Tx) error {
		if e := identity.RequireRoleTx(ctx, tx, p, "rental:meter:review", "METER_REVIEWER", true); e != nil {
			return e
		}
		var session string
		e := tx.QueryRow(ctx, `SELECT session_id FROM p11.rental_interval_verifications WHERE id=$1`, id).Scan(&session)
		if e == pgx.ErrNoRows {
			return fault.New(fault.NotFound, "Original interval verification not found")
		}
		if e != nil {
			return e
		}
		record, e = s.intervalActorTx(ctx, tx, p, session, "rental:meter:review", "METER_REVIEWER")
		if e != nil {
			return e
		}
		v, e := s.loadIntervalTx(ctx, tx, record, id)
		if e != nil {
			return e
		}
		if p.UserID == v.Source.Authority || !revoke && p.UserID != v.Source.Reviewer {
			return fault.New(fault.Forbidden, "Original independent interval reviewer required")
		}
		if in.Decision == "APPROVED" {
			var now time.Time
			if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
				return e
			}
			end, _ := time.Parse(time.RFC3339Nano, v.Candidate.Ends)
			if now.Sub(end) > 24*time.Hour {
				return fault.New(fault.Conflict, "Original independent approval window elapsed")
			}
			if v.State == "REVOKED" || v.State == "REJECTED" {
				return fault.New(fault.Conflict, "Original verification approval withdrawn")
			}
			if e = s.intervalSourceTx(ctx, tx, v.Source, v.Bundle.Statement.Scope); e != nil {
				return e
			}
			return intervalPreapprovedTx(ctx, tx, v.Source.Digest(), v.Candidate.Begins)
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		v, e := s.loadIntervalTx(ctx, tx, record, id)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if v.BundleHash != in.BundleHash || v.Version != in.Expected || !revoke && v.State != "PENDING" || revoke && v.State != "APPROVED" && v.State != "REJECTED" {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Current original interval decision version required")
		}
		var now time.Time
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return outbox.StoredResult{}, e
		}
		now = now.Round(0).UTC()
		if in.Decision == "APPROVED" {
			end, _ := time.Parse(time.RFC3339Nano, v.Candidate.Ends)
			if now.Sub(end) > 24*time.Hour {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Original independent review window elapsed")
			}
			if e = availabilityBoundsTx(ctx, tx, record.Session, v.Candidate); e != nil {
				return outbox.StoredResult{}, e
			}
		}
		v.Version++
		v.State = in.Decision
		v.Updated = now
		if !revoke {
			v.ReviewedBy = p.UserID
		}
		safe, e := meterStored(v)
		if e != nil {
			return safe, e
		}
		event, e := meterEventTx(ctx, tx, v, p.UserID, "RentalIntervalVerification"+in.Decision)
		if e != nil {
			return safe, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_interval_verification_actions(id,verification_id,version,actor_id,decision,reason_code,records_reviewed,bundle_digest,key_digest,request_digest,safe_response,event_id,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, ids.New("ivaction"), id, v.Version, p.UserID, in.Decision, in.Reason, in.RecordsReviewed, v.BundleHash, outbox.Digest([]byte(key)), outbox.Digest(cmd.Request), safe.Body, event, now)
		return safe, e
	})
	v, e := meterDecoded(stored, e)
	if e == nil && (v.ID != id || v.BundleHash != in.BundleHash || v.Version != in.Expected+1 || v.State != in.Decision) {
		return rentalmeter.View{}, fault.New(fault.Unavailable, "Original interval review receipt mismatch")
	}
	return v, e
}
