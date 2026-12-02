package rental

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalinspection"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"sort"
	"time"
)

type InspectionPage struct {
	Items []InspectionView `json:"items"`
	Next  *string          `json:"next_cursor"`
}
type InspectionSourceView struct {
	Source  rentalinspection.Source `json:"source"`
	Digest  string                  `json:"source_digest"`
	Current bool                    `json:"current"`
}
type InspectionSourcePage struct {
	Session string                 `json:"session_id"`
	Items   []InspectionSourceView `json:"items"`
}

func (s *Service) ListCleanupInspections(ctx context.Context, p identity.Principal, session, cursor string) (InspectionPage, error) {
	result := InspectionPage{Items: []InspectionView{}}
	if e := s.configured(); e != nil {
		return result, e
	}
	if !ids.Valid(session) || cursor != "" && !ids.Valid(cursor) {
		return result, fault.New(fault.Invalid, "Original rental and inspection cursor required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		scope := "rental:cleanup:review"
		if p.RequireUser(scope) != nil {
			scope = "rental:cleanup:inspect"
		}
		if _, e := s.inspectionActorTx(ctx, tx, p, session, scope); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT id FROM p11.rental_cleanup_inspections WHERE session_id=$1 AND($2='' OR id>$2) ORDER BY id LIMIT 21`, session, cursor)
		if e != nil {
			return e
		}
		var names []string
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			names = append(names, id)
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
		totalBytes := 0
		for _, id := range names {
			v, e := s.loadInspectionTx(ctx, tx, id)
			if e != nil {
				return e
			}
			wire, e := json.Marshal(v)
			if e != nil {
				return e
			}
			if totalBytes+len(wire) > 131072 {
				more = true
				break
			}
			totalBytes += len(wire)
			result.Items = append(result.Items, v)
		}
		if more && len(result.Items) > 0 {
			last := result.Items[len(result.Items)-1].ID
			result.Next = &last
		}
		return nil
	})
	return result, e
}
func (s *Service) ListInspectionSources(ctx context.Context, p identity.Principal, session string) (InspectionSourcePage, error) {
	result := InspectionSourcePage{Session: session, Items: []InspectionSourceView{}}
	if e := s.configured(); e != nil {
		return result, e
	}
	if !ids.Valid(session) {
		return result, fault.New(fault.Invalid, "Original rental required")
	}
	e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		scope := "rental:cleanup:review"
		if p.RequireUser(scope) != nil {
			scope = "rental:cleanup:inspect"
		}
		order, e := s.inspectionActorTx(ctx, tx, p, session, scope)
		if e != nil {
			return e
		}
		r, e := loadSessionTx(ctx, tx, session, order)
		if e != nil {
			return e
		}
		names := make([]string, 0, len(s.inspectionSources))
		for key := range s.inspectionSources {
			names = append(names, key)
		}
		sort.Strings(names)
		for _, key := range names {
			source := s.inspectionSources[key]
			if source.Resource != r.Session.Contract.Resource || source.EnvironmentHash != r.Session.Contract.EnvironmentHash {
				continue
			}
			var revoked, people bool
			var now time.Time
			e = tx.QueryRow(ctx, `SELECT clock_timestamp(),EXISTS(SELECT 1 FROM p11.rental_cleanup_inspection_source_revocations WHERE source_digest=$1),(SELECT count(*)=2 FROM p11.users u WHERE u.id IN($2,$3) AND u.state='ACTIVE' AND EXISTS(SELECT 1 FROM p11.role_grants g WHERE g.user_id=u.id AND g.role_code='OPERATOR' AND g.scope_ref='self' AND g.revoked_at IS NULL AND(g.expires_at IS NULL OR g.expires_at>clock_timestamp())))`, source.Digest(), source.Observer, source.ApprovedBy).Scan(&now, &revoked, &people)
			if e != nil {
				return e
			}
			current := people && !revoked && !now.Before(mustInspectionTime(source.ValidFrom)) && now.Before(mustInspectionTime(source.ValidUntil)) && source.Observer != order.Buyer && source.Observer != order.Seller && source.ApprovedBy != order.Buyer && source.ApprovedBy != order.Seller
			result.Items = append(result.Items, InspectionSourceView{Source: source, Digest: source.Digest(), Current: current})
		}
		return nil
	})
	return result, e
}

type SourceRevokeWrite struct {
	Reason string `json:"reason_code"`
}
type SourceRevocation struct {
	ID       string    `json:"revocation_id"`
	Digest   string    `json:"source_digest"`
	Revoked  bool      `json:"revoked"`
	Created  time.Time `json:"created_at"`
	Replayed bool      `json:"-"`
}

func (s *Service) RevokeInspectionSource(ctx context.Context, p identity.Principal, digest string, in SourceRevokeWrite, key string) (SourceRevocation, error) {
	var result SourceRevocation
	if e := s.configured(); e != nil {
		return result, e
	}
	if !isSHA(digest) || (in.Reason != "SOURCE_KEY_COMPROMISED" && in.Reason != "INSPECTION_SOURCE_WITHDRAWN") {
		return result, fault.New(fault.Invalid, "Explicit original inspection source revocation required")
	}
	var source rentalinspection.Source
	found := false
	for _, candidate := range s.inspectionSources {
		if candidate.Digest() == digest {
			source = candidate
			found = true
			break
		}
	}
	if !found {
		e := s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
			if e := identity.RequireRoleTx(ctx, tx, p, "rental:cleanup:review", "OPERATOR", true); e != nil {
				return e
			}
			var raw []byte
			e := tx.QueryRow(ctx, `SELECT source_raw FROM p11.rental_cleanup_inspection_sources WHERE source_digest=$1`, digest).Scan(&raw)
			if e == pgx.ErrNoRows {
				return fault.New(fault.NotFound, "Original inspection source not found")
			}
			if e != nil {
				return e
			}
			if strictjson.Decode(raw, &source, 4096) != nil || source.Validate() != nil || source.Digest() != digest {
				return fault.New(fault.Unavailable, "Original source archive requires recovery")
			}
			return nil
		})
		if e != nil {
			return result, e
		}
	}
	c, e := command(p, "revokeRentalCleanupInspectionSource", digest, key, in)
	if e != nil {
		return result, e
	}
	stored, e := (outbox.Idempotency{DB: s.db}).DoAuthorized(ctx, c, func(tx pgx.Tx) error {
		if e := identity.RequireRoleTx(ctx, tx, p, "rental:cleanup:review", "OPERATOR", true); e != nil {
			return e
		}
		var seller string
		e := tx.QueryRow(ctx, `SELECT seller_id FROM p11.resources WHERE id=$1`, source.Resource).Scan(&seller)
		if e != nil {
			return e
		}
		var buyer bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_cleanup_inspections i JOIN p11.rental_cleanup_reports r ON r.id=i.report_id WHERE i.source_digest=$1 AND r.buyer_id=$2)`, digest, p.UserID).Scan(&buyer); e != nil {
			return e
		}
		if buyer || p.UserID == seller || p.UserID == source.Observer || p.UserID == source.ApprovedBy {
			return fault.New(fault.Forbidden, "Different independent source revoker required")
		}
		return nil
	}, func(tx pgx.Tx) (outbox.StoredResult, error) {
		raw, _ := json.Marshal(source)
		var registered bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_cleanup_inspection_sources WHERE source_digest=$1)`, digest).Scan(&registered); e != nil {
			return outbox.StoredResult{}, e
		}
		var e error
		if !registered {
			_, e = tx.Exec(ctx, `INSERT INTO p11.rental_cleanup_inspection_sources(source_digest,source_id,key_id,observer_id,provisioned_by,resource_id,kernel_environment_digest,public_key,source_raw,valid_from,valid_until) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(source_digest) DO NOTHING`, digest, source.ID, source.KeyID, source.Observer, source.ApprovedBy, source.Resource, source.EnvironmentHash, source.PublicKey, raw, mustInspectionTime(source.ValidFrom), mustInspectionTime(source.ValidUntil))
		}
		if e != nil {
			return outbox.StoredResult{}, e
		}
		var original []byte
		if e = tx.QueryRow(ctx, `SELECT source_raw FROM p11.rental_cleanup_inspection_sources WHERE source_digest=$1 FOR UPDATE`, digest).Scan(&original); e != nil {
			return outbox.StoredResult{}, e
		}
		if rentalinspection.Digest(original) != digest {
			return outbox.StoredResult{}, fault.New(fault.Unavailable, "Original inspection source requires recovery")
		}
		var exists bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.rental_cleanup_inspection_source_revocations WHERE source_digest=$1)`, digest).Scan(&exists); e != nil {
			return outbox.StoredResult{}, e
		}
		if exists {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Inspection source revocation is immutable; recover original key")
		}
		if e = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&result.Created); e != nil {
			return outbox.StoredResult{}, e
		}
		result.ID = ids.New("rcisrev")
		result.Digest = digest
		result.Revoked = true
		response, _ := json.Marshal(result)
		_, e = tx.Exec(ctx, `INSERT INTO p11.rental_cleanup_inspection_source_revocations(id,source_digest,actor_id,reason_code,key_digest,request_digest,safe_response,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, result.ID, digest, p.UserID, in.Reason, outbox.Digest([]byte(key)), outbox.Digest(c.Request), response, result.Created)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		payload, _ := json.Marshal(map[string]string{"source_digest": digest, "revocation_id": result.ID, "reason_code": in.Reason})
		_, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'RENTAL_INSPECTION_SOURCE',$2,1,'RentalInspectionSourceRevoked','1.0',$3,'PENDING')`, ids.New("evt"), result.ID, payload)
		return outbox.StoredResult{Reference: result.ID, HTTPStatus: 200, Body: response}, e
	})
	if e != nil {
		return SourceRevocation{}, e
	}
	if strictjson.Decode(stored.Body, &result, 4096) != nil || !result.Revoked || result.Digest != digest || !ids.Valid(result.ID) || result.Created.IsZero() {
		return SourceRevocation{}, fault.New(fault.Unavailable, "Original source revocation receipt requires recovery")
	}
	result.Replayed = stored.Replayed
	return result, nil
}
