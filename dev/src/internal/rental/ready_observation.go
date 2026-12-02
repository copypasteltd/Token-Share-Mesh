package rental

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/client/protocol/rentalready"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

type ReadinessView = rentalready.View

func readinessKind(c rentalaccess.ReadyChallenge) string {
	if c.Phase == "PREPARING" {
		return "RENTAL_DEVICE_READY"
	}
	if c.Phase == "READY_WAIT_BUYER" {
		return "RENTAL_BUYER_READY"
	}
	return ""
}
func readyStored(v ReadinessView) (outbox.StoredResult, error) {
	if v.Validate() != nil {
		return outbox.StoredResult{}, fault.New(fault.Unavailable, "Original signed readiness receipt mismatch")
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return outbox.StoredResult{}, e
	}
	if len(raw) > 32768 {
		return outbox.StoredResult{}, fault.New(fault.Invalid, "Bounded original readiness receipt required")
	}
	return outbox.StoredResult{Reference: v.ID, HTTPStatus: 200, Body: raw}, nil
}
func readyDecoded(r outbox.StoredResult, e error) (ReadinessView, error) {
	var v ReadinessView
	if e != nil {
		return v, e
	}
	var decodeErr error
	v, decodeErr = rentalready.DecodeView(r.Body)
	if decodeErr != nil {
		return v, fault.New(fault.Unavailable, "Original readiness receipt requires recovery")
	}
	v.Replayed = r.Replayed
	return v, nil
}
func readinessEventTx(ctx context.Context, tx pgx.Tx, v ReadinessView, actor, action, reason string) error {
	raw, e := json.Marshal(map[string]any{"observation_id": v.ID, "session_id": v.Session, "actor_id": actor, "subject_id": v.Actor, "version": v.Version, "state": v.State, "bundle_digest": v.BundleDigest, "action": action, "reason_code": reason})
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_READY_OBSERVATION',$2,$3,$4,'1.0',$5,'PENDING')`, ids.New("evt"), v.ID, v.Version, "RentalReadiness"+action, raw)
	return e
}
func (s *Service) verifyReadyBundleTx(ctx context.Context, tx pgx.Tx, r sessionRecord, b rentalready.Bundle, source rentalready.Source) error {
	if b.Verify(source) != nil || b.Challenge.Scope != readyScope(r, b.Challenge.Scope.Actor) || s.readyVerifier.VerifyReadyChallenge(b.Challenge, b.Challenge.Scope, mustReadyTime(b.Challenge.Issued)) != nil {
		return fault.New(fault.Invalid, "Original triple-signed readiness observation required")
	}
	var original []byte
	e := tx.QueryRow(ctx, `SELECT challenge_raw FROM p11.rental_readiness_challenges WHERE id=$1 AND session_id=$2 AND source_digest=$3 FOR SHARE`, b.Challenge.ID, r.Session.ID, source.Digest()).Scan(&original)
	if e == pgx.ErrNoRows {
		return fault.New(fault.Conflict, "Original stored readiness challenge required")
	}
	if e != nil {
		return e
	}
	raw, _ := json.Marshal(b.Challenge)
	if !bytes.Equal(original, raw) {
		return fault.New(fault.Conflict, "Observation changed original signed challenge")
	}
	var m rentalaccess.Manifest
	if strictjson.Decode(r.ManifestRaw, &m, rentalaccess.MaximumManifestBytes) != nil || b.Reply.Engine != m.Engine || b.Reply.Release != m.Release || b.Reply.ModelHash != m.ModelHash || b.Reply.RecipeHash != m.RecipeHash || b.Reply.PhysicalHash != source.PhysicalHash {
		return fault.New(fault.Conflict, "Original prepared runtime and physical digest required")
	}
	return nil
}
func (s *Service) SubmitReadinessObservation(ctx context.Context, p identity.Principal, session string, b rentalready.Bundle, key string) (ReadinessView, error) {
	if e := s.configured(); e != nil {
		return ReadinessView{}, e
	}
	if !ids.Valid(session) || b.Challenge.Scope.Original.Session != session || b.Observation.Observer != p.UserID {
		return ReadinessView{}, fault.New(fault.Invalid, "Original preparation observation and observer required")
	}
	source, e := s.readySource(b.Challenge.SourceHash)
	if e != nil {
		return ReadinessView{}, e
	}
	if source.Observer != p.UserID || b.Verify(source) != nil {
		return ReadinessView{}, fault.New(fault.Invalid, "Independent signed preparation observation required")
	}
	c, e := command(p, "submitRentalReadinessObservation", session, key, b)
	if e != nil {
		return ReadinessView{}, e
	}
	if len(c.Request) > rentalready.MaximumBundleBytes {
		return ReadinessView{}, fault.New(fault.Invalid, "Bounded preparation observation required")
	}
	var record sessionRecord
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, c, func(tx pgx.Tx) error {
		o, e := s.inspectionActorTx(ctx, tx, p, session, "rental:readiness:observe")
		if e != nil {
			return e
		}
		record, e = loadSessionTx(ctx, tx, session, o)
		if e != nil {
			return e
		}
		if e = s.verifyReadyBundleTx(ctx, tx, record, b, source); e != nil {
			return e
		}
		return s.readySourceTx(ctx, tx, source, b.Challenge.Scope, false)
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		kind, until, e := readyWindow(record.Session, b.Challenge.Scope.Actor)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if record.Session.Version != b.Challenge.Version || record.Session.State != b.Challenge.Phase {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original preparation phase or version changed")
		}
		var now time.Time
		var count int
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp(),(SELECT count(*) FROM p11.rental_readiness_observations WHERE session_id=$1)`, session).Scan(&now, &count); e != nil {
			return outbox.StoredResult{}, e
		}
		if count >= 32 {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original readiness observation capacity reached")
		}
		until = minTime(until, mustReadyTime(b.Reply.PreparedUntil), mustReadyTime(source.ValidUntil))
		if !now.Before(until) || !now.Before(mustReadyTime(b.Challenge.Expires)) || now.Before(mustReadyTime(b.Observation.Completed)) {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original live preparation observation required")
		}
		var duplicate bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_readiness_observations WHERE id=$1 OR challenge_id=$2)`, b.Observation.ID, b.Challenge.ID).Scan(&duplicate); e != nil {
			return outbox.StoredResult{}, e
		}
		if duplicate {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original readiness observation cannot change its submission key")
		}
		v := ReadinessView{Profile: ReadinessViewProfile, ID: b.Observation.ID, Session: session, Actor: b.Challenge.Scope.Actor, Kind: kind, Version: 1, State: "PENDING", BundleDigest: outbox.Digest(c.Request), Bundle: b, Source: source, ConnectionEvidence: ids.New("revidence"), ReadinessEvidence: ids.New("revidence"), SourceCurrent: true, ValidUntil: until, SubmittedBy: p.UserID, Updated: now}
		safe, e := readyStored(v)
		if e != nil {
			return safe, e
		}
		scope, _ := json.Marshal(rentalready.EvidenceScope(b.Challenge.Scope))
		for _, item := range []struct{ id, kind string }{{v.ConnectionEvidence, "RENTAL_CONNECTION"}, {v.ReadinessEvidence, kind}} {
			_, e = tx.Exec(ctx, `INSERT INTO p11.evidence(id,evidence_type,seller_id,device_id,content_ref,digest,scope_snapshot,decision,reviewed_by,valid_from,valid_until,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,'PENDING',NULL,$8,$9,$10)`, item.id, item.kind, record.Session.Contract.Seller, record.Session.Contract.Device, "P11_RENTAL_READINESS:"+v.ID, v.BundleDigest, scope, mustReadyTime(b.Observation.Completed), until, now)
			if e != nil {
				return outbox.StoredResult{}, e
			}
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_readiness_observations(id,session_id,challenge_id,source_digest,actor_id,evidence_type,connection_evidence_id,readiness_evidence_id,bundle_raw,bundle_digest,observed_at,valid_until,submitted_by,submitted_at,key_digest,request_digest,safe_response) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`, v.ID, session, b.Challenge.ID, source.Digest(), v.Actor, kind, v.ConnectionEvidence, v.ReadinessEvidence, c.Request, v.BundleDigest, mustReadyTime(b.Observation.Completed), until, p.UserID, now, outbox.Digest([]byte(key)), outbox.Digest(c.Request), safe.Body)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if e = readinessEventTx(ctx, tx, v, p.UserID, "Submitted", ""); e != nil {
			return outbox.StoredResult{}, e
		}
		return safe, nil
	})
	v, e := readyDecoded(stored, e)
	if e == nil && (v.ID != b.Observation.ID || v.Bundle != b || v.BundleDigest != outbox.Digest(c.Request)) {
		return v, fault.New(fault.Unavailable, "Original readiness submission receipt mismatch")
	}
	return v, e
}

// Lock first, then read through a fresh statement: a waiter must not return the
// old evidence/action snapshot after a concurrent review committed.
func (s *Service) loadReadinessTx(ctx context.Context, tx pgx.Tx, id string) (ReadinessView, error) {
	var locked string
	e := tx.QueryRow(ctx, `SELECT id FROM p11.rental_readiness_observations WHERE id=$1 FOR UPDATE`, id).Scan(&locked)
	if e == pgx.ErrNoRows {
		return ReadinessView{}, fault.New(fault.NotFound, "Original readiness observation not found")
	}
	if e != nil {
		return ReadinessView{}, e
	}
	var raw, sourceRaw, bundleRaw []byte
	var state1, state2 string
	var reviewer1, reviewer2 *string
	var version int64
	var updated, until time.Time
	e = tx.QueryRow(ctx, `SELECT COALESCE((SELECT safe_response FROM p11.rental_readiness_actions a WHERE a.observation_id=o.id ORDER BY version DESC LIMIT 1),o.safe_response),s.source_raw,o.bundle_raw,e.decision,r.decision,e.reviewed_by,r.reviewed_by,COALESCE((SELECT max(version) FROM p11.rental_readiness_actions a WHERE a.observation_id=o.id),1),COALESCE((SELECT max(created_at) FROM p11.rental_readiness_actions a WHERE a.observation_id=o.id),o.submitted_at),o.valid_until FROM p11.rental_readiness_observations o JOIN p11.rental_readiness_sources s ON s.source_digest=o.source_digest JOIN p11.evidence e ON e.id=o.connection_evidence_id JOIN p11.evidence r ON r.id=o.readiness_evidence_id WHERE o.id=$1`, id).Scan(&raw, &sourceRaw, &bundleRaw, &state1, &state2, &reviewer1, &reviewer2, &version, &updated, &until)
	if e != nil {
		return ReadinessView{}, e
	}
	var v ReadinessView
	var source rentalready.Source
	b, be := rentalready.Decode(bundleRaw)
	if strictjson.Decode(raw, &v, 32768) != nil || strictjson.Decode(sourceRaw, &source, 4096) != nil || be != nil || v.Validate() != nil || v.ID != id || v.Source != source || v.Bundle != b || v.BundleDigest != outbox.Digest(bundleRaw) || v.State != state1 || v.State != state2 || v.Version != version || !v.Updated.Equal(updated) || !v.ValidUntil.Equal(until) || (reviewer1 == nil) != (reviewer2 == nil) || reviewer1 != nil && (*reviewer1 != *reviewer2 || v.ReviewedBy != *reviewer1) || reviewer1 == nil && v.ReviewedBy != "" || s.readyVerifier.VerifyReadyChallenge(b.Challenge, b.Challenge.Scope, mustReadyTime(b.Challenge.Issued)) != nil {
		return v, fault.New(fault.Unavailable, "Original readiness archive and evidence require recovery")
	}
	configured, ok := s.readinessSources[source.Digest()]
	var current bool
 var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp(),NOT EXISTS(SELECT 1 FROM p11.rental_readiness_source_revocations WHERE source_digest=$1) AND p11.rental_independent_operator($2,clock_timestamp()) AND p11.rental_independent_operator($3,clock_timestamp()) AND EXISTS(SELECT 1 FROM p11.devices WHERE id=$4 AND identity_profile='ED25519_DEVICE_1' AND state<>'REVOKED' AND device_public_key=$5) AND NOT EXISTS(SELECT 1 FROM p11.devices WHERE device_public_key=$6)`, source.Digest(), source.Observer, source.Provisioner, b.Challenge.Scope.Original.Device, source.DevicePublicKey, source.PublicKey).Scan(&now,&current); e != nil {
		return v, e
	}
	v.SourceCurrent = ok && configured == source && current && readySourceCurrent(source, b.Challenge.Scope, now)
	return v, nil
}

type ReadinessReviewWrite struct {
	Expected      int64  `json:"expected_version"`
	BundleDigest  string `json:"bundle_digest"`
	Decision      string `json:"decision"`
	Reason        string `json:"reason_code"`
	ProbeReviewed bool   `json:"probe_reviewed"`
}

func (in ReadinessReviewWrite) validate(revoke bool) bool {
	if !isSHA(in.BundleDigest) {
		return false
	}
	if revoke {
		return in.Expected == 2 && in.Decision == "REVOKED" && !in.ProbeReviewed && (in.Reason == "PROBE_WITHDRAWN" || in.Reason == "SOURCE_INTEGRITY_UNRESOLVED")
	}
	return in.Expected == 1 && (in.Decision == "APPROVED" && in.Reason == "ORIGINAL_PREPARATION_PROBE_REVIEWED" && in.ProbeReviewed || in.Decision == "REJECTED" && !in.ProbeReviewed && (in.Reason == "INSUFFICIENT_PROBE" || in.Reason == "ORIGINAL_SCOPE_MISMATCH" || in.Reason == "SOURCE_UNAVAILABLE"))
}
func (s *Service) ReviewReadinessObservation(ctx context.Context, p identity.Principal, id string, in ReadinessReviewWrite, key string, revoke bool) (ReadinessView, error) {
	if e := s.configured(); e != nil {
		return ReadinessView{}, e
	}
	if !ids.Valid(id) || !in.validate(revoke) {
		return ReadinessView{}, fault.New(fault.Invalid, "Explicit original readiness decision required")
	}
	operation := "reviewRentalReadinessObservation"
	if revoke {
		operation = "revokeRentalReadinessObservation"
	}
	c, e := command(p, operation, id, key, in)
	if e != nil {
		return ReadinessView{}, e
	}
	var record sessionRecord
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, c, func(tx pgx.Tx) error {
		if e := identity.RequireRoleTx(ctx, tx, p, "rental:readiness:review", "OPERATOR", true); e != nil {
			return e
		}
		var session string
		e := tx.QueryRow(ctx, `SELECT session_id FROM p11.rental_readiness_observations WHERE id=$1`, id).Scan(&session)
		if e == pgx.ErrNoRows {
			return fault.New(fault.NotFound, "Original readiness observation not found")
		}
		if e != nil {
			return e
		}
		o, e := s.inspectionActorTx(ctx, tx, p, session, "rental:readiness:review")
		if e != nil {
			return e
		}
		record, e = loadSessionTx(ctx, tx, session, o)
		if e != nil {
			return e
		}
		v, e := s.loadReadinessTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if p.UserID == v.Source.Observer || p.UserID == v.Source.Provisioner {
			return fault.New(fault.Forbidden, "Different independent readiness reviewer required")
		}
		if in.Decision == "APPROVED" {
			var now time.Time
			if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
				return e
			}
			if !now.Before(v.ValidUntil) {
				return fault.New(fault.Conflict, "Original preparation approval expired")
			}
			if v.State == "REVOKED" || v.State == "REJECTED" {
				return fault.New(fault.Conflict, "Original preparation approval is no longer current")
			}
			if e = s.verifyReadyBundleTx(ctx, tx, record, v.Bundle, v.Source); e != nil {
				return e
			}
			return s.readySourceTx(ctx, tx, v.Source, v.Bundle.Challenge.Scope, false)
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		v, e := s.loadReadinessTx(ctx, tx, id)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if v.Version != in.Expected || v.BundleDigest != in.BundleDigest || !revoke && v.State != "PENDING" || revoke && v.State != "APPROVED" && v.State != "REJECTED" {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Current original readiness decision version required")
		}
		var now time.Time
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return outbox.StoredResult{}, e
		}
		if in.Decision == "APPROVED" {
			kind, until, e := readyWindow(record.Session, v.Actor)
			if e != nil {
				return outbox.StoredResult{}, e
			}
			if record.Session.Version != v.Bundle.Challenge.Version || kind != v.Kind || !now.Before(v.ValidUntil) || v.ValidUntil.After(until) {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Current original prepared owner required before approval")
			}
		}
		v.Version++
		v.State = in.Decision
		v.Updated = now
		if !revoke {
			v.ReviewedBy = p.UserID
		}
		safe, e := readyStored(v)
		if e != nil {
			return safe, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_readiness_actions(id,observation_id,version,actor_id,decision,reason_code,probe_reviewed,bundle_digest,key_digest,request_digest,safe_response,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, ids.New("rreadyaction"), id, v.Version, p.UserID, in.Decision, in.Reason, in.ProbeReviewed, v.BundleDigest, outbox.Digest([]byte(key)), outbox.Digest(c.Request), safe.Body, now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if revoke {
			_, e = tx.Exec(ctx, `UPDATE p11.evidence SET decision='REVOKED' WHERE id IN($1,$2)`, v.ConnectionEvidence, v.ReadinessEvidence)
		} else {
			_, e = tx.Exec(ctx, `UPDATE p11.evidence SET decision=$3,reviewed_by=$4 WHERE id IN($1,$2)`, v.ConnectionEvidence, v.ReadinessEvidence, in.Decision, p.UserID)
		}
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if e = readinessEventTx(ctx, tx, v, p.UserID, in.Decision, in.Reason); e != nil {
			return outbox.StoredResult{}, e
		}
		return safe, nil
	})
	v, e := readyDecoded(stored, e)
	if e == nil && (v.ID != id || v.State != in.Decision || v.BundleDigest != in.BundleDigest || v.Version != in.Expected+1) {
		return v, fault.New(fault.Unavailable, "Original readiness decision receipt mismatch")
	}
	return v, e
}
