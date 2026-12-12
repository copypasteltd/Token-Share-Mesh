package main

// CODE_FIRST/NOT_RUN. Synthetic independent records and bounded local files.
import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gapCLIFixture(t *testing.T) ([]string, []byte, string, rm.Source) {
	t.Helper()
	original, _, _, source, candidate := meterCLIFixture(t)
	source.Method = rm.GapMethod
	raw, _ := json.Marshal(source.ApprovalScope())
	source.EvidenceHash = av.Digest(raw)
	raw, _ = json.Marshal(source)
	if e := os.WriteFile(original[1], raw, 0600); e != nil {
		t.Fatal(e)
	}
	begin, _ := time.Parse(time.RFC3339Nano, candidate.Begins)
	g := rm.GapContext{Profile: rm.GapContextProfile, Scope: candidate.Scope, Version: 6, Started: begin.Format(time.RFC3339Nano), Upper: begin.Add(time.Second).Format(time.RFC3339Nano), Hard: begin.Add(time.Minute).Format(time.RFC3339Nano), Count: "0", Last: strings.Repeat("0", 64), Left: "0", LeftHash: strings.Repeat("0", 64), RightHash: strings.Repeat("0", 64), Begins: begin.Format(time.RFC3339Nano), Ends: begin.Add(time.Second).Format(time.RFC3339Nano)}
	record := rm.GapRecord{Profile: rm.GapRecordProfile, ID: "gap_record_original", Authority: source.Authority, ContextHash: g.Digest(), Recorded: g.Ends, Segments: []rm.MeasurementSegment{{Segment: rm.Segment{Begins: g.Begins, Ends: g.Ends, State: "FAULT"}, Owner: "ORIGINAL_OWNER_VERIFIED", OwnerRecord: "gap_owner_original", OwnerHash: strings.Repeat("1", 64), Endpoint: "ENDPOINT_UNAVAILABLE", EndpointRecord: "gap_endpoint_original", EndpointHash: strings.Repeat("2", 64)}}}
	path := filepath.Join(filepath.Dir(original[1]), "gap-context.json")
	raw, _ = json.Marshal(g)
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	destination := filepath.Join(filepath.Dir(path), "gap-bundle.json")
	input, _ := json.Marshal(map[string]any{"verification_id": "gap_verification_original", "independent_record": record})
	return []string{"-source", original[1], "-signer", original[3], "-gap-context", path, "-output", destination, "-confirm-independent-records"}, input, destination, source
}
func TestGapCLIRequiresExplicitConfirmationAndPreservesExistingOutput(t *testing.T) {
	args, input, path, source := gapCLIFixture(t)
	var out, diagnostic bytes.Buffer
	if manageGapMeter(context.Background(), args[:len(args)-1], bytes.NewReader(input), &out, &diagnostic) == 0 {
		t.Fatal("implicit gap record signed")
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("output before confirmation")
	}
	if manageGapMeter(context.Background(), args, bytes.NewReader(input), &out, &diagnostic) != 0 {
		t.Fatal(diagnostic.String())
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	bundle, e := rm.DecodeGapBundle(raw)
	if e != nil || bundle.Verify(source) != nil {
		t.Fatal(e)
	}
	if manageGapMeter(context.Background(), args, bytes.NewReader(input), &out, &diagnostic) == 0 {
		t.Fatal("existing gap output overwritten")
	}
	again, _ := os.ReadFile(path)
	if !bytes.Equal(raw, again) {
		t.Fatal("original output bytes changed")
	}
}
func TestGapCLIRejectsMissingContextWrongSourceMethodAndAvailableRecord(t *testing.T) {
	args, input, path, source := gapCLIFixture(t)
	var out, diagnostic bytes.Buffer
	var in map[string]json.RawMessage
	_ = json.Unmarshal(input, &in)
	var record rm.GapRecord
	_ = json.Unmarshal(in["independent_record"], &record)
	record.Segments[0].State = "AVAILABLE"
	record.Segments[0].Endpoint = "BOUNDED_ENDPOINT_AVAILABLE"
	changed, _ := json.Marshal(map[string]any{"verification_id": "gap_verification_original", "independent_record": record})
	if manageGapMeter(context.Background(), args, bytes.NewReader(changed), &out, &diagnostic) == 0 {
		t.Fatal("gap added availability")
	}
	source.Method = rm.Method
	raw, _ := json.Marshal(source.ApprovalScope())
	source.EvidenceHash = av.Digest(raw)
	raw, _ = json.Marshal(source)
	if e := os.WriteFile(args[1], raw, 0600); e != nil {
		t.Fatal(e)
	}
	if manageGapMeter(context.Background(), args, bytes.NewReader(input), &out, &diagnostic) == 0 {
		t.Fatal("interval-only method promoted")
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("refused gap created output")
	}
}
