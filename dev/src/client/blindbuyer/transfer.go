package blindbuyer

import (
	"context"
	"encoding/base64"
	"io"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"strconv"
	"time"
)

func decimalIndex(raw string) (int, bool) {
	n, e := cipherwire.Counter(raw, true, 31)
	return int(n), e == nil && n <= uint64(blindwire.MaximumChunks)
}
func (s *Store) uploadInput(ctx context.Context, c command, remote Remote) error {
	b, e := binding(c.Call.Input, "SIGN_STREAM")
	if e != nil || c.InputCipher == nil {
		return ErrScope
	}
	result := c.InputCipher
	base := "/v1/p11/blind-calls/" + c.Call.ID + "/objects/" + b.Context.Object
	var view blindwire.Object
	if e = request(ctx, remote, "POST", base+"/begin", commandKey(c.ID, "input_begin"), blindwire.Begin{Manifest: result.Manifest}, &view); e != nil {
		return e
	}
	if view.Context != b.Context || view.ManifestHash != result.Manifest.Hash() {
		return ErrScope
	}
	expires, _ := cipherwire.CanonicalTime(b.Context.Deadline)
	d, e := cryptogateway.DescribeStored(s.keys, b, expires, time.Now().UTC())
	if e != nil {
		return e
	}
	if view.State != "READY" {
		scope := b.Local
		scope.Purpose = "CIPHER_CUSTODY"
		scope.PeerBundleHash = b.Peer.BundleHash
		scope.PeerAllowRetired = b.Peer.AllowRetired
		e = s.keys.Use(ctx, scope, time.Now().UTC(), func(active context.Context, _ *endpoint.Material) error {
			return s.cipher.WithOriginal(active, d, result.Handle, time.Now().UTC(), func(active context.Context, source io.Reader) error {
				size, se := cipherwire.Counter(result.Bytes, false, 63)
				next, ok := decimalIndex(view.NextChunk)
				if se != nil || !ok || next > blindwire.Chunks(int64(size)) {
					return ErrScope
				}
				buffer := make([]byte, blindwire.ChunkBytes)
				defer clear(buffer)
				skip := min(int64(size), int64(next*blindwire.ChunkBytes))
				if n, e := io.CopyBuffer(io.Discard, io.LimitReader(source, skip), buffer); e != nil || n != skip {
					return ErrState
				}
				for index := next; index < blindwire.Chunks(int64(size)); index++ {
					n := blindwire.ChunkSize(int64(size), index)
					if _, e := io.ReadFull(source, buffer[:n]); e != nil {
						return ErrState
					}
					part := blindwire.Chunk{Index: strconv.Itoa(index), Digest: cipherwire.Hash(buffer[:n]), Ciphertext: base64.RawURLEncoding.EncodeToString(buffer[:n])}
					var ack blindwire.Object
					if e = request(active, remote, "POST", base+"/chunks/"+part.Index, commandKey(c.ID, "chunk_"+part.Index), part, &ack); e != nil {
						return e
					}
					if ack.Context != b.Context || ack.ManifestHash != result.Manifest.Hash() {
						return ErrScope
					}
				}
				return nil
			})
		})
		if e != nil {
			return e
		}
	}
	if e = request(ctx, remote, "POST", base+"/seal", commandKey(c.ID, "input_seal"), blindwire.Seal{ManifestHash: result.Manifest.Hash()}, &view); e != nil {
		return e
	}
	if view.State != "READY" || view.Context != b.Context || view.ManifestHash != result.Manifest.Hash() {
		return ErrScope
	}
	return nil
}

type chunkReader struct {
	ctx         context.Context
	cancel      context.CancelFunc
	remote      Remote
	object      blindwire.Object
	size        int64
	next, total int
	buffer      []byte
}

func newChunkReader(ctx context.Context, remote Remote, o blindwire.Object) (*chunkReader, error) {
	if ctx == nil || remote == nil || o.State != "READY" || o.Manifest == nil || o.ManifestHash != o.Manifest.Hash() {
		return nil, ErrScope
	}
	n, e := cipherwire.Counter(o.Manifest.CipherBytes, false, 63)
	if e != nil || n > uint64(cipherwire.MaximumObjectBytes) || o.TotalChunks != strconv.Itoa(blindwire.Chunks(int64(n))) {
		return nil, ErrScope
	}
	life, cancel := context.WithCancel(ctx)
	return &chunkReader{ctx: life, cancel: cancel, remote: remote, object: o, size: int64(n), total: blindwire.Chunks(int64(n))}, nil
}
func (r *chunkReader) Close() error { r.cancel(); return nil }
func (r *chunkReader) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	if r.ctx.Err() != nil {
		return 0, ErrClosed
	}
	if len(r.buffer) == 0 {
		if r.next == r.total {
			return 0, io.EOF
		}
		var part blindwire.Chunk
		path := "/v1/p11/blind-calls/" + r.object.Call + "/objects/" + r.object.Context.Object + "/chunks/" + strconv.Itoa(r.next)
		if e := request(r.ctx, r.remote, "GET", path, "", nil, &part); e != nil {
			return 0, e
		}
		raw, index, e := part.Bytes()
		if e != nil || index != r.next || len(raw) != blindwire.ChunkSize(r.size, index) {
			clear(raw)
			return 0, ErrScope
		}
		r.buffer = raw
		r.next++
	}
	n := copy(dst, r.buffer)
	clear(r.buffer[:n])
	r.buffer = r.buffer[n:]
	return n, nil
}
