// Package blindexecution verifies separately approved E2E text execution.
// Public metadata proves neither private INPUT/END nor trusted usage. It shares
// the existing signed lease/fence format, never the plaintext admission path.
package blindexecution

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"strconv"
	"time"
)

const Profile = "P11_E2E_TEXT_ADMISSION_1"
const ManifestProfile = "P11_E2E_TEXT_MANIFEST_1"
const MaximumManifest = 32768

var ErrAdmission = errors.New("original independently approved blind execution required")

type Manifest struct {
	Profile        string           `json:"profile_id"`
	ID             string           `json:"execution_manifest_ref"`
	Call           string           `json:"call_id"`
	Order          string           `json:"order_id"`
	Buyer          string           `json:"buyer_id"`
	Seller         string           `json:"seller_id"`
	Device         string           `json:"device_id"`
	Resource       string           `json:"resource_id"`
	Capability     string           `json:"capability_id"`
	Attempt        string           `json:"attempt_id"`
	Fence          string           `json:"fencing_token"`
	Generation     string           `json:"resource_lock_generation"`
	Contract       string           `json:"contract_hash"`
	EnvironmentRef string           `json:"kernel_environment_ref"`
	Environment    string           `json:"kernel_environment_digest"`
	Engine         string           `json:"engine_kind"`
	Release        string           `json:"engine_release"`
	ModelDigest    string           `json:"model_digest"`
	RecipeDigest   string           `json:"recipe_digest"`
	Policy         string           `json:"local_policy_id"`
	Protocol       string           `json:"protocol_profile_id"`
	PublicModel    string           `json:"public_model"`
	InputLimit     int64            `json:"input_token_limit"`
	OutputLimit    int              `json:"output_token_limit"`
	Input          blindwire.Object `json:"original_input"`
	Created        string           `json:"created_at"`
	HardDeadline   string           `json:"original_hard_deadline"`
}

func (m Manifest) Bytes() ([]byte, error) { return canonicaljson.Encode(m, MaximumManifest) }
func decimalChunks(n int64) string        { return strconv.Itoa(blindwire.Chunks(n)) }
func (m Manifest) Digest() string {
	raw, e := m.Bytes()
	if e != nil {
		return ""
	}
	return canonicaljson.Digest("P11/E2E/EXECUTION/MANIFEST\x00", raw)
}
func (m Manifest) plan() executionlease.Plan {
	hard, _ := cipherwire.CanonicalTime(m.HardDeadline)
	return executionlease.Plan{Job: m.Call, Attempt: m.Attempt, Order: m.Order, Seller: m.Seller, Device: m.Device, Resource: m.Resource, Generation: m.Generation, Capability: m.Capability, Manifest: m.ID, ManifestHash: m.Digest(), Environment: m.Environment, Fence: m.Fence, ContractHash: m.Contract, HardDeadline: hard}
}

// ApprovedPlan is metadata only. Callers must first validate this manifest
// against independent local approval, or original authoritative SQL facts.
func (m Manifest) ApprovedPlan() executionlease.Plan { return m.plan() }

// Approval is supplied through independent LOCAL owner configuration. The
// platform companion manifest may specialize dynamic job/fence/object IDs only
// after every original static order, key and installed environment matches.
type Approval struct {
	Order, Buyer, Seller, Device, Resource, Capability, Contract            string
	EnvironmentRef, Environment, Engine, Release, ModelDigest, RecipeDigest string
	Policy, Protocol, PublicModel, BuyerBundle, SellerBundle                string
	InputLimit                                                              int64
	OutputLimit                                                             int
	HardDeadline                                                            time.Time
}

func (a Approval) Validate() error {
	for _, id := range []string{a.Order, a.Buyer, a.Seller, a.Device, a.Resource, a.Capability, a.EnvironmentRef, a.Policy, a.PublicModel} {
		if !ids.Valid(id) {
			return ErrAdmission
		}
	}
	for _, hash := range []string{a.Contract, a.Environment, a.ModelDigest, a.RecipeDigest, a.BuyerBundle, a.SellerBundle} {
		if !cipherwire.ValidHash(hash) {
			return ErrAdmission
		}
	}
	if a.Engine != "LLAMA_CPP_NATIVE" || len(a.Release) < 3 || len(a.Release) > 128 || a.Buyer == a.Seller || a.InputLimit < 1 || a.InputLimit > 1048576 || a.OutputLimit < 1 || a.OutputLimit > 32768 || a.HardDeadline.IsZero() {
		return ErrAdmission
	}
	switch a.Protocol {
	case "P11_CHAT_TEXT_NATIVE_1", "P11_RESPONSES_TEXT_NATIVE_1", "P11_MESSAGES_TEXT_NATIVE_1":
	default:
		return ErrAdmission
	}
	return nil
}
func (m Manifest) Validate() error {
	created, e := cipherwire.CanonicalTime(m.Created)
	hard, he := cipherwire.CanonicalTime(m.HardDeadline)
	if m.Profile != ManifestProfile || e != nil || he != nil || !created.Before(hard) || m.Digest() == "" {
		return ErrAdmission
	}
	for _, id := range []string{m.ID, m.Call, m.Order, m.Buyer, m.Seller, m.Device, m.Resource, m.Capability, m.Attempt, m.EnvironmentRef, m.Policy, m.PublicModel} {
		if !ids.Valid(id) {
			return ErrAdmission
		}
	}
	for _, hash := range []string{m.Contract, m.Environment, m.ModelDigest, m.RecipeDigest} {
		if !cipherwire.ValidHash(hash) {
			return ErrAdmission
		}
	}
	for _, counter := range []string{m.Fence, m.Generation} {
		if _, e = cipherwire.Counter(counter, false, 63); e != nil {
			return ErrAdmission
		}
	}
	if m.Engine != "LLAMA_CPP_NATIVE" || len(m.Release) < 3 || len(m.Release) > 128 || m.InputLimit < 1 || m.InputLimit > 1048576 || m.OutputLimit < 1 || m.OutputLimit > 32768 || m.Buyer == m.Seller {
		return ErrAdmission
	}
	o, c := m.Input, m.Input.Context
	probe := c
	probe.StreamHeader = base64.RawURLEncoding.EncodeToString(make([]byte, cipherwire.HeaderBytes))
	if probe.Validate(created) != nil {
		return ErrAdmission
	}
	if o.Profile != blindwire.Profile || o.State != "READY" || o.Replayed || !o.IndependentTrustRequired || o.Call != m.Call || o.PublicModel != m.PublicModel || o.Manifest == nil || o.Manifest.Hash() != o.ManifestHash || o.NextChunk != o.TotalChunks ||
		c.Job != m.Call || c.Order != m.Order || c.Attempt != m.Attempt || c.Contract != m.Contract || c.Fence != m.Fence || c.Seller != m.Seller || c.Buyer != m.Buyer || c.SellerEndpoint != m.Device || c.Environment != m.Environment || c.LocalPolicy != m.Policy || c.APIProfile != m.Protocol || c.Purpose != "INPUT" || c.Direction != "BUYER_TO_SELLER" || c.Mode != "E2E" || c.Privacy != "PLATFORM_BLIND" || c.StreamHeader != "" || c.HardDeadline != m.HardDeadline {
		return ErrAdmission
	}
	if o.Buyer.Validate() != nil || o.Seller.Validate() != nil || o.Buyer.Current(created) != nil || o.Seller.Current(created) != nil || o.Buyer.Role != "BUYER" || o.Seller.Role != "SELLER" || o.Buyer.Owner != m.Buyer || o.Seller.Owner != m.Seller || o.Seller.Endpoint != m.Device ||
		o.Buyer.Endpoint != c.BuyerEndpoint || o.Buyer.Identity.ID != c.SenderKey || c.Sender != o.Buyer.Endpoint || c.Receiver != o.Seller.Endpoint || c.ReceiverKey != o.Seller.Content.ID || c.ReceiverFingerprint != o.Seller.Content.Fingerprint || c.BuyerResultKey != o.Buyer.Content.ID || c.BuyerResultFingerprint != o.Buyer.Content.Fingerprint {
		return ErrAdmission
	}
	until, ue := cipherwire.CanonicalTime(c.Deadline)
	expiry, xe := cipherwire.CanonicalTime(o.Manifest.Expires)
	if ue != nil || xe != nil || !created.Before(expiry) || expiry.After(until) || until.After(hard) {
		return ErrAdmission
	}
	size, se := cipherwire.Counter(o.Manifest.CipherBytes, false, 63)
	limits, le := o.Limits.Parse("INPUT")
	if se != nil || le != nil || limits != (cipherwire.Limits{DataBytes: 2 << 20, WireBytes: 3 << 20, Records: 4096}) || size > uint64(limits.WireBytes) || o.TotalChunks != decimalChunks(int64(size)) || o.Manifest.Signer != o.Buyer.Identity.ID || o.Manifest.Profile != "P11_CIPHER_MANIFEST_1" || o.Manifest.SignatureProfile != cipherwire.SignatureProfile || !cipherwire.ValidHash(o.Manifest.ContextHash) || !cipherwire.ValidHash(o.Manifest.HeaderHash) || !cipherwire.ValidHash(o.Manifest.CipherHash) {
		return ErrAdmission
	}
	public, pe := o.Buyer.Identity.Bytes("Ed25519")
	sig, se := cipherwire.Decode64(o.Manifest.Signature, ed25519.SignatureSize)
	msg, me := cipherwire.SigningBytes("MANIFEST_SIGNATURE", o.Manifest.Unsigned(), 8192)
	if pe != nil || se != nil || me != nil || !ed25519.Verify(public, msg, sig) {
		return ErrAdmission
	}
	return nil
}

type Accepted struct {
	lease    executionlease.Verified
	manifest Manifest
	valid    bool
}

func (a Accepted) Verified() executionlease.Verified { return a.lease }
func (a Accepted) Manifest() Manifest {
	raw, _ := a.manifest.Bytes()
	var copy Manifest
	_ = json.Unmarshal(raw, &copy)
	return copy
}
func (a Accepted) ValidAt(now time.Time) bool { return a.valid && a.lease.ValidAt(now) }

func Accept(leaseRaw, manifestRaw []byte, pin ed25519.PublicKey, approval Approval, now time.Time) (Accepted, error) {
	var m Manifest
	if approval.Validate() != nil || canonicaljson.DecodeExact(manifestRaw, &m, MaximumManifest) != nil || m.Validate() != nil {
		return Accepted{}, ErrAdmission
	}
	a := approval
	hard, _ := cipherwire.CanonicalTime(m.HardDeadline)
	if m.Order != a.Order || m.Buyer != a.Buyer || m.Seller != a.Seller || m.Device != a.Device || m.Resource != a.Resource || m.Capability != a.Capability || m.Contract != a.Contract || m.EnvironmentRef != a.EnvironmentRef || m.Environment != a.Environment || m.Engine != a.Engine || m.Release != a.Release || m.ModelDigest != a.ModelDigest || m.RecipeDigest != a.RecipeDigest || m.Policy != a.Policy || m.Protocol != a.Protocol || m.PublicModel != a.PublicModel || m.InputLimit > a.InputLimit || m.OutputLimit > a.OutputLimit || m.Input.Buyer.Hash() != a.BuyerBundle || m.Input.Seller.Hash() != a.SellerBundle || hard.After(a.HardDeadline) {
		return Accepted{}, ErrAdmission
	}
	v, e := executionlease.Verify(leaseRaw, pin, m.plan(), now)
	if e != nil {
		return Accepted{}, ErrAdmission
	}
	l := v.Details()
	created, _ := cipherwire.CanonicalTime(m.Created)
	issued, _ := cipherwire.CanonicalTime(l.Issued)
	initialExpiry, _ := cipherwire.CanonicalTime(m.Input.Manifest.Expires)
	leaseExpiry, _ := cipherwire.CanonicalTime(l.Expires)
	if l.Envelope != m.Input.Context.Object || len(l.InputAssets) != 0 || issued.Before(created) || !created.Before(hard) {
		return Accepted{}, ErrAdmission
	}
	if l.Revision == 1 && leaseExpiry.After(initialExpiry) {
		return Accepted{}, ErrAdmission
	}
	return Accepted{lease: v, manifest: m, valid: true}, nil
}
