package cipherwire

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"io"
	"p11.local/compute/shared/canonicaljson"
	"time"
)

type WireReader struct {
	in    io.Reader
	wire  hash.Hash
	bytes int64
	limit int64
}

func (r *WireReader) read(raw []byte) error {
	if int64(len(raw)) > r.limit-r.bytes {
		return ErrLimit
	}
	n, e := io.ReadFull(r.in, raw)
	if n > 0 {
		_, _ = r.wire.Write(raw[:n])
		r.bytes += int64(n)
	}
	if e != nil {
		return ErrRecord
	}
	return nil
}
func (r *WireReader) ReadHeader(expected Expected, now time.Time) (Header, []byte, error) {
	var prefix [4]byte
	if e := r.read(prefix[:]); e != nil {
		return Header{}, nil, e
	}
	n := binary.BigEndian.Uint32(prefix[:])
	if n < 2 || n > MaximumHeaderBytes || int64(n) > r.limit-r.bytes {
		return Header{}, nil, ErrLimit
	}
	raw := make([]byte, int(n))
	if e := r.read(raw); e != nil {
		return Header{}, nil, e
	}
	h, e := ParseHeader(raw, expected, now)
	if e != nil {
		return Header{}, nil, e
	}
	unsigned, e := canonicaljson.Encode(h.Unsigned(), MaximumHeaderBytes)
	if e != nil {
		return Header{}, nil, ErrEnvelope
	}
	hashHex := canonicaljson.Digest(domain+"HEADER_HASH\x00", unsigned)
	digest, _ := hex.DecodeString(hashHex)
	return h, digest, nil
}
func (r *WireReader) ReadFrame(sequence uint64) ([]byte, uint32, error) {
	var prefix [4]byte
	if e := r.read(prefix[:]); e != nil {
		return nil, 0, e
	}
	n := binary.BigEndian.Uint32(prefix[:])
	if n < MinimumRecordBody || n > MaximumRecordBody || int64(n) > r.limit-r.bytes {
		return nil, 0, ErrLimit
	}
	raw := make([]byte, int(n))
	if e := r.read(raw); e != nil {
		return nil, 0, e
	}
	if binary.BigEndian.Uint64(raw[:8]) != sequence {
		return nil, 0, ErrRecord
	}
	return raw, n, nil
}
func (r *WireReader) RequireEOF() error {
	var one [1]byte
	n, e := io.ReadFull(r.in, one[:])
	if n != 0 || e != io.EOF {
		return ErrRecord
	}
	return nil
}

func NewWireReader(in io.Reader, limit int64) *WireReader {
	return &WireReader{in: in, wire: sha256.New(), limit: limit}
}
func (r *WireReader) Bytes() int64       { return r.bytes }
func (r *WireReader) CipherHash() string { return hex.EncodeToString(r.wire.Sum(nil)) }
