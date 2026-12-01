package blindtransfer

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"strconv"
	"time"
)

func objectLimits(purpose string) cipherwire.Limits {
	l := cipherwire.DefaultLimits(purpose)
	if purpose == "INPUT" {
		l.WireBytes = 3 << 20
		l.Records = 4096
	}
	if purpose == "CONTROL" {
		l.WireBytes = 65536
		l.Records = 4
	}
	return l
}
func (s *Service) insertObjectTx(ctx context.Context, tx pgx.Tx, c callRow, direction, purpose, delivery, revision string, until, now time.Time) (string, error) {
	id := ids.New("cobj")
	template := c.base(id, ids.New("cstr"), direction, purpose, until)
	template.Delivery, template.DeliveryRevision = delivery, revision
	raw, e := canonicaljson.Encode(template, cipherwire.MaximumHeaderBytes)
	if e != nil {
		return "", e
	}
	l := objectLimits(purpose)
	_, e = tx.Exec(ctx, `INSERT INTO p11.blind_objects(id,call_id,direction,purpose,context_raw,context_hash,wire_limit,data_limit,record_limit,expires_at,state,created_at)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'GRANTED',$11)`, id, c.id, direction, purpose, raw, cipherwire.Hash(raw), l.WireBytes, l.DataBytes, int64(l.Records), until, now)
	return id, e
}
func nextChunkTx(ctx context.Context, tx pgx.Tx, id string, total int) (int, error) {
	if total == 0 {
		return 0, nil
	}
	var next int
	e := tx.QueryRow(ctx, `SELECT coalesce(min(n),$2) FROM generate_series(0,$2-1) n WHERE NOT EXISTS(SELECT 1 FROM p11.blind_chunks ch WHERE ch.object_id=$1 AND ch.chunk_index=n)`, id, total).Scan(&next)
	return next, e
}
func (s *Service) objectTx(ctx context.Context, tx pgx.Tx, c callRow, id string, change bool) (blindwire.Object, error) {
	var out blindwire.Object
	var raw, manifest []byte
	var contextHash, direction, purpose string
	var manifestHash *string
	var count *int64
	var until time.Time
	var wire, data, records int64
	q := `SELECT state,context_raw,context_hash,direction,purpose,wire_limit,data_limit,record_limit,expires_at,manifest_raw,manifest_hash,cipher_bytes FROM p11.blind_objects WHERE id=$1 AND call_id=$2`
	if change {
		q += " FOR UPDATE"
	} else {
		q += " FOR SHARE"
	}
	e := tx.QueryRow(ctx, q, id, c.id).Scan(&out.State, &raw, &contextHash, &direction, &purpose, &wire, &data, &records, &until, &manifest, &manifestHash, &count)
	if e == pgx.ErrNoRows {
		return out, fault.New(fault.NotFound, "Original cipher object not found")
	}
	if e != nil {
		return out, e
	}
	if cipherwire.Hash(raw) != contextHash || canonicaljson.DecodeExact(raw, &out.Context, cipherwire.MaximumHeaderBytes) != nil {
		return out, unavailable()
	}
	x := out.Context
	original := c.base(id, x.Stream, direction, purpose, until)
	original.Delivery, original.DeliveryRevision = x.Delivery, x.DeliveryRevision
	if x != original || x.StreamHeader != "" || !ids.Valid(x.Stream) || purpose != "OUTPUT" && (x.Delivery != "" || x.DeliveryRevision != "") {
		return out, unavailable()
	}
	if purpose == "OUTPUT" {
		if !ids.Valid(x.Delivery) {
			return out, unavailable()
		}
		if _, e = cipherwire.Counter(x.DeliveryRevision, false, 31); e != nil {
			return out, e
		}
	}
	l := cipherwire.Limits{DataBytes: data, WireBytes: wire, Records: uint64(records)}
	if l != objectLimits(purpose) || l.Validate(purpose) != nil {
		return out, unavailable()
	}
	out.Profile = blindwire.Profile
	out.Call = c.id
	out.Limits = blindwire.Bounds(l)
	out.PublicModel = c.model
	out.Buyer = c.buyerBundle
	out.Seller = c.sellerBundle
	out.IndependentTrustRequired = true
	total := 0
	if len(manifest) > 0 {
		var m cipherwire.Manifest
		if canonicaljson.DecodeExact(manifest, &m, 8192) != nil || manifestHash == nil || m.Hash() != *manifestHash || count == nil {
			return out, unavailable()
		}
		n, e := cipherwire.Counter(m.CipherBytes, false, 63)
		if e != nil || n != uint64(*count) || *count > wire {
			return out, unavailable()
		}
		out.Manifest = &m
		out.ManifestHash = *manifestHash
		total = blindwire.Chunks(*count)
	}
	next, e := nextChunkTx(ctx, tx, id, total)
	if e != nil {
		return out, e
	}
	out.NextChunk = publicCounter(next)
	out.TotalChunks = publicCounter(total)
	now, e := nowTx(ctx, tx)
	if e != nil {
		return out, e
	}
	if !now.Before(until) && out.State != "REVOKED" {
		out.State = "EXPIRED"
	}
	return out, nil
}
func (s *Service) GetObject(ctx context.Context, p identity.Principal, call, id string) (blindwire.Object, error) {
	var out blindwire.Object
	if e := s.configured(); e != nil {
		return out, e
	}
	if validID(call) != nil || validID(id) != nil {
		return out, invalid()
	}
	e := s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		c, e := s.callTx(ctx, tx, p, call, false)
		if e != nil {
			return e
		}
		out, e = s.objectTx(ctx, tx, c, id, false)
		return e
	})
	return out, e
}

// AuthorizeObject creates at most one original OUTPUT and one CONTROL in each
// direction. An OUTPUT additionally needs the real original private execution
// lease and delivery. A transport preparation alone can never mint one.
func (s *Service) AuthorizeObject(ctx context.Context, p identity.Principal, call string, in blindwire.ObjectRequest, key string) (blindwire.Object, error) {
	var empty blindwire.Object
	if e := s.configured(); e != nil {
		return empty, e
	}
	if validID(call) != nil || !validKey(key) || in.Purpose != "OUTPUT" && in.Purpose != "CONTROL" || in.Purpose == "CONTROL" && in.Delivery != "" || in.Purpose == "OUTPUT" && !ids.Valid(in.Delivery) {
		return empty, invalid()
	}
	raw, e := canonicaljson.Encode(in, 4096)
	if e != nil {
		return empty, invalid()
	}
	r, e := (outbox.Idempotency{DB: s.DB}).DoAuthorized(ctx, outbox.Command{Principal: p.UserID, PrincipalVersion: p.Version, Operation: "authorizeOriginalBlindObject", Resource: call, Key: key, Request: raw}, func(tx pgx.Tx) error { return authorize(ctx, tx, p) }, func(tx pgx.Tx) (outbox.StoredResult, error) {
		c, e := s.callTx(ctx, tx, p, call, false)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		direction := "BUYER_TO_SELLER"
		if p.Kind == identity.Device {
			direction = "SELLER_TO_BUYER"
		}
		if !c.sender(p, direction) {
			return outbox.StoredResult{}, unavailable()
		}
		revision := ""
		if in.Purpose == "OUTPUT" {
			if direction != "SELLER_TO_BUYER" || c.jobState != "RUNNING" && c.jobState != "VALIDATING" && c.jobState != "WAITING_BUYER" || c.attemptState != "RUNNING" && c.attemptState != "DELIVERED" {
				return outbox.StoredResult{}, unavailable()
			}
			// This separately versioned lease remains fail-closed until its private
			// issuer/Host path is implemented; never substitute native plaintext T1.
			e = tx.QueryRow(ctx, `SELECT d.revision::text FROM p11.deliveries d JOIN p11.execution_leases l ON l.attempt_id=d.attempt_id AND l.job_id=d.job_id AND l.fencing_token=d.fencing_token
WHERE d.id=$1 AND d.job_id=$2 AND d.attempt_id=$3 AND d.fencing_token=$4::bigint AND d.state IN ('REGISTERED','VALIDATING','WAITING_BUYER')
AND l.admission_profile='P11_E2E_TEXT_ADMISSION_1' AND l.state IN ('ISSUED','ACKED') AND l.expires_at>clock_timestamp() FOR SHARE OF d,l`, in.Delivery, c.id, c.attempt, c.fence).Scan(&revision)
			if e == pgx.ErrNoRows {
				return outbox.StoredResult{}, unavailable()
			}
			if e != nil {
				return outbox.StoredResult{}, e
			}
		}
		var id string
		e = tx.QueryRow(ctx, `SELECT id FROM p11.blind_objects WHERE call_id=$1 AND direction=$2 AND purpose=$3`, call, direction, in.Purpose).Scan(&id)
		if e == nil {
			existing, e := s.objectTx(ctx, tx, c, id, false)
			if e != nil {
				return outbox.StoredResult{}, e
			}
			if existing.Context.Delivery != in.Delivery || existing.Context.DeliveryRevision != revision {
				return outbox.StoredResult{}, fault.New(fault.Conflict, "Original output is already bound to another delivery")
			}
			return reference(id)
		}
		if e != pgx.ErrNoRows {
			return outbox.StoredResult{}, e
		}
		now, e := nowTx(ctx, tx)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		id, e = s.insertObjectTx(ctx, tx, c, direction, in.Purpose, in.Delivery, revision, earlier(c.deadline, now.Add(10*time.Minute)), now)
		if e != nil {
			return outbox.StoredResult{}, e
		}
		return reference(id)
	})
	if e != nil {
		return empty, e
	}
	out, e := s.GetObject(ctx, p, call, r.Reference)
	out.Replayed = r.Replayed
	return out, e
}

func parseIndex(index string) (int, error) {
	n, e := cipherwire.Counter(index, true, 31)
	if e != nil || n >= uint64(blindwire.MaximumChunks) {
		return 0, invalid()
	}
	return strconv.Atoi(index)
}
