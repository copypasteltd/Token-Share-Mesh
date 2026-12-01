package blindtransfer

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/fault"
)

// Revoke cuts future ciphertext access and removes retained cipher payloads.
// It deliberately does not assert a stopped kernel, free GPU, accepted result
// or releasable budget. Those obligations stay bound to the original attempt.
// Funds expiry/refunds cannot prevent the original owner from withdrawing data.
func (s *Service) Revoke(ctx context.Context, p identity.Principal, id string, in blindwire.Revocation) (map[string]string, error) {
	if e := s.configured(); e != nil {
		return nil, e
	}
	if validID(id) != nil {
		return nil, invalid()
	}
	if in.Reason != "BUYER_CANCELED" && in.Reason != "SELLER_STOPPED" && in.Reason != "PERMISSION_REVOKED" {
		return nil, invalid()
	}
	e := s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if e := authorize(ctx, tx, p); e != nil {
			return e
		}
		var c callRow
		e := tx.QueryRow(ctx, `SELECT id,order_id,buyer_id,seller_id,device_id,device_fingerprint FROM p11.blind_calls WHERE id=$1`, id).Scan(&c.id, &c.order, &c.buyer, &c.seller, &c.device, &c.deviceFingerprint)
		if e == pgx.ErrNoRows {
			return fault.New(fault.NotFound, "Original blind call not found")
		}
		if e != nil {
			return e
		}
		if !c.owns(p) {
			return fault.New(fault.NotFound, "Original blind call not found")
		}
		if in.Reason == "BUYER_CANCELED" && p.Kind != identity.UserSession || in.Reason == "SELLER_STOPPED" && p.Kind != identity.Device {
			return fault.New(fault.Forbidden, "Original party cannot assert another party's stop")
		}
		var order string
		e = tx.QueryRow(ctx, `SELECT id FROM p11.orders WHERE id=$1 FOR UPDATE`, c.order).Scan(&order)
		if e != nil {
			return e
		}
		e = tx.QueryRow(ctx, `SELECT state FROM p11.blind_calls WHERE id=$1 FOR UPDATE`, id).Scan(&c.state)
		if e != nil {
			return e
		}
		if c.state == "ACTIVE" {
			_, e = tx.Exec(ctx, `UPDATE p11.blind_calls SET state='REVOKED' WHERE id=$1`, id)
			if e != nil {
				return e
			}
		}
		_, e = tx.Exec(ctx, `UPDATE p11.blind_objects SET state='REVOKED' WHERE call_id=$1 AND state NOT IN ('REVOKED','EXPIRED')`, id)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `DELETE FROM p11.blind_chunks ch USING p11.blind_objects ob WHERE ch.object_id=ob.id AND ob.call_id=$1 AND ob.state IN ('REVOKED','EXPIRED')`, id)
		if e != nil {
			return e
		}
		return retireOutputAssetsTx(ctx, tx, id)
	})
	if e != nil {
		return nil, e
	}
	return map[string]string{"call_id": id, "state": "REVOKED_OR_EXPIRED", "execution_cleanup_and_budget_resolution": "SEPARATELY_REQUIRED"}, nil
}

// RetireExpired is bounded native maintenance. Each transaction takes the
// original parent before the call and object; interrupted deletion is safe to
// resume. Metadata and budget/funding obligations are retained permanently.
func (s *Service) RetireExpired(ctx context.Context, limit int) (int, error) {
	if e := s.configured(); e != nil {
		return 0, e
	}
	if limit < 1 || limit > 32 {
		return 0, invalid()
	}
	rows, e := s.DB.Pool.Query(ctx, `SELECT ob.id,ob.call_id,bc.order_id FROM p11.blind_objects ob JOIN p11.blind_calls bc ON bc.id=ob.call_id
WHERE ob.state NOT IN ('REVOKED','EXPIRED') AND (ob.expires_at<=clock_timestamp() OR bc.state='REVOKED' OR (ob.purpose<>'OUTPUT' AND (bc.deadline<=clock_timestamp() OR bc.state<>'ACTIVE')))
ORDER BY ob.expires_at,ob.id LIMIT $1`, limit)
	if e != nil {
		return 0, e
	}
	type item struct{ id, call, order string }
	var items []item
	for rows.Next() {
		var it item
		if e = rows.Scan(&it.id, &it.call, &it.order); e != nil {
			break
		}
		items = append(items, it)
	}
	if e == nil {
		e = rows.Err()
	}
	rows.Close()
	if e != nil {
		return 0, e
	}
	count := 0
	for _, it := range items {
		changed := false
		e = s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
			var parent string
			if e := tx.QueryRow(ctx, `SELECT id FROM p11.orders WHERE id=$1 FOR UPDATE`, it.order).Scan(&parent); e != nil {
				return e
			}
			var state string
			var expired bool
			if e := tx.QueryRow(ctx, `SELECT state,deadline<=clock_timestamp() FROM p11.blind_calls WHERE id=$1 FOR UPDATE`, it.call).Scan(&state, &expired); e != nil {
				return e
			}
			if expired && state == "ACTIVE" {
				if _, e := tx.Exec(ctx, `UPDATE p11.blind_calls SET state='EXPIRED' WHERE id=$1`, it.call); e != nil {
					return e
				}
			}
			tag, e := tx.Exec(ctx, `UPDATE p11.blind_objects SET state='EXPIRED' WHERE id=$1 AND call_id=$2 AND state NOT IN ('REVOKED','EXPIRED')
AND (expires_at<=clock_timestamp() OR $4='REVOKED' OR (purpose<>'OUTPUT' AND ($3 OR $4<>'ACTIVE')))`, it.id, it.call, expired, state)
			if e != nil {
				return e
			}
			changed = tag.RowsAffected() == 1
			_, e = tx.Exec(ctx, `DELETE FROM p11.blind_chunks ch USING p11.blind_objects ob WHERE ob.id=$1 AND ob.id=ch.object_id AND ob.state IN ('REVOKED','EXPIRED')`, it.id)
			if e != nil {
				return e
			}
			return retireOutputAssetsTx(ctx, tx, it.call)
		})
		if e != nil {
			return count, e
		}
		if changed {
			count++
		}
	}
	// An expired call whose objects were already revoked still stops occupying
	// active call capacity. No funds/budget are released by this retirement.
	if count < limit {
		_, e = s.DB.Pool.Exec(ctx, `UPDATE p11.blind_calls SET state='EXPIRED' WHERE id IN (SELECT id FROM p11.blind_calls WHERE state='ACTIVE' AND deadline<=clock_timestamp() ORDER BY deadline,id LIMIT $1) AND state='ACTIVE'`, limit-count)
	}
	return count, e
}
