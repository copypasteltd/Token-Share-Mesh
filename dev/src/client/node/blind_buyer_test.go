package node

// SOURCE_ONLY: native OS-root/AES metadata ownership; no sodium/model/HTTP run.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"p11.local/compute/client/blindbuyer"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/cipherwire"
	"strings"
	"testing"
	"time"
)

func nativeBuyerMetadata(t *testing.T) (*Store, blindbuyer.Config) {
	t.Helper()
	s := testStore(t, "http://127.0.0.1:4188")
	if _, e := s.InitEndpointKeys(); e != nil {
		t.Fatal(e)
	}
	if _, e := s.InitCipherCustody(ciphercustody.Policy{Profile: ciphercustody.Profile, Bytes: "268435456", Objects: 4}); e != nil {
		t.Fatal(e)
	}
	f := testsupport.BlindText(t, "P11_CHAT_TEXT_NATIVE_1", time.Now().UTC())
	cfg := blindbuyer.Config{Profile: blindbuyer.Profile, ControlBase: "http://127.0.0.1:4188", IssuerPin: base64.RawURLEncoding.EncodeToString(f.Admission.Signer.Public().(ed25519.PublicKey)), Routes: []blindbuyer.Route{{ID: "route_original", CredentialHash: cipherwire.Hash(bytes.Repeat([]byte{7}, 32)), Approval: f.Admission.Approval}}}
	return s, cfg
}
func TestBuyerNativeJournalHasSeparateAnchorAndSameOSRootOwner(t *testing.T) {
	s, cfg := nativeBuyerMetadata(t)
	owner, e := s.InitBlindBuyer(cfg)
	if e != nil {
		t.Fatal(e)
	}
	if s.s.BuyerID == "" || s.s.BuyerID == s.s.CryptoID || s.s.BuyerID == s.s.CipherID {
		t.Fatal("buyer anchor reused a key/cipher identity")
	}
	same, e := s.OpenBlindBuyer()
	if e != nil || same != owner {
		t.Fatal("second buyer owner created")
	}
	raw, e := s.read(blindBuyerFile, blindbuyer.MaximumJournalBytes)
	if e != nil || bytes.Contains(raw, []byte("route_original")) {
		t.Fatal("buyer configuration not encrypted")
	}
	s.Close()
	if _, e = owner.Snapshot(); e == nil {
		t.Fatal("parent closed before buyer owner")
	}
}
func TestBuyerNativeUnknownStagingFileBlocksAutomaticJournalCreation(t *testing.T) {
	s, cfg := nativeBuyerMetadata(t)
	name := "buyer-next-" + strings.Repeat("a", 32)
	if e := s.writeNew(name, bytes.Repeat([]byte{4}, 28)); e != nil {
		t.Fatal(e)
	}
	if _, e := s.InitBlindBuyer(cfg); e == nil {
		t.Fatal("unknown original staging file ignored")
	}
	if _, e := s.root.Lstat(name); e != nil {
		t.Fatal("unknown original state erased")
	}
}
func TestBuyerNativeMissingCommittedJournalCannotMintReplacementAnchor(t *testing.T) {
	s, cfg := nativeBuyerMetadata(t)
	owner, e := s.InitBlindBuyer(cfg)
	if e != nil {
		t.Fatal(e)
	}
	id := s.s.BuyerID
	owner.Close()
	s.blindBuyer = nil
	if e = s.root.Remove(blindBuyerFile); e != nil {
		t.Fatal(e)
	}
	if _, e = s.OpenBlindBuyer(); e == nil {
		t.Fatal("missing original journal recreated")
	}
	if _, e = s.InitBlindBuyer(cfg); e == nil || s.s.BuyerID != id {
		t.Fatal("replacement anchor minted")
	}
}
