package devicecontrol

import (
	"bytes"
	"crypto/ed25519"
	"p11.local/compute/client/protocol/blindexecution"
	"testing"
)

func TestDeviceOriginalBlindClaimUsesSeparateExactBodyAndKey(t *testing.T) {
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{89}, 32))
	c, e := NewClient("http://127.0.0.1:4188", "device_original", key)
	clear(key)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	in := LeaseClaim{Device: "device_original", Capability: "capability_original", ClaimKey: "claim_original", Version: 1}
	p, e := c.PrepareBlindClaim(in)
	if e != nil || p.binding.URI != "/v1/p11/runner/blind-leases/claim" || p.binding.IdempotencyKey != in.ClaimKey {
		t.Fatal(p.binding, e)
	}
	in.Device = "device_other"
	if _, e = c.PrepareBlindClaim(in); e == nil {
		t.Fatal("another device was signed")
	}
}
func TestDeviceBlindReportKeepsLeaseSequenceAndDoesNotBecomeT1(t *testing.T) {
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{90}, 32))
	c, e := NewClient("http://127.0.0.1:4188", "device_original", key)
	clear(key)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	r := blindexecution.Report{Lease: "lease_original", Revision: 1, Sequence: "1", LocalGeneration: "1", Phase: "RUNNING"}
	p, e := c.PrepareBlindReport(r, "report_original")
	if e != nil || p.binding.URI != "/v1/p11/runner/blind-leases/lease_original/reports" {
		t.Fatal(p.binding, e)
	}
	r.Sequence = "00"
	if _, e = c.PrepareBlindReport(r, "report_original"); e == nil {
		t.Fatal("noncanonical progress signed")
	}
}
