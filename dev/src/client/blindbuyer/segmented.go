package blindbuyer

import (
	"context"
	"io"
	"time"

	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/textconsume"
	"p11.local/compute/client/protocol/textoutput"
	"p11.local/compute/client/segmentedcache"
	"p11.local/compute/shared/cipherwire"
)

func (s *Store) segmentScope(c command, now time.Time) (segmentedcache.Scope, cryptogateway.Binding, error) {
	b, m, e := s.outputBinding(c, now)
	if e != nil || c.Phase != "RECEIPT_RECORDED" || c.Receipt == nil || c.Receipt.Outcome != "READ_COMPLETE" || c.Output.Output.Manifest == nil || c.Receipt.Verify(c.Output.Output, now) != nil {
		return segmentedcache.Scope{}, b, ErrScope
	}
	wire, e := cipherwire.Counter(c.Output.Output.Manifest.CipherBytes, false, 63)
	if e != nil {
		return segmentedcache.Scope{}, b, ErrScope
	}
	maximum := min(int64(wire), int64(segmentedcache.MaximumPlainBytes))
	if !c.Spec.Stream {
		maximum = min(maximum, int64(textoutput.DefaultLimits().ResponseBytes))
	}
	scope := segmentedcache.Scope{Profile: segmentedcache.Profile, Command: c.ID, Buyer: m.Buyer, Seller: m.Seller, Order: m.Order, Call: m.Call, Delivery: c.Output.ID, Contract: m.Contract, InputMAC: c.RequestBody, OutputManifest: c.Output.Output.ManifestHash, Receipt: c.Receipt.Digest(), LocalBundle: b.Local.BundleHash, PeerBundle: b.Peer.BundleHash, Protocol: string(c.Spec.Protocol), Expires: c.Output.Output.Manifest.Expires, Maximum: maximum}
	if scope.Validate(now) != nil {
		return scope, b, ErrScope
	}
	return scope, b, nil
}

type segmentSink struct {
	cache      io.Writer
	downstream textoutput.Sink
	written    int64
	final      bool
}

func (s *segmentSink) Write(ctx context.Context, raw []byte) error {
	if ctx.Err() != nil {
		return ErrClosed
	}
	n, e := s.cache.Write(raw)
	if e != nil || n != len(raw) {
		return segmentedcache.ErrState
	}
	s.written += int64(n)
	if !s.final {
		return s.downstream.Write(ctx, raw)
	}
	return nil
}

// Authenticated prefixes retain their ordinary SDK behavior. The consumer's
// successful JSON/SSE tail is written only to the segment writer until both
// complete private EOF/END/protocol validation AND durable local READY commit.
// Retries use the same immutable local object and never invoke a model again.
func (s *Store) serveSegmented(ctx context.Context, c command, sink textoutput.Sink) error {
	if s.segments == nil || sink == nil {
		return ErrScope
	}
	scope, b, e := s.segmentScope(c, time.Now().UTC())
	if e != nil {
		return e
	}
	tailOffset := int64(0)
	result, e := s.segments.Produce(ctx, scope, time.Now().UTC(), func(active context.Context, out io.Writer) error {
		stage := &segmentSink{cache: out, downstream: sink}
		consumer, e := textconsume.New(c.Spec, stage)
		if e != nil {
			return e
		}
		defer consumer.Abort()
		return s.withOutput(active, c, func(active context.Context, source io.ReadCloser, binding cryptogateway.Binding) error {
			if e := cryptogateway.ConsumeObject(active, s.keys, binding, source, *c.Output.Output.Manifest, time.Now().UTC(), consumer.Record); e != nil {
				return e
			}
			tailOffset = stage.written
			stage.final = true
			return consumer.Finish(active)
		})
	})
	if e != nil {
		return e
	}
	if result.Replayed {
		tailOffset = 0
	}
	authority := b.Local
	authority.Purpose = "CONTENT_LIFETIME"
	authority.PeerBundleHash = b.Peer.BundleHash
	authority.PeerAllowRetired = b.Peer.AllowRetired
	return s.keys.Use(ctx, authority, time.Now().UTC(), func(active context.Context, _ *endpoint.Material) error {
		return s.segments.WithReader(active, scope, result.Handle, time.Now().UTC(), func(active context.Context, source *segmentedcache.Reader) error {
			return source.CopyRange(active, tailOffset, result.Bytes-tailOffset, sink.Write)
		})
	})
}

// One listener-owned worker, one expired original per pass, no content/model
// request and no automatic cancellation of an active SDK cache reader. The
// stop function joins the actual worker before the listener owner can return.
func (s *Store) startSegmentMaintenance(parent context.Context) func() {
	if s.segments == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				if _, e := s.segments.RetireExpiredOne(ctx, now.UTC()); e != nil {
					return
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}
