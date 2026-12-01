package devicecontrol

import (
	"errors"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

func (c *Client) PrepareBlindOutputReservation(call, key string) (Prepared, error) {
	if !ids.Valid(call) {
		return Prepared{}, errors.New("original output call required")
	}
	return c.Prepare("POST", "/v1/p11/blind-calls/"+call+"/delivery", []byte(`{}`), key, "")
}
func (c *Client) PrepareBlindOutputRead(call string) (Prepared, error) {
	if !ids.Valid(call) {
		return Prepared{}, errors.New("original output call required")
	}
	return c.Prepare("GET", "/v1/p11/blind-calls/"+call+"/delivery", nil, "", "")
}

// This parses metadata only. It grants no local trust, output success or use
// of a key from the response. Cryptogateway requires independent local Binding.
func ParseBlindOutput(reply Reply, call string) (blinddelivery.View, error) {
	var v blinddelivery.View
	if reply.Status != 200 && reply.Status != 201 || strictjson.Decode(reply.Body, &v, 65536) != nil || v.Profile != blinddelivery.Profile || v.Call != call || v.Output.Call != call || v.Output.Context.Job != call || v.ID != v.Output.Context.Delivery || v.Output.Context.Purpose != "OUTPUT" || !ids.Valid(v.ID) || !ids.Valid(v.Lease) {
		return v, &TransportError{Unknown: true}
	}
	return v, nil
}
