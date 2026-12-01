package segmentedcache

import (
	"context"
	"errors"
	"os"
	"time"
)

// Retire is an explicit local decision on one original cache generation. It
// cancels/joins actual uses, records RETIRING before deletion, and deletes only
// that registered file. The source ciphertext, original receipt and model
// execution are unchanged. A later rebuild receives a NEW id/key domain.
func (s *Store) Retire(ctx context.Context, in RetireRequest) error {
	return s.retire(ctx, in, false)
}
func (s *Store) retire(ctx context.Context, in RetireRequest, idleOnly bool) error {
	if s == nil || ctx == nil || ctx.Err() != nil || in.Validate() != nil {
		return ErrScope
	}
	s.mu.Lock()
	if s.closing || s.poisoned || (s.maintenance && s.retireHandle != in.Handle) {
		s.mu.Unlock()
		return ErrClosed
	}
	if s.retireRunning || (idleOnly && len(s.uses) > 0) {
		s.mu.Unlock()
		return ErrCapacity
	}
	v, e := s.entryLocked(in.Handle)
	if e != nil {
		s.mu.Unlock()
		return e
	}
	head, _ := s.headLocked(in.Handle.ScopeHash)
	if head.Handle != in.Handle {
		s.mu.Unlock()
		return ErrScope
	}
	if v.State == "RETIRED" {
		s.mu.Unlock()
		return nil
	}
	s.retireRunning = true
	s.retireActive.Add(1)
	defer func() { s.mu.Lock(); s.retireRunning = false; s.mu.Unlock(); s.retireActive.Done() }()
	cancels := []context.CancelFunc{}
	if !s.maintenance {
		s.maintenance = true
		s.retireHandle = in.Handle
		s.retireDone = make(chan struct{})
		for _, u := range s.uses {
			cancels = append(cancels, u.cancel)
		}
		done := s.retireDone
		go func() { s.active.Wait(); close(done) }()
	}
	done := s.retireDone
	s.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	select {
	case <-done:
	case <-ctx.Done():
		return ErrInterrupted
	}
	s.mu.Lock()
	v, e = s.entryLocked(in.Handle)
	if e != nil || s.closing || s.poisoned {
		s.maintenance = false
		s.mu.Unlock()
		return ErrClosed
	}
	v.State = "RETIRING"
	e = s.saveLocked()
	name := v.File
	s.mu.Unlock()
	if e != nil {
		s.mu.Lock()
		s.maintenance = false
		s.mu.Unlock()
		return e
	}
	s.cacheMu.Lock()
	s.clearLRULocked()
	s.cacheMu.Unlock()
	// A prior unknown Remove may already have removed this exact file. Only the
	// persisted RETIRING generation authorizes treating that absence as progress.
	e = s.files.Remove(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.maintenance = false
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return ErrInterrupted
	}
	if s.closing || s.poisoned {
		return ErrClosed
	}
	v, e = s.entryLocked(in.Handle)
	if e != nil || v.State != "RETIRING" {
		return ErrState
	}
	v.State = "RETIRED"
	v.Reserved = 0
	return s.saveLocked()
}
func (s *Store) RetireExpiredOne(ctx context.Context, now time.Time) (bool, error) {
	s.mu.Lock()
	if !s.readyLocked() {
		s.mu.Unlock()
		return false, ErrClosed
	}
	if len(s.uses) > 0 {
		s.mu.Unlock()
		return false, nil
	}
	var handle Handle
	for _, v := range s.state.Entries {
		end, e := time.Parse(time.RFC3339Nano, v.Scope.Expires)
		if e != nil {
			s.mu.Unlock()
			return false, ErrState
		}
		if !now.Before(end) && v.State != "RETIRED" {
			handle = v.Handle
			break
		}
	}
	s.mu.Unlock()
	if handle.ID == "" {
		return false, nil
	}
	e := s.retire(ctx, RetireRequest{Handle: handle, Decision: "RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD"}, true)
	if errors.Is(e, ErrCapacity) {
		return false, nil
	}
	return true, e
}
