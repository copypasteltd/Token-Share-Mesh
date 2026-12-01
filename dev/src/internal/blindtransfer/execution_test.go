package blindtransfer

import (
	"bytes"
	"crypto/ed25519"
	"p11.local/compute/internal/persistence"
	"testing"
)

func TestBlindIssuerRequiresSeparateMatchingVerifierAndSameOriginalService(t *testing.T) {
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{91}, 32))
	other := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{92}, 32))
	defer clear(key)
	defer clear(other)
	service := &Service{DB: &persistence.DB{}, PaymentEnvironment: "SANDBOX"}
	if e, err := NewExecution(ExecutionConfig{Transfer: service, SignerID: "issuer_original", Signer: key, Verifiers: map[string]ed25519.PublicKey{"issuer_original": other.Public().(ed25519.PublicKey)}}); err == nil {
		e.Close()
		t.Fatal("unrelated original verifier accepted")
	}
	e, err := NewExecution(ExecutionConfig{Transfer: service, SignerID: "issuer_original", Signer: key, Verifiers: map[string]ed25519.PublicKey{"issuer_original": key.Public().(ed25519.PublicKey)}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if !e.UsesTransfer(service) || e.UsesTransfer(&Service{DB: service.DB, PaymentEnvironment: "SANDBOX"}) {
		t.Fatal("same DB replaced exact original transfer owner")
	}
}
