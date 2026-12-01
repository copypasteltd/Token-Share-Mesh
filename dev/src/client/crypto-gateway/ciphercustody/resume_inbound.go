package ciphercustody

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"os"
	"p11.local/compute/client/protocol/cipherstream"
	"p11.local/compute/shared/cipherwire"
	"sync"
	"time"
)

// ResumeFiles opens only the already registered original file for read/append.
// Implementations must retain the enclosing OS-root/single-writer identity and
// reject replacements/symlinks. It is optional; no fallback chooses a new
// filename/intent. A registered zero-byte intent may create its original name.
type ResumeFiles interface{ OpenForResume(string) (File, error) }

func ownSource(ctx context.Context, source io.ReadCloser) func() error {
	closed := make(chan struct{})
	var err error
	stop := context.AfterFunc(ctx, func() { err = source.Close(); close(closed) })
	var once sync.Once
	return func() error {
		once.Do(func() {
			if stop() {
				err = source.Close()
			} else {
				<-closed
			}
		})
		return err
	}
}
func comparePrefix(ctx context.Context, file io.Reader, source io.Reader, count int64) error {
	a, b := make([]byte, CopyBufferBytes), make([]byte, CopyBufferBytes)
	defer clear(a)
	defer clear(b)
	for count > 0 {
		if ctx.Err() != nil {
			return ErrClosed
		}
		n := int(min(int64(len(a)), count))
		if _, e := io.ReadFull(file, a[:n]); e != nil {
			return ErrState
		}
		if _, e := io.ReadFull(source, b[:n]); e != nil {
			return ErrInterrupted
		}
		if !bytes.Equal(a[:n], b[:n]) {
			return ErrScope
		}
		clear(a[:n])
		clear(b[:n])
		count -= int64(n)
	}
	return nil
}

// ResumeInbound appends original incoming ciphertext only. It never invokes a
// producer, encrypts, generates a stream/key, changes an epoch, truncates an
// existing prefix or reserves another object. OUTBOUND remains non-resumable.
func (s *Store) ResumeInbound(parent context.Context, d Descriptor, m cipherstream.Manifest, source io.ReadCloser, now time.Time) (_ Result, answer error) {
	if source == nil {
		return Result{}, ErrScope
	}
	defer source.Close()
	if parent == nil || parent.Err() != nil || d.Validate(now) != nil || d.Origin != "INBOUND" || d.InboundManifest != m.Hash() || m.Expires != d.ManifestExpiry || m.Signer != d.Context.SenderKey {
		return Result{}, ErrScope
	}
	expected, err := d.Expected()
	total, te := cipherstream.Counter(m.CipherBytes, false, 63)
	message, me := cipherwire.SigningBytes("MANIFEST_SIGNATURE", m.Unsigned(), 8192)
	sig, se := cipherwire.Decode64(m.Signature, ed25519.SignatureSize)
	if err != nil || te != nil || total > uint64(d.maximum()) || me != nil || se != nil || !ed25519.Verify(expected.SenderPublic, message, sig) {
		return Result{}, ErrScope
	}
	s.mu.Lock()
	if !s.readyLocked() {
		s.mu.Unlock()
		return Result{}, ErrClosed
	}
	var original entry
	found := false
	for _, r := range s.state.Objects {
		if r.Descriptor.Context.Object == d.Context.Object {
			if r.Descriptor.Hash() != d.Hash() {
				s.mu.Unlock()
				return Result{}, ErrScope
			}
			original = r
			found = true
			break
		}
	}
	if !found {
		s.mu.Unlock()
		return Result{}, ErrScope
	}
	if original.State == "READY" {
		s.mu.Unlock()
		return s.RecoverReady(parent, d, now)
	}
	if original.State != "INTERRUPTED" {
		s.mu.Unlock()
		return Result{}, ErrPending
	}
	for _, u := range s.uses {
		if u.id == original.ID {
			s.mu.Unlock()
			return Result{}, ErrPending
		}
	}
	prefix, pe := cipherstream.Counter(original.Bytes, true, 63)
	if pe != nil || prefix > total {
		s.mu.Unlock()
		return Result{}, ErrState
	}
	files, ok := s.files.(ResumeFiles)
	if !ok {
		s.mu.Unlock()
		return Result{}, ErrScope
	}
	expires, _ := cipherstream.CanonicalTime(d.ManifestExpiry)
	ctx, done, err := s.beginUseLocked(parent, original.ID, expires)
	s.mu.Unlock()
	if err != nil {
		return Result{}, err
	}
	defer done()
	closeSource := ownSource(ctx, source)
	defer closeSource()
	file, err := files.OpenForResume(original.File)
	if errors.Is(err, os.ErrNotExist) && prefix == 0 {
		file, err = s.files.Create(original.File)
	}
	if err != nil {
		return Result{}, ErrState
	}
	closeFile := ownFile(ctx, file)
	defer closeFile()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(prefix) {
		return Result{}, ErrState
	}
	if at, err := file.Seek(0, io.SeekStart); err != nil || at != 0 {
		return Result{}, ErrState
	}
	if err = comparePrefix(ctx, file, source, int64(prefix)); err != nil {
		return Result{}, err
	}
	s.mu.Lock()
	changed := false
	for i := range s.state.Objects {
		r := &s.state.Objects[i]
		if r.ID == original.ID {
			if !s.readyLocked() || ctx.Err() != nil || r.State != "INTERRUPTED" || r.Bytes != original.Bytes || r.Descriptor.Hash() != d.Hash() {
				s.mu.Unlock()
				return Result{}, ErrClosed
			}
			r.State = "WRITING"
			changed = true
			break
		}
	}
	if !changed || s.saveLocked() != nil {
		s.mu.Unlock()
		return Result{}, ErrState
	}
	s.mu.Unlock()
	w := &boundedSink{ctx: ctx, file: file, maximum: int64(total), written: int64(prefix)}
	defer func() {
		if answer == nil {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.state.Objects {
			r := &s.state.Objects[i]
			if r.ID != original.ID {
				continue
			}
			if r.State == "WRITING" {
				r.State = "INTERRUPTED"
				r.Bytes = decimal(w.written)
				if s.saveLocked() != nil {
					answer = ErrState
				}
			}
			break
		}
	}()
	buffer := make([]byte, CopyBufferBytes)
	defer clear(buffer)
	empty := 0
	for {
		if ctx.Err() != nil {
			return Result{}, ErrClosed
		}
		n, re := source.Read(buffer)
		if n < 0 || n > len(buffer) {
			return Result{}, ErrState
		}
		if n > 0 {
			empty = 0
			if _, err = w.Write(buffer[:n]); err != nil {
				return Result{}, err
			}
			clear(buffer[:n])
		} else if re == nil {
			empty++
			if empty > 8 {
				return Result{}, io.ErrNoProgress
			}
		}
		if re == io.EOF {
			break
		}
		if re != nil {
			return Result{}, ErrInterrupted
		}
	}
	if w.written != int64(total) || w.failed || ctx.Err() != nil {
		return Result{}, ErrInterrupted
	}
	if closeSource() != nil || file.Sync() != nil {
		return Result{}, ErrState
	}
	if at, err := file.Seek(0, io.SeekStart); err != nil || at != 0 {
		return Result{}, ErrState
	}
	summary, err := cipherstream.InspectOpaque(file, expected, m, time.Now().UTC())
	if err != nil || summary.CipherBytes != int64(total) || closeFile() != nil || ctx.Err() != nil {
		return Result{}, ErrState
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.readyLocked() || ctx.Err() != nil {
		return Result{}, ErrClosed
	}
	for i := range s.state.Objects {
		r := &s.state.Objects[i]
		if r.ID != original.ID {
			continue
		}
		if r.State != "WRITING" || r.Descriptor.Hash() != d.Hash() {
			return Result{}, ErrState
		}
		copy := m
		r.State = "READY"
		r.Bytes = m.CipherBytes
		r.Manifest = &copy
		if s.saveLocked() != nil {
			return Result{}, ErrState
		}
		return result(*r, true), nil
	}
	return Result{}, ErrState
}
