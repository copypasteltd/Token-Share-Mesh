package rental

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	rm "p11.local/compute/client/protocol/rentalmeter"
	"p11.local/compute/internal/pricing"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/money"
)

const HistoryMeterProfile = "P11_RENTAL_COMPLETE_HISTORY_NS_CEIL_1"
const HistoryGapMeterProfile = "P11_RENTAL_COMPLETE_HISTORY_GAP_FAULT_NS_CEIL_2"
const MaximumMeterRevisions = 128

// HistorySummary binds a complete original report chain. Nanosecond totals are
// strings because a year of nanoseconds exceeds JavaScript's safe integer range.
// Missing independent evidence leaves monetary fields absent, never inferred zero.
type HistorySummary struct {
	Profile        string                    `json:"profile_id"`
	Scope          rentalaccess.CleanupScope `json:"scope"`
	SessionVersion int64                     `json:"session_version"`
	Started        *time.Time                `json:"started_at,omitempty"`
	Upper          time.Time                 `json:"upper_bound"`
	HardDeadline   *time.Time                `json:"hard_deadline_at,omitempty"`
	Observed       time.Time                 `json:"observed_at"`
	Terms          []string                  `json:"terms_refs"`
	Price          pricing.Price             `json:"price"`
	Budget         money.Fen                 `json:"confirmed_budget_fen"`
	Paid           money.Fen                 `json:"paid_fen"`
	FundingHash    string                    `json:"funding_snapshot_sha256"`
	CandidateCount int64                     `json:"candidate_count"`
	QualifiedCount int64                     `json:"qualified_candidate_count"`
	LastReportHash string                    `json:"last_report_sha256"`
	AvailableNS    string                    `json:"available_ns"`
	FaultNS        string                    `json:"fault_ns"`
	UnknownNS      string                    `json:"unknown_ns"`
	UnreportedNS   string                    `json:"unreported_ns"`
	VerifiedMS     *int64                    `json:"verified_billable_ms,omitempty"`
	RemainderNS    *int64                    `json:"discarded_submillisecond_ns,omitempty"`
	Charge         *money.Fen                `json:"charge_fen,omitempty"`
	Refund         *money.Fen                `json:"refund_fen,omitempty"`
	AnchorHash     string                    `json:"context_sha256"`
	TailHash       string                    `json:"last_item_sha256"`
	GapCount       *int64                    `json:"gap_count,omitempty"`
	GapQualified   *int64                    `json:"qualified_gap_count,omitempty"`
	GapFaultNS     string                    `json:"gap_fault_ns,omitempty"`
	GapHistoryHash string                    `json:"gap_history_sha256,omitempty"`
	HistoryHash    string                    `json:"history_sha256"`
	Status         string                    `json:"state"`
	Stopped        bool                      `json:"original_session_stopped"`
	BuyerAccepted  bool                      `json:"buyer_accepted"`
	BudgetReleased bool                      `json:"budget_released"`
}

// CalculationItem retains the exact candidate/verification decision used at one
// calculation. Original signatures/bundles remain in their immutable archives.
type CalculationItem struct {
	Profile             string       `json:"profile_id"`
	Session             string       `json:"session_id"`
	Sequence            string       `json:"sequence"`
	Interval            string       `json:"interval_id"`
	ReportHash          string       `json:"report_sha256"`
	Verification        string       `json:"verification_id,omitempty"`
	VerificationVersion int64        `json:"verification_version,omitempty"`
	BundleHash          string       `json:"bundle_sha256,omitempty"`
	SourceHash          string       `json:"source_sha256,omitempty"`
	State               string       `json:"verification_state"`
	Configured          bool         `json:"source_configured"`
	Eligible            bool         `json:"eligible"`
	Begins              string       `json:"starts_at"`
	Ends                string       `json:"ends_at"`
	Segments            []rm.Segment `json:"segments"`
	WindowNS            int64        `json:"within_window_ns"`
	AvailableNS         int64        `json:"available_ns"`
	FaultNS             int64        `json:"fault_ns"`
	UnknownNS           int64        `json:"unknown_ns"`
	Previous            string       `json:"previous_item_sha256"`
}
type historyMeter struct {
	profile                                      string
	gapCount, gapQualified, gapFault             int64
	gapHash                                      string
	gapBoundaries                                map[string]bool
	session                                      Session
	upper, now                                   time.Time
	paid                                         money.Fen
	terms                                        []string
	fundingHash                                  string
	anchorHash                                   string
	last                                         *av.Report
	captures                                     map[string]bool
	itemHash                                     string
	count, qualified, covered, available, faults int64
	done                                         bool
}

func newHistoryMeter(s Session, upper, now time.Time, paid money.Fen, terms []string, fundingHash string) (*historyMeter, error) {
	if s.revision(s.Version) != nil || s.Contract.Price.Validate() != nil || s.Contract.Price.Unit != pricing.Hour || !boundedTime(upper) || !boundedTime(now) || upper.After(now) || s.Budget < 1 || len(terms) < 1 || len(terms) > 128 || !isSHA(fundingHash) {
		return nil, ErrMeter
	}
	if _, e := money.New(int64(paid)); e != nil || paid < s.Budget {
		return nil, ErrMeter
	}
	if !s.Started.IsZero() && (upper.Before(s.Started) || s.HardDeadline.IsZero() || upper.After(s.HardDeadline) || upper.Sub(s.Started) > time.Duration(MaximumSessionDurationMS)*time.Millisecond) {
		return nil, ErrMeter
	}
	seen := map[string]bool{}
	for _, ref := range terms {
		if !ids.Valid(ref) || seen[ref] {
			return nil, ErrMeter
		}
		seen[ref] = true
	}
	context := historyContext{Profile: HistoryMeterProfile, Scope: cleanupScope(s), Version: s.Version, Upper: upper.Round(0).UTC(), Price: clonePrice(s.Contract.Price), Budget: s.Budget, Paid: paid, Terms: append([]string(nil), terms...), Funding: fundingHash, Stopped: historyStopped(s)}
	if !s.Started.IsZero() {
		context.Started = timePointer(s.Started)
		context.Hard = timePointer(s.HardDeadline)
	}
	raw, e := json.Marshal(context)
	if e != nil {
		return nil, e
	}
	anchor := av.Digest(raw)
	return &historyMeter{profile: HistoryMeterProfile, session: s.clone(), upper: upper.Round(0).UTC(), now: now.Round(0).UTC(), paid: paid, terms: append([]string(nil), terms...), fundingHash: fundingHash, anchorHash: anchor, captures: map[string]bool{}, itemHash: anchor}, nil
}
func clippedSpan(begin, end, lower, upper time.Time) int64 {
	if begin.Before(lower) {
		begin = lower
	}
	if end.After(upper) {
		end = upper
	}
	if !end.After(begin) {
		return 0
	}
	return end.Sub(begin).Nanoseconds()
}
func (m *historyMeter) add(r av.Report, v *rm.View, current, configured bool) (CalculationItem, error) {
	var empty CalculationItem
	if m == nil || m.done || m.count >= MaximumAvailabilityCandidates || m.session.Started.IsZero() || r.Scope != cleanupScope(m.session) || !av.Follows(m.last, r) {
		return empty, ErrMeter
	}
	if m.last == nil || m.last.Capture != r.Capture {
		if m.captures[r.Capture] || len(m.captures) >= 64 {
			return empty, ErrMeter
		}
		m.captures[r.Capture] = true
	}
	begin, be := rentalaccess.ReadyTimestamp(r.Begins)
	end, ee := rentalaccess.ReadyTimestamp(r.Ends)
	if be != nil || ee != nil || begin.Before(m.session.Started) || end.After(m.session.HardDeadline) || end.After(m.now) {
		return empty, ErrMeter
	}
	raw, _ := json.Marshal(r)
	item := CalculationItem{Profile: m.profile, Session: r.Scope.Session, Sequence: r.Sequence, Interval: r.ID, ReportHash: av.Digest(raw), State: "UNVERIFIED", Begins: r.Begins, Ends: r.Ends, Segments: []rm.Segment{}, WindowNS: clippedSpan(begin, end, m.session.Started, m.upper), Previous: m.itemHash}
	item.UnknownNS = item.WindowNS
	if v != nil {
		if v.Validate() != nil || v.Candidate != r || v.Session != m.session.ID || v.Updated.After(m.now) {
			return empty, ErrMeter
		}
		item.Verification = v.ID
		item.VerificationVersion = v.Version
		item.BundleHash = v.BundleHash
		item.SourceHash = v.Source.Digest()
		item.Configured = configured
		item.State = v.State
		item.Segments = append([]rm.Segment(nil), v.Bundle.Statement.Segments...)
		item.Eligible = v.State == "APPROVED" && configured && v.SourceCurrent && current && !end.After(m.upper)
		if item.Eligible {
			item.UnknownNS = 0
			for _, s := range item.Segments {
				a, _ := rentalaccess.ReadyTimestamp(s.Begins)
				b, _ := rentalaccess.ReadyTimestamp(s.Ends)
				ns := clippedSpan(a, b, m.session.Started, m.upper)
				switch s.State {
				case "AVAILABLE":
					item.AvailableNS += ns
				case "FAULT":
					item.FaultNS += ns
				default:
					item.UnknownNS += ns
				}
			}
			m.qualified++
		} else if v.State == "APPROVED" {
			item.State = "APPROVED_NOT_CURRENT"
		}
	}
	if item.AvailableNS+item.FaultNS+item.UnknownNS != item.WindowNS {
		return empty, ErrMeter
	}
	itemRaw, e := json.Marshal(item)
	if e != nil {
		return empty, e
	}
	m.itemHash = av.Digest(itemRaw)
	m.count++
	m.covered += item.WindowNS
	m.available += item.AvailableNS
	m.faults += item.FaultNS
	copy := r
	m.last = &copy
	return item, nil
}
func (m *historyMeter) finish() (HistorySummary, error) {
	var out HistorySummary
	if m == nil || m.done {
		return out, ErrMeter
	}
	m.done = true
	elapsed := int64(0)
	if !m.session.Started.IsZero() {
		elapsed = m.upper.Sub(m.session.Started).Nanoseconds()
	}
	if m.covered > elapsed || m.available+m.faults > m.covered || m.gapFault > elapsed-m.covered {
		return out, ErrMeter
	}
	lastHash := ""
	if m.last != nil {
		raw, _ := json.Marshal(m.last)
		lastHash = av.Digest(raw)
	} else {
		lastHash = strings.Repeat("0", 64)
	}
	stopped := historyStopped(m.session)
	out = HistorySummary{Profile: m.profile, Scope: cleanupScope(m.session), SessionVersion: m.session.Version, Upper: m.upper, Observed: m.now, Terms: m.terms, Price: clonePrice(m.session.Contract.Price), Budget: m.session.Budget, Paid: m.paid, FundingHash: m.fundingHash, CandidateCount: m.count, QualifiedCount: m.qualified, LastReportHash: lastHash, AvailableNS: strconv.FormatInt(m.available, 10), FaultNS: strconv.FormatInt(m.faults+m.gapFault, 10), UnknownNS: strconv.FormatInt(elapsed-m.available-m.faults-m.gapFault, 10), UnreportedNS: strconv.FormatInt(elapsed-m.covered-m.gapFault, 10), Status: "AWAITING_INDEPENDENT_EVIDENCE", Stopped: stopped}
	if !m.session.Started.IsZero() {
		out.Started = timePointer(m.session.Started)
		out.HardDeadline = timePointer(m.session.HardDeadline)
	}
	// A never-started stopped rental is explicitly known zero. An active rental
	// without qualified records is unknown and cannot gain a zero-money outcome.
	if m.available+m.faults+m.gapFault > 0 || m.profile == HistoryMeterProfile && m.qualified > 0 || stopped && m.session.Started.IsZero() && m.count == 0 {
		ms := m.available / int64(time.Millisecond)
		remainder := m.available % int64(time.Millisecond)
		charge, e := m.session.Contract.Price.AmountCapped(pricing.Usage{BillableMS: &ms}, m.session.Budget)
		if e != nil {
			return HistorySummary{}, e
		}
		refund := m.paid - charge
		out.VerifiedMS = &ms
		out.RemainderNS = &remainder
		out.Charge = &charge
		out.Status = "PROVISIONAL"
		if stopped && elapsed == m.available+m.faults+m.gapFault {
			out.Status = "PENDING_BUYER"
			out.Refund = &refund
		} else if stopped {
			out.Status = "AWAITING_INDEPENDENT_EVIDENCE"
		}
	}
	if m.profile == HistoryGapMeterProfile {
		out.GapCount = &m.gapCount
		out.GapQualified = &m.gapQualified
		out.GapFaultNS = strconv.FormatInt(m.gapFault, 10)
		out.GapHistoryHash = m.gapHash
	}
	out.AnchorHash = m.anchorHash
	out.TailHash = m.itemHash
	out.HistoryHash = historySeal(out)
	if out.Validate() != nil {
		return HistorySummary{}, ErrMeter
	}
	return out, nil
}
