package blindexecution

import (
	"encoding/json"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
)

type Delivery struct {
	Profile  string                `json:"profile_id"`
	Call     string                `json:"call_id"`
	State    string                `json:"state"`
	Action   string                `json:"action"`
	Lease    *executionlease.Lease `json:"lease,omitempty"`
	Manifest json.RawMessage       `json:"original_manifest,omitempty"`
	Issuer   string                `json:"issuer_key_id,omitempty"`
	Replayed bool                  `json:"replayed"`
}
type Cleanup struct {
	Request          string `json:"request_id"`
	ManifestHash     string `json:"manifest_hash"`
	WorkStopped      bool   `json:"work_stopped"`
	TokensRevoked    bool   `json:"tokens_revoked"`
	WorkspaceCleared bool   `json:"workspace_cleared"`
}
type Report struct {
	Lease           string   `json:"lease_id"`
	Revision        int64    `json:"lease_revision"`
	Sequence        string   `json:"sequence"`
	LocalGeneration string   `json:"local_generation"`
	Phase           string   `json:"phase"`
	Cleanup         *Cleanup `json:"cleanup,omitempty"`
}

func (r Report) Validate() error {
	if !ids.Valid(r.Lease) || r.Revision < 1 || r.Revision > 2147483647 {
		return ErrAdmission
	}
	if _, e := cipherwire.Counter(r.Sequence, false, 63); e != nil {
		return ErrAdmission
	}
	if _, e := cipherwire.Counter(r.LocalGeneration, false, 64); e != nil {
		return ErrAdmission
	}
	switch r.Phase {
	case "ACKED", "RUNNING":
		if r.Cleanup != nil {
			return ErrAdmission
		}
	case "CLEANED":
		if r.Cleanup == nil || r.Cleanup.Request != r.Lease || !cipherwire.ValidHash(r.Cleanup.ManifestHash) || !r.Cleanup.WorkStopped || !r.Cleanup.TokensRevoked || !r.Cleanup.WorkspaceCleared {
			return ErrAdmission
		}
	default:
		return ErrAdmission
	}
	return nil
}

type Ack struct {
	Profile  string                `json:"profile_id"`
	LeaseID  string                `json:"lease_id"`
	Sequence string                `json:"sequence"`
	Action   string                `json:"action"`
	Lease    *executionlease.Lease `json:"lease,omitempty"`
	Replayed bool                  `json:"replayed"`
}
