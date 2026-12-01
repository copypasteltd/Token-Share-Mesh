// Package blindbuyer owns a buyer's original E2E SDK commands. Its journal is
// encrypted under the enclosing OS-locked node; account/local credentials and
// request/response content are never persisted or sent to plaintext gateways.
package blindbuyer

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/textconsume"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
)

const Profile = "P11_E2E_BUYER_SDK_1"
const MaximumJournalBytes = 4 << 20
const MaximumCommands = 64
const MaximumRoutes = 16

var ErrState = errors.New("original buyer state unavailable; retain original journal and ciphertext")
var ErrScope = errors.New("original buyer contract or credential rejected")
var ErrPending = errors.New("original buyer operation pending; retry original key and body")
var ErrInterrupted = errors.New("original private operation interrupted; no recreation or replacement is permitted")
var ErrClosed = errors.New("original buyer owner closed")

type Journal interface {
	Read() ([]byte, error)
	Commit([]byte) error
}
type Route struct {
	ID             string                  `json:"route_id"`
	CredentialHash string                  `json:"local_credential_sha256"`
	Approval       blindexecution.Approval `json:"original_approval"`
}
type Config struct {
	Profile     string  `json:"profile_id"`
	ControlBase string  `json:"control_base"`
	IssuerPin   string  `json:"issuer_ed25519_public_key"`
	Routes      []Route `json:"approved_routes"`
}

func (c Config) Validate() error {
	p, e := base64.RawURLEncoding.Strict().DecodeString(c.IssuerPin)
	if c.Profile != Profile || devicecontrol.ValidateBase(c.ControlBase) != nil || e != nil || len(p) != ed25519.PublicKeySize || base64.RawURLEncoding.EncodeToString(p) != c.IssuerPin || len(c.Routes) < 1 || len(c.Routes) > MaximumRoutes {
		return ErrScope
	}
	seen := map[string]bool{}
	buyer := ""
	for _, r := range c.Routes {
		if !ids.Valid(r.ID) || !cipherwire.ValidHash(r.CredentialHash) || seen[r.ID] || seen[r.CredentialHash] || r.Approval.Validate() != nil {
			return ErrScope
		}
		seen[r.ID] = true
		seen[r.CredentialHash] = true
		if buyer != "" && buyer != r.Approval.Buyer {
			return ErrScope
		}
		buyer = r.Approval.Buyer
	}
	return nil
}
func (c Config) pin() ed25519.PublicKey {
	p, _ := base64.RawURLEncoding.DecodeString(c.IssuerPin)
	return ed25519.PublicKey(p)
}

type command struct {
	ID             string                 `json:"command_id"`
	Route          string                 `json:"route_id"`
	RequestKey     string                 `json:"local_request_key_mac"`
	RequestBody    string                 `json:"local_request_body_mac"`
	Created        string                 `json:"created_at"`
	Phase          string                 `json:"phase"`
	Spec           textconsume.Spec       `json:"private_response_spec"`
	ClientCall     string                 `json:"original_client_call_id"`
	Call           *blindwire.Call        `json:"original_call,omitempty"`
	InputCipher    *ciphercustody.Result  `json:"original_input_cipher,omitempty"`
	Lease          json.RawMessage        `json:"original_signed_lease,omitempty"`
	Manifest       json.RawMessage        `json:"original_execution_manifest,omitempty"`
	EvidenceHash   string                 `json:"original_execution_evidence_hash,omitempty"`
	Output         *blinddelivery.View    `json:"original_output,omitempty"`
	OutputCipher   *ciphercustody.Result  `json:"original_output_cipher,omitempty"`
	ReceiptID      string                 `json:"original_receipt_id"`
	ReceiptKey     string                 `json:"original_receipt_post_key"`
	Receipt        *blinddelivery.Receipt `json:"original_receipt,omitempty"`
	ReadRecoveries []ReadRecoveryAudit    `json:"explicit_read_recoveries,omitempty"`
}
type diskState struct {
	Profile  string    `json:"profile_id"`
	Binding  string    `json:"binding_digest"`
	Config   Config    `json:"configuration"`
	Commands []command `json:"commands"`
}
type CommandStatus struct {
	ID               string `json:"command_id"`
	Route            string `json:"route_id"`
	Call             string `json:"call_id,omitempty"`
	Phase            string `json:"phase"`
	Receipt          string `json:"receipt_id,omitempty"`
	PlannedReceipt   string `json:"planned_receipt_id"`
	OutputManifest   string `json:"original_output_manifest_hash,omitempty"`
	RecoveryRevision string `json:"read_recovery_revision"`
}
type Status struct {
	Profile  string          `json:"profile_id"`
	Commands []CommandStatus `json:"commands"`
	Capacity int             `json:"maximum_commands"`
}
