package rentalmeter_test

// CODE_FIRST / NOT_RUN. Synthetic original signatures/records only; no physical
// measurement, independent qualification, accepted bill or channel funds proof.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
)

func meterFixture(t testing.TB) (rm.Source, av.Report, rm.Bundle, ed25519.PrivateKey, *rentalaccess.Verifier) {
	t.Helper()
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{91}, 32))
	device := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{92}, 32))
	meter := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{93}, 32))
	t.Cleanup(func() { clear(platform); clear(device); clear(meter) })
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
	at := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	o := rentalaccess.CleanupScope{Session: "rental_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: "resource_original", Generation: "4", Environment: "environment_original", EnvironmentHash: strings.Repeat("a", 64), ExecutionManifestHash: strings.Repeat("b", 64)}
	claims := rentalaccess.Claims{Profile: rentalaccess.Profile, Issuer: "issuer_original", Subject: o.Buyer, Audience: o.Device, ID: "grant_original", Issued: at.Unix(), NotBefore: at.Unix(), Expires: at.Add(time.Minute).Unix(), Order: o.Order, Session: o.Session, Seller: o.Seller, Device: o.Device, Resource: o.Resource, Generation: o.Generation, Terms: "1", TermsHash: strings.Repeat("c", 64), Environment: o.Environment, EnvironmentHash: o.EnvironmentHash, Manifest: "manifest_original", ManifestHash: o.ExecutionManifestHash, Scopes: []string{"INVOKE"}, HardDeadline: at.Add(time.Minute).Format(time.RFC3339Nano), Mode: "GPU_RENTAL", Privacy: "STANDARD"}
	token, e := signer.Issue(claims, at)
	if e != nil {
		t.Fatal(e)
	}
	defer token.Close()
	control, e := signer.SignControl(token.Metadata(), 1, "ALLOW", at, at.Add(45*time.Second))
	if e != nil {
		t.Fatal(e)
	}
	r, e := av.Sign(device, av.Report{ID: "interval_original", Scope: o, Local: "7", PhysicalHash: strings.Repeat("d", 64), ApprovalHash: strings.Repeat("e", 64), Capture: "capture_original", Sequence: "1", PreviousHash: strings.Repeat("0", 64), Begins: at.Add(time.Second).Format(time.RFC3339Nano), Ends: at.Add(2 * time.Second).Format(time.RFC3339Nano), MonotonicBeginUS: "1000000", MonotonicEndUS: "2000000", Samples: 6, MaximumGapUS: 200000, Control: control})
	if e != nil {
		t.Fatal(e)
	}
	src := rm.Source{Profile: rm.SourceProfile, ID: "source_original", KeyID: "meter_key_original", Authority: "authority_original", Reviewer: "reviewer_original", Evidence: "evidence_original", PublicKey: base64.RawURLEncoding.EncodeToString(meter.Public().(ed25519.PublicKey)), DevicePublicKey: base64.RawURLEncoding.EncodeToString(device.Public().(ed25519.PublicKey)), Resource: o.Resource, PhysicalHash: r.PhysicalHash, EnvironmentHash: o.EnvironmentHash, Method: rm.Method, ValidFrom: at.Add(-time.Hour).Format(time.RFC3339Nano), ValidUntil: at.Add(time.Hour).Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(src.ApprovalScope())
	src.EvidenceHash = av.Digest(raw)
	mid := at.Add(1500 * time.Millisecond).Format(time.RFC3339Nano)
	m := rm.Measurement{Profile: rm.MeasurementProfile, ID: "record_original", Authority: src.Authority, Interval: r.ID, ReportHash: reportHash(r), Recorded: r.Ends, Segments: []rm.MeasurementSegment{{Segment: rm.Segment{Begins: r.Begins, Ends: mid, State: "AVAILABLE"}, Owner: "ORIGINAL_OWNER_VERIFIED", OwnerRecord: "owner_original", OwnerHash: strings.Repeat("1", 64), Endpoint: "BOUNDED_ENDPOINT_AVAILABLE", EndpointRecord: "endpoint_original", EndpointHash: strings.Repeat("2", 64)}, {Segment: rm.Segment{Begins: mid, Ends: r.Ends, State: "FAULT"}, Owner: "ORIGINAL_OWNER_VERIFIED", OwnerRecord: "owner_second", OwnerHash: strings.Repeat("3", 64), Endpoint: "ENDPOINT_UNAVAILABLE", EndpointRecord: "endpoint_second", EndpointHash: strings.Repeat("4", 64)}}}
	raw, _ = json.Marshal(m)
	s := rm.Statement{ID: "verification_original", Scope: o, Interval: r.ID, ReportHash: m.ReportHash, Record: m.ID, RecordHash: av.Digest(raw), Recorded: m.Recorded, Segments: []rm.Segment{m.Segments[0].Segment, m.Segments[1].Segment}}
	signed, e := rm.Sign(meter, src, r, pins, s)
	if e != nil {
		t.Fatal(e)
	}
	b := rm.Bundle{Statement: signed, Measurement: m}
	if e = b.Verify(src, r); e != nil {
		t.Fatal(e)
	}
	return src, r, b, meter, pins
}
func reportHash(r av.Report) string { raw, _ := json.Marshal(r); return av.Digest(raw) }
func cloneBundle(b rm.Bundle) rm.Bundle {
	b.Statement.Segments = append([]rm.Segment(nil), b.Statement.Segments...)
	b.Measurement.Segments = append([]rm.MeasurementSegment(nil), b.Measurement.Segments...)
	return b
}
func TestIndependentMeterSignatureBindsOriginalCandidateRecordAndEveryScopeField(t *testing.T) {
	src, r, b, _, _ := meterFixture(t)
	raw, _ := json.MarshalIndent(b, "", " ")
	decoded, e := rm.DecodeBundle(raw)
	if e != nil || decoded.Verify(src, r) != nil {
		t.Fatal("layout changed signed identity", e)
	}
	message, e := b.Statement.Message()
	if e != nil || message[len(message)-1] != '\n' || bytes.Contains(message, []byte("{")) {
		t.Fatal("fixed signature domain", e)
	}
	for _, change := range []func(*rm.Bundle){func(x *rm.Bundle) { x.Statement.Scope.Buyer = "buyer_other" }, func(x *rm.Bundle) { x.Statement.Scope.Generation = "5" }, func(x *rm.Bundle) { x.Statement.Interval = "interval_other" }, func(x *rm.Bundle) { x.Statement.ReportHash = strings.Repeat("f", 64) }, func(x *rm.Bundle) { x.Statement.RecordHash = strings.Repeat("f", 64) }, func(x *rm.Bundle) { x.Statement.Segments[0].State = "UNKNOWN" }, func(x *rm.Bundle) { x.Measurement.Segments[0].OwnerHash = strings.Repeat("f", 64) }} {
		x := cloneBundle(b)
		change(&x)
		if x.Verify(src, r) == nil {
			t.Fatal("changed signed original bound")
		}
	}
	changed := r
	changed.Local = "8"
	if b.Verify(src, changed) == nil {
		t.Fatal("changed candidate accepted")
	}
}
func TestIndependentMeterRequiresExactApprovalScopeAndDistinctKeyPurposes(t *testing.T) {
	src, _, _, _, _ := meterFixture(t)
	for _, change := range []func(*rm.Source){func(x *rm.Source) { x.Authority = x.Reviewer }, func(x *rm.Source) { x.PublicKey = x.DevicePublicKey }, func(x *rm.Source) { x.Resource = "resource_other" }, func(x *rm.Source) { x.EvidenceHash = strings.Repeat("0", 64) }, func(x *rm.Source) { x.ValidUntil = "2028-11-07T12:00:00Z" }, func(x *rm.Source) { x.ValidFrom = "2026-11-07T11:00:00+00:00" }} {
		other := src
		change(&other)
		if other.Validate() == nil {
			t.Fatal("unapproved/aliased source accepted")
		}
	}
	src.Evidence = "other_evidence"
	if src.Validate() != nil {
		t.Fatal("approval reference should not create circular hash")
	}
}
func TestIndependentMeterPartitionCannotFillGapOverlapOrUndeclaredTail(t *testing.T) {
	src, r, b, key, pins := meterFixture(t)
	for _, change := range []func(*rm.Statement){func(x *rm.Statement) { x.Segments[0].Ends = x.Segments[0].Begins }, func(x *rm.Statement) { x.Segments[1].Begins = "2026-11-07T12:00:01.6Z" }, func(x *rm.Statement) { x.Segments[1].Ends = "2026-11-07T12:00:01.9Z" }, func(x *rm.Statement) { x.Segments[1].State = x.Segments[0].State }, func(x *rm.Statement) { x.Recorded = "2026-11-07T12:00:01Z" }, func(x *rm.Statement) { x.Segments = append(x.Segments, x.Segments...) }} {
		x := cloneBundle(b).Statement
		change(&x)
		if _, e := rm.Sign(key, src, r, pins, x); e == nil {
			t.Fatal("unbounded/incomplete partition signed")
		}
	}
}
func TestIndependentRecordOutcomesCannotClaimUnknownOrFaultAsAvailable(t *testing.T) {
	src, r, b, key, pins := meterFixture(t)
	x := cloneBundle(b)
	x.Measurement.Segments[0].Owner = "UNRESOLVED"
	raw, _ := json.Marshal(x.Measurement)
	x.Statement.RecordHash = av.Digest(raw)
	signed, e := rm.Sign(key, src, r, pins, x.Statement)
	x.Statement = signed
	if e != nil {
		t.Fatal(e)
	}
	if x.Verify(src, r) == nil {
		t.Fatal("independent UNKNOWN promoted to AVAILABLE")
	}
	x = cloneBundle(b)
	x.Measurement.Segments[1].OwnerRecord = x.Measurement.Segments[0].OwnerRecord
	raw, _ = json.Marshal(x.Measurement)
	x.Statement.RecordHash = av.Digest(raw)
	x.Statement, e = rm.Sign(key, src, r, pins, x.Statement)
	if e != nil {
		t.Fatal(e)
	}
	if x.Verify(src, r) == nil {
		t.Fatal("one physical record duplicated across segments")
	}
}
func TestIndependentMeterStrictDecodeRejectsAliasesDuplicateKeysAndUnknownAuthorityFields(t *testing.T) {
	_, _, b, _, _ := meterFixture(t)
	raw, _ := json.Marshal(b)
	for _, bad := range [][]byte{append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"budget_released":true}`)...), bytes.Replace(raw, []byte(`"verification_id":`), []byte(`"Verification_ID":`), 1), bytes.Replace(raw, []byte(`"verification_id":"verification_original"`), []byte(`"verification_id":"verification_original","verification_id":"verification_original"`), 1)} {
		if _, e := rm.DecodeBundle(bad); e == nil {
			t.Fatal("ambiguous control DTO accepted")
		}
	}
	b.Statement.Signature += "="
	raw, _ = json.Marshal(b)
	if _, e := rm.DecodeBundle(raw); e == nil {
		t.Fatal("signature padding alias accepted")
	}
}
func TestIndependentMeterViewCannotAcceptBillOrReleaseBudgetAndRequiresReviewIdentity(t *testing.T) {
	src, r, b, _, _ := meterFixture(t)
	raw, _ := json.Marshal(b)
	v := rm.View{Profile: rm.ViewProfile, ID: b.Statement.ID, Session: r.Scope.Session, Interval: r.ID, Version: 1, State: "PENDING", BundleHash: av.Digest(raw), Bundle: b, Candidate: r, Source: src, SourceCurrent: true, SubmittedBy: src.Authority, Updated: time.Date(2026, 11, 7, 12, 0, 2, 0, time.UTC)}
	if v.Validate() != nil {
		t.Fatal("original pending view")
	}
	for _, change := range []func(*rm.View){func(x *rm.View) { x.BuyerAccepted = true }, func(x *rm.View) { x.BudgetReleased = true }, func(x *rm.View) { x.Version = 2; x.State = "APPROVED"; x.ReviewedBy = src.Authority }, func(x *rm.View) { x.Version = 4; x.State = "REVOKED"; x.ReviewedBy = src.Reviewer }, func(x *rm.View) { x.Updated = x.Updated.Add(time.Nanosecond) }} {
		other := v
		change(&other)
		if other.Validate() == nil {
			t.Fatal("invalid review/authority view accepted")
		}
	}
	wire, _ := json.Marshal(v)
	wire = bytes.Replace(wire, []byte(`,"buyer_accepted":false`), nil, 1)
	if _, e := rm.DecodeView(wire); e == nil {
		t.Fatal("missing explicit false accepted")
	}
}
func FuzzIndependentMeterDecodeRoundTrip(f *testing.F) {
	src, r, b, _, _ := meterFixture(f)
	raw, _ := json.Marshal(b)
	f.Add(raw)
	f.Add([]byte("null"))
	f.Fuzz(func(t *testing.T, input []byte) {
		x, e := rm.DecodeBundle(input)
		if e != nil {
			return
		}
		wire, e := json.Marshal(x)
		if e != nil {
			t.Fatal(e)
		}
		y, e := rm.DecodeBundle(wire)
		if e != nil {
			t.Fatal(e)
		}
		if (x.Verify(src, r) == nil) != (y.Verify(src, r) == nil) {
			t.Fatal("canonical round trip changed authority")
		}
	})
}
