package blindexecution

import (
	"crypto/ed25519"
	"encoding/json"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const EvidenceProfile = "P11_E2E_EXECUTION_EVIDENCE_1"
const MaximumEvidence = 65536

// Evidence contains the retained FIRST signed payload, not the live/latest
// lease. The explicit false flag and separate profile prohibit treating an
// expired historical proof as a claim, renewal, submission or cleanup permit.
type Evidence struct {
	Profile            string          `json:"profile_id"`
	Call               string          `json:"call_id"`
	LeaseID            string          `json:"lease_id"`
	State              string          `json:"observed_lease_state"`
	Action             string          `json:"action"`
	ExecutionPermitted *bool           `json:"execution_permitted"`
	OriginalLease      json.RawMessage `json:"original_signed_lease"`
	Manifest           json.RawMessage `json:"original_manifest"`
	Issuer             string          `json:"issuer_key_id"`
}
type Historical struct {
	original Accepted
	valid    bool
}

func (h Historical) Manifest() Manifest {
	if !h.valid {
		return Manifest{}
	}
	return h.original.Manifest()
}
func (h Historical) OriginalLease() []byte {
	if !h.valid {
		return nil
	}
	return h.original.Verified().Metadata()
}
func (h Historical) ManifestBytes() []byte {
	if !h.valid {
		return nil
	}
	raw, _ := h.original.Manifest().Bytes()
	return raw
}
func (h Historical) LeaseID() string {
	if !h.valid {
		return ""
	}
	return h.original.Verified().Details().ID
}
func (h Historical) Digest() string {
	if !h.valid {
		return ""
	}
	return HistoricalDigest(h.original.Verified(), h.original.Manifest())
}
func HistoricalDigest(original executionlease.Verified, m Manifest) string {
	if m.Validate() != nil || original.Details().Revision != 1 || original.Details().ManifestHash != m.Digest() {
		return ""
	}
	return canonicaljson.Digest("P11/E2E/HISTORICAL_EXECUTION/1\x00", []byte(original.Digest()+"\x00"+m.Digest()))
}
func ParseEvidence(raw []byte, pin ed25519.PublicKey, approval Approval) (Historical, error) {
	var e Evidence
	if canonicaljson.DecodeExact(raw, &e, MaximumEvidence) != nil {
		return Historical{}, ErrAdmission
	}
	return VerifyEvidence(e, pin, approval)
}
func VerifyEvidence(e Evidence, pin ed25519.PublicKey, approval Approval) (Historical, error) {
	if e.Profile != EvidenceProfile || !ids.Valid(e.Call) || !ids.Valid(e.LeaseID) || !ids.Valid(e.Issuer) || e.Action != "HISTORICAL_METADATA_ONLY" || e.ExecutionPermitted == nil || *e.ExecutionPermitted {
		return Historical{}, ErrAdmission
	}
	switch e.State {
	case "ISSUED", "ACKED", "EXPIRED", "REVOKED", "CLOSED":
	default:
		return Historical{}, ErrAdmission
	}
	var l executionlease.Lease
	if strictjson.Decode(e.OriginalLease, &l, executionlease.MaximumBody) != nil || l.ID != e.LeaseID || l.Job != e.Call || l.Revision != 1 {
		return Historical{}, ErrAdmission
	}
	issued, er := cipherwire.CanonicalTime(l.Issued)
	if er != nil {
		return Historical{}, ErrAdmission
	}
	a, er := Accept(e.OriginalLease, e.Manifest, pin, approval, issued)
	if er != nil || a.Manifest().Call != e.Call || a.Manifest().Created != l.Issued || l.NotBefore != l.Issued {
		return Historical{}, ErrAdmission
	}
	return Historical{original: a, valid: true}, nil
}
