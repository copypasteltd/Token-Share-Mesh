// Package disputes preserves original C2C facts, bounded seller-settlement holds
// and optional selected copies. A support decision never authorizes a payment.
package disputes

import (
	"encoding/json"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/money"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const PolicyProfile = "P11_ORIGINAL_DISPUTE_POLICY_1"
const StatementConsent = "dispute_statement_v1"
const CopyConsent = "dispute_selected_copy_v1"
const MaximumCopyBytes = 262144
const MaximumCopyRequest = 393216

type Policy struct {
	Profile          string `json:"profile_id"`
	ID               string `json:"policy_id"`
	Evidence         string `json:"publication_evidence_ref"`
	OpenSeconds      int64  `json:"opening_window_seconds"`
	ResponseSeconds  int64  `json:"response_seconds"`
	DecisionSeconds  int64  `json:"decision_seconds"`
	AppealSeconds    int64  `json:"appeal_seconds"`
	HoldSeconds      int64  `json:"hold_seconds"`
	OrderHoldSeconds int64  `json:"maximum_order_hold_seconds"`
	AppealRounds     int    `json:"maximum_appeal_rounds"`
	CopyTTLSeconds   int64  `json:"maximum_copy_ttl_seconds"`
}

func (p Policy) Validate() error {
	if p.Profile != PolicyProfile || !ids.Valid(p.ID) || !ids.Valid(p.Evidence) || p.OpenSeconds < 1 || p.OpenSeconds > 90*86400 || p.ResponseSeconds < 1 || p.ResponseSeconds > p.DecisionSeconds || p.DecisionSeconds > 7*86400 || p.AppealSeconds < 1 || p.AppealSeconds > 30*86400 || p.HoldSeconds < 1 || p.HoldSeconds > 7*86400 || p.OrderHoldSeconds < p.HoldSeconds || p.OrderHoldSeconds > 30*86400 || p.DecisionSeconds > p.OrderHoldSeconds || p.AppealRounds < 1 || p.AppealRounds > 3 || p.CopyTTLSeconds < 1 || p.CopyTTLSeconds > 86400 {
		return invalid()
	}
	return nil
}
func (p Policy) Bytes() []byte  { b, _ := canonicaljson.Encode(p, 65536); return b }
func (p Policy) Digest() string { return canonicaljson.Digest("P11/DISPUTE/POLICY/1\x00", p.Bytes()) }

type PolicyView struct {
	Policy          Policy `json:"policy"`
	Digest          string `json:"policy_digest"`
	CopiesAvailable bool   `json:"selected_copies_available"`
}
type OpenInput struct {
	Order           string `json:"order_id"`
	ExpectedVersion int64  `json:"expected_order_version"`
	Policy          string `json:"policy_id"`
	Reason          string `json:"reason_code"`
	Statement       string `json:"statement"`
	Consent         string `json:"visibility_consent_version"`
	Resolution      string `json:"requested_resolution"`
}
type VersionInput struct {
	ExpectedVersion int64 `json:"expected_version"`
}
type StatementInput struct {
	ExpectedVersion int64  `json:"expected_version"`
	Reason          string `json:"reason_code"`
	Statement       string `json:"statement"`
	Consent         string `json:"visibility_consent_version"`
}
type DecisionInput struct {
	ExpectedVersion  int64    `json:"expected_version"`
	Code             string   `json:"decision_code"`
	Responsibility   string   `json:"responsibility"`
	Reason           string   `json:"reason_code"`
	Statement        string   `json:"statement"`
	Evidence         []string `json:"evidence_refs"`
	AppealResolution string   `json:"appeal_resolution,omitempty"`
}
type AppealInput struct {
	ExpectedVersion int64  `json:"expected_version"`
	Decision        string `json:"decision_ref"`
	Reason          string `json:"reason_code"`
	Statement       string `json:"statement"`
	Consent         string `json:"visibility_consent_version"`
}
type CopyInput struct {
	ExpectedVersion int64  `json:"expected_version"`
	Reviewer        string `json:"expected_reviewer_id"`
	Kind            string `json:"kind"`
	Label           string `json:"field_label"`
	Consent         string `json:"visibility_consent_version"`
	TTLSeconds      int64  `json:"expires_in_seconds"`
	Text            string `json:"selected_text,omitempty"`
	PNG             string `json:"png_base64,omitempty"`
}
type CopyActionInput struct {
	ExpectedVersion int64  `json:"expected_version"`
	CopyVersion     int64  `json:"expected_copy_version"`
	Receipt         string `json:"read_receipt_id,omitempty"`
}
type CopyRecoveryInput struct {
	OriginalKey     string `json:"original_operation_key"`
	ExpectedVersion int64  `json:"expected_version,omitempty"`
}
type CopyRecovery struct {
	State string `json:"state"`
	Copy  string `json:"original_copy_id,omitempty"`
	Case  Case   `json:"dispute"`
}
type Fact struct {
	Ref         string    `json:"reference_id"`
	Kind        string    `json:"kind"`
	State       string    `json:"state"`
	Amount      money.Fen `json:"amount_fen,omitempty"`
	Environment string    `json:"environment,omitempty"`
}
type Facts struct {
	Order     string    `json:"order_id"`
	Contract  string    `json:"contract_hash"`
	Observed  time.Time `json:"observed_at"`
	Items     []Fact    `json:"items"`
	Truncated bool      `json:"truncated"`
}
type StatementPreview struct {
	ID      string    `json:"statement_id"`
	Actor   string    `json:"actor_role"`
	Text    string    `json:"preview"`
	Created time.Time `json:"created_at"`
}
type Hold struct {
	State   string    `json:"state"`
	Expires time.Time `json:"expires_at"`
	Limit   time.Time `json:"order_hold_limit_at"`
	Meaning string    `json:"meaning"`
}
type Recommendation struct {
	ID                     string `json:"recommendation_id"`
	Order                  string `json:"order_id"`
	Decision               string `json:"decision_id"`
	FinancialAuthorization bool   `json:"financial_authorization"`
	State                  string `json:"state"`
}
type Decision struct {
	ID               string          `json:"decision_id"`
	Version          int64           `json:"case_version"`
	Round            int             `json:"appeal_round"`
	Code             string          `json:"decision_code"`
	Responsibility   string          `json:"responsibility"`
	Scope            string          `json:"finding_scope"`
	Reason           string          `json:"reason_code"`
	Statement        string          `json:"statement"`
	Evidence         []string        `json:"evidence_refs"`
	FactsDigest      string          `json:"facts_digest"`
	AppealResolution string          `json:"appeal_resolution,omitempty"`
	Recommendation   *Recommendation `json:"refund_recommendation,omitempty"`
	Created          time.Time       `json:"created_at"`
}
type Copy struct {
	ID         string    `json:"copy_id"`
	Owner      string    `json:"owner_id"`
	Reviewer   string    `json:"reviewer_id"`
	Assignment int64     `json:"assignment_version"`
	Version    int64     `json:"version"`
	Kind       string    `json:"kind"`
	Label      string    `json:"field_label"`
	State      string    `json:"state"`
	Expires    time.Time `json:"expires_at"`
	Bytes      int       `json:"cipher_bytes"`
}
type CopyContent struct {
	Copy    Copy   `json:"copy"`
	Receipt string `json:"read_receipt_id"`
	Mime    string `json:"mime_type"`
	Text    string `json:"selected_text,omitempty"`
	PNG     string `json:"png_base64,omitempty"`
	Meaning string `json:"meaning"`
}
type Case struct {
	RequestedResolution string             `json:"requested_resolution"`
	CopiesAvailable     bool               `json:"selected_copies_available"`
	ID                  string             `json:"dispute_id"`
	Order               string             `json:"order_id"`
	Buyer               string             `json:"buyer_id"`
	Seller              string             `json:"seller_id"`
	OpenedBy            string             `json:"opened_by"`
	Version             int64              `json:"version"`
	State               string             `json:"state"`
	Reason              string             `json:"reason_code"`
	Mode                string             `json:"service_mode"`
	Privacy             string             `json:"privacy_profile"`
	Policy              Policy             `json:"policy"`
	Reviewer            string             `json:"assigned_reviewer_id,omitempty"`
	Assignment          int64              `json:"assignment_version"`
	Round               int                `json:"appeal_round"`
	ResponseDue         time.Time          `json:"response_due_at"`
	DecisionDue         time.Time          `json:"decision_due_at"`
	AppealDue           *time.Time         `json:"appeal_due_at,omitempty"`
	Escalated           bool               `json:"escalated"`
	Hold                Hold               `json:"settlement_hold"`
	Facts               Facts              `json:"facts"`
	Statements          []StatementPreview `json:"statement_previews"`
	Copies              []Copy             `json:"active_copies"`
	Decision            *Decision          `json:"latest_decision,omitempty"`
	Updated             time.Time          `json:"updated_at"`
	Replayed            bool               `json:"-"`
}
type Page struct {
	Items []Case  `json:"items"`
	Next  *string `json:"next_cursor"`
}
type HistoryEntry struct {
	ID        string    `json:"action_id"`
	Version   int64     `json:"case_version"`
	Action    string    `json:"action"`
	Reason    string    `json:"reason_code"`
	Reference string    `json:"reference_id,omitempty"`
	State     string    `json:"state"`
	Text      string    `json:"statement,omitempty"`
	Created   time.Time `json:"created_at"`
}
type HistoryPage struct {
	Dispute string         `json:"dispute_id"`
	Items   []HistoryEntry `json:"items"`
	Next    *string        `json:"next_cursor"`
}

func invalid() error { return fault.New(fault.Invalid, "Invalid original dispute request") }
func conflict() error {
	return fault.New(fault.Conflict, "Original dispute changed; retain original operation")
}
func missing() error { return fault.New(fault.NotFound, "Original dispute not found") }
func unavailable() error {
	return fault.New(fault.Unavailable, "Original dispute service or selected-copy key is unavailable")
}
func version(v int64) bool { return v >= 1 && v < 2147483646 }
func text(s string, min, max int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) < min || utf8.RuneCountInString(s) > max || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return false
		}
	}
	return true
}
func one(s string, values ...string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}
func reason(s string) bool {
	return one(s, "SERVICE_UNAVAILABLE", "DELIVERY_OR_SPECIFICATION", "BILLING_OR_PAYMENT", "PRIVACY_OR_ACCESS", "OTHER_CONTRACT_ISSUE")
}
func references(a []string) bool {
	if len(a) < 1 || len(a) > 20 {
		return false
	}
	m := map[string]bool{}
	for _, id := range a {
		if !ids.Valid(id) || m[id] {
			return false
		}
		m[id] = true
	}
	return true
}
func validKey(s string) bool {
	if len(s) < 8 || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if r < 33 || r > 126 {
			return false
		}
	}
	return true
}
func (i OpenInput) Validate() error {
	if !ids.Valid(i.Order) || !version(i.ExpectedVersion) || !ids.Valid(i.Policy) || !reason(i.Reason) || !text(i.Statement, 1, 4000) || i.Consent != StatementConsent || !one(i.Resolution, "REFUND", "CORRECTION", "EXPLANATION", "OTHER") {
		return invalid()
	}
	return nil
}
func (i StatementInput) Validate() error {
	if !version(i.ExpectedVersion) || !reason(i.Reason) || !text(i.Statement, 1, 4000) || i.Consent != StatementConsent {
		return invalid()
	}
	return nil
}
func (i DecisionInput) Validate() error {
	if !version(i.ExpectedVersion) || !one(i.Code, "INSUFFICIENT_EVIDENCE", "METADATA_FINDING", "SELECTIVE_COPY_FINDING", "REFUND_REVIEW_RECOMMENDED", "CORRECTION_REQUESTED", "NO_ADDITIONAL_ACTION") || !one(i.Responsibility, "BUYER", "SELLER", "PLATFORM", "CHANNEL", "UNDETERMINED") || !one(i.Reason, "ORIGINAL_FACTS_REVIEWED", "LIMITED_COPY_REVIEWED", "FACTS_INSUFFICIENT", "INDEPENDENT_FINANCE_REQUIRED") || !text(i.Statement, 1, 2000) || !references(i.Evidence) || i.AppealResolution != "" && !one(i.AppealResolution, "UPHELD", "CHANGED") || i.Code == "INSUFFICIENT_EVIDENCE" && i.Responsibility != "UNDETERMINED" {
		return invalid()
	}
	return nil
}
func (i AppealInput) Validate() error {
	if !version(i.ExpectedVersion) || !ids.Valid(i.Decision) || !one(i.Reason, "FACTS_INCOMPLETE", "DECISION_DISAGREEMENT", "PRIVACY_CONCERN") || !text(i.Statement, 1, 4000) || i.Consent != StatementConsent {
		return invalid()
	}
	return nil
}
func (i CopyInput) Validate() error {
	if !version(i.ExpectedVersion) || !ids.Valid(i.Reviewer) || !text(i.Label, 1, 64) || i.Consent != CopyConsent || i.TTLSeconds < 1 || i.TTLSeconds > 86400 {
		return invalid()
	}
	switch i.Kind {
	case "TEXT_FIELD":
		if !text(i.Text, 1, 4096) || i.PNG != "" {
			return invalid()
		}
	case "PNG_SCREENSHOT":
		if i.Text != "" || len(i.PNG) < 12 || len(i.PNG) > 349528 {
			return invalid()
		}
	default:
		return invalid()
	}
	return nil
}
func snapshotBytes(v any) []byte { b, _ := json.Marshal(v); return b }
