package rentalaccess

// Preparation probes describe an authenticated connection to one prepared local
// owner. They never authorize work, paid time, cleanup, hardware attestation or
// funding. The independent observer and platform approval remain separate.
import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const ReadyChallengeProfile = "P11_RENTAL_PREPARATION_CHALLENGE_ED25519_1"
const ReadyReplyProfile = "P11_RENTAL_PREPARED_REPLY_ED25519_1"
const MaximumReadyBytes = 8192
const MaximumReadyTerm = 30 * time.Second

type ReadyScope struct {
	Original   CleanupScope `json:"original"`
	Connection string       `json:"connection_ref"`
	Actor      string       `json:"actor_id"`
}

func (s ReadyScope) Validate() error {
	_, e := CleanupMessage(s.Original, CleanupWrite{Expected: 1, Generation: s.Original.Generation, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: s.Original.ExecutionManifestHash, Profile: CleanupProfile})
	if e != nil || !ids.Valid(s.Connection) || (s.Actor != s.Original.Buyer && s.Actor != s.Original.Seller) {
		return ErrAccess
	}
	return nil
}
func PreparationReadyScope(p Prepared, actor string) ReadyScope {
	m := p.Details()
	return ReadyScope{Original: CleanupScope{Session: m.Session, Order: m.Order, Buyer: m.Buyer, Seller: m.Seller, Device: m.Device, Resource: m.Resource, Generation: m.Generation, Environment: m.Environment, EnvironmentHash: m.EnvironmentHash, ExecutionManifestHash: p.Digest()}, Connection: p.Approval().Connection, Actor: actor}
}
func (s ReadyScope) fields() []string {
	o := s.Original
	return []string{o.Session, o.Order, o.Buyer, o.Seller, o.Device, o.Resource, o.Generation, o.Environment, o.EnvironmentHash, o.ExecutionManifestHash, s.Connection, s.Actor}
}
func ReadyTimestamp(s string) (time.Time, error) { return readyTime(s) }
func readyTime(s string) (time.Time, error) {
	t, e := time.Parse(time.RFC3339Nano, s)
	if e != nil || t.Year() < 2000 || t.Year() > 2100 || t.Nanosecond()%1000 != 0 || s != t.UTC().Format(time.RFC3339Nano) {
		return time.Time{}, ErrAccess
	}
	return t, nil
}

type ReadyChallenge struct {
	Profile         string     `json:"profile_id"`
	ID              string     `json:"challenge_id"`
	Scope           ReadyScope `json:"scope"`
	Version         int64      `json:"session_version"`
	Phase           string     `json:"session_state"`
	SourceHash      string     `json:"source_digest"`
	CertificateHash string     `json:"endpoint_certificate_sha256"`
	Issued          string     `json:"issued_at"`
	Expires         string     `json:"expires_at"`
	KeyID           string     `json:"issuer_key_id"`
	Signature       string     `json:"signature"`
}

func (c ReadyChallenge) Message() ([]byte, error) {
	issued, ie := readyTime(c.Issued)
	expires, xe := readyTime(c.Expires)
	if c.Profile != ReadyChallengeProfile || !ids.Valid(c.ID) || !ids.Valid(c.KeyID) || c.Scope.Validate() != nil || !executionlease.Hash(c.CertificateHash) || !executionlease.Hash(c.SourceHash) || c.Version < 2 || c.Version > CleanupMaximumVersion-2 || ie != nil || xe != nil || !expires.After(issued) || expires.Sub(issued) > MaximumReadyTerm {
		return nil, ErrAccess
	}
	if c.Phase == "PREPARING" {
		if c.Scope.Actor != c.Scope.Original.Seller {
			return nil, ErrAccess
		}
	} else if c.Phase == "READY_WAIT_BUYER" {
		if c.Scope.Actor != c.Scope.Original.Buyer {
			return nil, ErrAccess
		}
	} else {
		return nil, ErrAccess
	}
	fields := append([]string{c.Profile, c.ID}, c.Scope.fields()...)
	fields = append(fields, strconv.FormatInt(c.Version, 10), c.Phase, c.SourceHash, c.CertificateHash, c.Issued, c.Expires, c.KeyID)
	return []byte(strings.Join(fields, "\n") + "\n"), nil
}
func (c ReadyChallenge) Digest() string {
	raw, e := json.Marshal(c)
	if e != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func (s *Signer) SignReadyChallenge(c ReadyChallenge) (ReadyChallenge, error) {
	if s == nil {
		return ReadyChallenge{}, ErrAccess
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	c.Profile = ReadyChallengeProfile
	c.KeyID = s.keyID
	c.Signature = ""
	message, e := c.Message()
	if e != nil || len(s.key) != 64 {
		return ReadyChallenge{}, ErrAccess
	}
	c.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(s.key, message))
	return c, nil
}

// VerifyReadyChallenge uses explicitly installed platform pins. It cannot treat
// an incoming challenge/key or received preparation as a local approval.
func (v *Verifier) VerifyReadyChallenge(c ReadyChallenge, original ReadyScope, now time.Time) error {
	if v == nil || c.Scope != original {
		return ErrAccess
	}
	message, e := c.Message()
	issued, ie := readyTime(c.Issued)
	expires, xe := readyTime(c.Expires)
	if e != nil || ie != nil || xe != nil || now.Before(issued) || !now.Before(expires) {
		return ErrAccess
	}
	signature, e := segment(c.Signature, ed25519.SignatureSize)
	if e != nil || len(signature) != 64 {
		return ErrAccess
	}
	v.mu.RLock()
	key := append(ed25519.PublicKey(nil), v.keys[c.KeyID]...)
	v.mu.RUnlock()
	defer clear(key)
	if len(key) != 32 || !ed25519.Verify(key, message, signature) {
		return ErrAccess
	}
	return nil
}

type ReadyReply struct {
	Profile         string     `json:"profile_id"`
	Challenge       string     `json:"challenge_id"`
	ChallengeHash   string     `json:"challenge_sha256"`
	Scope           ReadyScope `json:"scope"`
	LocalGeneration string     `json:"local_generation"`
	PhysicalHash    string     `json:"physical_digest"`
	ApprovalHash    string     `json:"local_approval_digest"`
	Engine          string     `json:"engine_kind"`
	Release         string     `json:"engine_release"`
	ModelHash       string     `json:"model_digest"`
	RecipeHash      string     `json:"recipe_digest"`
	PreparedUntil   string     `json:"prepared_until"`
	Observed        string     `json:"observed_at"`
	Signature       string     `json:"signature"`
}

func (r ReadyReply) Message() ([]byte, error) {
	g, e := strconv.ParseInt(r.LocalGeneration, 10, 64)
	observed, te := readyTime(r.Observed)
	prepared, pe := readyTime(r.PreparedUntil)
	if r.Profile != ReadyReplyProfile || !ids.Valid(r.Challenge) || r.Scope.Validate() != nil || e != nil || g < 1 || strconv.FormatInt(g, 10) != r.LocalGeneration || te != nil || pe != nil || !prepared.After(observed) || prepared.Sub(observed) > 2*time.Minute || len(r.Release) < 1 || len(r.Release) > 128 {
		return nil, ErrAccess
	}
	if r.Engine != "LLAMA_CPP_NATIVE" && r.Engine != "COMFYUI" && r.Engine != "LM_STUDIO" && r.Engine != "LMA_LOCAL" {
		return nil, ErrAccess
	}
	for _, s := range []string{r.ChallengeHash, r.PhysicalHash, r.ApprovalHash, r.ModelHash, r.RecipeHash} {
		if !executionlease.Hash(s) {
			return nil, ErrAccess
		}
	}
	for _, c := range r.Release {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-' || c == '+') {
			return nil, ErrAccess
		}
	}
	fields := append([]string{r.Profile, r.Challenge, r.ChallengeHash}, r.Scope.fields()...)
	fields = append(fields, r.LocalGeneration, r.PhysicalHash, r.ApprovalHash, r.Engine, r.Release, r.ModelHash, r.RecipeHash, r.PreparedUntil, r.Observed)
	return []byte(strings.Join(fields, "\n") + "\n"), nil
}
func (r ReadyReply) Bind(c ReadyChallenge) error {
	_, e := r.Message()
	prepared, pe := readyTime(r.PreparedUntil)
	observed, oe := readyTime(r.Observed)
	issued, ie := readyTime(c.Issued)
	expires, xe := readyTime(c.Expires)
	_, ce := c.Message()
	if e != nil || ce != nil || oe != nil || ie != nil || xe != nil || pe != nil || !prepared.After(observed) || prepared.Sub(observed) > 2*time.Minute || r.Challenge != c.ID || r.ChallengeHash != c.Digest() || r.Scope != c.Scope || observed.Before(issued) || !observed.Before(expires) {
		return ErrAccess
	}
	return nil
}
func SignReadyReply(key ed25519.PrivateKey, c ReadyChallenge, r ReadyReply) (ReadyReply, error) {
	r.Profile = ReadyReplyProfile
	r.Challenge = c.ID
	r.ChallengeHash = c.Digest()
	r.Scope = c.Scope
	r.Signature = ""
	if len(key) != 64 {
		return ReadyReply{}, ErrAccess
	}
	derived := ed25519.NewKeyFromSeed(key.Seed())
	defer clear(derived)
	if !bytes.Equal(derived, key) || r.Bind(c) != nil {
		return ReadyReply{}, ErrAccess
	}
	message, _ := r.Message()
	r.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, message))
	return r, nil
}
func VerifyReadyReply(key ed25519.PublicKey, c ReadyChallenge, r ReadyReply) error {
	if len(key) != 32 || r.Bind(c) != nil {
		return ErrAccess
	}
	message, _ := r.Message()
	signature, e := segment(r.Signature, 64)
	if e != nil || len(signature) != 64 || !ed25519.Verify(key, message, signature) {
		return ErrAccess
	}
	return nil
}
func DecodeReadyChallenge(raw []byte) (ReadyChallenge, error) {
	var c ReadyChallenge
	if strictjson.Decode(raw, &c, MaximumReadyBytes) != nil {
		return c, ErrAccess
	}
	if _, e := c.Message(); e != nil {
		return c, e
	}
	return c, nil
}
func DecodeReadyReply(raw []byte) (ReadyReply, error) {
	var r ReadyReply
	if strictjson.Decode(raw, &r, MaximumReadyBytes) != nil {
		return r, ErrAccess
	}
	if _, e := r.Message(); e != nil {
		return r, e
	}
	return r, nil
}
