package segmentedcache

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/json"
	"io"
	"sync"
	"time"
)

func (s *Store) dataAEAD(v entry) (cipher.AEAD, error) {
	key := s.derive("P11/LOCAL_SEGMENTED/DATA/1", v.Handle.ID+"\x00"+v.Handle.ScopeHash)
	defer clear(key)
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}
func nonce(index int64) []byte {
	n := make([]byte, 12)
	copy(n, "SG01")
	binary.BigEndian.PutUint64(n[4:], uint64(index))
	return n
}
func segmentAAD(binding string, v entry, index int64, size int) []byte {
	raw, _ := json.Marshal(struct {
		Profile, Suite, Root, ID, Scope string
		Index                           int64
		Bytes                           int
	}{Profile, Suite, binding, v.Handle.ID, v.Handle.ScopeHash, index, size})
	return raw
}
func ownFile(ctx context.Context, f File) func() error {
	done := make(chan struct{})
	var result error
	stop := context.AfterFunc(ctx, func() { result = f.Close(); close(done) })
	var once sync.Once
	return func() error {
		once.Do(func() {
			if stop() {
				result = f.Close()
			} else {
				<-done
			}
		})
		return result
	}
}

type writer struct {
	ctx            context.Context
	file           File
	g              cipher.AEAD
	entry          entry
	binding        string
	buffer         []byte
	written, index int64
	failed         bool
}

func (w *writer) Write(raw []byte) (int, error) {
	if w.failed || w.ctx.Err() != nil {
		return 0, ErrClosed
	}
	if int64(len(raw)) > w.entry.Scope.Maximum-w.written-int64(len(w.buffer)) {
		w.failed = true
		return 0, ErrCapacity
	}
	accepted := 0
	for len(raw) > 0 {
		if w.ctx.Err() != nil {
			w.failed = true
			return accepted, ErrClosed
		}
		n := min(SegmentBytes-len(w.buffer), len(raw))
		w.buffer = append(w.buffer, raw[:n]...)
		accepted += n
		raw = raw[n:]
		if len(w.buffer) == SegmentBytes {
			if e := w.flush(); e != nil {
				return accepted, e
			}
		}
	}
	return accepted, nil
}
func (w *writer) flush() error {
	if w.failed || w.ctx.Err() != nil {
		return ErrClosed
	}
	if len(w.buffer) == 0 {
		return nil
	}
	encrypted := w.g.Seal(nil, nonce(w.index), w.buffer, segmentAAD(w.binding, w.entry, w.index, len(w.buffer)))
	defer clear(encrypted)
	for len(encrypted) > 0 {
		if w.ctx.Err() != nil {
			w.failed = true
			return ErrClosed
		}
		n, e := w.file.Write(encrypted)
		if e != nil || n < 1 || n > len(encrypted) {
			w.failed = true
			return ErrState
		}
		encrypted = encrypted[n:]
	}
	w.written += int64(len(w.buffer))
	w.index++
	clear(w.buffer)
	w.buffer = w.buffer[:0]
	return nil
}

// Produce journals a new unique key/nonce domain and complete disk reservation
// BEFORE file creation or the private producer. Interrupted writes are retained
// and never automatically invoked again. READY replays without the producer.
func (s *Store) Produce(parent context.Context, scope Scope, now time.Time, produce func(context.Context, io.Writer) error) (_ Result, answer error) {
	if s == nil || parent == nil || parent.Err() != nil || scope.Validate(now) != nil || produce == nil {
		return Result{}, ErrScope
	}
	s.mu.Lock()
	if !s.readyLocked() {
		s.mu.Unlock()
		return Result{}, ErrClosed
	}
	old, exists := s.headLocked(scope.Hash())
	generation := int64(1)
	if exists {
		if old.Scope != scope {
			s.mu.Unlock()
			return Result{}, ErrScope
		}
		if old.State == "READY" {
			s.mu.Unlock()
			return Result{old.Handle, old.Bytes, true}, nil
		}
		if old.State != "RETIRED" {
			s.mu.Unlock()
			return Result{}, ErrInterrupted
		}
		generation = old.Handle.Generation + 1
	}
	if generation >= 2147483646 || len(s.state.Entries) >= MaximumHistory {
		s.mu.Unlock()
		return Result{}, ErrCapacity
	}
	var reserved int64
	heads := map[string]string{}
	for _, v := range s.state.Entries {
		reserved += v.Reserved
		heads[v.Handle.ScopeHash] = v.State
	}
	liveObjects := 0
	for _, state := range heads {
		if state != "RETIRED" {
			liveObjects++
		}
	}
	capacity := int64(0)
	for _, c := range s.state.Policy.Bytes {
		capacity = capacity*10 + int64(c-'0')
	}
	if liveObjects >= s.state.Policy.Objects || cipherSize(scope.Maximum) > capacity-reserved {
		s.mu.Unlock()
		return Result{}, ErrCapacity
	}
	id, e := newID()
	if e != nil {
		s.mu.Unlock()
		return Result{}, e
	}
	for _, previous := range s.state.Entries {
		if previous.Handle.ID == id {
			s.mu.Unlock()
			return Result{}, ErrState
		}
	}
	v := entry{Handle: Handle{id, scope.Hash(), generation}, Scope: scope, State: "WRITING", File: "segment-object-" + id + ".bin", Reserved: cipherSize(scope.Maximum)}
	expires, _ := time.Parse(time.RFC3339Nano, scope.Expires)
	bounded, cancel := context.WithDeadline(parent, expires)
	defer cancel()
	active, end, e := s.beginUseLocked(bounded, id)
	if e != nil {
		s.mu.Unlock()
		return Result{}, e
	}
	s.state.Entries = append(s.state.Entries, v)
	e = s.saveLocked()
	s.mu.Unlock()
	defer end()
	if e != nil {
		return Result{}, e
	}
	file, e := s.files.Create(v.File)
	if e != nil {
		return Result{}, ErrState
	}
	closeFile := ownFile(active, file)
	defer closeFile()
	g, e := s.dataAEAD(v)
	if e != nil {
		return Result{}, ErrState
	}
	w := &writer{ctx: active, file: file, g: g, entry: v, binding: s.state.Binding, buffer: make([]byte, 0, SegmentBytes)}
	defer func() { clear(w.buffer[:cap(w.buffer)]) }()
	if active.Err() != nil {
		return Result{}, ErrInterrupted
	}
	if e = produce(active, w); e != nil {
		return Result{}, e
	}
	if w.failed || active.Err() != nil {
		return Result{}, ErrInterrupted
	}
	if e = w.flush(); e != nil {
		return Result{}, e
	}
	if w.written == 0 {
		return Result{}, ErrState
	}
	if file.Sync() != nil {
		return Result{}, ErrState
	}
	stat, e := file.Stat()
	if e != nil || !stat.Mode().IsRegular() || stat.Size() != cipherSize(w.written) {
		return Result{}, ErrState
	}
	if e = closeFile(); e != nil {
		return Result{}, ErrState
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.readyLocked() || active.Err() != nil || scope.Validate(time.Now().UTC()) != nil {
		return Result{}, ErrInterrupted
	}
	current, e := s.entryLocked(v.Handle)
	if e != nil || current.State != "WRITING" {
		return Result{}, ErrState
	}
	current.Bytes = w.written
	current.State = "READY"
	if s.saveLocked() != nil {
		return Result{}, ErrState
	}
	return Result{v.Handle, w.written, false}, nil
}
