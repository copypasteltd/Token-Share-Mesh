package segmentedcache

import (
	"context"
	"crypto/cipher"
	"io"
	"sync/atomic"
	"time"
)

type Reader struct {
	s     *Store
	ctx   context.Context
	entry entry
	file  File
	g     cipher.AEAD
	live  atomic.Bool
}

func (r *Reader) Size() int64 { return r.entry.Bytes }
func (r *Reader) ReadAt(target []byte, offset int64) (int, error) {
	if !r.live.Load() || r.ctx.Err() != nil {
		return 0, ErrClosed
	}
	if offset < 0 {
		return 0, ErrScope
	}
	if len(target) == 0 {
		if offset > r.entry.Bytes {
			return 0, io.EOF
		}
		return 0, nil
	}
	if offset >= r.entry.Bytes {
		return 0, io.EOF
	}
	want := min(int64(len(target)), r.entry.Bytes-offset)
	copied := 0
	for int64(copied) < want {
		if r.ctx.Err() != nil || !r.live.Load() {
			return copied, ErrClosed
		}
		at := offset + int64(copied)
		index := at / SegmentBytes
		// Never hold the lifecycle mutex during native file IO: cancellation must
		// be able to close this exact handle before the reader joins.
		r.s.cacheMu.Lock()
		r.s.mu.Lock()
		ready := r.s.readyLocked()
		r.s.mu.Unlock()
		if !ready {
			r.s.cacheMu.Unlock()
			return copied, ErrClosed
		}
		slot := -1
		for i, v := range r.s.lru {
			if v.id == r.entry.Handle.ID && v.index == index && len(v.plain) > 0 {
				slot = i
				break
			}
		}
		if slot < 0 {
			slot = 0
			if r.s.lru[0].plain != nil && (r.s.lru[1].plain == nil || r.s.lru[1].stamp < r.s.lru[0].stamp) {
				slot = 1
			}
			clear(r.s.lru[slot].plain)
			r.s.lru[slot] = cachedSegment{}
			size := int(min(int64(SegmentBytes), r.entry.Bytes-index*SegmentBytes))
			encrypted := make([]byte, size+16)
			if _, e := r.file.Seek(index*(SegmentBytes+16), io.SeekStart); e != nil {
				clear(encrypted)
				r.s.cacheMu.Unlock()
				return copied, ErrState
			}
			_, e := io.ReadFull(r.file, encrypted)
			if e != nil {
				clear(encrypted)
				r.s.cacheMu.Unlock()
				return copied, ErrState
			}
			plain, e := r.g.Open(nil, nonce(index), encrypted, segmentAAD(r.s.state.Binding, r.entry, index, size))
			clear(encrypted)
			if e != nil || len(plain) != size {
				clear(plain)
				r.s.cacheMu.Unlock()
				return copied, ErrState
			}
			r.s.lru[slot] = cachedSegment{id: r.entry.Handle.ID, index: index, plain: plain}
		}
		if r.ctx.Err() != nil || !r.live.Load() {
			r.s.cacheMu.Unlock()
			return copied, ErrClosed
		}
		if r.s.stamp == ^uint64(0) {
			for i := range r.s.lru {
				r.s.lru[i].stamp = 0
			}
			r.s.stamp = 0
		}
		r.s.stamp++
		r.s.lru[slot].stamp = r.s.stamp
		segment := r.s.lru[slot].plain
		within := int(at % SegmentBytes)
		n := int(min(want-int64(copied), int64(len(segment)-within)))
		copy(target[copied:copied+n], segment[within:within+n])
		r.s.cacheMu.Unlock()
		copied += n
	}
	if copied < len(target) {
		return copied, io.EOF
	}
	return copied, nil
}

// WithReader keeps one actual native file and the original authorization
// context alive. ReadAt authenticates only requested immutable segments; there
// are at most TWO plaintext cache slots across the entire enclosing Store.
func (s *Store) WithReader(parent context.Context, scope Scope, handle Handle, now time.Time, read func(context.Context, *Reader) error) error {
	if s == nil || parent == nil || parent.Err() != nil || scope.Validate(now) != nil || !validHandle(handle) || handle.ScopeHash != scope.Hash() || read == nil {
		return ErrScope
	}
	s.mu.Lock()
	if !s.readyLocked() {
		s.mu.Unlock()
		return ErrClosed
	}
	head, ok := s.headLocked(handle.ScopeHash)
	if !ok || head.Handle != handle || head.Scope != scope || head.State != "READY" {
		s.mu.Unlock()
		return ErrInterrupted
	}
	expires, _ := time.Parse(time.RFC3339Nano, scope.Expires)
	bounded, cancel := context.WithDeadline(parent, expires)
	defer cancel()
	active, end, e := s.beginUseLocked(bounded, handle.ID)
	s.mu.Unlock()
	if e != nil {
		return e
	}
	defer end()
	file, e := s.files.Open(head.File)
	if e != nil {
		return ErrState
	}
	closeFile := ownFile(active, file)
	defer closeFile()
	stat, e := file.Stat()
	if e != nil || !stat.Mode().IsRegular() || stat.Size() != cipherSize(head.Bytes) {
		return ErrState
	}
	g, e := s.dataAEAD(head)
	if e != nil {
		return ErrState
	}
	reader := &Reader{s: s, ctx: active, entry: head, file: file, g: g}
	reader.live.Store(true)
	defer reader.live.Store(false)
	if e = read(active, reader); e != nil {
		return e
	}
	if active.Err() != nil {
		return ErrClosed
	}
	if e = closeFile(); e != nil {
		return ErrState
	}
	return nil
}

func (s *Store) Lookup(scope Scope, now time.Time) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.readyLocked() {
		return Result{}, ErrClosed
	}
	if scope.Validate(now) != nil {
		return Result{}, ErrScope
	}
	v, ok := s.headLocked(scope.Hash())
	if !ok {
		return Result{}, ErrState
	}
	if v.Scope != scope || v.State != "READY" {
		return Result{}, ErrInterrupted
	}
	return Result{v.Handle, v.Bytes, true}, nil
}

// CopyRange is internal to the already authenticated buyer SDK/asset adapter.
// It opens no HTTP endpoint and never permits a range outside the full object.
func (r *Reader) CopyRange(ctx context.Context, offset, length int64, write func(context.Context, []byte) error) error {
	if ctx == nil || ctx.Err() != nil || write == nil || offset < 0 || length < 0 || offset > r.Size() || length > r.Size()-offset {
		return ErrScope
	}
	buffer := make([]byte, SegmentBytes)
	defer clear(buffer)
	for length > 0 {
		if ctx.Err() != nil {
			return ErrClosed
		}
		n := int(min(length, int64(len(buffer))))
		read, e := r.ReadAt(buffer[:n], offset)
		if e != nil || read != n {
			return ErrState
		}
		if e = write(ctx, buffer[:n]); e != nil {
			return e
		}
		offset += int64(n)
		length -= int64(n)
	}
	return nil
}
