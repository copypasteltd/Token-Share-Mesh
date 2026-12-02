package devicecontrol

import (
	"context"
	"encoding/json"

	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

// PrepareRentalCleanup preserves the business signature and idempotency key.
// Each SendBounded signs a fresh transport nonce over the exact original body.
func (c *Client) PrepareRentalCleanup(scope rentalaccess.CleanupScope, in rentalaccess.CleanupWrite, key string) (Prepared, error) {
	if c == nil || scope.Device != c.id || in.Validate() != nil {
		return Prepared{}, rentalaccess.ErrAccess
	}
	c.mu.RLock()
	signed, e := rentalaccess.SignCleanup(c.key, scope, in)
	c.mu.RUnlock()
	if e != nil {
		return Prepared{}, e
	}
	if signed.Signature != in.Signature {
		return Prepared{}, rentalaccess.ErrAccess
	}
	raw, e := json.Marshal(in)
	if e != nil {
		return Prepared{}, e
	}
	return c.Prepare("POST", "/v1/p11/rental-sessions/"+scope.Session+"/cleanup", raw, key, "")
}
func (c *Client) RentalCleanupContext(ctx context.Context, original rentalaccess.CleanupScope) (rentalaccess.CleanupContext, error) {
	var result rentalaccess.CleanupContext
	if c == nil || original.Device != c.id || !ids.Valid(original.Session) {
		return result, rentalaccess.ErrAccess
	}
	request, e := c.Prepare("GET", "/v1/p11/runner/rental-sessions/"+original.Session+"/cleanup-context", nil, "", "")
	if e != nil {
		return result, e
	}
	reply, e := c.SendBounded(ctx, request, 8192)
	if e != nil {
		return result, e
	}
	defer clear(reply.Body)
	if reply.Status != 200 || strictjson.Decode(reply.Body, &result, 8192) != nil || result.Bind(original) != nil {
		return rentalaccess.CleanupContext{}, rentalaccess.ErrAccess
	}
	return result, nil
}

// SignRentalCleanup signs only an already-cleaned original fact. The caller
// persists the exact business body before any network write.
func (c *Client) SignRentalCleanup(scope rentalaccess.CleanupScope, in rentalaccess.CleanupWrite) (rentalaccess.CleanupWrite, error) {
	if c == nil || scope.Device != c.id {
		return rentalaccess.CleanupWrite{}, rentalaccess.ErrAccess
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return rentalaccess.SignCleanup(c.key, scope, in)
}
