// Package segmentedcache stores only a completed, privately validated response
// under the enclosing OS-locked buyer root. It is not a network cipher format,
// public content endpoint, inference grant, business acceptance or meter.
package segmentedcache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/ids"
)

const Profile = "LOCAL_SEGMENTED_1"
const Suite = "AES256GCM_64K_1"
const SegmentBytes = 65536
const MaximumPlainBytes = 64 << 20
const MaximumJournalBytes = 2 << 20
const MaximumObjects = 64
const MaximumHistory = 256
const MaximumUses = 2

var (
	ErrState       = errors.New("original local segmented cache unavailable; retain original files and journal")
	ErrScope       = errors.New("original completed response scope rejected")
	ErrCapacity    = errors.New("local segmented cache capacity unavailable")
	ErrInterrupted = errors.New("original cache write interrupted; explicit original retirement required")
	ErrClosed      = errors.New("local segmented cache owner closed")
)

type Journal interface {
	Read() ([]byte, error)
	Commit([]byte) error
}
type File interface {
	io.Reader
	io.Writer
	io.Seeker
	Stat() (os.FileInfo, error)
	Sync() error
	Close() error
}
type Files interface {
	Create(string) (File, error)
	Open(string) (File, error)
	Remove(string) error
	Names() ([]string, error)
}
type Policy struct {
	Profile string `json:"profile_id"`
	Bytes   string `json:"capacity_bytes"`
	Objects int    `json:"maximum_objects"`
}

func (p Policy) Validate() error {
	n, e := strconv.ParseInt(p.Bytes, 10, 64)
	if p.Profile != Profile || e != nil || strconv.FormatInt(n, 10) != p.Bytes || n < 1<<20 || n > 512<<20 || p.Objects < 1 || p.Objects > MaximumObjects {
		return ErrScope
	}
	return nil
}

// Scope is reconstructed from the current original command, approved endpoint
// identities and the exact already signed READ_COMPLETE receipt. No prompt,
// generated text, content key or unkeyed plaintext hash appears here.
type Scope struct {
	Profile        string `json:"profile_id"`
	Command        string `json:"command_id"`
	Buyer          string `json:"buyer_id"`
	Seller         string `json:"seller_id"`
	Order          string `json:"order_id"`
	Call           string `json:"call_id"`
	Delivery       string `json:"delivery_id"`
	Contract       string `json:"contract_hash"`
	InputMAC       string `json:"original_request_body_mac"`
	OutputManifest string `json:"original_output_manifest_hash"`
	Receipt        string `json:"original_read_receipt_hash"`
	LocalBundle    string `json:"local_bundle_hash"`
	PeerBundle     string `json:"peer_bundle_hash"`
	Protocol       string `json:"protocol_profile_id"`
	Expires        string `json:"expires_at"`
	Maximum        int64  `json:"maximum_plain_bytes"`
}

func (s Scope) Validate(now time.Time) error {
	if s.Profile != Profile || s.Buyer == s.Seller || s.LocalBundle == s.PeerBundle || s.Maximum < 1 || s.Maximum > MaximumPlainBytes {
		return ErrScope
	}
	for _, v := range []string{s.Command, s.Buyer, s.Seller, s.Order, s.Call, s.Delivery, s.Protocol} {
		if !ids.Valid(v) {
			return ErrScope
		}
	}
	for _, v := range []string{s.Contract, s.InputMAC, s.OutputManifest, s.Receipt, s.LocalBundle, s.PeerBundle} {
		if !cipherwire.ValidHash(v) {
			return ErrScope
		}
	}
	end, e := cipherwire.CanonicalTime(s.Expires)
	if e != nil || !now.Before(end) {
		return ErrScope
	}
	return nil
}
func (s Scope) Hash() string {
	raw, _ := json.Marshal(s)
	sum := sha256.Sum256(append([]byte("P11/LOCAL_SEGMENTED/SCOPE/1\x00"), raw...))
	return hex.EncodeToString(sum[:])
}

type Handle struct {
	ID         string `json:"cache_id"`
	ScopeHash  string `json:"scope_hash"`
	Generation int64  `json:"cache_generation"`
}
type Result struct {
	Handle   Handle `json:"handle"`
	Bytes    int64  `json:"plain_bytes"`
	Replayed bool   `json:"replayed"`
}
type PublicEntry struct {
	Handle  Handle `json:"handle"`
	State   string `json:"state"`
	Bytes   int64  `json:"plain_bytes"`
	Expires string `json:"expires_at"`
}
type Snapshot struct {
	Profile  string        `json:"profile_id"`
	Policy   Policy        `json:"policy"`
	Objects  []PublicEntry `json:"objects"`
	Reserved int64         `json:"reserved_cipher_bytes"`
	Retiring *Handle       `json:"retiring_cache,omitempty"`
}
type RetireRequest struct {
	Handle   Handle `json:"original_cache"`
	Decision string `json:"decision"`
}

func (r RetireRequest) Validate() error {
	if !validHandle(r.Handle) || r.Decision != "RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD" {
		return ErrScope
	}
	return nil
}
func validHandle(h Handle) bool {
	return len(h.ID) == 32 && validHex(h.ID, 16) && cipherwire.ValidHash(h.ScopeHash) && h.Generation > 0 && h.Generation < 2147483646
}
func validHex(v string, n int) bool {
	raw, e := hex.DecodeString(v)
	return e == nil && len(raw) == n && hex.EncodeToString(raw) == v
}
func FileNameValid(name string) bool {
	if !strings.HasPrefix(name, "segment-object-") || !strings.HasSuffix(name, ".bin") {
		return false
	}
	return validHex(strings.TrimSuffix(strings.TrimPrefix(name, "segment-object-"), ".bin"), 16)
}
func segments(n int64) int64 {
	if n == 0 {
		return 0
	}
	return (n + SegmentBytes - 1) / SegmentBytes
}
func cipherSize(n int64) int64 { return n + segments(n)*16 }
