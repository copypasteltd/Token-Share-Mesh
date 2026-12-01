package blinddelivery_test

// SOURCE_ONLY: real public signatures, deliberately opaque cipher frames.
import (
	"bytes"
	"crypto/ed25519"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) (blindwire.Object, ed25519.PrivateKey, time.Time) {
	t.Helper()
	now := time.Now().UTC()
	b := testsupport.PublicEndpoint(t, "buyer_original", "endpoint_buyer", "BUYER", 1, now.Add(-time.Minute), now.Add(time.Hour))
	s := testsupport.PublicEndpoint(t, "seller_original", "endpoint_seller", "SELLER", 1, now.Add(-time.Minute), now.Add(time.Hour))
	c := cipherwire.Context{Profile: cipherwire.Profile, Suite: cipherwire.Suite, Canonicalization: canonicaljson.Profile, Contract: strings.Repeat("a", 64), Order: "order_original", Job: "call_original", Attempt: "attempt_original", Fence: "3", Seller: s.Bundle.Owner, Buyer: b.Bundle.Owner, SellerEndpoint: s.Bundle.Endpoint, BuyerEndpoint: b.Bundle.Endpoint, BuyerResultKey: b.Bundle.Content.ID, BuyerResultFingerprint: b.Bundle.Content.Fingerprint, Sender: s.Bundle.Endpoint, SenderKey: s.Bundle.Identity.ID, Receiver: b.Bundle.Endpoint, ReceiverKey: b.Bundle.Content.ID, ReceiverFingerprint: b.Bundle.Content.Fingerprint, Environment: strings.Repeat("b", 64), LocalPolicy: "policy_original", Mode: "E2E", Privacy: "PLATFORM_BLIND", APIProfile: "P11_CHAT_TEXT_NATIVE_1", Direction: "SELLER_TO_BUYER", Purpose: "OUTPUT", Object: "object_original", Stream: "stream_original", Epoch: "1", Deadline: now.Add(time.Minute).Format(time.RFC3339Nano), HardDeadline: now.Add(-time.Minute).Format(time.RFC3339Nano), Delivery: "delivery_original", DeliveryRevision: "1"}
	pub, _ := b.Bundle.Content.Bytes("X25519_SEALED_BOX")
	l := cipherwire.DefaultLimits("OUTPUT")
	_, m := testsupport.OpaqueCipherObject(t, cipherwire.Expected{Context: c, SenderPublic: s.Identity.Public().(ed25519.PublicKey), RecipientPublic: pub, Limits: l}, s.Identity, false)
	return blindwire.Object{Profile: blindwire.Profile, Call: c.Job, State: "READY", Context: c, Limits: blindwire.Bounds(l), Buyer: b.Bundle, Seller: s.Bundle, Manifest: &m, ManifestHash: m.Hash(), IndependentTrustRequired: true}, b.Receipt, now
}
func TestBlindReceiptUsesOriginalSeparateBuyerReceiptKeyAndCipherDigests(t *testing.T) {
	o, key, now := fixture(t)
	r, err := blinddelivery.NewReceipt(o, "receipt_original", "READ_COMPLETE", now)
	if err != nil {
		t.Fatal(err)
	}
	r, err = blinddelivery.Sign(r, key)
	if err != nil || r.Verify(o, now) != nil {
		t.Fatal("original private-read signature rejected", err)
	}
	wrong := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{97}, 32))
	forged, err := blinddelivery.Sign(r, wrong)
	if err != nil || forged.Verify(o, now) == nil {
		t.Fatal("identity or unrelated receipt key accepted", err)
	}
	if r.ManifestHash != o.ManifestHash || r.ContextHash != o.Manifest.ContextHash {
		t.Fatal("cipher context lost")
	}
}
func TestBlindReceiptCannotRetargetOriginalPartiesDeliveryKeyOrOutcome(t *testing.T) {
	o, key, now := fixture(t)
	r, _ := blinddelivery.NewReceipt(o, "receipt_original", "READ_COMPLETE", now)
	r, _ = blinddelivery.Sign(r, key)
	changes := map[string]func(*blinddelivery.Receipt){"buyer": func(x *blinddelivery.Receipt) { x.Buyer = "other_buyer" }, "seller": func(x *blinddelivery.Receipt) { x.Seller = "other_seller" }, "call": func(x *blinddelivery.Receipt) { x.Call = "other_call" }, "delivery": func(x *blinddelivery.Receipt) { x.Delivery = "other_delivery" }, "attempt": func(x *blinddelivery.Receipt) { x.Attempt = "other_attempt" }, "fence": func(x *blinddelivery.Receipt) { x.Fence = "4" }, "key": func(x *blinddelivery.Receipt) { x.ReceiptKey = "other_receipt_key" }, "cipher": func(x *blinddelivery.Receipt) { x.ManifestHash = strings.Repeat("c", 64) }, "outcome": func(x *blinddelivery.Receipt) { x.Outcome = "REJECTED" }}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			x := r
			change(&x)
			if x.Verify(o, now) == nil {
				t.Fatal("original signed scope changed")
			}
		})
	}
}
func TestBlindReceiptNeverAcceptsTransportReadyAsPrivateSuccessWithoutSignature(t *testing.T) {
	o, _, now := fixture(t)
	r, err := blinddelivery.NewReceipt(o, "receipt_original", "READ_COMPLETE", now)
	if err != nil || r.Verify(o, now) == nil {
		t.Fatal("opaque READY became signed private proof", err)
	}
	for _, state := range []string{"GRANTED", "UPLOADING", "REVOKED", "EXPIRED"} {
		o.State = state
		if _, err = blinddelivery.NewReceipt(o, "receipt_original", "READ_COMPLETE", now); err == nil {
			t.Fatal(state)
		}
	}
}
func TestBlindReceiptOutputGraceNeverExtendsItsOriginalTransportDeadline(t *testing.T) {
	o, key, now := fixture(t)
	r, _ := blinddelivery.NewReceipt(o, "receipt_original", "READ_COMPLETE", now)
	r, _ = blinddelivery.Sign(r, key)
	if r.Verify(o, now.Add(2*time.Minute)) == nil || r.Verify(o, now.Add(-time.Second)) == nil {
		t.Fatal("expired or future-dated claim accepted")
	}
	o.Context.Purpose = "INPUT"
	if _, err := blinddelivery.NewReceipt(o, "receipt_original", "READ_COMPLETE", now); err == nil {
		t.Fatal("input became output receipt")
	}
}
func TestBlindReceiptCanonicalDecoderRejectsPrivateFields(t *testing.T) {
	o, _, now := fixture(t)
	r, _ := blinddelivery.NewReceipt(o, "receipt_original", "REJECTED", now)
	raw, _ := r.Bytes()
	raw = append(append([]byte(nil), raw[:len(raw)-1]...), []byte(`,"prompt":"private"}`)...)
	var parsed blinddelivery.Receipt
	if canonicaljson.DecodeExact(raw, &parsed, blinddelivery.MaximumReceipt) == nil {
		t.Fatal("private payload accepted into public receipt")
	}
}
