package blindbuyer

import (
	"context"
	"errors"
	"io"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/textconsume"
	"p11.local/compute/client/protocol/textoutput"
	"p11.local/compute/shared/blinddelivery"
	"sync/atomic"
	"time"
)

func wait(ctx context.Context) error {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ErrPending
	case <-timer.C:
		return nil
	}
}
func (s *Store) receiveAndServe(ctx context.Context, id string, remote Remote, sink textoutput.Sink) error {
	c, e := s.command(id)
	if e != nil {
		return e
	}
	if c.Phase == "WAITING" {
		for {
			var view blinddelivery.View
			e = request(ctx, remote, "GET", "/v1/p11/blind-calls/"+c.Call.ID+"/delivery", "", nil, &view)
			if e == nil {
				candidate := clone(c)
				candidate.Output = &view
				if _, _, e = s.outputBinding(candidate, time.Now().UTC()); e != nil {
					return e
				}
				if view.State != "RESERVED" {
					if view.State != "READY" || view.Output.State != "READY" || view.Receipt != nil {
						return ErrScope
					}
					if e = s.update(id, func(c *command) error { c.Output = &view; c.Phase = "RECEIVING"; return nil }); e != nil {
						return e
					}
					c, e = s.command(id)
					if e != nil {
						return e
					}
					if e = s.importOutput(ctx, c, remote); e != nil {
						return e
					}
					break
				}
			} else if !errors.Is(e, ErrPending) {
				return e
			}
			if e = wait(ctx); e != nil {
				return e
			}
		}
	} else if c.Phase == "RECEIVING" {
		if e = s.importOutput(ctx, c, remote); e != nil {
			return e
		}
	}
	c, e = s.command(id)
	if e != nil {
		return e
	}
	if c.Phase == "READING" {
		return ErrInterrupted
	}
	if c.Phase == "RECEIVING" {
		if c.OutputCipher == nil {
			return ErrInterrupted
		}
		if e = s.update(id, func(c *command) error { c.Phase = "READING"; return nil }); e != nil {
			return e
		}
		consumer, e := textconsume.New(c.Spec, nil)
		if e != nil {
			return e
		}
		defer consumer.Abort()
		var receipt blinddelivery.Receipt
		e = s.withOutput(ctx, c, func(active context.Context, source io.ReadCloser, b cryptogateway.Binding) error {
			var readErr error
			receipt, readErr = cryptogateway.ConsumeBlindOutput(active, s.keys, b, c.Output.Output, c.ReceiptID, source, consumer, time.Now().UTC())
			return readErr
		})
		if e != nil {
			return e
		}
		// This durable exact signed record is the only permission to POST.
		// If it cannot be saved, no network writer gets the signature.
		if e = s.update(id, func(c *command) error {
			if c.Phase != "READING" || c.Receipt != nil {
				return ErrPending
			}
			c.Receipt = &receipt
			c.Phase = "RECEIPT_PENDING"
			return nil
		}); e != nil {
			return e
		}
	}
	c, e = s.command(id)
	if e != nil {
		return e
	}
	if c.Phase == "RECEIPT_PENDING" {
		if e = s.postReceipt(ctx, c, remote); e != nil {
			return e
		}
	}
	c, e = s.command(id)
	if e != nil {
		return e
	}
	if c.Phase != "RECEIPT_RECORDED" || c.Receipt == nil || c.Receipt.Outcome != "READ_COMPLETE" {
		return ErrPending
	}
	// Recheck original remote authority before serving a previous SDK retry.
	if e = s.checkRecorded(ctx, c, remote); e != nil {
		return e
	}
	consumer, e := textconsume.New(c.Spec, sink)
	if e != nil {
		return e
	}
	defer consumer.Abort()
	return s.withOutput(ctx, c, func(active context.Context, source io.ReadCloser, b cryptogateway.Binding) error {
		if e := cryptogateway.ConsumeObject(active, s.keys, b, source, *c.Output.Output.Manifest, time.Now().UTC(), consumer.Record); e != nil {
			return e
		}
		return consumer.Finish(active)
	})
}

// A regular original cache file is owned by the custody context. On premature
// Close cancel that context to close/unblock the actual file, then let the
// enclosing WithOriginal join it. EOF close keeps a successful owner alive
// until its private protocol Finish and exact receipt save have completed.
type ownedReader struct {
	io.Reader
	cancel context.CancelFunc
	ended  atomic.Bool
}

func (r *ownedReader) Read(b []byte) (int, error) {
	n, e := r.Reader.Read(b)
	if e == io.EOF {
		r.ended.Store(true)
	}
	return n, e
}
func (r *ownedReader) Close() error {
	if !r.ended.Load() {
		r.cancel()
	}
	return nil
}

func (s *Store) withOutput(ctx context.Context, c command, read func(context.Context, io.ReadCloser, cryptogateway.Binding) error) error {
	if c.OutputCipher == nil || c.Output == nil || c.Output.Output.Manifest == nil {
		return ErrScope
	}
	b, _, e := s.outputBinding(c, time.Now().UTC())
	if e != nil {
		return e
	}
	d, e := cryptogateway.DescribeInboundStored(s.keys, b, *c.Output.Output.Manifest, time.Now().UTC())
	if e != nil {
		return e
	}
	scope := b.Local
	scope.Purpose = "CONTENT_LIFETIME"
	scope.PeerBundleHash = b.Peer.BundleHash
	scope.PeerAllowRetired = b.Peer.AllowRetired
	return s.keys.Use(ctx, scope, time.Now().UTC(), func(active context.Context, _ *endpoint.Material) error {
		owned, cancel := context.WithCancel(active)
		defer cancel()
		return s.cipher.WithOriginal(owned, d, c.OutputCipher.Handle, time.Now().UTC(), func(active context.Context, source io.Reader) error {
			return read(active, &ownedReader{Reader: source, cancel: cancel}, b)
		})
	})
}
func (s *Store) importOutput(ctx context.Context, c command, remote Remote) error {
	b, _, e := s.outputBinding(c, time.Now().UTC())
	if e != nil || c.Output == nil || c.Output.Output.Manifest == nil {
		return ErrScope
	}
	o := c.Output.Output
	if c.OutputCipher != nil {
		return nil
	}
	// Import retains the same immutable descriptor/manifest. Its journal
	// skips READY source readers and refuses an interrupted original intent.
	source, se := newChunkReader(ctx, remote, o)
	if se != nil {
		return se
	}
	defer source.Close()
	result, e := cryptogateway.ImportStored(ctx, s.keys, s.cipher, b, source, *o.Manifest, time.Now().UTC())
	if e != nil {
		return e
	}
	return s.update(c.ID, func(c *command) error {
		if c.Phase != "RECEIVING" || c.Output == nil || c.Output.Output.ManifestHash != result.Manifest.Hash() {
			return ErrScope
		}
		c.OutputCipher = &result
		return nil
	})
}
func (s *Store) checkRecorded(ctx context.Context, c command, remote Remote) error {
	var view blinddelivery.View
	if e := request(ctx, remote, "GET", "/v1/p11/blind-calls/"+c.Call.ID+"/delivery", "", nil, &view); e != nil {
		return e
	}
	if view.Receipt == nil || c.Receipt == nil || *view.Receipt != *c.Receipt || view.State != c.Receipt.Outcome || view.ID != c.Output.ID || view.Output.Context != c.Output.Output.Context || view.Output.ManifestHash != c.Output.Output.ManifestHash {
		return ErrScope
	}
	return nil
}
func (s *Store) postReceipt(ctx context.Context, c command, remote Remote) error {
	if c.Phase != "RECEIPT_PENDING" || c.Receipt == nil || c.Output == nil {
		return ErrScope
	}
	b, _, e := s.outputBinding(c, time.Now().UTC())
	if e != nil {
		return e
	}
	scope := b.Local
	scope.Purpose = "CIPHER_CUSTODY"
	scope.PeerBundleHash = b.Peer.BundleHash
	scope.PeerAllowRetired = b.Peer.AllowRetired
	e = s.keys.Use(ctx, scope, time.Now().UTC(), func(active context.Context, _ *endpoint.Material) error {
		var view blinddelivery.View
		if e := request(active, remote, "POST", "/v1/p11/blind-calls/"+c.Call.ID+"/delivery/receipt", c.ReceiptKey, *c.Receipt, &view); e != nil {
			return e
		}
		if view.Receipt == nil || *view.Receipt != *c.Receipt || view.ID != c.Output.ID || view.State != c.Receipt.Outcome || view.Output.Context != c.Output.Output.Context || view.Output.ManifestHash != c.Output.Output.ManifestHash {
			return ErrScope
		}
		return nil
	})
	if e != nil {
		return e
	}
	return s.update(c.ID, func(c *command) error {
		if c.Receipt == nil || c.Receipt.Digest() == "" {
			return ErrScope
		}
		c.Phase = "RECEIPT_RECORDED"
		return nil
	})
}

// ResumeReceipt never consumes content, re-signs, creates an INPUT, issues a
// lease or invokes a model. It sends only the persisted original signed bytes.
func (s *Store) ResumeReceipt(ctx context.Context, id string, remote Remote) error {
	active, finish, e := s.own(ctx, id)
	if e != nil {
		return e
	}
	defer finish()
	c, e := s.command(id)
	if e != nil {
		return e
	}
	if c.Phase == "RECEIPT_RECORDED" {
		return s.checkRecorded(active, c, remote)
	}
	return s.postReceipt(active, c, remote)
}
