package blindtransfer

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/strictjson"
	"strings"
	"time"
)

type executionRow struct {
	lease                            executionlease.Lease
	manifest                         blindexecution.Manifest
	raw                              []byte
	issuer, state, call, local       string
	claimDevice, claimKey, claimBody *string
	claimVersion                     *int64
	sequence                         int64
}

// frozenTx permits original stop/cleanup after content/funding revocation. It
// does not grant execution or return an active lease. The current caller must
// still own the original account/device identity, independent of content keys.
func (e *Execution) frozenTx(ctx context.Context, tx pgx.Tx, p identity.Principal, call string) (callRow, error) {
	var c callRow
	if err := authorize(ctx, tx, p); err != nil {
		return c, err
	}
	err := tx.QueryRow(ctx, `SELECT id,order_id,buyer_id,seller_id,device_id,device_fingerprint,attempt_id,resource_id,capability_id,contract_hash,state,deadline
FROM p11.blind_calls WHERE id=$1`, call).Scan(&c.id, &c.order, &c.buyer, &c.seller, &c.device, &c.deviceFingerprint, &c.attempt, &c.resource, &c.capability, &c.contract, &c.state, &c.deadline)
	if err == pgx.ErrNoRows {
		return c, fault.New(fault.NotFound, "Original blind execution not found")
	}
	if err != nil {
		return c, err
	}
	if !c.owns(p) {
		return c, fault.New(fault.NotFound, "Original blind execution not found")
	}
	var parent string
	err = tx.QueryRow(ctx, `SELECT id FROM p11.orders WHERE id=$1 FOR UPDATE`, c.order).Scan(&parent)
	return c, err
}
func (e *Execution) readTx(ctx context.Context, tx pgx.Tx, c callRow, change bool) (executionRow, error) {
	var out executionRow
	var payload []byte
	q := `SELECT l.signed_payload,b.manifest_raw,b.issuer_key_id,l.state,b.call_id,coalesce(b.local_generation::text,''),b.claim_device_id,b.claim_key_hash,b.claim_body_hash,b.claim_device_version,l.last_progress_sequence
FROM p11.blind_execution_leases b JOIN p11.execution_leases l ON l.id=b.id AND l.blind_admission_id=b.id
WHERE b.call_id=$1 AND b.profile='P11_E2E_TEXT_ADMISSION_1'`
	if change {
		q += " FOR UPDATE OF b,l"
	} else {
		q += " FOR SHARE OF b,l"
	}
	err := tx.QueryRow(ctx, q, c.id).Scan(&payload, &out.raw, &out.issuer, &out.state, &out.call, &out.local, &out.claimDevice, &out.claimKey, &out.claimBody, &out.claimVersion, &out.sequence)
	if err == pgx.ErrNoRows {
		return out, fault.New(fault.NotFound, "Original E2E execution has not been issued")
	}
	if err != nil {
		return out, err
	}
	m := &out.manifest
	if canonicaljson.DecodeExact(out.raw, m, blindexecution.MaximumManifest) != nil || m.Validate() != nil || m.Call != c.id || m.Order != c.order || m.Seller != c.seller || m.Buyer != c.buyer || m.Attempt != c.attempt || m.Device != c.device || m.Resource != c.resource || m.Capability != c.capability || m.Contract != c.contract || strictjson.Decode(payload, &out.lease, executionlease.MaximumBody) != nil {
		return out, unavailable()
	}
	l := out.lease
	issued, err := time.Parse(time.RFC3339Nano, l.Issued)
	if err != nil {
		return out, unavailable()
	}
	e.mu.RLock()
	key := append(ed25519.PublicKey(nil), e.verifiers[out.issuer]...)
	closed := e.closed
	e.mu.RUnlock()
	if closed || len(key) != ed25519.PublicKeySize {
		return out, fault.New(fault.Unavailable, "Original E2E verifier unavailable")
	}
	if _, err = executionlease.Verify(payload, key, m.ApprovedPlan(), issued); err != nil || l.Envelope != m.Input.Context.Object || len(l.InputAssets) != 0 {
		return out, unavailable()
	}
	return out, nil
}
func authorityClosed(err error) bool {
	var safe *fault.Error
	return errors.As(err, &safe) && (safe.Code == fault.Conflict || safe.Code == fault.NotFound || safe.Code == fault.Forbidden)
}

// A savepoint releases unsuccessful current-authority locks. No external
// effect or SQL mutation is retried. Original stop/cleanup remains possible.
func (e *Execution) currentTx(ctx context.Context, tx pgx.Tx, p identity.Principal, call string) (callRow, bool, error) {
	nested, err := tx.Begin(ctx)
	if err != nil {
		return callRow{}, false, err
	}
	c, err := e.transfer.callTx(ctx, nested, p, call, false)
	if err != nil {
		if rollback := nested.Rollback(ctx); rollback != nil {
			return c, false, rollback
		}
		if authorityClosed(err) {
			return c, false, nil
		}
		return c, false, err
	}
	if err = nested.Commit(ctx); err != nil {
		return c, false, err
	}
	return c, true, nil
}
func liveTx(ctx context.Context, tx pgx.Tx, r executionRow) (bool, error) {
	var live bool
	err := tx.QueryRow(ctx, `SELECT l.state IN ('ISSUED','ACKED') AND l.expires_at>clock_timestamp() AND l.hard_deadline>clock_timestamp()
AND a.state IN ('ISSUED','ACKED','RUNNING') AND j.state='RUNNING' AND j.current_attempt_id=a.id AND j.fencing_token=a.fencing_token
AND rl.phase='ACTIVE' AND rl.owner_attempt_id=a.id AND rl.owner_session_id IS NULL AND rl.lock_generation=a.resource_lock_generation AND rl.expires_at=l.expires_at
FROM p11.execution_leases l JOIN p11.attempts a ON a.id=l.attempt_id JOIN p11.jobs j ON j.id=a.job_id JOIN p11.resource_locks rl ON rl.resource_id=a.resource_id WHERE l.id=$1`, r.lease.ID).Scan(&live)
	return live, err
}
func delivery(r executionRow, current bool) blindexecution.Delivery {
	out := blindexecution.Delivery{Profile: blindexecution.Profile, Call: r.call, State: r.state, Action: "STOP_REQUIRED"}
	if current {
		l := r.lease
		out.Action = "EXECUTION_REQUIRES_PRIVATE_INPUT_AND_LOCAL_POLICY"
		out.Lease = &l
		out.Manifest = append(json.RawMessage(nil), r.raw...)
		out.Issuer = r.issuer
	}
	return out
}
func (e *Execution) Get(ctx context.Context, p identity.Principal, call string) (blindexecution.Delivery, error) {
	var out blindexecution.Delivery
	if err := e.configured(); err != nil {
		return out, err
	}
	if validID(call) != nil {
		return out, invalid()
	}
	err := e.transfer.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		c, err := e.frozenTx(ctx, tx, p, call)
		if err != nil {
			return err
		}
		_, current, err := e.currentTx(ctx, tx, p, call)
		if err != nil {
			return err
		}
		r, err := e.readTx(ctx, tx, c, false)
		if err != nil {
			return err
		}
		live, err := liveTx(ctx, tx, r)
		if err != nil {
			return err
		}
		out = delivery(r, current && live)
		return nil
	})
	return out, err
}

// Claim commits one permanent original device command. A new nonce may recover
// its same body/key; a new body, device, capability or lease cannot reuse it.
func (e *Execution) Claim(ctx context.Context, p identity.Principal, in devicecontrol.LeaseClaim, key string) (blindexecution.Delivery, error) {
	var out blindexecution.Delivery
	if err := e.configured(); err != nil {
		return out, err
	}
	if p.Kind != identity.Device || p.DeviceID != in.Device || in.Validate(key) != nil {
		return out, invalid()
	}
	if _, compact := devicecontrol.BlindPollSequence(in.Capability, in.ClaimKey); strings.HasPrefix(in.ClaimKey, "bseq_") && !compact {
		return out, invalid()
	}
	raw, _ := json.Marshal(in)
	command, body := outbox.Digest([]byte(in.ClaimKey)), outbox.Digest(raw)
	err := e.transfer.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if err := authorize(ctx, tx, p); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, blindexecution.Profile+":"+p.DeviceID+":"+command); err != nil {
			return err
		}
		// Device-wide admission serializes bounded terminal poll receipts. The
		// original key can never change from NO_OFFER into a later execution.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "P11_BLIND_CLAIM_DEVICE_1:"+p.DeviceID); err != nil {
			return err
		}
		var receiptState, receiptBody string
		receiptErr := tx.QueryRow(ctx, `SELECT state,claim_body_hash FROM p11.blind_claim_receipts WHERE device_id=$1 AND claim_key_hash=$2`, p.DeviceID, command).Scan(&receiptState, &receiptBody)
		known := receiptErr == nil
		if known {
			if receiptBody != body {
				return fault.New(fault.Conflict, "Original claim body cannot change after its permanent outcome")
			}
			if receiptState == "NO_OFFER" {
				out = noBlindOffer(true)
				return nil
			}
		} else {
			if receiptErr != pgx.ErrNoRows {
				return receiptErr
			}
			if sequence, compact := devicecontrol.BlindPollSequence(in.Capability, in.ClaimKey); compact {
				var last int64
				var priorKey, priorBody, priorState string
				var previousLease *string
				err := tx.QueryRow(ctx, `SELECT last_sequence,last_key_hash,last_body_hash,state,lease_id FROM p11.blind_claim_cursors WHERE device_id=$1 AND capability_id=$2 FOR UPDATE`, in.Device, in.Capability).Scan(&last, &priorKey, &priorBody, &priorState, &previousLease)
				if err != nil && err != pgx.ErrNoRows {
					return err
				}
				if int64(sequence) == last {
					if priorKey != command || priorBody != body || priorState != "NO_OFFER" {
						return unavailable()
					}
					out = noBlindOffer(true)
					return nil
				}
				if int64(sequence) != last+1 {
					return fault.New(fault.Conflict, "Original empty-poll cursor does not advance or revive retired keys")
				}
				if previousLease != nil {
					var closed bool
					if err = tx.QueryRow(ctx, `SELECT state='CLOSED' FROM p11.execution_leases WHERE id=$1`, *previousLease).Scan(&closed); err != nil {
						return err
					}
					if !closed {
						return unavailable()
					}
				}
			}
			var ownsCapability bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.capabilities c JOIN p11.resources r ON r.id=c.resource_id WHERE c.id=$1 AND r.device_id=$2)`, in.Capability, in.Device).Scan(&ownsCapability); err != nil {
				return err
			}
			if !ownsCapability {
				return unavailable()
			}
			var count int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM p11.blind_claim_receipts WHERE device_id=$1`, p.DeviceID).Scan(&count); err != nil {
				return err
			}
			if count >= 16384 {
				return fault.New(fault.Conflict, "Original device claim receipt capacity exhausted")
			}
			var version int64
			if err := tx.QueryRow(ctx, `SELECT version FROM p11.devices WHERE id=$1`, p.DeviceID).Scan(&version); err != nil {
				return err
			}
			if version != in.Version {
				if err := saveBlindClaim(ctx, tx, in, command, body, "NO_OFFER", nil); err != nil {
					return err
				}
				out = noBlindOffer(false)
				return nil
			}
		}
		var call string
		err := tx.QueryRow(ctx, `SELECT call_id FROM p11.blind_execution_leases WHERE claim_device_id=$1 AND claim_key_hash=$2`, p.DeviceID, command).Scan(&call)
		if err == pgx.ErrNoRows {
			rows, queryErr := tx.Query(ctx, `SELECT b.call_id FROM p11.blind_execution_leases b JOIN p11.execution_leases l ON l.id=b.id JOIN p11.blind_calls c ON c.id=b.call_id
WHERE c.device_id=$1 AND c.seller_id=$2 AND c.capability_id=$3 AND b.claimed_at IS NULL AND l.state='ISSUED' AND l.expires_at>clock_timestamp() ORDER BY b.id LIMIT 2`, p.DeviceID, p.UserID, in.Capability)
			if queryErr != nil {
				return queryErr
			}
			var calls []string
			for rows.Next() {
				var id string
				if queryErr = rows.Scan(&id); queryErr != nil {
					break
				}
				calls = append(calls, id)
			}
			if queryErr == nil {
				queryErr = rows.Err()
			}
			rows.Close()
			if queryErr != nil {
				return queryErr
			}
			if len(calls) == 0 {
				if known {
					return unavailable()
				}
				if err := saveBlindClaim(ctx, tx, in, command, body, "NO_OFFER", nil); err != nil {
					return err
				}
				out = noBlindOffer(false)
				return nil
			}
			if len(calls) != 1 {
				return fault.New(fault.Conflict, "Ambiguous original E2E capability offer")
			}
			call = calls[0]
		} else if err != nil {
			return err
		}
		c, err := e.transfer.callTx(ctx, tx, p, call, false)
		if err != nil {
			return err
		}
		if c.capability != in.Capability {
			return unavailable()
		}
		r, err := e.readTx(ctx, tx, c, true)
		if err != nil {
			return err
		}
		live, err := liveTx(ctx, tx, r)
		if err != nil {
			return err
		}
		if !live {
			return unavailable()
		}
		replay := r.claimKey != nil
		if replay {
			if r.claimDevice == nil || *r.claimDevice != p.DeviceID || *r.claimKey != command || r.claimBody == nil || *r.claimBody != body || r.claimVersion == nil || *r.claimVersion != in.Version {
				return fault.New(fault.Conflict, "Original E2E claim cannot be rebound")
			}
		} else {
			var version int64
			if err = tx.QueryRow(ctx, `SELECT version FROM p11.devices WHERE id=$1`, p.DeviceID).Scan(&version); err != nil {
				return err
			}
			if version != in.Version {
				return fault.New(fault.Conflict, "Current original device version required before first claim")
			}
			_, err = tx.Exec(ctx, `UPDATE p11.blind_execution_leases SET claim_device_id=$2,claim_key_hash=$3,claim_body_hash=$4,claim_device_version=$5,claimed_at=clock_timestamp() WHERE id=$1 AND claimed_at IS NULL`, r.lease.ID, p.DeviceID, command, body, in.Version)
			if err != nil {
				return err
			}
		}
		out = delivery(r, true)
		if !known {
			if err := saveBlindClaim(ctx, tx, in, command, body, "BOUND", &r.lease.ID); err != nil {
				return err
			}
		}
		out.Replayed = replay
		return nil
	})
	return out, err
}
