// Package rentalinspection binds independent manual inspection records to one
// original rental cleanup report. A signature authenticates the declared human
// observation; it is NOT a hardware attestation or an automated GPU probe.
package rentalinspection

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const Profile = "P11_RENTAL_CLEANUP_INSPECTION_ED25519_1"
const SourceProfile = "P11_RENTAL_CLEANUP_INSPECTION_SOURCE_1"
const ArtifactProfile = "P11_RENTAL_CLEANUP_INSPECTION_ARTIFACT_1"
const Method = "MANUAL_PHYSICAL_INSPECTION_1"
const MaximumArtifactBytes = 8192
const MaximumBundleBytes = 32768
const WitnessProfile = "P11_RENTAL_MANUAL_CHECK_WITNESS_1"

var ErrInspection = errors.New("independent original manual cleanup inspection required")

type Scope struct {
	Original     rentalaccess.CleanupScope `json:"original"`
	Report       string                    `json:"report_id"`
	ReportDigest string                    `json:"report_digest"`
	CleanupHash  string                    `json:"cleanup_manifest_hash"`
	ReportedAt   string                    `json:"reported_at"`
}

func Digest(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }
func hash(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, c := range value {
		if c < '0' || c > '9' && c < 'a' || c > 'f' {
			return false
		}
	}
	return true
}
func Timestamp(value string) (time.Time, error) {
	t, e := time.Parse(time.RFC3339Nano, value)
	if e != nil || t.Year() < 2000 || t.Year() > 2100 || t.Nanosecond()%1000 != 0 || value != t.UTC().Format(time.RFC3339Nano) {
		return time.Time{}, ErrInspection
	}
	return t, nil
}
func (s Scope) Validate() error {
	_, e := rentalaccess.CleanupMessage(s.Original, rentalaccess.CleanupWrite{Expected: 1, Generation: s.Original.Generation, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: s.CleanupHash, Profile: rentalaccess.CleanupProfile})
	_, te := Timestamp(s.ReportedAt)
	if e != nil || te != nil || !ids.Valid(s.Report) || !hash(s.ReportDigest) || !hash(s.CleanupHash) {
		return ErrInspection
	}
	return nil
}

// Source is trusted process configuration, independently provisioned, not a key
// supplied by an incoming inspection. Provisioner and observer are distinct.
type Source struct {
	Profile         string `json:"profile_id"`
	ID              string `json:"source_id"`
	KeyID           string `json:"key_id"`
	Observer        string `json:"observer_id"`
	ApprovedBy      string `json:"provisioned_by"`
	ApprovalDigest  string `json:"provisioning_digest"`
	PublicKey       string `json:"public_key"`
	Resource        string `json:"resource_id"`
	EnvironmentHash string `json:"kernel_environment_digest"`
	Method          string `json:"method"`
	ValidFrom       string `json:"valid_from"`
	ValidUntil      string `json:"valid_until"`
}

func (s Source) Validate() error {
	key, e := base64.RawURLEncoding.Strict().DecodeString(s.PublicKey)
	from, fe := Timestamp(s.ValidFrom)
	until, ue := Timestamp(s.ValidUntil)
	for _, id := range []string{s.ID, s.KeyID, s.Observer, s.ApprovedBy, s.Resource} {
		if !ids.Valid(id) {
			return ErrInspection
		}
	}
	if s.Profile != SourceProfile || s.Method != Method || s.Observer == s.ApprovedBy || !hash(s.ApprovalDigest) || !hash(s.EnvironmentHash) || e != nil || len(key) != 32 || base64.RawURLEncoding.EncodeToString(key) != s.PublicKey || fe != nil || ue != nil || !from.Before(until) || until.Sub(from) > 366*24*time.Hour {
		return ErrInspection
	}
	return nil
}
func (s Source) Digest() string { raw, _ := json.Marshal(s); return Digest(raw) }
func (s Source) Matches(scope Scope, at time.Time) error {
	if s.Validate() != nil || scope.Validate() != nil || s.Resource != scope.Original.Resource || s.EnvironmentHash != scope.Original.EnvironmentHash || s.Observer == scope.Original.Buyer || s.Observer == scope.Original.Seller || s.ApprovedBy == scope.Original.Buyer || s.ApprovedBy == scope.Original.Seller {
		return ErrInspection
	}
	from, _ := Timestamp(s.ValidFrom)
	until, _ := Timestamp(s.ValidUntil)
	if at.Before(from) || !at.Before(until) {
		return ErrInspection
	}
	return nil
}

type Check struct {
	Code          string   `json:"check_code"`
	Outcome       string   `json:"outcome"`
	WitnessHashes []string `json:"witness_sha256"`
}
type Artifact struct {
	Profile    string  `json:"profile_id"`
	Method     string  `json:"method"`
	Scope      Scope   `json:"scope"`
	Observer   string  `json:"observer_id"`
	ObservedAt string  `json:"observed_at"`
	Checks     []Check `json:"checks"`
}

func RequiredChecks(kind string) []string {
	switch kind {
	case "RENTAL_WORK_STOPPED":
		return []string{"ORIGINAL_REQUESTS_JOINED", "FUTURE_STARTS_REVOKED"}
	case "RENTAL_RESIDUALS_CLEARED":
		return []string{"ORIGINAL_WORKSPACE_CLEARED", "ORIGINAL_CONTENT_KEYS_HANDLED"}
	}
	return nil
}
func (a Artifact) Validate(kind string) error {
	checks := RequiredChecks(kind)
	at, e := Timestamp(a.ObservedAt)
	reported, re := Timestamp(a.Scope.ReportedAt)
	if a.Profile != ArtifactProfile || a.Method != Method || a.Scope.Validate() != nil || !ids.Valid(a.Observer) || e != nil || re != nil || at.Before(reported) || len(checks) == 0 || len(a.Checks) != len(checks) {
		return ErrInspection
	}
	for i, c := range a.Checks {
		if c.Code != checks[i] || (c.Outcome != "CONFIRMED_CLEAR" && c.Outcome != "UNRESOLVED") || len(c.WitnessHashes) < 1 || len(c.WitnessHashes) > 8 || !sort.StringsAreSorted(c.WitnessHashes) {
			return ErrInspection
		}
		for j, h := range c.WitnessHashes {
			if !hash(h) || j > 0 && h == c.WitnessHashes[j-1] {
				return ErrInspection
			}
		}
	}
	return nil
}
func (a Artifact) Clear() bool {
	for _, c := range a.Checks {
		if c.Outcome != "CONFIRMED_CLEAR" {
			return false
		}
	}
	return len(a.Checks) > 0
}

type Statement struct {
	Profile      string `json:"profile_id"`
	ID           string `json:"inspection_id"`
	Source       string `json:"source_id"`
	KeyID        string `json:"key_id"`
	SourceDigest string `json:"source_digest"`
	Observer     string `json:"observer_id"`
	Kind         string `json:"evidence_type"`
	Method       string `json:"method"`
	Scope        Scope  `json:"scope"`
	ObservedAt   string `json:"observed_at"`
	ValidUntil   string `json:"valid_until"`
	ArtifactHash string `json:"artifact_sha256"`
	Signature    string `json:"signature"`
}

// Witness is a content-free contemporaneous human observation, not a copied
// device response, customer content, key, filename, command or remote URL.
type Witness struct {
	Profile    string `json:"profile_id"`
	Scope      Scope  `json:"scope"`
	Observer   string `json:"observer_id"`
	ObservedAt string `json:"observed_at"`
	CheckCode  string `json:"check_code"`
	Outcome    string `json:"outcome"`
	RecordRef  string `json:"physical_record_ref"`
}

func (w Witness) Validate(a Artifact) error {
	if w.Profile != WitnessProfile || w.Scope != a.Scope || w.Observer != a.Observer || w.ObservedAt != a.ObservedAt || !ids.Valid(w.RecordRef) {
		return ErrInspection
	}
	for _, check := range a.Checks {
		if check.Code == w.CheckCode && check.Outcome == w.Outcome {
			return nil
		}
	}
	return ErrInspection
}

type Bundle struct {
	Statement     Statement `json:"statement"`
	ArtifactUTF8  string    `json:"artifact_utf8"`
	WitnessesUTF8 []string  `json:"witnesses_utf8"`
}

func (st Statement) Message() ([]byte, error) {
	at, e := Timestamp(st.ObservedAt)
	until, ue := Timestamp(st.ValidUntil)
	reported, re := Timestamp(st.Scope.ReportedAt)
	if st.Profile != Profile || st.Method != Method || st.Scope.Validate() != nil || e != nil || ue != nil || re != nil || at.Before(reported) || !until.After(at) || until.Sub(at) > time.Hour || len(RequiredChecks(st.Kind)) == 0 || !hash(st.SourceDigest) || !hash(st.ArtifactHash) {
		return nil, ErrInspection
	}
	for _, id := range []string{st.ID, st.Source, st.KeyID, st.Observer} {
		if !ids.Valid(id) {
			return nil, ErrInspection
		}
	}
	s := st.Scope.Original
	return []byte(strings.Join([]string{Profile, st.ID, st.Source, st.KeyID, st.SourceDigest, st.Observer, st.Kind, Method, s.Session, s.Order, s.Buyer, s.Seller, s.Device, s.Resource, s.Generation, s.Environment, s.EnvironmentHash, s.ExecutionManifestHash, st.Scope.Report, st.Scope.ReportDigest, st.Scope.CleanupHash, st.Scope.ReportedAt, st.ObservedAt, st.ValidUntil, st.ArtifactHash, ""}, "\n")), nil
}
func (b Bundle) Verify(source Source) (Artifact, error) {
	var a Artifact
	raw := []byte(b.ArtifactUTF8)
	st := b.Statement
	if len(raw) > MaximumArtifactBytes || strictjson.Decode(raw, &a, MaximumArtifactBytes) != nil || a.Validate(st.Kind) != nil || a.Scope != st.Scope || a.Observer != st.Observer || a.ObservedAt != st.ObservedAt || Digest(raw) != st.ArtifactHash {
		return a, ErrInspection
	}
	canonical, e := json.Marshal(a)
	if e != nil || !bytes.Equal(raw, canonical) || len(b.WitnessesUTF8) < 2 || len(b.WitnessesUTF8) > 8 {
		return a, ErrInspection
	}
	witnesses := map[string]Witness{}
	previous := ""
	needed := map[string]bool{}
	for _, check := range a.Checks {
		for _, h := range check.WitnessHashes {
			needed[h] = true
		}
	}
	for _, text := range b.WitnessesUTF8 {
		var witness Witness
		wire := []byte(text)
		h := Digest(wire)
		if len(wire) > 4096 || strictjson.Decode(wire, &witness, 4096) != nil || witness.Validate(a) != nil || h <= previous || !needed[h] {
			return a, ErrInspection
		}
		previous = h
		canonical, e := json.Marshal(witness)
		if e != nil || !bytes.Equal(canonical, wire) {
			return a, ErrInspection
		}
		witnesses[h] = witness
	}
	if len(needed) != len(witnesses) {
		return a, ErrInspection
	}
	for _, check := range a.Checks {
		for _, h := range check.WitnessHashes {
			if witnesses[h].CheckCode != check.Code || witnesses[h].Outcome != check.Outcome {
				return a, ErrInspection
			}
		}
	}
	at, _ := Timestamp(st.ObservedAt)
	until, _ := Timestamp(st.ValidUntil)
	sourceUntil, _ := Timestamp(source.ValidUntil)
	if source.Matches(st.Scope, at) != nil || source.Digest() != st.SourceDigest || st.Source != source.ID || st.KeyID != source.KeyID || st.Observer != source.Observer || until.After(sourceUntil) {
		return a, ErrInspection
	}
	message, e := st.Message()
	public, pe := base64.RawURLEncoding.Strict().DecodeString(source.PublicKey)
	signature, se := base64.RawURLEncoding.Strict().DecodeString(st.Signature)
	if e != nil || pe != nil || len(public) != 32 || se != nil || len(signature) != 64 || base64.RawURLEncoding.EncodeToString(signature) != st.Signature || !ed25519.Verify(public, message, signature) {
		return a, ErrInspection
	}
	return a, nil
}
func Sign(source Source, key ed25519.PrivateKey, id, kind string, a Artifact, witnesses []Witness, until time.Time) (Bundle, error) {
	var out Bundle
	if len(key) != 64 || a.Validate(kind) != nil {
		return out, ErrInspection
	}
	derived := ed25519.NewKeyFromSeed(key.Seed())
	defer clear(derived)
	if !bytes.Equal(derived, key) || base64.RawURLEncoding.EncodeToString(derived.Public().(ed25519.PublicKey)) != source.PublicKey {
		return out, ErrInspection
	}
	raw, e := json.Marshal(a)
	if e != nil || len(raw) > MaximumArtifactBytes {
		return out, ErrInspection
	}
	out = Bundle{Statement: Statement{Profile: Profile, ID: id, Source: source.ID, KeyID: source.KeyID, SourceDigest: source.Digest(), Observer: source.Observer, Kind: kind, Method: Method, Scope: a.Scope, ObservedAt: a.ObservedAt, ValidUntil: until.UTC().Format(time.RFC3339Nano), ArtifactHash: Digest(raw)}, ArtifactUTF8: string(raw)}
	for _, w := range witnesses {
		if w.Validate(a) != nil {
			return Bundle{}, ErrInspection
		}
		wire, e := json.Marshal(w)
		if e != nil {
			return Bundle{}, e
		}
		out.WitnessesUTF8 = append(out.WitnessesUTF8, string(wire))
	}
	sort.Slice(out.WitnessesUTF8, func(i, j int) bool {
		return Digest([]byte(out.WitnessesUTF8[i])) < Digest([]byte(out.WitnessesUTF8[j]))
	})
	message, e := out.Statement.Message()
	if e != nil {
		return Bundle{}, e
	}
	out.Statement.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, message))
	if _, e = out.Verify(source); e != nil {
		return Bundle{}, e
	}
	wire, e := json.Marshal(out)
	if e != nil || len(wire) > MaximumBundleBytes {
		return Bundle{}, ErrInspection
	}
	return out, nil
}
func Decode(raw []byte) (Bundle, error) {
	var b Bundle
	if strictjson.Decode(raw, &b, MaximumBundleBytes) != nil {
		return b, ErrInspection
	}
	return b, nil
}
func SourceKey(id, key string) string { return id + "/" + key }
func InspectionScopeSnapshot(scope Scope, id, source string) map[string]string {
	s := scope.Original
	return map[string]string{"profile_id": "P11_RENTAL_CLEANUP_EVIDENCE_1", "session_id": s.Session, "order_id": s.Order, "buyer_id": s.Buyer, "seller_id": s.Seller, "device_id": s.Device, "resource_id": s.Resource, "resource_lock_generation": s.Generation, "environment_revision": s.Environment, "kernel_environment_digest": s.EnvironmentHash, "execution_manifest_hash": s.ExecutionManifestHash, "cleanup_manifest_hash": scope.CleanupHash, "report_id": scope.Report, "report_digest": scope.ReportDigest, "inspection_id": id, "inspection_source_digest": source}
}
