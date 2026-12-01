// Package blinddelivery describes original public ciphertext delivery and a
// buyer's signed private-read claim. A read claim is never business acceptance,
// execution proof, trusted usage, settlement or permission to release funds.
package blinddelivery

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"time"
)

const Profile = "P11_BLIND_DELIVERY_1"
const ReceiptProfile = "P11_PRIVATE_READ_RECEIPT_1"
const MaximumReceipt = 8192

var ErrReceipt = errors.New("original private-read receipt required")

type View struct {
	Profile  string           `json:"profile_id"`
	ID       string           `json:"delivery_id"`
	Call     string           `json:"call_id"`
	Lease    string           `json:"lease_id"`
	State    string           `json:"state"`
	Output   blindwire.Object `json:"original_output"`
	Asset    string           `json:"asset_id,omitempty"`
	Envelope string           `json:"envelope_id,omitempty"`
	Receipt  *Receipt         `json:"private_read_receipt,omitempty"`
	Replayed bool             `json:"replayed"`
}

// All signed fields are public original identifiers or ciphertext digests.
// No plaintext digest, token report, prompt or output fragment is included.
type Receipt struct {
	Profile          string `json:"profile_id"`
	ID               string `json:"receipt_id"`
	Call             string `json:"call_id"`
	Order            string `json:"order_id"`
	Contract         string `json:"contract_hash"`
	Buyer            string `json:"buyer_id"`
	Seller           string `json:"seller_id"`
	BuyerEndpoint    string `json:"buyer_endpoint_id"`
	BuyerBundle      string `json:"buyer_bundle_hash"`
	ReceiptKey       string `json:"receipt_key_id"`
	Delivery         string `json:"delivery_id"`
	Revision         string `json:"delivery_revision"`
	Attempt          string `json:"attempt_id"`
	Fence            string `json:"fencing_token"`
	Object           string `json:"object_id"`
	ContextHash      string `json:"cipher_context_hash"`
	ManifestHash     string `json:"cipher_manifest_hash"`
	Outcome          string `json:"outcome"`
	Created          string `json:"created_at"`
	SignatureProfile string `json:"signature_profile_id"`
	Signature        string `json:"signature,omitempty"`
}

func (r Receipt) Validate() error {
	for _, id := range []string{r.ID, r.Call, r.Order, r.Buyer, r.Seller, r.BuyerEndpoint, r.ReceiptKey, r.Delivery, r.Attempt, r.Object} {
		if !ids.Valid(id) {
			return ErrReceipt
		}
	}
	for _, h := range []string{r.Contract, r.BuyerBundle, r.ContextHash, r.ManifestHash} {
		if !cipherwire.ValidHash(h) {
			return ErrReceipt
		}
	}
	_, f := cipherwire.Counter(r.Fence, false, 63)
	_, stamp := cipherwire.CanonicalTime(r.Created)
	if r.Profile != ReceiptProfile || r.SignatureProfile != cipherwire.SignatureProfile || r.Buyer == r.Seller || r.Call == r.Attempt || r.Revision != "1" || f != nil || stamp != nil || r.Outcome != "READ_COMPLETE" && r.Outcome != "REJECTED" {
		return ErrReceipt
	}
	return nil
}

func (r Receipt) Message() ([]byte, error) {
	if r.Validate() != nil {
		return nil, ErrReceipt
	}
	r.Signature = ""
	raw, err := canonicaljson.Encode(r, MaximumReceipt)
	if err != nil {
		return nil, err
	}
	return append([]byte("P11/E2E/PRIVATE_READ_RECEIPT/1\x00"), raw...), nil
}
func (r Receipt) Bytes() ([]byte, error) {
	if r.Validate() != nil {
		return nil, ErrReceipt
	}
	return canonicaljson.Encode(r, MaximumReceipt)
}
func (r Receipt) Digest() string {
	raw, err := r.Bytes()
	if err != nil {
		return ""
	}
	return cipherwire.Hash(raw)
}

// NewReceipt makes unsigned metadata only. Trusted endpoint code must finish
// AEAD/FINAL/manifest/EOF and the private protocol consumer before signing a
// READ_COMPLETE. The platform cannot independently attest to that assertion.
func NewReceipt(o blindwire.Object, id, outcome string, now time.Time) (Receipt, error) {
	c := o.Context
	if o.Profile != blindwire.Profile || o.Call != c.Job || c.Purpose != "OUTPUT" || c.Direction != "SELLER_TO_BUYER" || c.Mode != "E2E" || c.Privacy != "PLATFORM_BLIND" || o.State != "READY" || o.Manifest == nil || o.ManifestHash != o.Manifest.Hash() || o.Buyer.Receipt == nil || c.Buyer != o.Buyer.Owner || c.Seller != o.Seller.Owner || c.BuyerEndpoint != o.Buyer.Endpoint || c.BuyerResultKey != o.Buyer.Content.ID || c.BuyerResultFingerprint != o.Buyer.Content.Fingerprint {
		return Receipt{}, ErrReceipt
	}
	r := Receipt{Profile: ReceiptProfile, ID: id, Call: c.Job, Order: c.Order, Contract: c.Contract, Buyer: c.Buyer, Seller: c.Seller, BuyerEndpoint: c.BuyerEndpoint, BuyerBundle: o.Buyer.Hash(), ReceiptKey: o.Buyer.Receipt.ID, Delivery: c.Delivery, Revision: c.DeliveryRevision, Attempt: c.Attempt, Fence: c.Fence, Object: c.Object, ContextHash: o.Manifest.ContextHash, ManifestHash: o.ManifestHash, Outcome: outcome, Created: now.UTC().Format(time.RFC3339Nano), SignatureProfile: cipherwire.SignatureProfile}
	return r, r.Validate()
}

func (r Receipt) Verify(o blindwire.Object, now time.Time) error {
	if r.Validate() != nil || o.Buyer.Current(now) != nil || o.Seller.Current(now) != nil {
		return ErrReceipt
	}
	created, _ := cipherwire.CanonicalTime(r.Created)
	until, err := cipherwire.CanonicalTime(o.Context.Deadline)
	if o.Manifest == nil {
		return ErrReceipt
	}
	expiry, me := cipherwire.CanonicalTime(o.Manifest.Expires)
	if err != nil || me != nil || !now.Before(until) || !now.Before(expiry) || created.After(now) || !created.Before(until) || !created.Before(expiry) {
		return ErrReceipt
	}
	copy, err := NewReceipt(o, r.ID, r.Outcome, created)
	sig, decodeErr := cipherwire.Decode64(r.Signature, ed25519.SignatureSize)
	copy.Signature = r.Signature
	if err != nil || decodeErr != nil || copy != r {
		return ErrReceipt
	}
	pub, err := o.Buyer.Receipt.Bytes("Ed25519")
	msg, me := r.Message()
	if err != nil || me != nil || !ed25519.Verify(ed25519.PublicKey(pub), msg, sig) {
		return ErrReceipt
	}
	return nil
}

func Sign(r Receipt, key ed25519.PrivateKey) (Receipt, error) {
	msg, err := r.Message()
	if err != nil || len(key) != ed25519.PrivateKeySize {
		return Receipt{}, ErrReceipt
	}
	r.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, msg))
	return r, nil
}
