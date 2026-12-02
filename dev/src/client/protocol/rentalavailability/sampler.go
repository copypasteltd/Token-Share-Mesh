package rentalavailability

import (
	"errors"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/client/protocol/rentalaccess"
	"strconv"
	"time"
)

var ErrClock = errors.New("sampled rental capture clock unsafe; keep reports and stop this capture")

// Sample is an internal lifecycle observation. It is not a caller-selected
// billing interval. ElapsedUS comes from one process-local monotonic origin.
type Sample struct {
	At                                time.Time
	ElapsedUS                         int64
	Scope                             rentalaccess.CleanupScope
	Local, PhysicalHash, ApprovalHash string
	Control                           rentalaccess.Control
	Until                             time.Time
}

func (s Sample) valid() bool {
	if s.At.IsZero() || s.ElapsedUS < 0 || s.Until.IsZero() || !s.At.Before(s.Until) || !validScope(s.Scope) {
		return false
	}
	if _, e := Counter(s.Local, false); e != nil {
		return false
	}
	if !executionlease.Hash(s.PhysicalHash) || !executionlease.Hash(s.ApprovalHash) {
		return false
	}
	if _, e := rentalaccess.ReadyTimestamp(s.At.Format(time.RFC3339Nano)); e != nil {
		return false
	}
	c, o := s.Control, s.Scope
	if _, e := c.Message(); e != nil || c.Decision != "ALLOW" || c.Session != o.Session || c.Order != o.Order || c.Seller != o.Seller || c.Device != o.Device || c.Resource != o.Resource || c.Generation != o.Generation || c.EnvironmentHash != o.EnvironmentHash || c.ManifestHash != o.ExecutionManifestHash {
		return false
	}
	issued, e := rentalaccess.ReadyTimestamp(c.Issued)
	if e != nil || s.At.Before(issued) {
		return false
	}
	expires, e := rentalaccess.ReadyTimestamp(c.Expires)
	if e != nil || !s.At.Before(expires) {
		return false
	}
	return true
}

const zeroHash = "0000000000000000000000000000000000000000000000000000000000000000"

func sameSampleOwner(a, b Sample) bool {
	return a.Scope == b.Scope && a.Local == b.Local && a.PhysicalHash == b.PhysicalHash && a.ApprovalHash == b.ApprovalHash && a.Control == b.Control && a.Until.Equal(b.Until)
}

// Sampler never fills a gap. Every output ends at the last successful sample;
// revoke/stop/error do not extend it to the time they were noticed. Clock
// anomalies are sticky for this capture, including across ordinary gaps.
type Sampler struct {
	first, last        Sample
	count, gap         int64
	open, seen, unsafe bool
}

func (s *Sampler) Unsafe() bool { return s == nil || s.unsafe }
func (s *Sampler) start(v Sample) {
	s.first = v
	s.last = v
	s.count = 1
	s.gap = 0
	s.open = true
	s.seen = true
}
func (s *Sampler) take() *Report {
	if !s.open {
		return nil
	}
	s.open = false
	span := s.last.ElapsedUS - s.first.ElapsedUS
	if s.count < 2 || span < 1000 || s.last.At.Sub(s.first.At) < time.Millisecond {
		return nil
	}
	r := &Report{Profile: Profile, Sampling: SamplingProfile, Scope: s.first.Scope, Local: s.first.Local, PhysicalHash: s.first.PhysicalHash, ApprovalHash: s.first.ApprovalHash, Begins: s.first.At.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano), Ends: s.last.At.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano), MonotonicBeginUS: strconv.FormatInt(s.first.ElapsedUS, 10), MonotonicEndUS: strconv.FormatInt(s.last.ElapsedUS, 10), Samples: s.count, MaximumGapUS: s.gap, Control: s.first.Control}
	return r
}
func (s *Sampler) Cut() *Report {
	if s == nil {
		return nil
	}
	return s.take()
}
func (s *Sampler) Push(v Sample) (*Report, error) {
	if s == nil || s.unsafe {
		return nil, ErrClock
	}
	v.At = v.At.UTC().Truncate(time.Microsecond)
	if s.seen {
		if v.ElapsedUS < 0 || v.ElapsedUS <= s.last.ElapsedUS || v.At.IsZero() {
			s.unsafe = true
			return s.take(), ErrClock
		}
		elapsed := v.ElapsedUS - s.last.ElapsedUS
		if elapsed <= 0 || elapsed > int64((365*24*time.Hour)/time.Microsecond) {
			s.unsafe = true
			return s.take(), ErrClock
		}
		wall := v.At.Sub(s.last.At)
		skew := wall - time.Duration(elapsed)*time.Microsecond
		if skew < 0 {
			skew = -skew
		}
		if elapsed <= 0 || !v.At.After(s.last.At) || elapsed > int64((365*24*time.Hour)/time.Microsecond) || skew > MaximumClockSkew {
			s.unsafe = true
			return s.take(), ErrClock
		}
	}
	if !v.valid() {
		return s.take(), ErrReport
	}
	if !s.open {
		s.start(v)
		return nil, nil
	}
	elapsed := v.ElapsedUS - s.last.ElapsedUS
	if !sameSampleOwner(s.first, v) || elapsed > int64(MaximumGap/time.Microsecond) {
		out := s.take()
		s.start(v)
		return out, nil
	}
	total := v.ElapsedUS - s.first.ElapsedUS
	// One maximum-span output plus a new segment sharing only its boundary.
	var out *Report
	if total > int64(MaximumSpan/time.Microsecond) || v.At.Sub(s.first.At) > MaximumSpan || s.count >= 128 {
		previous := s.last
		out = s.take()
		s.start(previous)
	}
	drift := v.At.Sub(s.first.At) - time.Duration(v.ElapsedUS-s.first.ElapsedUS)*time.Microsecond
	if drift < 0 {
		drift = -drift
	}
	if drift > MaximumClockSkew {
		s.unsafe = true
		if out != nil {
			return out, ErrClock
		}
		return s.take(), ErrClock
	}
	s.last = v
	s.count++
	if elapsed > s.gap {
		s.gap = elapsed
	}
	if out != nil {
		return out, nil
	}
	if v.ElapsedUS-s.first.ElapsedUS == int64(MaximumSpan/time.Microsecond) {
		out = s.take()
		s.start(v)
	}
	return out, nil
}
