package testsupport

// Synthetic original public signatures/opaque frames only. This fixture never
// proves private AEAD, a model, GPU, execution qualification or real payment.
import (
	"crypto/ed25519"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"strconv"
	"strings"
	"testing"
	"time"
)

type BlindTextFixture struct {
	Admission     BlindAdmissionFixture
	Buyer, Seller PublicEndpointFixture
	Input         blindwire.Object
	Cipher        []byte
}

func BlindText(t testing.TB, protocol string, now time.Time) BlindTextFixture {
	t.Helper()
	b := PublicEndpoint(t, "buyer_original", "buyer_endpoint", "BUYER", 1, now.Add(-time.Minute), now.Add(time.Hour))
	s := PublicEndpoint(t, "seller_original", "seller_endpoint", "SELLER", 1, now.Add(-time.Minute), now.Add(time.Hour))
	c := cipherwire.Context{Profile: cipherwire.Profile, Suite: cipherwire.Suite, Canonicalization: canonicaljson.Profile, Contract: strings.Repeat("a", 64), Order: "order_original", Job: "call_original", Attempt: "attempt_original", Fence: "1", Seller: s.Bundle.Owner, Buyer: b.Bundle.Owner, SellerEndpoint: s.Bundle.Endpoint, BuyerEndpoint: b.Bundle.Endpoint, BuyerResultKey: b.Bundle.Content.ID, BuyerResultFingerprint: b.Bundle.Content.Fingerprint, Sender: b.Bundle.Endpoint, SenderKey: b.Bundle.Identity.ID, Receiver: s.Bundle.Endpoint, ReceiverKey: s.Bundle.Content.ID, ReceiverFingerprint: s.Bundle.Content.Fingerprint, Environment: strings.Repeat("b", 64), LocalPolicy: "policy_original", Mode: "E2E", Privacy: "PLATFORM_BLIND", APIProfile: protocol, Direction: "BUYER_TO_SELLER", Purpose: "INPUT", Object: "object_original", Stream: "stream_original", Epoch: "1", Deadline: now.Add(time.Minute).Format(time.RFC3339Nano), HardDeadline: now.Add(2 * time.Minute).Format(time.RFC3339Nano)}
	l := cipherwire.Limits{DataBytes: 2 << 20, WireBytes: 3 << 20, Records: 4096}
	pub, _ := s.Bundle.Content.Bytes("X25519_SEALED_BOX")
	raw, m := OpaqueCipherObject(t, cipherwire.Expected{Context: c, SenderPublic: b.Identity.Public().(ed25519.PublicKey), RecipientPublic: pub, Limits: l}, b.Identity, true)
	n := strconv.Itoa(blindwire.Chunks(int64(len(raw))))
	o := blindwire.Object{Profile: blindwire.Profile, Call: c.Job, State: "READY", Context: c, Limits: blindwire.Bounds(l), PublicModel: "public_model", Buyer: b.Bundle, Seller: s.Bundle, Manifest: &m, ManifestHash: m.Hash(), NextChunk: n, TotalChunks: n, IndependentTrustRequired: true}
	return BlindTextFixture{Admission: BlindAdmission(t, o, now), Buyer: b, Seller: s, Input: o, Cipher: raw}
}
