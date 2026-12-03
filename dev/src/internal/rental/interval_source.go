package rental

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/strictjson"
)

func (s *Service) intervalActorTx(ctx context.Context, tx pgx.Tx, p identity.Principal, session, scope, role string) (sessionRecord, error) {
	if e := identity.RequireRoleTx(ctx, tx, p, scope, role, true); e != nil {
		return sessionRecord{}, e
	}
	var order, buyer, seller string
	e := tx.QueryRow(ctx, `SELECT order_id,buyer_id,seller_id FROM p11.rental_authority_contexts WHERE session_id=$1`, session).Scan(&order, &buyer, &seller)
	if e == pgx.ErrNoRows {
		return sessionRecord{}, fault.New(fault.NotFound, "Original rental not found")
	}
	if e != nil {
		return sessionRecord{}, e
	}
	if p.UserID == buyer || p.UserID == seller {
		return sessionRecord{}, fault.New(fault.Forbidden, "Independent interval meter actor required")
	}
	original, e := lockOrder(ctx, tx, order, "")
	if e != nil {
		return sessionRecord{}, e
	}
	return loadSessionTx(ctx, tx, session, original)
}
func (s *Service) intervalReaderTx(ctx context.Context, tx pgx.Tx, p identity.Principal, session string) (sessionRecord, error) {
	var buyer, seller string
	e := tx.QueryRow(ctx, `SELECT buyer_id,seller_id FROM p11.rental_authority_contexts WHERE session_id=$1`, session).Scan(&buyer, &seller)
	if e == pgx.ErrNoRows {
		return sessionRecord{}, fault.New(fault.NotFound, "Original rental not found")
	}
	if e != nil {
		return sessionRecord{}, e
	}
	if p.UserID == buyer || p.UserID == seller {
		return s.availabilityReaderTx(ctx, tx, p, session)
	}
	if p.RequireUser("rental:meter:review") == nil {
		return s.intervalActorTx(ctx, tx, p, session, "rental:meter:review", "METER_REVIEWER")
	}
	if p.RequireUser("rental:meter:submit") == nil {
		return s.intervalActorTx(ctx, tx, p, session, "rental:meter:submit", "METER_AUTHORITY")
	}
	return s.availabilityReaderTx(ctx, tx, p, session)
}
func (s *Service) intervalSource(digest string) (rentalmeter.Source, error) {
	v, ok := s.meterSources[digest]
	if !ok || v.Validate() != nil || v.Digest() != digest {
		return v, fault.New(fault.Conflict, "Explicit independently approved interval source required")
	}
	return v, nil
}

// People and key-purpose checks apply before qualification exists as well as
// while consuming it. They do not create an approval or measurement fact.
func (s *Service) intervalSourcePeopleTx(ctx context.Context, tx pgx.Tx, source rentalmeter.Source, scope rentalaccess.CleanupScope) error {
	configured, e := s.intervalSource(source.Digest())
	if e != nil || configured != source || source.Resource != scope.Resource || source.EnvironmentHash != scope.EnvironmentHash {
		return fault.New(fault.Conflict, "Original configured meter scope required")
	}
	people := []struct{ id, role string }{{source.Authority, "METER_AUTHORITY"}, {source.Reviewer, "METER_REVIEWER"}}
	sort.Slice(people, func(i, j int) bool { return people[i].id < people[j].id })
	for _, person := range people {
		if person.id == scope.Buyer || person.id == scope.Seller {
			return fault.New(fault.Forbidden, "Independent source qualification actors required")
		}
		var id string
		e = tx.QueryRow(ctx, `SELECT u.id FROM p11.users u JOIN p11.role_grants g ON g.user_id=u.id WHERE u.id=$1 AND u.state='ACTIVE' AND g.role_code=$2 AND g.scope_ref='self' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>clock_timestamp()) ORDER BY g.id LIMIT 1 FOR SHARE OF u,g`, person.id, person.role).Scan(&id)
		if e == pgx.ErrNoRows {
			return fault.New(fault.Conflict, "Current independent qualification roles required")
		}
		if e != nil {
			return e
		}
	}
	var device string
	if e = tx.QueryRow(ctx, `SELECT id FROM p11.devices WHERE id=$1 AND seller_id=$2 FOR SHARE`, scope.Device, scope.Seller).Scan(&device); e != nil {
		return e
	}
	var valid bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.resources r JOIN p11.devices d ON d.id=r.device_id AND d.seller_id=r.seller_id WHERE r.id=$1 AND r.id=$2 AND r.device_id=$3 AND r.seller_id=$4 AND d.identity_profile='ED25519_DEVICE_1' AND d.device_public_key=$5 AND d.state NOT IN('REVOKED','RETIRED','QUARANTINED')) AND NOT EXISTS(SELECT 1 FROM p11.devices WHERE device_public_key=$6)`, source.Resource, scope.Resource, scope.Device, scope.Seller, source.DevicePublicKey, source.PublicKey).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return fault.New(fault.Conflict, "Original device identity and distinct meter key required")
	}
	return nil
}

// Lock the approval row first; a separate statement after waiting observes the
// current revocation/roles/time. A joined pre-wait snapshot is not authoritative.
func (s *Service) intervalSourceTx(ctx context.Context, tx pgx.Tx, source rentalmeter.Source, scope rentalaccess.CleanupScope) error {
	configured, e := s.intervalSource(source.Digest())
	if e != nil || configured != source {
		return fault.New(fault.Conflict, "Current configured original interval source required")
	}
	if source.Resource != scope.Resource || source.EnvironmentHash != scope.EnvironmentHash || source.Authority == scope.Buyer || source.Authority == scope.Seller || source.Reviewer == scope.Buyer || source.Reviewer == scope.Seller {
		return fault.New(fault.Forbidden, "Independent original meter scope required")
	}
	people := []struct{ id, role string }{{source.Authority, "METER_AUTHORITY"}, {source.Reviewer, "METER_REVIEWER"}}
	sort.Slice(people, func(i, j int) bool { return people[i].id < people[j].id })
	for _, person := range people {
		var id string
		e = tx.QueryRow(ctx, `SELECT u.id FROM p11.users u JOIN p11.role_grants g ON g.user_id=u.id WHERE u.id=$1 AND u.state='ACTIVE' AND g.role_code=$2 AND g.scope_ref='self' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>clock_timestamp()) ORDER BY g.id LIMIT 1 FOR SHARE OF u,g`, person.id, person.role).Scan(&id)
		if e == pgx.ErrNoRows {
			return fault.New(fault.Conflict, "Current independent meter authority and reviewer required")
		}
		if e != nil {
			return e
		}
	}
	var locked string
	e = tx.QueryRow(ctx, `SELECT id FROM p11.evidence WHERE id=$1 FOR SHARE`, source.Evidence).Scan(&locked)
	if e == pgx.ErrNoRows {
		return fault.New(fault.Conflict, "Independent interval source approval required")
	}
	if e != nil {
		return e
	}
	var evidenceRaw []byte
	var digest, reviewer, decision, kind string
	var from, until, now time.Time
	var seller, device *string
	e = tx.QueryRow(ctx, `SELECT scope_snapshot,digest,coalesce(reviewed_by,''),decision,evidence_type,valid_from,valid_until,seller_id,device_id,clock_timestamp() FROM p11.evidence WHERE id=$1`, source.Evidence).Scan(&evidenceRaw, &digest, &reviewer, &decision, &kind, &from, &until, &seller, &device, &now)
	if e != nil {
		return e
	}
	var actual map[string]string
	expected := source.ApprovalScope()
	begin, _ := rentalaccess.ReadyTimestamp(source.ValidFrom)
	end, _ := rentalaccess.ReadyTimestamp(source.ValidUntil)
	if strictjson.Decode(evidenceRaw, &actual, 8192) != nil || len(actual) != len(expected) || digest != source.EvidenceHash || reviewer != source.Reviewer || decision != "APPROVED" || kind != "RENTAL_INTERVAL_METER_AUTHORITY_1" || seller != nil || device != nil || !from.Equal(begin) || !until.Equal(end) || now.Before(from) || !now.Before(until) {
		return fault.New(fault.Conflict, "Current exact interval meter approval required")
	}
	for key, value := range expected {
		if actual[key] != value {
			return fault.New(fault.Conflict, "Independent meter approval scope differs")
		}
	}
	var valid bool
	e = tx.QueryRow(ctx, `SELECT p11.rental_interval_source_approval_current($1,$2,clock_timestamp())`, source.Evidence, scope.Session).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return fault.New(fault.Conflict, "Current independent interval source identity required")
	}
	raw, _ := json.Marshal(source)
	// Registration is explicit via the source application/review controls.
	// A submitted interval can never create its own trust root.

	var archived []byte
	e = tx.QueryRow(ctx, `SELECT source_raw FROM p11.rental_interval_meter_sources WHERE source_digest=$1 FOR SHARE`, source.Digest()).Scan(&archived)
	if e == pgx.ErrNoRows {
		return fault.New(fault.Conflict, "Original interval source registration required")
	}
	if e != nil {
		return e
	}
	e = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_revocations WHERE source_digest=$1) AND p11.rental_interval_source_approval_current($2,$3,clock_timestamp())`, source.Digest(), source.Evidence, scope.Session).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid || !bytes.Equal(raw, archived) {
		return fault.New(fault.Conflict, "Original interval source revoked, expired or changed")
	}
	return nil
}
func (s *Service) intervalSourceCurrentTx(ctx context.Context, tx pgx.Tx, source rentalmeter.Source, session string) (bool, error) {
	configured, ok := s.meterSources[source.Digest()]
	if !ok || configured != source {
		return false, nil
	}
	var locked string
	e := tx.QueryRow(ctx, `SELECT id FROM p11.evidence WHERE id=$1 FOR SHARE`, source.Evidence).Scan(&locked)
	if e == pgx.ErrNoRows {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	e = tx.QueryRow(ctx, `SELECT source_digest FROM p11.rental_interval_meter_sources WHERE source_digest=$1 FOR SHARE`, source.Digest()).Scan(&locked)
	if e == pgx.ErrNoRows {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	var current bool
	e = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM p11.rental_interval_meter_source_revocations WHERE source_digest=$1) AND p11.rental_interval_source_approval_current($2,$3,clock_timestamp())`, source.Digest(), source.Evidence, session).Scan(&current)
	return current, e
}
