package cipherwire_test

// SOURCE_ONLY. Structural frames are synthetic, not decryptable AEAD/END.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) (cipherwire.Expected, ed25519.PrivateKey, time.Time) {
	t.Helper()
	now := time.Now().UTC()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{3}, 32))
	public := bytes.Repeat([]byte{8}, 32)
	c := cipherwire.Context{Profile: cipherwire.Profile, Suite: cipherwire.Suite, Canonicalization: canonicaljson.Profile, Contract: strings.Repeat("1", 64), Order: "order_original", Job: "job_original", Attempt: "attempt_original", Fence: "1", Seller: "seller_original", Buyer: "buyer_original", SellerEndpoint: "seller_endpoint", BuyerEndpoint: "buyer_endpoint", BuyerResultKey: "buyer_content", BuyerResultFingerprint: strings.Repeat("2", 64), Sender: "buyer_endpoint", SenderKey: "buyer_identity", Receiver: "seller_endpoint", ReceiverKey: "seller_content", ReceiverFingerprint: cipherwire.Hash(public), Environment: strings.Repeat("3", 64), LocalPolicy: "policy_original", Mode: "E2E", Privacy: "PLATFORM_BLIND", APIProfile: "P11_CHAT_TEXT_NATIVE_1", Direction: "BUYER_TO_SELLER", Purpose: "INPUT", Object: "object_original", Stream: "stream_original", Epoch: "1", Deadline: now.Add(time.Minute).Format(time.RFC3339Nano), HardDeadline: now.Add(2 * time.Minute).Format(time.RFC3339Nano)}
	return cipherwire.Expected{Context: c, SenderPublic: key.Public().(ed25519.PublicKey), RecipientPublic: public, Limits: cipherwire.DefaultLimits("INPUT")}, key, now
}
func TestOpaqueOriginalSignedObjectHasNoNativeCipherDependency(t *testing.T) {
	x, key, now := fixture(t)
	wire, m := testsupport.OpaqueCipherObject(t, x, key, true)
	got, e := cipherwire.InspectOpaque(bytes.NewReader(wire), x, m, now)
	if e != nil || got.CipherBytes != int64(len(wire)) || got.Records != 2 || got.ManifestHash != m.Hash() {
		t.Fatal(got, e)
	}
	if got.Context.StreamHeader == "" {
		t.Fatal("original signed stream header lost")
	}
}
func TestOpaqueCannotSwapOriginalPartiesObjectOrEnvironment(t *testing.T) {
	x, key, now := fixture(t)
	wire, m := testsupport.OpaqueCipherObject(t, x, key, false)
	changes := []func(*cipherwire.Expected){func(e *cipherwire.Expected) { e.Context.Seller = "seller_other" }, func(e *cipherwire.Expected) { e.Context.Environment = strings.Repeat("4", 64) }, func(e *cipherwire.Expected) { e.Context.Object = "object_other" }, func(e *cipherwire.Expected) { e.Context.Fence = "2" }, func(e *cipherwire.Expected) { e.Context.BuyerResultKey = "buyer_other" }}
	for i, change := range changes {
		bad := x
		change(&bad)
		if _, e := cipherwire.InspectOpaque(bytes.NewReader(wire), bad, m, now); e == nil {
			t.Fatalf("binding %d was not retained", i)
		}
	}
}
func TestOpaqueRejectsMissingReorderedExtraAndOversizedCipherFrames(t *testing.T) {
	x, key, now := fixture(t)
	wire, m := testsupport.OpaqueCipherObject(t, x, key, false)
	start := 4 + int(binary.BigEndian.Uint32(wire[:4]))
	wrongSeq := append([]byte(nil), wire...)
	binary.BigEndian.PutUint64(wrongSeq[start+4:start+12], 1)
	oversized := append([]byte(nil), wire...)
	binary.BigEndian.PutUint32(oversized[start:start+4], cipherwire.MaximumRecordBody+1)
	for i, bad := range [][]byte{wire[:len(wire)-1], append(append([]byte(nil), wire...), 0), wrongSeq, oversized} {
		if _, e := cipherwire.InspectOpaque(bytes.NewReader(bad), x, m, now); e == nil {
			t.Fatalf("invalid framing %d accepted", i)
		}
	}
}
func TestOpaqueRejectsBadSignatureAndExpiredManifest(t *testing.T) {
	x, key, now := fixture(t)
	wire, m := testsupport.OpaqueCipherObject(t, x, key, false)
	bad := m
	bad.Signature = strings.Repeat("A", 86)
	if _, e := cipherwire.InspectOpaque(bytes.NewReader(wire), x, bad, now); e == nil {
		t.Fatal("bad signature accepted")
	}
	if _, e := cipherwire.InspectOpaque(bytes.NewReader(wire), x, m, now.Add(3*time.Minute)); e == nil {
		t.Fatal("expired object accepted")
	}
}
