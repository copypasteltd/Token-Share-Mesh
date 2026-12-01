package blindbuyer

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/segmentedcache"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
	"strconv"
	"sync"
)

type Store struct {
	mu                sync.Mutex
	journal           Journal
	key               []byte
	state             diskState
	keys              *endpoint.Vault
	cipher            *ciphercustody.Store
	segments          *segmentedcache.Store
	uses              map[string]context.CancelFunc
	active            sync.WaitGroup
	closing, poisoned bool
	once              sync.Once
	done              chan struct{}
}

func OpenOwned(j Journal, key []byte, binding string, create *Config, keys *endpoint.Vault, custody *ciphercustody.Store) (*Store, error) {
	return OpenOwnedWithSegments(j, key, binding, create, keys, custody, nil)
}
func OpenOwnedWithSegments(j Journal, key []byte, binding string, create *Config, keys *endpoint.Vault, custody *ciphercustody.Store, segments *segmentedcache.Store) (_ *Store, answer error) {
	if j == nil || len(key) != 32 || !cipherwire.ValidHash(binding) || keys == nil || custody == nil {
		return nil, ErrState
	}
	s := &Store{journal: j, key: append([]byte(nil), key...), keys: keys, cipher: custody, segments: segments, uses: map[string]context.CancelFunc{}, done: make(chan struct{}), state: diskState{Profile: Profile, Binding: binding, Commands: []command{}}}
	defer func() {
		if answer != nil {
			clear(s.key)
		}
	}()
	raw, e := j.Read()
	if create != nil {
		if create.Validate() != nil || !errors.Is(e, os.ErrNotExist) || len(raw) != 0 {
			return nil, ErrState
		}
		s.state.Config = copyConfig(*create)
		if s.saveLocked() != nil {
			return nil, ErrState
		}
		return s, nil
	}
	if e != nil || len(raw) < 28 || len(raw) > MaximumJournalBytes {
		return nil, ErrState
	}
	g, e := s.aead()
	if e != nil {
		return nil, ErrState
	}
	plain, e := g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], s.aad())
	if e != nil {
		return nil, ErrState
	}
	defer clear(plain)
	if strictjson.Decode(plain, &s.state, MaximumJournalBytes-28) != nil || s.state.Binding != binding || s.validate() != nil {
		return nil, ErrState
	}
	return s, nil
}
func copyConfig(c Config) Config { c.Routes = append([]Route(nil), c.Routes...); return c }
func clone(c command) command {
	raw, _ := json.Marshal(c)
	defer clear(raw)
	var out command
	_ = json.Unmarshal(raw, &out)
	return out
}
func (s *Store) aead() (cipher.AEAD, error) {
	b, e := aes.NewCipher(s.key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}
func (s *Store) aad() []byte { return []byte(Profile + "\x00" + s.state.Binding) }
func (s *Store) saveLocked() error {
	if s.poisoned || s.closing {
		return ErrClosed
	}
	raw, e := json.Marshal(s.state)
	defer clear(raw)
	if e != nil || len(raw) > MaximumJournalBytes-28 {
		s.failLocked()
		return ErrState
	}
	g, e := s.aead()
	if e != nil {
		s.failLocked()
		return ErrState
	}
	nonce := make([]byte, g.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		s.failLocked()
		return ErrState
	}
	sealed := g.Seal(nonce, nonce, raw, s.aad())
	defer clear(sealed)
	if s.journal.Commit(sealed) != nil {
		s.failLocked()
		return ErrState
	}
	return nil
}
func (s *Store) failLocked() {
	s.poisoned = true
	for _, cancel := range s.uses {
		cancel()
	}
}
func (s *Store) route(id string) (Route, bool) {
	for _, r := range s.state.Config.Routes {
		if r.ID == id {
			return r, true
		}
	}
	return Route{}, false
}
func (s *Store) authenticate(token string) (Route, error) {
	if !validCredential(token) {
		return Route{}, ErrScope
	}
	h := cipherwire.Hash([]byte(token))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.poisoned {
		return Route{}, ErrClosed
	}
	for _, r := range s.state.Config.Routes {
		if subtle.ConstantTimeCompare([]byte(h), []byte(r.CredentialHash)) == 1 {
			return r, nil
		}
	}
	return Route{}, ErrScope
}
func (s *Store) mac(domain string, raw []byte) string {
	m := hmac.New(sha256.New, s.key)
	_, _ = m.Write([]byte(domain + "\x00"))
	_, _ = m.Write(raw)
	return hex.EncodeToString(m.Sum(nil))
}
func (s *Store) macParts(domain string, parts ...[]byte) string {
	m := hmac.New(sha256.New, s.key)
	_, _ = m.Write([]byte(domain + "\x00"))
	for _, part := range parts {
		_, _ = m.Write(part)
	}
	return hex.EncodeToString(m.Sum(nil))
}
func (s *Store) update(id string, fn func(*command) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.poisoned {
		return ErrClosed
	}
	for i, c := range s.state.Commands {
		if c.ID == id {
			next := clone(c)
			if e := fn(&next); e != nil {
				return e
			}
			if !originalTransition(c, next) {
				return ErrScope
			}
			if e := s.validCommand(next); e != nil {
				return e
			}
			if next.Call != nil {
				for otherIndex, other := range s.state.Commands {
					if otherIndex != i && other.Call != nil && (other.Call.ID == next.Call.ID || other.Call.Input.Context.Object == next.Call.Input.Context.Object || other.Call.Input.Context.Stream == next.Call.Input.Context.Stream) {
						return ErrScope
					}
				}
			}
			s.state.Commands[i] = next
			return s.saveLocked()
		}
	}
	return ErrScope
}
func (s *Store) command(id string) (command, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.poisoned {
		return command{}, ErrClosed
	}
	for _, c := range s.state.Commands {
		if c.ID == id {
			return clone(c), nil
		}
	}
	return command{}, ErrScope
}
func (s *Store) own(parent context.Context, id string) (context.Context, func(), error) {
	if parent == nil || parent.Err() != nil {
		return nil, nil, ErrClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.poisoned {
		return nil, nil, ErrClosed
	}
	if len(s.uses) >= 4 || s.uses[id] != nil {
		return nil, nil, ErrPending
	}
	ctx, cancel := context.WithCancel(parent)
	s.uses[id] = cancel
	s.active.Add(1)
	return ctx, func() { cancel(); s.mu.Lock(); delete(s.uses, id); s.mu.Unlock(); s.active.Done() }, nil
}
func (s *Store) BeginClose() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closing {
		s.closing = true
		for _, cancel := range s.uses {
			cancel()
		}
	}
}
func (s *Store) Close() {
	s.BeginClose()
	s.once.Do(func() { s.active.Wait(); s.mu.Lock(); clear(s.key); s.mu.Unlock(); close(s.done) })
	<-s.done
}
func (s *Store) Snapshot() (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Status{Profile: Profile, Capacity: MaximumCommands, Commands: []CommandStatus{}}
	if s.closing || s.poisoned {
		return out, ErrClosed
	}
	for _, c := range s.state.Commands {
		v := CommandStatus{ID: c.ID, Route: c.Route, Phase: c.Phase, PlannedReceipt: c.ReceiptID, RecoveryRevision: strconv.Itoa(len(c.ReadRecoveries))}
		if c.Call != nil {
			v.Call = c.Call.ID
		}
		if c.Receipt != nil {
			v.Receipt = c.Receipt.ID
		}
		if c.Output != nil {
			v.OutputManifest = c.Output.Output.ManifestHash
		}
		out.Commands = append(out.Commands, v)
	}
	return out, nil
}
func (s *Store) ControlBase() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Config.ControlBase
}
func (s *Store) validate() error {
	if s.state.Profile != Profile || s.state.Config.Validate() != nil || !cipherwire.ValidHash(s.state.Binding) || len(s.state.Commands) > MaximumCommands {
		return ErrState
	}
	seen := map[string]bool{}
	callIDs, objects, streams := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range s.state.Commands {
		if seen[c.ID] || seen[c.RequestKey] || s.validCommand(c) != nil {
			return ErrState
		}
		seen[c.ID] = true
		seen[c.RequestKey] = true
		if c.Call != nil {
			x := c.Call.Input.Context
			if callIDs[c.Call.ID] || objects[x.Object] || streams[x.Stream] {
				return ErrState
			}
			callIDs[c.Call.ID], objects[x.Object], streams[x.Stream] = true, true, true
		}
	}
	return nil
}
func (s *Store) validCommand(c command) error {
	r, ok := s.route(c.Route)
	if !ok || !ids.Valid(c.ID) || !ids.Valid(c.ClientCall) || !ids.Valid(c.ReceiptID) || !validKey(c.ReceiptKey) || !cipherwire.ValidHash(c.RequestKey) || !cipherwire.ValidHash(c.RequestBody) {
		return ErrState
	}
	at, e := cipherwire.CanonicalTime(c.Created)
	if e != nil || string(c.Spec.Protocol) != r.Approval.Protocol || c.Spec.Model != r.Approval.PublicModel || c.Spec.InputLimit < 1 || c.Spec.InputLimit > r.Approval.InputLimit || c.Spec.OutputLimit < 1 || c.Spec.OutputLimit > r.Approval.OutputLimit {
		return ErrState
	}
	switch c.Phase {
	case "PREPARING":
		if c.Call != nil || c.InputCipher != nil || len(c.Lease)+len(c.Manifest) != 0 || c.Output != nil || c.OutputCipher != nil || c.Receipt != nil || c.Spec.Call != "" || c.EvidenceHash != "" || len(c.ReadRecoveries) != 0 {
			return ErrState
		}
		return nil
	case "PREPARED", "SEALING", "INPUT_READY", "ISSUING", "WAITING", "RECEIVING", "READING", "READ_AUTHORIZED", "RECEIPT_PENDING", "RECEIPT_RECORDED":
	default:
		return ErrState
	}
	if c.Call == nil || c.Call.Profile != blindwire.CallProfile || c.Call.ID != c.Call.Input.Call || c.Spec.Call != c.Call.ID || c.Spec.Validate() != nil || checkInput(c.Call.Input, r.Approval, at) != nil {
		return ErrState
	}
	if c.InputCipher != nil && (!c.InputCipher.Handle.Validate() || c.InputCipher.Manifest.Hash() != c.InputCipher.Handle.ManifestHash || c.InputCipher.Bytes != c.InputCipher.Manifest.CipherBytes) {
		return ErrState
	}
	if c.Phase != "PREPARED" && c.Phase != "SEALING" && c.InputCipher == nil {
		return ErrState
	}
	if len(c.Lease) > 0 || len(c.Manifest) > 0 {
		accepted, e := s.accept(c, at, true)
		if e != nil || c.Spec.InputLimit != accepted.Manifest().InputLimit || c.Spec.OutputLimit > accepted.Manifest().OutputLimit {
			return ErrState
		}
		if c.EvidenceHash != "" && c.EvidenceHash != blindexecution.HistoricalDigest(accepted.Verified(), accepted.Manifest()) {
			return ErrState
		}
	}
	if c.EvidenceHash != "" && (!cipherwire.ValidHash(c.EvidenceHash) || len(c.Lease) == 0) {
		return ErrState
	}
	leaseRequired := c.Phase == "WAITING" || c.Phase == "RECEIVING" || c.Phase == "READING" || c.Phase == "READ_AUTHORIZED" || c.Phase == "RECEIPT_PENDING" || c.Phase == "RECEIPT_RECORDED"
	if leaseRequired && (len(c.Lease) == 0 || len(c.Manifest) == 0) {
		return ErrState
	}
	if c.Output != nil {
		if _, _, e = s.outputBinding(c, at); e != nil {
			return ErrState
		}
	}
	if c.Output != nil && (c.Output.State != "READY" || c.Output.Output.State != "READY" || c.Output.Receipt != nil) {
		return ErrState
	}
	if c.OutputCipher != nil && (c.Output == nil || !c.OutputCipher.Handle.Validate() || c.OutputCipher.Manifest.Hash() != c.Output.Output.ManifestHash || c.OutputCipher.Handle.ManifestHash != c.Output.Output.ManifestHash || c.OutputCipher.Bytes != c.OutputCipher.Manifest.CipherBytes) {
		return ErrState
	}
	outputRequired := c.Phase == "RECEIVING" || c.Phase == "READING" || c.Phase == "READ_AUTHORIZED" || c.Phase == "RECEIPT_PENDING" || c.Phase == "RECEIPT_RECORDED"
	if outputRequired && c.Output == nil {
		return ErrState
	}
	if (c.Phase == "READING" || c.Phase == "READ_AUTHORIZED") && c.OutputCipher == nil {
		return ErrState
	}
	if c.Receipt != nil {
		if c.Phase != "RECEIPT_PENDING" && c.Phase != "RECEIPT_RECORDED" {
			return ErrState
		}
		created, e := cipherwire.CanonicalTime(c.Receipt.Created)
		if e != nil || c.Output == nil || c.Receipt.ID != c.ReceiptID || c.Receipt.Verify(c.Output.Output, created) != nil {
			return ErrState
		}
	}
	if (c.Phase == "RECEIPT_PENDING" || c.Phase == "RECEIPT_RECORDED") && (c.Receipt == nil || c.OutputCipher == nil) {
		return ErrState
	}
	if !validReadRecoveries(c) {
		return ErrState
	}
	return nil
}

func originalTransition(old, next command) bool {
	if old.ID != next.ID || old.Route != next.Route || old.RequestKey != next.RequestKey || old.RequestBody != next.RequestBody || old.Created != next.Created || old.ClientCall != next.ClientCall || old.ReceiptID != next.ReceiptID || old.ReceiptKey != next.ReceiptKey {
		return false
	}
	a, b := old.Spec, next.Spec
	a.Call, b.Call = "", ""
	a.InputLimit, b.InputLimit = 0, 0
	if a != b || old.Spec.Call != "" && old.Spec.Call != next.Spec.Call || next.Spec.InputLimit > old.Spec.InputLimit || len(old.Lease) > 0 && next.Spec.InputLimit != old.Spec.InputLimit {
		return false
	}
	for _, pair := range [][2]any{{old.Call, next.Call}, {old.InputCipher, next.InputCipher}, {old.Output, next.Output}, {old.OutputCipher, next.OutputCipher}, {old.Receipt, next.Receipt}} {
		if !isNil(pair[0]) && string(canonical(pair[0])) != string(canonical(pair[1])) {
			return false
		}
	}
	if len(old.Lease) > 0 && string(old.Lease) != string(next.Lease) || len(old.Manifest) > 0 && string(old.Manifest) != string(next.Manifest) {
		return false
	}
	if old.EvidenceHash != next.EvidenceHash && !(old.Phase == "ISSUING" && next.Phase == "WAITING" && len(old.Lease) == 0 && old.EvidenceHash == "") {
		return false
	}
	if len(next.ReadRecoveries) < len(old.ReadRecoveries) || len(next.ReadRecoveries) > len(old.ReadRecoveries)+1 {
		return false
	}
	for i, a := range old.ReadRecoveries {
		if next.ReadRecoveries[i] != a {
			return false
		}
	}
	if len(next.ReadRecoveries) == len(old.ReadRecoveries)+1 {
		if old.Phase != "READING" || old.Receipt != nil {
			return false
		}
		a := next.ReadRecoveries[len(old.ReadRecoveries)]
		return !a.Adopted && next.Phase == "READ_AUTHORIZED" || a.Adopted && next.Phase == "RECEIPT_RECORDED"
	}
	allowed := map[string]string{"PREPARING": "PREPARED", "PREPARED": "SEALING", "SEALING": "INPUT_READY", "INPUT_READY": "ISSUING", "ISSUING": "WAITING", "WAITING": "RECEIVING", "RECEIVING": "READING", "READING": "RECEIPT_PENDING", "RECEIPT_PENDING": "RECEIPT_RECORDED"}
	return allowed[old.Phase] == next.Phase || old.Phase == "RECEIVING" && next.Phase == "RECEIVING" || old.Phase == "READ_AUTHORIZED" && next.Phase == "READING"
}
func isNil(value any) bool { return string(canonical(value)) == "null" }
