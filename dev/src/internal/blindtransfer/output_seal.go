package blindtransfer

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"time"
)

// Complete only from the fully inspected original wire, in the same SQL
// transaction as READY. The envelope references the actual signed header; the
// delivery carries the actual ciphertext manifest, never a public plaintext
// digest or a fabricated success/usage/acceptance record.
func (s *Service) completeOutputTx(ctx context.Context, tx pgx.Tx, c callRow, o blindwire.Object, summary cipherwire.OpaqueSummary) error {
	var id, state string
	var until, ready time.Time
	err := tx.QueryRow(ctx, `SELECT i.id,i.state,i.expires_at,ob.ready_at FROM p11.blind_delivery_intents i JOIN p11.blind_objects ob ON ob.id=i.output_object_id WHERE i.call_id=$1 AND i.output_object_id=$2 FOR UPDATE OF i`, c.id, o.Context.Object).Scan(&id, &state, &until, &ready)
	if err != nil {
		return err
	}
	if state != "RESERVED" || id != o.Context.Delivery || o.Context.DeliveryRevision != "1" || summary.ManifestHash != o.ManifestHash || summary.Header.Context != summary.Context || summary.Context.Delivery != id {
		return unavailable()
	}
	asset, envelope := ids.New("ast"), ids.New("env")
	_, err = tx.Exec(ctx, `INSERT INTO p11.assets(id,order_id,owner_id,job_id,attempt_id,visibility,state,storage_key,storage_digest,bytes,media_type,expires_at,created_at) VALUES($1,$2,$3,$4,$5,'CIPHERTEXT','READY',$6,$7,$8,'application/octet-stream',$9,$10)`, asset, c.order, c.buyer, c.id, c.attempt, "blind:"+o.Context.Object, o.Manifest.CipherHash, summary.CipherBytes, until, ready)
	if err != nil {
		return err
	}
	h := summary.Header
	_, err = tx.Exec(ctx, `INSERT INTO p11.envelopes(id,job_id,attempt_id,fencing_token,recipient_id,asset_id,context_hash,profile_id,sealed_key,stream_header,sender_signature,created_at) VALUES($1,$2,$3,$4::bigint,$5,$6,$7,$8,$9,$10,$11,$12)`, envelope, c.id, c.attempt, c.fence, c.buyerRecipient, asset, o.Manifest.ContextHash, cipherwire.Profile, h.Sealed, h.Context.StreamHeader, h.Signature, ready)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO p11.deliveries(id,job_id,attempt_id,fencing_token,revision,manifest_hash,asset_ids,state,created_at) VALUES($1,$2,$3,$4::bigint,1,$5,$6,'WAITING_BUYER',$7)`, id, c.id, c.attempt, c.fence, o.ManifestHash, []string{asset}, ready)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE p11.blind_delivery_intents SET state='READY',asset_id=$2,envelope_id=$3,ready_at=$4 WHERE id=$1 AND state='RESERVED'`, id, asset, envelope, ready)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE p11.attempts SET state='DELIVERED',version=version+1 WHERE id=$1 AND state IN ('ACKED','RUNNING')`, c.attempt)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE p11.jobs SET state='WAITING_BUYER',version=version+1 WHERE id=$1 AND blind_call_id=$1 AND state IN ('RUNNING','QUEUED','UNVERIFIED')`, c.id)
	return err
}

// Called only after the original revoked/expired object's chunks were deleted
// in this same parent-locked transaction. The asset contains no second copy of
// the payload; its original envelope/manifest metadata remains retained.
func retireOutputAssetsTx(ctx context.Context, tx pgx.Tx, call string) error {
	_, err := tx.Exec(ctx, `UPDATE p11.assets a SET state='DELETE_PENDING',version=version+1 FROM p11.blind_delivery_intents i JOIN p11.blind_objects ob ON ob.id=i.output_object_id WHERE i.call_id=$1 AND a.id=i.asset_id AND a.state='READY' AND ob.state IN ('REVOKED','EXPIRED') AND NOT EXISTS(SELECT 1 FROM p11.blind_chunks ch WHERE ch.object_id=ob.id)`, call)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE p11.assets a SET state='DELETED',deleted_at=clock_timestamp(),version=version+1 FROM p11.blind_delivery_intents i JOIN p11.blind_objects ob ON ob.id=i.output_object_id WHERE i.call_id=$1 AND a.id=i.asset_id AND a.state='DELETE_PENDING' AND ob.state IN ('REVOKED','EXPIRED') AND NOT EXISTS(SELECT 1 FROM p11.blind_chunks ch WHERE ch.object_id=ob.id)`, call)
	return err
}
