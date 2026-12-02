package rentalaccess

import (
	"p11.local/compute/shared/money"
	"time"
)

// SessionView contains safe original-session metadata only. Unconfirmed usage
// and charges stay absent; these fields are never device billing authority.
type SessionView struct {
	ID           string     `json:"session_id"`
	Order        string     `json:"order_id"`
	Seller       string     `json:"seller_id"`
	Device       string     `json:"device_id"`
	Version      int64      `json:"version"`
	State        string     `json:"state"`
	Environment  string     `json:"environment_revision"`
	HardDeadline *time.Time `json:"hard_deadline_at,omitempty"`
	Started      *time.Time `json:"started_at,omitempty"`
	Budget       money.Fen  `json:"confirmed_budget_fen"`
	VerifiedMS   *int64     `json:"verified_available_ms,omitempty"`
	Charge       *money.Fen `json:"charge_fen,omitempty"`
	Cleanup      string     `json:"cleanup_state"`
	Replayed     bool       `json:"-"`
}
