package blindtransfer

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/budget"
	"p11.local/compute/internal/endpointregistry"
	"p11.local/compute/internal/fundguard"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/market"
	"p11.local/compute/internal/trade"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/money"
	"p11.local/compute/shared/strictjson"
	"reflect"
	"time"
)

type original struct {
	contract            trade.Contract
	hash, buyer, seller string
	deadline            time.Time
	funding             fundguard.Grant
	offer               market.Service
}

// Order UPDATE is taken directly: budget and job transitions must never upgrade
// a previously held shared parent lock after taking child/directory locks.
func (s *Service) originalTx(ctx context.Context, tx pgx.Tx, order string) (original, error) {
	var o original
	var raw []byte
	var mode, privacy string
	var maximum money.Fen
	e := tx.QueryRow(ctx, `SELECT buyer_id,seller_id,contract_hash,contract_snapshot,deadline,max_amount_fen,mode,privacy FROM p11.orders WHERE id=$1 FOR UPDATE`, order).Scan(&o.buyer, &o.seller, &o.hash, &raw, &o.deadline, &maximum, &mode, &privacy)
	if e == pgx.ErrNoRows {
		return o, fault.New(fault.NotFound, "Original order not found")
	}
	if e != nil {
		return o, e
	}
	if strictjson.Decode(raw, &o.contract, 65536) != nil {
		return o, unavailable()
	}
	hash, e := o.contract.Digest()
	if e != nil || hash != o.hash || o.contract.Hash != o.hash || o.contract.SellerID != o.seller || o.buyer == o.seller || o.contract.BudgetFen != maximum || mode != "E2E" || privacy != "PLATFORM_BLIND" || o.contract.Policy.Mode != mode || o.contract.Policy.Privacy != privacy {
		return o, unavailable()
	}
	o.funding, e = fundguard.CurrentTx(ctx, tx, order, "", s.PaymentEnvironment)
	if e != nil {
		return o, e
	}
	if o.funding.Buyer != o.buyer || o.funding.Seller != o.seller || o.funding.ContractHash != o.hash || o.funding.Amount != maximum {
		return o, unavailable()
	}
	o.deadline = earlier(o.deadline, o.funding.ValidUntil)
	o.offer, e = (market.Catalog{DB: s.DB}).LoadConfirmedTx(ctx, tx, o.contract.ListingID, o.contract.ListingRevision)
	if e != nil {
		return o, e
	}
	c, v := o.contract, o.offer
	if c.SellerID != v.SellerID || c.Policy != v.Policy || c.SKU != v.SKU || c.Spec.ModelID != v.Spec.ModelID || c.Spec.WorkflowID != v.Spec.WorkflowID || c.Spec.InputTokenLimit > v.Spec.InputTokenLimit || c.Spec.OutputTokenLimit > v.Spec.OutputTokenLimit || !reflect.DeepEqual(c.Bindings, v.Bindings) || !reflect.DeepEqual(c.Price, v.Price) {
		return o, unavailable()
	}
	o.deadline = earlier(o.deadline, o.offer.ValidUntil)
	return o, nil
}
func scope(c callRow) budget.Scope {
	return budget.Scope{OrderID: c.order, BuyerID: c.buyer, SellerID: c.seller, ContractHash: c.contract}
}

func (s *Service) callTx(ctx context.Context, tx pgx.Tx, p identity.Principal, id string, change bool) (callRow, error) {
	var c callRow
	if e := authorize(ctx, tx, p); e != nil {
		return c, e
	}
	// This first selector contains no secrets and acquires no child lock. These
	// immutable IDs are rechecked after acquiring the original order parent.
	e := tx.QueryRow(ctx, `SELECT order_id,buyer_id,seller_id,device_id,device_fingerprint FROM p11.blind_calls WHERE id=$1`, id).Scan(&c.order, &c.buyer, &c.seller, &c.device, &c.deviceFingerprint)
	if e == pgx.ErrNoRows {
		return c, fault.New(fault.NotFound, "Original blind call not found")
	}
	if e != nil {
		return c, e
	}
	if !c.owns(p) {
		return c, fault.New(fault.NotFound, "Original blind call not found")
	}
	o, e := s.originalTx(ctx, tx, c.order)
	if e != nil {
		return c, e
	}
	q := `SELECT id,client_call_id,request_hash,order_id,buyer_id,seller_id,contract_hash,funding_id,payment_id,attempt_id,device_id,capability_id,resource_id,device_fingerprint,buyer_recipient_id,buyer_bundle_hash,seller_recipient_id,seller_bundle_hash,local_policy_id,environment_digest,public_model,protocol,reservation_id,maximum_fen,deadline,state FROM p11.blind_calls WHERE id=$1`
	if change {
		q += " FOR UPDATE"
	} else {
		q += " FOR SHARE"
	}
	e = tx.QueryRow(ctx, q, id).Scan(&c.id, &c.client, &c.requestHash, &c.order, &c.buyer, &c.seller, &c.contract, &c.funding, &c.payment, &c.attempt, &c.device, &c.capability, &c.resource, &c.deviceFingerprint, &c.buyerRecipient, &c.buyerHash, &c.sellerRecipient, &c.sellerHash, &c.policy, &c.environment, &c.model, &c.protocol, &c.reservation, &c.maximum, &c.deadline, &c.state)
	if e != nil {
		return c, e
	}
	now, e := nowTx(ctx, tx)
	if e != nil {
		return c, e
	}
	if !c.owns(p) || c.buyer != o.buyer || c.seller != o.seller || c.contract != o.hash || c.funding != o.funding.ID || c.payment != o.funding.Payment || c.state != "ACTIVE" || !now.Before(c.deadline) || c.deadline.After(o.deadline) {
		return c, unavailable()
	}
	matches := 0
	for _, binding := range o.contract.Bindings {
		if binding.DeviceID == c.device && binding.CapabilityID == c.capability && binding.EnvironmentDigest == c.environment {
			matches++
		}
	}
	if matches != 1 || c.model != o.contract.Spec.ModelID || c.protocol != o.contract.Policy.Protocol {
		return c, unavailable()
	}
	b, e := budget.LookupTx(ctx, tx, scope(c), c.id)
	if e != nil {
		return c, e
	}
	if b.Reservation.ID != c.reservation || b.Reservation.State != "RESERVED" || b.Reservation.MaximumFen != c.maximum || b.Reservation.Profile != budget.Profile || b.Reservation.PurposeKind != "JOB" {
		return c, unavailable()
	}
	var recipient, resource, capability, device, profile string
	var current *string
	e = tx.QueryRow(ctx, `SELECT j.state,j.invocation_profile,j.current_attempt_id,j.fencing_token::text,a.state,a.recipient_id,a.resource_id,a.capability_id,a.device_id
FROM p11.jobs j JOIN p11.attempts a ON a.id=$2 AND a.job_id=j.id AND a.order_id=j.order_id AND a.seller_id=j.seller_id AND a.fencing_token=j.fencing_token WHERE j.id=$1 AND j.blind_call_id=$1 FOR UPDATE OF j,a`, c.id, c.attempt).Scan(&c.jobState, &profile, &current, &c.fence, &c.attemptState, &recipient, &resource, &capability, &device)
	if e != nil {
		return c, e
	}
	if profile != "UNBOUND_JOB" || current == nil || *current != c.attempt || resource != c.resource || device != c.device || capability != c.capability || recipient != c.sellerRecipient || c.jobState != "INPUT_PENDING" && c.jobState != "QUEUED" && c.jobState != "RUNNING" && c.jobState != "VALIDATING" && c.jobState != "WAITING_BUYER" || c.attemptState != "PREPARED" && c.attemptState != "ISSUED" && c.attemptState != "ACKED" && c.attemptState != "RUNNING" && c.attemptState != "DELIVERED" {
		return c, unavailable()
	}
	var valid bool
	e = tx.QueryRow(ctx, `SELECT auth_key_digest=$3 AND identity_profile='ED25519_DEVICE_1' AND state NOT IN ('REVOKED','RETIRED','QUARANTINED') FROM p11.devices WHERE id=$1 AND seller_id=$2 FOR SHARE`, c.device, c.seller, c.deviceFingerprint).Scan(&valid)
	if e != nil {
		return c, e
	}
	if !valid {
		return c, unavailable()
	}
	c.buyerBundle, e = endpointregistry.BoundTx(ctx, tx, c.buyerRecipient, c.buyerHash, c.buyer, "", "BUYER", true, now)
	if e != nil {
		return c, e
	}
	c.sellerBundle, e = endpointregistry.BoundTx(ctx, tx, c.sellerRecipient, c.sellerHash, c.seller, c.device, "SELLER", true, now)
	return c, e
}
