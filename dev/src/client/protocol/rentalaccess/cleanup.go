package rentalaccess

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const CleanupProfile = "P11_RENTAL_DEVICE_CLEANUP_ED25519_1"

// Keep the original public session VERSION ceiling; reserve one revision for
// report receipt and one for the independent decision. Generations stay BIGINT.
const CleanupMaximumVersion int64 = 2147483647

// CleanupWrite records an assertion by the original device. Valid signatures
// never supply independent residual verification or budget-release authority.
type CleanupWrite struct {
	Expected         int64  `json:"expected_version"`
	Generation       string `json:"resource_lock_generation"`
	WorkStopped      bool   `json:"work_stopped"`
	TokensRevoked    bool   `json:"tokens_revoked"`
	WorkspaceCleared bool   `json:"workspace_cleared"`
	ManifestHash     string `json:"cleanup_manifest_hash"`
	Profile          string `json:"signature_profile_id"`
	Signature        string `json:"signature"`
}

type CleanupScope struct {
	Session               string `json:"session_id"`
	Order                 string `json:"order_id"`
	Buyer                 string `json:"buyer_id"`
	Seller                string `json:"seller_id"`
	Device                string `json:"device_id"`
	Resource              string `json:"resource_id"`
	Generation            string `json:"resource_lock_generation"`
	Environment           string `json:"environment_revision"`
	EnvironmentHash       string `json:"kernel_environment_digest"`
	ExecutionManifestHash string `json:"execution_manifest_hash"`
}

// CleanupContext is read over the independently configured authenticated control
// origin by the original signed device; it is not a platform-signed response or execution
// permission. The receiver must compare Scope against its own original plan.
type CleanupContext struct {
	Profile string       `json:"profile_id"`
	Scope   CleanupScope `json:"scope"`
	Version int64        `json:"session_version"`
	State   string       `json:"state"`
	Cleanup string       `json:"cleanup_state"`
	Stopped string       `json:"stopped_at"`
}

const CleanupContextProfile = "P11_RENTAL_CLEANUP_CONTEXT_1"

func (c CleanupContext) Bind(original CleanupScope) error {
	if c.Profile != CleanupContextProfile || c.Scope != original || c.Version < 1 || c.Version > CleanupMaximumVersion-2 ||
		(c.State != "STOPPING" && c.State != "QUARANTINED") {
		return errors.New("original stopped cleanup context required")
	}
	if c.Cleanup != "PENDING" && c.Cleanup != "FAILED" {
		return errors.New("original cleanup phase required")
	}
	at, e := time.Parse(time.RFC3339Nano, c.Stopped)
	if e != nil || at.IsZero() || c.Stopped != at.UTC().Format(time.RFC3339Nano) {
		return errors.New("original stopped clock required")
	}
	in := CleanupWrite{Expected: c.Version, Generation: original.Generation, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: original.ExecutionManifestHash, Profile: CleanupProfile}
	_, e = CleanupMessage(original, in)
	return e
}

const CleanupReportProfile = "P11_RENTAL_CLEANUP_REPORT_1"

// CleanupReceipt is safe immutable metadata. PENDING means report receipt only;
// CONFIRMED can release the original physical slot, never an order budget.
type CleanupReceipt struct {
	Profile          string       `json:"profile_id"`
	ID               string       `json:"report_id"`
	Scope            CleanupScope `json:"scope"`
	Session          SessionView  `json:"session"`
	State            string       `json:"verification_state"`
	ManifestHash     string       `json:"cleanup_manifest_hash"`
	ReportDigest     string       `json:"report_digest"`
	Created          time.Time    `json:"reported_at"`
	DecisionID       string       `json:"decision_id,omitempty"`
	PhysicalReleased bool         `json:"physical_released"`
	BudgetReleased   bool         `json:"budget_released"`
	Replayed         bool         `json:"-"`
}

func (r CleanupReceipt) Bind(scope CleanupScope, in CleanupWrite) error {
	raw, err := json.Marshal(in)
	sum := sha256.Sum256(raw)
	_, scopeErr := CleanupMessage(scope, in)
	if scopeErr != nil || err != nil || r.ReportDigest != hex.EncodeToString(sum[:]) || r.Profile != CleanupReportProfile || r.Scope != scope || !ids.Valid(r.ID) || !executionlease.Hash(r.ReportDigest) ||
		r.ManifestHash != in.ManifestHash || r.Created.IsZero() || r.BudgetReleased || in.Validate() != nil ||
		r.Session.ID != scope.Session || r.Session.Order != scope.Order || r.Session.Seller != scope.Seller || r.Session.Device != scope.Device || r.Session.Environment != scope.Environment || r.Session.Version < in.Expected+1 || r.Session.Budget < 1 ||
		r.Session.VerifiedMS != nil || r.Session.Charge != nil {
		return errors.New("original safe cleanup receipt required")
	}
	switch r.State {
	case "PENDING":
		if r.PhysicalReleased || r.DecisionID != "" || r.Session.Version != in.Expected+1 || r.Session.State != "CLEANING" || r.Session.Cleanup != "PENDING" {
			return errors.New("pending cleanup cannot release original ownership")
		}
	case "CONFIRMED":
		if !r.PhysicalReleased || !ids.Valid(r.DecisionID) || r.Session.Version != in.Expected+2 || r.Session.State != "CLOSED" || r.Session.Cleanup != "ACKED" {
			return errors.New("original cleanup confirmation required")
		}
	case "REJECTED":
		if r.PhysicalReleased || !ids.Valid(r.DecisionID) || r.Session.Version != in.Expected+2 || r.Session.State != "QUARANTINED" || r.Session.Cleanup != "FAILED" {
			return errors.New("rejected cleanup retains original ownership")
		}
	default:
		return errors.New("original cleanup verification state required")
	}
	return nil
}
func DecodeCleanupReceipt(raw []byte, scope CleanupScope, in CleanupWrite) (CleanupReceipt, error) {
	var r CleanupReceipt
	var object map[string]json.RawMessage
	if strictjson.Decode(raw, &r, 16384) != nil || json.Unmarshal(raw, &object) != nil || r.Bind(scope, in) != nil {
		return CleanupReceipt{}, errors.New("original bounded cleanup receipt required")
	}
	for _, name := range []string{"profile_id", "report_id", "scope", "session", "verification_state", "cleanup_manifest_hash", "report_digest", "reported_at", "physical_released", "budget_released"} {
		if len(object[name]) == 0 {
			return CleanupReceipt{}, errors.New("original complete cleanup receipt required")
		}
	}
	var session map[string]json.RawMessage
	if json.Unmarshal(object["session"], &session) != nil {
		return CleanupReceipt{}, errors.New("original session receipt required")
	}
	for _, name := range []string{"session_id", "order_id", "seller_id", "device_id", "version", "state", "environment_revision", "confirmed_budget_fen", "cleanup_state"} {
		if len(session[name]) == 0 {
			return CleanupReceipt{}, errors.New("original complete session receipt required")
		}
	}
	return r, nil
}

func (in CleanupWrite) Validate() error {
	signature, err := base64.RawURLEncoding.Strict().DecodeString(in.Signature)
	generation, ge := strconv.ParseInt(in.Generation, 10, 64)
	if in.Expected < 1 || in.Expected > CleanupMaximumVersion-2 || ge != nil || generation < 1 || strconv.FormatInt(generation, 10) != in.Generation ||
		!in.WorkStopped || !in.TokensRevoked || !in.WorkspaceCleared || !executionlease.Hash(in.ManifestHash) || in.Profile != CleanupProfile ||
		err != nil || len(signature) != ed25519.SignatureSize || base64.RawURLEncoding.EncodeToString(signature) != in.Signature {
		return errors.New("original signed rental cleanup assertion required")
	}
	return nil
}

// Fixed ASCII/LF is independent of JSON formatting. The complete context comes
// from the original immutable plan, not a caller-selected later owner.
func CleanupMessage(scope CleanupScope, in CleanupWrite) ([]byte, error) {
	unsigned := in
	unsigned.Signature = base64.RawURLEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	if unsigned.Validate() != nil || scope.Generation != in.Generation || scope.Buyer == scope.Seller {
		return nil, errors.New("original rental cleanup scope required")
	}
	for _, id := range []string{scope.Session, scope.Order, scope.Buyer, scope.Seller, scope.Device, scope.Resource, scope.Environment} {
		if !ids.Valid(id) {
			return nil, errors.New("original rental cleanup identifiers required")
		}
	}
	if !executionlease.Hash(scope.EnvironmentHash) || !executionlease.Hash(scope.ExecutionManifestHash) {
		return nil, errors.New("original rental cleanup plan digests required")
	}
	return []byte(strings.Join([]string{CleanupProfile, scope.Session, scope.Order, scope.Buyer, scope.Seller, scope.Device, scope.Resource, scope.Generation,
		scope.Environment, scope.EnvironmentHash, scope.ExecutionManifestHash, strconv.FormatInt(in.Expected, 10), "WORK_STOPPED", "TOKENS_REVOKED", "WORKSPACE_CLEARED", in.ManifestHash, ""}, "\n")), nil
}
func SignCleanup(key ed25519.PrivateKey, scope CleanupScope, in CleanupWrite) (CleanupWrite, error) {
	if len(key) != ed25519.PrivateKeySize {
		return CleanupWrite{}, errors.New("original device signing key required")
	}
	derived := ed25519.NewKeyFromSeed(key.Seed())
	defer clear(derived)
	if !bytes.Equal(derived, key) {
		return CleanupWrite{}, errors.New("consistent original device signing key required")
	}
	message, err := CleanupMessage(scope, in)
	if err != nil {
		return CleanupWrite{}, err
	}
	in.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, message))
	return in, nil
}
func VerifyCleanup(key ed25519.PublicKey, scope CleanupScope, in CleanupWrite) error {
	message, err := CleanupMessage(scope, in)
	signature, se := base64.RawURLEncoding.Strict().DecodeString(in.Signature)
	if err != nil || se != nil || in.Validate() != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, message, signature) {
		return errors.New("original device cleanup signature rejected")
	}
	return nil
}
