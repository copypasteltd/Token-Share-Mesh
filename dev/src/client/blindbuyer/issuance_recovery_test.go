package blindbuyer

// SOURCE_ONLY: public signature/AES journal recovery, no content or model.
import (
	"bytes"
	"context"
	"encoding/json"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/client/protocol/textconsume"
	relay "p11.local/compute/gateway/core"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/strictjson"
	"strings"
	"testing"
	"time"
)

type historicalRemote struct {
	evidence     blindexecution.Evidence
	missing      bool
	firstMissing bool
	posts, gets  int
}

func (r *historicalRemote) Do(_ context.Context, method, path, key string, body []byte) (Reply, error) {
	if method == "GET" && strings.HasSuffix(path, "/execution/evidence") {
		r.gets++
		if r.missing || r.firstMissing && r.gets == 1 {
			return Reply{Status: 404, Body: []byte(`{}`)}, nil
		}
		raw, e := canonicaljson.Encode(r.evidence, 65536)
		return Reply{Status: 200, Body: raw}, e
	}
	if method == "POST" && strings.HasSuffix(path, "/execution") {
		r.posts++
		return Reply{}, ErrPending
	}
	return Reply{}, ErrScope
}
func issuingMetadata(t *testing.T) (*Store, command, blindexecution.Evidence) {
	t.Helper()
	s, _, cfg, _ := buyerFixture(t)
	now := time.Now().UTC().Add(-3 * time.Minute)
	f := testsupport.BlindText(t, string(relay.ChatText), now)
	cfg.Routes[0].Approval = f.Admission.Approval
	s.state.Config = cfg
	c := command{ID: "buyer_original", Route: cfg.Routes[0].ID, RequestKey: strings.Repeat("1", 64), RequestBody: strings.Repeat("2", 64), Created: now.Format(time.RFC3339Nano), Phase: "ISSUING", ClientCall: "client_original", ReceiptID: "receipt_original", ReceiptKey: "original-post-key",
		Spec: textconsume.Spec{Protocol: relay.ChatText, Model: f.Input.PublicModel, Call: f.Input.Call, InputLimit: f.Admission.Approval.InputLimit, OutputLimit: 8}, Call: &blindwire.Call{Profile: blindwire.CallProfile, ID: f.Input.Call, Input: f.Input}, InputCipher: &ciphercustody.Result{Handle: ciphercustody.Handle{ID: "custody_original", DescriptorHash: strings.Repeat("3", 64), ManifestHash: f.Input.ManifestHash}, Manifest: *f.Input.Manifest, Bytes: f.Input.Manifest.CipherBytes}}
	if e := s.validCommand(c); e != nil {
		t.Fatal(e)
	}
	s.state.Commands = []command{c}
	if e := s.saveLocked(); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(f.Admission.Lease)
	manifest, _ := f.Admission.Manifest.Bytes()
	deny := false
	return s, c, blindexecution.Evidence{Profile: blindexecution.EvidenceProfile, Call: f.Input.Call, LeaseID: f.Admission.Lease.ID, State: "EXPIRED", Action: "HISTORICAL_METADATA_ONLY", ExecutionPermitted: &deny, OriginalLease: raw, Manifest: manifest, Issuer: "issuer_original"}
}
func TestBuyerRecoverIssuanceUsesExpiredOriginalWithoutPostingOrRenewing(t *testing.T) {
	s, c, evidence := issuingMetadata(t)
	remote := &historicalRemote{evidence: evidence}
	if e := s.RecoverIssuance(context.Background(), c.ID, remote); e != nil {
		t.Fatal(e)
	}
	recovered, e := s.command(c.ID)
	var lease executionlease.Lease
	if e != nil || recovered.Phase != "WAITING" || recovered.EvidenceHash == "" || remote.posts != 0 || strictjson.Decode(recovered.Lease, &lease, 16384) != nil || lease.Revision != 1 || lease.ID != evidence.LeaseID {
		t.Fatal("historical recovery replaced original or posted work", e)
	}
	if _, e = s.accept(recovered, time.Now().UTC(), false); e == nil {
		t.Fatal("expired original became a current native permit")
	}
}
func TestBuyerRecoverIssuanceMissingOriginalDoesNotCreateOne(t *testing.T) {
	s, c, evidence := issuingMetadata(t)
	remote := &historicalRemote{evidence: evidence, missing: true}
	if e := s.RecoverIssuance(context.Background(), c.ID, remote); e == nil {
		t.Fatal("missing original recovered")
	}
	current, _ := s.command(c.ID)
	if remote.posts != 0 || current.Phase != "ISSUING" || len(current.Lease) != 0 {
		t.Fatal("metadata-only recovery created execution")
	}
}
func TestBuyerIssuanceUnknownResolvesRetainedProofAfterSingleOriginalPost(t *testing.T) {
	s, c, evidence := issuingMetadata(t)
	remote := &historicalRemote{evidence: evidence, firstMissing: true}
	if e := s.issueOrRecover(context.Background(), c, remote, true); e != nil {
		t.Fatal(e)
	}
	if remote.posts != 1 || remote.gets != 2 {
		t.Fatal("unknown outcome triggered another issue")
	}
	current, _ := s.command(c.ID)
	if current.Phase != "WAITING" || !bytes.Equal(current.Manifest, evidence.Manifest) {
		t.Fatal("original retained proof not adopted")
	}
}
func TestBuyerRecoverIssuanceCannotReplaceOriginalInputCipherReference(t *testing.T) {
	s, c, evidence := issuingMetadata(t)
	s.state.Commands[0].InputCipher.Handle.ManifestHash = strings.Repeat("4", 64)
	s.state.Commands[0].InputCipher.Manifest.CipherHash = strings.Repeat("5", 64)
	remote := &historicalRemote{evidence: evidence}
	if e := s.RecoverIssuance(context.Background(), c.ID, remote); e == nil {
		t.Fatal("different original ciphertext recovered")
	}
	if remote.posts != 0 {
		t.Fatal("invalid historical proof caused execution")
	}
}
func TestUnpublishedReadRecoveryRequiresExplicitCanonicalOriginalScope(t *testing.T) {
	base := ReadRecoveryRequest{Profile: ReadRecoveryProfile, Command: "buyer_original", Key: "recover-original", ExpectedRevision: "0", ExpectedManifest: strings.Repeat("a", 64), ExpectedReceipt: "receipt_original", Decision: "RETRY_UNPUBLISHED_ORIGINAL_READ"}
	if base.Validate() != nil {
		t.Fatal("explicit original request rejected")
	}
	for _, change := range []func(*ReadRecoveryRequest){func(r *ReadRecoveryRequest) { r.ExpectedRevision = "00" }, func(r *ReadRecoveryRequest) { r.ExpectedRevision = "8" }, func(r *ReadRecoveryRequest) { r.Decision = "AUTOMATIC_RETRY" }, func(r *ReadRecoveryRequest) { r.ExpectedManifest = "private-prompt" }} {
		r := base
		change(&r)
		if r.Validate() == nil {
			t.Fatal("unbound recovery admitted")
		}
	}
}
