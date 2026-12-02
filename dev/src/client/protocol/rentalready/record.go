// Package rentalready authenticates independent observations of a bounded
// connection to the original prepared rental endpoint. It does not prove
// hardware execution, billable availability, successful tasks or money.
package rentalready

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const SourceProfile = "P11_RENTAL_READINESS_SOURCE_1"
const ObservationProfile = "P11_RENTAL_PREPARATION_OBSERVATION_ED25519_1"
const MaximumBundleBytes = 24576

var ErrObservation = errors.New("current independent original preparation observation required")

type Source struct {
	Profile          string `json:"profile_id"`
	ID               string `json:"source_id"`
	KeyID            string `json:"key_id"`
	Observer         string `json:"observer_id"`
	Provisioner      string `json:"provisioned_by"`
	ProvisioningHash string `json:"provisioning_digest"`
	PublicKey        string `json:"public_key"`
	DevicePublicKey  string `json:"device_public_key"`
	Resource         string `json:"resource_id"`
	PhysicalHash     string `json:"physical_digest"`
	EnvironmentHash  string `json:"kernel_environment_digest"`
	CertificateHash  string `json:"endpoint_certificate_sha256"`
	ValidFrom        string `json:"valid_from"`
	ValidUntil       string `json:"valid_until"`
}

func Digest(v []byte) string    { s := sha256.Sum256(v); return hex.EncodeToString(s[:]) }
func (s Source) Digest() string { raw, _ := json.Marshal(s); return Digest(raw) }
func Public(text string) (ed25519.PublicKey, error) {
	raw, e := base64.RawURLEncoding.Strict().DecodeString(text)
	if e != nil || len(raw) != ed25519.PublicKeySize || base64.RawURLEncoding.EncodeToString(raw) != text {
		return nil, ErrObservation
	}
	return ed25519.PublicKey(raw), nil
}
func (s Source) Validate() error {
	for _, v := range []string{s.ID, s.KeyID, s.Observer, s.Provisioner, s.Resource} {
		if !ids.Valid(v) {
			return ErrObservation
		}
	}
	for _, v := range []string{s.ProvisioningHash, s.PhysicalHash, s.EnvironmentHash, s.CertificateHash} {
		if !executionlease.Hash(v) {
			return ErrObservation
		}
	}
	from, fe := rentalaccess.ReadyTimestamp(s.ValidFrom)
	until, ue := rentalaccess.ReadyTimestamp(s.ValidUntil)
	_, pe := Public(s.PublicKey)
	_, de := Public(s.DevicePublicKey)
	if s.Profile != SourceProfile || s.Observer == s.Provisioner || s.PublicKey == s.DevicePublicKey || pe != nil || de != nil || fe != nil || ue != nil || !until.After(from) || until.Sub(from) > 366*24*time.Hour {
		return ErrObservation
	}
	return nil
}
func (s Source) Matches(c rentalaccess.ReadyChallenge, now time.Time) error {
	if s.Validate() != nil {
		return ErrObservation
	}
	if _, e := c.Message(); e != nil {
		return ErrObservation
	}
	o := c.Scope.Original
	from, _ := rentalaccess.ReadyTimestamp(s.ValidFrom)
	until, _ := rentalaccess.ReadyTimestamp(s.ValidUntil)
	issued, _ := rentalaccess.ReadyTimestamp(c.Issued)
	expires, _ := rentalaccess.ReadyTimestamp(c.Expires)
	if c.SourceHash != s.Digest() || c.CertificateHash != s.CertificateHash || o.Resource != s.Resource || o.EnvironmentHash != s.EnvironmentHash || s.Observer == o.Buyer || s.Observer == o.Seller || s.Provisioner == o.Buyer || s.Provisioner == o.Seller || now.Before(issued) || !now.Before(expires) || now.Before(from) || !now.Before(until) || issued.Before(from) || expires.After(until) {
		return ErrObservation
	}
	return nil
}

type Observation struct {
	Profile         string `json:"profile_id"`
	ID              string `json:"observation_id"`
	SourceHash      string `json:"source_digest"`
	Observer        string `json:"observer_id"`
	ChallengeHash   string `json:"challenge_sha256"`
	ReplyHash       string `json:"reply_sha256"`
	CertificateHash string `json:"endpoint_certificate_sha256"`
	Started         string `json:"probe_started_at"`
	Completed       string `json:"probe_completed_at"`
	Signature       string `json:"signature"`
}

func (o Observation) Message() ([]byte, error) {
	if o.Profile != ObservationProfile || !ids.Valid(o.ID) || !ids.Valid(o.Observer) {
		return nil, ErrObservation
	}
	for _, h := range []string{o.SourceHash, o.ChallengeHash, o.ReplyHash, o.CertificateHash} {
		if !executionlease.Hash(h) {
			return nil, ErrObservation
		}
	}
	begin, be := rentalaccess.ReadyTimestamp(o.Started)
	end, ee := rentalaccess.ReadyTimestamp(o.Completed)
	if be != nil || ee != nil || end.Before(begin) || end.Sub(begin) > 5*time.Second {
		return nil, ErrObservation
	}
	return []byte(strings.Join([]string{o.Profile, o.ID, o.SourceHash, o.Observer, o.ChallengeHash, o.ReplyHash, o.CertificateHash, o.Started, o.Completed}, "\n") + "\n"), nil
}

type Bundle struct {
	Challenge   rentalaccess.ReadyChallenge `json:"challenge"`
	Reply       rentalaccess.ReadyReply     `json:"reply"`
	Observation Observation                 `json:"observation"`
}

func (b Bundle) Verify(s Source) error {
	o := b.Observation
	message, e := o.Message()
	if e != nil {
		return e
	}
	begin, _ := rentalaccess.ReadyTimestamp(o.Started)
	end, _ := rentalaccess.ReadyTimestamp(o.Completed)
	if s.Matches(b.Challenge, begin) != nil || s.Matches(b.Challenge, end) != nil || o.SourceHash != s.Digest() || o.Observer != s.Observer || o.CertificateHash != s.CertificateHash || o.ChallengeHash != b.Challenge.Digest() {
		return ErrObservation
	}
	raw, _ := json.Marshal(b.Reply)
	if o.ReplyHash != Digest(raw) || b.Reply.PhysicalHash != s.PhysicalHash {
		return ErrObservation
	}
	device, e := Public(s.DevicePublicKey)
	if e != nil || rentalaccess.VerifyReadyReply(device, b.Challenge, b.Reply) != nil {
		return ErrObservation
	}
	observed, e := rentalaccess.ReadyTimestamp(b.Reply.Observed)
	if e != nil || observed.After(end) {
		return ErrObservation
	}
	// A replay may retain an earlier original device response. The challenge ID
	// remains unique and bounded; this observation is never a billable interval.
	public, e := Public(s.PublicKey)
	signature, se := base64.RawURLEncoding.Strict().DecodeString(o.Signature)
	if e != nil || se != nil || len(signature) != 64 || base64.RawURLEncoding.EncodeToString(signature) != o.Signature || !ed25519.Verify(public, message, signature) {
		return ErrObservation
	}
	wire, e := json.Marshal(b)
	if e != nil || len(wire) > MaximumBundleBytes {
		return ErrObservation
	}
	return nil
}
func Sign(s Source, key ed25519.PrivateKey, id string, c rentalaccess.ReadyChallenge, r rentalaccess.ReadyReply, begin, end time.Time) (Bundle, error) {
	var b Bundle
	if len(key) != 64 {
		return b, ErrObservation
	}
	derived := ed25519.NewKeyFromSeed(key.Seed())
	defer clear(derived)
	public, e := Public(s.PublicKey)
	if e != nil || !bytes.Equal(derived, key) || !bytes.Equal(key.Public().(ed25519.PublicKey), public) {
		return b, ErrObservation
	}
	raw, _ := json.Marshal(r)
	o := Observation{Profile: ObservationProfile, ID: id, SourceHash: s.Digest(), Observer: s.Observer, ChallengeHash: c.Digest(), ReplyHash: Digest(raw), CertificateHash: s.CertificateHash, Started: begin.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano), Completed: end.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)}
	message, e := o.Message()
	if e != nil {
		return b, e
	}
	o.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, message))
	b = Bundle{c, r, o}
	if b.Verify(s) != nil {
		return Bundle{}, ErrObservation
	}
	return b, nil
}
func Decode(raw []byte) (Bundle, error) {
	var b Bundle
	if strictjson.Decode(raw, &b, MaximumBundleBytes) != nil {
		return b, ErrObservation
	}
	return b, nil
}
func EvidenceScope(scope rentalaccess.ReadyScope) map[string]string {
	o := scope.Original
	return map[string]string{"profile_id": "P11_RENTAL_READINESS_EVIDENCE_1", "session_id": o.Session, "order_id": o.Order, "buyer_id": o.Buyer, "seller_id": o.Seller, "device_id": o.Device, "resource_id": o.Resource, "resource_lock_generation": o.Generation, "environment_revision": o.Environment, "kernel_environment_digest": o.EnvironmentHash, "manifest_hash": o.ExecutionManifestHash, "connection_ref": scope.Connection, "actor_id": scope.Actor}
}
