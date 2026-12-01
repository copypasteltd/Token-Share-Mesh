package node

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"strconv"
	"time"
)

const BlindHostProfile = "P11_E2E_EXECUTION_HOST_1"

type BlindHostRule struct {
	Approval       blindexecution.Approval `json:"original_approval"`
	PhysicalDigest string                  `json:"physical_resource_digest"`
}

func (c HostConfig) validateBlind(device, seller string) error {
	pin, err := base64.RawURLEncoding.Strict().DecodeString(c.IssuerPin)
	if c.Profile != BlindHostProfile || err != nil || len(pin) != ed25519.PublicKeySize || base64.RawURLEncoding.EncodeToString(pin) != c.IssuerPin || len(c.Rules) != 0 || len(c.BlindRules) < 1 || len(c.BlindRules) > MaximumHostRules || len(canonicalHostJSON(c)) > hostConfigLimit-28 {
		return ErrHostPolicy
	}
	seen, physical := map[string]bool{}, map[string]string{}
	for _, r := range c.BlindRules {
		a := r.Approval
		key := a.Order + "\n" + a.BuyerBundle + "\n" + a.SellerBundle + "\n" + a.Protocol + "\n" + a.Policy
		if a.Validate() != nil || a.Device != device || a.Seller != seller || !cipherwire.ValidHash(r.PhysicalDigest) || seen[key] || !nativeReleaseLabel.MatchString(a.Release) {
			return ErrHostPolicy
		}
		seen[key] = true
		if old := physical[a.Resource]; old != "" && old != r.PhysicalDigest {
			return ErrHostPolicy
		}
		physical[a.Resource] = r.PhysicalDigest
		for resource, digest := range physical {
			if resource != a.Resource && digest == r.PhysicalDigest {
				return ErrHostPolicy
			}
		}
	}
	return nil
}
func (c HostConfig) blindApproval(m blindexecution.Manifest) (blindexecution.Approval, error) {
	if c.Profile != BlindHostProfile {
		return blindexecution.Approval{}, ErrHostPolicy
	}
	var result blindexecution.Approval
	count := 0
	for _, r := range c.BlindRules {
		a := r.Approval
		if a.Order == m.Order && a.BuyerBundle == m.Input.Buyer.Hash() && a.SellerBundle == m.Input.Seller.Hash() && a.Protocol == m.Protocol && a.Policy == m.Policy {
			result = a
			count++
		}
	}
	if count != 1 {
		return result, ErrHostPolicy
	}
	return result, nil
}

type blindHostProgress struct {
	Key     string                `json:"original_key"`
	Write   blindexecution.Report `json:"original_report"`
	Ack     *blindexecution.Ack   `json:"original_ack,omitempty"`
	Applied bool                  `json:"applied"`
}
type blindHostOutput struct {
	ReservationKey string                `json:"original_reservation_key"`
	Delivery       string                `json:"delivery_id,omitempty"`
	Object         string                `json:"object_id,omitempty"`
	BindingHash    string                `json:"binding_hash,omitempty"`
	Cipher         *ciphercustody.Result `json:"original_cipher,omitempty"`
	Published      bool                  `json:"published"`
}
type blindHostState struct {
	Profile         string             `json:"profile_id"`
	NoOffer         bool               `json:"permanent_no_offer"`
	LocalGeneration string             `json:"local_generation,omitempty"`
	Sequence        string             `json:"last_applied_sequence"`
	CurrentLease    json.RawMessage    `json:"last_signed_server_lease,omitempty"`
	Progress        *blindHostProgress `json:"progress,omitempty"`
	Output          *blindHostOutput   `json:"output,omitempty"`
	Stopped         bool               `json:"local_stop_required"`
}

func blindReportKey(id, sequence string) string {
	return "bhp_" + hostDigest([]byte("P11/BLIND/HOST/REPORT/1\x00"+id+"\x00"+sequence))
}
func (h *Host) acceptBlind(rawLease, rawManifest []byte, now time.Time) (blindexecution.Accepted, error) {
	var m blindexecution.Manifest
	if h.config.Profile != BlindHostProfile || canonicaljson.DecodeExact(rawManifest, &m, blindexecution.MaximumManifest) != nil {
		return blindexecution.Accepted{}, ErrHostPolicy
	}
	a, err := h.config.blindApproval(m)
	if err != nil {
		return blindexecution.Accepted{}, err
	}
	accepted, err := blindexecution.Accept(rawLease, rawManifest, h.config.pin(), a, now)
	if err != nil || accepted.Manifest().Device != h.device || accepted.Manifest().Seller != h.seller {
		return blindexecution.Accepted{}, ErrHostPolicy
	}
	return accepted, nil
}
func (h *Host) originalBlind(c hostCommand) (blindexecution.Accepted, error) {
	var l executionlease.Lease
	if c.Blind == nil || strictjson.Decode(c.Lease, &l, executionlease.MaximumBody) != nil {
		return blindexecution.Accepted{}, ErrHost
	}
	issued, err := cipherwire.CanonicalTime(l.Issued)
	if err != nil {
		return blindexecution.Accepted{}, ErrHost
	}
	return h.acceptBlind(c.Lease, c.Manifest, issued)
}
func currentBlindLease(c hostCommand) []byte {
	if c.Blind != nil && len(c.Blind.CurrentLease) > 0 {
		return c.Blind.CurrentLease
	}
	return c.Lease
}
func (h *Host) validBlindCommand(c hostCommand) bool {
	b := c.Blind
	if b == nil || b.Profile != BlindHostProfile || c.Claim.Device != h.device || c.Claim.Validate(c.ID) != nil || !validHostPhase(c.Phase) || len(c.Lease) > executionlease.MaximumBody || len(c.Manifest) > blindexecution.MaximumManifest || c.CleanupReport != nil || c.CleanupAck != nil || c.Progress != nil || c.ResultRetired || c.ResultDelivery != nil || len(c.ResultDeliveryAck) > 0 || c.UsageStatement != nil || len(c.UsageAck) > 0 || c.ResultContent != nil {
		return false
	}
	seq, err := cipherwire.Counter(b.Sequence, true, 63)
	if err != nil || seq > 16384 {
		return false
	}
	if c.Phase == "CLAIM_PENDING" {
		return len(c.Lease) == 0 && len(c.Manifest) == 0 && b.LocalGeneration == "" && seq == 0 && b.Progress == nil && b.Output == nil && len(b.CurrentLease) == 0 && !b.Stopped
	}
	if b.NoOffer || c.Phase == "CLAIMED" {
		return false
	}
	original, err := h.originalBlind(c)
	if err != nil || original.Manifest().Capability != c.Claim.Capability {
		return false
	}
	if b.LocalGeneration != "" {
		if _, err = cipherwire.Counter(b.LocalGeneration, false, 64); err != nil {
			return false
		}
	}
	if c.Phase != "VERIFIED" && b.LocalGeneration == "" {
		return false
	}
	if b.Progress == nil && (seq != 0 || c.Phase == "SUBMITTING" || c.Phase == "SUBMITTED" || c.Phase == "CLEANED") {
		return false
	}
	var current executionlease.Lease
	if strictjson.Decode(currentBlindLease(c), &current, executionlease.MaximumBody) != nil || !executionlease.SameOwner(original.Verified().Details(), current) {
		return false
	}
	issued, err := cipherwire.CanonicalTime(current.Issued)
	if err != nil {
		return false
	}
	if _, err = h.acceptBlind(currentBlindLease(c), c.Manifest, issued); err != nil {
		return false
	}
	if current.Revision < original.Verified().Details().Revision {
		return false
	}
	if p := b.Progress; p != nil {
		n, e := cipherwire.Counter(p.Write.Sequence, false, 63)
		if e != nil || p.Write.Validate() != nil || p.Key != blindReportKey(c.ID, p.Write.Sequence) || p.Write.Lease != current.ID || p.Write.LocalGeneration != b.LocalGeneration || p.Applied && (p.Ack == nil || n != seq) || !p.Applied && n != seq+1 {
			return false
		}
		if p.Ack != nil {
			a := p.Ack
			if a.Profile != blindexecution.Profile || a.LeaseID != current.ID || a.Sequence != p.Write.Sequence {
				return false
			}
			switch a.Action {
			case "CONTINUE":
				if a.Lease == nil || p.Write.Phase == "CLEANED" || !executionlease.SameOwner(original.Verified().Details(), *a.Lease) || a.Lease.Revision < p.Write.Revision || a.Lease.Revision > p.Write.Revision+1 {
					return false
				}
				if p.Applied && string(canonicalHostJSON(a.Lease)) != string(canonicalHostJSON(current)) {
					return false
				}
				t, e := cipherwire.CanonicalTime(a.Lease.Issued)
				if e != nil {
					return false
				}
				if _, e = h.acceptBlind(canonicalHostJSON(a.Lease), c.Manifest, t); e != nil {
					return false
				}
			case "STOP":
				if a.Lease != nil || p.Write.Phase == "CLEANED" {
					return false
				}
			case "CLEANED":
				if a.Lease != nil || p.Write.Phase != "CLEANED" || c.Phase != "CLEANED" {
					return false
				}
			default:
				return false
			}
		}
		// Until CONTINUE is applied, the frozen report names the currently
		// stored revision. Applied CONTINUE may carry that exact revision at
		// the hard deadline, or its single signed successor. Stop/cleanup do
		// not replace the last signed lease.
		appliedContinue := p.Applied && p.Ack != nil && p.Ack.Action == "CONTINUE"
		if !appliedContinue && p.Write.Revision != current.Revision {
			return false
		}
		if p.Write.Phase == "CLEANED" && (c.Phase != "CLEANED" || p.Write.Cleanup.ManifestHash != original.Manifest().Digest()) {
			return false
		}
	}
	if o := b.Output; o != nil {
		if len(o.ReservationKey) < 8 || len(o.ReservationKey) > 128 {
			return false
		}
		if o.Delivery == "" {
			return o.Object == "" && o.BindingHash == "" && o.Cipher == nil && !o.Published
		}
		if !cipherwire.ValidHash(o.BindingHash) || !ids.Valid(o.Object) || !ids.Valid(o.Delivery) {
			return false
		}
		if o.Cipher != nil && (!o.Cipher.Handle.Validate() || o.Cipher.Manifest.Hash() != o.Cipher.Handle.ManifestHash || o.Cipher.Manifest.CipherBytes != o.Cipher.Bytes) {
			return false
		}
		if o.Published && o.Cipher == nil {
			return false
		}
	}
	return true
}
func nextBlindSequence(b *blindHostState) (string, error) {
	n, err := strconv.ParseUint(b.Sequence, 10, 63)
	if err != nil || n >= 16384 {
		return "", ErrHostPending
	}
	return strconv.FormatUint(n+1, 10), nil
}
