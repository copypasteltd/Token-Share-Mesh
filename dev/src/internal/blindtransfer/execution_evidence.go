package blindtransfer

import (
	"context"
	"crypto/ed25519"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/strictjson"
	"time"
)

// Evidence reads the immutable 024 original_payload under the same original
// buyer/device identity. It does not check/create a new funded execution,
// extend time, take a resource lock, mutate a claim, sign or enqueue work.
func (e *Execution) Evidence(ctx context.Context, p identity.Principal, call string) (blindexecution.Evidence, error) {
	var out blindexecution.Evidence
	if er := e.configured(); er != nil {
		return out, er
	}
	if validID(call) != nil {
		return out, invalid()
	}
	err := e.transfer.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		c, er := e.frozenTx(ctx, tx, p, call)
		if er != nil {
			return er
		}
		var raw, manifest []byte
		var lease, issuer, state string
		er = tx.QueryRow(ctx, `SELECT b.id,b.original_payload,b.manifest_raw,b.issuer_key_id,l.state
FROM p11.blind_execution_leases b JOIN p11.execution_leases l ON l.id=b.id AND l.blind_admission_id=b.id
WHERE b.call_id=$1 AND b.profile='P11_E2E_TEXT_ADMISSION_1' FOR SHARE OF b,l`, call).Scan(&lease, &raw, &manifest, &issuer, &state)
		if er == pgx.ErrNoRows {
			return fault.New(fault.NotFound, "Original E2E execution has not been issued")
		}
		if er != nil {
			return er
		}
		var m blindexecution.Manifest
		var l executionlease.Lease
		if canonicaljson.DecodeExact(manifest, &m, blindexecution.MaximumManifest) != nil || m.Validate() != nil || strictjson.Decode(raw, &l, executionlease.MaximumBody) != nil || l.Revision != 1 || l.ID != lease || m.Call != call || m.Order != c.order || m.Buyer != c.buyer || m.Seller != c.seller || m.Device != c.device || m.Resource != c.resource || m.Capability != c.capability || m.Attempt != c.attempt || m.Contract != c.contract || m.HardDeadline != c.deadline.UTC().Format(time.RFC3339Nano) {
			return unavailable()
		}
		e.mu.RLock()
		pin := append(ed25519.PublicKey(nil), e.verifiers[issuer]...)
		closed := e.closed
		e.mu.RUnlock()
		defer clear(pin)
		issued, ie := cipherwire.CanonicalTime(l.Issued)
		if closed || len(pin) != ed25519.PublicKeySize || ie != nil || l.Issued != m.Created || l.NotBefore != l.Issued || l.Envelope != m.Input.Context.Object || len(l.InputAssets) != 0 {
			return unavailable()
		}
		if _, er = executionlease.Verify(raw, pin, m.ApprovedPlan(), issued); er != nil {
			return unavailable()
		}
		deny := false
		out = blindexecution.Evidence{Profile: blindexecution.EvidenceProfile, Call: call, LeaseID: lease, State: state, Action: "HISTORICAL_METADATA_ONLY", ExecutionPermitted: &deny, OriginalLease: raw, Manifest: manifest, Issuer: issuer}
		return nil
	})
	return out, err
}
