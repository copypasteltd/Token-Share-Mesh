package rentalmeter_test

// CODE_FIRST/NOT_RUN. Synthetic external records are not physical qualifications.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
	"strings"
	"testing"
	"time"
)

func gapFixture(t testing.TB) (rm.Source, rm.GapBundle, ed25519.PrivateKey) {
	t.Helper()
	source, r, _, key, _ := meterFixture(t)
	source.Method = rm.GapMethod
	raw, _ := json.Marshal(source.ApprovalScope())
	source.EvidenceHash = av.Digest(raw)
	at, _ := rentalaccess.ReadyTimestamp(r.Begins)
	g := rm.GapContext{Profile: rm.GapContextProfile, Scope: r.Scope, Version: 6, Started: at.Format(time.RFC3339Nano), Upper: at.Add(3 * time.Second).Format(time.RFC3339Nano), Hard: at.Add(time.Minute).Format(time.RFC3339Nano), Count: "0", Last: strings.Repeat("0", 64), Left: "0", LeftHash: strings.Repeat("0", 64), RightHash: strings.Repeat("0", 64), Begins: at.Format(time.RFC3339Nano), Ends: at.Add(3 * time.Second).Format(time.RFC3339Nano)}
	m := rm.GapRecord{Profile: rm.GapRecordProfile, ID: "gaprecord_original", Authority: source.Authority, ContextHash: g.Digest(), Recorded: g.Ends, Segments: []rm.MeasurementSegment{{Segment: rm.Segment{Begins: g.Begins, Ends: g.Ends, State: "FAULT"}, Owner: "ORIGINAL_OWNER_VERIFIED", OwnerRecord: "gapowner_original", OwnerHash: strings.Repeat("1", 64), Endpoint: "ENDPOINT_UNAVAILABLE", EndpointRecord: "gapendpoint_original", EndpointHash: strings.Repeat("2", 64)}}}
	raw, _ = json.Marshal(m)
	s, e := rm.SignGap(key, source, rm.GapStatement{ID: "gapverification_original", Context: g, Record: m.ID, RecordHash: av.Digest(raw), Recorded: m.Recorded, Segments: []rm.Segment{m.Segments[0].Segment}})
	if e != nil {
		t.Fatal(e)
	}
	b := rm.GapBundle{Statement: s, Record: m}
	if b.Verify(source) != nil {
		t.Fatal("original fault-only gap fixture")
	}
	return source, b, key
}
func copyGap(b rm.GapBundle) rm.GapBundle {
	b.Statement.Segments = append([]rm.Segment(nil), b.Statement.Segments...)
	b.Record.Segments = append([]rm.MeasurementSegment(nil), b.Record.Segments...)
	return b
}
func TestGapSignatureBindsExactOriginalStoppedContextAndExternalRecord(t *testing.T) {
	s, b, _ := gapFixture(t)
	raw, _ := json.MarshalIndent(b, "", " ")
	read, e := rm.DecodeGapBundle(raw)
	if e != nil || read.Verify(s) != nil {
		t.Fatal(e)
	}
	message, e := b.Statement.Message()
	if e != nil || len(message) == 0 || message[len(message)-1] != '\n' || bytes.Contains(message, []byte("{")) {
		t.Fatal("fixed ASCII/LF gap signature domain", e)
	}
	for _, change := range []func(*rm.GapBundle){func(x *rm.GapBundle) { x.Statement.Context.Scope.Generation = "5" }, func(x *rm.GapBundle) { x.Statement.Context.Version++ }, func(x *rm.GapBundle) { x.Statement.Context.Last = strings.Repeat("a", 64) }, func(x *rm.GapBundle) { x.Statement.Context.Scope.Buyer = "buyer_other" }, func(x *rm.GapBundle) { x.Record.Segments[0].OwnerHash = strings.Repeat("f", 64) }, func(x *rm.GapBundle) { x.Statement.RecordHash = strings.Repeat("e", 64) }} {
		other := copyGap(b)
		change(&other)
		if other.Verify(s) == nil {
			t.Fatal("changed signed original gap accepted")
		}
	}
}
func TestGapFaultCannotCreateAvailableTimeOrBorrowOldMethodQualification(t *testing.T) {
	source, b, key := gapFixture(t)
	old := source
	old.Method = rm.Method
	raw, _ := json.Marshal(old.ApprovalScope())
	old.EvidenceHash = av.Digest(raw)
	if _, e := rm.SignGap(key, old, b.Statement); e == nil {
		t.Fatal("interval-only method silently promoted")
	}
	for _, state := range []string{"AVAILABLE", "UNKNOWN"} {
		other := copyGap(b)
		other.Statement.Segments[0].State = state
		other.Record.Segments[0].State = state
		other.Record.Segments[0].Endpoint = "BOUNDED_ENDPOINT_AVAILABLE"
		record, _ := json.Marshal(other.Record)
		other.Statement.RecordHash = av.Digest(record)
		signed, e := rm.SignGap(key, source, other.Statement)
		if e == nil {
			other.Statement = signed
			if other.Verify(source) == nil {
				t.Fatal("two positive gap observations manufactured time", state)
			}
		}
	}
}
func TestGapPartitionRejectsUnboundRecordsNoncanonicalCountersAndEndpointGap(t *testing.T) {
	source, b, _ := gapFixture(t)
	for _, change := range []func(*rm.GapBundle){func(x *rm.GapBundle) { x.Statement.Context.Count = "00" }, func(x *rm.GapBundle) { x.Statement.Context.Left = "-1" }, func(x *rm.GapBundle) { x.Statement.Context.Begins = x.Statement.Context.Ends }, func(x *rm.GapBundle) { x.Statement.Context.Ends = "2026-11-07T12:00:04+00:00" }, func(x *rm.GapBundle) { x.Record.Segments[0].EndpointRecord = x.Record.Segments[0].OwnerRecord }, func(x *rm.GapBundle) { x.Statement.Segments[0].Ends = x.Statement.Context.Begins }, func(x *rm.GapBundle) { x.Statement.Profile = "P11_RENTAL_INDEPENDENT_INTERVAL_ED25519_1" }} {
		other := copyGap(b)
		change(&other)
		if other.Verify(source) == nil {
			t.Fatal("invalid gap record admitted")
		}
	}
}
func TestGapReviewViewKeepsBuyerAndBudgetAuthorityExplicitlyFalse(t *testing.T) {
	source, b, _ := gapFixture(t)
	at, _ := time.Parse(time.RFC3339Nano, b.Statement.Recorded)
	raw, _ := json.Marshal(b)
	v := rm.GapView{Profile: rm.GapViewProfile, ID: b.Statement.ID, Session: b.Statement.Context.Scope.Session, Revision: 1, Version: 1, State: "PENDING", BundleHash: av.Digest(raw), Bundle: b, Source: source, SourceCurrent: true, ContextCurrent: true, SubmittedBy: source.Authority, Updated: at}
	raw, _ = json.Marshal(v)
	if _, e := rm.DecodeGapView(raw); e != nil {
		t.Fatal(e)
	}
	for _, field := range []string{"buyer_accepted", "budget_released", "source_current", "original_gap_current"} {
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(raw, &fields)
		delete(fields, field)
		changed, _ := json.Marshal(fields)
		if _, e := rm.DecodeGapView(changed); e == nil {
			t.Fatal("missing explicit authority flag", field)
		}
	}
}
func FuzzGapCounterContextCanonicalRoundTrip(f *testing.F) {
	f.Add(uint16(0), uint16(0))
	f.Add(uint16(65535), uint16(65534))
	f.Fuzz(func(t *testing.T, total, leftSeed uint16) {
		source, b, key := gapFixture(t)
		count := uint64(total)
		left := uint64(leftSeed) % (count + 1)
		g := b.Statement.Context
		g.Count = fmt.Sprint(count)
		g.Left = fmt.Sprint(left)
		g.Last = strings.Repeat("a", 64)
		g.LeftHash = strings.Repeat("b", 64)
		g.RightHash = strings.Repeat("c", 64)
		if count == 0 {
			g.Last = strings.Repeat("0", 64)
		}
		if left == 0 {
			g.LeftHash = strings.Repeat("0", 64)
		}
		if left == count {
			g.RightHash = strings.Repeat("0", 64)
			if left > 0 {
				g.LeftHash = g.Last
			}
		}
		b.Statement.Context = g
		b.Record.ContextHash = g.Digest()
		record, _ := json.Marshal(b.Record)
		b.Statement.RecordHash = av.Digest(record)
		signed, e := rm.SignGap(key, source, b.Statement)
		if e != nil {
			t.Fatal("constructed valid bounded context", e)
		}
		b.Statement = signed
		wire, _ := json.Marshal(b)
		decoded, e := rm.DecodeGapBundle(wire)
		if e != nil || decoded.Verify(source) != nil || decoded.Statement.Context != g {
			t.Fatal("original canonical gap roundtrip", e)
		}
	})
}
