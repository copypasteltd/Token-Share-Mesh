package blindtransfer

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/budget"
	"p11.local/compute/internal/endpointregistry"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/market"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/internal/pricing"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"time"
)

// Prepare binds a content-free original call and reserves its frozen worst-case
// price. It does not acquire the physical resource or issue any execution lease.
// A persistent client_call_id survives commit-unknown and idempotency retention.
func (s *Service) Prepare(ctx context.Context, p identity.Principal, order string, in blindwire.Prepare, key string) (blindwire.Call, error) {
	if e := s.configured(); e != nil {
		return blindwire.Call{}, e
	}
	if p.Kind != identity.UserSession {
		return blindwire.Call{}, fault.New(fault.Forbidden, "Original buyer session required")
	}
	if validID(order) != nil || in.Validate() != nil || !validKey(key) {
		return blindwire.Call{}, invalid()
	}
	raw, _ := json.Marshal(struct {
		Order    string            `json:"order_id"`
		Original blindwire.Prepare `json:"original"`
	}{order, in})
	hash := outbox.Digest(append([]byte(blindwire.CallProfile+"\x00"), raw...))
	result, e := (outbox.Idempotency{DB: s.DB}).DoAuthorized(ctx, outbox.Command{Principal: p.UserID, PrincipalVersion: p.Version, Operation: "prepareOriginalBlindCall", Resource: order, Key: key, Request: raw}, func(tx pgx.Tx) error { return authorize(ctx, tx, p) }, func(tx pgx.Tx) (outbox.StoredResult, error) {
		o, e := s.originalTx(ctx, tx, order)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if o.buyer != p.UserID {
			return outbox.StoredResult{}, fault.New(fault.NotFound, "Original order not found")
		}
		if e = ownerLock(ctx, tx, p.UserID); e != nil {
			return outbox.StoredResult{}, e
		}
		var existing, digest string
		e = tx.QueryRow(ctx, `SELECT id,request_hash FROM p11.blind_calls WHERE buyer_id=$1 AND client_call_id=$2`, p.UserID, in.ClientCall).Scan(&existing, &digest)
		if e == nil {
			if digest != hash {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Original client call is already bound to different metadata")
			}
			return reference(existing)
		}
		if e != pgx.ErrNoRows {
			return outbox.StoredResult{}, e
		}
		c := o.contract
		if o.offer.Availability != "AVAILABLE" || c.Price.Unit != pricing.MillionTokens || c.Spec.InputTokenLimit < 1 || c.Spec.OutputTokenLimit < 1 || c.Spec.OutputTokenLimit > 32768 || c.DeadlineSec < 1 || c.DeadlineSec > 86400 ||
			c.Policy.Protocol != "P11_CHAT_TEXT_NATIVE_1" && c.Policy.Protocol != "P11_RESPONSES_TEXT_NATIVE_1" && c.Policy.Protocol != "P11_MESSAGES_TEXT_NATIVE_1" {
			return outbox.StoredResult{}, unavailable()
		}
		var deviceID string
		e = tx.QueryRow(ctx, `SELECT device_id FROM p11.endpoint_public_bundles WHERE recipient_id=$1 AND bundle_hash=$2 AND owner_id=$3 AND role='SELLER'`, in.SellerRecipient, in.SellerBundle, o.seller).Scan(&deviceID)
		if e == pgx.ErrNoRows {
			return outbox.StoredResult{}, unavailable()
		}
		if e != nil {
			return outbox.StoredResult{}, e
		}
		var binding market.Binding
		matches := 0
		for _, b := range c.Bindings {
			if b.DeviceID == deviceID {
				binding = b
				matches++
			}
		}
		listed := false
		for _, d := range c.DeviceIDs {
			if d == deviceID {
				listed = true
			}
		}
		if matches != 1 || !listed {
			return outbox.StoredResult{}, unavailable()
		}
		var resource, fingerprint string
		e = tx.QueryRow(ctx, `SELECT cp.resource_id,d.auth_key_digest FROM p11.capabilities cp JOIN p11.devices d ON d.id=cp.device_id AND d.seller_id=cp.seller_id
WHERE cp.id=$1 AND cp.device_id=$2 AND cp.seller_id=$3 AND cp.kernel_environment_ref=$4 AND cp.kernel_environment_digest=$5
AND cp.mode='E2E' AND cp.privacy='PLATFORM_BLIND' AND cp.protocol_profile=$6 AND cp.state='QUALIFIED'
AND d.identity_profile='ED25519_DEVICE_1' AND d.state NOT IN ('REVOKED','RETIRED','QUARANTINED') FOR SHARE OF cp,d`, binding.CapabilityID, deviceID, o.seller, binding.EnvironmentRef, binding.EnvironmentDigest, c.Policy.Protocol).Scan(&resource, &fingerprint)
		if e == pgx.ErrNoRows {
			return outbox.StoredResult{}, unavailable()
		}
		if e != nil {
			return outbox.StoredResult{}, e
		}
		now, e := nowTx(ctx, tx)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		buyer, e := endpointregistry.BoundTx(ctx, tx, in.BuyerRecipient, in.BuyerBundle, p.UserID, "", "BUYER", false, now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		seller, e := endpointregistry.BoundTx(ctx, tx, in.SellerRecipient, in.SellerBundle, o.seller, deviceID, "SELLER", false, now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		until := earlier(o.deadline, now.Add(time.Duration(c.DeadlineSec)*time.Second))
		for _, b := range []string{buyer.Expires, seller.Expires} {
			stamp, e := time.Parse(time.RFC3339Nano, b)
			if e != nil {
				return outbox.StoredResult{}, unavailable()
			}
			until = earlier(until, stamp.Truncate(time.Microsecond))
		}
		if !now.Add(time.Second).Before(until) {
			return outbox.StoredResult{}, unavailable()
		}
		maximum, e := c.Price.Amount(pricing.Usage{InputTokens: &c.Spec.InputTokenLimit, OutputTokens: &c.Spec.OutputTokenLimit})
		if e != nil {
			return outbox.StoredResult{}, e
		}
		if maximum < 1 {
			return outbox.StoredResult{}, unavailable()
		}
		row := callRow{id: ids.New("job"), client: in.ClientCall, requestHash: hash, order: order, buyer: p.UserID, seller: o.seller, contract: o.hash, funding: o.funding.ID, payment: o.funding.Payment, attempt: ids.New("att"), device: deviceID, capability: binding.CapabilityID, resource: resource, deviceFingerprint: fingerprint, buyerRecipient: in.BuyerRecipient, buyerHash: in.BuyerBundle, sellerRecipient: in.SellerRecipient, sellerHash: in.SellerBundle, policy: in.LocalPolicy, environment: binding.EnvironmentDigest, model: c.Spec.ModelID, protocol: c.Policy.Protocol, reservation: ids.New("bgt"), maximum: maximum, deadline: until, state: "ACTIVE", fence: "1", buyerBundle: buyer, sellerBundle: seller}
		caller := outbox.Digest([]byte(blindwire.CallProfile + ":" + p.UserID + ":" + in.ClientCall))
		_, e = tx.Exec(ctx, `INSERT INTO p11.jobs(id,order_id,seller_id,caller_key,request_digest,state,deadline,blind_call_id,fencing_token,current_attempt_id,created_at)
VALUES($1,$2,$3,$4,$5,'INPUT_PENDING',$6,$1,1,$7,$8)`, row.id, order, o.seller, caller, hash, until, row.attempt, now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		_, e = budget.ReserveIdentifiedTx(ctx, tx, scope(row), budget.Request{PurposeRef: row.id, PurposeKind: "JOB", MaximumFen: maximum}, row.reservation)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.attempts(id,job_id,order_id,seller_id,device_id,resource_id,capability_id,fencing_token,recipient_id,state)
VALUES($1,$2,$3,$4,$5,$6,$7,1,$8,'PREPARED')`, row.attempt, row.id, order, row.seller, deviceID, resource, row.capability, in.SellerRecipient)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.blind_calls(id,profile,client_call_id,request_hash,order_id,buyer_id,seller_id,contract_hash,funding_id,payment_id,attempt_id,device_id,capability_id,resource_id,device_fingerprint,buyer_recipient_id,buyer_bundle_hash,seller_recipient_id,seller_bundle_hash,local_policy_id,environment_digest,public_model,protocol,reservation_id,maximum_fen,deadline,state,created_at)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,'ACTIVE',$27)`, row.id, blindwire.CallProfile, in.ClientCall, hash, order, row.buyer, row.seller, row.contract, row.funding, row.payment, row.attempt, row.device, row.capability, row.resource, row.deviceFingerprint, row.buyerRecipient, row.buyerHash, row.sellerRecipient, row.sellerHash, row.policy, row.environment, row.model, row.protocol, row.reservation, maximum, until, now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		_, e = s.insertObjectTx(ctx, tx, row, "BUYER_TO_SELLER", "INPUT", "", "", earlier(until, now.Add(10*time.Minute)), now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		return reference(row.id)
	})
	if e != nil {
		return blindwire.Call{}, e
	}
	out, e := s.GetCall(ctx, p, result.Reference)
	out.Replayed = result.Replayed
	out.Input.Replayed = result.Replayed
	return out, e
}

func (s *Service) GetCall(ctx context.Context, p identity.Principal, id string) (blindwire.Call, error) {
	var out blindwire.Call
	if e := s.configured(); e != nil {
		return out, e
	}
	if validID(id) != nil {
		return out, invalid()
	}
	e := s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		c, e := s.callTx(ctx, tx, p, id, false)
		if e != nil {
			return e
		}
		var object string
		e = tx.QueryRow(ctx, `SELECT id FROM p11.blind_objects WHERE call_id=$1 AND purpose='INPUT' AND direction='BUYER_TO_SELLER'`, id).Scan(&object)
		if e != nil {
			return e
		}
		input, e := s.objectTx(ctx, tx, c, object, false)
		if e != nil {
			return e
		}
		out = blindwire.Call{Profile: blindwire.CallProfile, ID: id, State: c.state, Input: input, Reservation: c.reservation, ReservedFen: strconv.FormatInt(int64(c.maximum), 10)}
		return nil
	})
	return out, e
}
