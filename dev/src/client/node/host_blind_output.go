package node

import (
	"context"
	"encoding/base64"
	"io"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/cipherstream"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/client/protocol/textoutput"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"strconv"
	"time"
)

func checkedBlindOutput(v blinddelivery.View, m blindexecution.Manifest, lease string) (cryptogateway.Binding, string, error) {
	o, c := v.Output, v.Output.Context
	if v.Profile != blinddelivery.Profile || v.Call != m.Call || v.Lease != lease || !ids.Valid(v.ID) || o.Profile != blindwire.Profile || o.Call != m.Call || o.Buyer.Hash() != m.Input.Buyer.Hash() || o.Seller.Hash() != m.Input.Seller.Hash() || !o.IndependentTrustRequired || o.PublicModel != m.PublicModel || !ids.Valid(c.Object) || !ids.Valid(c.Stream) || c.Delivery != v.ID || c.DeliveryRevision != "1" || c.Epoch != "1" || c.StreamHeader != "" {
		return cryptogateway.Binding{}, "", ErrHostPolicy
	}
	expected := m.Input.Context
	expected.Purpose = "OUTPUT"
	expected.Direction = "SELLER_TO_BUYER"
	expected.Object = c.Object
	expected.Stream = c.Stream
	expected.Deadline = c.Deadline
	expected.Delivery = v.ID
	expected.DeliveryRevision = "1"
	expected.Sender = o.Seller.Endpoint
	expected.SenderKey = o.Seller.Identity.ID
	expected.Receiver = o.Buyer.Endpoint
	expected.ReceiverKey = o.Buyer.Content.ID
	expected.ReceiverFingerprint = o.Buyer.Content.Fingerprint
	l, err := o.Limits.Parse("OUTPUT")
	until, ue := cipherwire.CanonicalTime(c.Deadline)
	hard, he := cipherwire.CanonicalTime(m.HardDeadline)
	if c != expected || err != nil || l != cipherwire.DefaultLimits("OUTPUT") || ue != nil || he != nil || until.After(hard.Add(30*time.Minute)) || !time.Now().Before(until) {
		return cryptogateway.Binding{}, "", ErrHostPolicy
	}
	b, err := blindBinding(o, "SELLER", "SIGN_STREAM")
	if err != nil {
		return b, "", err
	}
	raw, err := canonicaljson.Encode(struct {
		Context              cipherwire.Context
		Limits               blindwire.Limits
		Model, Buyer, Seller string
	}{c, o.Limits, o.PublicModel, o.Buyer.Hash(), o.Seller.Hash()}, 16384)
	if err != nil {
		return b, "", err
	}
	return b, canonicaljson.Digest("P11/BLIND/HOST/OUTPUT/BINDING/1\x00", raw), nil
}
func (h *Host) blindOutputView(ctx context.Context, id string) (hostCommand, blinddelivery.View, cryptogateway.Binding, error) {
	var v blinddelivery.View
	c, err := h.command(ctx, id)
	if err != nil {
		return c, v, cryptogateway.Binding{}, err
	}
	a, err := h.originalBlind(c)
	if err != nil {
		return c, v, cryptogateway.Binding{}, err
	}
	if c.Blind.Output == nil {
		if err = h.update(ctx, id, func(c *hostCommand) error {
			if c.Blind.Output != nil {
				return ErrHostPending
			}
			c.Blind.Output = &blindHostOutput{ReservationKey: "bho_" + hostDigest([]byte(id))}
			return nil
		}); err != nil {
			return c, v, cryptogateway.Binding{}, err
		}
		c, err = h.command(ctx, id)
		if err != nil {
			return c, v, cryptogateway.Binding{}, err
		}
	}
	call := a.Manifest().Call
	var request devicecontrol.Prepared
	if c.Blind.Output.Delivery == "" {
		request, err = h.client.PrepareBlindOutputReservation(call, c.Blind.Output.ReservationKey)
	} else {
		request, err = h.client.PrepareBlindOutputRead(call)
	}
	if err != nil {
		return c, v, cryptogateway.Binding{}, err
	}
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	reply, err := h.client.SendBounded(bounded, request, 65536)
	defer clear(reply.Body)
	if err != nil {
		return c, v, cryptogateway.Binding{}, err
	}
	if reply.Status != 200 && reply.Status != 201 {
		return c, v, cryptogateway.Binding{}, classify(reply)
	}
	v, err = devicecontrol.ParseBlindOutput(reply, call)
	if err != nil {
		return c, v, cryptogateway.Binding{}, err
	}
	b, hash, err := checkedBlindOutput(v, a.Manifest(), a.Verified().Details().ID)
	if err != nil {
		return c, v, b, err
	}
	if c.Blind.Output.Delivery == "" {
		err = h.update(ctx, id, func(c *hostCommand) error {
			if c.Blind.Output == nil || c.Blind.Output.Delivery != "" {
				return ErrHostPending
			}
			c.Blind.Output.Delivery = v.ID
			c.Blind.Output.Object = v.Output.Context.Object
			c.Blind.Output.BindingHash = hash
			return nil
		})
	} else if c.Blind.Output.Delivery != v.ID || c.Blind.Output.Object != v.Output.Context.Object || c.Blind.Output.BindingHash != hash {
		err = ErrHostPolicy
	}
	if err != nil {
		return c, v, b, err
	}
	c, err = h.command(ctx, id)
	return c, v, b, err
}

type blindFormatSink struct{ writer io.Writer }

func (s blindFormatSink) Write(ctx context.Context, b []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	n, err := s.writer.Write(b)
	if err != nil {
		return err
	}
	if n != len(b) {
		return io.ErrShortWrite
	}
	return ctx.Err()
}

// SealAndPublishBlind drains the real native output through the shared private
// protocol encoder into the once-created encrypted custody object. Only the
// original ciphertext is persisted/uploaded; token candidates stay encrypted.
func (s *NativeSession) SealAndPublishBlind(ctx context.Context, p *PreparedBlindExecution) error {
	if !s.blind || p == nil || p.session != s || p.host != s.host {
		return ErrHostPolicy
	}
	owned, finish, err := s.host.beginWork(ctx, "blind_output_"+hostDigest([]byte(p.id)))
	if err != nil {
		return err
	}
	defer finish()
	c, v, b, err := s.host.blindOutputView(owned, p.id)
	if err != nil {
		return err
	}
	if c.Blind.Output.Published {
		return nil
	}
	keys, store, err := s.host.node.cipherOwners()
	if err != nil {
		return err
	}
	expires, err := cipherwire.CanonicalTime(v.Output.Context.Deadline)
	if err != nil {
		return err
	}
	result, err := cryptogateway.SealStoredDynamicStream(owned, keys, store, b, expires, time.Now().UTC(), func(active context.Context) (cipherstream.PrivateHeaders, func(context.Context, io.Writer) error, error) {
		out, err := s.watch.BlindOutput(active, p.hold, p.original)
		if err != nil {
			return cipherstream.PrivateHeaders{}, nil, err
		}
		contentType := "application/json"
		if out.Descriptor().Spec.Stream {
			contentType = "text/event-stream"
		}
		return cipherstream.PrivateHeaders{Profile: "P11_PRIVATE_HEADERS_1", Status: 200, ContentType: contentType}, func(active context.Context, destination io.Writer) error {
			_, err := textoutput.RenderBlind(active, blindFormatSink{destination}, out, textoutput.DefaultLimits())
			return err
		}, nil
	})
	if err != nil {
		return err
	}
	if err = s.host.rememberBlindCipher(owned, p.id, result); err != nil {
		return err
	}
	return s.host.uploadBlindCipher(owned, p.id, v, b, result, keys, store)
}
func (h *Host) rememberBlindCipher(ctx context.Context, id string, result ciphercustody.Result) error {
	return h.update(ctx, id, func(c *hostCommand) error {
		if c.Blind.Output == nil {
			return ErrHostPending
		}
		if old := c.Blind.Output.Cipher; old != nil && (old.Handle != result.Handle || old.Manifest != result.Manifest || old.Bytes != result.Bytes) {
			return ErrHostPolicy
		}
		c.Blind.Output.Cipher = &result
		return nil
	})
}
func (h *Host) blindTransfer(ctx context.Context, method, path, key string, body any) (blindwire.Object, error) {
	var out blindwire.Object
	raw, err := canonicaljson.Encode(body, 65536)
	if err != nil {
		return out, err
	}
	request, err := h.client.Prepare(method, path, raw, key, "")
	clear(raw)
	if err != nil {
		return out, err
	}
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	reply, err := h.client.SendBounded(bounded, request, 65536)
	defer clear(reply.Body)
	if err != nil {
		return out, err
	}
	if reply.Status != 200 {
		return out, classify(reply)
	}
	if canonicaljson.DecodeExact(reply.Body, &out, 65536) != nil {
		return out, ErrHostPolicy
	}
	return out, nil
}
func (h *Host) uploadBlindCipher(ctx context.Context, id string, v blinddelivery.View, b cryptogateway.Binding, result ciphercustody.Result, keys *endpoint.Vault, store *ciphercustody.Store) error {
	base := "/v1/p11/blind-calls/" + v.Call + "/objects/" + v.Output.Context.Object
	o, err := h.blindTransfer(ctx, "POST", base+"/begin", "bh_manifest_"+result.Manifest.Hash(), blindwire.Begin{Manifest: result.Manifest})
	if err != nil {
		return err
	}
	if o.Context != b.Context || o.ManifestHash != result.Manifest.Hash() {
		return ErrHostPolicy
	}
	expires, _ := cipherwire.CanonicalTime(b.Context.Deadline)
	d, err := cryptogateway.DescribeStored(keys, b, expires, time.Now().UTC())
	if err != nil {
		return err
	}
	if o.State != "READY" {
		scope := b.Local
		scope.Purpose = "CIPHER_CUSTODY"
		scope.PeerBundleHash = b.Peer.BundleHash
		scope.PeerAllowRetired = b.Peer.AllowRetired
		err = keys.Use(ctx, scope, time.Now().UTC(), func(active context.Context, _ *endpoint.Material) error {
			return store.WithOriginal(active, d, result.Handle, time.Now().UTC(), func(active context.Context, source io.Reader) error {
				size, err := cipherwire.Counter(result.Bytes, false, 63)
				if err != nil {
					return err
				}
				indexValue, err := cipherwire.Counter(o.NextChunk, true, 31)
				next := int(indexValue)
				if err != nil || next > blindwire.Chunks(int64(size)) {
					return ErrHostPolicy
				}
				buffer := make([]byte, blindwire.ChunkBytes)
				defer clear(buffer)
				if _, err = io.CopyBuffer(io.Discard, io.LimitReader(source, int64(next*blindwire.ChunkBytes)), buffer); err != nil {
					return err
				}
				for index := next; index < blindwire.Chunks(int64(size)); index++ {
					n := blindwire.ChunkSize(int64(size), index)
					if _, err = io.ReadFull(source, buffer[:n]); err != nil {
						return err
					}
					chunk := blindwire.Chunk{Index: strconv.Itoa(index), Digest: cipherwire.Hash(buffer[:n]), Ciphertext: base64.RawURLEncoding.EncodeToString(buffer[:n])}
					ack, err := h.blindTransfer(active, "POST", base+"/chunks/"+chunk.Index, "bh_chunk_"+chunk.Digest, chunk)
					if err != nil {
						return err
					}
					if ack.Context != b.Context || ack.ManifestHash != result.Manifest.Hash() {
						return ErrHostPolicy
					}
				}
				return nil
			})
		})
		if err != nil {
			return err
		}
	}
	o, err = h.blindTransfer(ctx, "POST", base+"/seal", "bh_seal_"+result.Manifest.Hash(), blindwire.Seal{ManifestHash: result.Manifest.Hash()})
	if err != nil {
		return err
	}
	if o.State != "READY" || o.Context != b.Context || o.ManifestHash != result.Manifest.Hash() {
		return ErrHostPolicy
	}
	return h.update(ctx, id, func(c *hostCommand) error {
		if c.Blind.Output == nil || c.Blind.Output.Cipher == nil || c.Blind.Output.Cipher.Handle != result.Handle {
			return ErrHostPending
		}
		c.Blind.Output.Published = true
		return nil
	})
}

// ResumeBlindOutput is metadata/ciphertext-only. It opens no model, reader of
// plaintext or new encryption intent, and cannot grant another Submit.
func (h *Host) ResumeBlindOutput(ctx context.Context, id string) error {
	owned, finish, err := h.beginWork(ctx, "blind_resume_"+hostDigest([]byte(id)))
	if err != nil {
		return err
	}
	defer finish()
	c, v, b, err := h.blindOutputView(owned, id)
	if err != nil {
		return err
	}
	if c.Blind.Output.Published {
		return nil
	}
	keys, store, err := h.node.cipherOwners()
	if err != nil {
		return err
	}
	expires, _ := cipherwire.CanonicalTime(b.Context.Deadline)
	d, err := cryptogateway.DescribeStored(keys, b, expires, time.Now().UTC())
	if err != nil {
		return err
	}
	result, err := store.RecoverReady(owned, d, time.Now().UTC())
	if err != nil {
		return err
	}
	if err = h.rememberBlindCipher(owned, id, result); err != nil {
		return err
	}
	return h.uploadBlindCipher(owned, id, v, b, result, keys, store)
}
