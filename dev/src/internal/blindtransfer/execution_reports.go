package blindtransfer

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"time"
)

// Report persists the original signed-device progress command once. Only a
// live original lease/owner/current authorization can extend its next revision.
// Stop/cleanup never requires current funding or an unrevoked content key.
func (e *Execution) Report(ctx context.Context, p identity.Principal, in blindexecution.Report, key string) (blindexecution.Ack, error) {
	var out blindexecution.Ack
	if err := e.configured(); err != nil {
		return out, err
	}
	if p.Kind != identity.Device || in.Validate() != nil || !validKey(key) {
		return out, invalid()
	}
	raw, err := canonicaljson.Encode(in, 4096)
	if err != nil {
		return out, invalid()
	}
	hash := cipherwire.Hash(raw)
	err = e.transfer.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		var call string
		if err := tx.QueryRow(ctx, `SELECT call_id FROM p11.blind_execution_leases WHERE id=$1`, in.Lease).Scan(&call); err != nil {
			return unavailable()
		}
		c, err := e.frozenTx(ctx, tx, p, call)
		if err != nil {
			return err
		}
		_, current, err := e.currentTx(ctx, tx, p, call)
		if err != nil {
			return err
		}
		r, err := e.readTx(ctx, tx, c, true)
		if err != nil {
			return err
		}
		if r.claimDevice == nil || *r.claimDevice != p.DeviceID || r.claimKey == nil {
			return fault.New(fault.Forbidden, "Original device claim is required before E2E progress")
		}
		if r.local != "" && r.local != in.LocalGeneration {
			return fault.New(fault.Conflict, "Original local execution generation differs")
		}
		var priorHash string
		var prior []byte
		err = tx.QueryRow(ctx, `SELECT request_hash,safe_response FROM p11.blind_execution_reports WHERE lease_id=$1 AND sequence=$2::bigint`, in.Lease, in.Sequence).Scan(&priorHash, &prior)
		if err == nil {
			if priorHash != hash || canonicaljson.DecodeExact(prior, &out, 16384) != nil {
				return fault.New(fault.Conflict, "Original E2E progress sequence differs")
			}
			out.Replayed = true
			if out.Action == "CONTINUE" {
				live, err := liveTx(ctx, tx, r)
				if err != nil {
					return err
				}
				if !current || !live || out.Lease == nil || out.Lease.Revision != r.lease.Revision {
					out.Action = "STOP"
					out.Lease = nil
				}
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if r.state == "CLOSED" {
			return fault.New(fault.Conflict, "Original E2E execution is already cleaned")
		}
		seq, _ := cipherwire.Counter(in.Sequence, false, 63)
		if seq > 16384 || in.Phase != "CLEANED" && seq >= 16384 || seq != uint64(r.sequence)+1 || in.Revision > r.lease.Revision || in.Phase != "CLEANED" && in.Revision != r.lease.Revision {
			return fault.New(fault.Conflict, "Exact original next E2E progress revision required")
		}
		if r.local == "" {
			_, err = tx.Exec(ctx, `UPDATE p11.blind_execution_leases SET local_generation=$2::numeric WHERE id=$1 AND local_generation IS NULL`, in.Lease, in.LocalGeneration)
			if err != nil {
				return err
			}
		}
		out = blindexecution.Ack{Profile: blindexecution.Profile, LeaseID: in.Lease, Sequence: in.Sequence, Action: "STOP"}
		report := ids.New("breport")
		if in.Phase == "CLEANED" {
			if in.Cleanup.ManifestHash != r.manifest.Digest() {
				return invalid()
			}
			if err = e.cleanupTx(ctx, tx, c, r); err != nil {
				return err
			}
			out.Action = "CLEANED"
		} else {
			live, err := liveTx(ctx, tx, r)
			if err != nil {
				return err
			}
			if current && live && seq < 16383 && r.issuer == e.signerID && r.lease.Revision < 2147483647 {
				next := r.lease
				now, err := nowTx(ctx, tx)
				if err != nil {
					return err
				}
				hard, _ := cipherwire.CanonicalTime(next.HardDeadline)
				until := earlier(hard, now.Add(executionlease.MaximumTerm))
				old, _ := cipherwire.CanonicalTime(next.Expires)
				if until.After(old) && now.Before(old) {
					next.Revision++
					next.Issued = now.UTC().Format(time.RFC3339Nano)
					next.Expires = until.UTC().Format(time.RFC3339Nano)
					if err = e.sign(&next); err != nil {
						return err
					}
					previous, _ := json.Marshal(r.lease)
					payload, _ := json.Marshal(next)
					_, err = tx.Exec(ctx, `INSERT INTO p11.blind_lease_revisions(lease_id,revision,report_id,previous_payload,signed_payload,issued_at,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, in.Lease, next.Revision, report, previous, payload, now, until)
					if err != nil {
						return err
					}
					_, err = tx.Exec(ctx, `UPDATE p11.execution_leases SET state='ACKED',lease_revision=$2,issued_at=$3,expires_at=$4,signed_payload=$5,signature=$6 WHERE id=$1`, in.Lease, next.Revision, now, until, payload, next.Signature)
					if err != nil {
						return err
					}
					_, err = tx.Exec(ctx, `UPDATE p11.resource_locks SET expires_at=$2,version=version+1,updated_at=clock_timestamp() WHERE resource_id=$1 AND owner_attempt_id=$3 AND owner_session_id IS NULL AND lock_generation=$4::bigint AND phase='ACTIVE'`, r.lease.Resource, until, r.lease.Attempt, r.lease.Generation)
					if err != nil {
						return err
					}
					phase := "ACKED"
					if in.Phase == "RUNNING" {
						phase = "RUNNING"
					}
					_, err = tx.Exec(ctx, `UPDATE p11.attempts SET state=CASE WHEN state='RUNNING' OR $2='RUNNING' THEN 'RUNNING' ELSE 'ACKED' END,version=version+1 WHERE id=$1 AND state IN ('ISSUED','ACKED','RUNNING')`, r.lease.Attempt, phase)
					if err != nil {
						return err
					}
					out.Action = "CONTINUE"
					out.Lease = &next
				} else if until.Equal(old) && now.Before(old) {
					_, err = tx.Exec(ctx, `UPDATE p11.execution_leases SET state='ACKED' WHERE id=$1`, r.lease.ID)
					if err != nil {
						return err
					}
					_, err = tx.Exec(ctx, `UPDATE p11.attempts SET state=CASE WHEN state='RUNNING' OR $2='RUNNING' THEN 'RUNNING' ELSE 'ACKED' END,version=version+1 WHERE id=$1 AND state IN ('ISSUED','ACKED','RUNNING')`, r.lease.Attempt, in.Phase)
					if err != nil {
						return err
					}
					out.Action = "CONTINUE"
					same := r.lease
					out.Lease = &same
				}
			}
			if out.Action != "CONTINUE" {
				if err = e.stopTx(ctx, tx, r); err != nil {
					return err
				}
			}
		}
		response, err := canonicaljson.Encode(out, 16384)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO p11.blind_execution_reports(id,lease_id,sequence,request_hash,request_raw,safe_response,recorded_at) VALUES($1,$2,$3::bigint,$4,$5,$6,clock_timestamp())`, report, in.Lease, in.Sequence, hash, raw, response)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE p11.execution_leases SET last_progress_sequence=$2::bigint WHERE id=$1`, in.Lease, in.Sequence)
		return err
	})
	return out, err
}
func (e *Execution) stopTx(ctx context.Context, tx pgx.Tx, r executionRow) error {
	_, err := tx.Exec(ctx, `UPDATE p11.execution_leases SET state='REVOKED' WHERE id=$1 AND state IN ('ISSUED','ACKED')`, r.lease.ID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE p11.resource_locks SET phase='STOPPING',version=version+1,updated_at=clock_timestamp() WHERE resource_id=$1 AND owner_attempt_id=$2 AND owner_session_id IS NULL AND lock_generation=$3::bigint AND phase='ACTIVE'`, r.lease.Resource, r.lease.Attempt, r.lease.Generation)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE p11.attempts SET state='CLEANING',version=version+1 WHERE id=$1 AND state IN ('ISSUED','ACKED','RUNNING')`, r.lease.Attempt)
	return err
}
func (e *Execution) cleanupTx(ctx context.Context, tx pgx.Tx, c callRow, r executionRow) error {
	var phase string
	var owner *string
	var generation string
	err := tx.QueryRow(ctx, `SELECT phase,owner_attempt_id,lock_generation::text FROM p11.resource_locks WHERE resource_id=$1 AND owner_session_id IS NULL FOR UPDATE`, r.lease.Resource).Scan(&phase, &owner, &generation)
	if err != nil {
		return err
	}
	if owner == nil || *owner != r.lease.Attempt || generation != r.lease.Generation || phase == "FREE" {
		return fault.New(fault.Conflict, "Cleanup cannot release a different physical owner")
	}
	_, err = tx.Exec(ctx, `UPDATE p11.execution_leases SET state='CLOSED' WHERE id=$1`, r.lease.ID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE p11.attempts SET state='CLEANED',cleanup_state='ACKED',version=version+1 WHERE id=$1`, r.lease.Attempt)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE p11.resource_locks SET phase='FREE',owner_attempt_id=NULL,expires_at=NULL,version=version+1,updated_at=clock_timestamp() WHERE resource_id=$1`, r.lease.Resource)
	if err != nil {
		return err
	}
	// Cleanup carries no independent usage or business acceptance. An already
	// registered ciphertext delivery remains retrievable under its own deadline;
	// neither state releases the original budget hold.
	_, err = tx.Exec(ctx, `UPDATE p11.jobs SET state='UNVERIFIED',version=version+1 WHERE id=$1 AND state IN ('RUNNING','QUEUED')`, c.id)
	return err
}

// Expire performs only revocation/quarantine metadata. A deadline never proves
// stopped work and never frees the physical lock or releases the buyer budget.
func (e *Execution) Expire(ctx context.Context, limit int) (int, error) {
	if err := e.configured(); err != nil {
		return 0, err
	}
	if limit < 1 || limit > 32 {
		return 0, invalid()
	}
	rows, err := e.transfer.DB.Pool.Query(ctx, `SELECT b.call_id FROM p11.blind_execution_leases b JOIN p11.execution_leases l ON l.id=b.id JOIN p11.blind_calls c ON c.id=b.call_id
WHERE l.state IN ('ISSUED','ACKED') AND (l.expires_at<=clock_timestamp() OR c.state<>'ACTIVE' OR c.deadline<=clock_timestamp()) ORDER BY l.expires_at,l.id LIMIT $1`, limit)
	if err != nil {
		return 0, err
	}
	var calls []string
	for rows.Next() {
		var call string
		if err = rows.Scan(&call); err != nil {
			break
		}
		calls = append(calls, call)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return 0, err
	}
	count := 0
	for _, call := range calls {
		changed := false
		err = e.transfer.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
			var order string
			if err := tx.QueryRow(ctx, `SELECT order_id FROM p11.blind_calls WHERE id=$1`, call).Scan(&order); err != nil {
				return err
			}
			var parent string
			if err := tx.QueryRow(ctx, `SELECT id FROM p11.orders WHERE id=$1 FOR UPDATE`, order).Scan(&parent); err != nil {
				return err
			}
			var id string
			err := tx.QueryRow(ctx, `SELECT l.id FROM p11.execution_leases l JOIN p11.blind_execution_leases b ON b.id=l.id JOIN p11.blind_calls c ON c.id=b.call_id WHERE b.call_id=$1 AND l.state IN ('ISSUED','ACKED') AND (l.expires_at<=clock_timestamp() OR c.state<>'ACTIVE' OR c.deadline<=clock_timestamp()) FOR UPDATE OF l`, call).Scan(&id)
			if err == pgx.ErrNoRows {
				return nil
			}
			if err != nil {
				return err
			}
			var resource, attempt, generation string
			if err = tx.QueryRow(ctx, `SELECT resource_id,attempt_id,resource_lock_generation::text FROM p11.execution_leases WHERE id=$1`, id).Scan(&resource, &attempt, &generation); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE p11.execution_leases SET state='EXPIRED' WHERE id=$1`, id)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE p11.resource_locks SET phase='QUARANTINED',version=version+1,updated_at=clock_timestamp() WHERE resource_id=$1 AND owner_attempt_id=$2 AND owner_session_id IS NULL AND lock_generation=$3::bigint AND phase IN ('ACTIVE','STOPPING','CLEANING')`, resource, attempt, generation)
			changed = err == nil
			return err
		})
		if err != nil {
			return count, err
		}
		if changed {
			count++
		}
	}
	return count, nil
}

func reportSequence(n int64) string { return strconv.FormatInt(n, 10) }
