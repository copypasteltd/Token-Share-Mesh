package blindtransfer

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/endpointwire"
	"strings"
	"testing"
	"time"
)

func TestBlindOriginalActorCannotUseSellerSessionOrAnotherDevice(t *testing.T) {
	c := callRow{buyer: "buyer_original", seller: "seller_original", device: "device_original", deviceFingerprint: strings.Repeat("a", 64)}
	if c.owns(identity.Principal{Kind: identity.UserSession, UserID: c.seller}) || c.owns(identity.Principal{Kind: identity.APIKey, UserID: c.buyer}) || c.owns(identity.Principal{Kind: identity.Device, UserID: c.seller, DeviceID: "device_other", DeviceFingerprint: c.deviceFingerprint}) {
		t.Fatal("another credential replaced original actor")
	}
	if !c.owns(identity.Principal{Kind: identity.UserSession, UserID: c.buyer}) {
		t.Fatal("original buyer denied")
	}
}
func TestBlindSenderRolesCannotReverseOriginalTransfer(t *testing.T) {
	c := callRow{buyer: "buyer_original", seller: "seller_original", device: "device_original", deviceFingerprint: strings.Repeat("a", 64)}
	buyer := identity.Principal{Kind: identity.UserSession, UserID: c.buyer}
	device := identity.Principal{Kind: identity.Device, UserID: c.seller, DeviceID: c.device, DeviceFingerprint: c.deviceFingerprint}
	if !c.sender(buyer, "BUYER_TO_SELLER") || c.sender(buyer, "SELLER_TO_BUYER") || !c.sender(device, "SELLER_TO_BUYER") || c.sender(device, "BUYER_TO_SELLER") {
		t.Fatal("sender direction not fixed")
	}
}
func TestBlindSignedManifestCannotChangeSizeSignerOrExpiry(t *testing.T) {
	now := time.Now().UTC()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, 32))
	public := key.Public().(ed25519.PublicKey)
	recipient := bytes.Repeat([]byte{3}, 32)
	o := blindwire.Object{Context: cipherwire.Context{Direction: "BUYER_TO_SELLER", Purpose: "INPUT", SenderKey: "sender_key", Deadline: now.Add(time.Minute).Format(time.RFC3339Nano)}, Buyer: endpointwire.Bundle{Identity: endpointwire.PublicKey{ID: "sender_key", Algorithm: "Ed25519", Public: base64.RawURLEncoding.EncodeToString(public), Fingerprint: endpointwire.Hash(public)}}, Seller: endpointwire.Bundle{Content: endpointwire.PublicKey{ID: "recipient_key", Algorithm: "X25519_SEALED_BOX", Public: base64.RawURLEncoding.EncodeToString(recipient), Fingerprint: endpointwire.Hash(recipient)}}, Limits: blindwire.Bounds(objectLimits("INPUT"))}
	m := cipherwire.Manifest{Profile: "P11_CIPHER_MANIFEST_1", ContextHash: strings.Repeat("1", 64), HeaderHash: strings.Repeat("2", 64), CipherBytes: "128", CipherHash: strings.Repeat("3", 64), Signer: "sender_key", Expires: o.Context.Deadline, SignatureProfile: cipherwire.SignatureProfile}
	msg, e := cipherwire.SigningBytes("MANIFEST_SIGNATURE", m.Unsigned(), 8192)
	if e != nil {
		t.Fatal(e)
	}
	m.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, msg))
	if n, e := verifyManifestMetadata(o, m, now); e != nil || n != 128 {
		t.Fatal(n, e)
	}
	for _, change := range []func(*cipherwire.Manifest){func(m *cipherwire.Manifest) { m.CipherBytes = "129" }, func(m *cipherwire.Manifest) { m.Signer = "other_key" }, func(m *cipherwire.Manifest) { m.Expires = now.Add(2 * time.Minute).Format(time.RFC3339Nano) }} {
		bad := m
		change(&bad)
		if _, e := verifyManifestMetadata(o, bad, now); e == nil {
			t.Fatal("original manifest changed")
		}
	}
}
