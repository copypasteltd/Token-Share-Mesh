// Package rentalmeter authenticates independently corroborated interval records.
// It does not produce physical measurements, establish source qualifications,
// accept a buyer's bill, settle funds or release any original owner/budget.
package rentalmeter

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const SourceProfile = "P11_RENTAL_INTERVAL_METER_SOURCE_1"
const StatementProfile = "P11_RENTAL_INDEPENDENT_INTERVAL_ED25519_1"
const Method = "INDEPENDENT_INTERVAL_RECORD_1"
const GapMethod = "INDEPENDENT_INTERVAL_AND_GAP_FAULT_RECORD_2"
const MaximumBytes = 12288
const MaximumBundleBytes = 24576
const MeasurementProfile = "P11_RENTAL_INDEPENDENT_INTERVAL_RECORD_1"

var ErrRecord = errors.New("original independent interval measurement and configured source required")

type Source struct {
	Profile         string `json:"profile_id"`
	ID              string `json:"source_id"`
	KeyID           string `json:"key_id"`
	Authority       string `json:"authority_id"`
	Reviewer        string `json:"reviewer_id"`
	Evidence        string `json:"approval_evidence_ref"`
	EvidenceHash    string `json:"approval_evidence_sha256"`
	PublicKey       string `json:"public_key"`
	DevicePublicKey string `json:"device_public_key"`
	Resource        string `json:"resource_id"`
	PhysicalHash    string `json:"physical_digest"`
	EnvironmentHash string `json:"kernel_environment_digest"`
	Method          string `json:"measurement_profile_id"`
	ValidFrom       string `json:"valid_from"`
	ValidUntil      string `json:"valid_until"`
}

// ApprovalScope is the exact independently approved metadata. Approval digest
// excludes its own evidence reference/digest, preventing a circular trust root.
func (s Source) ApprovalScope() map[string]string {
	return map[string]string{"profile_id": SourceProfile, "source_id": s.ID, "key_id": s.KeyID, "authority_id": s.Authority, "reviewer_id": s.Reviewer, "public_key": s.PublicKey, "device_public_key": s.DevicePublicKey, "resource_id": s.Resource, "physical_digest": s.PhysicalHash, "kernel_environment_digest": s.EnvironmentHash, "measurement_profile_id": s.Method, "valid_from": s.ValidFrom, "valid_until": s.ValidUntil}
}
func (s Source) Digest() string { raw, _ := json.Marshal(s); return av.Digest(raw) }
func Public(text string) (ed25519.PublicKey, error) {
	raw, e := base64.RawURLEncoding.Strict().DecodeString(text)
	if e != nil || len(raw) != 32 || base64.RawURLEncoding.EncodeToString(raw) != text {
		return nil, ErrRecord
	}
	return ed25519.PublicKey(raw), nil
}
func (s Source) Validate() error {
	for _, id := range []string{s.ID, s.KeyID, s.Authority, s.Reviewer, s.Evidence, s.Resource} {
		if !ids.Valid(id) {
			return ErrRecord
		}
	}
	for _, hash := range []string{s.EvidenceHash, s.PhysicalHash, s.EnvironmentHash} {
		if !executionlease.Hash(hash) {
			return ErrRecord
		}
	}
	from, fe := rentalaccess.ReadyTimestamp(s.ValidFrom)
	until, ue := rentalaccess.ReadyTimestamp(s.ValidUntil)
	_, pe := Public(s.PublicKey)
	_, de := Public(s.DevicePublicKey)
	approval, _ := json.Marshal(s.ApprovalScope())
	if s.Profile != SourceProfile || s.Method != Method && s.Method != GapMethod || s.Authority == s.Reviewer || s.PublicKey == s.DevicePublicKey || pe != nil || de != nil || fe != nil || ue != nil || !until.After(from) || until.Sub(from) > 366*24*time.Hour || s.EvidenceHash != av.Digest(approval) {
		return ErrRecord
	}
	return nil
}

type Segment struct {
	Begins string `json:"starts_at"`
	Ends   string `json:"ends_at"`
	State  string `json:"state"`
}
type Statement struct {
	Profile    string                    `json:"profile_id"`
	ID         string                    `json:"verification_id"`
	SourceHash string                    `json:"source_sha256"`
	Scope      rentalaccess.CleanupScope `json:"scope"`
	Interval   string                    `json:"interval_id"`
	ReportHash string                    `json:"report_sha256"`
	Record     string                    `json:"independent_record_ref"`
	RecordHash string                    `json:"independent_record_sha256"`
	Recorded   string                    `json:"recorded_at"`
	Segments   []Segment                 `json:"segments"`
	Signature  string                    `json:"signature"`
}

func (s Statement) Message() ([]byte, error) {
	o := s.Scope
	if s.Profile != StatementProfile || !ids.Valid(s.ID) || !ids.Valid(s.Interval) || !ids.Valid(s.Record) || !executionlease.Hash(s.SourceHash) || !executionlease.Hash(s.ReportHash) || !executionlease.Hash(s.RecordHash) || len(s.Segments) < 1 || len(s.Segments) > 5 {
		return nil, ErrRecord
	}
	if _, e := rentalaccess.CleanupMessage(o, rentalaccess.CleanupWrite{Expected: 1, Generation: o.Generation, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: o.ExecutionManifestHash, Profile: rentalaccess.CleanupProfile}); e != nil {
		return nil, ErrRecord
	}
	at, e := rentalaccess.ReadyTimestamp(s.Recorded)
	if e != nil {
		return nil, ErrRecord
	}
	fields := []string{s.Profile, s.ID, s.SourceHash, o.Session, o.Order, o.Buyer, o.Seller, o.Device, o.Resource, o.Generation, o.Environment, o.EnvironmentHash, o.ExecutionManifestHash, s.Interval, s.ReportHash, s.Record, s.RecordHash, s.Recorded, strconv.Itoa(len(s.Segments))}
	var last, first time.Time
	for i, v := range s.Segments {
		begin, be := rentalaccess.ReadyTimestamp(v.Begins)
		end, ee := rentalaccess.ReadyTimestamp(v.Ends)
		if be != nil || ee != nil || !end.After(begin) || end.After(at) || i > 0 && !begin.Equal(last) {
			return nil, ErrRecord
		}
		if i == 0 {
			first = begin
		}
		last = end
		switch v.State {
		case "AVAILABLE", "FAULT", "UNKNOWN":
		default:
			return nil, ErrRecord
		}
		if i > 0 && s.Segments[i-1].State == v.State {
			return nil, ErrRecord
		}
		fields = append(fields, v.Begins, v.Ends, v.State)
	}
	if last.Sub(first) > av.MaximumSpan || at.Sub(last) > 24*time.Hour {
		return nil, ErrRecord
	}
	return []byte(strings.Join(fields, "\n") + "\n"), nil
}
func (s Statement) Bind(source Source, r av.Report) error {
	if source.Validate() != nil {
		return ErrRecord
	}
	device, de := Public(source.DevicePublicKey)
	if de != nil || r.VerifyDevice(device) != nil {
		return ErrRecord
	}
	if _, e := s.Message(); e != nil {
		return e
	}
	if _, e := r.Message(); e != nil {
		return ErrRecord
	}
	raw, _ := json.Marshal(r)
	if s.SourceHash != source.Digest() || s.Scope != r.Scope || s.Interval != r.ID || s.ReportHash != av.Digest(raw) || s.Segments[0].Begins != r.Begins || s.Segments[len(s.Segments)-1].Ends != r.Ends || r.PhysicalHash != source.PhysicalHash || r.Scope.Resource != source.Resource || r.Scope.EnvironmentHash != source.EnvironmentHash {
		return ErrRecord
	}
	for _, person := range []string{source.Authority, source.Reviewer} {
		if person == r.Scope.Buyer || person == r.Scope.Seller {
			return ErrRecord
		}
	}
	begin, _ := rentalaccess.ReadyTimestamp(r.Begins)
	end, _ := rentalaccess.ReadyTimestamp(r.Ends)
	at, _ := rentalaccess.ReadyTimestamp(s.Recorded)
	from, _ := rentalaccess.ReadyTimestamp(source.ValidFrom)
	until, _ := rentalaccess.ReadyTimestamp(source.ValidUntil)
	if begin.Before(from) || end.After(until) || at.Before(end) || !at.Before(until) {
		return ErrRecord
	}
	return nil
}
func Sign(key ed25519.PrivateKey, source Source, candidate av.Report, pins *rentalaccess.Verifier, s Statement) (Statement, error) {
	s.Profile = StatementProfile
	s.Signature = ""
	s.SourceHash = source.Digest()
	public, e := Public(source.DevicePublicKey)
	if e != nil || candidate.Verify(public, pins) != nil || s.Bind(source, candidate) != nil || len(key) != 64 {
		return Statement{}, ErrRecord
	}
	derived := ed25519.NewKeyFromSeed(key.Seed())
	defer clear(derived)
	if !bytes.Equal(derived, key) || base64.RawURLEncoding.EncodeToString(derived.Public().(ed25519.PublicKey)) != source.PublicKey {
		return Statement{}, ErrRecord
	}
	message, e := s.Message()
	if e != nil {
		return Statement{}, e
	}
	s.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, message))
	return s, nil
}
func (s Statement) Verify(source Source, candidate av.Report) error {
	if s.Bind(source, candidate) != nil {
		return ErrRecord
	}
	key, e := Public(source.PublicKey)
	signature, se := base64.RawURLEncoding.Strict().DecodeString(s.Signature)
	message, me := s.Message()
	if e != nil || se != nil || me != nil || len(signature) != 64 || base64.RawURLEncoding.EncodeToString(signature) != s.Signature || !ed25519.Verify(key, message, signature) {
		return ErrRecord
	}
	return nil
}
func Decode(raw []byte) (Statement, error) {
	var s Statement
	if strictjson.Decode(raw, &s, MaximumBytes) != nil {
		return s, ErrRecord
	}
	if _, e := s.Message(); e != nil {
		return s, e
	}
	signature, e := base64.RawURLEncoding.Strict().DecodeString(s.Signature)
	if e != nil || len(signature) != 64 || base64.RawURLEncoding.EncodeToString(signature) != s.Signature {
		return s, ErrRecord
	}
	return s, nil
}
