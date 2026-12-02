package main

// SOURCE_ONLY / NOT_RUN. Offline manual-record signing never probes hardware.
import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
	ri "p11.local/compute/client/protocol/rentalinspection"
)

func inspectionCLIFixture(t *testing.T) ([]string, []byte, ri.Source, string) {
	t.Helper()
	dir := t.TempDir()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{39}, 32))
	defer clear(key)
	now := time.Now().UTC().Truncate(time.Microsecond)
	source := ri.Source{Profile: ri.SourceProfile, ID: "source_original", KeyID: "key_original", Observer: "observer_original", ApprovedBy: "provisioner_original", ApprovalDigest: strings.Repeat("d", 64), PublicKey: base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)), Resource: "resource_original", EnvironmentHash: strings.Repeat("a", 64), Method: ri.Method, ValidFrom: now.Add(-time.Hour).Format(time.RFC3339Nano), ValidUntil: now.Add(2 * time.Hour).Format(time.RFC3339Nano)}
	sourceFile, signerFile, destination := filepath.Join(dir, "source.json"), filepath.Join(dir, "signer.json"), filepath.Join(dir, "inspection.json")
	write := func(path string, v any) {
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(sourceFile, source)
	write(signerFile, map[string]string{"profile_id": "P11_RENTAL_INSPECTION_SIGNER_1", "source_id": source.ID, "key_id": source.KeyID, "private_key": base64.RawURLEncoding.EncodeToString(key)})
	scope := ri.Scope{Original: rentalaccess.CleanupScope{Session: "session_original", Order: "order_original", Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: source.Resource, Generation: "7", Environment: "environment_original", EnvironmentHash: source.EnvironmentHash, ExecutionManifestHash: strings.Repeat("b", 64)}, Report: "report_original", ReportDigest: strings.Repeat("c", 64), CleanupHash: strings.Repeat("e", 64), ReportedAt: now.Add(-time.Minute).Format(time.RFC3339Nano)}
	in := map[string]any{"inspection_id": "inspection_original", "evidence_type": "RENTAL_WORK_STOPPED", "scope": scope, "observed_at": now.Format(time.RFC3339Nano), "valid_until": now.Add(20 * time.Minute).Format(time.RFC3339Nano), "checks": []map[string]string{{"check_code": "ORIGINAL_REQUESTS_JOINED", "outcome": "CONFIRMED_CLEAR", "physical_record_ref": "physical_stopped"}, {"check_code": "FUTURE_STARTS_REVOKED", "outcome": "CONFIRMED_CLEAR", "physical_record_ref": "physical_revoked"}}}
	raw, _ := json.Marshal(in)
	return []string{"-source", sourceFile, "-signer", signerFile, "-output", destination, "-confirm-manual-observations"}, raw, source, destination
}
func TestManualInspectionCLIRequiresConfirmationAndKeepsNoAutomaticNetworkOrApproval(t *testing.T) {
	args, raw, source, path := inspectionCLIFixture(t)
	var output, diagnostic bytes.Buffer
	if code := manageInspection(context.Background(), args[:len(args)-1], bytes.NewReader(raw), &output, &diagnostic); code == 0 {
		t.Fatal("unconfirmed human observations signed")
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("unconfirmed command wrote output")
	}
	output.Reset()
	diagnostic.Reset()
	if code := manageInspection(context.Background(), args, bytes.NewReader(raw), &output, &diagnostic); code != 0 {
		t.Fatal("offline signing", code)
	}
	wire, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	bundle, e := ri.Decode(wire)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = bundle.Verify(source); e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(output.Bytes(), []byte("private_key")) || bytes.Contains(output.Bytes(), []byte("witnesses_utf8")) || !bytes.Contains(output.Bytes(), []byte("MANUAL_RECORD_ONLY_NOT_HARDWARE_ATTESTATION_OR_APPROVAL")) {
		t.Fatal("CLI output leaked key or claimed proof/approval")
	}
	original := bytes.Clone(wire)
	if code := manageInspection(context.Background(), args, bytes.NewReader(raw), &output, &diagnostic); code == 0 {
		t.Fatal("overwrote existing signed inspection")
	}
	wire, _ = os.ReadFile(path)
	if !bytes.Equal(wire, original) {
		t.Fatal("original signed file changed")
	}
}
func TestManualInspectionCLIRejectsWrongCheckScopePrivateFieldsAndCancelledInput(t *testing.T) {
	for _, field := range []string{"private_key", "check_code", "scope"} {
		args, raw, _, path := inspectionCLIFixture(t)
		var v map[string]any
		_ = json.Unmarshal(raw, &v)
		switch field {
		case "private_key":
			v[field] = "secret"
		case "check_code":
			v["checks"].([]any)[0].(map[string]any)["check_code"] = "ARBITRARY_CHECK"
		case "scope":
			v["scope"].(map[string]any)["original"].(map[string]any)["resource_id"] = "resource_other"
		}
		raw, _ = json.Marshal(v)
		if code := manageInspection(context.Background(), args, bytes.NewReader(raw), &bytes.Buffer{}, &bytes.Buffer{}); code == 0 {
			t.Fatal("invalid manual input", field)
		}
		if _, e := os.Stat(path); !os.IsNotExist(e) {
			t.Fatal("invalid observation persisted")
		}
	}
	args, raw, _, path := inspectionCLIFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if manageInspection(ctx, args, bytes.NewReader(raw), &bytes.Buffer{}, &bytes.Buffer{}) == 0 {
		t.Fatal("cancelled input signed")
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("cancelled command wrote output")
	}
}
func TestManualInspectionInputFilesAreBoundedOriginalRegularFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "oversize")
	if e := os.WriteFile(file, bytes.Repeat([]byte{'x'}, 4097), 0600); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{file, dir, "relative.json"} {
		if raw, e := inspectionFile(path, 4096); e == nil {
			clear(raw)
			t.Fatal("unbounded or nonregular source read", path)
		}
	}
}
