package rentalmeter

import (
	"encoding/json"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"time"
)

const ViewProfile = "P11_RENTAL_INTERVAL_VERIFICATION_VIEW_1"
const MaximumViewBytes = 49152

// View keeps the independently signed record separate from its current review.
// No state in this object represents buyer acceptance, money or physical reuse.
type View struct {
	Profile        string    `json:"profile_id"`
	ID             string    `json:"verification_id"`
	Session        string    `json:"session_id"`
	Interval       string    `json:"interval_id"`
	Version        int64     `json:"version"`
	State          string    `json:"state"`
	BundleHash     string    `json:"bundle_sha256"`
	Bundle         Bundle    `json:"bundle"`
	Candidate      av.Report `json:"candidate"`
	Source         Source    `json:"source"`
	SourceCurrent  bool      `json:"source_current"`
	SubmittedBy    string    `json:"submitted_by"`
	ReviewedBy     string    `json:"reviewed_by,omitempty"`
	Updated        time.Time `json:"updated_at"`
	BuyerAccepted  bool      `json:"buyer_accepted"`
	BudgetReleased bool      `json:"budget_released"`
	Replayed       bool      `json:"-"`
}

func (v View) Validate() error {
	s := v.Bundle.Statement
	raw, e := json.Marshal(v.Bundle)
	at, te := rentalaccess.ReadyTimestamp(s.Recorded)
	if e != nil || te != nil || v.Profile != ViewProfile || !ids.Valid(v.ID) || v.ID != s.ID || v.Session != s.Scope.Session || v.Interval != s.Interval || v.BundleHash != av.Digest(raw) || v.Bundle.Verify(v.Source, v.Candidate) != nil || v.SubmittedBy != v.Source.Authority || v.Updated.Before(at) || v.BuyerAccepted || v.BudgetReleased {
		return ErrRecord
	}
	if _, e = rentalaccess.ReadyTimestamp(v.Updated.Format(time.RFC3339Nano)); e != nil {
		return e
	}
	switch v.State {
	case "PENDING":
		if v.Version != 1 || v.ReviewedBy != "" {
			return ErrRecord
		}
	case "APPROVED", "REJECTED":
		if v.Version != 2 || v.ReviewedBy != v.Source.Reviewer {
			return ErrRecord
		}
	case "REVOKED":
		if v.Version != 3 || v.ReviewedBy != v.Source.Reviewer {
			return ErrRecord
		}
	default:
		return ErrRecord
	}
	return nil
}
func DecodeView(raw []byte) (View, error) {
	var v View
	if strictjson.Decode(raw, &v, MaximumViewBytes) != nil || v.Validate() != nil {
		return v, ErrRecord
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || string(fields["buyer_accepted"]) != "false" || string(fields["budget_released"]) != "false" || (string(fields["source_current"]) != "true" && string(fields["source_current"]) != "false") {
		return View{}, ErrRecord
	}
	return v, nil
}
