package execution

import (
	"context"
	"database/sql"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/strictjson"
)

// Original inbox identity only; this never restores a live guard after reopen
// or looks up/touches a later physical owner. No new SQLite schema is needed.
func (s *Store) BlindResultBinding(ctx context.Context, h Hold, m blindexecution.Manifest) error {
	if h.mode != "JOB" || h.owner == "" || h.local == "" || h.resource != m.Resource || m.Validate() != nil {
		return ErrFence
	}
	return s.transaction(ctx, func(tx *sql.Tx, _ Stamp) error {
		var resource, local, raw, phase string
		if tx.QueryRowContext(ctx, `SELECT resource_id,local_generation,metadata_json,phase FROM inbox WHERE lease_id=?`, h.owner).Scan(&resource, &local, &raw, &phase) != nil {
			return ErrFence
		}
		var l executionlease.Lease
		if resource != h.resource || local != h.local || phase == "RECEIVED" || phase == "CLEANED" || strictjson.Decode([]byte(raw), &l, executionlease.MaximumBody) != nil || l.ID != h.owner || l.Resource != h.resource || l.ManifestHash != m.Digest() || l.Environment != m.Environment || l.Capability != m.Capability || l.Envelope != m.Input.Context.Object || len(l.InputAssets) != 0 {
			return ErrFence
		}
		return nil
	})
}
