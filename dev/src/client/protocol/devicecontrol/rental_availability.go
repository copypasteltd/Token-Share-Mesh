package devicecontrol

import (
	"bytes"
	"context"
	"encoding/json"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/shared/ids"
)

// PrepareAvailability preserves the exact already signed report bytes. The
// caller must have saved body and original key before any network operation.
func (c *Client) PrepareAvailability(session string, raw []byte, key string) (Prepared, error) {
	r, e := av.Decode(raw)
	canonical, _ := json.Marshal(r)
	if e != nil || !ids.Valid(session) || !ids.Valid(key) || r.Scope.Session != session || !bytes.Equal(canonical, raw) {
		return Prepared{}, av.ErrReport
	}
	return c.Prepare("POST", "/v1/p11/rental-sessions/"+session+"/availability", raw, key, "")
}
func (c *Client) SendAvailability(ctx context.Context, raw []byte, key string) ([]byte, error) {
	r, e := av.Decode(raw)
	if e != nil {
		return nil, e
	}
	p, e := c.PrepareAvailability(r.Scope.Session, raw, key)
	if e != nil {
		return nil, e
	}
	reply, e := c.SendBounded(ctx, p, 4096)
	if e != nil {
		return nil, e
	}
	if reply.Status != 200 {
		clear(reply.Body)
		return nil, av.ErrReport
	}
	if _, e = av.DecodeReceipt(reply.Body, r); e != nil {
		clear(reply.Body)
		return nil, e
	}
	return reply.Body, nil
}
