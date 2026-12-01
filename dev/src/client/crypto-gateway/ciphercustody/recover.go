package ciphercustody

import (
	"context"
	"io"
	"time"
)

// RecoverReady opens an existing exact descriptor only. It never reserves a
// new object, invokes a producer or repairs an interrupted/unknown file.
func (s *Store) RecoverReady(ctx context.Context, d Descriptor, now time.Time) (Result, error) {
	if ctx == nil || d.Validate(now) != nil {
		return Result{}, ErrScope
	}
	s.mu.Lock()
	if !s.readyLocked() {
		s.mu.Unlock()
		return Result{}, ErrClosed
	}
	var result Result
	found := false
	for _, r := range s.state.Objects {
		if r.Descriptor.Hash() != d.Hash() {
			continue
		}
		if r.State != "READY" || r.Manifest == nil {
			s.mu.Unlock()
			return Result{}, ErrInterrupted
		}
		result = Result{Handle: Handle{ID: r.ID, DescriptorHash: r.Descriptor.Hash(), ManifestHash: r.Manifest.Hash()}, Manifest: *r.Manifest, Bytes: r.Bytes, Replayed: true}
		found = true
		break
	}
	s.mu.Unlock()
	if !found {
		return Result{}, ErrScope
	}
	if err := s.WithOriginal(ctx, d, result.Handle, now, func(context.Context, io.Reader) error { return nil }); err != nil {
		return Result{}, err
	}
	return result, nil
}
