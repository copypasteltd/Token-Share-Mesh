package rentalavailability_test

// CODE_FIRST / NOT_RUN. All keys, control receipts and device facts synthetic.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	"strconv"
	"strings"
	"testing"
	"time"
)

func fixture(t testing.TB) (av.Report, ed25519.PrivateKey, *rentalaccess.Verifier) {
	t.Helper()
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{81}, 32))
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{82}, 32))
	t.Cleanup(func() { clear(platform); clear(key) })
	signer, e := rentalaccess.NewSigner("issuer_original", "platform_original", platform)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(signer.Close)
	pins, e := rentalaccess.NewVerifier(map[string]ed25519.PublicKey{"platform_original": platform.Public().(ed25519.PublicKey)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pins.Close)
	now := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	o := rentalaccess.CleanupScope{Session: "rental_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: "resource_original", Generation: "4", Environment: "environment_original", EnvironmentHash: strings.Repeat("a", 64), ExecutionManifestHash: strings.Repeat("b", 64)}
	claims := rentalaccess.Claims{Profile: rentalaccess.Profile, Issuer: "issuer_original", Subject: o.Buyer, Audience: o.Device, ID: "grant_original", Issued: now.Unix(), NotBefore: now.Unix(), Expires: now.Add(time.Minute).Unix(), Order: o.Order, Session: o.Session, Seller: o.Seller, Device: o.Device, Resource: o.Resource, Generation: o.Generation, Terms: "1", TermsHash: strings.Repeat("c", 64), Environment: o.Environment, EnvironmentHash: o.EnvironmentHash, Manifest: "manifest_original", ManifestHash: o.ExecutionManifestHash, Scopes: []string{"INVOKE"}, HardDeadline: now.Add(time.Minute).Format(time.RFC3339Nano), Mode: "GPU_RENTAL", Privacy: "STANDARD"}
	token, e := signer.Issue(claims, now)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(token.Close)
	control, e := signer.SignControl(token.Metadata(), 1, "ALLOW", now, now.Add(45*time.Second))
	if e != nil {
		t.Fatal(e)
	}
	r := av.Report{ID: "interval_original", Scope: o, Local: "7", PhysicalHash: strings.Repeat("d", 64), ApprovalHash: strings.Repeat("e", 64), Capture: "capture_original", Sequence: "1", PreviousHash: strings.Repeat("0", 64), Begins: now.Add(time.Second).Format(time.RFC3339Nano), Ends: now.Add(2 * time.Second).Format(time.RFC3339Nano), MonotonicBeginUS: "1000000", MonotonicEndUS: "2000000", Samples: 6, MaximumGapUS: 200000, Control: control}
	r, e = av.Sign(key, r)
	if e != nil {
		t.Fatal(e)
	}
	return r, key, pins
}
func TestCandidateSignatureAuthenticatesAllOriginalFieldsNotJSONLayout(t *testing.T) {
	r, key, pins := fixture(t)
	if r.Verify(key.Public().(ed25519.PublicKey), pins) != nil {
		t.Fatal("original signatures")
	}
	raw, _ := json.MarshalIndent(r, "", " ")
	decoded, e := av.Decode(raw)
	if e != nil || decoded != r {
		t.Fatal("layout changed original report", e)
	}
	message, e := r.Message()
	if e != nil || message[len(message)-1] != '\n' || bytes.Contains(message, []byte("{")) {
		t.Fatal("fixed domain transcript", e)
	}
	changes := []func(*av.Report){func(x *av.Report) { x.Scope.Buyer = "buyer_other" }, func(x *av.Report) { x.Scope.Generation = "5" }, func(x *av.Report) { x.Local = "8" }, func(x *av.Report) { x.PhysicalHash = strings.Repeat("f", 64) }, func(x *av.Report) { x.ApprovalHash = strings.Repeat("f", 64) }, func(x *av.Report) { x.Capture = "capture_other" }, func(x *av.Report) { x.Sequence = "2" }, func(x *av.Report) { x.PreviousHash = strings.Repeat("f", 64) }, func(x *av.Report) { x.Samples = 7 }, func(x *av.Report) { x.MaximumGapUS = 250000 }, func(x *av.Report) { x.Control.Sequence = "2" }}
	for i, change := range changes {
		other := r
		change(&other)
		if other.Verify(key.Public().(ed25519.PublicKey), pins) == nil {
			t.Fatal("changed signed field", i)
		}
	}
	clone, e := pins.Clone()
	if e != nil {
		t.Fatal(e)
	}
	defer clone.Close()
	pins.Close()
	if r.Verify(key.Public().(ed25519.PublicKey), clone) != nil {
		t.Fatal("retained public pins borrowed parent lifetime")
	}
	if r.Verify(key.Public().(ed25519.PublicKey), pins) == nil {
		t.Fatal("closed pins restored authority")
	}
}
func TestCandidateRejectsBadCounterClockBoundsAndSignatureAliases(t *testing.T) {
	r, key, _ := fixture(t)
	for _, change := range []func(*av.Report){func(x *av.Report) { x.Sequence = "01" }, func(x *av.Report) { x.Sequence = "65537" }, func(x *av.Report) { x.Local = "9223372036854775808" }, func(x *av.Report) { x.MonotonicEndUS = "1000000" }, func(x *av.Report) { x.MonotonicEndUS = "2010000" }, func(x *av.Report) { x.MaximumGapUS = 1000001 }, func(x *av.Report) { x.Samples = 1 }, func(x *av.Report) { x.Samples = 129 }, func(x *av.Report) { x.Ends = x.Begins }, func(x *av.Report) { x.Begins = strings.Replace(x.Begins, "Z", "+00:00", 1) }, func(x *av.Report) { x.Control.Decision = "STOP" }} {
		x := r
		change(&x)
		if _, e := x.Message(); e == nil {
			t.Fatal("bad candidate shape admitted")
		}
	}
	raw, _ := json.Marshal(r)
	for _, body := range [][]byte{append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"sequence":"1"}`)...), append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"billable_confirmed":true}`)...)} {
		if _, e := av.Decode(body); e == nil {
			t.Fatal("ambiguous report accepted")
		}
	}
	corrupt := bytes.Clone(key)
	corrupt[63] ^= 1
	if _, e := av.Sign(corrupt, r); e == nil {
		t.Fatal("inconsistent private/public key accepted")
	}
	r.Signature += "="
	raw, _ = json.Marshal(r)
	if _, e := av.Decode(raw); e == nil {
		t.Fatal("padded signature alias accepted")
	}
}
func TestCandidateChainNeverFillsGapsOrRewindsScopeAndClock(t *testing.T) {
	r, key, _ := fixture(t)
	b := r
	b.ID = "interval_second"
	b.Sequence = "2"
	raw, _ := json.Marshal(r)
	b.PreviousHash = av.Digest(raw)
	b.Begins = "2026-11-07T12:00:05Z"
	b.Ends = "2026-11-07T12:00:06Z"
	b.MonotonicBeginUS = "5000000"
	b.MonotonicEndUS = "6000000"
	b, e := av.Sign(key, b)
	if e != nil || !av.Follows(&r, b) || !av.Follows(nil, r) {
		t.Fatal("original gap-preserving chain", e)
	}
	for _, change := range []func(*av.Report){func(x *av.Report) { x.PreviousHash = strings.Repeat("0", 64) }, func(x *av.Report) { x.Sequence = "3" }, func(x *av.Report) { x.Scope.Resource = "resource_other" }, func(x *av.Report) { x.MonotonicBeginUS = "2000000"; x.MonotonicEndUS = "3000000" }, func(x *av.Report) { x.Begins = r.Begins; x.Ends = r.Ends }} {
		x := b
		change(&x)
		if av.Follows(&r, x) {
			t.Fatal("changed chain original admitted")
		}
	}
	b.Capture = "capture_new"
	b.MonotonicBeginUS = "0"
	b.MonotonicEndUS = "1000000"
	b, e = av.Sign(key, b)
	if e != nil || !av.Follows(&r, b) {
		t.Fatal("new capture origin was mistaken for remote generation rewind", e)
	}
}
func TestCandidateReceiptCannotClaimBillableTimeOrReleaseBudget(t *testing.T) {
	r, _, _ := fixture(t)
	body, _ := json.Marshal(r)
	v := av.Receipt{Profile: av.ReceiptProfile, ID: r.ID, Session: r.Scope.Session, Sequence: r.Sequence, ReportHash: av.Digest(body), State: "CLAIMED", Received: r.Ends}
	raw, _ := json.Marshal(v)
	if _, e := av.DecodeReceipt(raw, r); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"billable_confirmed", "budget_released", "received_at", "report_sha256"} {
		var obj map[string]any
		_ = json.Unmarshal(raw, &obj)
		delete(obj, name)
		b, _ := json.Marshal(obj)
		if _, e := av.DecodeReceipt(b, r); e == nil {
			t.Fatal("missing original authority field", name)
		}
	}
	v.Billable = true
	bad, _ := json.Marshal(v)
	if _, e := av.DecodeReceipt(bad, r); e == nil {
		t.Fatal("candidate receipt gained billing authority")
	}
	v.Billable = false
	v.BudgetReleased = true
	bad, _ = json.Marshal(v)
	if _, e := av.DecodeReceipt(bad, r); e == nil {
		t.Fatal("candidate released budget")
	}
}
func FuzzCandidateSignedCodecAndScopeIntegrity(f *testing.F) {
	f.Add(uint64(0), uint16(0), uint8(0))
	f.Add(^uint64(0), uint16(65535), uint8(9))
	f.Fuzz(func(t *testing.T, seed uint64, length uint16, changed uint8) {
		r, key, pins := fixture(t)
		beginUS := int64(seed % 2000000)
		durationUS := int64(1000) + int64(length)%999000
		r.Begins = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC).Add(time.Duration(beginUS) * time.Microsecond).Format(time.RFC3339Nano)
		r.Ends = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC).Add(time.Duration(beginUS+durationUS) * time.Microsecond).Format(time.RFC3339Nano)
		r.MonotonicBeginUS = strconv.FormatInt(beginUS, 10)
		r.MonotonicEndUS = strconv.FormatInt(beginUS+durationUS, 10)
		r.Samples = 2
		r.MaximumGapUS = durationUS
		r, e := av.Sign(key, r)
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := json.Marshal(r)
		got, e := av.Decode(raw)
		if e != nil || got != r || got.Verify(key.Public().(ed25519.PublicKey), pins) != nil {
			t.Fatal("signed roundtrip lost original tuple", e)
		}
		got.Scope.Buyer = "buyer_changed_" + strconv.Itoa(int(changed))
		if got.VerifyDevice(key.Public().(ed25519.PublicKey)) == nil {
			t.Fatal("validly shaped scope mutation kept signature authority")
		}
	})
}
