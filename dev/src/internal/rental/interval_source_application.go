package rental

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const MeterSourceApplicationProfile = "P11_RENTAL_INTERVAL_SOURCE_APPLICATION_1"

type IntervalSourceApplyWrite struct {
	SourceHash          string `json:"source_sha256"`
	QualificationRecord string `json:"qualification_record_ref"`
	QualificationHash   string `json:"qualification_record_sha256"`
	MethodConfirmed     bool   `json:"independent_method_confirmed"`
}
type IntervalSourceReviewWrite struct {
	Expected              int64  `json:"expected_version"`
	SourceHash            string `json:"source_sha256"`
	Decision              string `json:"decision"`
	Reason                string `json:"reason_code"`
	QualificationReviewed bool   `json:"qualification_reviewed"`
}
type IntervalSourceApplication struct {
	Profile             string             `json:"profile_id"`
	Session             string             `json:"application_session_id"`
	Source              rentalmeter.Source `json:"source"`
	SourceHash          string             `json:"source_sha256"`
	QualificationRecord string             `json:"qualification_record_ref"`
	QualificationHash   string             `json:"qualification_record_sha256"`
	Version             int64              `json:"version"`
	State               string             `json:"state"`
	SubmittedBy         string             `json:"submitted_by"`
	ReviewedBy          string             `json:"reviewed_by,omitempty"`
	Updated             time.Time          `json:"updated_at"`
	SourceCurrent       bool               `json:"source_current"`
	Replayed            bool               `json:"-"`
}

func (v IntervalSourceApplication) validate() error {
	if v.Profile != MeterSourceApplicationProfile || !ids.Valid(v.Session) || v.Source.Validate() != nil || v.SourceHash != v.Source.Digest() || !ids.Valid(v.QualificationRecord) || !isSHA(v.QualificationHash) || v.SubmittedBy != v.Source.Authority || v.Updated.IsZero() {
		return rentalmeter.ErrRecord
	}
	if _, e := rentalaccess.ReadyTimestamp(v.Updated.Format(time.RFC3339Nano)); e != nil {
		return e
	}
	switch v.State {
	case "PENDING":
		if v.Version != 1 || v.ReviewedBy != "" || v.SourceCurrent {
			return rentalmeter.ErrRecord
		}
	case "APPROVED", "REJECTED":
		if v.Version != 2 || v.ReviewedBy != v.Source.Reviewer || v.State == "REJECTED" && v.SourceCurrent {
			return rentalmeter.ErrRecord
		}
	default:
		return rentalmeter.ErrRecord
	}
	return nil
}
func sourceApplicationStored(v IntervalSourceApplication) (outbox.StoredResult, error) {
	if v.validate() != nil {
		return outbox.StoredResult{}, fault.New(fault.Unavailable, "Original interval source application receipt invalid")
	}
	raw, e := json.Marshal(v)
	return outbox.StoredResult{Reference: v.Source.Evidence, Body: raw, HTTPStatus: 200}, e
}
func sourceApplicationDecoded(r outbox.StoredResult, e error) (IntervalSourceApplication, error) {
	var v IntervalSourceApplication
	if e != nil {
		return v, e
	}
	if strictjson.Decode(r.Body, &v, 8192) != nil || v.validate() != nil {
		return v, fault.New(fault.Unavailable, "Original source application receipt requires recovery")
	}
	v.Replayed = r.Replayed
	return v, nil
}
func intervalSourceEventTx(ctx context.Context, tx pgx.Tx, v IntervalSourceApplication, actor, event string) (string, error) {
	id := ids.New("event")
	raw, _ := json.Marshal(map[string]any{"source_sha256": v.SourceHash, "application_session_id": v.Session, "approval_evidence_ref": v.Source.Evidence, "version": v.Version, "state": v.State, "actor_id": actor})
	_, e := tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_INTERVAL_SOURCE',$2,$3,$4,'1.0',$5,'PENDING')`, id, v.Source.Evidence, v.Version, event, raw)
	return id, e
}

// Pending registration is a request only. Trust requires independent current
// review plus the separately provisioned exact public source configuration.
func (s *Service) ApplyIntervalSource(ctx context.Context, p identity.Principal, session string, in IntervalSourceApplyWrite, key string) (IntervalSourceApplication, error) {
	var zero IntervalSourceApplication
	if e := s.configured(); e != nil {
		return zero, e
	}
	if !ids.Valid(session) || !isSHA(in.SourceHash) || !ids.Valid(in.QualificationRecord) || !isSHA(in.QualificationHash) || !in.MethodConfirmed {
		return zero, fault.New(fault.Invalid, "Explicit independent measurement qualifications required")
	}
	source, e := s.intervalSource(in.SourceHash)
	if e != nil {
		return zero, e
	}
	if p.UserID != source.Authority {
		return zero, fault.New(fault.Forbidden, "Original source authority required")
	}
	cmd, e := command(p, "applyRentalIntervalMeterSource", session, key, in)
	if e != nil {
		return zero, e
	}
	var record sessionRecord
	result, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, cmd, func(tx pgx.Tx) error {
		var e error
		record, e = s.intervalActorTx(ctx, tx, p, session, "rental:meter:submit", "METER_AUTHORITY")
		if e != nil {
			return e
		}
		return s.intervalSourcePeopleTx(ctx, tx, source, cleanupScope(record.Session))
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		var exists bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_interval_meter_sources WHERE source_digest=$1 OR approval_evidence_id=$2 OR(source_id=$3 AND key_id=$4))`, source.Digest(), source.Evidence, source.ID, source.KeyID).Scan(&exists); e != nil {
			return outbox.StoredResult{}, e
		}
		if exists {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Source already applied; recover original request")
		}
		var resource string
		if e := tx.QueryRow(ctx, `SELECT id FROM p11.resources WHERE id=$1 FOR UPDATE`, source.Resource).Scan(&resource); e != nil {
			return outbox.StoredResult{}, e
		}
		var count int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM p11.rental_interval_meter_sources WHERE resource_id=$1`, source.Resource).Scan(&count); e != nil {
			return outbox.StoredResult{}, e
		}
		if count >= 64 {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original resource source history capacity reached")
		}
		var now time.Time
		if e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return outbox.StoredResult{}, e
		}
		now = now.Round(0).UTC()
		from, _ := time.Parse(time.RFC3339Nano, source.ValidFrom)
		until, _ := time.Parse(time.RFC3339Nano, source.ValidUntil)
		if !now.Before(until) {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Independent source validity ended")
		}
		v := IntervalSourceApplication{Profile: MeterSourceApplicationProfile, Session: session, Source: source, SourceHash: source.Digest(), QualificationRecord: in.QualificationRecord, QualificationHash: in.QualificationHash, Version: 1, State: "PENDING", SubmittedBy: p.UserID, Updated: now}
		safe, e := sourceApplicationStored(v)
		if e != nil {
			return safe, e
		}
		event, e := intervalSourceEventTx(ctx, tx, v, p.UserID, "RentalIntervalSourceApplied")
		if e != nil {
			return safe, e
		}
		approval, _ := json.Marshal(source.ApprovalScope())
		if _, e = tx.Exec(ctx, `INSERT INTO p11.evidence(id,evidence_type,content_ref,digest,scope_snapshot,decision,reviewed_by,valid_from,valid_until,created_at) VALUES($1,'RENTAL_INTERVAL_METER_AUTHORITY_1',$2,$3,$4,'PENDING',NULL,$5,$6,$7)`, source.Evidence, "P11_INTERVAL_SOURCE:"+source.Digest(), source.EvidenceHash, approval, from, until, now); e != nil {
			return safe, e
		}
		sourceRaw, _ := json.Marshal(source)
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_interval_meter_sources(source_digest,source_id,key_id,authority_id,reviewer_id,approval_evidence_id,approval_digest,resource_id,source_raw,valid_from,valid_until,application_session_id,qualification_record_ref,qualification_record_digest,requested_by,safe_response,event_id,requested_at,approval_raw,key_digest,request_digest,public_key,device_public_key,kernel_environment_digest,physical_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25)`, source.Digest(), source.ID, source.KeyID, source.Authority, source.Reviewer, source.Evidence, source.EvidenceHash, source.Resource, sourceRaw, from, until, session, in.QualificationRecord, in.QualificationHash, p.UserID, safe.Body, event, now, approval, outbox.Digest([]byte(key)), outbox.Digest(cmd.Request), source.PublicKey, source.DevicePublicKey, source.EnvironmentHash, source.PhysicalHash)
		return safe, e
	})
	v, e := sourceApplicationDecoded(result, e)
	if e == nil && (v.Source != source || v.Session != session || v.QualificationRecord != in.QualificationRecord || v.QualificationHash != in.QualificationHash) {
		return zero, fault.New(fault.Unavailable, "Original source application receipt differs")
	}
	return v, e
}
func (s *Service) loadIntervalSourceApplicationTx(ctx context.Context, tx pgx.Tx, digest string, mutate bool) (IntervalSourceApplication, error) {
	var evidence string
	e := tx.QueryRow(ctx, `SELECT approval_evidence_id FROM p11.rental_interval_meter_sources WHERE source_digest=$1`, digest).Scan(&evidence)
	if e == pgx.ErrNoRows {
		return IntervalSourceApplication{}, fault.New(fault.NotFound, "Original interval source application not found")
	}
	if e != nil {
		return IntervalSourceApplication{}, e
	}
	var locked string
	lockEvidence := `SELECT id FROM p11.evidence WHERE id=$1 FOR SHARE`
	lockSource := `SELECT source_digest FROM p11.rental_interval_meter_sources WHERE source_digest=$1 FOR SHARE`
	if mutate {
		lockEvidence = `SELECT id FROM p11.evidence WHERE id=$1 FOR UPDATE`
		lockSource = `SELECT source_digest FROM p11.rental_interval_meter_sources WHERE source_digest=$1 FOR UPDATE`
	}
	if e = tx.QueryRow(ctx, lockEvidence, evidence).Scan(&locked); e != nil {
		return IntervalSourceApplication{}, e
	}
	if e = tx.QueryRow(ctx, lockSource, digest).Scan(&locked); e != nil {
		return IntervalSourceApplication{}, e
	}
	var raw, sourceRaw []byte
	var state string
	var updated time.Time
	e = tx.QueryRow(ctx, `SELECT coalesce(a.safe_response,s.safe_response),s.source_raw,coalesce(a.decision,'PENDING'),coalesce(a.created_at,s.requested_at) FROM p11.rental_interval_meter_sources s LEFT JOIN p11.rental_interval_meter_source_reviews a ON a.source_digest=s.source_digest WHERE s.source_digest=$1`, digest).Scan(&raw, &sourceRaw, &state, &updated)
	if e != nil {
		return IntervalSourceApplication{}, e
	}
	var v IntervalSourceApplication
	var source rentalmeter.Source
	if strictjson.Decode(raw, &v, 8192) != nil || v.validate() != nil || strictjson.Decode(sourceRaw, &source, 4096) != nil || v.Source != source || v.SourceHash != digest || v.State != state || !v.Updated.Equal(updated) {
		return v, fault.New(fault.Unavailable, "Original interval source application archive differs")
	}
	v.SourceCurrent, e = s.intervalSourceCurrentTx(ctx, tx, v.Source, v.Session)
	return v, e
}
func (s *Service) ReviewIntervalSource(ctx context.Context, p identity.Principal, digest string, in IntervalSourceReviewWrite, key string) (IntervalSourceApplication, error) {
	var zero IntervalSourceApplication
	if e := s.configured(); e != nil {
		return zero, e
	}
	if !isSHA(digest) || in.SourceHash != digest || in.Expected != 1 || !(in.Decision == "APPROVED" && in.QualificationReviewed && in.Reason == "INDEPENDENT_METHOD_QUALIFIED" || in.Decision == "REJECTED" && !in.QualificationReviewed && (in.Reason == "INSUFFICIENT_QUALIFICATION" || in.Reason == "SOURCE_SCOPE_MISMATCH")) {
		return zero, fault.New(fault.Invalid, "Explicit independent source review required")
	}
	cmd, e := command(p, "reviewRentalIntervalMeterSource", digest, key, in)
	if e != nil {
		return zero, e
	}
	var record sessionRecord
	result, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, cmd, func(tx pgx.Tx) error {
		if e := identity.RequireRoleTx(ctx, tx, p, "rental:meter:review", "METER_REVIEWER", true); e != nil {
			return e
		}
		var session string
		e := tx.QueryRow(ctx, `SELECT application_session_id FROM p11.rental_interval_meter_sources WHERE source_digest=$1`, digest).Scan(&session)
		if e == pgx.ErrNoRows {
			return fault.New(fault.NotFound, "Original interval source application not found")
		}
		if e != nil {
			return e
		}
		record, e = s.intervalActorTx(ctx, tx, p, session, "rental:meter:review", "METER_REVIEWER")
		if e != nil {
			return e
		}
		v, e := s.loadIntervalSourceApplicationTx(ctx, tx, digest, true)
		if e != nil {
			return e
		}
		if p.UserID != v.Source.Reviewer || p.UserID == v.Source.Authority {
			return fault.New(fault.Forbidden, "Different original qualification reviewer required")
		}
		if in.Decision == "APPROVED" {
			if v.State == "REJECTED" {
				return fault.New(fault.Conflict, "Source qualification rejected")
			}
			configured, e := s.intervalSource(digest)
			if e != nil || configured != v.Source {
				return fault.New(fault.Conflict, "Current configured original source required")
			}
			var current bool
			if e = tx.QueryRow(ctx, `SELECT clock_timestamp() < $2::timestamptz AND NOT EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_revocations WHERE source_digest=$1)`, digest, v.Source.ValidUntil).Scan(&current); e != nil {
				return e
			}
			if !current {
				return fault.New(fault.Conflict, "Source qualification expired or withdrawn")
			}
			return s.intervalSourcePeopleTx(ctx, tx, v.Source, cleanupScope(record.Session))
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		v, e := s.loadIntervalSourceApplicationTx(ctx, tx, digest, true)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if v.State != "PENDING" || v.Version != 1 {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Source application already decided; recover original review")
		}
		var now time.Time
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return outbox.StoredResult{}, e
		}
		now = now.Round(0).UTC()
		until, _ := time.Parse(time.RFC3339Nano, v.Source.ValidUntil)
		if in.Decision == "APPROVED" && !now.Before(until) {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original source validity ended")
		}
		v.Version = 2
		v.State = in.Decision
		v.ReviewedBy = p.UserID
		v.Updated = now
		v.SourceCurrent = false
		safe, e := sourceApplicationStored(v)
		if e != nil {
			return safe, e
		}
		event, e := intervalSourceEventTx(ctx, tx, v, p.UserID, "RentalIntervalSource"+in.Decision)
		if e != nil {
			return safe, e
		}
		if _, e = tx.Exec(ctx, `UPDATE p11.evidence SET decision=$2,reviewed_by=$3 WHERE id=$1 AND decision='PENDING'`, v.Source.Evidence, in.Decision, p.UserID); e != nil {
			return safe, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_interval_meter_source_reviews(source_digest,version,actor_id,decision,reason_code,qualification_reviewed,key_digest,request_digest,safe_response,event_id,created_at) VALUES($1,2,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, digest, p.UserID, in.Decision, in.Reason, in.QualificationReviewed, outbox.Digest([]byte(key)), outbox.Digest(cmd.Request), safe.Body, event, now)
		return safe, e
	})
	v, e := sourceApplicationDecoded(result, e)
	if e == nil && (v.SourceHash != digest || v.Version != 2 || v.State != in.Decision || v.ReviewedBy != p.UserID) {
		return zero, fault.New(fault.Unavailable, "Original source qualification receipt differs")
	}
	return v, e
}
