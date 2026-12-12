package rentalmeter

// A missing candidate is never availability. An independent gap record can
// corroborate a FAULT only; its signature does not create a device observation.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/client/protocol/rentalaccess"
	av "p11.local/compute/client/protocol/rentalavailability"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/strictjson"
)

const GapContextProfile = "P11_RENTAL_UNREPORTED_GAP_CONTEXT_1"
const GapStatementProfile = "P11_RENTAL_INDEPENDENT_GAP_FAULT_ED25519_1"
const GapRecordProfile = "P11_RENTAL_INDEPENDENT_GAP_FAULT_RECORD_1"
const GapViewProfile = "P11_RENTAL_GAP_VERIFICATION_VIEW_1"
const MaximumGapHistory = 64

type GapContext struct {
	Profile   string                    `json:"profile_id"`
	Scope     rentalaccess.CleanupScope `json:"scope"`
	Version   int64                     `json:"session_version"`
	Started   string                    `json:"started_at"`
	Upper     string                    `json:"upper_bound"`
	Hard      string                    `json:"hard_deadline_at"`
	Count     string                    `json:"candidate_count"`
	Last      string                    `json:"last_report_sha256"`
	Left      string                    `json:"left_sequence"`
	LeftHash  string                    `json:"left_report_sha256"`
	RightHash string                    `json:"right_report_sha256"`
	Begins    string                    `json:"starts_at"`
	Ends      string                    `json:"ends_at"`
}

func (g GapContext) Digest() string { raw, _ := json.Marshal(g); return av.Digest(raw) }
func (g GapContext) Validate() error {
	if g.Profile != GapContextProfile || g.Version < 1 || g.Version > rentalaccess.CleanupMaximumVersion {
		return ErrRecord
	}
	if _, e := rentalaccess.CleanupMessage(g.Scope, rentalaccess.CleanupWrite{Expected: 1, Generation: g.Scope.Generation, WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, ManifestHash: g.Scope.ExecutionManifestHash, Profile: rentalaccess.CleanupProfile}); e != nil {
		return ErrRecord
	}
	count, ce := strconv.ParseInt(g.Count, 10, 64)
	left, le := strconv.ParseInt(g.Left, 10, 64)
	if ce != nil || le != nil || count < 0 || count > 65536 || left < 0 || left > count || strconv.FormatInt(count, 10) != g.Count || strconv.FormatInt(left, 10) != g.Left {
		return ErrRecord
	}
	for _, hash := range []string{g.Last, g.LeftHash, g.RightHash} {
		if !executionlease.Hash(hash) {
			return ErrRecord
		}
	}
	zero := strings.Repeat("0", 64)
	if (count == 0) != (g.Last == zero) || (left == 0) != (g.LeftHash == zero) || (left == count) != (g.RightHash == zero) || left == count && left > 0 && g.LeftHash != g.Last {
		return ErrRecord
	}
	started, se := rentalaccess.ReadyTimestamp(g.Started)
	upper, ue := rentalaccess.ReadyTimestamp(g.Upper)
	hard, he := rentalaccess.ReadyTimestamp(g.Hard)
	begin, be := rentalaccess.ReadyTimestamp(g.Begins)
	end, ee := rentalaccess.ReadyTimestamp(g.Ends)
	if se != nil || ue != nil || he != nil || be != nil || ee != nil || upper.Before(started) || upper.After(hard) || hard.Sub(started) > 365*24*time.Hour || !end.After(begin) || begin.Before(started) || end.After(upper) || left == 0 && !begin.Equal(started) || left == count && !end.Equal(upper) {
		return ErrRecord
	}
	return nil
}

type GapStatement struct {
	Profile    string     `json:"profile_id"`
	ID         string     `json:"verification_id"`
	SourceHash string     `json:"source_sha256"`
	Context    GapContext `json:"context"`
	Record     string     `json:"independent_record_ref"`
	RecordHash string     `json:"independent_record_sha256"`
	Recorded   string     `json:"recorded_at"`
	Segments   []Segment  `json:"segments"`
	Signature  string     `json:"signature"`
}

func (g GapStatement) Message() ([]byte, error) {
	if g.Profile != GapStatementProfile || !ids.Valid(g.ID) || !ids.Valid(g.Record) || !executionlease.Hash(g.SourceHash) || !executionlease.Hash(g.RecordHash) || g.Context.Validate() != nil || len(g.Segments) < 1 || len(g.Segments) > 5 {
		return nil, ErrRecord
	}
	recorded, e := rentalaccess.ReadyTimestamp(g.Recorded)
	end, _ := rentalaccess.ReadyTimestamp(g.Context.Ends)
	if e != nil || recorded.Before(end) || recorded.Sub(end) > 24*time.Hour {
		return nil, ErrRecord
	}
	fields := []string{g.Profile, g.ID, g.SourceHash, g.Context.Digest(), g.Record, g.RecordHash, g.Recorded, strconv.Itoa(len(g.Segments))}
	previous := g.Context.Begins
	for i, segment := range g.Segments {
		begin, be := rentalaccess.ReadyTimestamp(segment.Begins)
		stop, se := rentalaccess.ReadyTimestamp(segment.Ends)
		if be != nil || se != nil || segment.Begins != previous || !stop.After(begin) || segment.State != "FAULT" && segment.State != "UNKNOWN" || i > 0 && g.Segments[i-1].State == segment.State {
			return nil, ErrRecord
		}
		previous = segment.Ends
		fields = append(fields, segment.Begins, segment.Ends, segment.State)
	}
	if previous != g.Context.Ends {
		return nil, ErrRecord
	}
	return []byte(strings.Join(fields, "\n") + "\n"), nil
}
func (g GapStatement) Bind(source Source) error {
	if source.Validate() != nil || source.Method != GapMethod {
		return ErrRecord
	}
	if _, e := g.Message(); e != nil {
		return e
	}
	o := g.Context.Scope
	if g.SourceHash != source.Digest() || o.Resource != source.Resource || o.EnvironmentHash != source.EnvironmentHash || source.Authority == o.Buyer || source.Authority == o.Seller || source.Reviewer == o.Buyer || source.Reviewer == o.Seller {
		return ErrRecord
	}
	begin, _ := rentalaccess.ReadyTimestamp(g.Context.Begins)
	end, _ := rentalaccess.ReadyTimestamp(g.Context.Ends)
	recorded, _ := rentalaccess.ReadyTimestamp(g.Recorded)
	from, _ := rentalaccess.ReadyTimestamp(source.ValidFrom)
	until, _ := rentalaccess.ReadyTimestamp(source.ValidUntil)
	if begin.Before(from) || end.After(until) || !recorded.Before(until) {
		return ErrRecord
	}
	return nil
}
func SignGap(key ed25519.PrivateKey, source Source, g GapStatement) (GapStatement, error) {
	g.Profile = GapStatementProfile
	g.SourceHash = source.Digest()
	g.Signature = ""
	if len(key) != ed25519.PrivateKeySize || g.Bind(source) != nil {
		return GapStatement{}, ErrRecord
	}
	derived := ed25519.NewKeyFromSeed(key.Seed())
	defer clear(derived)
	if !bytes.Equal(derived, key) || base64.RawURLEncoding.EncodeToString(derived.Public().(ed25519.PublicKey)) != source.PublicKey {
		return GapStatement{}, ErrRecord
	}
	message, e := g.Message()
	if e != nil {
		return GapStatement{}, e
	}
	g.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, message))
	return g, nil
}
func (g GapStatement) Verify(source Source) error {
	if g.Bind(source) != nil {
		return ErrRecord
	}
	key, e := Public(source.PublicKey)
	signature, se := base64.RawURLEncoding.Strict().DecodeString(g.Signature)
	message, me := g.Message()
	if e != nil || se != nil || me != nil || len(signature) != 64 || base64.RawURLEncoding.EncodeToString(signature) != g.Signature || !ed25519.Verify(key, message, signature) {
		return ErrRecord
	}
	return nil
}

type GapRecord struct {
	Profile     string               `json:"profile_id"`
	ID          string               `json:"independent_record_ref"`
	Authority   string               `json:"authority_id"`
	ContextHash string               `json:"gap_context_sha256"`
	Recorded    string               `json:"recorded_at"`
	Segments    []MeasurementSegment `json:"segments"`
}

func (r GapRecord) Bind(source Source, g GapStatement) error {
	if g.Bind(source) != nil || r.Profile != GapRecordProfile || r.ID != g.Record || r.Authority != source.Authority || r.ContextHash != g.Context.Digest() || r.Recorded != g.Recorded || len(r.Segments) != len(g.Segments) {
		return ErrRecord
	}
	seen := map[string]bool{}
	for i, segment := range r.Segments {
		if segment.Segment != g.Segments[i] || !ids.Valid(segment.OwnerRecord) || !ids.Valid(segment.EndpointRecord) || !executionlease.Hash(segment.OwnerHash) || !executionlease.Hash(segment.EndpointHash) {
			return ErrRecord
		}
		for _, ref := range []string{segment.OwnerRecord, segment.EndpointRecord} {
			if seen[ref] {
				return ErrRecord
			}
			seen[ref] = true
		}
		if segment.Owner != "ORIGINAL_OWNER_VERIFIED" && segment.Owner != "OWNER_MISMATCH" && segment.Owner != "UNRESOLVED" || segment.Endpoint != "BOUNDED_ENDPOINT_AVAILABLE" && segment.Endpoint != "ENDPOINT_UNAVAILABLE" && segment.Endpoint != "UNRESOLVED" {
			return ErrRecord
		}
		expected := "UNKNOWN"
		if segment.Owner == "OWNER_MISMATCH" || segment.Endpoint == "ENDPOINT_UNAVAILABLE" {
			expected = "FAULT"
		}
		// A gap has no original candidate. Even two positive external observations
		// cannot convert it to AVAILABLE or charge the buyer for missing samples.
		if segment.State != expected || segment.Owner == "ORIGINAL_OWNER_VERIFIED" && segment.Endpoint == "BOUNDED_ENDPOINT_AVAILABLE" {
			return ErrRecord
		}
	}
	raw, e := json.Marshal(r)
	if e != nil || len(raw) > MaximumBytes || av.Digest(raw) != g.RecordHash {
		return ErrRecord
	}
	return nil
}

type GapBundle struct {
	Statement GapStatement `json:"statement"`
	Record    GapRecord    `json:"independent_record"`
}

func (b GapBundle) Verify(source Source) error {
	if b.Statement.Verify(source) != nil || b.Record.Bind(source, b.Statement) != nil {
		return ErrRecord
	}
	return nil
}
func DecodeGapBundle(raw []byte) (GapBundle, error) {
	var b GapBundle
	if strictjson.Decode(raw, &b, MaximumBundleBytes) != nil {
		return b, ErrRecord
	}
	if _, e := b.Statement.Message(); e != nil {
		return b, e
	}
	signature, e := base64.RawURLEncoding.Strict().DecodeString(b.Statement.Signature)
	if e != nil || len(signature) != 64 || base64.RawURLEncoding.EncodeToString(signature) != b.Statement.Signature {
		return b, ErrRecord
	}
	return b, nil
}

type GapView struct {
	Profile        string    `json:"profile_id"`
	ID             string    `json:"verification_id"`
	Session        string    `json:"session_id"`
	Revision       int64     `json:"gap_revision"`
	Version        int64     `json:"version"`
	State          string    `json:"state"`
	BundleHash     string    `json:"bundle_sha256"`
	Bundle         GapBundle `json:"bundle"`
	Source         Source    `json:"source"`
	SourceCurrent  bool      `json:"source_current"`
	ContextCurrent bool      `json:"original_gap_current"`
	SubmittedBy    string    `json:"submitted_by"`
	ReviewedBy     string    `json:"reviewed_by,omitempty"`
	Updated        time.Time `json:"updated_at"`
	BuyerAccepted  bool      `json:"buyer_accepted"`
	BudgetReleased bool      `json:"budget_released"`
	Replayed       bool      `json:"-"`
}

func (v GapView) Validate() error {
	raw, e := json.Marshal(v.Bundle)
	at, te := rentalaccess.ReadyTimestamp(v.Bundle.Statement.Recorded)
	if e != nil || te != nil || v.Profile != GapViewProfile || v.Revision < 1 || v.Revision > 4 || v.ID != v.Bundle.Statement.ID || v.Session != v.Bundle.Statement.Context.Scope.Session || v.BundleHash != av.Digest(raw) || v.Bundle.Verify(v.Source) != nil || v.SubmittedBy != v.Source.Authority || v.Updated.Before(at) || v.BuyerAccepted || v.BudgetReleased {
		return ErrRecord
	}
	if _, e := rentalaccess.ReadyTimestamp(v.Updated.Format(time.RFC3339Nano)); e != nil {
		return e
	}
	switch v.State {
	case "PENDING":
		if v.Version != 1 || v.ReviewedBy != "" {
			return ErrRecord
		}
	case "APPROVED", "REJECTED":
		if v.Version != 2 || v.ReviewedBy != v.Source.Reviewer {
			return ErrRecord
		}
	case "REVOKED":
		if v.Version != 3 || v.ReviewedBy != v.Source.Reviewer {
			return ErrRecord
		}
	default:
		return ErrRecord
	}
	return nil
}
func DecodeGapView(raw []byte) (GapView, error) {
	var v GapView
	if strictjson.Decode(raw, &v, MaximumViewBytes) != nil || v.Validate() != nil {
		return v, ErrRecord
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || string(fields["buyer_accepted"]) != "false" || string(fields["budget_released"]) != "false" || (string(fields["source_current"]) != "true" && string(fields["source_current"]) != "false") || (string(fields["original_gap_current"]) != "true" && string(fields["original_gap_current"]) != "false") {
		return GapView{}, ErrRecord
	}
	return v, nil
}
