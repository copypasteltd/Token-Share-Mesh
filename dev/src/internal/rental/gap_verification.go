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

func gapStored(v rentalmeter.GapView) (outbox.StoredResult, error) {
	if v.Validate() != nil {
		return outbox.StoredResult{}, ErrMeter
	}
	raw, e := json.Marshal(v)
	if e != nil || len(raw) > rentalmeter.MaximumViewBytes {
		return outbox.StoredResult{}, ErrMeter
	}
	return outbox.StoredResult{Reference: v.ID, Body: raw, HTTPStatus: 200}, nil
}
func gapDecoded(stored outbox.StoredResult, e error) (rentalmeter.GapView, error) {
	if e != nil {
		return rentalmeter.GapView{}, e
	}
	v, e := rentalmeter.DecodeGapView(stored.Body)
	if e != nil {
		return v, fault.New(fault.Unavailable, "Original independent gap receipt requires recovery")
	}
	v.Replayed = stored.Replayed
	return v, nil
}
func gapEventTx(ctx context.Context, tx pgx.Tx, v rentalmeter.GapView, actor, event string) (string, error) {
	id := ids.New("event")
	raw, _ := json.Marshal(map[string]any{"verification_id": v.ID, "session_id": v.Session, "version": v.Version, "state": v.State, "gap_context_sha256": v.Bundle.Statement.Context.Digest(), "bundle_sha256": v.BundleHash, "actor_id": actor, "buyer_accepted": false, "budget_released": false})
	_, e := tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_GAP_VERIFICATION',$2,$3,$4,'1.0',$5,'PENDING')`, id, v.ID, v.Version, event, raw)
	return id, e
}
func (s *Service) SubmitGapVerification(ctx context.Context, p identity.Principal, session string, b rentalmeter.GapBundle, key string) (rentalmeter.GapView, error) {
	if e := s.configured(); e != nil {
		return rentalmeter.GapView{}, e
	}
	if !ids.Valid(session) || b.Statement.Context.Scope.Session != session {
		return rentalmeter.GapView{}, fault.New(fault.Invalid, "Original independent gap bundle required")
	}
	source, e := s.intervalSource(b.Statement.SourceHash)
	if e != nil {
		return rentalmeter.GapView{}, e
	}
	if source.Authority != p.UserID {
		return rentalmeter.GapView{}, fault.New(fault.Forbidden, "Original gap authority required")
	}
	cmd, e := command(p, "submitRentalGapVerification", session, key, b)
	if e != nil {
		return rentalmeter.GapView{}, e
	}
	b, e = rentalmeter.DecodeGapBundle(cmd.Request)
	if e != nil || b.Verify(source) != nil {
		return rentalmeter.GapView{}, fault.New(fault.Invalid, "Bounded original signed gap record required")
	}
	var record sessionRecord
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, cmd, func(tx pgx.Tx) error {
		var e error
		record, e = s.intervalActorTx(ctx, tx, p, session, "rental:meter:submit", "METER_AUTHORITY")
		if e != nil {
			return e
		}
		if b.Verify(source) != nil {
			return fault.New(fault.Forbidden, "Original independently signed gap record required")
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		if e := s.intervalSourceTx(ctx, tx, source, b.Statement.Context.Scope); e != nil {
			return outbox.StoredResult{}, e
		}
		if e := s.gapPreparedSourceTx(ctx, tx, record, source); e != nil {
			return outbox.StoredResult{}, e
		}
		if e := intervalPreapprovedTx(ctx, tx, source.Digest(), b.Statement.Context.Begins); e != nil {
			return outbox.StoredResult{}, e
		}
		left, e := avCounter(b.Statement.Context.Left)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		actual, e := s.gapContextTx(ctx, tx, record, left)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if actual != b.Statement.Context {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original stopped gap changed; independently review its current context")
		}
		var total int
		var exists, accepted bool
		e = tx.QueryRow(ctx, `SELECT count(*),EXISTS(SELECT 1 FROM p11.rental_gap_verifications WHERE id=$2 OR(source_digest=$3 AND independent_record_ref=$4)),EXISTS(SELECT 1 FROM p11.accepted_rental_settlements WHERE session_id=$1) FROM p11.rental_gap_verifications WHERE session_id=$1`, session, b.Statement.ID, source.Digest(), b.Statement.Record).Scan(&total, &exists, &accepted)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if total >= rentalmeter.MaximumGapHistory || exists || accepted {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original gap identity/history capacity or accepted session prevents another submission")
		}
		var revision int64
		var state string
		e = tx.QueryRow(ctx, `SELECT v.gap_revision,coalesce((SELECT decision FROM p11.rental_gap_verification_actions a WHERE a.verification_id=v.id ORDER BY version DESC LIMIT 1),'PENDING') FROM p11.rental_gap_verifications v WHERE v.gap_digest=$1 ORDER BY gap_revision DESC LIMIT 1`, actual.Digest()).Scan(&revision, &state)
		if e != nil && e != pgx.ErrNoRows {
			return outbox.StoredResult{}, e
		}
		if revision >= 4 || revision > 0 && state != "REJECTED" && state != "REVOKED" {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original gap correction requires a prior rejected or revoked record")
		}
		var now time.Time
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return outbox.StoredResult{}, e
		}
		now = now.Round(0).UTC()
		end, _ := time.Parse(time.RFC3339Nano, actual.Ends)
		at, _ := time.Parse(time.RFC3339Nano, b.Statement.Recorded)
		if at.After(now) || now.Sub(end) > 24*time.Hour {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original independent gap review window elapsed")
		}
		v := rentalmeter.GapView{Profile: rentalmeter.GapViewProfile, ID: b.Statement.ID, Session: session, Revision: revision + 1, Version: 1, State: "PENDING", BundleHash: outbox.Digest(cmd.Request), Bundle: b, Source: source, SourceCurrent: true, ContextCurrent: true, SubmittedBy: p.UserID, Updated: now}
		safe, e := gapStored(v)
		if e != nil {
			return safe, e
		}
		event, e := gapEventTx(ctx, tx, v, p.UserID, "RentalGapVerificationSubmitted")
		if e != nil {
			return safe, e
		}
		contextRaw, _ := json.Marshal(actual)
		recordRaw, _ := json.Marshal(b.Record)
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_gap_verifications(id,session_id,gap_digest,gap_revision,source_digest,context_raw,bundle_raw,bundle_digest,record_raw,independent_record_ref,independent_record_digest,submitted_by,safe_response,event_id,submitted_at,key_digest,request_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`, v.ID, session, actual.Digest(), revision+1, source.Digest(), contextRaw, cmd.Request, v.BundleHash, recordRaw, b.Statement.Record, b.Statement.RecordHash, p.UserID, safe.Body, event, now, outbox.Digest([]byte(key)), outbox.Digest(cmd.Request))
		return safe, e
	})
	v, e := gapDecoded(stored, e)
	if e == nil && (v.ID != b.Statement.ID || v.Session != session || v.BundleHash != outbox.Digest(cmd.Request)) {
		return rentalmeter.GapView{}, ErrMeter
	}
	return v, e
}
func (s *Service) loadGapTx(ctx context.Context, tx pgx.Tx, r sessionRecord, id string) (rentalmeter.GapView, error) {
	var locked string
	e := tx.QueryRow(ctx, `SELECT id FROM p11.rental_gap_verifications WHERE id=$1 AND session_id=$2 FOR UPDATE`, id, r.Session.ID).Scan(&locked)
	if e == pgx.ErrNoRows {
		return rentalmeter.GapView{}, fault.New(fault.NotFound, "Original gap verification not found")
	}
	if e != nil {
		return rentalmeter.GapView{}, e
	}
	var safe, bundleRaw, sourceRaw, contextRaw, recordRaw []byte
	var version, revision int64
	var state, reviewer, bundleHash, recordHash, contextHash string
	var updated time.Time
	e = tx.QueryRow(ctx, `SELECT coalesce(a.safe_response,v.safe_response),v.bundle_raw,src.source_raw,v.context_raw,v.record_raw,coalesce(a.version,1),v.gap_revision,coalesce(a.decision,'PENDING'),coalesce(first_review.actor_id,''),coalesce(a.created_at,v.submitted_at),v.bundle_digest,v.independent_record_digest,v.gap_digest FROM p11.rental_gap_verifications v JOIN p11.rental_interval_meter_sources src ON src.source_digest=v.source_digest LEFT JOIN LATERAL(SELECT * FROM p11.rental_gap_verification_actions action WHERE action.verification_id=v.id ORDER BY version DESC LIMIT 1)a ON true LEFT JOIN p11.rental_gap_verification_actions first_review ON first_review.verification_id=v.id AND first_review.version=2 WHERE v.id=$1`, id).Scan(&safe, &bundleRaw, &sourceRaw, &contextRaw, &recordRaw, &version, &revision, &state, &reviewer, &updated, &bundleHash, &recordHash, &contextHash)
	if e != nil {
		return rentalmeter.GapView{}, e
	}
	v, e := rentalmeter.DecodeGapView(safe)
	b, be := rentalmeter.DecodeGapBundle(bundleRaw)
	var source rentalmeter.Source
	if e != nil || be != nil || strictjson.Decode(sourceRaw, &source, 4096) != nil || source.Validate() != nil {
		return rentalmeter.GapView{}, ErrMeter
	}
	canonical, _ := json.Marshal(b)
	ctxRaw, _ := json.Marshal(b.Statement.Context)
	recRaw, _ := json.Marshal(b.Record)
	srcRaw, _ := json.Marshal(source)
	viewBundle, _ := json.Marshal(v.Bundle)
	if !bytes.Equal(canonical, bundleRaw) || !bytes.Equal(viewBundle, bundleRaw) || !bytes.Equal(srcRaw, sourceRaw) || !bytes.Equal(ctxRaw, contextRaw) || !bytes.Equal(recRaw, recordRaw) || outbox.Digest(bundleRaw) != bundleHash || outbox.Digest(recordRaw) != recordHash || b.Statement.Context.Digest() != contextHash || v.ID != id || v.Session != r.Session.ID || v.Revision != revision || v.Version != version || v.State != state || v.ReviewedBy != reviewer || !v.Updated.Equal(updated) || v.BundleHash != bundleHash || v.Source != source || b.Verify(source) != nil {
		return rentalmeter.GapView{}, ErrMeter
	}
	v.SourceCurrent, e = s.intervalSourceCurrentTx(ctx, tx, source, r.Session.ID)
	if e != nil {
		return rentalmeter.GapView{}, e
	}
	e = tx.QueryRow(ctx, `SELECT p11.rental_gap_context_current($1::jsonb)`, contextRaw).Scan(&v.ContextCurrent)
	return v, e
}

type GapReviewWrite struct {
	Expected   int64  `json:"expected_version"`
	BundleHash string `json:"bundle_sha256"`
	Decision   string `json:"decision"`
	Reason     string `json:"reason_code"`
	Reviewed   bool   `json:"records_reviewed"`
}

func (in GapReviewWrite) valid(revoke bool) bool {
	if !isSHA(in.BundleHash) {
		return false
	}
	if revoke {
		return in.Expected == 2 && in.Decision == "REVOKED" && in.Reason == "GAP_RECORD_QUALIFICATION_WITHDRAWN"
	}
	return in.Expected == 1 && (in.Decision == "APPROVED" && in.Reviewed && in.Reason == "INDEPENDENT_GAP_FAULT_RECORDS_REVIEWED" || in.Decision == "REJECTED" && in.Reason == "INDEPENDENT_GAP_RECORDS_INSUFFICIENT")
}
func (s *Service) ReviewGapVerification(ctx context.Context, p identity.Principal, id string, in GapReviewWrite, key string, revoke bool) (rentalmeter.GapView, error) {
	if e := s.configured(); e != nil {
		return rentalmeter.GapView{}, e
	}
	if !ids.Valid(id) || !in.valid(revoke) {
		return rentalmeter.GapView{}, fault.New(fault.Invalid, "Explicit original independent gap decision required")
	}
	operation := "reviewRentalGapVerification"
	if revoke {
		operation = "revokeRentalGapVerification"
	}
	cmd, e := command(p, operation, id, key, in)
	if e != nil {
		return rentalmeter.GapView{}, e
	}
	var record sessionRecord
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, cmd, func(tx pgx.Tx) error {
		if e := identity.RequireRoleTx(ctx, tx, p, "rental:meter:review", "METER_REVIEWER", true); e != nil {
			return e
		}
		var session string
		e := tx.QueryRow(ctx, `SELECT session_id FROM p11.rental_gap_verifications WHERE id=$1`, id).Scan(&session)
		if e == pgx.ErrNoRows {
			return fault.New(fault.NotFound, "Original gap verification not found")
		}
		if e != nil {
			return e
		}
		record, e = s.intervalActorTx(ctx, tx, p, session, "rental:meter:review", "METER_REVIEWER")
		if e != nil {
			return e
		}
		v, e := s.loadGapTx(ctx, tx, record, id)
		if e != nil {
			return e
		}
		if p.UserID == v.Source.Authority || !revoke && p.UserID != v.Source.Reviewer {
			return fault.New(fault.Forbidden, "Original independent gap reviewer required")
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		v, e := s.loadGapTx(ctx, tx, record, id)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if v.Version != in.Expected || v.BundleHash != in.BundleHash || !revoke && v.State != "PENDING" || revoke && v.State != "APPROVED" && v.State != "REJECTED" {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Current original gap version required")
		}
		var now time.Time
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return outbox.StoredResult{}, e
		}
		now = now.Round(0).UTC()
		if in.Decision == "APPROVED" {
			g := v.Bundle.Statement.Context
			if !v.ContextCurrent {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Original unreported gap changed")
			}
			end, _ := time.Parse(time.RFC3339Nano, g.Ends)
			if now.Sub(end) > 24*time.Hour {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Independent original gap review window elapsed")
			}
			if e = s.intervalSourceTx(ctx, tx, v.Source, g.Scope); e != nil {
				return outbox.StoredResult{}, e
			}
			if e = s.gapPreparedSourceTx(ctx, tx, record, v.Source); e != nil {
				return outbox.StoredResult{}, e
			}
			if e = intervalPreapprovedTx(ctx, tx, v.Source.Digest(), g.Begins); e != nil {
				return outbox.StoredResult{}, e
			}
			v.SourceCurrent = true
		}
		v.Version++
		v.State = in.Decision
		v.Updated = now
		if !revoke {
			v.ReviewedBy = p.UserID
		}
		safe, e := gapStored(v)
		if e != nil {
			return safe, e
		}
		event, e := gapEventTx(ctx, tx, v, p.UserID, "RentalGapVerification"+in.Decision)
		if e != nil {
			return safe, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_gap_verification_actions(id,verification_id,version,actor_id,decision,reason_code,records_reviewed,bundle_digest,key_digest,request_digest,safe_response,event_id,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, ids.New("gapaction"), v.ID, v.Version, p.UserID, in.Decision, in.Reason, in.Reviewed, v.BundleHash, outbox.Digest([]byte(key)), outbox.Digest(cmd.Request), safe.Body, event, now)
		return safe, e
	})
	v, e := gapDecoded(stored, e)
	if e == nil && (v.ID != id || v.BundleHash != in.BundleHash || v.Version != in.Expected+1 || v.State != in.Decision) {
		return rentalmeter.GapView{}, ErrMeter
	}
	return v, e
}
