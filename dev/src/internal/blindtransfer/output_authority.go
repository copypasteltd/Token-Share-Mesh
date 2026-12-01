package blindtransfer

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/endpointregistry"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/trade"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/money"
	"p11.local/compute/shared/strictjson"
)

// objectCallTx keeps compute admission strict. Only a previously reserved
// original OUTPUT has a separate bounded transport lifetime. It cannot create
// work, extend compute, select another owner or obtain a replacement key.
func (s *Service) objectCallTx(ctx context.Context, tx pgx.Tx, p identity.Principal, call, object string) (callRow, error) {
	var purpose string
	err := tx.QueryRow(ctx, `SELECT purpose FROM p11.blind_objects WHERE id=$1 AND call_id=$2`, object, call).Scan(&purpose)
	if err == pgx.ErrNoRows {
		return callRow{}, fault.New(fault.NotFound, "Original cipher object not found")
	}
	if err != nil {
		return callRow{}, err
	}
	if purpose == "OUTPUT" {
		return s.outputCallTx(ctx, tx, p, call)
	}
	return s.callTx(ctx, tx, p, call, false)
}

// outputCallTx validates current original identities and pinned public keys,
// but does not require a new sale, current funding eligibility or GPU owner.
// Natural compute expiry/acknowledged cleanup cannot erase produced output.
// Explicit call/key/device revocation still closes the original transport.
func (s *Service) outputCallTx(ctx context.Context, tx pgx.Tx, p identity.Principal, id string) (callRow, error) {
	var c callRow
	if err := authorize(ctx, tx, p); err != nil {
		return c, err
	}
	err := tx.QueryRow(ctx, `SELECT order_id,buyer_id,seller_id,device_id,device_fingerprint FROM p11.blind_calls WHERE id=$1`, id).Scan(&c.order, &c.buyer, &c.seller, &c.device, &c.deviceFingerprint)
	if err == pgx.ErrNoRows || err == nil && !c.owns(p) {
		return c, fault.New(fault.NotFound, "Original output call not found")
	}
	if err != nil {
		return c, err
	}
	var buyer, seller, hash, mode, privacy string
	var raw []byte
	var maximum money.Fen
	var contract trade.Contract
	err = tx.QueryRow(ctx, `SELECT buyer_id,seller_id,contract_hash,mode,privacy,contract_snapshot,max_amount_fen FROM p11.orders WHERE id=$1 FOR UPDATE`, c.order).Scan(&buyer, &seller, &hash, &mode, &privacy, &raw, &maximum)
	if err != nil {
		return c, err
	}
	if strictjson.Decode(raw, &contract, 65536) != nil {
		return c, unavailable()
	}
	digest, err := contract.Digest()
	if err != nil || digest != hash || contract.Hash != hash || contract.SellerID != seller || contract.BudgetFen != maximum || mode != "E2E" || privacy != "PLATFORM_BLIND" || contract.Policy.Mode != mode || contract.Policy.Privacy != privacy {
		return c, unavailable()
	}
	err = tx.QueryRow(ctx, `SELECT id,client_call_id,request_hash,order_id,buyer_id,seller_id,contract_hash,funding_id,payment_id,attempt_id,device_id,capability_id,resource_id,device_fingerprint,buyer_recipient_id,buyer_bundle_hash,seller_recipient_id,seller_bundle_hash,local_policy_id,environment_digest,public_model,protocol,reservation_id,maximum_fen,deadline,state FROM p11.blind_calls WHERE id=$1 FOR SHARE`, id).Scan(&c.id, &c.client, &c.requestHash, &c.order, &c.buyer, &c.seller, &c.contract, &c.funding, &c.payment, &c.attempt, &c.device, &c.capability, &c.resource, &c.deviceFingerprint, &c.buyerRecipient, &c.buyerHash, &c.sellerRecipient, &c.sellerHash, &c.policy, &c.environment, &c.model, &c.protocol, &c.reservation, &c.maximum, &c.deadline, &c.state)
	if err != nil {
		return c, err
	}
	if !c.owns(p) || c.buyer != buyer || c.seller != seller || c.contract != hash || c.state != "ACTIVE" && c.state != "EXPIRED" || c.model != contract.Spec.ModelID || c.protocol != contract.Policy.Protocol {
		return c, unavailable()
	}
	bindings := 0
	for _, b := range contract.Bindings {
		if b.DeviceID == c.device && b.CapabilityID == c.capability && b.EnvironmentDigest == c.environment {
			bindings++
		}
	}
	if bindings != 1 {
		return c, unavailable()
	}
	var valid bool
	err = tx.QueryRow(ctx, `SELECT j.state,a.state,a.fencing_token::text,
j.blind_call_id=$1 AND j.current_attempt_id=a.id AND j.fencing_token=a.fencing_token AND j.invocation_profile='UNBOUND_JOB'
AND a.id=$2 AND a.device_id=$3 AND a.resource_id=$4 AND a.capability_id=$5 AND a.recipient_id=$6
AND i.call_id=j.id AND i.lease_id=be.id AND l.blind_admission_id=be.id AND be.call_id=j.id
AND be.profile='P11_E2E_TEXT_ADMISSION_1' AND l.attempt_id=a.id AND l.job_id=j.id AND l.fencing_token=a.fencing_token AND l.resource_lock_generation=a.resource_lock_generation
FROM p11.jobs j JOIN p11.attempts a ON a.id=$2 AND a.job_id=j.id
JOIN p11.blind_delivery_intents i ON i.call_id=j.id JOIN p11.blind_execution_leases be ON be.id=i.lease_id JOIN p11.execution_leases l ON l.id=be.id WHERE j.id=$1 FOR SHARE OF j,a,i,be,l`, c.id, c.attempt, c.device, c.resource, c.capability, c.sellerRecipient).Scan(&c.jobState, &c.attemptState, &c.fence, &valid)
	if err == pgx.ErrNoRows {
		return c, unavailable()
	}
	if err != nil {
		return c, err
	}
	if !valid {
		return c, unavailable()
	}
	now, err := nowTx(ctx, tx)
	if err != nil {
		return c, err
	}
	c.buyerBundle, err = endpointregistry.BoundTx(ctx, tx, c.buyerRecipient, c.buyerHash, c.buyer, "", "BUYER", true, now)
	if err != nil {
		return c, err
	}
	c.sellerBundle, err = endpointregistry.BoundTx(ctx, tx, c.sellerRecipient, c.sellerHash, c.seller, c.device, "SELLER", true, now)
	return c, err
}
