package blindtransfer

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"math"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"sync"
	"time"
)

type ExecutionConfig struct {
	Transfer  *Service
	SignerID  string
	Signer    ed25519.PrivateKey
	Verifiers map[string]ed25519.PublicKey
}
type Execution struct {
	transfer  *Service
	mu        sync.RWMutex
	signerID  string
	signer    ed25519.PrivateKey
	verifiers map[string]ed25519.PublicKey
	closed    bool
}

func NewExecution(c ExecutionConfig) (*Execution, error) {
	if c.Transfer == nil || c.Transfer.configured() != nil || !ids.Valid(c.SignerID) || len(c.Signer) != ed25519.PrivateKeySize || len(c.Verifiers) < 1 || len(c.Verifiers) > 16 {
		return nil, fault.New(fault.Unavailable, "Explicit independent E2E issuer and current original store required")
	}
	e := &Execution{transfer: c.Transfer, signerID: c.SignerID, signer: append(ed25519.PrivateKey(nil), c.Signer...), verifiers: map[string]ed25519.PublicKey{}}
	for id, k := range c.Verifiers {
		if !ids.Valid(id) || len(k) != ed25519.PublicKeySize {
			e.Close()
			return nil, invalid()
		}
		e.verifiers[id] = append(ed25519.PublicKey(nil), k...)
	}
	if !e.signer.Public().(ed25519.PublicKey).Equal(e.verifiers[e.signerID]) {
		e.Close()
		return nil, invalid()
	}
	return e, nil
}
func (e *Execution) UsesTransfer(s *Service) bool { return e != nil && e.transfer == s && s != nil }
func (e *Execution) Close() {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	clear(e.signer)
	e.signer = nil
	for id, k := range e.verifiers {
		clear(k)
		delete(e.verifiers, id)
	}
}
func (e *Execution) sign(l *executionlease.Lease) error {
	message, err := executionlease.Message(*l)
	if err != nil {
		return invalid()
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.closed || len(e.signer) != ed25519.PrivateKeySize {
		return fault.New(fault.Unavailable, "Original E2E issuer is closed")
	}
	l.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(e.signer, message))
	return nil
}
func (e *Execution) configured() error {
	if e == nil || e.transfer == nil {
		return fault.New(fault.Unavailable, "E2E execution admission is not configured")
	}
	return e.transfer.configured()
}

// Issue atomically reserves the EXISTING physical lock and original prepared
// attempt. It never changes parties, selects another device or creates input.
// The provider must independently authenticate/decrypt/validate all private
// INPUT/END and local kernel policy before using this conditional authority.
func (e *Execution) Issue(ctx context.Context, p identity.Principal, call, key string) (blindexecution.Delivery, error) {
	var empty blindexecution.Delivery
	if err := e.configured(); err != nil {
		return empty, err
	}
	if p.Kind != identity.UserSession {
		return empty, fault.New(fault.Forbidden, "Original buyer session required")
	}
	if validID(call) != nil || !validKey(key) {
		return empty, invalid()
	}
	r, err := (outbox.Idempotency{DB: e.transfer.DB}).DoAuthorized(ctx, outbox.Command{Principal: p.UserID, PrincipalVersion: p.Version, Operation: "issueOriginalBlindExecution", Resource: call, Key: key, Request: []byte(`{"call_id":"` + call + `"}`)}, func(tx pgx.Tx) error { return authorize(ctx, tx, p) }, func(tx pgx.Tx) (outbox.StoredResult, error) {
		c, err := e.transfer.callTx(ctx, tx, p, call, false)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		var existing string
		err = tx.QueryRow(ctx, `SELECT id FROM p11.blind_execution_leases WHERE call_id=$1`, call).Scan(&existing)
		if err == nil {
			return reference(call)
		}
		if err != pgx.ErrNoRows {
			return outbox.StoredResult{}, err
		}
		if c.jobState != "QUEUED" || c.attemptState != "PREPARED" {
			return outbox.StoredResult{}, unavailable()
		}
		var object string
		if err = tx.QueryRow(ctx, `SELECT id FROM p11.blind_objects WHERE call_id=$1 AND purpose='INPUT' AND state='READY'`, call).Scan(&object); err != nil {
			return outbox.StoredResult{}, unavailable()
		}
		input, err := e.transfer.objectTx(ctx, tx, c, object, false)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		if input.State != "READY" || input.Manifest == nil {
			return outbox.StoredResult{}, unavailable()
		}
		var generation, environmentRef, engine, release, model, recipe string
		err = tx.QueryRow(ctx, `SELECT rl.lock_generation::text,cp.kernel_environment_ref,cp.engine_kind,cp.engine_release,cp.model_digest,cp.recipe_digest
FROM p11.resource_locks rl JOIN p11.resources r ON r.id=rl.resource_id JOIN p11.capabilities cp ON cp.resource_id=r.id AND cp.device_id=r.device_id AND cp.seller_id=r.seller_id
JOIN p11.devices d ON d.id=r.device_id AND d.seller_id=r.seller_id WHERE rl.resource_id=$1 AND cp.id=$2 AND r.device_id=$3 AND r.seller_id=$4
AND cp.kernel_environment_digest=$5 AND cp.mode='E2E' AND cp.privacy='PLATFORM_BLIND' AND cp.state='QUALIFIED' AND cp.engine_kind='LLAMA_CPP_NATIVE'
AND d.state='ONLINE' AND d.reported_resource_state='IDLE' AND d.last_seen_at>clock_timestamp()-interval '45 seconds'
AND d.resource_policy->'accepting_new_jobs'='true'::jsonb AND rl.phase='FREE' AND rl.owner_attempt_id IS NULL AND rl.owner_session_id IS NULL
FOR UPDATE OF rl SKIP LOCKED`, c.resource, c.capability, c.device, c.seller, c.environment).Scan(&generation, &environmentRef, &engine, &release, &model, &recipe)
		if err == pgx.ErrNoRows {
			return outbox.StoredResult{}, fault.New(fault.Conflict, "Original physical resource is not explicitly free")
		}
		if err != nil {
			return outbox.StoredResult{}, err
		}
		g, err := cipherwire.Counter(generation, true, 63)
		if err != nil || g >= math.MaxInt64 {
			return outbox.StoredResult{}, unavailable()
		}
		generation = strconv.FormatUint(g+1, 10)
		var raw []byte
		err = tx.QueryRow(ctx, `SELECT contract_snapshot FROM p11.orders WHERE id=$1`, c.order).Scan(&raw)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		var limits struct {
			Spec struct {
				Input  int64 `json:"input_token_limit"`
				Output int   `json:"output_token_limit"`
			} `json:"public_spec"`
		}
		if json.Unmarshal(raw, &limits) != nil {
			return outbox.StoredResult{}, unavailable()
		}
		now, err := nowTx(ctx, tx)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		expiry, err := cipherwire.CanonicalTime(input.Manifest.Expires)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		expires := earlier(earlier(c.deadline, now.Add(executionlease.MaximumTerm)), expiry)
		if !now.Add(time.Second).Before(expires) {
			return outbox.StoredResult{}, unavailable()
		}
		m := blindexecution.Manifest{Profile: blindexecution.ManifestProfile, ID: ids.New("manifest"), Call: call, Order: c.order, Buyer: c.buyer, Seller: c.seller, Device: c.device, Resource: c.resource, Capability: c.capability, Attempt: c.attempt, Fence: c.fence, Generation: generation, Contract: c.contract, EnvironmentRef: environmentRef, Environment: c.environment, Engine: engine, Release: release, ModelDigest: model, RecipeDigest: recipe, Policy: c.policy, Protocol: c.protocol, PublicModel: c.model, InputLimit: limits.Spec.Input, OutputLimit: limits.Spec.Output, Input: input, Created: now.UTC().Format(time.RFC3339Nano), HardDeadline: c.deadline.UTC().Format(time.RFC3339Nano)}
		if m.Validate() != nil {
			return outbox.StoredResult{}, invalid()
		}
		manifest, err := m.Bytes()
		if err != nil {
			return outbox.StoredResult{}, err
		}
		l := executionlease.Lease{ID: ids.New("lease"), Job: call, Attempt: c.attempt, Order: c.order, Seller: c.seller, Device: c.device, Resource: c.resource, Generation: generation, Capability: c.capability, Manifest: m.ID, ManifestHash: m.Digest(), Environment: c.environment, Revision: 1, Issued: m.Created, NotBefore: m.Created, HardDeadline: m.HardDeadline, Fence: c.fence, Expires: expires.UTC().Format(time.RFC3339Nano), ContractHash: c.contract, Envelope: object, Profile: executionlease.Profile}
		if err = e.sign(&l); err != nil {
			return outbox.StoredResult{}, err
		}
		payload, _ := json.Marshal(l)
		_, err = tx.Exec(ctx, `UPDATE p11.attempts SET resource_lock_generation=$2,state='ISSUED',version=version+1 WHERE id=$1 AND state='PREPARED' AND resource_lock_generation IS NULL`, c.attempt, generation)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		_, err = tx.Exec(ctx, `UPDATE p11.resource_locks SET lock_generation=$2,phase='ACTIVE',owner_attempt_id=$3,expires_at=$4,version=version+1,updated_at=clock_timestamp() WHERE resource_id=$1`, c.resource, generation, c.attempt, expires)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO p11.execution_leases(id,attempt_id,job_id,fencing_token,resource_id,resource_lock_generation,issued_at,not_before,hard_deadline,execution_manifest_ref,execution_manifest_hash,state,expires_at,signed_payload,signature_profile_id,signature,blind_admission_id)
VALUES($1,$2,$3,$4::bigint,$5,$6::bigint,$7,$7,$8,$9,$10,'ISSUED',$11,$12,$13,$14,$1)`, l.ID, c.attempt, call, c.fence, c.resource, generation, now, c.deadline, m.ID, m.Digest(), expires, payload, l.Profile, l.Signature)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO p11.blind_execution_leases(id,profile,call_id,issuer_key_id,manifest_raw,manifest_hash,input_object_id,input_manifest_hash,original_payload,created_at)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, l.ID, blindexecution.Profile, call, e.signerID, manifest, m.Digest(), object, input.ManifestHash, payload, now)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		_, err = tx.Exec(ctx, `UPDATE p11.jobs SET state='RUNNING',version=version+1 WHERE id=$1 AND blind_call_id=$1 AND state='QUEUED'`, call)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		safe, _ := canonicaljson.Encode(map[string]string{"call_id": call, "lease_id": l.ID, "attempt_id": c.attempt, "resource_id": c.resource, "resource_lock_generation": generation}, 4096)
		_, err = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state) VALUES($1,'BLIND_EXECUTION',$2,1,'OriginalBlindExecutionIssued','3.0',$3,'PENDING')`, ids.New("evt"), l.ID, safe)
		if err != nil {
			return outbox.StoredResult{}, err
		}
		return reference(call)
	})
	if err != nil {
		return empty, err
	}
	out, err := e.Get(ctx, p, call)
	out.Replayed = r.Replayed
	return out, err
}
