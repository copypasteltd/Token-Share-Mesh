// Package blindtransfer persists original ciphertext under current C2C order
// authority. Public signature/opaque framing checks never assert private END,
// provider execution consent, resource ownership, acceptance or trusted usage.
package blindtransfer

import (
	"context"
	"crypto/ed25519"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/internal/persistence"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/endpointwire"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/money"
	"strconv"
	"time"
)

type Service struct {
	DB                 *persistence.DB
	PaymentEnvironment string
}

func (s *Service) UsesDB(db *persistence.DB) bool { return s != nil && s.DB != nil && s.DB == db }
func (s *Service) configured() error {
	if s == nil || s.DB == nil || s.PaymentEnvironment != "SANDBOX" && s.PaymentEnvironment != "PRODUCTION" {
		return fault.New(fault.Unavailable, "Original blind transport is not configured")
	}
	return nil
}
func invalid() error {
	return fault.New(fault.Invalid, "Exact original public cipher metadata required")
}
func unavailable() error {
	return fault.New(fault.Conflict, "Current original blind call authority required; no seller, key or privacy replacement is selected")
}
func nowTx(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var now time.Time
	e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now.UTC(), e
}
func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}
func ownerLock(ctx context.Context, tx pgx.Tx, buyer string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "P11_BLIND_OWNER_1:"+buyer)
	return e
}
func authorize(ctx context.Context, tx pgx.Tx, p identity.Principal) error {
	switch p.Kind {
	case identity.UserSession:
		return identity.RequireRoleTx(ctx, tx, p, "cipher:transfer", "BUYER", true)
	case identity.Device:
		return identity.RequireDeviceReadTx(ctx, tx, p, "cipher:transfer")
	default:
		return fault.New(fault.Forbidden, "Original buyer session or provider device proof required")
	}
}

type callRow struct {
	id, client, requestHash, order, buyer, seller, contract, funding, payment, attempt                      string
	device, capability, resource, deviceFingerprint, buyerRecipient, buyerHash, sellerRecipient, sellerHash string
	policy, environment, model, protocol, reservation, state, jobState, attemptState, fence                 string
	maximum                                                                                                 money.Fen
	deadline                                                                                                time.Time
	buyerBundle, sellerBundle                                                                               endpointwire.Bundle
}

func (c callRow) owns(p identity.Principal) bool {
	return p.Kind == identity.UserSession && p.UserID == c.buyer || p.Kind == identity.Device && p.UserID == c.seller && p.DeviceID == c.device && p.DeviceFingerprint == c.deviceFingerprint
}
func (c callRow) sender(p identity.Principal, direction string) bool {
	return direction == "BUYER_TO_SELLER" && p.Kind == identity.UserSession && p.UserID == c.buyer || direction == "SELLER_TO_BUYER" && p.Kind == identity.Device && p.UserID == c.seller && p.DeviceID == c.device && p.DeviceFingerprint == c.deviceFingerprint
}
func (c callRow) base(id, stream, direction, purpose string, until time.Time) cipherwire.Context {
	sender, receiver := c.buyerBundle, c.sellerBundle
	if direction == "SELLER_TO_BUYER" {
		sender, receiver = receiver, sender
	}
	return cipherwire.Context{Profile: cipherwire.Profile, Suite: cipherwire.Suite, Canonicalization: "RFC8785_JCS_1", Contract: c.contract, Order: c.order, Job: c.id, Attempt: c.attempt, Fence: c.fence, Seller: c.seller, Buyer: c.buyer, SellerEndpoint: c.device, BuyerEndpoint: c.buyerBundle.Endpoint, BuyerResultKey: c.buyerRecipient, BuyerResultFingerprint: c.buyerBundle.Content.Fingerprint, Sender: sender.Endpoint, SenderKey: sender.Identity.ID, Receiver: receiver.Endpoint, ReceiverKey: receiver.Content.ID, ReceiverFingerprint: receiver.Content.Fingerprint, Environment: c.environment, LocalPolicy: c.policy, Mode: "E2E", Privacy: "PLATFORM_BLIND", APIProfile: c.protocol, Direction: direction, Purpose: purpose, Object: id, Stream: stream, Epoch: "1", Deadline: until.UTC().Format(time.RFC3339Nano), HardDeadline: c.deadline.UTC().Format(time.RFC3339Nano)}
}
func expected(o blindwire.Object) (cipherwire.Expected, error) {
	sender, receiver := o.Buyer, o.Seller
	if o.Context.Direction == "SELLER_TO_BUYER" {
		sender, receiver = receiver, sender
	}
	signer, e := sender.Identity.Bytes("ED25519")
	public, pe := receiver.Content.Bytes("X25519_SEALED_BOX")
	limits, le := o.Limits.Parse(o.Context.Purpose)
	if e != nil || pe != nil || le != nil {
		return cipherwire.Expected{}, unavailable()
	}
	return cipherwire.Expected{Context: o.Context, SenderPublic: ed25519.PublicKey(signer), RecipientPublic: public, Limits: limits}, nil
}
func reference(id string) (outbox.StoredResult, error) {
	return outbox.StoredResult{Reference: id, Body: []byte(`{"reference":"` + id + `"}`), HTTPStatus: 200}, nil
}
func publicCounter(n int) string { return strconv.Itoa(n) }
func validKey(key string) bool {
	if len(key) < 8 || len(key) > 128 {
		return false
	}
	for _, ch := range key {
		if ch < 33 || ch > 126 {
			return false
		}
	}
	return true
}
func validID(id string) error {
	if !ids.Valid(id) {
		return invalid()
	}
	return nil
}
