package rental

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/shared/fault"
)

func (s *Service) gapPreparedSourceTx(ctx context.Context, tx pgx.Tx, r sessionRecord, source rentalmeter.Source) error {
	if source.Method != rentalmeter.GapMethod || r.Session.DeviceReady == nil {
		return fault.New(fault.Conflict, "Explicit original independent gap-fault method and prepared device archive required")
	}
	var id string
	if e := tx.QueryRow(ctx, `SELECT id FROM p11.rental_readiness_observations WHERE session_id=$1 AND evidence_type='RENTAL_DEVICE_READY' AND connection_evidence_id=$2 AND readiness_evidence_id=$3`, r.Session.ID, r.Session.DeviceReady.Connection, r.Session.DeviceReady.Readiness).Scan(&id); e != nil {
		return e
	}
	v, e := s.loadReadinessTx(ctx, tx, id)
	if e != nil {
		return e
	}
	if e = s.verifyReadyBundleTx(ctx, tx, r, v.Bundle, v.Source); e != nil {
		return e
	}
	if v.Source.DevicePublicKey != source.DevicePublicKey || v.Bundle.Reply.PhysicalHash != source.PhysicalHash {
		return fault.New(fault.Conflict, "Original independent gap meter must bind the prepared physical device")
	}
	return nil
}
