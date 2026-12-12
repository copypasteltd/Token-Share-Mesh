package rental

// CODE_FIRST / NOT_RUN. Signatures and external records in this fixture are
// synthetic metadata. They do not qualify physical availability or real money.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/pricing"
)

type completeMeterFixture struct {
	session     Session
	source      rm.Source
	key, device ed25519.PrivateKey
	control     rentalaccess.Control
	pins        *rentalaccess.Verifier
}

func historyFixture(t testing.TB) completeMeterFixture {
	t.Helper()
	at := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	fee := 500
	c := Contract{Order: "order_original", ContractHash: strings.Repeat("a", 64), Buyer: "buyer_original", Seller: "seller_original", Device: "device_original", Resource: "resource_original", Environment: "environment_original", EnvironmentHash: strings.Repeat("b", 64), Manifest: "manifest_original", ManifestHash: strings.Repeat("c", 64), Price: pricing.Price{Version: pricing.Version, Currency: "CNY", Unit: pricing.Hour, Rounding: pricing.Rounding, HourRate: &pricing.Rate{NumeratorFen: 350, DenominatorUnits: 1}, CommissionBPS: &fee, ChannelCostOwner: "SELLER", FeePolicyVersion: "fee_original"}, Budget: 350, MaximumDurationMS: 3600000, OriginalDeadline: at.Add(2 * time.Hour), DisconnectPolicy: "STOP_AFTER_GRACE", PaymentEnvironment: "SANDBOX"}
	s, e := Reserve("session_original", "terms_original", c, ResourceSnapshot{Resource: c.Resource, Seller: c.Seller, Device: c.Device, Generation: "11", Phase: "FREE"}, at.Add(-time.Second))
	if e != nil {
		t.Fatal(e)
	}
	s.Version = 5
	s.State = "ACTIVE"
	s.Started = at
	s.HardDeadline = at.Add(time.Hour)
	platform := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{111}, 32))
	device := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{112}, 32))
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{113}, 32))
	t.Cleanup(func() { clear(platform); clear(device); clear(key) })
	signer, e := rentalaccess.NewSigner("issuer_original", "platform_original", platform)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(signer.Close)
	pins, e := rentalaccess.NewVerifier(map[string]ed25519.PublicKey{"platform_original": platform.Public().(ed25519.PublicKey)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pins.Close)
	token, e := signer.Issue(rentalaccess.Claims{Profile: rentalaccess.Profile, Issuer: "issuer_original", Subject: c.Buyer, Audience: c.Device, ID: "grant_original", Issued: at.Unix(), NotBefore: at.Unix(), Expires: at.Add(45 * time.Second).Unix(), Order: c.Order, Session: s.ID, Seller: c.Seller, Device: c.Device, Resource: c.Resource, Generation: s.Generation, Terms: "1", TermsHash: s.TermsHash, Environment: c.Environment, EnvironmentHash: c.EnvironmentHash, Manifest: c.Manifest, ManifestHash: c.ManifestHash, Scopes: []string{"INVOKE"}, HardDeadline: s.HardDeadline.Format(time.RFC3339Nano), Mode: "GPU_RENTAL", Privacy: "STANDARD"}, at)
	if e != nil {
		t.Fatal(e)
	}
	defer token.Close()
	control, e := signer.SignControl(token.Metadata(), 1, "ALLOW", at, at.Add(45*time.Second))
	if e != nil {
		t.Fatal(e)
	}
	source := rm.Source{Profile: rm.SourceProfile, ID: "source_original", KeyID: "meter_original", Authority: "authority_original", Reviewer: "reviewer_original", Evidence: "evidence_original", PublicKey: base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)), DevicePublicKey: base64.RawURLEncoding.EncodeToString(device.Public().(ed25519.PublicKey)), Resource: c.Resource, PhysicalHash: strings.Repeat("d", 64), EnvironmentHash: c.EnvironmentHash, Method: rm.Method, ValidFrom: at.Add(-time.Hour).Format(time.RFC3339Nano), ValidUntil: at.Add(time.Hour).Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(source.ApprovalScope())
	source.EvidenceHash = av.Digest(raw)
	return completeMeterFixture{s, source, key, device, control, pins}
}
func (f completeMeterFixture) report(t testing.TB, previous *av.Report, begin, end time.Duration) (av.Report, rm.View) {
	t.Helper()
	seq := int64(1)
	previousHash := strings.Repeat("0", 64)
	if previous != nil {
		seq, _ = strconv.ParseInt(previous.Sequence, 10, 64)
		seq++
		raw, _ := json.Marshal(previous)
		previousHash = av.Digest(raw)
	}
	span := (end - begin) / time.Microsecond
	gap := span / 2
	if gap > 1000000 {
		gap = 1000000
	}
	samples := (span+gap-1)/gap + 1
	r, e := av.Sign(f.device, av.Report{ID: fmt.Sprintf("interval_%d", seq), Scope: cleanupScope(f.session), Local: "1", PhysicalHash: f.source.PhysicalHash, ApprovalHash: strings.Repeat("e", 64), Capture: "capture_original", Sequence: strconv.FormatInt(seq, 10), PreviousHash: previousHash, Begins: f.session.Started.Add(begin).Format(time.RFC3339Nano), Ends: f.session.Started.Add(end).Format(time.RFC3339Nano), MonotonicBeginUS: strconv.FormatInt(int64(begin/time.Microsecond), 10), MonotonicEndUS: strconv.FormatInt(int64(end/time.Microsecond), 10), Samples: int64(samples), MaximumGapUS: int64(gap), Control: f.control})
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(r)
	m := rm.Measurement{Profile: rm.MeasurementProfile, ID: fmt.Sprintf("record_%d", seq), Authority: f.source.Authority, Interval: r.ID, ReportHash: av.Digest(raw), Recorded: r.Ends, Segments: []rm.MeasurementSegment{{Segment: rm.Segment{Begins: r.Begins, Ends: r.Ends, State: "AVAILABLE"}, Owner: "ORIGINAL_OWNER_VERIFIED", OwnerRecord: fmt.Sprintf("owner_%d", seq), OwnerHash: strings.Repeat("1", 64), Endpoint: "BOUNDED_ENDPOINT_AVAILABLE", EndpointRecord: fmt.Sprintf("endpoint_%d", seq), EndpointHash: strings.Repeat("2", 64)}}}
	raw, _ = json.Marshal(m)
	statement, e := rm.Sign(f.key, f.source, r, f.pins, rm.Statement{ID: fmt.Sprintf("verification_%d", seq), Scope: r.Scope, Interval: r.ID, ReportHash: m.ReportHash, Record: m.ID, RecordHash: av.Digest(raw), Recorded: r.Ends, Segments: []rm.Segment{m.Segments[0].Segment}})
	if e != nil {
		t.Fatal(e)
	}
	bundle := rm.Bundle{Statement: statement, Measurement: m}
	raw, _ = json.Marshal(bundle)
	v := rm.View{Profile: rm.ViewProfile, ID: statement.ID, Session: r.Scope.Session, Interval: r.ID, Version: 2, State: "APPROVED", BundleHash: av.Digest(raw), Bundle: bundle, Candidate: r, Source: f.source, SourceCurrent: true, SubmittedBy: f.source.Authority, ReviewedBy: f.source.Reviewer, Updated: f.session.Started.Add(end)}
	if v.Validate() != nil {
		t.Fatal("synthetic original view invalid")
	}
	return r, v
}
func TestCompleteMeterRoundsSubmillisecondRemainderOnceAcrossOriginalReports(t *testing.T) {
	f := historyFixture(t)
	s := f.session
	s.State = "STOPPING"
	s.Stopped = s.Started.Add(3 * time.Millisecond)
	m, e := newHistoryMeter(s, s.Stopped, s.Stopped.Add(time.Second), s.Budget, []string{s.TermsRef}, strings.Repeat("f", 64))
	if e != nil {
		t.Fatal(e)
	}
	a, aview := f.report(t, nil, 0, 1500*time.Microsecond)
	b, bview := f.report(t, &a, 1500*time.Microsecond, 3*time.Millisecond)
	first, e := m.add(a, &aview, true, true)
	if e != nil {
		t.Fatal(e)
	}
	second, e := m.add(b, &bview, true, true)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(first)
	if second.Previous != av.Digest(raw) {
		t.Fatal("item hash chain lost")
	}
	summary, e := m.finish()
	if e != nil || summary.Started == nil || summary.HardDeadline == nil || summary.Started == summary.HardDeadline || !summary.Started.Equal(s.Started) || !summary.HardDeadline.Equal(s.HardDeadline) {
		t.Fatal("original clock endpoints aliased or changed", e)
	}
	if e != nil || summary.Status != "PENDING_BUYER" || summary.VerifiedMS == nil || *summary.VerifiedMS != 3 || *summary.RemainderNS != 0 || *summary.Charge != 1 || *summary.Refund != 349 || summary.CandidateCount != 2 || summary.QualifiedCount != 2 {
		t.Fatal("per-report rounding or lost original history", summary, e)
	}
	if _, e = m.finish(); e == nil {
		t.Fatal("finalized reducer reused")
	}
}
func TestCompleteMeterUnknownGapsAndUnqualifiedCandidateKeepFinalRefundAbsent(t *testing.T) {
	f := historyFixture(t)
	s := f.session
	s.State = "STOPPING"
	s.Stopped = s.Started.Add(10 * time.Millisecond)
	m, e := newHistoryMeter(s, s.Stopped, s.Stopped.Add(time.Second), s.Budget, []string{s.TermsRef}, strings.Repeat("f", 64))
	if e != nil {
		t.Fatal(e)
	}
	r, v := f.report(t, nil, 2*time.Millisecond, 4*time.Millisecond)
	if _, e = m.add(r, &v, true, true); e != nil {
		t.Fatal(e)
	}
	summary, e := m.finish()
	if e != nil || summary.Status != "AWAITING_INDEPENDENT_EVIDENCE" || summary.UnknownNS != "8000000" || summary.UnreportedNS != "8000000" || summary.Refund != nil || summary.Charge == nil {
		t.Fatal("unreported time inferred zero/refund", summary, e)
	}
}
func TestCompleteMeterMissingSourceConfigurationNeverCountsApprovedAppearance(t *testing.T) {
	f := historyFixture(t)
	r, v := f.report(t, nil, 0, time.Millisecond)
	for _, flags := range [][2]bool{{true, false}, {false, true}, {false, false}} {
		m, e := newHistoryMeter(f.session, f.session.Started.Add(time.Millisecond), f.session.Started.Add(time.Second), f.session.Budget, []string{f.session.TermsRef}, strings.Repeat("f", 64))
		if e != nil {
			t.Fatal(e)
		}
		item, e := m.add(r, &v, flags[0], flags[1])
		if e != nil || item.Eligible || item.AvailableNS != 0 || item.UnknownNS != 1000000 {
			t.Fatal("missing source promoted", item, e)
		}
		summary, e := m.finish()
		if e != nil || summary.Charge != nil || summary.VerifiedMS != nil || summary.Refund != nil {
			t.Fatal("unknown candidate inferred zero charge", summary, e)
		}
	}
}
func TestCompleteMeterRejectsBrokenOriginalSequenceHashOverlapAndScope(t *testing.T) {
	f := historyFixture(t)
	a, v := f.report(t, nil, 0, time.Millisecond)
	b, bv := f.report(t, &a, time.Millisecond, 2*time.Millisecond)
	for _, mutate := range []func(*av.Report){func(r *av.Report) { r.Sequence = "3" }, func(r *av.Report) { r.PreviousHash = strings.Repeat("0", 64) }, func(r *av.Report) { r.Scope.Resource = "resource_other" }, func(r *av.Report) { r.Begins = a.Begins }, func(r *av.Report) { r.Capture = "capture_other"; r.Local = "2" }} {
		m, e := newHistoryMeter(f.session, f.session.Started.Add(2*time.Millisecond), f.session.Started.Add(time.Second), f.session.Budget, []string{f.session.TermsRef}, strings.Repeat("f", 64))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = m.add(a, &v, true, true); e != nil {
			t.Fatal(e)
		}
		x := b
		mutate(&x)
		if _, e = m.add(x, &bv, true, true); e == nil {
			t.Fatal("broken original chain accepted")
		}
	}
}
func TestCompleteMeterNeverStartedStoppedSessionIsExplicitZeroWithoutPhysicalRelease(t *testing.T) {
	f := historyFixture(t)
	s := f.session
	s.Started = time.Time{}
	s.HardDeadline = time.Time{}
	s.State = "STOPPING"
	s.Stopped = s.Created.Add(time.Second)
	m, e := newHistoryMeter(s, s.Stopped, s.Stopped.Add(time.Second), s.Budget, []string{s.TermsRef}, strings.Repeat("f", 64))
	if e != nil {
		t.Fatal(e)
	}
	summary, e := m.finish()
	if e != nil || summary.Status != "PENDING_BUYER" || summary.Charge == nil || *summary.Charge != 0 || summary.Refund == nil || *summary.Refund != s.Budget || summary.BudgetReleased || summary.BuyerAccepted {
		t.Fatal("unstarted known-zero metadata differs", summary, e)
	}
}
func TestCompleteMeterSummaryRejectsTamperedMoneyContextAndSeal(t *testing.T) {
	f := historyFixture(t)
	s := f.session
	s.State = "STOPPING"
	s.Stopped = s.Started.Add(time.Millisecond)
	m, e := newHistoryMeter(s, s.Stopped, s.Stopped.Add(time.Second), s.Budget, []string{s.TermsRef}, strings.Repeat("f", 64))
	if e != nil {
		t.Fatal(e)
	}
	r, v := f.report(t, nil, 0, time.Millisecond)
	if _, e = m.add(r, &v, true, true); e != nil {
		t.Fatal(e)
	}
	summary, e := m.finish()
	if e != nil {
		t.Fatal(e)
	}
	for _, mutate := range []func(*HistorySummary){func(x *HistorySummary) { x.BuyerAccepted = true }, func(x *HistorySummary) { x.BudgetReleased = true }, func(x *HistorySummary) { x.AvailableNS = "01000000" }, func(x *HistorySummary) { x.TailHash = strings.Repeat("0", 64) }, func(x *HistorySummary) { x.UnknownNS = "1000" }, func(x *HistorySummary) { x.Refund = nil }, func(x *HistorySummary) { x.Scope.Buyer = "buyer_other" }} {
		other := summary
		mutate(&other)
		if other.Validate() == nil {
			t.Fatal("tampered monetary statement accepted")
		}
	}
}
func FuzzCompleteMeterSummaryCanonicalCounters(f *testing.F) {
	f.Add("0")
	f.Add("31536000000000000")
	f.Add("0001")
	f.Fuzz(func(t *testing.T, value string) {
		n, e := nanoCounter(value)
		if e != nil {
			return
		}
		if n < 0 || strconv.FormatInt(n, 10) != value || n > 31536000000000000 {
			t.Fatal("unsafe canonical full-session duration")
		}
	})
}
