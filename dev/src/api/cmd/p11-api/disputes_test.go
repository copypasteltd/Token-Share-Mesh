package main

// SOURCE_ONLY: native configuration/lifetime definitions; no service launched.
import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDisputeConfigurationIsOptionalWithoutInventedPolicy(t *testing.T) {
	t.Setenv("P11_DISPUTE_CONFIG_FILE", "")
	s, e := configuredDisputes(nil)
	if e != nil || s != nil {
		t.Fatal("absent policy became a service", s, e)
	}
}
func TestDisputeKeyFileRequiresAbsoluteRegularExactBound(t *testing.T) {
	if _, e := boundedDisputeFile("relative-copy-key", 32); e == nil {
		t.Fatal("relative key accepted")
	}
	p := filepath.Join(t.TempDir(), "copy.key")
	if e := os.WriteFile(p, make([]byte, 33), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := boundedDisputeFile(p, 32); e == nil {
		t.Fatal("overlong key accepted")
	}
	if _, e := boundedDisputeFile(filepath.Dir(p), 32); e == nil {
		t.Fatal("directory accepted")
	}
}
func TestDisputeConfigurationRejectsUnknownKeyMaterialFields(t *testing.T) {
	p := filepath.Join(t.TempDir(), "disputes.json")
	if e := os.WriteFile(p, []byte(`{"policy":{},"inline_private_key":"not-a-key"}`), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("P11_DISPUTE_CONFIG_FILE", p)
	if _, e := configuredDisputes(nil); e == nil {
		t.Fatal("unknown inline key accepted")
	}
}
func TestAbsentDisputeMaintenanceDoesNotLaunchAnOwner(t *testing.T) {
	runDisputeRetirement(context.Background(), nil)
}
