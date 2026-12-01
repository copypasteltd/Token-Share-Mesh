package segmentedcache

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"sync"
	"time"

	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/strictjson"
)

type entry struct {
	Handle   Handle `json:"handle"`
	Scope    Scope  `json:"original_scope"`
	State    string `json:"state"`
	File     string `json:"cipher_file"`
	Bytes    int64  `json:"plain_bytes"`
	Reserved int64  `json:"reserved_cipher_bytes"`
}
type diskState struct {
	Profile string  `json:"profile_id"`
	Suite   string  `json:"suite_id"`
	Binding string  `json:"root_binding"`
	Policy  Policy  `json:"policy"`
	Entries []entry `json:"entries"`
}
type activeUse struct {
	id     string
	cancel context.CancelFunc
}
type cachedSegment struct {
	id    string
	index int64
	plain []byte
	stamp uint64
}
type Store struct {
	mu                             sync.Mutex
	cacheMu                        sync.Mutex
	journal                        Journal
	files                          Files
	key                            []byte
	state                          diskState
	uses                           map[uint64]activeUse
	active                         sync.WaitGroup
	next, stamp                    uint64
	lru                            [2]cachedSegment
	closing, poisoned, maintenance bool
	retireHandle                   Handle
	retireDone                     chan struct{}
	retireRunning                  bool
	retireActive                   sync.WaitGroup
	once                           sync.Once
	done                           chan struct{}
}

func OpenOwned(j Journal, files Files, key []byte, binding string, create *Policy) (_ *Store, answer error) {
	if j == nil || files == nil || len(key) != 32 || !cipherwire.ValidHash(binding) {
		return nil, ErrScope
	}
	s := &Store{journal: j, files: files, key: append([]byte(nil), key...), uses: map[uint64]activeUse{}, done: make(chan struct{}), state: diskState{Profile: Profile, Suite: Suite, Binding: binding, Entries: []entry{}}}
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
		names, e := files.Names()
		if e != nil || len(names) != 0 {
			return nil, ErrState
		}
		s.state.Policy = *create
		if s.saveLocked() != nil {
			return nil, ErrState
		}
		return s, nil
	}
	if e != nil || len(raw) < 28 || len(raw) > MaximumJournalBytes {
		return nil, ErrState
	}
	g, e := s.metadataAEAD()
	if e != nil {
		return nil, ErrState
	}
	plain, e := g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], s.aad())
	if e != nil {
		return nil, ErrState
	}
	defer clear(plain)
	if strictjson.Decode(plain, &s.state, MaximumJournalBytes-28) != nil || s.state.Profile != Profile || s.state.Suite != Suite || s.state.Binding != binding || s.state.Policy.Validate() != nil || len(s.state.Entries) > MaximumHistory {
		return nil, ErrState
	}
	names, e := files.Names()
	if e != nil {
		return nil, ErrState
	}
	expected := map[string]bool{}
	latest := map[string]int64{}
	priorState := map[string]string{}
	ids := map[string]bool{}
	var reserved int64
	for _, v := range s.state.Entries {
		if !validHandle(v.Handle) || v.Scope.Hash() != v.Handle.ScopeHash || v.Scope.Validate(time.Unix(0, 0)) != nil || v.File != "segment-object-"+v.Handle.ID+".bin" || ids[v.Handle.ID] || v.Handle.Generation != latest[v.Handle.ScopeHash]+1 || v.Bytes < 0 || v.Bytes > v.Scope.Maximum {
			return nil, ErrState
		}
		if latest[v.Handle.ScopeHash] > 0 && priorState[v.Handle.ScopeHash] != "RETIRED" {
			return nil, ErrState
		}
		ids[v.Handle.ID] = true
		latest[v.Handle.ScopeHash] = v.Handle.Generation
		priorState[v.Handle.ScopeHash] = v.State
		switch v.State {
		case "WRITING":
			if v.Bytes != 0 || v.Reserved != cipherSize(v.Scope.Maximum) {
				return nil, ErrState
			}
		case "READY":
			if v.Bytes == 0 || v.Reserved != cipherSize(v.Scope.Maximum) {
				return nil, ErrState
			}
		case "RETIRING":
			if v.Reserved != cipherSize(v.Scope.Maximum) {
				return nil, ErrState
			}
		case "RETIRED":
			if v.Reserved != 0 {
				return nil, ErrState
			}
		default:
			return nil, ErrState
		}
		if v.State != "RETIRED" {
			expected[v.File] = true
			reserved += v.Reserved
		}
	}
	liveObjects := 0
	for _, state := range priorState {
		if state != "RETIRED" {
			liveObjects++
		}
	}
	if liveObjects > s.state.Policy.Objects {
		return nil, ErrState
	}
	capacity, _ := strconv.ParseInt(s.state.Policy.Bytes, 10, 64)
	if reserved > capacity {
		return nil, ErrState
	}
	for _, name := range names {
		if !expected[name] {
			return nil, ErrState
		}
		delete(expected, name)
	}
	// A journaled pre-create WRITING or explicit RETIRING may have no file. READY
	// must exist and match its immutable exact size; no orphan is auto-adopted.
	for _, v := range s.state.Entries {
		if v.State == "READY" {
			if expected[v.File] {
				return nil, ErrState
			}
			f, e := files.Open(v.File)
			if e != nil {
				return nil, ErrState
			}
			stat, se := f.Stat()
			ce := f.Close()
			if se != nil || ce != nil || !stat.Mode().IsRegular() || stat.Size() != cipherSize(v.Bytes) {
				return nil, ErrState
			}
		}
	}
	return s, nil
}
func (s *Store) derive(domain, context string) []byte {
	m := hmac.New(sha256.New, s.key)
	_, _ = m.Write([]byte(domain + "\x00" + context))
	return m.Sum(nil)
}
func (s *Store) metadataAEAD() (cipher.AEAD, error) {
	key := s.derive("P11/LOCAL_SEGMENTED/METADATA/1", s.state.Binding)
	defer clear(key)
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}
func (s *Store) aad() []byte { return []byte(Profile + "\x00" + Suite + "\x00" + s.state.Binding) }
func (s *Store) saveLocked() error {
	if s.poisoned {
		return ErrState
	}
	raw, e := json.Marshal(s.state)
	defer clear(raw)
	if e != nil || len(raw) > MaximumJournalBytes-28 {
		return s.failLocked()
	}
	g, e := s.metadataAEAD()
	if e != nil {
		return s.failLocked()
	}
	nonce := make([]byte, g.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		return s.failLocked()
	}
	sealed := g.Seal(nonce, nonce, raw, s.aad())
	defer clear(sealed)
	if s.journal.Commit(sealed) != nil {
		return s.failLocked()
	}
	return nil
}
func (s *Store) failLocked() error {
	s.poisoned = true
	for _, u := range s.uses {
		u.cancel()
	}
	return ErrState
}
func (s *Store) readyLocked() bool { return s != nil && !s.closing && !s.poisoned && !s.maintenance }
func (s *Store) headLocked(hash string) (entry, bool) {
	for i := len(s.state.Entries) - 1; i >= 0; i-- {
		if s.state.Entries[i].Handle.ScopeHash == hash {
			return s.state.Entries[i], true
		}
	}
	return entry{}, false
}
func (s *Store) entryLocked(h Handle) (*entry, error) {
	if !validHandle(h) {
		return nil, ErrScope
	}
	for i := range s.state.Entries {
		v := &s.state.Entries[i]
		if v.Handle.ID == h.ID {
			if v.Handle != h {
				return nil, ErrScope
			}
			return v, nil
		}
	}
	return nil, ErrState
}
func (s *Store) beginUseLocked(parent context.Context, id string) (context.Context, func(), error) {
	if parent == nil || parent.Err() != nil || !s.readyLocked() {
		return nil, nil, ErrClosed
	}
	if len(s.uses) >= MaximumUses || s.next == ^uint64(0) {
		return nil, nil, ErrCapacity
	}
	for _, u := range s.uses {
		if u.id == id {
			return nil, nil, ErrCapacity
		}
	}
	s.next++
	n := s.next
	ctx, cancel := context.WithCancel(parent)
	s.uses[n] = activeUse{id, cancel}
	s.active.Add(1)
	return ctx, func() {
		cancel()
		s.cacheMu.Lock()
		for i, v := range s.lru {
			if v.id == id {
				clear(s.lru[i].plain)
				s.lru[i] = cachedSegment{}
			}
		}
		s.cacheMu.Unlock()
		s.mu.Lock()
		delete(s.uses, n)
		s.mu.Unlock()
		s.active.Done()
	}, nil
}
func (s *Store) clearLRULocked() {
	for i := range s.lru {
		clear(s.lru[i].plain)
		s.lru[i] = cachedSegment{}
	}
}
func (s *Store) BeginClose() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.closing = true
	for _, u := range s.uses {
		u.cancel()
	}
	s.mu.Unlock()
}
func (s *Store) Close() {
	if s == nil {
		return
	}
	s.BeginClose()
	s.once.Do(func() {
		s.active.Wait()
		s.retireActive.Wait()
		s.mu.Lock()
		retired := s.retireDone
		s.mu.Unlock()
		if retired != nil {
			<-retired
		}
		s.cacheMu.Lock()
		s.clearLRULocked()
		s.cacheMu.Unlock()
		s.mu.Lock()
		clear(s.key)
		s.key = nil
		s.mu.Unlock()
		close(s.done)
	})
	<-s.done
}
func (s *Store) Snapshot() (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.poisoned {
		return Snapshot{}, ErrClosed
	}
	out := Snapshot{Profile: Profile, Policy: s.state.Policy, Objects: []PublicEntry{}}
	if s.maintenance {
		h := s.retireHandle
		out.Retiring = &h
	}
	for _, v := range s.state.Entries {
		out.Reserved += v.Reserved
		out.Objects = append(out.Objects, PublicEntry{v.Handle, v.State, v.Bytes, v.Scope.Expires})
	}
	return out, nil
}
func newID() (string, error) {
	raw := make([]byte, 16)
	if _, e := rand.Read(raw); e != nil {
		return "", ErrState
	}
	return hex.EncodeToString(raw), nil
}
