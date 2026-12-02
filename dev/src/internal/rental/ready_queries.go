package rental

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalready"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

type ReadinessPage struct {
	Items []ReadinessView `json:"items"`
	Next  *string         `json:"next_cursor"`
}
type ReadinessSourceView struct {
	Source  rentalready.Source `json:"source"`
	Digest  string             `json:"source_digest"`
	Current bool               `json:"current"`
}
type ReadinessSourcePage struct {
	Session string                `json:"session_id"`
	Items   []ReadinessSourceView `json:"items"`
}

func (s *Service) GetReadinessObservation(ctx context.Context, p identity.Principal, session, id string) (ReadinessView, error) {
	var v ReadinessView
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(session) || !ids.Valid(id) {
		return v, fault.New(fault.Invalid, "Original rental and readiness observation required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := s.readinessReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_readiness_observations WHERE id=$1 AND session_id=$2)`, id, session).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			return fault.New(fault.NotFound, "Original readiness observation not found")
		}
		v, e = s.loadReadinessTx(ctx, tx, id)
		if e != nil {
			return e
		}
		return s.verifyReadyBundleTx(ctx, tx, r, v.Bundle, v.Source)
	})
	return v, e
}
func (s *Service) ListReadinessObservations(ctx context.Context, p identity.Principal, session, cursor string) (ReadinessPage, error) {
	page := ReadinessPage{Items: []ReadinessView{}}
	if e := s.configured(); e != nil {
		return page, e
	}
	if !ids.Valid(session) || cursor != "" && !ids.Valid(cursor) {
		return page, fault.New(fault.Invalid, "Original rental and bounded cursor required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := s.readinessReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT id FROM p11.rental_readiness_observations WHERE session_id=$1 AND($2='' OR id>$2) ORDER BY id LIMIT 21`, session, cursor)
		if e != nil {
			return e
		}
		names := []string{}
		for rows.Next() {
			var name string
			if e = rows.Scan(&name); e != nil {
				rows.Close()
				return e
			}
			names = append(names, name)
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
			v, e := s.loadReadinessTx(ctx, tx, id)
			if e != nil {
				return e
			}
			if e = s.verifyReadyBundleTx(ctx, tx, r, v.Bundle, v.Source); e != nil {
				return e
			}
			raw, _ := json.Marshal(v)
			if size+len(raw) > 131072 {
				more = true
				break
			}
			size += len(raw)
			page.Items = append(page.Items, v)
		}
		if more && len(page.Items) > 0 {
			last := page.Items[len(page.Items)-1].ID
			page.Next = &last
		}
		return nil
	})
	return page, e
}
func (s *Service) ListReadinessSources(ctx context.Context, p identity.Principal, session string) (ReadinessSourcePage, error) {
	page := ReadinessSourcePage{Session: session, Items: []ReadinessSourceView{}}
	if e := s.configured(); e != nil {
		return page, e
	}
	if !ids.Valid(session) {
		return page, fault.New(fault.Invalid, "Original rental required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := s.readinessReaderTx(ctx, tx, p, session)
		if e != nil {
			return e
		}
		keys := []string{}
		for digest, source := range s.readinessSources {
			if source.Resource == r.Session.Contract.Resource && source.EnvironmentHash == r.Session.Contract.EnvironmentHash {
				keys = append(keys, digest)
			}
		}
		sort.Strings(keys)
		for _, digest := range keys {
			source := s.readinessSources[digest]
			var now time.Time
			var current bool
			e = tx.QueryRow(ctx, `SELECT clock_timestamp(),NOT EXISTS(SELECT 1 FROM p11.rental_readiness_source_revocations WHERE source_digest=$1) AND p11.rental_independent_operator($2,clock_timestamp()) AND p11.rental_independent_operator($3,clock_timestamp()) AND EXISTS(SELECT 1 FROM p11.devices WHERE id=$4 AND identity_profile='ED25519_DEVICE_1' AND state<>'REVOKED' AND device_public_key=$5) AND NOT EXISTS(SELECT 1 FROM p11.devices WHERE device_public_key=$6)`, digest, source.Observer, source.Provisioner, r.Session.Contract.Device, source.DevicePublicKey, source.PublicKey).Scan(&now, &current)
			if e != nil {
				return e
			}
			scope := readyScope(r, r.Session.Contract.Buyer)
			page.Items = append(page.Items, ReadinessSourceView{source, digest, current && readySourceCurrent(source, scope, now)})
		}
		return nil
	})
	return page, e
}
func (s *Service) RevokeReadinessSource(ctx context.Context, p identity.Principal, digest string, in SourceRevokeWrite, key string) (SourceRevocation, error) {
	var v SourceRevocation
	if e := s.configured(); e != nil {
		return v, e
	}
	if !isSHA(digest) || (in.Reason != "SOURCE_KEY_COMPROMISED" && in.Reason != "READINESS_SOURCE_WITHDRAWN") {
		return v, fault.New(fault.Invalid, "Explicit original readiness source revocation required")
	}
	source, configured := s.readinessSources[digest]
	if !configured {
		e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
			if e := identity.RequireRoleTx(ctx, tx, p, "rental:readiness:review", "OPERATOR", true); e != nil {
				return e
			}
			var raw []byte
			e := tx.QueryRow(ctx, `SELECT source_raw FROM p11.rental_readiness_sources WHERE source_digest=$1`, digest).Scan(&raw)
			if e == pgx.ErrNoRows {
				return fault.New(fault.NotFound, "Original readiness source not found")
			}
			if e != nil {
				return e
			}
			if strictjson.Decode(raw, &source, 4096) != nil || source.Validate() != nil || source.Digest() != digest {
				return fault.New(fault.Unavailable, "Original readiness source archive requires recovery")
			}
			return nil
		})
		if e != nil {
			return v, e
		}
	}
	c, e := command(p, "revokeRentalReadinessSource", digest, key, in)
	if e != nil {
		return v, e
	}
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, c, func(tx pgx.Tx) error {
		if e := identity.RequireRoleTx(ctx, tx, p, "rental:readiness:review", "OPERATOR", true); e != nil {
			return e
		}
		var seller string
		if e := tx.QueryRow(ctx, `SELECT seller_id FROM p11.resources WHERE id=$1`, source.Resource).Scan(&seller); e != nil {
			return e
		}
		var buyer bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_readiness_challenges x JOIN p11.rental_authority_contexts c ON c.session_id=x.session_id WHERE x.source_digest=$1 AND c.buyer_id=$2)`, digest, p.UserID).Scan(&buyer); e != nil {
			return e
		}
		if buyer || p.UserID == seller || p.UserID == source.Observer || p.UserID == source.Provisioner {
			return fault.New(fault.Forbidden, "Different independent original source revoker required")
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		var raw []byte
		e := tx.QueryRow(ctx, `SELECT source_raw FROM p11.rental_readiness_sources WHERE source_digest=$1 FOR UPDATE`, digest).Scan(&raw)
		if e == pgx.ErrNoRows {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original registered readiness source required before revocation")
		}
		if e != nil {
			return outbox.StoredResult{}, e
		}
		canonical, _ := json.Marshal(source)
		if !bytes.Equal(raw, canonical) {
			return outbox.StoredResult{}, fault.New(fault.Unavailable, "Original readiness source changed")
		}
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_readiness_source_revocations WHERE source_digest=$1)`, digest).Scan(&exists); e != nil {
			return outbox.StoredResult{}, e
		}
		if exists {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Source already revoked; recover original request")
		}
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&v.Created); e != nil {
			return outbox.StoredResult{}, e
		}
		v.ID = ids.New("rreadyrevoke")
		v.Digest = digest
		v.Revoked = true
		safe, _ := json.Marshal(v)
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_readiness_source_revocations(id,source_digest,actor_id,reason_code,key_digest,request_digest,safe_response,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, v.ID, digest, p.UserID, in.Reason, outbox.Digest([]byte(key)), outbox.Digest(c.Request), safe, v.Created)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		payload, _ := json.Marshal(map[string]string{"revocation_id": v.ID, "source_digest": digest, "actor_id": p.UserID, "reason_code": in.Reason})
		_, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_READY_SOURCE',$2,1,'RentalReadinessSourceRevoked','1.0',$3,'PENDING')`, ids.New("evt"), v.ID, payload)
		return outbox.StoredResult{Reference: v.ID, HTTPStatus: 200, Body: safe}, e
	})
	if e != nil {
		return v, e
	}
	if strictjson.Decode(stored.Body, &v, 4096) != nil || !ids.Valid(v.ID) || v.Digest != digest || !v.Revoked || v.Created.IsZero() {
		return v, fault.New(fault.Unavailable, "Original readiness source revocation receipt mismatch")
	}
	v.Replayed = stored.Replayed
	return v, nil
}
