package cryptogateway

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"io"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/cipherstream"
	relay "p11.local/compute/gateway/core"
	"sync"
	"time"
)

// BlindInput is a once-consumable in-process capability, not a JSON value or a
// plaintext export. Its original key use stays owned until Close/hard expiry;
// key/peer revocation cancels that lifetime and the native adapter's watcher.
type BlindInput struct {
	mu            sync.Mutex
	accepted      blindexecution.Accepted
	body          []byte
	active        context.Context
	release, done chan struct{}
	once          sync.Once
	used          bool
	err           error
}

func (*BlindInput) Format(s fmt.State, _ rune) { _, _ = io.WriteString(s, "[private E2E input]") }

// OpenBlindInput owns source and closes it on cancellation. source MUST be a
// bounded/context-aware owned reader whose Close unblocks Read. No network,
// local content listener, plaintext file or private digest is created here.
func OpenBlindInput(ctx context.Context, keys *endpoint.Vault, a blindexecution.Accepted, b Binding, source io.ReadCloser, now time.Time) (*BlindInput, error) {
	if ctx == nil || keys == nil || source == nil || !a.ValidAt(now) {
		if source != nil {
			_ = source.Close()
		}
		return nil, endpoint.ErrTrust
	}
	m := a.Manifest()
	o := m.Input
	l, e := o.Limits.Parse("INPUT")
	if e != nil || b.Context != o.Context || b.Limits != l || b.PublicModel != m.PublicModel || b.Local.Purpose != "OPEN_CONTENT" || b.Local.Role != "SELLER" || b.Local.Owner != m.Seller || b.Local.Endpoint != m.Device || b.Local.BundleHash != o.Seller.Hash() || b.Peer.BundleHash != o.Buyer.Hash() {
		_ = source.Close()
		return nil, endpoint.ErrTrust
	}
	hard, e := cipherstream.CanonicalTime(m.HardDeadline)
	if e != nil {
		_ = source.Close()
		return nil, e
	}
	life, cancel := context.WithDeadline(ctx, hard)
	p := &BlindInput{accepted: a, release: make(chan struct{}), done: make(chan struct{})}
	ready := make(chan error, 1)
	go func() {
		defer close(p.done)
		defer cancel()
		defer source.Close()
		stopRead := context.AfterFunc(life, func() { _ = source.Close() })
		defer stopRead()
		peer, err := keys.Peer(b.Peer, now)
		announced := false
		if err == nil {
			local := b.Local
			local.PeerBundleHash = b.Peer.BundleHash
			local.PeerAllowRetired = b.Peer.AllowRetired
			watch := local
			watch.Purpose = "CONTENT_LIFETIME"
			err = keys.Use(life, watch, now, func(watched context.Context, _ *endpoint.Material) error {
				var body []byte
				err := keys.Use(watched, local, now, func(active context.Context, material *endpoint.Material) error {
					var decodeErr error
					body, decodeErr = decodeBlindBody(active, peer, material, b, source, *o.Manifest, m.OutputLimit, now)
					return decodeErr
				})
				if err != nil {
					clear(body)
					return err
				}
				if err = source.Close(); err != nil {
					clear(body)
					return err
				}
				if watched.Err() != nil {
					clear(body)
					return endpoint.ErrClosed
				}
				p.mu.Lock()
				p.body = body
				p.active = watched
				body = nil
				p.mu.Unlock()
				announced = true
				ready <- nil
				select {
				case <-watched.Done():
				case <-p.release:
				}
				p.mu.Lock()
				clear(p.body[:cap(p.body)])
				p.body = nil
				p.mu.Unlock()
				return nil
			})
		}
		p.mu.Lock()
		p.err = err
		p.mu.Unlock()
		if !announced {
			ready <- err
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			cancel()
			return nil, err
		}
		return p, nil
	case <-ctx.Done():
		cancel()
		return nil, endpoint.ErrClosed
	}
}

// Use forwards one authenticated body only to a trusted native adapter. The
// callback's lifetime belongs to the original key use, not a short Submit RPC.
// Once the adapter returns, plaintext is cleared; key-use ownership remains
// until actual stop/cleanup closes this input or its original authority expires.
func (p *BlindInput) Use(ctx context.Context, a blindexecution.Accepted, fn func(context.Context, []byte) error) error {
	if p == nil || ctx == nil || fn == nil || ctx.Err() != nil || !a.ValidAt(time.Now()) {
		return endpoint.ErrTrust
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	l, original := a.Verified().Details(), p.accepted.Verified().Details()
	if p.used || p.active == nil || p.active.Err() != nil || len(p.body) == 0 || l.ID != original.ID || l.ManifestHash != original.ManifestHash || l.Generation != original.Generation || l.Fence != original.Fence || a.Manifest().Digest() != p.accepted.Manifest().Digest() {
		return endpoint.ErrTrust
	}
	p.used = true
	defer func() { clear(p.body[:cap(p.body)]); p.body = nil }()
	return fn(p.active, p.body)
}
func (p *BlindInput) Close(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.once.Do(func() { close(p.release) })
	select {
	case <-p.done:
		return p.err
	case <-ctx.Done():
		return endpoint.ErrClosed
	}
}

// Complete private authentication is a barrier before publishing the input.
// The returned slice has one owner; failures clear the full reserved capacity.
func decodeBlindBody(active context.Context, peer endpoint.Bundle, material *endpoint.Material, b Binding, source io.ReadCloser, manifest cipherstream.Manifest, outputLimit int, now time.Time) (_ []byte, answer error) {
	stop := context.AfterFunc(active, func() { _ = source.Close() })
	defer stop()
	if verifyParties(b.Context, peer, material.Bundle) != nil {
		return nil, endpoint.ErrTrust
	}
	public, e := peer.Identity.Bytes("Ed25519")
	if e != nil {
		return nil, e
	}
	recipient, e := material.Bundle.Content.Bytes("X25519_SEALED_BOX")
	if e != nil {
		return nil, e
	}
	r, e := cipherstream.NewReader(source, cipherstream.Expected{Context: b.Context, SenderPublic: ed25519.PublicKey(public), RecipientPublic: recipient, Limits: b.Limits}, material.ContentSecret, now)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	body := make([]byte, 0, int(b.Limits.DataBytes))
	defer func() {
		if answer != nil {
			clear(body[:cap(body)])
		}
	}()
	for {
		if active.Err() != nil {
			return nil, endpoint.ErrClosed
		}
		record, e := r.Next()
		if e != nil {
			return nil, e
		}
		end := record.Type == cipherstream.EndRecord
		if record.Type == cipherstream.DataRecord {
			if int64(len(record.Payload)) > b.Limits.DataBytes-int64(len(body)) {
				record.Clear()
				return nil, cipherstream.ErrLimit
			}
			body = append(body, record.Payload...)
		}
		success := end && record.End != nil && record.End.Outcome == "SUCCESS"
		record.Clear()
		if !end {
			continue
		}
		if !success {
			return nil, cipherstream.ErrRecord
		}
		if e = r.Finish(manifest, time.Now().UTC()); e != nil {
			return nil, e
		}
		meta, e := relay.Preflight(relay.Profile(b.Context.APIProfile), b.PublicModel, body)
		if e != nil || meta.MaxOutputTokens > outputLimit || active.Err() != nil {
			return nil, cipherstream.ErrRecord
		}
		return body, nil
	}
}
