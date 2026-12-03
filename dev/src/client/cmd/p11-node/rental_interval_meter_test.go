package main

// CODE_FIRST / NOT_RUN. Synthetic independent records and local files only.
import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func meterCLIFixture(t *testing.T) ([]string, []byte, string, rm.Source, av.Report) {
	t.Helper()
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{101}, 32))
	device := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{102}, 32))
	meter := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{103}, 32))
	t.Cleanup(func() { clear(platform); clear(device); clear(meter) })
	now := time.Now().UTC().Truncate(time.Microsecond)
	scope := rentalaccess.CleanupScope{Session: "session_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: "resource_original", Generation: "4", Environment: "environment_original", EnvironmentHash: strings.Repeat("a", 64), ExecutionManifestHash: strings.Repeat("b", 64)}
	signer, e := rentalaccess.NewSigner("issuer_original", "platform_original", platform)
	if e != nil {
		t.Fatal(e)
	}
	defer signer.Close()
	token, e := signer.Issue(rentalaccess.Claims{Profile: rentalaccess.Profile, Issuer: "issuer_original", Subject: scope.Buyer, Audience: scope.Device, ID: "grant_original", Issued: now.Unix(), NotBefore: now.Unix(), Expires: now.Add(time.Minute).Unix(), Order: scope.Order, Session: scope.Session, Seller: scope.Seller, Device: scope.Device, Resource: scope.Resource, Generation: scope.Generation, Terms: "1", TermsHash: strings.Repeat("c", 64), Environment: scope.Environment, EnvironmentHash: scope.EnvironmentHash, Manifest: "manifest_original", ManifestHash: scope.ExecutionManifestHash, Scopes: []string{"INVOKE"}, HardDeadline: now.Add(time.Minute).Format(time.RFC3339Nano), Mode: "GPU_RENTAL", Privacy: "STANDARD"}, now)
	if e != nil {
		t.Fatal(e)
	}
	defer token.Close()
	control, e := signer.SignControl(token.Metadata(), 1, "ALLOW", now, now.Add(45*time.Second))
	if e != nil {
		t.Fatal(e)
	}
	r, e := av.Sign(device, av.Report{ID: "interval_original", Scope: scope, Local: "1", PhysicalHash: strings.Repeat("d", 64), ApprovalHash: strings.Repeat("e", 64), Capture: "capture_original", Sequence: "1", PreviousHash: strings.Repeat("0", 64), Begins: now.Add(time.Second).Format(time.RFC3339Nano), Ends: now.Add(2 * time.Second).Format(time.RFC3339Nano), MonotonicBeginUS: "1000000", MonotonicEndUS: "2000000", Samples: 6, MaximumGapUS: 200000, Control: control})
	if e != nil {
		t.Fatal(e)
	}
	source := rm.Source{Profile: rm.SourceProfile, ID: "source_original", KeyID: "meter_original", Authority: "authority_original", Reviewer: "reviewer_original", Evidence: "evidence_original", PublicKey: base64.RawURLEncoding.EncodeToString(meter.Public().(ed25519.PublicKey)), DevicePublicKey: base64.RawURLEncoding.EncodeToString(device.Public().(ed25519.PublicKey)), Resource: scope.Resource, PhysicalHash: r.PhysicalHash, EnvironmentHash: scope.EnvironmentHash, Method: rm.Method, ValidFrom: now.Add(-time.Minute).Format(time.RFC3339Nano), ValidUntil: now.Add(time.Hour).Format(time.RFC3339Nano)}
	approval, _ := json.Marshal(source.ApprovalScope())
	source.EvidenceHash = av.Digest(approval)
	reportRaw, _ := json.Marshal(r)
	m := rm.Measurement{Profile: rm.MeasurementProfile, ID: "record_original", Authority: source.Authority, Interval: r.ID, ReportHash: av.Digest(reportRaw), Recorded: r.Ends, Segments: []rm.MeasurementSegment{{Segment: rm.Segment{Begins: r.Begins, Ends: r.Ends, State: "AVAILABLE"}, Owner: "ORIGINAL_OWNER_VERIFIED", OwnerRecord: "owner_original", OwnerHash: strings.Repeat("1", 64), Endpoint: "BOUNDED_ENDPOINT_AVAILABLE", EndpointRecord: "endpoint_original", EndpointHash: strings.Repeat("2", 64)}}}
	input, _ := json.Marshal(map[string]any{"verification_id": "verification_original", "independent_record": m})
	root := t.TempDir()
	write := func(name string, v any) string {
		raw, _ := json.Marshal(v)
		path := filepath.Join(root, name)
		if e := os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
		return path
	}
	src := write("source.json", source)
	key := write("signer.json", map[string]string{"profile_id": "P11_RENTAL_INTERVAL_METER_SIGNER_1", "source_id": source.ID, "key_id": source.KeyID, "private_key": base64.RawURLEncoding.EncodeToString(meter)})
	pins := write("pins.json", map[string]any{"profile_id": "P11_RENTAL_VERIFIERS_1", "issuer_id": "issuer_original", "keys": map[string]string{"platform_original": base64.RawURLEncoding.EncodeToString(platform.Public().(ed25519.PublicKey))}})
	candidate := write("candidate.json", r)
	out := filepath.Join(root, "interval.json")
	return []string{"-source", src, "-signer", key, "-pins", pins, "-candidate", candidate, "-output", out, "-confirm-independent-records"}, input, out, source, r
}
func TestIndependentIntervalCLIRequiresExplicitConfirmationBeforeSigning(t *testing.T) {
	args, input, path, _, _ := meterCLIFixture(t)
	var output, diagnostic bytes.Buffer
	if manageIntervalMeter(context.Background(), args[:len(args)-1], bytes.NewReader(input), &output, &diagnostic) == 0 {
		t.Fatal("signed without explicit independent record confirmation")
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("created output before explicit confirmation")
	}
}
func TestIndependentIntervalCLIProducesExactNewBundleWithoutSubmitting(t *testing.T) {
	args, input, path, source, candidate := meterCLIFixture(t)
	var output, diagnostic bytes.Buffer
	if manageIntervalMeter(context.Background(), args, bytes.NewReader(input), &output, &diagnostic) != 0 {
		t.Fatal(diagnostic.String())
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	bundle, e := rm.DecodeBundle(raw)
	if e != nil || bundle.Verify(source, candidate) != nil {
		t.Fatal("original bundle differs", e)
	}
	if strings.Contains(output.String(), "private_key") || !strings.Contains(output.String(), `"submitted":false`) {
		t.Fatal("secret or authority escaped")
	}
	output.Reset()
	if manageIntervalMeter(context.Background(), args, bytes.NewReader(input), &output, &diagnostic) == 0 {
		t.Fatal("existing signed output overwritten")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(raw, after) {
		t.Fatal("existing output bytes changed")
	}
}
func TestIndependentIntervalCLIRejectsWrongOriginalRecordAndCancelledContext(t *testing.T) {
	args, input, path, _, _ := meterCLIFixture(t)
	changed := bytes.Replace(input, []byte("authority_original"), []byte("authority_other"), 1)
	var output, diagnostic bytes.Buffer
	if manageIntervalMeter(context.Background(), args, bytes.NewReader(changed), &output, &diagnostic) == 0 {
		t.Fatal("different record authority signed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if manageIntervalMeter(ctx, args, bytes.NewReader(input), &output, &diagnostic) == 0 {
		t.Fatal("cancelled sign accepted")
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("refused record produced output")
	}
}
func TestIndependentIntervalCLIRejectsOutputAliasingPublicSource(t *testing.T) {
	args, input, _, _, _ := meterCLIFixture(t)
	for i := range args {
		if args[i] == "-output" {
			args[i+1] = args[1]
		}
	}
	before, _ := os.ReadFile(args[1])
	var output, diagnostic bytes.Buffer
	if manageIntervalMeter(context.Background(), args, bytes.NewReader(input), &output, &diagnostic) == 0 {
		t.Fatal("output alias accepted")
	}
	after, _ := os.ReadFile(args[1])
	if !bytes.Equal(before, after) {
		t.Fatal("source file overwritten")
	}
}
