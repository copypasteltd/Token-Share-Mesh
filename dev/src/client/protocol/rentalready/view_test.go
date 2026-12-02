package rentalready_test

// CODE_FIRST / NOT_RUN. Synthetic signed metadata, no actual hardware facts.
import (
	"encoding/json"
	"p11.local/compute/client/protocol/rentalaccess"
	rr "p11.local/compute/client/protocol/rentalready"
	"strings"
	"testing"
	"time"
)

func viewFixture(t testing.TB) rr.View {
	t.Helper()
	s, observer, device, signer, _ := probeFixture(t, strings.Repeat("a", 64))
	c := challenge(t, s, signer)
	r := reply(t, s, device, c)
	now := time.Now().UTC().Truncate(time.Microsecond)
	b, e := rr.Sign(s, observer, "observation_original", c, r, now, now)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(b)
	return rr.View{Profile: rr.ViewProfile, ID: b.Observation.ID, Session: c.Scope.Original.Session, Actor: c.Scope.Actor, Kind: "RENTAL_DEVICE_READY", Version: 2, State: "APPROVED", BundleDigest: rr.Digest(raw), Bundle: b, Source: s, ConnectionEvidence: "connection_evidence", ReadinessEvidence: "readiness_evidence", SourceCurrent: true, ValidUntil: timestampTest(r.PreparedUntil), SubmittedBy: s.Observer, ReviewedBy: "reviewer_original", Updated: now}
}
func timestampTest(s string) time.Time { t, _ := rentalaccess.ReadyTimestamp(s); return t }
func TestReadinessViewSignatureClosureAndExplicitAuthorityFields(t *testing.T) {
	v := viewFixture(t)
	raw, _ := json.Marshal(v)
	out, e := rr.DecodeView(raw)
	if e != nil || out != v {
		t.Fatal("original receipt", e)
	}
	var fields map[string]any
	_ = json.Unmarshal(raw, &fields)
	for _, name := range []string{"rental_started", "budget_released", "source_current"} {
		changed := map[string]any{}
		for k, x := range fields {
			changed[k] = x
		}
		delete(changed, name)
		b, _ := json.Marshal(changed)
		if _, e = rr.DecodeView(b); e == nil {
			t.Fatal("missing explicit authority field", name)
		}
	}
	for _, change := range []func(*rr.View){func(v *rr.View) { v.Started = true }, func(v *rr.View) { v.BudgetReleased = true }, func(v *rr.View) { v.Version = 3 }, func(v *rr.View) { v.BundleDigest = strings.Repeat("0", 64) }, func(v *rr.View) { v.ReviewedBy = v.Source.Observer }, func(v *rr.View) { v.ConnectionEvidence = v.ReadinessEvidence }, func(v *rr.View) { v.ValidUntil = v.ValidUntil.Add(time.Minute) }} {
		other := v
		change(&other)
		if other.Validate() == nil {
			t.Fatal("receipt lost original signature/state binding")
		}
	}
}
func TestReadinessDeviceWriteAndReceiptCannotStartOrBillRental(t *testing.T) {
	v := viewFixture(t)
	in, e := rr.DeviceReady(v)
	if e != nil {
		t.Fatal(e)
	}
	o := v.Bundle.Challenge.Scope.Original
	receipt := rentalaccess.SessionView{ID: o.Session, Order: o.Order, Seller: o.Seller, Device: o.Device, Version: in.Expected + 1, State: "READY_WAIT_BUYER", Environment: o.Environment, Budget: 500, Cleanup: "NOT_STARTED"}
	raw, _ := json.Marshal(receipt)
	if _, e = rr.DecodeDeviceReceipt(raw, v, in); e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"started", "usage", "wrong_version", "wrong_environment"} {
		r := receipt
		switch kind {
		case "started":
			now := time.Now()
			r.Started = &now
		case "usage":
			ms := int64(0)
			r.VerifiedMS = &ms
		case "wrong_version":
			r.Version++
		case "wrong_environment":
			r.Environment = "environment_other"
		}
		b, _ := json.Marshal(r)
		if _, e = rr.DecodeDeviceReceipt(b, v, in); e == nil {
			t.Fatal("device ready manufactured authority", kind)
		}
	}
	in.Readiness = "evidence_other"
	if _, e = rr.DecodeDeviceReceipt(raw, v, in); e == nil {
		t.Fatal("receipt rebound to another evidence pair")
	}
}
func TestReadinessHistoryIsReadableButRetiredSourceCannotCreateDeviceWrite(t *testing.T) {
	v := viewFixture(t)
	v.SourceCurrent = false
	if v.Validate() != nil {
		t.Fatal("source retirement rewrote original historical approval")
	}
	if _, e := rr.DeviceReady(v); e == nil {
		t.Fatal("retired source gained current device-ready intent")
	}
	v.SourceCurrent = true
	v.Version = 3
	v.State = "REVOKED"
	if v.Validate() != nil {
		t.Fatal("original revocation history unreadable")
	}
	if _, e := rr.DeviceReady(v); e == nil {
		t.Fatal("revoked record gained device-ready intent")
	}
}
