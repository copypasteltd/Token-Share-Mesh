package blindbuyer

// SOURCE_ONLY: encrypted metadata fixtures, not private crypto/model execution.
import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"os"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/crypto-gateway/endpoint"
	relay "p11.local/compute/gateway/core"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"strings"
	"sync"
	"testing"
	"time"
)

type memoryJournal struct {
	mu   sync.Mutex
	raw  []byte
	fail bool
}

func (j *memoryJournal) Read() ([]byte, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.raw) == 0 {
		return nil, os.ErrNotExist
	}
	return bytes.Clone(j.raw), nil
}
func (j *memoryJournal) Commit(raw []byte) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.fail {
		return errors.New("unknown local commit")
	}
	j.raw = bytes.Clone(raw)
	return nil
}
func buyerFixture(t *testing.T) (*Store, *memoryJournal, Config, string) {
	t.Helper()
	f := testsupport.BlindText(t, string(relay.ChatText), time.Now().UTC())
	token := "p11b." + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{17}, 32))
	cfg := Config{Profile: Profile, ControlBase: "http://127.0.0.1:4188", IssuerPin: base64.RawURLEncoding.EncodeToString(f.Admission.Signer.Public().(ed25519.PublicKey)), Routes: []Route{{ID: "route_original", CredentialHash: cipherwire.Hash([]byte(token)), Approval: f.Admission.Approval}}}
	j := &memoryJournal{}
	s, e := OpenOwned(j, bytes.Repeat([]byte{19}, 32), strings.Repeat("f", 64), &cfg, &endpoint.Vault{}, &ciphercustody.Store{})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	return s, j, cfg, token
}
func requestBody() []byte {
	return []byte(`{"model":"public_model","messages":[{"role":"user","content":"private-marker"}],"max_tokens":8}`)
}
func TestBuyerJournalBindsOriginalSDKKeyAndBodyWithoutPlaintextPersistence(t *testing.T) {
	s, j, cfg, _ := buyerFixture(t)
	body := requestBody()
	a, e := s.begin(cfg.Routes[0], relay.ChatText, "original-key", body)
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.begin(cfg.Routes[0], relay.ChatText, "original-key", body)
	if e != nil || a.ID != b.ID || a.ReceiptID != b.ReceiptID {
		t.Fatal("original retry replaced command", e)
	}
	if _, e = s.begin(cfg.Routes[0], relay.ChatText, "original-key", bytes.Replace(body, []byte("private-marker"), []byte("changed"), 1)); e == nil {
		t.Fatal("changed body rebound original command")
	}
	raw, _ := j.Read()
	if bytes.Contains(raw, []byte("private-marker")) || bytes.Contains(raw, []byte("original-key")) || bytes.Contains(raw, []byte(a.RequestBody)) {
		t.Fatal("private request binding escaped AEAD")
	}
}
func TestBuyerJournalRejectsWrongRootAndPreservesOriginalCommandAfterReopen(t *testing.T) {
	s, j, cfg, _ := buyerFixture(t)
	c, e := s.begin(cfg.Routes[0], relay.ChatText, "original-key", requestBody())
	if e != nil {
		t.Fatal(e)
	}
	s.Close()
	if other, e := OpenOwned(j, bytes.Repeat([]byte{20}, 32), strings.Repeat("f", 64), nil, &endpoint.Vault{}, &ciphercustody.Store{}); e == nil {
		other.Close()
		t.Fatal("wrong original root adopted journal")
	}
	owner, e := OpenOwned(j, bytes.Repeat([]byte{19}, 32), strings.Repeat("f", 64), nil, &endpoint.Vault{}, &ciphercustody.Store{})
	if e != nil {
		t.Fatal(e)
	}
	defer owner.Close()
	replayed, e := owner.begin(cfg.Routes[0], relay.ChatText, "original-key", requestBody())
	if e != nil || replayed.ID != c.ID || replayed.ClientCall != c.ClientCall {
		t.Fatal("reopened command changed", e)
	}
}
func TestBuyerJournalCommitUnknownPoisonsFurtherAdmission(t *testing.T) {
	s, j, cfg, _ := buyerFixture(t)
	j.fail = true
	if _, e := s.begin(cfg.Routes[0], relay.ChatText, "original-key", requestBody()); e == nil {
		t.Fatal("failed commit accepted")
	}
	if _, e := s.Snapshot(); e == nil {
		t.Fatal("unknown commit state remained usable")
	}
}
func TestBuyerIndependentRoutesRejectMixedPartiesAndDuplicateCredentials(t *testing.T) {
	_, _, cfg, _ := buyerFixture(t)
	second := cfg.Routes[0]
	second.ID = "route_other"
	cfg.Routes = append(cfg.Routes, second)
	if cfg.Validate() == nil {
		t.Fatal("credential selected multiple original contracts")
	}
	cfg.Routes[1].CredentialHash = strings.Repeat("c", 64)
	cfg.Routes[1].Approval.Buyer = "other_buyer"
	if cfg.Validate() == nil {
		t.Fatal("cross-account route admitted")
	}
}
func TestBuyerLocalCredentialsCannotUseAccountOrProviderTokens(t *testing.T) {
	s, _, _, token := buyerFixture(t)
	if _, e := s.authenticate(token); e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"p11k.other.secret", "p11d.other.secret", "account-session-private", token + "="} {
		if _, e := s.authenticate(v); e == nil {
			t.Fatal("credential kind downgraded")
		}
	}
}
func TestBuyerOriginalTransitionRejectsRetargetingOrReopening(t *testing.T) {
	s, _, cfg, _ := buyerFixture(t)
	old, e := s.begin(cfg.Routes[0], relay.ChatText, "original-key", requestBody())
	if e != nil {
		t.Fatal(e)
	}
	next := clone(old)
	next.Phase = "PREPARED"
	next.Route = "other_route"
	if originalTransition(old, next) {
		t.Fatal("original route changed")
	}
	next = clone(old)
	next.Phase = "WAITING"
	if originalTransition(old, next) {
		t.Fatal("source stages skipped")
	}
	old.Phase = "READING"
	next = clone(old)
	next.Phase = "WAITING"
	if originalTransition(old, next) {
		t.Fatal("interrupted private read reopened")
	}
}
func TestBuyerCloseCancelsAndJoinsTheOriginalOwnerBeforeErasingRoot(t *testing.T) {
	s, _, _, _ := buyerFixture(t)
	active, finish, e := s.own(context.Background(), "original-work")
	if e != nil {
		t.Fatal(e)
	}
	closed := make(chan struct{})
	go func() { s.Close(); close(closed) }()
	select {
	case <-active.Done():
	case <-time.After(time.Second):
		t.Fatal("owner not canceled")
	}
	select {
	case <-closed:
		t.Fatal("closed before actual owner return")
	default:
	}
	finish()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("owner not joined")
	}
	if _, _, e = s.own(context.Background(), "new-work"); e == nil {
		t.Fatal("closed owner reopened")
	}
}
func TestBuyerSnapshotContainsNoLocalKeyOrPrivateRequestBinding(t *testing.T) {
	s, _, cfg, token := buyerFixture(t)
	c, e := s.begin(cfg.Routes[0], relay.ChatText, "original-key", requestBody())
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	raw := canonical(v)
	for _, private := range []string{token, c.RequestKey, c.RequestBody, "private-marker"} {
		if bytes.Contains(raw, []byte(private)) {
			t.Fatal("snapshot exposed private metadata")
		}
	}
}

func TestBuyerJournalRejectsOneReturnedCallForTwoOriginalSDKRequests(t *testing.T) {
	s, _, cfg, _ := buyerFixture(t)
	f := testsupport.BlindText(t, string(relay.ChatText), time.Now().UTC())
	// This is a fresh public metadata fixture, not an approval-update API.
	cfg.Routes[0].Approval = f.Admission.Approval
	s.state.Config = cfg
	first, err := s.begin(cfg.Routes[0], relay.ChatText, "original-first", requestBody())
	if err != nil {
		t.Fatal(err)
	}
	prepare := func(c *command) error {
		c.Call = &blindwire.Call{Profile: blindwire.CallProfile, ID: f.Input.Call, Input: f.Input}
		c.Spec.Call = f.Input.Call
		c.Phase = "PREPARED"
		return nil
	}
	if err = s.update(first.ID, prepare); err != nil {
		t.Fatal(err)
	}
	second, err := s.begin(cfg.Routes[0], relay.ChatText, "original-second", requestBody())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.update(second.ID, prepare); err == nil {
		t.Fatal("prior original ciphertext scope adopted by a different SDK request")
	}
}
