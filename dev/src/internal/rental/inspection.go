package rental

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/client/protocol/rentalinspection"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const InspectionViewProfile = "P11_RENTAL_CLEANUP_INSPECTION_VIEW_1"

type InspectionView struct {
	Profile          string                     `json:"profile_id"`
	ID               string                     `json:"inspection_id"`
	Session          string                     `json:"session_id"`
	Report           string                     `json:"report_id"`
	Evidence         string                     `json:"evidence_id"`
	Version          int64                      `json:"version"`
	State            string                     `json:"state"`
	BundleDigest     string                     `json:"bundle_digest"`
	Statement        rentalinspection.Statement `json:"statement"`
	Artifact         rentalinspection.Artifact  `json:"artifact"`
	Witnesses        []rentalinspection.Witness `json:"witnesses"`
	Source           rentalinspection.Source    `json:"source"`
	SourceCurrent    bool                       `json:"source_current"`
	SubmittedBy      string                     `json:"submitted_by"`
	ReviewedBy       string                     `json:"reviewed_by,omitempty"`
	Updated          time.Time                  `json:"updated_at"`
	PhysicalReleased bool                       `json:"physical_released"`
	BudgetReleased   bool                       `json:"budget_released"`
	Replayed         bool                       `json:"-"`
}
type InspectionReviewWrite struct {
	Expected          int64  `json:"expected_version"`
	BundleDigest      string `json:"bundle_digest"`
	Decision          string `json:"decision"`
	Reason            string `json:"reason_code"`
	WitnessesReviewed bool   `json:"witnesses_reviewed"`
}

func (in InspectionReviewWrite) validate(revoke bool) error {
	if in.Expected < 1 || in.Expected >= 2147483647 || !isSHA(in.BundleDigest) {
		return fault.New(fault.Invalid, "Original inspection version and digest required")
	}
	if revoke {
		if in.Decision == "REVOKED" && !in.WitnessesReviewed && (in.Reason == "EVIDENCE_WITHDRAWN" || in.Reason == "WITNESS_INTEGRITY_UNRESOLVED") {
			return nil
		}
	} else {
		if in.Decision == "APPROVED" && in.Reason == "INDEPENDENT_PHYSICAL_CHECK_CONFIRMED" && in.WitnessesReviewed {
			return nil
		}
		if in.Decision == "REJECTED" && !in.WitnessesReviewed && (in.Reason == "INSUFFICIENT_WITNESSES" || in.Reason == "SCOPE_MISMATCH" || in.Reason == "SOURCE_UNAVAILABLE") {
			return nil
		}
	}
	return fault.New(fault.Invalid, "Explicit independent inspection decision required")
}
func mustInspectionTime(value string) time.Time { t, _ := rentalinspection.Timestamp(value); return t }
func inspectionWitnesses(b rentalinspection.Bundle) []rentalinspection.Witness {
	out := make([]rentalinspection.Witness, 0, len(b.WitnessesUTF8))
	for _, text := range b.WitnessesUTF8 {
		var w rentalinspection.Witness
		if strictjson.Decode([]byte(text), &w, 4096) != nil {
			return nil
		}
		out = append(out, w)
	}
	return out
}
func isSHA(v string) bool {
	if len(v) != 64 {
		return false
	}
	for _, c := range v {
		if c < '0' || c > '9' && c < 'a' || c > 'f' {
			return false
		}
	}
	return true
}

func (s *Service) inspectionActorTx(ctx context.Context, tx pgx.Tx, p identity.Principal, session, scope string) (originalOrder, error) {
	if e := identity.RequireRoleTx(ctx, tx, p, scope, "OPERATOR", true); e != nil {
		return originalOrder{}, e
	}
	var order, buyer, seller string
	e := tx.QueryRow(ctx, `SELECT order_id,buyer_id,seller_id FROM p11.rental_authority_contexts WHERE session_id=$1`, session).Scan(&order, &buyer, &seller)
	if e == pgx.ErrNoRows {
		return originalOrder{}, fault.New(fault.NotFound, "Original rental not found")
	}
	if e != nil {
		return originalOrder{}, e
	}
	if p.UserID == buyer || p.UserID == seller {
		return originalOrder{}, fault.New(fault.Forbidden, "Independent cleanup inspection actor required")
	}
	return lockOrder(ctx, tx, order, "")
}
func inspectionPeopleTx(ctx context.Context, tx pgx.Tx, source rentalinspection.Source, scope rentalinspection.Scope, now time.Time) error {
	people := []string{source.Observer, source.ApprovedBy}
	sort.Strings(people)
	for _, person := range people {
		if person == scope.Original.Buyer || person == scope.Original.Seller {
			return fault.New(fault.Forbidden, "Independent inspection provenance required")
		}
		var id string
		e := tx.QueryRow(ctx, `SELECT u.id FROM p11.users u JOIN p11.role_grants g ON g.user_id=u.id AND g.role_code='OPERATOR' AND g.scope_ref='self' WHERE u.id=$1 AND u.state='ACTIVE' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>$2) ORDER BY g.id LIMIT 1 FOR SHARE OF u,g`, person, now).Scan(&id)
		if e == pgx.ErrNoRows {
			return fault.New(fault.Conflict, "Current independent observer and provisioner roles required")
		}
		if e != nil {
			return e
		}
	}
	return nil
}
func (s *Service) inspectionSource(sourceID, keyID, digest string) (rentalinspection.Source, error) {
	source, ok := s.inspectionSources[rentalinspection.SourceKey(sourceID, keyID)]
	if !ok || source.Digest() != digest {
		return source, fault.New(fault.Conflict, "Independently configured original inspection source required")
	}
	return source, nil
}
func (s *Service) currentInspectionSourceTx(ctx context.Context, tx pgx.Tx, source rentalinspection.Source, scope rentalinspection.Scope, now time.Time, insert bool) error {
	configured, e := s.inspectionSource(source.ID, source.KeyID, source.Digest())
	if e != nil {
		return e
	}
	if configured != source || source.Matches(scope, now) != nil {
		return fault.New(fault.Conflict, "Current original inspection source required")
	}
	var deviceKey bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.devices WHERE device_public_key=$1)`, source.PublicKey).Scan(&deviceKey); e != nil {
		return e
	}
	if deviceKey {
		return fault.New(fault.Conflict, "Inspection signer must be independent of device control identities")
	}
	if e = inspectionPeopleTx(ctx, tx, source, scope, now); e != nil {
		return e
	}
	raw, _ := json.Marshal(source)
	if insert {
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_cleanup_inspection_sources(source_digest,source_id,key_id,observer_id,provisioned_by,resource_id,kernel_environment_digest,public_key,source_raw,valid_from,valid_until) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(source_digest) DO NOTHING`, source.Digest(), source.ID, source.KeyID, source.Observer, source.ApprovedBy, source.Resource, source.EnvironmentHash, source.PublicKey, raw, mustInspectionTime(source.ValidFrom), mustInspectionTime(source.ValidUntil))
		if e != nil {
			return e
		}
	}
	var stored []byte
	var revoked bool
	e = tx.QueryRow(ctx, `SELECT source_raw FROM p11.rental_cleanup_inspection_sources WHERE source_digest=$1 FOR SHARE`, source.Digest()).Scan(&stored)
	if e == pgx.ErrNoRows {
		return fault.New(fault.Conflict, "Original inspection source is not registered")
	}
	if e != nil {
		return e
	}
	// A separate READ COMMITTED statement after the source lock observes a
	// revocation that committed while this command was waiting for that lock.
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_cleanup_inspection_source_revocations WHERE source_digest=$1)`, source.Digest()).Scan(&revoked); e != nil {
		return e
	}
	if revoked || !bytes.Equal(stored, raw) {
		return fault.New(fault.Conflict, "Original inspection source revoked or changed")
	}
	return nil
}
func inspectionScope(v Session, report CleanupView) rentalinspection.Scope {
	return rentalinspection.Scope{Original: cleanupScope(v), Report: report.ID, ReportDigest: report.ReportDigest, CleanupHash: report.ManifestHash, ReportedAt: report.Created.UTC().Format(time.RFC3339Nano)}
}
func cleanupInspectionReportTx(ctx context.Context, tx pgx.Tx, r sessionRecord, reportID string, current bool) (CleanupView, error) {
	var raw, signed []byte
	var public, fingerprint string
	e := tx.QueryRow(ctx, `SELECT safe_response,signed_request,device_public_key,device_fingerprint FROM p11.rental_cleanup_reports WHERE id=$1 AND session_id=$2 FOR SHARE`, reportID, r.Session.ID).Scan(&raw, &signed, &public, &fingerprint)
	if e == pgx.ErrNoRows {
		return CleanupView{}, fault.New(fault.NotFound, "Original cleanup report not found")
	}
	if e != nil {
		return CleanupView{}, e
	}
	var assertion rentalaccess.CleanupWrite
	key, ke := devicecontrol.PublicKey(public)
	if ke != nil || strictjson.Decode(signed, &assertion, 4096) != nil || outbox.Digest(key) != fingerprint || rentalaccess.VerifyCleanup(key, cleanupScope(r.Session), assertion) != nil {
		return CleanupView{}, fault.New(fault.Unavailable, "Original retained cleanup signature requires recovery")
	}
	report, e := rentalaccess.DecodeCleanupReceipt(raw, cleanupScope(r.Session), assertion)
	if e != nil {
		return report, fault.New(fault.Unavailable, "Original retained cleanup receipt requires recovery")
	}
	if current && (r.Session.State != "CLEANING" || r.Session.Cleanup != "PENDING" || r.Session.Version != report.Session.Version) {
		return report, fault.New(fault.Conflict, "Current pending original cleanup report required")
	}
	return report, nil
}

// validate authenticates all immutable receipt fields against the retained
// signed manual record, not just an ID or a mutable evidence status.
func (v InspectionView) validate() error {
	if v.Profile != InspectionViewProfile || !ids.Valid(v.ID) || !ids.Valid(v.Evidence) || v.ID != v.Statement.ID || v.Session != v.Statement.Scope.Original.Session || v.Report != v.Statement.Scope.Report || v.SubmittedBy != v.Statement.Observer || v.Source.Observer != v.SubmittedBy || v.PhysicalReleased || v.BudgetReleased || v.Updated.IsZero() {
		return rentalinspection.ErrInspection
	}
	b := rentalinspection.Bundle{Statement: v.Statement}
	raw, e := json.Marshal(v.Artifact)
	if e != nil {
		return e
	}
	b.ArtifactUTF8 = string(raw)
	for _, w := range v.Witnesses {
		raw, e := json.Marshal(w)
		if e != nil {
			return e
		}
		b.WitnessesUTF8 = append(b.WitnessesUTF8, string(raw))
	}
	if _, e = b.Verify(v.Source); e != nil {
		return e
	}
	wire, e := json.Marshal(b)
	if e != nil || len(wire) > rentalinspection.MaximumBundleBytes || outbox.Digest(wire) != v.BundleDigest {
		return rentalinspection.ErrInspection
	}
	if v.Updated.Before(mustInspectionTime(v.Statement.ObservedAt)) {
		return rentalinspection.ErrInspection
	}
	original := v.Statement.Scope.Original
	switch v.State {
	case "PENDING":
		if v.Version != 1 || v.ReviewedBy != "" {
			return rentalinspection.ErrInspection
		}
	case "APPROVED", "REJECTED":
		if v.Version != 2 || !ids.Valid(v.ReviewedBy) {
			return rentalinspection.ErrInspection
		}
	case "REVOKED":
		if v.Version != 3 || !ids.Valid(v.ReviewedBy) {
			return rentalinspection.ErrInspection
		}
	default:
		return rentalinspection.ErrInspection
	}
	if v.ReviewedBy != "" && (v.ReviewedBy == v.Source.Observer || v.ReviewedBy == v.Source.ApprovedBy || v.ReviewedBy == original.Buyer || v.ReviewedBy == original.Seller) {
		return rentalinspection.ErrInspection
	}
	if v.State == "APPROVED" && !v.Artifact.Clear() {
		return rentalinspection.ErrInspection
	}
	return nil
}
func inspectionStored(v InspectionView, status int) (outbox.StoredResult, error) {
	if e := v.validate(); e != nil {
		return outbox.StoredResult{}, fault.New(fault.Unavailable, "Original signed inspection receipt requires recovery")
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return outbox.StoredResult{}, e
	}
	if len(raw) > 32768 {
		return outbox.StoredResult{}, fault.New(fault.Invalid, "Bounded original inspection receipt required")
	}
	return outbox.StoredResult{Reference: v.ID, HTTPStatus: status, Body: raw}, nil
}
func inspectionDecoded(result outbox.StoredResult, e error) (InspectionView, error) {
	var v InspectionView
	if e != nil {
		return v, e
	}
	if strictjson.Decode(result.Body, &v, 32768) != nil || v.validate() != nil {
		return v, fault.New(fault.Unavailable, "Original inspection receipt requires recovery")
	}
	v.Replayed = result.Replayed
	return v, nil
}
func inspectionEventTx(ctx context.Context, tx pgx.Tx, v InspectionView, actor, action, reason string) error {
	payload, e := json.Marshal(map[string]any{"inspection_id": v.ID, "session_id": v.Session, "report_id": v.Report, "evidence_id": v.Evidence, "version": v.Version, "state": v.State, "actor_id": actor, "action": action, "reason_code": reason, "bundle_digest": v.BundleDigest})
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_CLEANUP_INSPECTION',$2,$3,$4,'1.0',$5,'PENDING')`, ids.New("evt"), v.ID, v.Version, "RentalCleanupInspection"+action, payload)
	return e
}

// SubmitCleanupInspection authenticates a manual inspector's declared physical
// observations. It creates PENDING evidence only, never an independent approval.
func (s *Service) SubmitCleanupInspection(ctx context.Context, p identity.Principal, session string, bundle rentalinspection.Bundle, key string) (InspectionView, error) {
	if e := s.configured(); e != nil {
		return InspectionView{}, e
	}
	st := bundle.Statement
	if !ids.Valid(session) || st.Scope.Original.Session != session || p.UserID != st.Observer {
		return InspectionView{}, fault.New(fault.Invalid, "Original observer inspection required")
	}
	source, e := s.inspectionSource(st.Source, st.KeyID, st.SourceDigest)
	if e != nil {
		return InspectionView{}, e
	}
	artifact, e := bundle.Verify(source)
	if e != nil {
		return InspectionView{}, fault.New(fault.Invalid, "Original signed bounded inspection artifact required")
	}
	c, e := command(p, "submitRentalCleanupInspection", session, key, bundle)
	if e != nil {
		return InspectionView{}, e
	}
	if len(c.Request) > rentalinspection.MaximumBundleBytes {
		return InspectionView{}, fault.New(fault.Invalid, "Bounded inspection bundle required")
	}
	var original sessionRecord
	var report CleanupView
	var now time.Time
	result, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, c, func(tx pgx.Tx) error {
		order, e := s.inspectionActorTx(ctx, tx, p, session, "rental:cleanup:inspect")
		if e != nil {
			return e
		}
		original, e = loadSessionTx(ctx, tx, session, order)
		if e != nil {
			return e
		}
		report, e = cleanupInspectionReportTx(ctx, tx, original, st.Scope.Report, false)
		if e != nil {
			return e
		}
		if st.Scope != inspectionScope(original.Session, report) {
			return fault.New(fault.Conflict, "Inspection changed original cleanup report scope")
		}
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return e
		}
		observed, _ := rentalinspection.Timestamp(st.ObservedAt)
		until, _ := rentalinspection.Timestamp(st.ValidUntil)
		if observed.After(now) || !now.Before(until) {
			return fault.New(fault.Conflict, "Current bounded inspection observation required")
		}
		return s.currentInspectionSourceTx(ctx, tx, source, st.Scope, now, true)
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		v := original.Session
		if v.State != "CLEANING" || v.Version != report.Session.Version {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original pending cleanup report required")
		}
		var duplicate bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_cleanup_inspections WHERE id=$1)`, st.ID).Scan(&duplicate); e != nil {
			return outbox.StoredResult{}, e
		}
		if duplicate {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Inspection identity cannot change its original submission key")
		}
		var count int
		if e := tx.QueryRow(ctx, `SELECT count(*) FROM p11.rental_cleanup_inspections WHERE report_id=$1`, report.ID).Scan(&count); e != nil {
			return outbox.StoredResult{}, e
		}
		if count >= 32 {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original cleanup inspection capacity reached")
		}
		view := InspectionView{Profile: InspectionViewProfile, ID: st.ID, Session: session, Report: report.ID, Evidence: ids.New("rcevidence"), Version: 1, State: "PENDING", BundleDigest: outbox.Digest(c.Request), Statement: st, Artifact: artifact, Witnesses: inspectionWitnesses(bundle), Source: source, SourceCurrent: true, SubmittedBy: p.UserID, Updated: now}
		scope, _ := json.Marshal(rentalinspection.InspectionScopeSnapshot(st.Scope, st.ID, source.Digest()))
		_, e := tx.Exec(ctx, `INSERT INTO p11.evidence(id,evidence_type,seller_id,device_id,content_ref,digest,scope_snapshot,decision,reviewed_by,valid_from,valid_until,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,'PENDING',NULL,$8,$9,$10)`, view.Evidence, st.Kind, v.Contract.Seller, v.Contract.Device, "P11_RENTAL_INSPECTION:"+st.ID, st.ArtifactHash, scope, mustInspectionTime(st.ObservedAt), mustInspectionTime(st.ValidUntil), now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		safe, _ := json.Marshal(view)
		artifactRaw := []byte(bundle.ArtifactUTF8)
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_cleanup_inspections(id,session_id,report_id,evidence_id,source_digest,observer_id,evidence_type,bundle_raw,bundle_digest,artifact_raw,artifact_sha256,all_clear,observed_at,valid_until,submitted_by,submitted_at,key_digest,request_digest,safe_response) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`, view.ID, session, report.ID, view.Evidence, source.Digest(), source.Observer, st.Kind, c.Request, view.BundleDigest, artifactRaw, st.ArtifactHash, artifact.Clear(), mustInspectionTime(st.ObservedAt), mustInspectionTime(st.ValidUntil), p.UserID, now, outbox.Digest([]byte(key)), outbox.Digest(c.Request), safe)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if e = inspectionEventTx(ctx, tx, view, p.UserID, "Submitted", ""); e != nil {
			return outbox.StoredResult{}, e
		}
		return inspectionStored(view, 200)
	})
	v, e := inspectionDecoded(result, e)
	if e == nil && (v.ID != st.ID || v.Statement != st || v.BundleDigest != outbox.Digest(c.Request)) {
		return InspectionView{}, fault.New(fault.Unavailable, "Original inspection submission receipt mismatch")
	}
	return v, e
}

func (s *Service) loadInspectionTx(ctx context.Context, tx pgx.Tx, id string) (InspectionView, error) {
	var raw, sourceRaw, bundleRaw []byte
	var currentState string
	var reviewed *string
	var version int64
	var updated time.Time
	var revoked bool
	e := tx.QueryRow(ctx, `SELECT COALESCE((SELECT safe_response FROM p11.rental_cleanup_inspection_actions a WHERE a.inspection_id=i.id ORDER BY a.version DESC LIMIT 1),i.safe_response),e.decision,e.reviewed_by,COALESCE((SELECT max(version) FROM p11.rental_cleanup_inspection_actions a WHERE a.inspection_id=i.id),1),COALESCE((SELECT max(created_at) FROM p11.rental_cleanup_inspection_actions a WHERE a.inspection_id=i.id),i.submitted_at),s.source_raw,i.bundle_raw,EXISTS(SELECT 1 FROM p11.rental_cleanup_inspection_source_revocations r WHERE r.source_digest=i.source_digest) FROM p11.rental_cleanup_inspections i JOIN p11.evidence e ON e.id=i.evidence_id JOIN p11.rental_cleanup_inspection_sources s ON s.source_digest=i.source_digest WHERE i.id=$1 FOR UPDATE OF i`, id).Scan(&raw, &currentState, &reviewed, &version, &updated, &sourceRaw, &bundleRaw, &revoked)
	if e == pgx.ErrNoRows {
		return InspectionView{}, fault.New(fault.NotFound, "Original cleanup inspection not found")
	}
	if e != nil {
		return InspectionView{}, e
	}
	var v InspectionView
	var source rentalinspection.Source
	if strictjson.Decode(raw, &v, 32768) != nil || strictjson.Decode(sourceRaw, &source, 4096) != nil || v.ID != id || v.State != currentState || v.Version != version || v.Source != source || !v.Updated.Equal(updated) {
		return v, fault.New(fault.Unavailable, "Original inspection state requires recovery")
	}
	if reviewed != nil && v.ReviewedBy != *reviewed {
		return v, fault.New(fault.Unavailable, "Original inspection review identity mismatch")
	}
	bundle, be := rentalinspection.Decode(bundleRaw)
	if be != nil || outbox.Digest(bundleRaw) != v.BundleDigest {
		return v, fault.New(fault.Unavailable, "Retained inspection bundle requires recovery")
	}
	artifact, be := bundle.Verify(source)
	if be != nil || bundle.Statement != v.Statement {
		return v, fault.New(fault.Unavailable, "Retained inspection signature requires recovery")
	}
	a, _ := json.Marshal(artifact)
	b, _ := json.Marshal(v.Artifact)
	w1, _ := json.Marshal(inspectionWitnesses(bundle))
	w2, _ := json.Marshal(v.Witnesses)
	if !bytes.Equal(a, b) || !bytes.Equal(w1, w2) {
		return v, fault.New(fault.Unavailable, "Retained inspection witnesses require recovery")
	}
	configured, ok := s.inspectionSources[rentalinspection.SourceKey(source.ID, source.KeyID)]
	until, _ := rentalinspection.Timestamp(source.ValidUntil)
	from, _ := rentalinspection.Timestamp(source.ValidFrom)
	var now time.Time
	var people bool
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp(),(SELECT count(*)=2 FROM p11.users u WHERE u.id IN($1,$2) AND u.state='ACTIVE' AND EXISTS(SELECT 1 FROM p11.role_grants g WHERE g.user_id=u.id AND g.role_code='OPERATOR' AND g.scope_ref='self' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>clock_timestamp())))`, source.Observer, source.ApprovedBy).Scan(&now, &people); e != nil {
		return v, e
	}
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_cleanup_inspection_source_revocations WHERE source_digest=$1)`, source.Digest()).Scan(&revoked); e != nil {
		return v, e
	}
	v.SourceCurrent = ok && configured == source && !revoked && people && !now.Before(from) && now.Before(until)
	if v.validate() != nil {
		return v, fault.New(fault.Unavailable, "Retained inspection receipt mismatch")
	}
	return v, nil
}
func (s *Service) inspectionAuthorizedTx(ctx context.Context, tx pgx.Tx, p identity.Principal, id string) (sessionRecord, error) {
	var session string
	e := tx.QueryRow(ctx, `SELECT session_id FROM p11.rental_cleanup_inspections WHERE id=$1`, id).Scan(&session)
	if e == pgx.ErrNoRows {
		return sessionRecord{}, fault.New(fault.NotFound, "Original cleanup inspection not found")
	}
	if e != nil {
		return sessionRecord{}, e
	}
	scope := "rental:cleanup:review"
	if p.RequireUser(scope) != nil {
		scope = "rental:cleanup:inspect"
	}
	order, e := s.inspectionActorTx(ctx, tx, p, session, scope)
	if e != nil {
		return sessionRecord{}, e
	}
	return loadSessionTx(ctx, tx, session, order)
}
func (s *Service) GetCleanupInspection(ctx context.Context, p identity.Principal, id string) (InspectionView, error) {
	if e := s.configured(); e != nil {
		return InspectionView{}, e
	}
	if !ids.Valid(id) {
		return InspectionView{}, fault.New(fault.Invalid, "Original inspection required")
	}
	var view InspectionView
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		_, e := s.inspectionAuthorizedTx(ctx, tx, p, id)
		if e != nil {
			return e
		}
		view, e = s.loadInspectionTx(ctx, tx, id)
		return e
	})
	return view, e
}
func (s *Service) ReviewCleanupInspection(ctx context.Context, p identity.Principal, id string, in InspectionReviewWrite, key string, revoke bool) (InspectionView, error) {
	if e := s.configured(); e != nil {
		return InspectionView{}, e
	}
	if !ids.Valid(id) || in.validate(revoke) != nil {
		return InspectionView{}, fault.New(fault.Invalid, "Bounded original independent inspection decision required")
	}
	operation := "reviewRentalCleanupInspection"
	if revoke {
		operation = "revokeRentalCleanupInspection"
	}
	c, e := command(p, operation, id, key, in)
	if e != nil {
		return InspectionView{}, e
	}
	var original sessionRecord
	result, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, c, func(tx pgx.Tx) error {
		if e := identity.RequireRoleTx(ctx, tx, p, "rental:cleanup:review", "OPERATOR", true); e != nil {
			return e
		}
		var e error
		original, e = s.inspectionAuthorizedTx(ctx, tx, p, id)
		if e != nil {
			return e
		}
		view, e := s.loadInspectionTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if p.UserID == view.Statement.Observer || p.UserID == view.Source.ApprovedBy {
			return fault.New(fault.Forbidden, "Inspection review requires a different independent operator")
		}
		if in.Decision == "APPROVED" {
			if view.State == "REVOKED" || view.State == "REJECTED" {
				return fault.New(fault.Conflict, "Original inspection approval is no longer current; read its retained state")
			}
			var now time.Time
			if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
				return e
			}
			return s.currentInspectionSourceTx(ctx, tx, view.Source, view.Statement.Scope, now, false)
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		view, e := s.loadInspectionTx(ctx, tx, id)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if p.UserID == view.Statement.Observer || p.UserID == view.Source.ApprovedBy {
			return outbox.StoredResult{}, fault.New(fault.Forbidden, "Inspection review requires a different independent operator")
		}
		if view.Version != in.Expected || view.BundleDigest != in.BundleDigest || (!revoke && view.State != "PENDING") || (revoke && view.State != "APPROVED" && view.State != "REJECTED") {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Current original inspection state required")
		}
		var now time.Time
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return outbox.StoredResult{}, e
		}
		if in.Decision == "APPROVED" {
			report, e := cleanupInspectionReportTx(ctx, tx, original, view.Report, true)
			if e != nil {
				return outbox.StoredResult{}, e
			}
			if inspectionScope(original.Session, report) != view.Statement.Scope || !view.Artifact.Clear() {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Complete confirmed-clear original manual observations required")
			}
			if e = s.currentInspectionSourceTx(ctx, tx, view.Source, view.Statement.Scope, now, false); e != nil {
				return outbox.StoredResult{}, e
			}
			until, _ := rentalinspection.Timestamp(view.Statement.ValidUntil)
			if !now.Before(until) {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Inspection observation expired")
			}
			var bundleRaw []byte
			if e = tx.QueryRow(ctx, `SELECT bundle_raw FROM p11.rental_cleanup_inspections WHERE id=$1`, id).Scan(&bundleRaw); e != nil {
				return outbox.StoredResult{}, e
			}
			bundle, e := rentalinspection.Decode(bundleRaw)
			if e != nil {
				return outbox.StoredResult{}, e
			}
			if _, e = bundle.Verify(view.Source); e != nil {
				return outbox.StoredResult{}, fault.New(fault.Unavailable, "Retained inspection signature requires recovery")
			}
		}
		view.Version++
		view.State = in.Decision
		view.Updated = now
		if !revoke {
			view.ReviewedBy = p.UserID
		}
		response, _ := json.Marshal(view)
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_cleanup_inspection_actions(id,inspection_id,version,actor_id,decision,reason_code,witnesses_reviewed,bundle_digest,key_digest,request_digest,safe_response,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, ids.New("rciaction"), id, view.Version, p.UserID, in.Decision, in.Reason, in.WitnessesReviewed, view.BundleDigest, outbox.Digest([]byte(key)), outbox.Digest(c.Request), response, now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if revoke {
			_, e = tx.Exec(ctx, `UPDATE p11.evidence SET decision='REVOKED' WHERE id=$1`, view.Evidence)
		} else {
			_, e = tx.Exec(ctx, `UPDATE p11.evidence SET decision=$2,reviewed_by=$3 WHERE id=$1`, view.Evidence, in.Decision, p.UserID)
		}
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if e = inspectionEventTx(ctx, tx, view, p.UserID, in.Decision, in.Reason); e != nil {
			return outbox.StoredResult{}, e
		}
		return inspectionStored(view, 200)
	})
	v, e := inspectionDecoded(result, e)
	if e == nil && (v.ID != id || v.BundleDigest != in.BundleDigest || v.State != in.Decision || v.Version != in.Expected+1) {
		return InspectionView{}, fault.New(fault.Unavailable, "Original inspection decision receipt mismatch")
	}
	return v, e
}
