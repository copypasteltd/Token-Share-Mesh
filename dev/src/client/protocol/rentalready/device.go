package rentalready

import (
	"encoding/json"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"strconv"
)

type DeviceReadyWrite struct {
	Expected    int64  `json:"expected_version"`
	Environment string `json:"environment_revision"`
	Generation  string `json:"resource_lock_generation"`
	Connection  string `json:"connection_evidence_ref"`
	Readiness   string `json:"readiness_evidence_ref"`
}

func DeviceReady(v View) (DeviceReadyWrite, error) {
	c := v.Bundle.Challenge
	o := c.Scope.Original
	if v.Validate() != nil || v.Kind != "RENTAL_DEVICE_READY" || v.State != "APPROVED" || !v.SourceCurrent || v.Actor != o.Seller {
		return DeviceReadyWrite{}, ErrObservation
	}
	return DeviceReadyWrite{c.Version, o.Environment, o.Generation, v.ConnectionEvidence, v.ReadinessEvidence}, nil
}
func (in DeviceReadyWrite) Validate() error {
	g, e := strconv.ParseInt(in.Generation, 10, 64)
	if in.Expected < 2 || in.Expected > rentalaccess.CleanupMaximumVersion-2 || !ids.Valid(in.Environment) || !ids.Valid(in.Connection) || !ids.Valid(in.Readiness) || in.Connection == in.Readiness || e != nil || g < 1 || strconv.FormatInt(g, 10) != in.Generation {
		return ErrObservation
	}
	return nil
}
func DecodeDeviceReceipt(raw []byte, v View, in DeviceReadyWrite) (rentalaccess.SessionView, error) {
	var out rentalaccess.SessionView
	if strictjson.Decode(raw, &out, 8192) != nil || in.Validate() != nil || v.Validate() != nil {
		return out, ErrObservation
	}
	expected, e := DeviceReady(v)
	if e != nil || expected != in {
		return out, ErrObservation
	}
	o := v.Bundle.Challenge.Scope.Original
	if out.ID != o.Session || out.Order != o.Order || out.Seller != o.Seller || out.Device != o.Device || out.Environment != o.Environment || out.Version != in.Expected+1 || out.State != "READY_WAIT_BUYER" || out.Cleanup != "NOT_STARTED" || out.Budget <= 0 || out.Started != nil || out.HardDeadline != nil || out.VerifiedMS != nil || out.Charge != nil {
		return out, ErrObservation
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields["confirmed_budget_fen"] == nil {
		return out, ErrObservation
	}
	return out, nil
}
