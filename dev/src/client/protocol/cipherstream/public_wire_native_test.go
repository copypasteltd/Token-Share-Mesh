//go:build p11_sodium && cgo && (windows || linux)

package cipherstream

// SOURCE_ONLY: pinned native ABI is not compiled or invoked in this phase.
import (
	"bytes"
	"p11.local/compute/client/crypto-gateway/sodium"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/cipherwire"
	"testing"
)

func TestNativeOriginalCipherUsesIdenticalPublicWireSignaturesAndFrames(t *testing.T) {
	if sodium.Suite != cipherwire.Suite || sodium.HeaderBytes != cipherwire.HeaderBytes || sodium.KeyBytes != cipherwire.KeyBytes || sodium.SealBytes != cipherwire.SealBytes {
		t.Fatal("pinned suite metadata diverged")
	}
	f := streamFixture(t)
	raw, m := f.encode(t, []byte("private original response"))
	summary, e := cipherwire.InspectOpaque(bytes.NewReader(raw), f.expected, m, f.now)
	if e != nil || summary.ManifestHash != m.Hash() || summary.Context.Job != f.expected.Context.Job {
		t.Fatal("original native wire changed", summary, e)
	}
	got, e := consume(t, f, raw, m)
	if e != nil || string(got) != "private original response" {
		t.Fatal("private END/AEAD path changed", e)
	}
}
func TestNativePrivateDecoderRejectsStructurallyValidSyntheticOpaqueCipher(t *testing.T) {
	f := streamFixture(t)
	raw, m := testsupport.OpaqueCipherObject(t, f.expected, f.signer, false)
	if _, e := cipherwire.InspectOpaque(bytes.NewReader(raw), f.expected, m, f.now); e != nil {
		t.Fatal("synthetic signed structure", e)
	}
	r, e := NewReader(bytes.NewReader(raw), f.expected, f.secret, f.now)
	if e == nil {
		r.Close()
		t.Fatal("opaque structure substituted for private native authentication")
	}
}
