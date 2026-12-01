package blindtransfer

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/devicecontrol"
)

func noBlindOffer(replayed bool) blindexecution.Delivery {
	return blindexecution.Delivery{Profile: blindexecution.Profile, State: "NO_OFFER", Action: "NO_ORIGINAL_LEASE", Replayed: replayed}
}
func saveBlindClaim(ctx context.Context, tx pgx.Tx, in devicecontrol.LeaseClaim, key, body, state string, lease *string) error {
	sequence, compact := devicecontrol.BlindPollSequence(in.Capability, in.ClaimKey)
	if !compact || state == "BOUND" {
		_, err := tx.Exec(ctx, `INSERT INTO p11.blind_claim_receipts(device_id,claim_key_hash,claim_body_hash,profile,capability_id,expected_device_version,state,lease_id,created_at) VALUES($1,$2,$3,'P11_BLIND_CLAIM_RECEIPT_1',$4,$5,$6,$7,clock_timestamp())`, in.Device, key, body, in.Capability, in.Version, state, lease)
		if err != nil {
			return err
		}
	}
	if compact {
		_, err := tx.Exec(ctx, `INSERT INTO p11.blind_claim_cursors(device_id,capability_id,last_sequence,last_key_hash,last_body_hash,expected_device_version,state,lease_id,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,clock_timestamp()) ON CONFLICT(device_id,capability_id) DO UPDATE SET last_sequence=excluded.last_sequence,last_key_hash=excluded.last_key_hash,last_body_hash=excluded.last_body_hash,expected_device_version=excluded.expected_device_version,state=excluded.state,lease_id=excluded.lease_id,updated_at=excluded.updated_at`, in.Device, in.Capability, int64(sequence), key, body, in.Version, state, lease)
		return err
	}
	return nil
}
