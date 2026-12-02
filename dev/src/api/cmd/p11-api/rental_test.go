package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"p11.local/compute/client/protocol/rentalinspection"
	"p11.local/compute/client/protocol/rentalready"
	"path/filepath"
	"testing"
	"time"

	"p11.local/compute/internal/persistence"
)

func TestRentalConfigurationIsOptionalButNeverPartiallyTrusted(t *testing.T) {
	t.Setenv("P11_RENTAL_SIGNER_FILE", "")
	t.Setenv("P11_RENTAL_VERIFIERS_FILE", "")
	t.Setenv("P11_RENTAL_INSPECTION_SOURCES_FILE", "")
	t.Setenv("P11_RENTAL_READINESS_SOURCES_FILE", "")
	if s, err := configuredRentals(nil); err != nil || s != nil {
		t.Fatal("absent rental config did not disable service", err)
	}
	t.Setenv("P11_RENTAL_SIGNER_FILE", filepath.Join(t.TempDir(), "missing.json"))
	if s, err := configuredRentals(&persistence.DB{}); err == nil {
		if s != nil {
			s.Close()
		}
		t.Fatal("partial configuration accepted")
	}
}

func TestRentalInspectionConfigurationRequiresBoundedIndependentSources(t *testing.T) {
	t.Setenv("P11_RENTAL_READINESS_SOURCES_FILE", "")
	dir := t.TempDir()
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{87}, 32))
	observer := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{88}, 32))
	defer clear(platform)
	defer clear(observer)
	signer, pins, sources := filepath.Join(dir, "signer.json"), filepath.Join(dir, "pins.json"), filepath.Join(dir, "sources.json")
	write := func(path string, v any) {
		t.Helper()
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("P11_RENTAL_SIGNER_FILE", signer)
	t.Setenv("P11_RENTAL_VERIFIERS_FILE", pins)
	t.Setenv("P11_RENTAL_INSPECTION_SOURCES_FILE", sources)
	t.Setenv("P11_PAYMENT_ENVIRONMENT", "SANDBOX")
	write(signer, map[string]string{"profile_id": "P11_RENTAL_SIGNER_1", "issuer_id": "issuer_original", "key_id": "platform_original", "private_key": base64.RawURLEncoding.EncodeToString(platform)})
	write(pins, map[string]any{"profile_id": "P11_RENTAL_VERIFIERS_1", "issuer_id": "issuer_original", "keys": map[string]string{"platform_original": base64.RawURLEncoding.EncodeToString(platform.Public().(ed25519.PublicKey))}})
	now := time.Now().UTC().Truncate(time.Microsecond)
	source := rentalinspection.Source{Profile: rentalinspection.SourceProfile, ID: "source_original", KeyID: "key_original", Observer: "observer_original", ApprovedBy: "provisioner_original", ApprovalDigest: fmtHashRentalConfig('a'), PublicKey: base64.RawURLEncoding.EncodeToString(observer.Public().(ed25519.PublicKey)), Resource: "resource_original", EnvironmentHash: fmtHashRentalConfig('b'), Method: rentalinspection.Method, ValidFrom: now.Add(-time.Hour).Format(time.RFC3339Nano), ValidUntil: now.Add(time.Hour).Format(time.RFC3339Nano)}
	write(sources, map[string]any{"profile_id": "P11_RENTAL_INSPECTION_SOURCES_1", "sources": []rentalinspection.Source{source}})
	service, e := configuredRentals(&persistence.DB{})
	if e != nil {
		t.Fatal(e)
	}
	service.Close()
	for _, kind := range []string{"same_platform_key", "duplicate", "self_provisioner", "unknown_profile"} {
		v := source
		list := []rentalinspection.Source{v}
		profile := "P11_RENTAL_INSPECTION_SOURCES_1"
		switch kind {
		case "same_platform_key":
			v.PublicKey = base64.RawURLEncoding.EncodeToString(platform.Public().(ed25519.PublicKey))
			list = []rentalinspection.Source{v}
		case "duplicate":
			list = append(list, v)
		case "self_provisioner":
			v.ApprovedBy = v.Observer
			list = []rentalinspection.Source{v}
		case "unknown_profile":
			profile = "other_profile"
		}
		write(sources, map[string]any{"profile_id": profile, "sources": list})
		if service, e = configuredRentals(&persistence.DB{}); e == nil {
			service.Close()
			t.Fatal("invalid inspection source configuration", kind)
		}
	}
	t.Setenv("P11_RENTAL_SIGNER_FILE", "")
	t.Setenv("P11_RENTAL_VERIFIERS_FILE", "")
	if service, e = configuredRentals(&persistence.DB{}); e == nil {
		if service != nil {
			service.Close()
		}
		t.Fatal("inspection sources silently ignored without rental authority")
	}
}

func TestRentalReadinessConfigurationRequiresIndependentBoundedPublicSources(t *testing.T) {
	dir := t.TempDir()
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{41}, 32))
	observer := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{42}, 32))
	device := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{43}, 32))
	defer clear(platform)
	defer clear(observer)
	defer clear(device)
	signer, pins, sources := filepath.Join(dir, "signer.json"), filepath.Join(dir, "pins.json"), filepath.Join(dir, "sources.json")
	write := func(path string, v any) {
		t.Helper()
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("P11_RENTAL_SIGNER_FILE", signer)
	t.Setenv("P11_RENTAL_VERIFIERS_FILE", pins)
	t.Setenv("P11_RENTAL_INSPECTION_SOURCES_FILE", "")
	t.Setenv("P11_RENTAL_READINESS_SOURCES_FILE", sources)
	t.Setenv("P11_PAYMENT_ENVIRONMENT", "SANDBOX")
	write(signer, map[string]string{"profile_id": "P11_RENTAL_SIGNER_1", "issuer_id": "issuer_test", "key_id": "platform_test", "private_key": base64.RawURLEncoding.EncodeToString(platform)})
	write(pins, map[string]any{"profile_id": "P11_RENTAL_VERIFIERS_1", "issuer_id": "issuer_test", "keys": map[string]string{"platform_test": base64.RawURLEncoding.EncodeToString(platform.Public().(ed25519.PublicKey))}})
	now := time.Now().UTC().Truncate(time.Microsecond)
	source := rentalready.Source{Profile: rentalready.SourceProfile, ID: "source_test", KeyID: "observer_test", Observer: "operator_test", Provisioner: "provisioner_test", ProvisioningHash: fmtHashRentalConfig('a'), PublicKey: base64.RawURLEncoding.EncodeToString(observer.Public().(ed25519.PublicKey)), DevicePublicKey: base64.RawURLEncoding.EncodeToString(device.Public().(ed25519.PublicKey)), Resource: "resource_test", PhysicalHash: fmtHashRentalConfig('b'), EnvironmentHash: fmtHashRentalConfig('c'), CertificateHash: fmtHashRentalConfig('d'), ValidFrom: now.Add(-time.Hour).Format(time.RFC3339Nano), ValidUntil: now.Add(time.Hour).Format(time.RFC3339Nano)}
	write(sources, map[string]any{"profile_id": "P11_RENTAL_READINESS_SOURCES_1", "sources": []rentalready.Source{source}})
	service, e := configuredRentals(&persistence.DB{})
	if e != nil {
		t.Fatal(e)
	}
	service.Close()
	for _, kind := range []string{"platform_key", "device_key", "self_provisioner", "duplicate", "wrong_profile"} {
		s := source
		list := []rentalready.Source{s}
		profile := "P11_RENTAL_READINESS_SOURCES_1"
		switch kind {
		case "platform_key":
			s.PublicKey = base64.RawURLEncoding.EncodeToString(platform.Public().(ed25519.PublicKey))
			list = []rentalready.Source{s}
		case "device_key":
			s.PublicKey = s.DevicePublicKey
			list = []rentalready.Source{s}
		case "self_provisioner":
			s.Provisioner = s.Observer
			list = []rentalready.Source{s}
		case "duplicate":
			list = append(list, s)
		case "wrong_profile":
			profile = "other_profile"
		}
		write(sources, map[string]any{"profile_id": profile, "sources": list})
		if service, e = configuredRentals(&persistence.DB{}); e == nil {
			service.Close()
			t.Fatal("untrusted readiness config", kind)
		}
	}
	t.Setenv("P11_RENTAL_SIGNER_FILE", "")
	t.Setenv("P11_RENTAL_VERIFIERS_FILE", "")
	if service, e = configuredRentals(&persistence.DB{}); e == nil {
		if service != nil {
			service.Close()
		}
		t.Fatal("readiness config ignored without original rental authority")
	}
}

func fmtHashRentalConfig(c byte) string { return string(bytes.Repeat([]byte{c}, 64)) }

func TestRentalConfigurationRejectsIssuerPinMismatchAndAmbiguity(t *testing.T) {
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{83}, 32))
	defer clear(key)
	dir := t.TempDir()
	signerPath, pinsPath := filepath.Join(dir, "signer.json"), filepath.Join(dir, "pins.json")
	t.Setenv("P11_RENTAL_SIGNER_FILE", signerPath)
	t.Setenv("P11_RENTAL_VERIFIERS_FILE", pinsPath)
	t.Setenv("P11_PAYMENT_ENVIRONMENT", "SANDBOX")
	t.Setenv("P11_RENTAL_INSPECTION_SOURCES_FILE", "")
	t.Setenv("P11_RENTAL_READINESS_SOURCES_FILE", "")
	write := func(path string, v any) {
		t.Helper()
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(signerPath, map[string]string{"profile_id": "P11_RENTAL_SIGNER_1", "issuer_id": "issuer_test", "key_id": "key_test", "private_key": base64.RawURLEncoding.EncodeToString(key)})
	write(pinsPath, map[string]any{"profile_id": "P11_RENTAL_VERIFIERS_1", "issuer_id": "issuer_test", "keys": map[string]string{"key_test": base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey))}})
	s, e := configuredRentals(&persistence.DB{})
	if e != nil {
		t.Fatal(e)
	}
	s.Close()
	write(pinsPath, map[string]any{"profile_id": "P11_RENTAL_VERIFIERS_1", "issuer_id": "issuer_other", "keys": map[string]string{"key_test": base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey))}})
	if s, e = configuredRentals(&persistence.DB{}); e == nil {
		s.Close()
		t.Fatal("different issuer trusted")
	}
	if e = os.WriteFile(pinsPath, []byte(`{"profile_id":"P11_RENTAL_VERIFIERS_1","profile_id":"P11_RENTAL_VERIFIERS_1","issuer_id":"issuer_test","keys":{}}`), 0600); e != nil {
		t.Fatal(e)
	}
	if s, e = configuredRentals(&persistence.DB{}); e == nil {
		s.Close()
		t.Fatal("duplicate verifier field accepted")
	}
	if e = os.WriteFile(pinsPath, bytes.Repeat([]byte{' '}, 8193), 0600); e != nil {
		t.Fatal(e)
	}
	if s, e = configuredRentals(&persistence.DB{}); e == nil {
		s.Close()
		t.Fatal("oversized verifier configuration accepted")
	}
}
