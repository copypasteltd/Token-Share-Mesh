package blindbuyer

import (
	"encoding/base64"
	"encoding/json"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"time"
)

func checkInput(o blindwire.Object, a blindexecution.Approval, now time.Time) error {
	c := o.Context
	probe := c
	probe.StreamHeader = base64.RawURLEncoding.EncodeToString(make([]byte, cipherwire.HeaderBytes))
	hard, e := cipherwire.CanonicalTime(c.HardDeadline)
	until, ue := cipherwire.CanonicalTime(c.Deadline)
	l, le := o.Limits.Parse("INPUT")
	if o.Profile != blindwire.Profile || !ids.Valid(o.Call) || o.Call != c.Job || !o.IndependentTrustRequired || o.PublicModel != a.PublicModel || o.Buyer.Validate() != nil || o.Seller.Validate() != nil || o.Buyer.Current(now) != nil || o.Seller.Current(now) != nil || o.Buyer.Role != "BUYER" || o.Seller.Role != "SELLER" || o.Buyer.Owner != a.Buyer || o.Seller.Owner != a.Seller || o.Buyer.Hash() != a.BuyerBundle || o.Seller.Hash() != a.SellerBundle || probe.Validate(now) != nil || e != nil || ue != nil || hard.After(a.HardDeadline) || until.After(hard) || le != nil || l != (cipherwire.Limits{DataBytes: 2 << 20, WireBytes: 3 << 20, Records: 4096}) {
		return ErrScope
	}
	if c.Order != a.Order || c.Contract != a.Contract || c.Buyer != a.Buyer || c.Seller != a.Seller || c.BuyerEndpoint != o.Buyer.Endpoint || c.SellerEndpoint != a.Device || o.Seller.Endpoint != a.Device || c.Environment != a.Environment || c.LocalPolicy != a.Policy || c.APIProfile != a.Protocol || c.Mode != "E2E" || c.Privacy != "PLATFORM_BLIND" || c.Purpose != "INPUT" || c.Direction != "BUYER_TO_SELLER" || c.Sender != o.Buyer.Endpoint || c.SenderKey != o.Buyer.Identity.ID || c.Receiver != o.Seller.Endpoint || c.ReceiverKey != o.Seller.Content.ID || c.ReceiverFingerprint != o.Seller.Content.Fingerprint || c.BuyerResultKey != o.Buyer.Content.ID || c.BuyerResultFingerprint != o.Buyer.Content.Fingerprint || c.StreamHeader != "" || c.Epoch != "1" || c.Delivery != "" || c.DeliveryRevision != "" {
		return ErrScope
	}
	return nil
}
func binding(o blindwire.Object, purpose string) (cryptogateway.Binding, error) {
	l, e := o.Limits.Parse(o.Context.Purpose)
	if e != nil {
		return cryptogateway.Binding{}, ErrScope
	}
	return cryptogateway.Binding{Context: o.Context, Limits: l, PublicModel: o.PublicModel,
		Local: endpoint.Scope{Owner: o.Buyer.Owner, Endpoint: o.Buyer.Endpoint, Role: "BUYER", BundleHash: o.Buyer.Hash(), Purpose: purpose, AllowRetired: true},
		Peer:  endpoint.PeerScope{Owner: o.Seller.Owner, Endpoint: o.Seller.Endpoint, Role: "SELLER", BundleHash: o.Seller.Hash(), AllowRetired: true}}, nil
}
func buyerEndpoint(a blindexecution.Approval, keys *endpoint.Vault) string {
	local, e := keys.Public()
	if e != nil {
		return ""
	}
	for _, k := range local {
		if k.Bundle.Role == "BUYER" && k.Bundle.Owner == a.Buyer && k.Bundle.Hash() == a.BuyerBundle && (k.Status == "ACTIVE" || k.Status == "RETIRED") {
			return k.Bundle.Endpoint
		}
	}
	return ""
}
func (s *Store) accept(c command, now time.Time, historical bool) (blindexecution.Accepted, error) {
	r, ok := s.route(c.Route)
	if !ok {
		return blindexecution.Accepted{}, ErrScope
	}
	if historical {
		var l executionlease.Lease
		if strictjson.Decode(c.Lease, &l, executionlease.MaximumBody) != nil {
			return blindexecution.Accepted{}, ErrScope
		}
		var e error
		now, e = cipherwire.CanonicalTime(l.Issued)
		if e != nil {
			return blindexecution.Accepted{}, ErrScope
		}
	}
	a, e := blindexecution.Accept(c.Lease, c.Manifest, s.state.Config.pin(), r.Approval, now)
	if e != nil {
		return a, ErrScope
	}
	m := a.Manifest()
	if c.Call == nil || m.Call != c.Call.ID || m.Input.Context != c.Call.Input.Context || m.Input.Buyer.Hash() != c.Call.Input.Buyer.Hash() || m.Input.Seller.Hash() != c.Call.Input.Seller.Hash() || c.InputCipher == nil || m.Input.ManifestHash != c.InputCipher.Manifest.Hash() {
		return blindexecution.Accepted{}, ErrScope
	}
	return a, nil
}
func (s *Store) outputBinding(c command, now time.Time) (cryptogateway.Binding, blindexecution.Manifest, error) {
	a, e := s.accept(c, now, true)
	m := a.Manifest()
	if e != nil || c.Output == nil {
		return cryptogateway.Binding{}, m, ErrScope
	}
	v := c.Output
	o := v.Output
	x := o.Context
	if v.Profile != "P11_BLIND_DELIVERY_1" || v.Call != m.Call || v.Lease != a.Verified().Details().ID || !ids.Valid(v.ID) || o.Profile != blindwire.Profile || o.Call != m.Call || o.Buyer.Hash() != m.Input.Buyer.Hash() || o.Seller.Hash() != m.Input.Seller.Hash() || !o.IndependentTrustRequired || o.PublicModel != m.PublicModel || x.Delivery != v.ID || x.DeliveryRevision != "1" || x.Epoch != "1" || !ids.Valid(x.Object) || !ids.Valid(x.Stream) || x.StreamHeader != "" {
		return cryptogateway.Binding{}, m, ErrScope
	}
	expected := m.Input.Context
	expected.Purpose = "OUTPUT"
	expected.Direction = "SELLER_TO_BUYER"
	expected.Object = x.Object
	expected.Stream = x.Stream
	expected.Deadline = x.Deadline
	expected.Delivery = v.ID
	expected.DeliveryRevision = "1"
	expected.Sender = o.Seller.Endpoint
	expected.SenderKey = o.Seller.Identity.ID
	expected.Receiver = o.Buyer.Endpoint
	expected.ReceiverKey = o.Buyer.Content.ID
	expected.ReceiverFingerprint = o.Buyer.Content.Fingerprint
	l, le := o.Limits.Parse("OUTPUT")
	deadline, de := cipherwire.CanonicalTime(x.Deadline)
	hard, _ := cipherwire.CanonicalTime(m.HardDeadline)
	if x != expected || le != nil || l != cipherwire.DefaultLimits("OUTPUT") || de != nil || !now.Before(deadline) || deadline.After(hard.Add(30*time.Minute)) {
		return cryptogateway.Binding{}, m, ErrScope
	}
	b, e := binding(o, "OPEN_CONTENT")
	return b, m, e
}
func canonical(value any) []byte { raw, _ := json.Marshal(value); return raw }
