package endpointregistry

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/shared/endpointwire"
	"p11.local/compute/shared/fault"
	"time"
)

// BoundTx is an internal composition boundary. Its caller MUST authenticate
// and lock current parties/device authority before taking these directory
// locks. It returns public metadata, never independent trust or an execution
// grant. Existing work may explicitly retain its original retired version;
// revocation, expiry or a different bundle always closes it.
func BoundTx(ctx context.Context, tx pgx.Tx, recipient, hash, owner, endpoint, role string, existing bool, now time.Time) (endpointwire.Bundle, error) {
	row, e := load(ctx, tx, recipient, false)
	if e != nil {
		return endpointwire.Bundle{}, e
	}
	b := row.view.Bundle
	if b.Owner != owner || endpoint != "" && b.Endpoint != endpoint || b.Role != role || b.Hash() != hash || b.Current(now) != nil ||
		row.view.State != "ACTIVE" && !(existing && row.view.State == "RETIRED") {
		return endpointwire.Bundle{}, fault.New(fault.Conflict, "Original endpoint is no longer usable; no replacement key is selected")
	}
	if e = verifyLineage(ctx, tx, row); e != nil {
		return endpointwire.Bundle{}, e
	}
	if role == "SELLER" {
		var valid bool
		e = tx.QueryRow(ctx, `SELECT identity_profile='ED25519_DEVICE_1' AND auth_key_digest=$3 AND state NOT IN ('REVOKED','RETIRED','QUARANTINED')
FROM p11.devices WHERE id=$1 AND seller_id=$2 FOR SHARE`, endpoint, owner, row.deviceFingerprint).Scan(&valid)
		if e != nil {
			return endpointwire.Bundle{}, e
		}
		if !valid {
			return endpointwire.Bundle{}, fault.New(fault.Conflict, "Original provider device identity is no longer current")
		}
	}
	return b, nil
}
