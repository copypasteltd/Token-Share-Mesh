package blindtransfer

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"time"
)

// ReserveDelivery allocates identifiers before any output encryption. The
// immutable intent is not a deliveries row with a fake/placeholder digest.
func (e *Execution) ReserveDelivery(ctx context.Context, p identity.Principal, call, key string) (blinddelivery.View, error) {
	var out blinddelivery.View
	if err := e.configured(); err != nil {
		return out, err
	}
	if p.Kind != identity.Device {
		return out, fault.New(fault.Forbidden, "Original claimed provider device required")
	}
	if validID(call) != nil || !validKey(key) {
		return out, invalid()
	}
	r, err := (outbox.Idempotency{DB: e.transfer.DB}).DoAuthorized(ctx, outbox.Command{Principal: p.UserID, PrincipalVersion: p.Version, Operation: "reserveOriginalBlindDelivery", Resource: call, Key: key, Request: []byte(`{}`)}, func(tx pgx.Tx) error { return authorize(ctx, tx, p) }, func(tx pgx.Tx) (outbox.StoredResult, error) {
		c, err := e.frozenTx(ctx, tx, p, call)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		var original string
		err = tx.QueryRow(ctx, `SELECT id FROM p11.blind_delivery_intents WHERE call_id=$1`, call).Scan(&original)
		if err == nil {
			return reference(original)
		}
		if err != pgx.ErrNoRows {
			return outbox.StoredResult{}, err
		}
		c, err = e.transfer.callTx(ctx, tx, p, call, false)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		r, err := e.readTx(ctx, tx, c, false)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		live, err := liveTx(ctx, tx, r)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		if !live || r.claimDevice == nil || *r.claimDevice != p.DeviceID || r.local == "" || c.attemptState != "RUNNING" {
			return outbox.StoredResult{}, unavailable()
		}
		now, err := nowTx(ctx, tx)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		until := earlier(now.Add(30*time.Minute), c.deadline.Add(30*time.Minute))
		for _, expiry := range []string{c.buyerBundle.Expires, c.sellerBundle.Expires} {
			t, er := cipherwire.CanonicalTime(expiry)
			if er != nil {
				return outbox.StoredResult{}, er
			}
			until = earlier(until, t)
		}
		if !now.Before(until) {
			return outbox.StoredResult{}, unavailable()
		}
		id := ids.New("del")
		object, err := e.transfer.insertObjectTx(ctx, tx, c, "SELLER_TO_BUYER", "OUTPUT", id, "1", until, now)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO p11.blind_delivery_intents(id,profile,call_id,lease_id,output_object_id,state,created_at,expires_at) VALUES($1,'P11_BLIND_DELIVERY_1',$2,$3,$4,'RESERVED',$5,$6)`, id, call, r.lease.ID, object, now, until)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		return reference(id)
	})
	if err != nil {
		return out, err
	}
	out, err = e.transfer.GetDelivery(ctx, p, call)
	if err == nil && out.ID != r.Reference {
		return blinddelivery.View{}, unavailable()
	}
	out.Replayed = r.Replayed
	return out, err
}

func (s *Service) deliveryTx(ctx context.Context, tx pgx.Tx, c callRow) (blinddelivery.View, error) {
	var out blinddelivery.View
	var object string
	var receipt []byte
	err := tx.QueryRow(ctx, `SELECT i.id,i.profile,i.call_id,i.lease_id,i.output_object_id,i.state,coalesce(i.asset_id::text,''),coalesce(i.envelope_id::text,''),r.receipt_raw FROM p11.blind_delivery_intents i LEFT JOIN p11.blind_delivery_receipts r ON r.delivery_id=i.id WHERE i.call_id=$1`, c.id).Scan(&out.ID, &out.Profile, &out.Call, &out.Lease, &object, &out.State, &out.Asset, &out.Envelope, &receipt)
	if err == pgx.ErrNoRows {
		return out, fault.New(fault.NotFound, "Original ciphertext output has not been reserved")
	}
	if err != nil {
		return out, err
	}
	out.Output, err = s.objectTx(ctx, tx, c, object, false)
	if err != nil {
		return out, err
	}
	if out.Output.Context.Delivery != out.ID || out.Output.Context.DeliveryRevision != "1" {
		return out, unavailable()
	}
	if len(receipt) > 0 {
		var r blinddelivery.Receipt
		now, err := nowTx(ctx, tx)
		if err != nil {
			return out, err
		}
		if canonicaljson.DecodeExact(receipt, &r, blinddelivery.MaximumReceipt) != nil || r.Verify(out.Output, now) != nil || r.Delivery != out.ID || r.Outcome != out.State {
			return out, unavailable()
		}
		out.Receipt = &r
	}
	return out, nil
}
func (s *Service) GetDelivery(ctx context.Context, p identity.Principal, call string) (blinddelivery.View, error) {
	var out blinddelivery.View
	if err := s.configured(); err != nil {
		return out, err
	}
	if validID(call) != nil {
		return out, invalid()
	}
	err := s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		c, err := s.outputCallTx(ctx, tx, p, call)
		if err != nil {
			return err
		}
		out, err = s.deliveryTx(ctx, tx, c)
		return err
	})
	return out, err
}

// RecordReadReceipt stores the original buyer assertion, independently of
// acceptances, trusted usage and budget settlement. Unknown responses recover
// the same immutable signed bytes; they never sign another outcome.
func (s *Service) RecordReadReceipt(ctx context.Context, p identity.Principal, call string, in blinddelivery.Receipt, key string) (blinddelivery.View, error) {
	var out blinddelivery.View
	if err := s.configured(); err != nil {
		return out, err
	}
	if p.Kind != identity.UserSession {
		return out, fault.New(fault.Forbidden, "Original buyer session and receipt key required")
	}
	if validID(call) != nil || in.Validate() != nil || in.Call != call || !validKey(key) {
		return out, invalid()
	}
	raw, err := in.Bytes()
	if err != nil {
		return out, invalid()
	}
	r, err := (outbox.Idempotency{DB: s.DB}).DoAuthorized(ctx, outbox.Command{Principal: p.UserID, PrincipalVersion: p.Version, Operation: "recordOriginalBlindReadReceipt", Resource: call, Key: key, Request: raw}, func(tx pgx.Tx) error { return authorize(ctx, tx, p) }, func(tx pgx.Tx) (outbox.StoredResult, error) {
		c, err := s.outputCallTx(ctx, tx, p, call)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		v, err := s.deliveryTx(ctx, tx, c)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		now, err := nowTx(ctx, tx)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		if in.Verify(v.Output, now) != nil || in.Delivery != v.ID || in.Buyer != p.UserID {
			return outbox.StoredResult{}, invalid()
		}
		if v.Receipt != nil {
			if *v.Receipt != in {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Original private-read receipt is already final")
			}
			return reference(v.ID)
		}
		if v.State != "READY" {
			return outbox.StoredResult{}, unavailable()
		}
		var ready time.Time
		err = tx.QueryRow(ctx, `SELECT ready_at FROM p11.blind_delivery_intents WHERE id=$1`, v.ID).Scan(&ready)
		created, _ := cipherwire.CanonicalTime(in.Created)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		if created.Before(ready) {
			return outbox.StoredResult{}, invalid()
		}
		_, err = tx.Exec(ctx, `INSERT INTO p11.blind_delivery_receipts(id,delivery_id,profile,receipt_key_id,receipt_hash,receipt_raw,outcome,created_at,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, in.ID, v.ID, in.Profile, in.ReceiptKey, in.Digest(), raw, in.Outcome, created, now)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		_, err = tx.Exec(ctx, `UPDATE p11.blind_delivery_intents SET state=$2 WHERE id=$1 AND state='READY'`, v.ID, in.Outcome)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		payload, _ := canonicaljson.Encode(map[string]string{"call_id": call, "delivery_id": v.ID, "receipt_id": in.ID, "outcome": in.Outcome}, 4096)
		_, err = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'BLIND_DELIVERY',$2,2,'OriginalPrivateReadClaimRecorded','3.0',$3,'PENDING')`, ids.New("evt"), v.ID, payload)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		return reference(v.ID)
	})
	if err != nil {
		return out, err
	}
	out, err = s.GetDelivery(ctx, p, call)
	out.Replayed = r.Replayed
	return out, err
}
