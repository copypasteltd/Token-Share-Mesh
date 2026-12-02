package main

// CODE_FIRST / NOT_RUN. Refusals before opening original state or network.
import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestAvailabilityRecoveryCLIRejectsNonOriginalPathsAndExtraArguments(t *testing.T) {
	root := filepath.Join(t.TempDir(), "original")
	pins := filepath.Join(t.TempDir(), "original-pins.json")
	for _, args := range [][]string{{}, {"-state", "relative", "-pins", pins}, {"-state", root, "-pins", "relative"}, {"-state", root, "-pins", pins, "unexpected"}, {"-state", root, "-pins", pins, "-generate-key"}} {
		var out, err bytes.Buffer
		if manageAvailabilityRecovery(context.Background(), args, strings.NewReader(`{"session_id":"session_original"}`), &out, &err) == 0 || out.Len() != 0 {
			t.Fatal("invalid command reached original state/output")
		}
	}
}
func TestAvailabilityRecoveryCLIRejectsInjectedOriginalBodyBeforeReadingPins(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing-original")
	pins := filepath.Join(t.TempDir(), "missing-pins.json")
	for _, body := range []string{`{"session_id":"session_original","session_id":"session_other"}`, `{"session_id":"session_original","billable_confirmed":true}`, `{"session_id":"../other"}`, `{"session_id":"session_original","private_key":"never-echo"}`, "{", strings.Repeat(" ", 100000)} {
		var out, err bytes.Buffer
		if manageAvailabilityRecovery(context.Background(), []string{"-state", root, "-pins", pins}, strings.NewReader(body), &out, &err) == 0 || out.Len() != 0 || strings.Contains(err.String(), "never-echo") {
			t.Fatal("invalid recovery input escaped bounded safe refusal")
		}
	}
}
func TestAvailabilityRecoveryCLICancelledInputDoesNotOpenState(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, err bytes.Buffer
	if manageAvailabilityRecovery(ctx, []string{"-state", filepath.Join(t.TempDir(), "missing"), "-pins", filepath.Join(t.TempDir(), "missing.json")}, strings.NewReader(`{"session_id":"session_original"}`), &out, &err) == 0 || out.Len() != 0 {
		t.Fatal("cancelled recovery continued")
	}
}
