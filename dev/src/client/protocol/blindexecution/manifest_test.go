package blindexecution_test

import (
	"crypto/ed25519"
	"encoding/json"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"strconv"
	"strings"
	"testing"
	"time"
)

func admission(t *testing.T) (testsupport.BlindAdmissionFixture, time.Time) {
	t.Helper()
	now := time.Now().UTC()
	b := testsupport.PublicEndpoint(t, "buyer_original", "buyer_endpoint", "BUYER", 1, now.Add(-time.Minute), now.Add(time.Hour))
	s := testsupport.PublicEndpoint(t, "seller_original", "seller_endpoint", "SELLER", 1, now.Add(-time.Minute), now.Add(time.Hour))
	c := cipherwire.Context{Profile: cipherwire.Profile, Suite: cipherwire.Suite, Canonicalization: canonicaljson.Profile, Contract: strings.Repeat("a", 64), Order: "order_original", Job: "job_original", Attempt: "attempt_original", Fence: "1", Seller: s.Bundle.Owner, Buyer: b.Bundle.Owner, SellerEndpoint: s.Bundle.Endpoint, BuyerEndpoint: b.Bundle.Endpoint, BuyerResultKey: b.Bundle.Content.ID, BuyerResultFingerprint: b.Bundle.Content.Fingerprint, Sender: b.Bundle.Endpoint, SenderKey: b.Bundle.Identity.ID, Receiver: s.Bundle.Endpoint, ReceiverKey: s.Bundle.Content.ID, ReceiverFingerprint: s.Bundle.Content.Fingerprint, Environment: strings.Repeat("b", 64), LocalPolicy: "policy_original", Mode: "E2E", Privacy: "PLATFORM_BLIND", APIProfile: "P11_CHAT_TEXT_NATIVE_1", Direction: "BUYER_TO_SELLER", Purpose: "INPUT", Object: "object_original", Stream: "stream_original", Epoch: "1", Deadline: now.Add(5 * time.Second).Format(time.RFC3339Nano), HardDeadline: now.Add(time.Minute).Format(time.RFC3339Nano)}
	public, _ := s.Bundle.Content.Bytes("X25519_SEALED_BOX")
	limits := cipherwire.Limits{DataBytes: 2 << 20, WireBytes: 3 << 20, Records: 4096}
	raw, m := testsupport.OpaqueCipherObject(t, cipherwire.Expected{Context: c, SenderPublic: b.Identity.Public().(ed25519.PublicKey), RecipientPublic: public, Limits: limits}, b.Identity, false)
	count := strconv.Itoa(blindwire.Chunks(int64(len(raw))))
	o := blindwire.Object{Profile: blindwire.Profile, Call: c.Job, State: "READY", Context: c, Limits: blindwire.Bounds(limits), PublicModel: "public_model", Buyer: b.Bundle, Seller: s.Bundle, Manifest: &m, ManifestHash: m.Hash(), NextChunk: count, TotalChunks: count, IndependentTrustRequired: true}
	return testsupport.BlindAdmission(t, o, now), now
}
func TestBlindAdmissionRequiresIndependentOriginalOrderAndKeyApproval(t *testing.T) {
	f, now := admission(t)
	a := f.Accept(t, now)
	if !a.ValidAt(now) || a.Manifest().Input.ManifestHash != f.Manifest.Input.ManifestHash {
		t.Fatal("original admission lost")
	}
	for _, change := range []func(*blindexecution.Approval){func(a *blindexecution.Approval) { a.Seller = "seller_other" }, func(a *blindexecution.Approval) { a.BuyerBundle = strings.Repeat("c", 64) }, func(a *blindexecution.Approval) { a.Policy = "policy_other" }, func(a *blindexecution.Approval) { a.Resource = "resource_other" }} {
		bad := f.Approval
		change(&bad)
		raw, _ := json.Marshal(f.Lease)
		m, _ := f.Manifest.Bytes()
		if _, e := blindexecution.Accept(raw, m, f.Signer.Public().(ed25519.PublicKey), bad, now); e == nil {
			t.Fatal("incoming metadata supplied its own approval")
		}
	}
}
func TestBlindAdmissionCannotTurnPlaintextOrAnotherCipherIntoPrivateInput(t *testing.T) {
	f, now := admission(t)
	changes := []func(*blindexecution.Manifest){func(m *blindexecution.Manifest) { m.Input.Context.Mode = "PLAINTEXT" }, func(m *blindexecution.Manifest) { m.Input.Context.Object = "object_other" }, func(m *blindexecution.Manifest) { m.Input.Context.SenderKey = "sender_other" }, func(m *blindexecution.Manifest) { m.Input.Context.BuyerResultKey = "result_other" }, func(m *blindexecution.Manifest) { m.Input.State = "UPLOADING" }}
	for _, change := range changes {
		bad := f
		bad.Manifest = f.Accept(t, now).Manifest()
		change(&bad.Manifest)
		bad.Sign(t)
		raw, _ := json.Marshal(bad.Lease)
		m, _ := bad.Manifest.Bytes()
		if _, e := blindexecution.Accept(raw, m, bad.Signer.Public().(ed25519.PublicKey), f.Approval, now); e == nil {
			t.Fatal("wrong original private input accepted")
		}
	}
}
func TestBlindAdmissionCopiesPublicMetadataAndCannotMutateVerifiedLease(t *testing.T) {
	f, now := admission(t)
	a := f.Accept(t, now)
	m := a.Manifest()
	m.Input.Manifest.CipherHash = strings.Repeat("d", 64)
	m.Input.Buyer.Receipt.Public = "changed"
	if a.Manifest().Digest() != f.Manifest.Digest() {
		t.Fatal("accepted metadata alias")
	}
	lease := a.Verified().Details()
	lease.Envelope = "other_object"
	if a.Verified().Details().Envelope != f.Lease.Envelope {
		t.Fatal("verified lease mutated")
	}
}
func TestBlindAdmissionAcceptsLiveNextRevisionWithoutRequiringExpiredTransportAgain(t *testing.T) {
	f, now := admission(t)
	original := f.Accept(t, now)
	f.Lease.Revision = 2
	f.Lease.Issued = now.Add(10 * time.Second).Format(time.RFC3339Nano)
	f.Lease.Expires = now.Add(50 * time.Second).Format(time.RFC3339Nano)
	f.Sign(t)
	current := f.Accept(t, now.Add(11*time.Second))
	if current.Verified().Details().ID != original.Verified().Details().ID || current.Manifest().Digest() != original.Manifest().Digest() {
		t.Fatal("renewal changed original private context")
	}
}
func TestBlindReportCanonicalCountersCleanupAndActorShape(t *testing.T) {
	r := blindexecution.Report{Lease: "lease_original", Revision: 1, Sequence: "1", LocalGeneration: "18446744073709551615", Phase: "RUNNING"}
	if r.Validate() != nil {
		t.Fatal("canonical report rejected")
	}
	r.Sequence = "01"
	if r.Validate() == nil {
		t.Fatal("noncanonical sequence")
	}
	r.Sequence = "2"
	r.Phase = "CLEANED"
	if r.Validate() == nil {
		t.Fatal("missing cleanup proof")
	}
	r.Cleanup = &blindexecution.Cleanup{Request: r.Lease, ManifestHash: strings.Repeat("a", 64), WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true}
	if r.Validate() != nil {
		t.Fatal("bounded cleanup rejected")
	}
}
