package execution

import (
	"context"
	"database/sql"
	"errors"

	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

// RentalHistory is safe original-owner recovery metadata. After actual cleanup
// the current physical owner may be another person/task; this projection never
// borrows that new owner's authority and cannot query/cancel/submit its backend.
type RentalHistory struct{ Session, Resource, LocalGeneration, ManifestHash, ApprovalHash, Phase, CleanupHash string }

// CleanedRentalHistory reads ONLY retained original rental rows. It never
// borrows the current physical owner (which may be a different task/person).
func (s *Store) CleanedRentalHistory(ctx context.Context, session string) (RentalHistory, rentalaccess.Manifest, error) {
	var out RentalHistory
	var manifest rentalaccess.Manifest
	if s == nil || ctx == nil || !ids.Valid(session) {
		return out, manifest, ErrFence
	}
	err := s.transaction(ctx, func(tx *sql.Tx, _ Stamp) error {
		var raw string
		e := tx.QueryRowContext(ctx, `SELECT session_id,resource_id,local_generation,manifest_hash,approval_hash,phase,cleanup_hash,metadata_raw FROM rental_owners WHERE session_id=?`, session).Scan(&out.Session, &out.Resource, &out.LocalGeneration, &out.ManifestHash, &out.ApprovalHash, &out.Phase, &out.CleanupHash, &raw)
		if errors.Is(e, sql.ErrNoRows) {
			return ErrFence
		}
		if e != nil {
			return ErrStorage
		}
		if out.Phase != "CLEANED" || !executionlease.Hash(out.CleanupHash) || !executionlease.Hash(out.ApprovalHash) || digest([]byte(raw)) != out.ManifestHash || strictjson.Decode([]byte(raw), &manifest, rentalaccess.MaximumManifestBytes) != nil || manifest.Session != session || manifest.Resource != out.Resource {
			return ErrEvidence
		}
		if manifest.Device != s.binding.Device || manifest.Seller != s.binding.Seller {
			return ErrFence
		}
		return nil
	})
	return out, manifest, err
}

func (s *Store) RentalHistory(ctx context.Context, h Hold) (RentalHistory, error) {
	var out RentalHistory
	if h.mode != "RENTAL" {
		return out, ErrFence
	}
	err := s.transaction(ctx, func(tx *sql.Tx, _ Stamp) error {
		err := tx.QueryRowContext(ctx, `SELECT session_id,resource_id,local_generation,manifest_hash,approval_hash,phase,cleanup_hash FROM rental_owners WHERE session_id=? AND resource_id=? AND local_generation=?`, h.owner, h.resource, h.local).
			Scan(&out.Session, &out.Resource, &out.LocalGeneration, &out.ManifestHash, &out.ApprovalHash, &out.Phase, &out.CleanupHash)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrFence
		}
		if err != nil {
			return ErrStorage
		}
		if !executionlease.Hash(out.ManifestHash) || !executionlease.Hash(out.ApprovalHash) || out.Phase == "CLEANED" && !executionlease.Hash(out.CleanupHash) {
			return ErrStorage
		}
		return nil
	})
	return out, err
}
