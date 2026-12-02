package rental

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const CleanupReportProfile = rentalaccess.CleanupReportProfile

type CleanupReviewWrite struct {
	Expected         int64  `json:"expected_version"`
	Report           string `json:"report_id"`
	Decision         string `json:"decision"`
	Reason           string `json:"reason_code"`
	StoppedEvidence  string `json:"stopped_evidence_ref,omitempty"`
	ResidualEvidence string `json:"residual_evidence_ref,omitempty"`
}

type CleanupView = rentalaccess.CleanupReceipt

func cleanupScope(s Session) rentalaccess.CleanupScope {
	return rentalaccess.CleanupScope{Session: s.ID, Order: s.Contract.Order, Buyer: s.Contract.Buyer, Seller: s.Contract.Seller, Device: s.Contract.Device, Resource: s.Contract.Resource, Generation: s.Generation, Environment: s.Contract.Environment, EnvironmentHash: s.Contract.EnvironmentHash, ExecutionManifestHash: s.Contract.ManifestHash}
}

func cleanupPending(s Session, r ResourceSnapshot, in rentalaccess.CleanupWrite) (Session, error) {
	if in.Validate() != nil || s.revision(in.Expected) != nil || !r.owned(s) || s.Generation != in.Generation || s.Stopped.IsZero() ||
		(s.State != "STOPPING" && s.State != "QUARANTINED") || (r.Phase != "STOPPING" && r.Phase != "QUARANTINED") {
		return Session{}, ErrSession
	}
	s = s.clone()
	s.Version++
	s.State = "CLEANING"
	s.Cleanup = "PENDING"
	return s, nil
}
func (in CleanupReviewWrite) validate() error {
	if in.Expected < 1 || in.Expected > rentalaccess.CleanupMaximumVersion-1 || !ids.Valid(in.Report) {
		return fault.New(fault.Invalid, "Original report and session version required")
	}
	if in.Decision == "CONFIRMED" && in.Reason == "ORIGINAL_CLEANUP_CORROBORATED" && ids.Valid(in.StoppedEvidence) && ids.Valid(in.ResidualEvidence) && in.StoppedEvidence != in.ResidualEvidence {
		return nil
	}
	if in.Decision == "REJECTED" && (in.Reason == "INSUFFICIENT_EVIDENCE" || in.Reason == "ORIGINAL_RESIDUALS_UNRESOLVED") && in.StoppedEvidence == "" && in.ResidualEvidence == "" {
		return nil
	}
	return fault.New(fault.Invalid, "Explicit independent cleanup decision required")
}
func cleanupDecoded(stored outbox.StoredResult, err error) (CleanupView, error) {
	var v CleanupView
	if err != nil {
		return v, err
	}
	if strictjson.Decode(stored.Body, &v, 16384) != nil {
		return v, fault.New(fault.Unavailable, "Original cleanup receipt requires recovery")
	}
	v.Replayed = stored.Replayed
	return v, nil
}

// RecordCleanup only accepts the original signed device and immutable assertion.
// It revokes application grants and enters CLEANING, never frees a slot/funds.
func (s *Service) RecordCleanup(ctx context.Context, p identity.Principal, id string, in rentalaccess.CleanupWrite, key string) (CleanupView, error) {
	if e := s.configured(); e != nil {
		return CleanupView{}, e
	}
	if !ids.Valid(id) || in.Validate() != nil || p.Kind != identity.Device || p.Require("device:rental", "") != nil {
		return CleanupView{}, fault.New(fault.Invalid, "Original signed device cleanup required")
	}
	c, e := command(p, "recordRentalCleanup", id, key, in)
	if e != nil {
		return CleanupView{}, e
	}
	var original sessionRecord
	var order originalOrder
	var originalPublic string
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, c, func(tx pgx.Tx) error {
		if e := s.authorizeSession(ctx, p, id, "device:rental", true)(tx); e != nil {
			return e
		}
		var e error
		order, e = lockSessionOrder(ctx, tx, id, p, false)
		if e != nil {
			return e
		}
		original, e = loadSessionTx(ctx, tx, id, order)
		if e != nil {
			return e
		}
		var public, fingerprint, profile string
		if e = tx.QueryRow(ctx, `SELECT device_public_key,auth_key_digest,identity_profile FROM p11.devices WHERE id=$1 AND seller_id=$2 FOR SHARE`, p.DeviceID, p.UserID).Scan(&public, &fingerprint, &profile); e != nil {
			return e
		}
		originalPublic = public
		verifier, e := devicecontrol.PublicKey(public)
		if e != nil || profile != devicecontrol.KeyProfile || fingerprint != outbox.Digest(verifier) || fingerprint != p.DeviceFingerprint || rentalaccess.VerifyCleanup(verifier, cleanupScope(original.Session), in) != nil {
			return fault.New(fault.Forbidden, "Original device cleanup signature mismatch")
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		v := original.Session
		var prior []byte
		var previousKey, previousRequest string
		e := tx.QueryRow(ctx, `SELECT safe_response,key_digest,request_digest FROM p11.rental_cleanup_reports WHERE session_id=$1 AND expected_session_version=$2`, id, in.Expected).Scan(&prior, &previousKey, &previousRequest)
		if e == nil {
			if previousKey != outbox.Digest([]byte(key)) || previousRequest != outbox.Digest(c.Request) {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Original cleanup report cannot change")
			}
			return outbox.StoredResult{Reference: cleanupReportID(prior), Body: prior, HTTPStatus: 200, Replayed: true}, nil
		}
		if e != pgx.ErrNoRows {
			return outbox.StoredResult{}, e
		}
		resource, e := lockResource(ctx, tx, v.Contract.Resource, v.Contract.Seller, v.Contract.Device)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		next, e := cleanupPending(v, resource, in)
		if e != nil {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original stopped rental cleanup required")
		}
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&order.Now); e != nil {
			return outbox.StoredResult{}, e
		}
		result := CleanupView{Profile: CleanupReportProfile, Scope: cleanupScope(v), ID: ids.New("rclean"), Session: viewOf(next), State: "PENDING", ManifestHash: in.ManifestHash, ReportDigest: outbox.Digest(c.Request), Created: order.Now}
		response, e := json.Marshal(result)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_cleanup_reports(id,session_id,order_id,buyer_id,seller_id,device_id,resource_id,resource_lock_generation,execution_manifest_hash,cleanup_manifest_hash,expected_session_version,submitted_session_version,device_public_key,device_fingerprint,key_digest,request_digest,signed_request,safe_response,reported_at)
VALUES($1,$2,$3,$4,$5,$6,$7,$8::bigint,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`, result.ID, id, order.ID, order.Buyer, order.Seller, v.Contract.Device, v.Contract.Resource, v.Generation, v.Contract.ManifestHash, in.ManifestHash, in.Expected, next.Version, originalPublic, p.DeviceFingerprint, outbox.Digest([]byte(key)), result.ReportDigest, c.Request, response, order.Now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if _, e = tx.Exec(ctx, `UPDATE p11.rental_access_grants SET revoked_at=$2 WHERE session_id=$1 AND revoked_at IS NULL`, id, order.Now); e != nil {
			return outbox.StoredResult{}, e
		}
		if e = updateSessionTx(ctx, tx, v, next); e != nil {
			return outbox.StoredResult{}, e
		}
		if e = updatePhysicalTx(ctx, tx, next); e != nil {
			return outbox.StoredResult{}, e
		}
		if e = recordHistoryTx(ctx, tx, next, p.UserID, "recordRentalCleanup", "RentalCleanupReported"); e != nil {
			return outbox.StoredResult{}, e
		}
		return outbox.StoredResult{Reference: result.ID, Body: response, HTTPStatus: 200}, nil
	})
	result, e := cleanupDecoded(stored, e)
	if e == nil && result.Bind(cleanupScope(original.Session), in) != nil {
		return CleanupView{}, fault.New(fault.Unavailable, "Original cleanup receipt requires recovery")
	}
	return result, e
}
func cleanupReportID(raw []byte) string {
	var v CleanupView
	if strictjson.Decode(raw, &v, 16384) != nil {
		return ""
	}
	return v.ID
}

func (s *Service) cleanupReviewerTx(ctx context.Context, tx pgx.Tx, p identity.Principal, id string) (originalOrder, error) {
	if e := identity.RequireRoleTx(ctx, tx, p, "rental:cleanup:review", "OPERATOR", true); e != nil {
		return originalOrder{}, e
	}
	var order, buyer, seller string
	e := tx.QueryRow(ctx, `SELECT order_id,buyer_id,seller_id FROM p11.rental_authority_contexts WHERE session_id=$1`, id).Scan(&order, &buyer, &seller)
	if e == pgx.ErrNoRows {
		return originalOrder{}, fault.New(fault.NotFound, "Original rental not found")
	}
	if e != nil {
		return originalOrder{}, e
	}
	if p.UserID == buyer || p.UserID == seller {
		return originalOrder{}, fault.New(fault.Forbidden, "Independent rental cleanup reviewer required")
	}
	original, e := lockOrder(ctx, tx, order, "")
	if e == nil && (original.Buyer != buyer || original.Seller != seller) {
		e = fault.New(fault.Unavailable, "Original cleanup ownership requires recovery")
	}
	return original, e
}

func (s *Service) cleanupEvidenceTx(ctx context.Context, tx pgx.Tx, r sessionRecord, report CleanupView, review CleanupReviewWrite, now time.Time) error {
	for _, check := range []struct{ id, kind string }{{review.StoppedEvidence, "RENTAL_WORK_STOPPED"}, {review.ResidualEvidence, "RENTAL_RESIDUALS_CLEARED"}} {
		var id string
		e := tx.QueryRow(ctx, `SELECT id FROM p11.rental_cleanup_inspections WHERE evidence_id=$1 AND report_id=$2 AND session_id=$3 AND evidence_type=$4`, check.id, report.ID, r.Session.ID, check.kind).Scan(&id)
		if e == pgx.ErrNoRows {
			return fault.New(fault.Conflict, "Authenticated independently reviewed original inspection evidence required")
		}
		if e != nil {
			return e
		}
		v, e := s.loadInspectionTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if v.State != "APPROVED" || !v.Artifact.Clear() || v.Statement.Scope != inspectionScope(r.Session, report) || v.ReviewedBy == "" {
			return fault.New(fault.Conflict, "Current original approved inspection required")
		}
		if e = s.currentInspectionSourceTx(ctx, tx, v.Source, v.Statement.Scope, now, false); e != nil {
			return e
		}
		var evidence string
		e = tx.QueryRow(ctx, `SELECT e.id FROM p11.evidence e JOIN p11.users u ON u.id=e.reviewed_by JOIN p11.role_grants g ON g.user_id=u.id AND g.role_code='OPERATOR' AND g.scope_ref='self'
WHERE e.id=$1 AND e.decision='APPROVED' AND e.reviewed_by=$2 AND e.valid_from<=$3 AND e.valid_until>$3 AND u.state='ACTIVE' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>$3) ORDER BY g.id LIMIT 1 FOR SHARE OF e,u,g`, check.id, v.ReviewedBy, now).Scan(&evidence)
		if e == pgx.ErrNoRows {
			return fault.New(fault.Conflict, "Current independent inspection reviewer required")
		}
		if e != nil {
			return e
		}
		var valid bool
		if e = tx.QueryRow(ctx, `SELECT p11.rental_inspection_current($1,clock_timestamp())`, id).Scan(&valid); e != nil {
			return e
		}
		if !valid {
			return fault.New(fault.Conflict, "Independent inspection proof expired or revoked")
		}
	}
	return nil
}

// ConfirmCleanup consumes independently approved evidence. It does not create
// that evidence, trust report booleans, settle a meter, refund or release budget.
func (s *Service) ConfirmCleanup(ctx context.Context, p identity.Principal, id string, in CleanupReviewWrite, key string) (CleanupView, error) {
	if e := s.configured(); e != nil {
		return CleanupView{}, e
	}
	if !ids.Valid(id) || in.validate() != nil {
		return CleanupView{}, fault.New(fault.Invalid, "Original cleanup decision required")
	}
	c, e := command(p, "confirmRentalCleanup", id, key, in)
	if e != nil {
		return CleanupView{}, e
	}
	var order originalOrder
	var originalAssertion rentalaccess.CleanupWrite
	var originalScope rentalaccess.CleanupScope
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, c, func(tx pgx.Tx) error {
		var e error
		order, e = s.cleanupReviewerTx(ctx, tx, p, id)
		if e != nil {
			return e
		}
		current, e := loadSessionTx(ctx, tx, id, order)
		if e != nil {
			return e
		}
		originalScope = cleanupScope(current.Session)
		var signed []byte
		var public, fingerprint string
		e = tx.QueryRow(ctx, `SELECT signed_request,device_public_key,device_fingerprint FROM p11.rental_cleanup_reports WHERE id=$1 AND session_id=$2 FOR SHARE`, in.Report, id).Scan(&signed, &public, &fingerprint)
		if e == pgx.ErrNoRows {
			return fault.New(fault.NotFound, "Original cleanup report not found")
		}
		if e != nil {
			return e
		}
		verifier, ve := devicecontrol.PublicKey(public)
		if strictjson.Decode(signed, &originalAssertion, 4096) != nil || ve != nil || outbox.Digest(verifier) != fingerprint || rentalaccess.VerifyCleanup(verifier, originalScope, originalAssertion) != nil {
			return fault.New(fault.Unavailable, "Original cleanup signature requires recovery")
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		r, e := loadSessionTx(ctx, tx, id, order)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		v := r.Session
		var raw, signed []byte
		var submitted int64
		var hash, digest, public, fingerprint string
		var created time.Time
		e = tx.QueryRow(ctx, `SELECT safe_response,signed_request,submitted_session_version,cleanup_manifest_hash,request_digest,reported_at,device_public_key,device_fingerprint FROM p11.rental_cleanup_reports WHERE id=$1 AND session_id=$2 FOR SHARE`, in.Report, id).Scan(&raw, &signed, &submitted, &hash, &digest, &created, &public, &fingerprint)
		if e == pgx.ErrNoRows {
			return outbox.StoredResult{}, fault.New(fault.NotFound, "Original cleanup report not found")
		}
		if e != nil {
			return outbox.StoredResult{}, e
		}
		var report CleanupView
		if strictjson.Decode(raw, &report, 16384) != nil || report.ID != in.Report || report.ManifestHash != hash || report.ReportDigest != digest || digest != outbox.Digest(signed) || !report.Created.Equal(created) {
			return outbox.StoredResult{}, fault.New(fault.Unavailable, "Original cleanup report requires recovery")
		}
		var assertion rentalaccess.CleanupWrite
		verifier, ve := devicecontrol.PublicKey(public)
		if strictjson.Decode(signed, &assertion, 4096) != nil || ve != nil || outbox.Digest(verifier) != fingerprint || rentalaccess.VerifyCleanup(verifier, cleanupScope(v), assertion) != nil || assertion.ManifestHash != hash || assertion.Expected+1 != submitted || report.Bind(cleanupScope(v), assertion) != nil {
			return outbox.StoredResult{}, fault.New(fault.Unavailable, "Original retained cleanup signature requires recovery")
		}
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_cleanup_decisions WHERE report_id=$1)`, in.Report).Scan(&exists); e != nil {
			return outbox.StoredResult{}, e
		}
		if exists {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original cleanup decision is immutable")
		}
		if v.Version != in.Expected || v.Version != submitted || v.State != "CLEANING" || v.Cleanup != "PENDING" {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Current original cleanup report required")
		}
		resource, e := lockResource(ctx, tx, v.Contract.Resource, v.Contract.Seller, v.Contract.Device)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		var grants bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_access_grants WHERE session_id=$1 AND revoked_at IS NULL)`, id).Scan(&grants); e != nil {
			return outbox.StoredResult{}, e
		}
		if grants {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original application grants must remain revoked")
		}
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&order.Now); e != nil {
			return outbox.StoredResult{}, e
		}
		confirmed := in.Decision == "CONFIRMED"
		if confirmed {
			if e = s.cleanupEvidenceTx(ctx, tx, r, report, in, order.Now); e != nil {
				return outbox.StoredResult{}, e
			}
		}
		next, e := CloseAfterCleanup(v, in.Expected, resource, CleanupProof{Session: id, Generation: v.Generation, ManifestHash: report.ManifestHash, ExecutionManifestHash: v.Contract.ManifestHash, WorkStopped: confirmed, TokensRevoked: confirmed, WorkspaceCleared: confirmed, ResidualsVerified: confirmed})
		if e != nil {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original physical cleanup owner unavailable")
		}
		report.Session = viewOf(next)
		report.State = in.Decision
		report.DecisionID = ids.New("rcdecision")
		report.PhysicalReleased = confirmed
		response, e := json.Marshal(report)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_cleanup_decisions(id,report_id,session_id,reviewer_id,decision,reason_code,session_version,stopped_evidence_ref,residual_evidence_ref,key_digest,request_digest,safe_response,decided_at)
VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),NULLIF($9,''),$10,$11,$12,$13)`, report.DecisionID, report.ID, id, p.UserID, in.Decision, in.Reason, next.Version, in.StoppedEvidence, in.ResidualEvidence, outbox.Digest([]byte(key)), outbox.Digest(c.Request), response, order.Now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if e = updateSessionTx(ctx, tx, v, next); e != nil {
			return outbox.StoredResult{}, e
		}
		if confirmed {
			tag, e := tx.Exec(ctx, `UPDATE p11.resource_locks SET phase='FREE',owner_session_id=NULL,owner_attempt_id=NULL,expires_at=NULL,version=version+1,updated_at=clock_timestamp()
WHERE resource_id=$1 AND owner_session_id=$2 AND owner_attempt_id IS NULL AND lock_generation=$3::bigint AND phase='CLEANING'`, v.Contract.Resource, id, v.Generation)
			if e != nil {
				return outbox.StoredResult{}, e
			}
			if tag.RowsAffected() != 1 {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Original physical owner changed")
			}
		} else if e = updatePhysicalTx(ctx, tx, next); e != nil {
			return outbox.StoredResult{}, e
		}
		if e = recordHistoryTx(ctx, tx, next, p.UserID, "recordRentalCleanup", "RentalCleanup"+in.Decision); e != nil {
			return outbox.StoredResult{}, e
		}
		return outbox.StoredResult{Reference: report.ID, Body: response, HTTPStatus: 200}, nil
	})
	result, e := cleanupDecoded(stored, e)
	if e == nil && (result.ID != in.Report || result.Bind(originalScope, originalAssertion) != nil) {
		return CleanupView{}, fault.New(fault.Unavailable, "Original cleanup decision receipt requires recovery")
	}
	return result, e
}

// CleanupContext is readable only by the original authenticated device after
// a durable stop. It confers neither execution nor cleanup success.
func (s *Service) CleanupContext(ctx context.Context, p identity.Principal, id string) (rentalaccess.CleanupContext, error) {
	var result rentalaccess.CleanupContext
	if e := s.configured(); e != nil {
		return result, e
	}
	if !ids.Valid(id) || p.Kind != identity.Device || p.Require("device:rental", "") != nil {
		return result, fault.New(fault.Forbidden, "Original signed cleanup device required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if e := s.authorizeSession(ctx, p, id, "device:rental", true)(tx); e != nil {
			return e
		}
		o, e := lockSessionOrder(ctx, tx, id, p, false)
		if e != nil {
			return e
		}
		r, e := loadSessionTx(ctx, tx, id, o)
		if e != nil {
			return e
		}
		v := r.Session
		result = rentalaccess.CleanupContext{Profile: rentalaccess.CleanupContextProfile, Scope: cleanupScope(v), Version: v.Version, State: v.State, Cleanup: v.Cleanup, Stopped: v.Stopped.UTC().Format(time.RFC3339Nano)}
		if result.Bind(cleanupScope(v)) != nil {
			return fault.New(fault.Conflict, "Current original stopped cleanup context required")
		}
		return nil
	})
	return result, e
}

// CleanupStatus returns the latest immutable report/decision plus current
// session state. Reads and old receipts never confer execution or funds.
func (s *Service) CleanupStatus(ctx context.Context, p identity.Principal, id string) (CleanupView, error) {
	if e := s.configured(); e != nil {
		return CleanupView{}, e
	}
	if !ids.Valid(id) {
		return CleanupView{}, fault.New(fault.Invalid, "Original rental required")
	}
	var result CleanupView
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		var order originalOrder
		var e error
		if p.Kind == identity.Device {
			if e = s.authorizeSession(ctx, p, id, "device:rental", true)(tx); e != nil {
				return e
			}
			order, e = lockSessionOrder(ctx, tx, id, p, false)
		} else if p.RequireUser("rental:cleanup:review") == nil {
			order, e = s.cleanupReviewerTx(ctx, tx, p, id)
		} else {
			if e = identity.RequireCurrentTx(ctx, tx, p); e != nil {
				return e
			}
			if e = requireReaderRoleTx(ctx, tx, p, id); e != nil {
				return e
			}
			order, e = lockSessionOrder(ctx, tx, id, p, true)
		}
		if e != nil {
			return e
		}
		r, e := loadSessionTx(ctx, tx, id, order)
		if e != nil {
			return e
		}
		var raw, signed []byte
		var public, fingerprint string
		e = tx.QueryRow(ctx, `SELECT COALESCE(d.safe_response,c.safe_response),c.signed_request,c.device_public_key,c.device_fingerprint FROM p11.rental_cleanup_reports c LEFT JOIN p11.rental_cleanup_decisions d ON d.report_id=c.id WHERE c.session_id=$1 ORDER BY c.submitted_session_version DESC LIMIT 1`, id).Scan(&raw, &signed, &public, &fingerprint)
		if e == pgx.ErrNoRows {
			return fault.New(fault.NotFound, "Original cleanup has not been reported")
		}
		if e != nil {
			return e
		}
		var assertion rentalaccess.CleanupWrite
		verifier, ve := devicecontrol.PublicKey(public)
		if strictjson.Decode(signed, &assertion, 4096) != nil || ve != nil || outbox.Digest(verifier) != fingerprint || rentalaccess.VerifyCleanup(verifier, cleanupScope(r.Session), assertion) != nil {
			return fault.New(fault.Unavailable, "Original retained cleanup signature requires recovery")
		}
		result, e = rentalaccess.DecodeCleanupReceipt(raw, cleanupScope(r.Session), assertion)
		if e != nil {
			return fault.New(fault.Unavailable, "Original cleanup status requires recovery")
		}
		return nil
	})
	return result, e
}
