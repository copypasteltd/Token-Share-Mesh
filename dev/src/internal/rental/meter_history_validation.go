package rental

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/internal/pricing"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/money"
)

type historyContext struct {
	Profile string                    `json:"profile_id"`
	Scope   rentalaccess.CleanupScope `json:"scope"`
	Version int64                     `json:"session_version"`
	Started *time.Time                `json:"started_at,omitempty"`
	Upper   time.Time                 `json:"upper_bound"`
	Hard    *time.Time                `json:"hard_deadline_at,omitempty"`
	Price   pricing.Price             `json:"price"`
	Budget  money.Fen                 `json:"confirmed_budget_fen"`
	Paid    money.Fen                 `json:"paid_fen"`
	Terms   []string                  `json:"terms_refs"`
	Funding string                    `json:"funding_snapshot_sha256"`
	Stopped bool                      `json:"original_session_stopped"`
}

func historyStopped(s Session) bool {
	return !s.Stopped.IsZero() && (s.State == "STOPPING" || s.State == "CLEANING" || s.State == "CLOSED" || s.State == "QUARANTINED" || s.State == "FAULTED")
}
func historyContextOf(v HistorySummary) historyContext {
	return historyContext{v.Profile, v.Scope, v.SessionVersion, v.Started, v.Upper, v.HardDeadline, v.Price, v.Budget, v.Paid, v.Terms, v.FundingHash, v.Stopped}
}
func historySeal(v HistorySummary) string {
	fields := []string{"P11/RENTAL/COMPLETE_HISTORY/1", v.AnchorHash, v.TailHash, strconv.FormatInt(v.CandidateCount, 10), strconv.FormatInt(v.QualifiedCount, 10), v.LastReportHash, v.AvailableNS, v.FaultNS, v.UnknownNS, v.UnreportedNS, v.Status, "", "", "", ""}
	if v.VerifiedMS != nil {
		fields[11] = strconv.FormatInt(*v.VerifiedMS, 10)
	}
	if v.RemainderNS != nil {
		fields[12] = strconv.FormatInt(*v.RemainderNS, 10)
	}
	if v.Charge != nil {
		fields[13] = strconv.FormatInt(int64(*v.Charge), 10)
	}
	if v.Refund != nil {
		fields[14] = strconv.FormatInt(int64(*v.Refund), 10)
	}
	if v.Profile == HistoryGapMeterProfile {
		fields[0] = "P11/RENTAL/COMPLETE_HISTORY/2"
		if v.GapCount == nil || v.GapQualified == nil {
			return ""
		}
		fields = append(fields, strconv.FormatInt(*v.GapCount, 10), strconv.FormatInt(*v.GapQualified, 10), v.GapFaultNS, v.GapHistoryHash)
	}
	return av.Digest([]byte(strings.Join(fields, "\n") + "\n"))
}
func nanoCounter(value string) (int64, error) {
	n, e := strconv.ParseInt(value, 10, 64)
	if e != nil || n < 0 || n > int64(time.Duration(MaximumSessionDurationMS)*time.Millisecond) || strconv.FormatInt(n, 10) != value {
		return 0, ErrMeter
	}
	return n, nil
}
func canonicalMeterTime(t time.Time) bool {
	_, e := rentalaccess.ReadyTimestamp(t.Format(time.RFC3339Nano))
	return e == nil
}
func (v HistorySummary) Validate() error {
	if v.Profile != HistoryMeterProfile && v.Profile != HistoryGapMeterProfile || v.SessionVersion < 1 || v.SessionVersion > rentalaccess.CleanupMaximumVersion || !canonicalMeterTime(v.Upper) || !canonicalMeterTime(v.Observed) || v.Upper.After(v.Observed) || v.BuyerAccepted || v.BudgetReleased || v.Price.Validate() != nil || v.Price.Unit != pricing.Hour || v.Budget < 1 || v.Paid < v.Budget || len(v.Terms) < 1 || len(v.Terms) > 128 || !isSHA(v.FundingHash) || !isSHA(v.AnchorHash) || !isSHA(v.TailHash) || !isSHA(v.HistoryHash) || !isSHA(v.LastReportHash) || v.CandidateCount < 0 || v.CandidateCount > MaximumAvailabilityCandidates || v.QualifiedCount < 0 || v.QualifiedCount > v.CandidateCount {
		return ErrMeter
	}
	if _, e := money.New(int64(v.Paid)); e != nil {
		return ErrMeter
	}
	if _, e := money.New(int64(v.Budget)); e != nil {
		return ErrMeter
	}
	if _, e := rentalaccess.CleanupMessage(v.Scope, rentalaccess.CleanupWrite{Expected: 1, Generation: v.Scope.Generation, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: v.Scope.ExecutionManifestHash, Profile: rentalaccess.CleanupProfile}); e != nil {
		return ErrMeter
	}
	seen := map[string]bool{}
	for _, id := range v.Terms {
		if !ids.Valid(id) || seen[id] {
			return ErrMeter
		}
		seen[id] = true
	}
	available, ae := nanoCounter(v.AvailableNS)
	faults, fe := nanoCounter(v.FaultNS)
	unknown, ue := nanoCounter(v.UnknownNS)
	gap, ge := nanoCounter(v.UnreportedNS)
	if ae != nil || fe != nil || ue != nil || ge != nil || gap > unknown {
		return ErrMeter
	}
	elapsed := int64(0)
	if v.Started == nil {
		if v.HardDeadline != nil || v.CandidateCount != 0 || available != 0 || faults != 0 || unknown != 0 || gap != 0 {
			return ErrMeter
		}
	} else {
		if v.HardDeadline == nil || !canonicalMeterTime(*v.Started) || !canonicalMeterTime(*v.HardDeadline) || v.Upper.Before(*v.Started) || v.Upper.After(*v.HardDeadline) || v.HardDeadline.Sub(*v.Started) > time.Duration(MaximumSessionDurationMS)*time.Millisecond {
			return ErrMeter
		}
		elapsed = v.Upper.Sub(*v.Started).Nanoseconds()
	}
	if available+faults+unknown != elapsed || v.CandidateCount == 0 && (v.LastReportHash != strings.Repeat("0", 64) || v.TailHash != v.AnchorHash) {
		return ErrMeter
	}
	var gapFault int64
	if v.Profile == HistoryGapMeterProfile {
		if v.GapCount == nil || v.GapQualified == nil || *v.GapCount < 0 || *v.GapCount > 64 || *v.GapQualified < 0 || *v.GapQualified > *v.GapCount || !isSHA(v.GapHistoryHash) {
			return ErrMeter
		}
		gf, e := nanoCounter(v.GapFaultNS)
		if e != nil || gf > faults || !v.Stopped && *v.GapCount != 0 || v.Started == nil && (*v.GapCount != 0 || gf != 0) || *v.GapCount == 0 && v.GapHistoryHash != v.AnchorHash || *v.GapQualified == 0 && gf != 0 {
			return ErrMeter
		}
		gapFault = gf
	} else if v.GapCount != nil || v.GapQualified != nil || v.GapFaultNS != "" || v.GapHistoryHash != "" {
		return ErrMeter
	}
	// A signed UNKNOWN partition does not establish a known zero amount.
	if v.QualifiedCount == 0 && (available != 0 || faults != gapFault) || (v.CandidateCount == 0 && gap != unknown) {
		return ErrMeter
	}
	known := available+faults > 0 || v.Stopped && v.Started == nil && v.CandidateCount == 0
	if v.Profile == HistoryMeterProfile {
		known = v.QualifiedCount > 0 || v.Stopped && v.Started == nil && v.CandidateCount == 0
	}
	if !known {
		if v.Status != "AWAITING_INDEPENDENT_EVIDENCE" || v.VerifiedMS != nil || v.RemainderNS != nil || v.Charge != nil || v.Refund != nil {
			return ErrMeter
		}
	} else {
		if v.VerifiedMS == nil || v.RemainderNS == nil || v.Charge == nil || *v.VerifiedMS != available/int64(time.Millisecond) || *v.RemainderNS != available%int64(time.Millisecond) {
			return ErrMeter
		}
		charge, e := v.Price.AmountCapped(pricing.Usage{BillableMS: v.VerifiedMS}, v.Budget)
		if e != nil || *v.Charge != charge {
			return ErrMeter
		}
		expected := "PROVISIONAL"
		if v.Stopped {
			expected = "AWAITING_INDEPENDENT_EVIDENCE"
			if unknown == 0 {
				expected = "PENDING_BUYER"
			}
		}
		if v.Status != expected {
			return ErrMeter
		}
		if expected == "PENDING_BUYER" {
			if v.Refund == nil || *v.Refund != v.Paid-charge {
				return ErrMeter
			}
		} else if v.Refund != nil {
			return ErrMeter
		}
	}
	raw, e := json.Marshal(historyContextOf(v))
	if e != nil || av.Digest(raw) != v.AnchorHash || historySeal(v) != v.HistoryHash {
		return ErrMeter
	}
	return nil
}
func (v RentalBillingOutcome) Validate() error {
	if v.Profile != RentalBillingProfile || !ids.Valid(v.Qualification) || !ids.Valid(v.Meter) || v.Gross < 0 || v.Commission < 0 || v.Seller < 0 || v.RefundDue < 0 || v.Gross != v.Commission+v.Seller || v.Meaning != "ACCEPTED_EARNED_MIRROR_REFUND_AND_CHANNEL_CREDIT_SEPARATE" || (v.Gross > 0) != ids.Valid(v.Journal) || v.Gross == 0 && v.Journal != "" {
		return ErrMeter
	}
	for _, amount := range []money.Fen{v.Gross, v.Commission, v.Seller, v.RefundDue} {
		if _, e := money.New(int64(amount)); e != nil {
			return ErrMeter
		}
	}
	return nil
}
func (v MeterDecision) Validate() error {
	if !ids.Valid(v.ID) || !ids.Valid(v.Calculation) || !ids.Valid(v.Actor) || !canonicalMeterTime(v.Created) {
		return ErrMeter
	}
	switch v.Decision {
	case "ACCEPT":
		if v.Reason != "ORIGINAL_COMPLETE_HOURLY_METER_ACCEPTED" || v.Settlement == nil || v.Settlement.Validate() != nil {
			return ErrMeter
		}
	case "REJECT":
		if v.Settlement != nil || (v.Reason != "ORIGINAL_DURATION_DISPUTED" && v.Reason != "INDEPENDENT_EVIDENCE_DISPUTED") {
			return ErrMeter
		}
	default:
		return ErrMeter
	}
	return nil
}
