package rental

// CODE_FIRST/NOT_RUN. Synthetic signed metadata, never physical/funds proof.
import (
	"encoding/json"
	"fmt"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
	"strconv"
	"strings"
	"testing"
	"time"
)

func gapHistoryFixture(t testing.TB, duration time.Duration) (completeMeterFixture, Session) {
	t.Helper()
	f := historyFixture(t)
	f.source.Method = rm.GapMethod
	raw, _ := json.Marshal(f.source.ApprovalScope())
	f.source.EvidenceHash = av.Digest(raw)
	s := f.session
	s.Version++
	s.State = "STOPPING"
	s.Stopped = s.Started.Add(duration)
	return f, s
}
func (f completeMeterFixture) gap(t testing.TB, s Session, count, left int64, last, leftHash, rightHash string, begin, end time.Duration, state string) rm.GapView {
	t.Helper()
	g := rm.GapContext{Profile: rm.GapContextProfile, Scope: cleanupScope(s), Version: s.Version, Started: s.Started.UTC().Format(time.RFC3339Nano), Upper: s.Stopped.UTC().Format(time.RFC3339Nano), Hard: s.HardDeadline.UTC().Format(time.RFC3339Nano), Count: strconv.FormatInt(count, 10), Last: last, Left: strconv.FormatInt(left, 10), LeftHash: leftHash, RightHash: rightHash, Begins: s.Started.Add(begin).Format(time.RFC3339Nano), Ends: s.Started.Add(end).Format(time.RFC3339Nano)}
	endpoint, owner := "ENDPOINT_UNAVAILABLE", "ORIGINAL_OWNER_VERIFIED"
	if state == "UNKNOWN" {
		owner = "UNRESOLVED"
		endpoint = "UNRESOLVED"
	}
	m := rm.GapRecord{Profile: rm.GapRecordProfile, ID: fmt.Sprintf("gap_record_%d", left), Authority: f.source.Authority, ContextHash: g.Digest(), Recorded: g.Ends, Segments: []rm.MeasurementSegment{{Segment: rm.Segment{Begins: g.Begins, Ends: g.Ends, State: state}, Owner: owner, OwnerRecord: fmt.Sprintf("gap_owner_%d", left), OwnerHash: strings.Repeat("a", 64), Endpoint: endpoint, EndpointRecord: fmt.Sprintf("gap_endpoint_%d", left), EndpointHash: strings.Repeat("b", 64)}}}
	raw, _ := json.Marshal(m)
	signed, e := rm.SignGap(f.key, f.source, rm.GapStatement{ID: fmt.Sprintf("gap_verification_%d", left), Context: g, Record: m.ID, RecordHash: av.Digest(raw), Recorded: m.Recorded, Segments: []rm.Segment{m.Segments[0].Segment}})
	if e != nil {
		t.Fatal(e)
	}
	bundle := rm.GapBundle{Statement: signed, Record: m}
	raw, _ = json.Marshal(bundle)
	v := rm.GapView{Profile: rm.GapViewProfile, ID: signed.ID, Session: s.ID, Revision: 1, Version: 2, State: "APPROVED", BundleHash: av.Digest(raw), Bundle: bundle, Source: f.source, SourceCurrent: true, ContextCurrent: true, SubmittedBy: f.source.Authority, ReviewedBy: f.source.Reviewer, Updated: s.Started.Add(end)}
	if v.Validate() != nil {
		t.Fatal("original synthetic gap view invalid")
	}
	return v
}
func TestGapOnlyCompleteFaultProducesKnownZeroAndNoPhysicalRelease(t *testing.T) {
	f, s := gapHistoryFixture(t, 10*time.Millisecond)
	m, e := newGapHistoryMeter(s, s.Stopped, s.Stopped.Add(time.Second), s.Budget, []string{s.TermsRef}, strings.Repeat("f", 64))
	if e != nil {
		t.Fatal(e)
	}
	v := f.gap(t, s, 0, 0, zeroDigest, zeroDigest, zeroDigest, 0, 10*time.Millisecond, "FAULT")
	item, e := m.addGap(v, true, true)
	if e != nil || item.FaultNS != "10000000" || item.UnknownNS != "0" {
		t.Fatal(item, e)
	}
	out, e := m.finish()
	if e != nil || out.Profile != HistoryGapMeterProfile || out.AvailableNS != "0" || out.FaultNS != "10000000" || out.UnknownNS != "0" || out.UnreportedNS != "0" || out.Charge == nil || *out.Charge != 0 || out.Refund == nil || *out.Refund != s.Budget || out.Status != "PENDING_BUYER" || out.BuyerAccepted || out.BudgetReleased || *out.GapCount != 1 || *out.GapQualified != 1 {
		t.Fatal("fault-only known zero invented availability or money", out, e)
	}
}
func TestGapFaultClosesOnlyOriginalMissingTimeAndKeepsSingleSessionRounding(t *testing.T) {
	f, s := gapHistoryFixture(t, 10*time.Millisecond)
	m, e := newGapHistoryMeter(s, s.Stopped, s.Stopped.Add(time.Second), s.Budget, []string{s.TermsRef}, strings.Repeat("f", 64))
	if e != nil {
		t.Fatal(e)
	}
	candidate, verification := f.report(t, nil, 2*time.Millisecond, 4*time.Millisecond)
	if _, e = m.add(candidate, &verification, true, true); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(candidate)
	digest := av.Digest(raw)
	a := f.gap(t, s, 1, 0, digest, zeroDigest, digest, 0, 2*time.Millisecond, "FAULT")
	b := f.gap(t, s, 1, 1, digest, digest, zeroDigest, 4*time.Millisecond, 10*time.Millisecond, "FAULT")
	first, e := m.addGap(a, true, true)
	if e != nil {
		t.Fatal(e)
	}
	second, e := m.addGap(b, true, true)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ = json.Marshal(first)
	if second.Previous != av.Digest(raw) {
		t.Fatal("gap chain disconnected")
	}
	out, e := m.finish()
	if e != nil || out.AvailableNS != "2000000" || out.FaultNS != "8000000" || out.UnknownNS != "0" || out.UnreportedNS != "0" || out.Status != "PENDING_BUYER" || *out.VerifiedMS != 2 || *out.Charge != 1 || *out.Refund != 349 || out.GapFaultNS != "8000000" {
		t.Fatal("gap invented AVAILABLE or per-item rounding", out, e)
	}
}
func TestGapUnqualifiedAndUnresolvedRecordsKeepUnknownTime(t *testing.T) {
	for _, tc := range []struct {
		state               string
		configured, current bool
	}{{"FAULT", false, true}, {"FAULT", true, false}, {"UNKNOWN", true, true}} {
		f, s := gapHistoryFixture(t, time.Millisecond)
		m, e := newGapHistoryMeter(s, s.Stopped, s.Stopped.Add(time.Second), s.Budget, []string{s.TermsRef}, strings.Repeat("f", 64))
		if e != nil {
			t.Fatal(e)
		}
		v := f.gap(t, s, 0, 0, zeroDigest, zeroDigest, zeroDigest, 0, time.Millisecond, tc.state)
		if _, e = m.addGap(v, tc.configured, tc.current); e != nil {
			t.Fatal(e)
		}
		out, e := m.finish()
		if e != nil || out.UnknownNS != "1000000" || out.UnreportedNS != "1000000" || out.Charge != nil || out.VerifiedMS != nil || out.Refund != nil || out.Status != "AWAITING_INDEPENDENT_EVIDENCE" {
			t.Fatal("missing qualification erased unknown gap", out, e)
		}
	}
}
func TestGapCalculationRejectsDuplicateBoundaryAndTamperedTotals(t *testing.T) {
	f, s := gapHistoryFixture(t, time.Millisecond)
	m, e := newGapHistoryMeter(s, s.Stopped, s.Stopped.Add(time.Second), s.Budget, []string{s.TermsRef}, strings.Repeat("f", 64))
	if e != nil {
		t.Fatal(e)
	}
	v := f.gap(t, s, 0, 0, zeroDigest, zeroDigest, zeroDigest, 0, time.Millisecond, "FAULT")
	if _, e = m.addGap(v, true, true); e != nil {
		t.Fatal(e)
	}
	if _, e = m.addGap(v, true, true); e == nil {
		t.Fatal("same missing time counted twice")
	}
	out, e := m.finish()
	if e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*HistorySummary){func(v *HistorySummary) { v.GapFaultNS = "0" }, func(v *HistorySummary) { v.GapHistoryHash = zeroDigest }, func(v *HistorySummary) { v.UnreportedNS = "1" }, func(v *HistorySummary) { v.Profile = HistoryMeterProfile }} {
		other := out
		change(&other)
		if other.Validate() == nil {
			t.Fatal("changed gap evidence totals admitted")
		}
	}
}
func FuzzGapFaultConservationNeverIncreasesCharge(f *testing.F) {
	f.Add(uint32(1), true)
	f.Add(uint32(10000000), false)
	f.Fuzz(func(t *testing.T, seed uint32, qualified bool) {
		span := time.Duration(1+seed%10000000) * time.Microsecond
		fixture, s := gapHistoryFixture(t, span)
		m, e := newGapHistoryMeter(s, s.Stopped, s.Stopped.Add(time.Second), s.Budget, []string{s.TermsRef}, strings.Repeat("f", 64))
		if e != nil {
			t.Fatal(e)
		}
		v := fixture.gap(t, s, 0, 0, zeroDigest, zeroDigest, zeroDigest, 0, span, "FAULT")
		if _, e = m.addGap(v, qualified, qualified); e != nil {
			t.Fatal(e)
		}
		summary, e := m.finish()
		if e != nil {
			t.Fatal(e)
		}
		fault, _ := strconv.ParseInt(summary.FaultNS, 10, 64)
		unknown, _ := strconv.ParseInt(summary.UnknownNS, 10, 64)
		if fault+unknown != span.Nanoseconds() || summary.AvailableNS != "0" || summary.Charge != nil && *summary.Charge != 0 || summary.BuyerAccepted || summary.BudgetReleased {
			t.Fatal("gap conservation/authority property", summary)
		}
	})
}
