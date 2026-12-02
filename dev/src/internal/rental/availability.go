package rental

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const MaximumAvailabilityCandidates = 65536

// CandidateResult is receipt only. No duration is independently accepted here.
type CandidateResult struct {
	Receipt  av.Receipt
	Replayed bool
}

func (s *Service) verifyAvailabilityTx(ctx context.Context, tx pgx.Tx, record sessionRecord, report av.Report, public ed25519.PublicKey) error {
	v, c := record.Session, report.Control
	if report.Scope != cleanupScope(v) || report.Verify(public, s.readyVerifier) != nil {
		return fault.New(fault.Forbidden, "Original device interval and platform control signatures required")
	}
	begin, _ := rentalaccess.ReadyTimestamp(report.Begins)
	end, _ := rentalaccess.ReadyTimestamp(report.Ends)
	if v.Started.IsZero() || begin.Before(v.Started) || end.After(v.HardDeadline) {
		return fault.New(fault.Conflict, "Sampled interval exceeds original rental lifetime")
	}
	if v.DeviceReady == nil {
		return fault.New(fault.Conflict, "Original prepared device archive required")
	}
	var observation string
	if e := tx.QueryRow(ctx, `SELECT id FROM p11.rental_readiness_observations WHERE session_id=$1 AND connection_evidence_id=$2 AND readiness_evidence_id=$3 AND evidence_type='RENTAL_DEVICE_READY'`, v.ID, v.DeviceReady.Connection, v.DeviceReady.Readiness).Scan(&observation); e != nil {
		return e
	}
	prepared, e := s.loadReadinessTx(ctx, tx, observation)
	if e != nil {
		return e
	}
	if e = s.verifyReadyBundleTx(ctx, tx, record, prepared.Bundle, prepared.Source); e != nil {
		return e
	}
	sampled := prepared.Bundle.Reply
	if sampled.LocalGeneration != report.Local || sampled.PhysicalHash != report.PhysicalHash || sampled.ApprovalHash != report.ApprovalHash || prepared.Source.DevicePublicKey != base64.RawURLEncoding.EncodeToString(public) {
		return fault.New(fault.Conflict, "Candidate must bind original independently observed prepared device")
	}
	var reviewed bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_readiness_actions WHERE observation_id=$1 AND decision='APPROVED' AND created_at<=$2)`, observation, begin).Scan(&reviewed); e != nil {
		return e
	}
	if !reviewed {
		return fault.New(fault.Conflict, "Original device preparation was not reviewed before candidate")
	}
	var controlRaw, grantRaw []byte
	var digest string
	var grantVersion int64
	var expires time.Time
	var revoked *time.Time
	e = tx.QueryRow(ctx, `SELECT h.reply_raw,g.safe_claims,g.digest,g.authority_session_version,g.expires_at,g.revoked_at FROM p11.rental_control_history h JOIN p11.rental_access_grants g ON g.id=h.grant_id WHERE h.grant_id=$1 AND h.sequence=$2::bigint AND h.session_id=$3 AND h.decision='ALLOW' AND g.authority_profile=$4 AND g.subject_id=$5 FOR SHARE OF g`, c.Grant, c.Sequence, v.ID, rentalaccess.Profile, v.Contract.Buyer).Scan(&controlRaw, &grantRaw, &digest, &grantVersion, &expires, &revoked)
	if e == pgx.ErrNoRows {
		return fault.New(fault.Conflict, "Original archived ALLOW and grant required")
	}
	if e != nil {
		return e
	}
	raw, _ := json.Marshal(c)
	var m rentalaccess.Metadata
	if !bytes.Equal(raw, controlRaw) || strictjson.Decode(grantRaw, &m, 8192) != nil {
		return fault.New(fault.Unavailable, "Original control or grant archive requires recovery")
	}
	g := m.Claims
	if m.Profile != rentalaccess.Profile || m.KeyID != c.KeyID || m.Digest != digest || digest != c.GrantDigest || g.Issuer != s.issuer || g.Profile != rentalaccess.Profile || g.ID != c.Grant || g.Subject != v.Contract.Buyer || g.Audience != v.Contract.Device || g.Order != v.Contract.Order || g.Session != v.ID || g.Seller != v.Contract.Seller || g.Device != v.Contract.Device || g.Resource != v.Contract.Resource || g.Generation != v.Generation || g.Terms != c.Terms || g.TermsHash != c.TermsHash || g.Environment != v.Contract.Environment || g.EnvironmentHash != c.EnvironmentHash || g.Manifest != v.Contract.Manifest || g.ManifestHash != c.ManifestHash || g.HardDeadline != c.HardDeadline || g.Mode != "GPU_RENTAL" || g.Privacy != "STANDARD" || !expires.Equal(time.Unix(g.Expires, 0).UTC()) || begin.Before(time.Unix(g.Issued, 0)) || begin.Before(time.Unix(g.NotBefore, 0)) || end.After(expires) {
		return fault.New(fault.Conflict, "Original historical interval grant bounds differ")
	}
	invoke := false
	for _, scope := range g.Scopes {
		if scope == "INVOKE" {
			invoke = true
		}
	}
	if !invoke {
		return fault.New(fault.Conflict, "Original invocation scope required for candidate interval")
	}
	// Grant/session state may have changed after the interval. Resolve the
	// immutable state at grant issue, never manufacture current authority from it.
	var stateRaw []byte
	if e = tx.QueryRow(ctx, `SELECT state_raw FROM p11.rental_session_history WHERE session_id=$1 AND version=$2`, v.ID, grantVersion).Scan(&stateRaw); e != nil {
		return e
	}
	var issued Session
	if strictjson.Decode(stateRaw, &issued, 65536) != nil || issued.ID != v.ID || issued.Version != grantVersion || cleanupScope(issued) != report.Scope || issued.HardDeadline.UTC().Format(time.RFC3339Nano) != c.HardDeadline || issued.State != "ACTIVE" || issued.Generation != v.Generation || issued.TermsHash != c.TermsHash || strconv.FormatInt(issued.Terms, 10) != c.Terms || issued.Started.IsZero() || begin.Before(issued.Started) || end.After(issued.HardDeadline) {
		return fault.New(fault.Unavailable, "Original active grant snapshot requires recovery")
	}
	_ = revoked // Historical receipt reads do not gain current invocation authority.
	return nil
}

// New admission checks current frozen cutoffs. Historical reads and exact-key
// receipt recovery preserve already received candidates when later facts change.
func availabilityBoundsTx(ctx context.Context, tx pgx.Tx, v Session, r av.Report) error {
	end, _ := rentalaccess.ReadyTimestamp(r.Ends)
	if !v.Stopped.IsZero() && end.After(v.Stopped) {
		return fault.New(fault.Conflict, "Candidate crosses original stop cutoff")
	}
	var valid bool
	e := tx.QueryRow(ctx, `SELECT (g.revoked_at IS NULL OR g.revoked_at>=$4) AND NOT EXISTS(SELECT 1 FROM p11.rental_control_history h WHERE h.session_id=$1 AND h.grant_id=$2 AND h.sequence>$3::bigint AND h.decision='STOP' AND h.issued_at<$4) FROM p11.rental_access_grants g WHERE g.id=$2 AND g.session_id=$1`, v.ID, r.Control.Grant, r.Control.Sequence, end).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return fault.New(fault.Conflict, "Candidate crosses original revoke or STOP")
	}
	return nil
}
func (s *Service) RecordAvailability(ctx context.Context, p identity.Principal, session string, report av.Report, key string) (CandidateResult, error) {
	var result CandidateResult
	if e := s.configured(); e != nil {
		return result, e
	}
	if !ids.Valid(session) || report.Scope.Session != session || p.Kind != identity.Device || p.Require("device:rental", "") != nil {
		return result, fault.New(fault.Invalid, "Original signed device interval required")
	}
	if _, e := report.Message(); e != nil {
		return result, fault.New(fault.Invalid, "Bounded original sampled interval required")
	}
	command, e := command(p, "recordRentalAvailability", session, key, report)
	if e != nil {
		return result, e
	}
	if len(command.Request) > av.MaximumBytes {
		return result, fault.New(fault.Invalid, "Bounded candidate report required")
	}
	var record sessionRecord
	var publicText string
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, command, func(tx pgx.Tx) error {
		if e := s.authorizeSession(ctx, p, session, "device:rental", true)(tx); e != nil {
			return e
		}
		order, e := lockSessionOrder(ctx, tx, session, p, false)
		if e != nil {
			return e
		}
		record, e = loadSessionTx(ctx, tx, session, order)
		if e != nil {
			return e
		}
		var fingerprint, profile string
		if e = tx.QueryRow(ctx, `SELECT device_public_key,auth_key_digest,identity_profile FROM p11.devices WHERE id=$1 AND seller_id=$2 FOR SHARE`, p.DeviceID, p.UserID).Scan(&publicText, &fingerprint, &profile); e != nil {
			return e
		}
		public, e := devicecontrol.PublicKey(publicText)
		if e != nil || profile != devicecontrol.KeyProfile || outbox.Digest(public) != fingerprint || fingerprint != p.DeviceFingerprint {
			return fault.New(fault.Forbidden, "Current original signed device identity required")
		}
		return s.verifyAvailabilityTx(ctx, tx, record, report, public)
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		var originalKey, originalDigest string
		var safe []byte
		e := tx.QueryRow(ctx, `SELECT key_digest,report_digest,safe_response FROM p11.rental_availability_reports WHERE interval_id=$1 OR (session_id=$2 AND sequence=$3::bigint)`, report.ID, session, report.Sequence).Scan(&originalKey, &originalDigest, &safe)
		if e == nil {
			if originalKey != outbox.Digest([]byte(key)) || originalDigest != outbox.Digest(command.Request) {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Original candidate ID/sequence cannot change its key or body")
			}
			return outbox.StoredResult{Reference: report.ID, Body: safe, HTTPStatus: 200, Replayed: true}, nil
		}
		if e != pgx.ErrNoRows {
			return outbox.StoredResult{}, e
		}
		if e = availabilityBoundsTx(ctx, tx, record.Session, report); e != nil {
			return outbox.StoredResult{}, e
		}
		var previousRaw []byte
		e = tx.QueryRow(ctx, `SELECT report_raw FROM p11.rental_availability_reports WHERE session_id=$1 ORDER BY sequence DESC LIMIT 1`, session).Scan(&previousRaw)
		var previous *av.Report
		if e == nil {
			old, decodeErr := av.Decode(previousRaw)
			if decodeErr != nil {
				return outbox.StoredResult{}, fault.New(fault.Unavailable, "Original candidate high water requires recovery")
			}
			previous = &old
		} else if e != pgx.ErrNoRows {
			return outbox.StoredResult{}, e
		}
		if !av.Follows(previous, report) {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original nonoverlapping candidate chain required")
		}
		var reused bool
		var captures int
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_availability_reports WHERE session_id=$1 AND capture_id=$2),count(DISTINCT capture_id) FROM p11.rental_availability_reports WHERE session_id=$1`, session, report.Capture).Scan(&reused, &captures); e != nil {
			return outbox.StoredResult{}, e
		}
		if previous != nil && previous.Capture != report.Capture && reused || !reused && captures >= 64 {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original candidate capture identity cannot rewind")
		}
		var received time.Time
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&received); e != nil {
			return outbox.StoredResult{}, e
		}
		begin, _ := rentalaccess.ReadyTimestamp(report.Begins)
		end, _ := rentalaccess.ReadyTimestamp(report.Ends)
		if end.After(received) {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Future candidate interval refused")
		}
		receipt := av.Receipt{Profile: av.ReceiptProfile, ID: report.ID, Session: session, Sequence: report.Sequence, ReportHash: outbox.Digest(command.Request), State: "CLAIMED", Received: received.UTC().Format(time.RFC3339Nano)}
		safe, _ = json.Marshal(receipt)
		if _, e = tx.Exec(ctx, `INSERT INTO p11.availability_intervals(id,session_id,sequence,resource_lock_generation,begins_at,ends_at,duration_ms,local_monotonic_begin,local_monotonic_end,state,evidence_hash,created_at,authority_profile) VALUES($1,$2,$3::bigint,$4::bigint,$5,$6,$7,$8::bigint,$9::bigint,'CLAIMED',$10,$11,'P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1')`, report.ID, session, report.Sequence, report.Scope.Generation, begin, end, end.Sub(begin).Milliseconds(), report.MonotonicBeginUS, report.MonotonicEndUS, receipt.ReportHash, received); e != nil {
			return outbox.StoredResult{}, e
		}
		event := ids.New("event")
		payload, _ := json.Marshal(map[string]any{"interval_id": report.ID, "session_id": session, "sequence": report.Sequence, "report_sha256": receipt.ReportHash, "state": "CLAIMED", "billable_confirmed": false, "budget_released": false})
		if _, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_AVAILABILITY',$2,1,'RentalAvailabilityClaimed','1.0',$3,'PENDING')`, event, report.ID, payload); e != nil {
			return outbox.StoredResult{}, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.rental_availability_reports(interval_id,session_id,sequence,capture_id,local_generation,report_raw,report_digest,previous_digest,device_public_key,control_grant_id,control_sequence,key_digest,safe_response,event_id,received_at) VALUES($1,$2,$3::bigint,$4,$5::bigint,$6,$7,$8,$9,$10,$11::bigint,$12,$13,$14,$15)`, report.ID, session, report.Sequence, report.Capture, report.Local, command.Request, receipt.ReportHash, report.PreviousHash, publicText, report.Control.Grant, report.Control.Sequence, outbox.Digest([]byte(key)), safe, event, received); e != nil {
			return outbox.StoredResult{}, e
		}
		return outbox.StoredResult{Reference: report.ID, Body: safe, HTTPStatus: 200}, nil
	})
	if e != nil {
		return result, e
	}
	result.Receipt, e = av.DecodeReceipt(stored.Body, report)
	if e != nil {
		return CandidateResult{}, fault.New(fault.Unavailable, "Original claimed receipt requires recovery")
	}
	result.Replayed = stored.Replayed
	return result, nil
}
