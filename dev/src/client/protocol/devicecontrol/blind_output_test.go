package devicecontrol

import (
	"bytes"
	"crypto/ed25519"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"testing"
)

func TestDeviceBlindOutputReservationKeepsOriginalKeyAndSeparateRoute(t *testing.T) {
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{91}, 32))
	c, err := NewClient("http://127.0.0.1:4188", "device_original", key)
	clear(key)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p, err := c.PrepareBlindOutputReservation("call_original", "reservation_original")
	if err != nil || p.binding.URI != "/v1/p11/blind-calls/call_original/delivery" || p.binding.IdempotencyKey != "reservation_original" || string(p.body) != "{}" {
		t.Fatal("reservation command changed", p.binding, err)
	}
	if _, err = c.PrepareBlindOutputReservation("../other", "reservation_original"); err == nil {
		t.Fatal("unbound path signed")
	}
}
func TestDeviceBlindOutputParserCannotRetargetOriginalPublicDelivery(t *testing.T) {
	v := blinddelivery.View{Profile: blinddelivery.Profile, ID: "delivery_original", Call: "call_original", Lease: "lease_original", State: "RESERVED", Output: blindwire.Object{Call: "call_original", Context: cipherwire.Context{Job: "call_original", Purpose: "OUTPUT", Delivery: "delivery_original"}}}
	raw, _ := canonicaljson.Encode(v, 65536)
	if _, err := ParseBlindOutput(Reply{Status: 201, Body: raw}, "call_original"); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseBlindOutput(Reply{Status: 201, Body: raw}, "call_other"); err == nil {
		t.Fatal("different call accepted")
	}
}
