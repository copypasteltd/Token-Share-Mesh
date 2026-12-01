package blindtransfer

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"github.com/jackc/pgx/v5"
	"io"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"time"
)

// verifyManifestMetadata authenticates the original signed promise before
// reserving storage. Context/header/cipher equality is established only after
// the complete original byte stream arrives and InspectOpaque succeeds.
func verifyManifestMetadata(o blindwire.Object, m cipherwire.Manifest, now time.Time) (int64, error) {
	x, e := expected(o)
	if e != nil {
		return 0, e
	}
	size, e := cipherwire.Counter(m.CipherBytes, false, 63)
	expiry, xe := cipherwire.CanonicalTime(m.Expires)
	deadline, de := cipherwire.CanonicalTime(o.Context.Deadline)
	if e != nil || xe != nil || de != nil || size > uint64(x.Limits.WireBytes) || size < 64 || !now.Before(expiry) || expiry.After(deadline) || m.Profile != "P11_CIPHER_MANIFEST_1" || m.SignatureProfile != cipherwire.SignatureProfile || m.Signer != o.Context.SenderKey || !cipherwire.ValidHash(m.ContextHash) || !cipherwire.ValidHash(m.HeaderHash) || !cipherwire.ValidHash(m.CipherHash) {
		return 0, invalid()
	}
	sig, e := cipherwire.Decode64(m.Signature, ed25519.SignatureSize)
	message, me := cipherwire.SigningBytes("MANIFEST_SIGNATURE", m.Unsigned(), 8192)
	if e != nil || me != nil || !ed25519.Verify(x.SenderPublic, message, sig) {
		return 0, invalid()
	}
	return int64(size), nil
}
func transferable(o blindwire.Object) error {
	if o.State != "GRANTED" && o.State != "UPLOADING" && o.State != "READY" {
		return unavailable()
	}
	return nil
}

func (s *Service) Begin(ctx context.Context, p identity.Principal, call, id string, in blindwire.Begin) (blindwire.Object, error) {
	var out blindwire.Object
	if e := s.configured(); e != nil {
		return out, e
	}
	if validID(call) != nil || validID(id) != nil {
		return out, invalid()
	}
	e := s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		c, e := s.objectCallTx(ctx, tx, p, call, id)
		if e != nil {
			return e
		}
		if e = ownerLock(ctx, tx, c.buyer); e != nil {
			return e
		}
		o, e := s.objectTx(ctx, tx, c, id, true)
		if e != nil {
			return e
		}
		if !c.sender(p, o.Context.Direction) {
			return fault.New(fault.Forbidden, "Only the original sender can upload cipher bytes")
		}
		if e = transferable(o); e != nil {
			return e
		}
		now, e := nowTx(ctx, tx)
		if e != nil {
			return e
		}
		size, e := verifyManifestMetadata(o, in.Manifest, now)
		if e != nil {
			return e
		}
		if o.Manifest != nil {
			if o.ManifestHash != in.Manifest.Hash() {
				return fault.New(fault.Conflict, "Original cipher manifest cannot be replaced or regenerated")
			}
			out = o
			out.Replayed = true
			return nil
		}
		raw, e := in.Manifest.Bytes()
		if e != nil {
			return invalid()
		}
		_, e = tx.Exec(ctx, `UPDATE p11.blind_objects SET state='UPLOADING',manifest_raw=$2,manifest_hash=$3,cipher_hash=$4,cipher_bytes=$5 WHERE id=$1 AND state='GRANTED'`, id, raw, in.Manifest.Hash(), in.Manifest.CipherHash, size)
		if e != nil {
			return e
		}
		out, e = s.objectTx(ctx, tx, c, id, false)
		return e
	})
	return out, e
}
func (s *Service) Put(ctx context.Context, p identity.Principal, call, id string, in blindwire.Chunk) (blindwire.Object, error) {
	var out blindwire.Object
	if e := s.configured(); e != nil {
		return out, e
	}
	if validID(call) != nil || validID(id) != nil {
		return out, invalid()
	}
	raw, index, e := in.Bytes()
	if e != nil {
		return out, invalid()
	}
	e = s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		c, e := s.objectCallTx(ctx, tx, p, call, id)
		if e != nil {
			return e
		}
		o, e := s.objectTx(ctx, tx, c, id, true)
		if e != nil {
			return e
		}
		if !c.sender(p, o.Context.Direction) {
			return fault.New(fault.Forbidden, "Only the original sender can upload cipher bytes")
		}
		if e = transferable(o); e != nil {
			return e
		}
		if o.Manifest == nil {
			return fault.New(fault.Conflict, "Bind the signed original cipher manifest before uploading")
		}
		n, e := cipherwire.Counter(o.Manifest.CipherBytes, false, 63)
		if e != nil || blindwire.ChunkSize(int64(n), index) != len(raw) {
			return invalid()
		}
		var digest string
		var prior []byte
		e = tx.QueryRow(ctx, `SELECT cipher_hash,ciphertext FROM p11.blind_chunks WHERE object_id=$1 AND chunk_index=$2`, id, index).Scan(&digest, &prior)
		if e == nil {
			// Compare actual retained bytes as well as the hash. A known response is
			// replayable; no replacement, new encryption or producer is invoked.
			if digest != in.Digest || string(prior) != string(raw) {
				return fault.New(fault.Conflict, "Original cipher chunk differs")
			}
			out = o
			out.Replayed = true
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		next, e := parseIndex(o.NextChunk)
		if e != nil {
			return e
		}
		if o.State != "UPLOADING" || index >= next+blindwire.ReorderWindow {
			return fault.New(fault.Conflict, "Original upload requires the bounded next chunk window")
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.blind_chunks(object_id,chunk_index,cipher_hash,ciphertext) VALUES($1,$2,$3,$4)`, id, index, in.Digest, raw)
		if e != nil {
			return e
		}
		out, e = s.objectTx(ctx, tx, c, id, false)
		return e
	})
	return out, e
}

// chunkReader retains one bounded ciphertext chunk at a time. pgx Rows is
// completely closed before another query uses this transaction connection.
type chunkReader struct {
	rows    pgx.Rows
	current []byte
	index   int
	err     error
}

func (r *chunkReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.err != nil {
		return 0, r.err
	}
	if len(r.current) == 0 {
		if !r.rows.Next() {
			r.err = r.rows.Err()
			if r.err == nil {
				r.err = io.EOF
			}
			return 0, r.err
		}
		var index int
		var raw []byte
		if e := r.rows.Scan(&index, &raw); e != nil {
			r.err = e
			return 0, e
		}
		if index != r.index || len(raw) < 1 || len(raw) > blindwire.ChunkBytes {
			r.err = cipherwire.ErrRecord
			return 0, r.err
		}
		r.index++
		r.current = raw
	}
	n := copy(p, r.current)
	r.current = r.current[n:]
	return n, nil
}
func (s *Service) Seal(ctx context.Context, p identity.Principal, call, id string, in blindwire.Seal) (blindwire.Object, error) {
	var out blindwire.Object
	if e := s.configured(); e != nil {
		return out, e
	}
	if validID(call) != nil || validID(id) != nil || !cipherwire.ValidHash(in.ManifestHash) {
		return out, invalid()
	}
	e := s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		c, e := s.objectCallTx(ctx, tx, p, call, id)
		if e != nil {
			return e
		}
		o, e := s.objectTx(ctx, tx, c, id, true)
		if e != nil {
			return e
		}
		if !c.sender(p, o.Context.Direction) {
			return fault.New(fault.Forbidden, "Only the original sender can complete cipher upload")
		}
		if e = transferable(o); e != nil {
			return e
		}
		if o.Manifest == nil || o.ManifestHash != in.ManifestHash {
			return invalid()
		}
		if o.State == "READY" {
			out = o
			out.Replayed = true
			return nil
		}
		if o.State != "UPLOADING" || o.NextChunk != o.TotalChunks {
			return fault.New(fault.Conflict, "Complete all original cipher chunks before sealing")
		}
		x, e := expected(o)
		if e != nil {
			return e
		}
		now, e := nowTx(ctx, tx)
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT chunk_index,ciphertext FROM p11.blind_chunks WHERE object_id=$1 ORDER BY chunk_index`, id)
		if e != nil {
			return e
		}
		summary, e := cipherwire.InspectOpaque(&chunkReader{rows: rows}, x, *o.Manifest, now)
		rows.Close()
		if e != nil || summary.ManifestHash != in.ManifestHash {
			return fault.New(fault.Invalid, "Original signed cipher object is incomplete or invalid")
		}
		now, e = nowTx(ctx, tx)
		if e != nil {
			return e
		}
		expiry, e := cipherwire.CanonicalTime(o.Manifest.Expires)
		if e != nil || !now.Before(expiry) {
			return unavailable()
		}
		tag, e := tx.Exec(ctx, `UPDATE p11.blind_objects SET state='READY',ready_at=clock_timestamp() WHERE id=$1 AND state='UPLOADING' AND expires_at>clock_timestamp()`, id)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return unavailable()
		}
		if o.Context.Purpose == "INPUT" {
			// Scheduling metadata only. No existing native plaintext issuer accepts
			// this job; the E2E issuer/Host must first verify its independent private
			// input, resource fence, permissions and original execution qualification.
			_, e = tx.Exec(ctx, `UPDATE p11.jobs SET state='QUEUED',version=version+1 WHERE id=$1 AND blind_call_id=$1 AND state='INPUT_PENDING'`, c.id)
			if e != nil {
				return e
			}
		}
		if o.Context.Purpose == "OUTPUT" {
			if e = s.completeOutputTx(ctx, tx, c, o, summary); e != nil {
				return e
			}
		}
		payload, _ := canonicaljson.Encode(map[string]string{"call_id": c.id, "object_id": id, "manifest_hash": in.ManifestHash}, 4096)
		_, e = tx.Exec(ctx, `INSERT INTO p11.outbox_events(id,aggregate_type,aggregate_id,aggregate_version,event_type,schema_version,safe_payload,state)
VALUES($1,'BLIND_OBJECT',$2,1,'OriginalBlindObjectReady','3.0',$3,'PENDING')`, ids.New("evt"), id, payload)
		if e != nil {
			return e
		}
		out, e = s.objectTx(ctx, tx, c, id, false)
		return e
	})
	return out, e
}
func (s *Service) ReadChunk(ctx context.Context, p identity.Principal, call, id, index string) (blindwire.Chunk, error) {
	var out blindwire.Chunk
	if e := s.configured(); e != nil {
		return out, e
	}
	if validID(call) != nil || validID(id) != nil {
		return out, invalid()
	}
	n, e := parseIndex(index)
	if e != nil {
		return out, e
	}
	e = s.DB.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		c, e := s.objectCallTx(ctx, tx, p, call, id)
		if e != nil {
			return e
		}
		o, e := s.objectTx(ctx, tx, c, id, false)
		if e != nil {
			return e
		}
		if o.State != "READY" || o.Manifest == nil {
			return unavailable()
		}
		expiry, e := cipherwire.CanonicalTime(o.Manifest.Expires)
		now, ne := nowTx(ctx, tx)
		if e != nil || ne != nil || !now.Before(expiry) {
			return unavailable()
		}
		var raw []byte
		out.Index = index
		e = tx.QueryRow(ctx, `SELECT cipher_hash,ciphertext FROM p11.blind_chunks WHERE object_id=$1 AND chunk_index=$2`, id, n).Scan(&out.Digest, &raw)
		if e == pgx.ErrNoRows {
			return fault.New(fault.NotFound, "Original cipher chunk not found")
		}
		if e != nil {
			return e
		}
		size, e := cipherwire.Counter(o.Manifest.CipherBytes, false, 63)
		if e != nil || len(raw) != blindwire.ChunkSize(int64(size), n) || cipherwire.Hash(raw) != out.Digest {
			return unavailable()
		}
		out.Ciphertext = base64.RawURLEncoding.EncodeToString(raw)
		return nil
	})
	return out, e
}
