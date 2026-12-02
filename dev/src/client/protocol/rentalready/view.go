package rentalready

import (
	"encoding/json"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"time"
)

const ViewProfile = "P11_RENTAL_READINESS_OBSERVATION_VIEW_1"

func timestamp(s string) time.Time { t, _ := rentalaccess.ReadyTimestamp(s); return t }
func Kind(c rentalaccess.ReadyChallenge) string {
	if c.Phase == "PREPARING" {
		return "RENTAL_DEVICE_READY"
	}
	if c.Phase == "READY_WAIT_BUYER" {
		return "RENTAL_BUYER_READY"
	}
	return ""
}

type View struct {
	Profile            string    `json:"profile_id"`
	ID                 string    `json:"observation_id"`
	Session            string    `json:"session_id"`
	Actor              string    `json:"actor_id"`
	Kind               string    `json:"evidence_type"`
	Version            int64     `json:"version"`
	State              string    `json:"state"`
	BundleDigest       string    `json:"bundle_digest"`
	Bundle             Bundle    `json:"bundle"`
	Source             Source    `json:"source"`
	ConnectionEvidence string    `json:"connection_evidence_ref"`
	ReadinessEvidence  string    `json:"readiness_evidence_ref"`
	SourceCurrent      bool      `json:"source_current"`
	ValidUntil         time.Time `json:"valid_until"`
	SubmittedBy        string    `json:"submitted_by"`
	ReviewedBy         string    `json:"reviewed_by,omitempty"`
	Updated            time.Time `json:"updated_at"`
	Started            bool      `json:"rental_started"`
	BudgetReleased     bool      `json:"budget_released"`
	Replayed           bool      `json:"-"`
}

func (v View) Validate() error {
	c, b := v.Bundle.Challenge, v.Bundle
	if v.Profile != ViewProfile || v.ID != b.Observation.ID || !ids.Valid(v.ID) || v.Session != c.Scope.Original.Session || v.Actor != c.Scope.Actor || v.Kind != Kind(c) || v.SubmittedBy != v.Source.Observer || b.Verify(v.Source) != nil || !ids.Valid(v.ConnectionEvidence) || !ids.Valid(v.ReadinessEvidence) || v.ConnectionEvidence == v.ReadinessEvidence || v.Started || v.BudgetReleased {
		return ErrObservation
	}
	raw, e := json.Marshal(b)
	if e != nil || Digest(raw) != v.BundleDigest || v.ValidUntil.IsZero() || v.Updated.IsZero() || v.Updated.Before(timestamp(b.Observation.Completed)) || !v.ValidUntil.After(timestamp(b.Observation.Completed)) || v.ValidUntil.After(timestamp(b.Reply.PreparedUntil)) || v.ValidUntil.After(timestamp(v.Source.ValidUntil)) {
		return ErrObservation
	}
	switch v.State {
	case "PENDING":
		if v.Version != 1 || v.ReviewedBy != "" {
			return ErrObservation
		}
	case "APPROVED", "REJECTED":
		if v.Version != 2 || !ids.Valid(v.ReviewedBy) {
			return ErrObservation
		}
	case "REVOKED":
		if v.Version != 3 || !ids.Valid(v.ReviewedBy) {
			return ErrObservation
		}
	default:
		return ErrObservation
	}
	o := c.Scope.Original
	if v.ReviewedBy != "" && (v.ReviewedBy == v.Source.Observer || v.ReviewedBy == v.Source.Provisioner || v.ReviewedBy == o.Buyer || v.ReviewedBy == o.Seller) {
		return ErrObservation
	}
	return nil
}

func DecodeView(raw []byte) (View, error) {
	var v View
	if strictjson.Decode(raw, &v, 32768) != nil || v.Validate() != nil {
		return v, ErrObservation
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || string(fields["rental_started"]) != "false" || string(fields["budget_released"]) != "false" || (string(fields["source_current"]) != "false" && string(fields["source_current"]) != "true") {
		return View{}, ErrObservation
	}
	return v, nil
}
