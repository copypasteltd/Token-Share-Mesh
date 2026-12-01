package testsupport

// Public admission fixture only. It can wrap either deliberately opaque test
// frames or a caller's real native cipher object; it never proves private END.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"testing"
	"time"
)

type BlindAdmissionFixture struct {
	Manifest blindexecution.Manifest
	Lease    executionlease.Lease
	Approval blindexecution.Approval
	Signer   ed25519.PrivateKey
}

func BlindAdmission(t testing.TB, input blindwire.Object, now time.Time) BlindAdmissionFixture {
	t.Helper()
	c := input.Context
	m := blindexecution.Manifest{Profile: blindexecution.ManifestProfile, ID: "manifest_original", Call: c.Job, Order: c.Order, Buyer: c.Buyer, Seller: c.Seller, Device: c.SellerEndpoint, Resource: "resource_original", Capability: "capability_original", Attempt: c.Attempt, Fence: c.Fence, Generation: "1", Contract: c.Contract, EnvironmentRef: "environment_original", Environment: c.Environment, Engine: "LLAMA_CPP_NATIVE", Release: "llama_native_1", ModelDigest: c.Contract, RecipeDigest: c.Environment, Policy: c.LocalPolicy, Protocol: c.APIProfile, PublicModel: input.PublicModel, InputLimit: 128, OutputLimit: 32, Input: input, Created: now.UTC().Format(time.RFC3339Nano), HardDeadline: c.HardDeadline}
	hard, _ := cipherwire.CanonicalTime(c.HardDeadline)
	expiry, _ := cipherwire.CanonicalTime(input.Manifest.Expires)
	until := now.Add(30 * time.Second)
	if hard.Before(until) {
		until = hard
	}
	if expiry.Before(until) {
		until = expiry
	}
	l := executionlease.Lease{ID: "lease_original", Job: m.Call, Attempt: m.Attempt, Order: m.Order, Seller: m.Seller, Device: m.Device, Resource: m.Resource, Generation: m.Generation, Capability: m.Capability, Manifest: m.ID, ManifestHash: m.Digest(), Environment: m.Environment, Revision: 1, Issued: m.Created, NotBefore: m.Created, HardDeadline: m.HardDeadline, Fence: m.Fence, Expires: until.UTC().Format(time.RFC3339Nano), ContractHash: m.Contract, Envelope: c.Object, Profile: executionlease.Profile}
	a := blindexecution.Approval{Order: m.Order, Buyer: m.Buyer, Seller: m.Seller, Device: m.Device, Resource: m.Resource, Capability: m.Capability, Contract: m.Contract, EnvironmentRef: m.EnvironmentRef, Environment: m.Environment, Engine: m.Engine, Release: m.Release, ModelDigest: m.ModelDigest, RecipeDigest: m.RecipeDigest, Policy: m.Policy, Protocol: m.Protocol, PublicModel: m.PublicModel, BuyerBundle: input.Buyer.Hash(), SellerBundle: input.Seller.Hash(), InputLimit: m.InputLimit, OutputLimit: m.OutputLimit, HardDeadline: hard}
	f := BlindAdmissionFixture{Manifest: m, Lease: l, Approval: a, Signer: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{53}, 32))}
	f.Sign(t)
	return f
}
func (f *BlindAdmissionFixture) Sign(t testing.TB) {
	t.Helper()
	f.Lease.ManifestHash = f.Manifest.Digest()
	msg, e := executionlease.Message(f.Lease)
	if e != nil {
		t.Fatal(e)
	}
	f.Lease.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(f.Signer, msg))
}
func (f BlindAdmissionFixture) Accept(t testing.TB, now time.Time) blindexecution.Accepted {
	t.Helper()
	raw, _ := json.Marshal(f.Lease)
	manifest, e := f.Manifest.Bytes()
	if e != nil {
		t.Fatal(e)
	}
	a, e := blindexecution.Accept(raw, manifest, f.Signer.Public().(ed25519.PublicKey), f.Approval, now)
	if e != nil {
		t.Fatal(e)
	}
	return a
}
