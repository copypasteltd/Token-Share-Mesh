package cryptogateway

import (
	"context"
	"io"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/cipherstream"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"time"
)

// PrivateOutputConsumer is trusted in-process protocol code, not an export to
// the provider UI. Record must consume borrowed bytes synchronously. Finish
// validates the protocol terminal state; Abort clears retained private state.
// Authenticated prefixes do not imply a complete/accepted/paid response.
type PrivateOutputConsumer interface {
	Record(context.Context, cipherstream.Record) error
	Finish(context.Context) error
	Abort()
}

// ConsumeBlindOutput owns source; Close must unblock Read. READ_COMPLETE can
// leave this function only after complete AEAD/FINAL/manifest/EOF, SUCCESS END,
// successful protocol Finish and a still-current original buyer receipt key.
// Persist the returned original signed bytes before a network POST; UNKNOWN
// must recover those bytes rather than call this function to re-sign them.
func ConsumeBlindOutput(ctx context.Context, keys *endpoint.Vault, b Binding, o blindwire.Object, receiptID string, source io.ReadCloser, consumer PrivateOutputConsumer, now time.Time) (blinddelivery.Receipt, error) {
	var out blinddelivery.Receipt
	if source != nil {
		defer source.Close()
	}
	if consumer != nil {
		defer func() {
			if out.Signature == "" {
				consumer.Abort()
			}
		}()
	}
	if ctx == nil || keys == nil || source == nil || consumer == nil || b.Context != o.Context || b.Context.Purpose != "OUTPUT" || b.Local.Purpose != "OPEN_CONTENT" || b.Local.Role != "BUYER" || b.Local.Owner != o.Context.Buyer || b.Local.Endpoint != o.Context.BuyerEndpoint || b.Local.BundleHash != o.Buyer.Hash() || b.Peer.BundleHash != o.Seller.Hash() || b.PublicModel != o.PublicModel {
		return out, endpoint.ErrTrust
	}
	limits, err := o.Limits.Parse("OUTPUT")
	if err != nil || limits != b.Limits {
		return out, endpoint.ErrTrust
	}
	if _, err = blinddelivery.NewReceipt(o, receiptID, "READ_COMPLETE", now); err != nil {
		return out, err
	}
	life, cancel, err := transferContext(ctx, b, now)
	if err != nil {
		return out, err
	}
	defer cancel()
	watch := b.Local
	watch.Purpose = "CONTENT_LIFETIME"
	watch.PeerBundleHash = b.Peer.BundleHash
	watch.PeerAllowRetired = b.Peer.AllowRetired
	err = keys.Use(life, watch, now, func(active context.Context, material *endpoint.Material) error {
		peer, err := keys.Peer(b.Peer, now)
		if err != nil {
			return err
		}
		if verifyParties(b.Context, peer, material.Bundle) != nil {
			return endpoint.ErrTrust
		}
		closed := make(chan struct{})
		stop := context.AfterFunc(active, func() { defer close(closed); _ = source.Close() })
		defer func() {
			if !stop() {
				<-closed
			}
		}()
		final := false
		err = ConsumeObject(active, keys, b, source, *o.Manifest, now, func(read context.Context, r cipherstream.Record) error {
			if r.Type == cipherstream.ErrorRecord || r.Type == cipherstream.CancelRecord {
				return cipherstream.ErrRecord
			}
			if r.Type == cipherstream.HeadersRecord {
				var headers cipherstream.PrivateHeaders
				if canonicaljson.DecodeExact(r.Payload, &headers, 4096) != nil || headers.Status < 200 || headers.Status > 299 {
					return cipherstream.ErrRecord
				}
			}
			if r.Type == cipherstream.EndRecord {
				if r.End == nil || r.End.Outcome != "SUCCESS" {
					return cipherstream.ErrRecord
				}
				final = true
			}
			return consumer.Record(read, r)
		})
		if err != nil {
			return err
		}
		if !final || active.Err() != nil {
			return endpoint.ErrClosed
		}
		if err = source.Close(); err != nil {
			return err
		}
		if err = consumer.Finish(active); err != nil {
			return err
		}
		if active.Err() != nil {
			return endpoint.ErrClosed
		}
		sign := b.Local
		sign.Purpose = "SIGN_RECEIPT"
		sign.PeerBundleHash = b.Peer.BundleHash
		sign.PeerAllowRetired = b.Peer.AllowRetired
		var signed blinddelivery.Receipt
		err = keys.Use(active, sign, time.Now().UTC(), func(current context.Context, m *endpoint.Material) error {
			r, er := blinddelivery.NewReceipt(o, receiptID, "READ_COMPLETE", time.Now().UTC())
			if er != nil {
				return er
			}
			if m.Bundle.Hash() != o.Buyer.Hash() || m.Bundle.Receipt == nil || m.Bundle.Receipt.ID != r.ReceiptKey || current.Err() != nil {
				return endpoint.ErrTrust
			}
			signed, er = blinddelivery.Sign(r, m.Signing)
			if er != nil {
				return er
			}
			if current.Err() != nil {
				return endpoint.ErrClosed
			}
			return signed.Verify(o, time.Now().UTC())
		})
		if err != nil {
			return err
		}
		if active.Err() != nil {
			return endpoint.ErrClosed
		}
		out = signed
		return nil
	})
	if err != nil {
		out = blinddelivery.Receipt{}
	}
	return out, err
}

// RejectBlindOutput is an explicit original buyer decision, never an automatic
// network-error fallback. It signs no private detail and does not claim that
// the output was read, cancel compute or authorize a refund.
func RejectBlindOutput(ctx context.Context, keys *endpoint.Vault, b Binding, o blindwire.Object, receiptID string, now time.Time) (blinddelivery.Receipt, error) {
	var out blinddelivery.Receipt
	if ctx == nil || keys == nil || b.Context != o.Context || b.Context.Purpose != "OUTPUT" || b.Local.Purpose != "OPEN_CONTENT" || b.Local.Role != "BUYER" || b.Local.BundleHash != o.Buyer.Hash() || b.Local.Owner != o.Context.Buyer || b.Local.Endpoint != o.Context.BuyerEndpoint || b.Peer.BundleHash != o.Seller.Hash() {
		return out, endpoint.ErrTrust
	}
	life, cancel, err := transferContext(ctx, b, now)
	if err != nil {
		return out, err
	}
	defer cancel()
	peer, err := keys.Peer(b.Peer, now)
	if err != nil {
		return out, err
	}
	local := b.Local
	local.Purpose = "SIGN_RECEIPT"
	local.PeerBundleHash = b.Peer.BundleHash
	local.PeerAllowRetired = b.Peer.AllowRetired
	err = keys.Use(life, local, now, func(active context.Context, m *endpoint.Material) error {
		if verifyParties(b.Context, peer, m.Bundle) != nil {
			return endpoint.ErrTrust
		}
		r, err := blinddelivery.NewReceipt(o, receiptID, "REJECTED", now)
		if err != nil {
			return err
		}
		r, err = blinddelivery.Sign(r, m.Signing)
		if err != nil {
			return err
		}
		if err = r.Verify(o, time.Now().UTC()); err != nil {
			return err
		}
		if active.Err() != nil {
			return endpoint.ErrClosed
		}
		out = r
		return nil
	})
	if err != nil {
		return blinddelivery.Receipt{}, err
	}
	return out, nil
}
