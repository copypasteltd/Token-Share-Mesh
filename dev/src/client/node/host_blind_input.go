package node

import (
	"context"
	"io"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"strconv"
	"time"
)

func blindBinding(o blindwire.Object, localRole, purpose string) (cryptogateway.Binding, error) {
	l, err := o.Limits.Parse(o.Context.Purpose)
	if err != nil {
		return cryptogateway.Binding{}, err
	}
	local, peer := o.Seller, o.Buyer
	if localRole == "BUYER" {
		local, peer = peer, local
	}
	if local.Role != localRole || local.Hash() == peer.Hash() {
		return cryptogateway.Binding{}, ErrHostPolicy
	}
	return cryptogateway.Binding{Context: o.Context, Limits: l, PublicModel: o.PublicModel,
		Local: endpoint.Scope{Owner: local.Owner, Endpoint: local.Endpoint, Role: local.Role, BundleHash: local.Hash(), Purpose: purpose, AllowRetired: true},
		Peer:  endpoint.PeerScope{Owner: peer.Owner, Endpoint: peer.Endpoint, Role: peer.Role, BundleHash: peer.Hash(), AllowRetired: true}}, nil
}

type blindChunkReader struct {
	client      *devicecontrol.Client
	object      blindwire.Object
	ctx         context.Context
	cancel      context.CancelFunc
	next, total int
	buffer      []byte
}

func newBlindChunkReader(ctx context.Context, client *devicecontrol.Client, o blindwire.Object) (*blindChunkReader, error) {
	if ctx == nil || client == nil || o.State != "READY" || o.Manifest == nil || o.ManifestHash != o.Manifest.Hash() {
		return nil, ErrHostPolicy
	}
	size, err := cipherwire.Counter(o.Manifest.CipherBytes, false, 63)
	if err != nil || size > 3<<20 || o.TotalChunks != strconv.Itoa(blindwire.Chunks(int64(size))) {
		return nil, ErrHostPolicy
	}
	life, cancel := context.WithCancel(ctx)
	return &blindChunkReader{client: client, object: o, ctx: life, cancel: cancel, total: blindwire.Chunks(int64(size))}, nil
}
func (r *blindChunkReader) Close() error { r.cancel(); return nil }
func (r *blindChunkReader) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	if r.ctx.Err() != nil {
		return 0, ErrHostPending
	}
	if len(r.buffer) == 0 {
		if r.next >= r.total {
			return 0, io.EOF
		}
		path := "/v1/p11/blind-calls/" + r.object.Call + "/objects/" + r.object.Context.Object + "/chunks/" + strconv.Itoa(r.next)
		prepared, err := r.client.Prepare("GET", path, nil, "", "")
		if err != nil {
			return 0, err
		}
		request, cancel := context.WithTimeout(r.ctx, 5*time.Second)
		reply, err := r.client.SendBounded(request, prepared, blindwire.MaximumReply)
		cancel()
		defer clear(reply.Body)
		if err != nil {
			return 0, err
		}
		if reply.Status != 200 {
			return 0, classify(reply)
		}
		var chunk blindwire.Chunk
		if canonicaljson.DecodeExact(reply.Body, &chunk, blindwire.MaximumReply) != nil {
			return 0, ErrHostPolicy
		}
		raw, index, err := chunk.Bytes()
		size, _ := cipherwire.Counter(r.object.Manifest.CipherBytes, false, 63)
		if err != nil || index != r.next || len(raw) != blindwire.ChunkSize(int64(size), index) {
			clear(raw)
			return 0, ErrHostPolicy
		}
		r.buffer = raw
		r.next++
	}
	n := copy(dst, r.buffer)
	clear(r.buffer[:n])
	r.buffer = r.buffer[n:]
	return n, nil
}

func (h *Host) resolveBlind(ctx context.Context, id string) (blindexecution.Accepted, error) {
	var zero blindexecution.Accepted
	c, err := h.command(ctx, id)
	if err != nil {
		return zero, err
	}
	if c.Blind == nil || c.Blind.NoOffer || c.Phase == "CLEANED" {
		return zero, ErrHostNoOffer
	}
	if len(c.Lease) > 0 {
		return h.acceptBlind(currentBlindLease(c), c.Manifest, time.Now().UTC())
	}
	request, err := h.client.PrepareBlindClaim(c.Claim)
	if err != nil {
		return zero, err
	}
	reply, err := h.client.SendBounded(ctx, request, 65536)
	defer clear(reply.Body)
	if err != nil {
		return zero, err
	}
	if reply.Status != 200 {
		return zero, classify(reply)
	}
	var delivery blindexecution.Delivery
	if canonicaljson.DecodeExact(reply.Body, &delivery, 65536) != nil || delivery.Profile != blindexecution.Profile {
		return zero, ErrHostPolicy
	}
	if delivery.Action == "NO_ORIGINAL_LEASE" && delivery.State == "NO_OFFER" && delivery.Call == "" && delivery.Lease == nil && len(delivery.Manifest) == 0 && delivery.Issuer == "" {
		if err = h.update(ctx, id, func(c *hostCommand) error {
			if c.Phase != "CLAIM_PENDING" || len(c.Lease) > 0 {
				return ErrHostPending
			}
			c.Blind.NoOffer = true
			return nil
		}); err != nil {
			return zero, err
		}
		return zero, ErrHostNoOffer
	}
	if delivery.Lease == nil || delivery.Action != "EXECUTION_REQUIRES_PRIVATE_INPUT_AND_LOCAL_POLICY" {
		return zero, ErrHostPending
	}
	accepted, err := h.acceptBlind(canonicalHostJSON(delivery.Lease), delivery.Manifest, time.Now().UTC())
	if err != nil {
		return zero, err
	}
	if accepted.Manifest().Call != delivery.Call || accepted.Manifest().Capability != c.Claim.Capability {
		return zero, ErrHostPolicy
	}
	manifest, err := accepted.Manifest().Bytes()
	if err != nil {
		return zero, err
	}
	if err = h.update(ctx, id, func(c *hostCommand) error {
		if c.Phase != "CLAIM_PENDING" || c.Blind.NoOffer || len(c.Lease) > 0 {
			return ErrHostPending
		}
		c.Lease = accepted.Verified().Metadata()
		c.Manifest = manifest
		c.Phase = "VERIFIED"
		return nil
	}); err != nil {
		return zero, err
	}
	return accepted, nil
}
