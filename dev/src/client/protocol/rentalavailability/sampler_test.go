package rentalavailability_test

// CODE_FIRST / NOT_RUN. Pure samples cannot qualify hardware or paid hours.
import (
	"crypto/ed25519"
	"encoding/json"
	av "p11.local/compute/client/protocol/rentalavailability"
	"strconv"
	"testing"
	"time"
)

func sampleFixture(t testing.TB) av.Sample {
	t.Helper()
	r, _, _ := fixture(t)
	at, _ := time.Parse(time.RFC3339Nano, r.Begins)
	until, _ := time.Parse(time.RFC3339Nano, r.Control.Expires)
	return av.Sample{At: at, Scope: r.Scope, Local: r.Local, PhysicalHash: r.PhysicalHash, ApprovalHash: r.ApprovalHash, Control: r.Control, Until: until}
}
func step(base av.Sample, us int64) av.Sample {
	v := base
	v.At = base.At.Add(time.Duration(us) * time.Microsecond)
	v.ElapsedUS = us
	return v
}
func TestSamplerProducesBoundedActualSampleSpansAndCutsAtLastSample(t *testing.T) {
	base := sampleFixture(t)
	var s av.Sampler
	var reports []*av.Report
	for n := int64(0); n <= 51; n++ {
		r, e := s.Push(step(base, n*200000))
		if e != nil {
			t.Fatal(e)
		}
		if r != nil {
			reports = append(reports, r)
		}
	}
	reports = append(reports, s.Cut())
	if len(reports) != 2 || reports[0] == nil || reports[1] == nil || reports[0].Samples != 51 || reports[0].MaximumGapUS != 200000 || reports[0].MonotonicEndUS != "10000000" || reports[1].MonotonicBeginUS != "10000000" || reports[1].MonotonicEndUS != "10200000" {
		t.Fatal("bounded original segments", reports)
	}
	if s.Cut() != nil {
		t.Fatal("same original segment emitted twice")
	}
}
func TestSamplerNeverBridgesUnknownGapOrFailedLifecycleObservation(t *testing.T) {
	base := sampleFixture(t)
	var s av.Sampler
	for _, us := range []int64{0, 200000, 400000} {
		if r, e := s.Push(step(base, us)); r != nil || e != nil {
			t.Fatal("premature report", e)
		}
	}
	r, e := s.Push(step(base, 2000000))
	if e != nil || r == nil || r.MonotonicEndUS != "400000" {
		t.Fatal("unknown gap was filled", e)
	}
	_, _ = s.Push(step(base, 2200000))
	bad := step(base, 2400000)
	bad.Control.Decision = "STOP"
	r, e = s.Push(bad)
	if e == nil || r == nil || r.MonotonicBeginUS != "2000000" || r.MonotonicEndUS != "2200000" {
		t.Fatal("stop notice manufactured later time", e)
	}
	if r, e = s.Push(step(base, 4000000)); e != nil || r != nil {
		t.Fatal("gap reopening should create only one sample", e)
	}
	if s.Cut() != nil {
		t.Fatal("single sample manufactured an interval")
	}
}
func TestSamplerControlRefreshAndLocalCutoffChangesSplitOriginalReports(t *testing.T) {
	base := sampleFixture(t)
	for _, mode := range []string{"control", "cutoff"} {
		var s av.Sampler
		_, _ = s.Push(step(base, 0))
		_, _ = s.Push(step(base, 200000))
		v := step(base, 400000)
		if mode == "control" {
			v.Control.Sequence = "2"
		} else {
			v.Until = v.Until.Add(-time.Second)
		}
		r, e := s.Push(v)
		if e != nil || r == nil || r.Control != base.Control || r.MonotonicEndUS != "200000" {
			t.Fatal("authority change crossed report", mode, e)
		}
		if s.Cut() != nil {
			t.Fatal("new authority gained unsampled interval")
		}
	}
}
func TestSamplerClockFaultIsStickyAcrossCutAndGradualSkew(t *testing.T) {
	base := sampleFixture(t)
	for _, mode := range []string{"rollback", "elapsed_rewind", "gradual_skew", "huge_elapsed"} {
		var s av.Sampler
		_, _ = s.Push(step(base, 0))
		_, _ = s.Push(step(base, 200000))
		switch mode {
		case "rollback":
			v := step(base, 400000)
			v.At = base.At.Add(-time.Second)
			_, _ = s.Push(v)
		case "elapsed_rewind":
			_, _ = s.Push(step(base, 100000))
		case "huge_elapsed":
			v := step(base, 400000)
			v.ElapsedUS = 9223372036854775807
			_, _ = s.Push(v)
		case "gradual_skew":
			for n := int64(2); n <= 5; n++ {
				v := step(base, n*200000)
				v.At = v.At.Add(time.Duration(n-1) * time.Millisecond)
				_, _ = s.Push(v)
			}
		}
		if !s.Unsafe() {
			t.Fatal("clock fault not latched", mode)
		}
		s.Cut()
		if r, e := s.Push(step(base, 1000000)); e != av.ErrClock || r != nil {
			t.Fatal("capture clock silently reopened", mode, e)
		}
	}
}
func TestSamplerWallSpanAndNanosecondInputNeverExceedProtocol(t *testing.T) {
	base := sampleFixture(t)
	var s av.Sampler
	var all []*av.Report
	for n := int64(0); n <= 51; n++ {
		v := step(base, n*200000)
		if n > 0 {
			v.At = v.At.Add(time.Microsecond)
		}
		r, e := s.Push(v)
		if e != nil {
			t.Fatal(e)
		}
		if r != nil {
			all = append(all, r)
		}
	}
	if r := s.Cut(); r != nil {
		all = append(all, r)
	}
	for _, r := range all {
		b, _ := time.Parse(time.RFC3339Nano, r.Begins)
		end, _ := time.Parse(time.RFC3339Nano, r.Ends)
		if end.Sub(b) > av.MaximumSpan {
			t.Fatal("monotonic cap hid larger wall span")
		}
	}
}
func FuzzSamplerOutputsAreSubsetOfKnownEligibleEdges(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 1, 2, 255, 0, 0})
	f.Add([]byte{7, 7, 7, 7, 7, 7})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 32 {
			data = data[:32]
		}
		base := sampleFixture(t)
		template, key, pins := fixture(t)
		var s av.Sampler
		elapsed := int64(0)
		oracle := int64(0)
		last := int64(0)
		validLast := true
		_, e := s.Push(base)
		if e != nil {
			t.Fatal(e)
		}
		reported := int64(0)
		consume := func(r *av.Report) {
			if r == nil {
				return
			}
			r.ID = "interval_property"
			r.Capture = "capture_property"
			r.Sequence = "1"
			r.PreviousHash = template.PreviousHash
			v, e := av.Sign(key, *r)
			if e != nil {
				t.Fatal("sampler produced unencodable candidate", e)
			}
			raw, _ := json.Marshal(v)
			got, e := av.Decode(raw)
			if e != nil || got.Verify(key.Public().(ed25519.PublicKey), pins) != nil {
				t.Fatal("sample candidate codec", e)
			}
			b, _ := strconv.ParseInt(r.MonotonicBeginUS, 10, 64)
			end, _ := strconv.ParseInt(r.MonotonicEndUS, 10, 64)
			reported += end - b
			if b < 0 || end > elapsed || end-b > int64(av.MaximumSpan/time.Microsecond) {
				t.Fatal("output exceeded observed domain")
			}
		}
		for _, x := range data {
			gap := int64(50000) + int64(x)*1000
			if x%7 == 0 {
				gap = 1100000
			}
			elapsed += gap
			v := step(base, elapsed)
			valid := x%5 != 0
			if !valid {
				v.Control.Decision = "STOP"
			}
			if valid && validLast && elapsed-last <= int64(av.MaximumGap/time.Microsecond) {
				oracle += elapsed - last
			}
			r, e := s.Push(v)
			if e != nil && e != av.ErrReport {
				t.Fatal(e)
			}
			consume(r)
			last = elapsed
			validLast = valid
		}
		consume(s.Cut())
		if reported > oracle {
			t.Fatal("sampled candidate filled an unknown edge", reported, oracle)
		}
	})
}
