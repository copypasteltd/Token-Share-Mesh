// Package reputation derives subjective service reputation from original trade
// facts. It cannot approve a device, reveal inference content or move money.
package reputation

import (
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const Policy = "P11_TRADE_REPUTATION_1"
const Consent = "review_public_v1"

type Dimensions struct {
	Reliability   int `json:"reliability"`
	Communication int `json:"communication"`
	Description   int `json:"description_accuracy"`
}
type Write struct {
	ExpectedVersion int64      `json:"expected_order_version"`
	Rating          int        `json:"rating"`
	Comment         string     `json:"comment"`
	Consent         string     `json:"visibility_consent_version"`
	Dimensions      Dimensions `json:"dimensions"`
	Related         *bool      `json:"relationship_declared"`
}
type Review struct {
	ID           string     `json:"review_id"`
	Order        string     `json:"order_id"`
	Author       string     `json:"author_id"`
	Subject      string     `json:"subject_id"`
	AuthorRole   string     `json:"author_role"`
	Version      int64      `json:"version"`
	Rating       int        `json:"rating"`
	Comment      string     `json:"comment"`
	Dimensions   Dimensions `json:"dimensions"`
	State        string     `json:"state"`
	Class        string     `json:"sample_class"`
	Environment  string     `json:"transaction_environment"`
	Financial    string     `json:"financial_state"`
	Disputed     bool       `json:"dispute_open"`
	Signals      []string   `json:"signals"`
	Policy       string     `json:"policy_id"`
	Created      time.Time  `json:"created_at"`
	LastDecision *Decision  `json:"last_decision,omitempty"`
	OpenAppeals  []Appeal   `json:"open_appeals"`
	Replayed     bool       `json:"-"`
}
type PublicReview struct {
	ID          string     `json:"review_id"`
	Rating      int        `json:"rating"`
	Comment     string     `json:"comment"`
	Dimensions  Dimensions `json:"dimensions"`
	Class       string     `json:"sample_class"`
	Environment string     `json:"transaction_environment"`
	Financial   string     `json:"financial_state"`
	Disputed    bool       `json:"dispute_open"`
	Signals     []string   `json:"signals"`
	Created     time.Time  `json:"created_at"`
}
type OrderReviews struct {
	Order        string   `json:"order_id"`
	OrderVersion int64    `json:"order_version"`
	Eligible     bool     `json:"can_review"`
	Reasons      []string `json:"reason_codes"`
	Policy       string   `json:"policy_id"`
	Consent      string   `json:"visibility_consent_version"`
	Items        []Review `json:"items"`
}
type PublicPage struct {
	Seller          string           `json:"seller_id"`
	Policy          string           `json:"policy_id"`
	WindowDays      int              `json:"window_days"`
	ScoreHundredths int              `json:"score_hundredths"`
	ScoredBuyers    int64            `json:"scored_buyers"`
	SampleCounts    map[string]int64 `json:"sample_counts"`
	FinancialCounts map[string]int64 `json:"financial_counts"`
	WithheldCounts  map[string]int64 `json:"withheld_counts"`
	DisputedSamples int64            `json:"disputed_samples"`
	Dimensions      Dimensions       `json:"dimension_hundredths"`
	EvidenceMeaning string           `json:"evidence_meaning"`
	Items           []PublicReview   `json:"items"`
	Next            *string          `json:"next_cursor"`
}
type AppealInput struct {
	ExpectedVersion int64  `json:"expected_review_version"`
	Reason          string `json:"reason_code"`
	Statement       string `json:"statement"`
}
type Appeal struct {
	ID        string    `json:"appeal_id"`
	Review    string    `json:"review_id"`
	Version   int64     `json:"decision_version"`
	Author    string    `json:"author_id"`
	Reason    string    `json:"reason_code"`
	Statement string    `json:"statement"`
	Created   time.Time `json:"created_at"`
}
type DecisionInput struct {
	ExpectedVersion int64  `json:"expected_review_version"`
	Action          string `json:"action"`
	Reason          string `json:"reason_code"`
	Statement       string `json:"statement"`
	Appeal          string `json:"appeal_id,omitempty"`
	AppealOutcome   string `json:"appeal_outcome,omitempty"`
	Evidence        string `json:"decision_evidence_ref,omitempty"`
}
type Decision struct {
	ID        string    `json:"decision_id"`
	Version   int64     `json:"version"`
	Actor     string    `json:"actor_id"`
	Action    string    `json:"action"`
	Reason    string    `json:"reason_code"`
	Statement string    `json:"statement"`
	From      string    `json:"from_state"`
	To        string    `json:"to_state"`
	Created   time.Time `json:"created_at"`
}
type QueuePage struct {
	Items []Review `json:"items"`
	Next  *string  `json:"next_cursor"`
}
type HistoryEntry struct {
	ID        string    `json:"event_id"`
	Kind      string    `json:"kind"`
	Version   int64     `json:"version"`
	Action    string    `json:"action"`
	Reason    string    `json:"reason_code"`
	Statement string    `json:"statement"`
	Appeal    string    `json:"appeal_id,omitempty"`
	Created   time.Time `json:"created_at"`
}
type HistoryPage struct {
	Review string         `json:"review_id"`
	Items  []HistoryEntry `json:"items"`
	Next   *string        `json:"next_cursor"`
}

func invalid() error { return fault.New(fault.Invalid, "Invalid original review request") }
func conflict() error {
	return fault.New(fault.Conflict, "Original review state changed; retain the original operation")
}
func missing() error { return fault.New(fault.NotFound, "Original review not found") }
func text(v string, minimum, maximum int) bool {
	if !utf8.ValidString(v) || utf8.RuneCountInString(v) < minimum || utf8.RuneCountInString(v) > maximum || strings.TrimSpace(v) != v {
		return false
	}
	for _, r := range v {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return false
		}
	}
	return true
}
func version(v int64) bool { return v >= 1 && v < 2147483646 }
func (w Write) Validate() error {
	if !version(w.ExpectedVersion) || w.Rating < 1 || w.Rating > 5 || !text(w.Comment, 0, 2000) || w.Consent != Consent || w.Related == nil {
		return invalid()
	}
	for _, n := range []int{w.Dimensions.Reliability, w.Dimensions.Communication, w.Dimensions.Description} {
		if n < 1 || n > 5 {
			return invalid()
		}
	}
	return nil
}
func (a AppealInput) Validate() error {
	if !version(a.ExpectedVersion) || !text(a.Statement, 1, 1000) {
		return invalid()
	}
	switch a.Reason {
	case "PRIVACY_CONCERN", "UNRELATED_CONTENT", "ASSOCIATION_DISAGREEMENT", "MODERATION_DISAGREEMENT":
		return nil
	}
	return invalid()
}
func (d DecisionInput) target() (string, error) {
	if !version(d.ExpectedVersion) || !text(d.Statement, 1, 500) || d.Appeal != "" && !ids.Valid(d.Appeal) {
		return "", invalid()
	}
	if d.Appeal == "" && d.AppealOutcome != "" || d.Appeal != "" && d.AppealOutcome != "UPHELD" && d.AppealOutcome != "OVERTURNED" {
		return "", invalid()
	}
	if d.Reason == "PROVEN_MANIPULATION" && !ids.Valid(d.Evidence) || d.Reason != "PROVEN_MANIPULATION" && d.Evidence != "" {
		return "", invalid()
	}
	switch d.Action {
	case "CONFIRM":
		if d.Appeal != "" && d.AppealOutcome == "UPHELD" && d.Reason == "ORIGINAL_DECISION_CONFIRMED" {
			return "UNCHANGED", nil
		}
	case "HOLD":
		if d.Reason == "CONTENT_REVIEW" || d.Reason == "ASSOCIATION_REVIEW" {
			return "HELD", nil
		}
	case "REMOVE":
		if d.Reason == "PERSONAL_DATA" || d.Reason == "THREATS_OR_SPAM" || d.Reason == "UNRELATED_CONTENT" || d.Reason == "PROVEN_MANIPULATION" {
			return "REMOVED", nil
		}
	case "RESTORE":
		if d.Reason == "REVIEW_CLEARED" || d.Reason == "APPEAL_UPHELD" {
			return "VISIBLE", nil
		}
	}
	return "", invalid()
}
func (d DecisionInput) Validate() error { _, e := d.target(); return e }
func page(after string, limit int) bool {
	return (after == "" || ids.Valid(after)) && limit >= 1 && limit <= 50
}
