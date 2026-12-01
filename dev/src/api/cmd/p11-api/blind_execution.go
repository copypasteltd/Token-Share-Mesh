package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"p11.local/compute/internal/blindtransfer"
	"p11.local/compute/shared/strictjson"
	"time"
)

// The E2E issuer is explicit independent configuration. This is a platform
// signing key only, never either endpoint's content key or trust provisioning.
func configuredBlindExecution(s *blindtransfer.Service) (*blindtransfer.Execution, error) {
	path := os.Getenv("P11_E2E_EXECUTION_FILE")
	if path == "" {
		return nil, nil
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, fmt.Errorf("E2E issuer configuration unavailable")
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, 16385))
	defer clear(raw)
	var c struct {
		Profile   string            `json:"profile_id"`
		SignerID  string            `json:"issuer_key_id"`
		Signer    string            `json:"issuer_ed25519_private_key"`
		Verifiers map[string]string `json:"verifiers"`
	}
	if e != nil || len(raw) > 16384 || strictjson.Decode(raw, &c, 16384) != nil || c.Profile != "P11_E2E_ISSUER_CONFIG_1" || len(c.Verifiers) < 1 || len(c.Verifiers) > 16 {
		return nil, fmt.Errorf("Bounded explicit E2E issuer configuration required")
	}
	signer, e := base64.RawURLEncoding.Strict().DecodeString(c.Signer)
	defer clear(signer)
	if e != nil || len(signer) != ed25519.PrivateKeySize || base64.RawURLEncoding.EncodeToString(signer) != c.Signer {
		return nil, fmt.Errorf("Canonical E2E issuer key required")
	}
	keys := map[string]ed25519.PublicKey{}
	defer func() {
		for _, k := range keys {
			clear(k)
		}
	}()
	for id, v := range c.Verifiers {
		key, e := base64.RawURLEncoding.Strict().DecodeString(v)
		if e != nil || len(key) != ed25519.PublicKeySize || base64.RawURLEncoding.EncodeToString(key) != v {
			return nil, fmt.Errorf("Canonical E2E verifier required")
		}
		keys[id] = ed25519.PublicKey(key)
	}
	return blindtransfer.NewExecution(blindtransfer.ExecutionConfig{Transfer: s, SignerID: c.SignerID, Signer: ed25519.PrivateKey(signer), Verifiers: keys})
}
func runBlindExecutionRetirement(ctx context.Context, s *blindtransfer.Execution) {
	if s == nil {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, _ = s.Expire(bounded, 32)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
