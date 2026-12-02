package devicecontrol

import (
	"context"
	"encoding/json"
	"p11.local/compute/client/protocol/rentalready"
	"p11.local/compute/shared/ids"
)

func (c *Client) RentalReadiness(ctx context.Context, session, id string) (rentalready.View, error) {
	var v rentalready.View
	if !ids.Valid(session) || !ids.Valid(id) {
		return v, rentalready.ErrObservation
	}
	p, e := c.Prepare("GET", "/v1/p11/runner/rental-sessions/"+session+"/readiness/observations/"+id, nil, "", "")
	if e != nil {
		return v, e
	}
	r, e := c.SendBounded(ctx, p, 32768)
	if e != nil {
		return v, e
	}
	defer clear(r.Body)
	v, e = rentalready.DecodeView(r.Body)
	if e != nil || r.Status != 200 || v.Session != session || v.ID != id {
		return rentalready.View{}, rentalready.ErrObservation
	}
	return v, nil
}
func (c *Client) PrepareRentalReady(session string, in rentalready.DeviceReadyWrite, key string) (Prepared, error) {
	if !ids.Valid(session) || in.Validate() != nil {
		return Prepared{}, rentalready.ErrObservation
	}
	raw, e := json.Marshal(in)
	if e != nil {
		return Prepared{}, e
	}
	return c.Prepare("POST", "/v1/p11/runner/rental-sessions/"+session+"/device-ready", raw, key, "")
}
