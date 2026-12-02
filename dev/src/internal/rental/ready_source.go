package rental

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/client/protocol/rentalready"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"sort"
	"time"
)

const ReadinessViewProfile = "P11_RENTAL_READINESS_OBSERVATION_VIEW_1"

func readyScope(r sessionRecord, actor string) rentalaccess.ReadyScope {
	return rentalaccess.ReadyScope{Original: cleanupScope(r.Session), Connection: r.Connection, Actor: actor}
}
func (s *Service) readySource(digest string) (rentalready.Source, error) {
	v, ok := s.readinessSources[digest]
	if !ok || !isSHA(digest) || v.Digest() != digest {
		return v, fault.New(fault.Conflict, "Independently provisioned original readiness source required")
	}
	return v, nil
}
func readySourceCurrent(source rentalready.Source, scope rentalaccess.ReadyScope, now time.Time) bool {
	from, fe := rentalaccess.ReadyTimestamp(source.ValidFrom)
	until, ue := rentalaccess.ReadyTimestamp(source.ValidUntil)
	o := scope.Original
	return source.Validate() == nil && scope.Validate() == nil && fe == nil && ue == nil && !now.Before(from) && now.Before(until) && source.Resource == o.Resource && source.EnvironmentHash == o.EnvironmentHash && source.Observer != o.Buyer && source.Observer != o.Seller && source.Provisioner != o.Buyer && source.Provisioner != o.Seller
}
func readyPeopleTx(ctx context.Context, tx pgx.Tx, source rentalready.Source, scope rentalaccess.ReadyScope, now time.Time) error {
	if !readySourceCurrent(source, scope, now) {
		return fault.New(fault.Conflict, "Current independent original preparation source required")
	}
	people := []string{source.Observer, source.Provisioner}
	sort.Strings(people)
	for _, person := range people {
		var id string
		e := tx.QueryRow(ctx, `SELECT u.id FROM p11.users u JOIN p11.role_grants g ON g.user_id=u.id AND g.role_code='OPERATOR' AND g.scope_ref='self' WHERE u.id=$1 AND u.state='ACTIVE' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>clock_timestamp()) ORDER BY g.id LIMIT 1 FOR SHARE OF u,g`, person).Scan(&id)
		if e == pgx.ErrNoRows {
			return fault.New(fault.Conflict, "Current independent observer and provisioner required")
		}
		if e != nil {
			return e
		}
	}
	return nil
}
func (s *Service) readySourceTx(ctx context.Context, tx pgx.Tx, source rentalready.Source, scope rentalaccess.ReadyScope, register bool) error {
	configured, e := s.readySource(source.Digest())
	if e != nil {
		return e
	}
	if configured != source {
		return fault.New(fault.Conflict, "Original readiness configuration changed")
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return e
	}
	if e = readyPeopleTx(ctx, tx, source, scope, now); e != nil {
		return e
	}
	var device string
	var observerKeyUsed bool
	e = tx.QueryRow(ctx, `SELECT d.device_public_key,EXISTS(SELECT 1 FROM p11.devices k WHERE k.device_public_key=$2) FROM p11.devices d WHERE d.id=$1 AND d.seller_id=$3 AND d.state<>'REVOKED' AND d.identity_profile='ED25519_DEVICE_1' FOR SHARE OF d`, scope.Original.Device, source.PublicKey, scope.Original.Seller).Scan(&device, &observerKeyUsed)
	if e == pgx.ErrNoRows {
		return fault.New(fault.Conflict, "Current original device signing identity required")
	}
	if e != nil {
		return e
	}
	if device != source.DevicePublicKey || observerKeyUsed {
		return fault.New(fault.Conflict, "Readiness observer and original device keys must remain separate")
	}
	raw, _ := json.Marshal(source)
	if register {
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_readiness_sources(source_digest,source_id,key_id,observer_id,provisioned_by,resource_id,kernel_environment_digest,public_key,device_public_key,physical_digest,certificate_digest,source_raw,valid_from,valid_until) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) ON CONFLICT(source_digest) DO NOTHING`, source.Digest(), source.ID, source.KeyID, source.Observer, source.Provisioner, source.Resource, source.EnvironmentHash, source.PublicKey, source.DevicePublicKey, source.PhysicalHash, source.CertificateHash, raw, mustReadyTime(source.ValidFrom), mustReadyTime(source.ValidUntil))
		if e != nil {
			return e
		}
	}
	var stored []byte
	e = tx.QueryRow(ctx, `SELECT source_raw FROM p11.rental_readiness_sources WHERE source_digest=$1 FOR SHARE`, source.Digest()).Scan(&stored)
	if e == pgx.ErrNoRows {
		return fault.New(fault.Conflict, "Original readiness source is not registered")
	}
	if e != nil {
		return e
	}
	// A fresh statement after a source-lock wait must see a committed revocation.
	var revoked bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_readiness_source_revocations WHERE source_digest=$1)`, source.Digest()).Scan(&revoked); e != nil {
		return e
	}
	if revoked || !bytes.Equal(raw, stored) {
		return fault.New(fault.Conflict, "Original preparation source revoked or changed")
	}
	return nil
}
func mustReadyTime(s string) time.Time { v, _ := rentalaccess.ReadyTimestamp(s); return v }
func (s *Service) readinessReaderTx(ctx context.Context, tx pgx.Tx, p identity.Principal, session string) (sessionRecord, error) {
	var o originalOrder
	var e error
	if p.Kind == identity.Device {
		if e = s.authorizeSession(ctx, p, session, "device:rental", true)(tx); e != nil {
			return sessionRecord{}, e
		}
		o, e = lockSessionOrder(ctx, tx, session, p, false)
	} else {
		var buyer, seller string
		e = tx.QueryRow(ctx, `SELECT buyer_id,seller_id FROM p11.rental_authority_contexts WHERE session_id=$1`, session).Scan(&buyer, &seller)
		if e == pgx.ErrNoRows {
			return sessionRecord{}, fault.New(fault.NotFound, "Original rental not found")
		}
		if e != nil {
			return sessionRecord{}, e
		}
		if p.UserID == buyer || p.UserID == seller {
			if e = requireReaderRoleTx(ctx, tx, p, session); e != nil {
				return sessionRecord{}, e
			}
			o, e = lockSessionOrder(ctx, tx, session, p, true)
		} else {
			scope := "rental:readiness:review"
			if p.RequireUser(scope) != nil {
				scope = "rental:readiness:observe"
			}
			o, e = s.inspectionActorTx(ctx, tx, p, session, scope)
		}
	}
	if e != nil {
		return sessionRecord{}, e
	}
	return loadSessionTx(ctx, tx, session, o)
}

type ReadinessChallengeWrite struct {
	Expected   int64  `json:"expected_version"`
	Actor      string `json:"actor_id"`
	SourceHash string `json:"source_digest"`
}

func readyWindow(v Session, actor string) (string, time.Time, error) {
	if v.State == "PREPARING" && actor == v.Contract.Seller {
		return "RENTAL_DEVICE_READY", v.PrepareUntil, nil
	}
	if v.State == "READY_WAIT_BUYER" && actor == v.Contract.Buyer {
		return "RENTAL_BUYER_READY", minTime(v.PrepareUntil, v.BuyerReadyUntil), nil
	}
	return "", time.Time{}, fault.New(fault.Conflict, "Original unstarted preparation phase required")
}
func (s *Service) CreateReadinessChallenge(ctx context.Context, p identity.Principal, session string, in ReadinessChallengeWrite, key string) (rentalaccess.ReadyChallenge, bool, error) {
	var result rentalaccess.ReadyChallenge
	if e := s.configured(); e != nil {
		return result, false, e
	}
	if !ids.Valid(session) || !ids.Valid(in.Actor) || !isSHA(in.SourceHash) || in.Expected < 2 || in.Expected > rentalaccess.CleanupMaximumVersion-2 {
		return result, false, fault.New(fault.Invalid, "Original preparation version actor and provisioned source required")
	}
	source, e := s.readySource(in.SourceHash)
	if e != nil {
		return result, false, e
	}
	if source.Observer != p.UserID {
		return result, false, fault.New(fault.Forbidden, "Original independent probe observer required")
	}
	c, e := command(p, "createRentalReadinessChallenge", session, key, in)
	if e != nil {
		return result, false, e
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
		return s.readySourceTx(ctx, tx, source, readyScope(record, in.Actor), true)
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		r := record
		kind, until, e := readyWindow(r.Session, in.Actor)
		_ = kind
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if r.Session.Version != in.Expected {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original preparation version changed")
		}
		o, e := lockOrder(ctx, tx, r.Session.Contract.Order, "")
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if _, _, e = s.currentWorkTx(ctx, tx, o, r); e != nil {
			return outbox.StoredResult{}, e
		}
		var now time.Time
		var count int
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp(),(SELECT count(*) FROM p11.rental_readiness_challenges WHERE session_id=$1)`, session).Scan(&now, &count); e != nil {
			return outbox.StoredResult{}, e
		}
		if count >= 64 {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original preparation challenge capacity reached")
		}
		now = now.UTC().Truncate(time.Microsecond)
		expires := minTime(now.Add(rentalaccess.MaximumReadyTerm), until, mustReadyTime(source.ValidUntil))
		if !expires.After(now) {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original preparation deadline reached")
		}
		result, e = s.signer.SignReadyChallenge(rentalaccess.ReadyChallenge{ID: ids.New("rchallenge"), Scope: readyScope(r, in.Actor), Version: r.Session.Version, Phase: r.Session.State, SourceHash: source.Digest(), CertificateHash: source.CertificateHash, Issued: now.Format(time.RFC3339Nano), Expires: expires.Format(time.RFC3339Nano)})
		if e != nil {
			return outbox.StoredResult{}, e
		}
		raw, _ := json.Marshal(result)
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_readiness_challenges(id,session_id,source_digest,actor_id,session_version,session_state,challenge_raw,challenge_digest,issued_at,expires_at,created_by,key_digest,request_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, result.ID, session, source.Digest(), in.Actor, result.Version, result.Phase, raw, result.Digest(), now, expires, p.UserID, outbox.Digest([]byte(key)), outbox.Digest(c.Request))
		if e != nil {
			return outbox.StoredResult{}, e
		}
		payload, _ := json.Marshal(map[string]any{"challenge_id": result.ID, "session_id": session, "actor_id": in.Actor, "source_digest": source.Digest(), "challenge_digest": result.Digest(), "session_version": result.Version})
		_, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_READY_CHALLENGE',$2,1,'RentalReadinessChallengeIssued','1.0',$3,'PENDING')`, ids.New("evt"), result.ID, payload)
		return outbox.StoredResult{Reference: result.ID, HTTPStatus: 200, Body: raw}, e
	})
	if e != nil {
		return result, false, e
	}
	if strictjson.Decode(stored.Body, &result, rentalaccess.MaximumReadyBytes) != nil || result.Scope != readyScope(record, in.Actor) || result.SourceHash != source.Digest() || result.Version != in.Expected || s.readyVerifier.VerifyReadyChallenge(result, result.Scope, mustReadyTime(result.Issued)) != nil {
		return rentalaccess.ReadyChallenge{}, false, fault.New(fault.Unavailable, "Original signed readiness challenge receipt mismatch")
	}
	return result, stored.Replayed, nil
}
