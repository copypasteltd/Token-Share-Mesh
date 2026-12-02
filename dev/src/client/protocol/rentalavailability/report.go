// Package rentalavailability describes sampled DEVICE CANDIDATES. A signature
// authenticates the original report, not continuous hardware availability,
// independently verified hours, task success, acceptance or financial authority.
package rentalavailability

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const Profile = "P11_RENTAL_DEVICE_SAMPLED_INTERVAL_ED25519_1"
const SamplingProfile = "P11_RENTAL_SAMPLED_200MS_CANDIDATE_1"
const ReceiptProfile = "P11_RENTAL_INTERVAL_CANDIDATE_RECEIPT_1"
const MaximumBytes = 8192
const Poll = 200 * time.Millisecond
const MaximumGap = time.Second
const MaximumSpan = 10 * time.Second
const MaximumClockSkew = 2500 * time.Microsecond

var ErrReport = errors.New("original sampled availability candidate required; no billable authority")

func Digest(raw []byte) string { v := sha256.Sum256(raw); return hex.EncodeToString(v[:]) }
func validScope(o rentalaccess.CleanupScope) bool {
	if o.Buyer == o.Seller {
		return false
	}
	for _, id := range []string{o.Session, o.Order, o.Buyer, o.Seller, o.Device, o.Resource, o.Environment} {
		if !ids.Valid(id) {
			return false
		}
	}
	_, e := Counter(o.Generation, false)
	return e == nil && executionlease.Hash(o.EnvironmentHash) && executionlease.Hash(o.ExecutionManifestHash)
}
func Counter(value string, zero bool) (int64, error) {
	v, e := strconv.ParseInt(value, 10, 64)
	if e != nil || v < 0 || !zero && v == 0 || strconv.FormatInt(v, 10) != value {
		return 0, ErrReport
	}
	return v, nil
}

type Report struct {
	Profile          string                    `json:"signature_profile_id"`
	Sampling         string                    `json:"sampling_profile_id"`
	ID               string                    `json:"interval_id"`
	Scope            rentalaccess.CleanupScope `json:"scope"`
	Local            string                    `json:"local_generation"`
	PhysicalHash     string                    `json:"physical_digest"`
	ApprovalHash     string                    `json:"local_approval_digest"`
	Capture          string                    `json:"capture_id"`
	Sequence         string                    `json:"sequence"`
	PreviousHash     string                    `json:"previous_report_sha256"`
	Begins           string                    `json:"starts_at"`
	Ends             string                    `json:"ends_at"`
	MonotonicBeginUS string                    `json:"local_monotonic_begin_us"`
	MonotonicEndUS   string                    `json:"local_monotonic_end_us"`
	Samples          int64                     `json:"sample_count"`
	MaximumGapUS     int64                     `json:"maximum_sample_gap_us"`
	Control          rentalaccess.Control      `json:"original_control"`
	Signature        string                    `json:"signature"`
}

func (r Report) Message() ([]byte, error) {
	o, c := r.Scope, r.Control
	if r.Profile != Profile || r.Sampling != SamplingProfile || !ids.Valid(r.ID) || !ids.Valid(r.Capture) {
		return nil, ErrReport
	}
	if !validScope(o) {
		return nil, ErrReport
	}
	sequence, se := Counter(r.Sequence, false)
	if se != nil || sequence > 65536 {
		return nil, ErrReport
	}
	for _, v := range []string{c.Sequence, c.Terms, c.Generation} {
		if _, e := Counter(v, false); e != nil {
			return nil, ErrReport
		}
	}
	for _, v := range []string{r.Local, r.Sequence} {
		if _, e := Counter(v, false); e != nil {
			return nil, e
		}
	}
	for _, h := range []string{r.PhysicalHash, r.ApprovalHash, r.PreviousHash} {
		if !executionlease.Hash(h) {
			return nil, ErrReport
		}
	}
	begin, be := rentalaccess.ReadyTimestamp(r.Begins)
	end, ee := rentalaccess.ReadyTimestamp(r.Ends)
	mb, bme := Counter(r.MonotonicBeginUS, true)
	me, eme := Counter(r.MonotonicEndUS, true)
	if be != nil || ee != nil || bme != nil || eme != nil || !end.After(begin) || end.Sub(begin) > MaximumSpan || end.Sub(begin) < time.Millisecond || me <= mb || me-mb < 1000 || me-mb > int64(MaximumSpan/time.Microsecond) || r.Samples < 2 || r.Samples > 128 || r.MaximumGapUS < 1 || r.MaximumGapUS > int64(MaximumGap/time.Microsecond) {
		return nil, ErrReport
	}
	elapsed := time.Duration(me-mb) * time.Microsecond
	skew := end.Sub(begin) - elapsed
	if skew < 0 {
		skew = -skew
	}
	if skew > MaximumClockSkew || r.MaximumGapUS > me-mb || int64(r.Samples-1)*r.MaximumGapUS < me-mb {
		return nil, ErrReport
	}
	if _, e := c.Message(); e != nil {
		return nil, ErrReport
	}
	if c.Decision != "ALLOW" || c.Session != o.Session || c.Order != o.Order || c.Seller != o.Seller || c.Device != o.Device || c.Resource != o.Resource || c.Generation != o.Generation || c.EnvironmentHash != o.EnvironmentHash || c.ManifestHash != o.ExecutionManifestHash {
		return nil, ErrReport
	}
	issued, ie := rentalaccess.ReadyTimestamp(c.Issued)
	expires, xe := rentalaccess.ReadyTimestamp(c.Expires)
	hard, he := rentalaccess.ReadyTimestamp(c.HardDeadline)
	if ie != nil || xe != nil || he != nil || begin.Before(issued) || end.After(expires) || end.After(hard) {
		return nil, ErrReport
	}
	controlRaw, e := json.Marshal(c)
	if e != nil {
		return nil, e
	}
	return []byte(strings.Join([]string{r.Profile, r.Sampling, r.ID, o.Session, o.Order, o.Buyer, o.Seller, o.Device, o.Resource, o.Generation, o.Environment, o.EnvironmentHash, o.ExecutionManifestHash, r.Local, r.PhysicalHash, r.ApprovalHash, r.Capture, r.Sequence, r.PreviousHash, r.Begins, r.Ends, r.MonotonicBeginUS, r.MonotonicEndUS, strconv.FormatInt(r.Samples, 10), strconv.FormatInt(r.MaximumGapUS, 10), Digest(controlRaw)}, "\n") + "\n"), nil
}
func Sign(key ed25519.PrivateKey, r Report) (Report, error) {
	r.Profile = Profile
	r.Sampling = SamplingProfile
	r.Signature = ""
	if len(key) != 64 {
		return Report{}, ErrReport
	}
	derived := ed25519.NewKeyFromSeed(key.Seed())
	defer clear(derived)
	if !bytes.Equal(derived, key) {
		return Report{}, ErrReport
	}
	message, e := r.Message()
	if e != nil {
		return Report{}, e
	}
	r.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, message))
	return r, nil
}
func (r Report) VerifyDevice(key ed25519.PublicKey) error {
	message, e := r.Message()
	signature, se := base64.RawURLEncoding.Strict().DecodeString(r.Signature)
	if e != nil || len(key) != 32 || se != nil || len(signature) != 64 || base64.RawURLEncoding.EncodeToString(signature) != r.Signature || !ed25519.Verify(key, message, signature) {
		return ErrReport
	}
	return nil
}
func (r Report) Verify(key ed25519.PublicKey, pins *rentalaccess.Verifier) error {
	if r.VerifyDevice(key) != nil || pins == nil || pins.VerifyControlRecord(r.Control) != nil {
		return ErrReport
	}
	return nil
}

// Follows enforces original sequence/hash continuity without filling any time
// gap. A different capture starts a new monotonic origin, not a new remote owner.
func Follows(previous *Report, next Report) bool {
	sequence, e := Counter(next.Sequence, false)
	if e != nil || sequence > 65536 {
		return false
	}
	if _, e = next.Message(); e != nil {
		return false
	}
	if previous == nil {
		return sequence == 1 && next.PreviousHash == strings.Repeat("0", 64)
	}
	old, e := Counter(previous.Sequence, false)
	if e != nil || old >= 65536 || sequence != old+1 {
		return false
	}
	if _, e = previous.Message(); e != nil {
		return false
	}
	raw, _ := json.Marshal(previous)
	end, _ := rentalaccess.ReadyTimestamp(previous.Ends)
	begin, _ := rentalaccess.ReadyTimestamp(next.Begins)
	if next.Scope != previous.Scope || next.Local != previous.Local || next.PhysicalHash != previous.PhysicalHash || next.ApprovalHash != previous.ApprovalHash || next.PreviousHash != Digest(raw) || begin.Before(end) {
		return false
	}
	if next.Capture == previous.Capture {
		mb, e := Counter(next.MonotonicBeginUS, true)
		me, ee := Counter(previous.MonotonicEndUS, true)
		if e != nil || ee != nil || mb < me || mb-me > int64((365*24*time.Hour)/time.Microsecond) {
			return false
		}
		gapSkew := begin.Sub(end) - time.Duration(mb-me)*time.Microsecond
		if gapSkew < 0 {
			gapSkew = -gapSkew
		}
		if gapSkew > MaximumClockSkew {
			return false
		}
	}
	return true
}
func Decode(raw []byte) (Report, error) {
	var r Report
	if strictjson.Decode(raw, &r, MaximumBytes) != nil {
		return r, ErrReport
	}
	if _, e := r.Message(); e != nil {
		return r, e
	}
	sig, e := base64.RawURLEncoding.Strict().DecodeString(r.Signature)
	if e != nil || len(sig) != 64 || base64.RawURLEncoding.EncodeToString(sig) != r.Signature {
		return r, ErrReport
	}
	return r, nil
}

type Receipt struct {
	Profile        string `json:"profile_id"`
	ID             string `json:"interval_id"`
	Session        string `json:"session_id"`
	Sequence       string `json:"sequence"`
	ReportHash     string `json:"report_sha256"`
	State          string `json:"state"`
	Received       string `json:"received_at"`
	Billable       bool   `json:"billable_confirmed"`
	BudgetReleased bool   `json:"budget_released"`
}

func DecodeReceipt(raw []byte, r Report) (Receipt, error) {
	var v Receipt
	body, e := json.Marshal(r)
	_, shapeErr := r.Message()
	if shapeErr != nil || e != nil || strictjson.Decode(raw, &v, 4096) != nil || v.Profile != ReceiptProfile || v.ID != r.ID || v.Session != r.Scope.Session || v.Sequence != r.Sequence || v.ReportHash != Digest(body) || v.State != "CLAIMED" || v.Billable || v.BudgetReleased {
		return v, ErrReport
	}
	at, e := rentalaccess.ReadyTimestamp(v.Received)
	end, ee := rentalaccess.ReadyTimestamp(r.Ends)
	if e != nil || ee != nil || at.Before(end) {
		return v, ErrReport
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || string(fields["billable_confirmed"]) != "false" || string(fields["budget_released"]) != "false" {
		return v, ErrReport
	}
	return v, nil
}
