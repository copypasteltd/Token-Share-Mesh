package devicecontrol

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/shared/strictjson"
	"time"
)

func (c *Client) PrepareBlindClaim(in LeaseClaim) (Prepared, error) {
	if in.Device != c.id || in.Validate(in.ClaimKey) != nil {
		return Prepared{}, errors.New("original E2E device claim required")
	}
	body, _ := json.Marshal(in)
	return c.Prepare("POST", "/v1/p11/runner/blind-leases/claim", body, in.ClaimKey, "")
}
func (c *Client) PrepareBlindReport(in blindexecution.Report, key string) (Prepared, error) {
	if in.Validate() != nil {
		return Prepared{}, errors.New("original E2E report required")
	}
	body, _ := json.Marshal(in)
	return c.Prepare("POST", "/v1/p11/runner/blind-leases/"+in.Lease+"/reports", body, key, "")
}
func AcceptBlindDelivery(reply Reply, pin ed25519.PublicKey, approval blindexecution.Approval, now time.Time) (blindexecution.Accepted, error) {
	var in blindexecution.Delivery
	if reply.Status != 200 && reply.Status != 201 || len(reply.Body) > 65536 || strictjson.Decode(reply.Body, &in, 65536) != nil || in.Profile != blindexecution.Profile || in.Action != "EXECUTION_REQUIRES_PRIVATE_INPUT_AND_LOCAL_POLICY" || in.Lease == nil || len(in.Manifest) == 0 {
		return blindexecution.Accepted{}, &TransportError{Unknown: true}
	}
	lease, _ := json.Marshal(in.Lease)
	accepted, e := blindexecution.Accept(lease, in.Manifest, pin, approval, now)
	if e != nil || accepted.Manifest().Call != in.Call {
		return blindexecution.Accepted{}, blindexecution.ErrAdmission
	}
	return accepted, nil
}
