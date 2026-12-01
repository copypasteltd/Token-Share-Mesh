package cryptogateway

import (
	"context"
	"io"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/cipherstream"
	"time"
)

// SealStoredStream invokes produce only inside the once-reserved original
// custody intent. A READY retry never starts a producer; interrupted creation
// cannot regenerate ciphertext or re-run a model. Both pipe owners are joined.
func SealStoredStream(ctx context.Context, keys *endpoint.Vault, store *ciphercustody.Store, b Binding, headers cipherstream.PrivateHeaders, expires, now time.Time, produce func(context.Context, io.Writer) error) (ciphercustody.Result, error) {
	if produce == nil {
		return ciphercustody.Result{}, ciphercustody.ErrScope
	}
	return SealStoredDynamicStream(ctx, keys, store, b, expires, now, func(context.Context) (cipherstream.PrivateHeaders, func(context.Context, io.Writer) error, error) {
		return headers, produce, nil
	})
}

// open runs only after reserving the original cipher intent. It may open one
// private output capability and derive headers in process. A READY retry needs
// neither a live model/result reader nor private settings in the journal.
func SealStoredDynamicStream(ctx context.Context, keys *endpoint.Vault, store *ciphercustody.Store, b Binding, expires, now time.Time, open func(context.Context) (cipherstream.PrivateHeaders, func(context.Context, io.Writer) error, error)) (ciphercustody.Result, error) {
	if ctx == nil || store == nil || open == nil || b.Context.Purpose != "OUTPUT" {
		return ciphercustody.Result{}, ciphercustody.ErrScope
	}
	d, err := custodyDescriptor(keys, b, "OUTBOUND", expires, "", now)
	if err != nil {
		return ciphercustody.Result{}, err
	}
	return store.Produce(ctx, d, now, func(active context.Context, destination io.Writer) (cipherstream.Manifest, error) {
		var manifest cipherstream.Manifest
		watch := b.Local
		watch.Purpose = "CONTENT_LIFETIME"
		watch.PeerBundleHash = b.Peer.BundleHash
		watch.PeerAllowRetired = b.Peer.AllowRetired
		err := keys.Use(active, watch, now, func(watched context.Context, _ *endpoint.Material) error {
			headers, produce, err := open(watched)
			if err != nil {
				return err
			}
			if produce == nil {
				return ciphercustody.ErrScope
			}
			life, cancel := context.WithCancel(watched)
			defer cancel()
			reader, writer := io.Pipe()
			done := make(chan error, 1)
			go func() { err := produce(life, writer); _ = writer.CloseWithError(err); done <- err }()
			closed := make(chan struct{})
			stop := context.AfterFunc(life, func() {
				defer close(closed)
				_ = reader.CloseWithError(cipherstream.ErrClosed)
				_ = writer.CloseWithError(cipherstream.ErrClosed)
			})
			m, err := SealObject(life, keys, b, headers, reader, destination, "SUCCESS", expires, now)
			_ = reader.CloseWithError(err)
			cancel()
			producerErr := <-done
			if !stop() {
				<-closed
			}
			_ = writer.Close()
			if err != nil {
				return err
			}
			if producerErr != nil {
				return producerErr
			}
			manifest = m
			return nil
		})
		return manifest, err
	})
}

// DescribeStored exposes the independently derived public custody descriptor
// so an original owner can retransmit byte ranges without a new producer.
func DescribeStored(keys *endpoint.Vault, b Binding, expires, now time.Time) (ciphercustody.Descriptor, error) {
	return custodyDescriptor(keys, b, "OUTBOUND", expires, "", now)
}
