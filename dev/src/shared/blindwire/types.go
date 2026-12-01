// Package blindwire defines public-only original ciphertext transport metadata.
// No request body, plaintext digest, content key or execution authority belongs
// in these types. Integer offsets and byte limits cross systems as strings.
package blindwire

import (
	"encoding/base64"
	"errors"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/endpointwire"
	"p11.local/compute/shared/ids"
	"strconv"
)

const Profile = "P11_ORIGINAL_BLIND_TRANSFER_1"
const CallProfile = "P11_BLIND_CALL_1"
const ChunkBytes = 32768
const MaximumChunks = (int(cipherwire.MaximumObjectBytes) + ChunkBytes - 1) / ChunkBytes
const ReorderWindow = 32
const MaximumCalls = 4
const MaximumOwnerBytes int64 = 256 << 20
const MaximumReply = 65536

type Prepare struct {
	ClientCall      string `json:"original_client_call_id"`
	BuyerRecipient  string `json:"buyer_recipient_id"`
	BuyerBundle     string `json:"buyer_bundle_hash"`
	SellerRecipient string `json:"seller_recipient_id"`
	SellerBundle    string `json:"seller_bundle_hash"`
	// A buyer-declared local policy reference is bound, not provider consent.
	// The provider must independently check its own effective policy at execution.
	LocalPolicy string `json:"local_policy_id"`
}

func (p Prepare) Validate() error {
	for _, v := range []string{p.ClientCall, p.BuyerRecipient, p.SellerRecipient, p.LocalPolicy} {
		if !ids.Valid(v) {
			return errors.New("original public call binding required")
		}
	}
	if !cipherwire.ValidHash(p.BuyerBundle) || !cipherwire.ValidHash(p.SellerBundle) || p.BuyerRecipient == p.SellerRecipient {
		return errors.New("distinct original public endpoints required")
	}
	return nil
}

type ObjectRequest struct {
	Purpose  string `json:"purpose"`
	Delivery string `json:"delivery_id,omitempty"`
}
type Limits struct {
	Data    string `json:"data_limit_bytes"`
	Wire    string `json:"wire_limit_bytes"`
	Records string `json:"record_limit"`
}

func Bounds(l cipherwire.Limits) Limits {
	return Limits{strconv.FormatInt(l.DataBytes, 10), strconv.FormatInt(l.WireBytes, 10), strconv.FormatUint(l.Records, 10)}
}
func (l Limits) Parse(purpose string) (cipherwire.Limits, error) {
	d, e := cipherwire.Counter(l.Data, true, 63)
	w, we := cipherwire.Counter(l.Wire, false, 63)
	r, re := cipherwire.Counter(l.Records, false, 64)
	out := cipherwire.Limits{DataBytes: int64(d), WireBytes: int64(w), Records: r}
	if e != nil || we != nil || re != nil || out.Validate(purpose) != nil {
		return cipherwire.Limits{}, cipherwire.ErrLimit
	}
	return out, nil
}

type Object struct {
	Profile                  string               `json:"profile_id"`
	Call                     string               `json:"call_id"`
	State                    string               `json:"state"`
	Context                  cipherwire.Context   `json:"original_context"`
	Limits                   Limits               `json:"limits"`
	PublicModel              string               `json:"original_public_model"`
	Buyer                    endpointwire.Bundle  `json:"original_buyer_bundle"`
	Seller                   endpointwire.Bundle  `json:"original_seller_bundle"`
	Manifest                 *cipherwire.Manifest `json:"original_manifest,omitempty"`
	ManifestHash             string               `json:"original_manifest_hash,omitempty"`
	NextChunk                string               `json:"next_missing_chunk"`
	TotalChunks              string               `json:"total_chunks"`
	IndependentTrustRequired bool                 `json:"independent_trust_required"`
	Replayed                 bool                 `json:"replayed"`
}
type Call struct {
	Profile     string `json:"profile_id"`
	ID          string `json:"call_id"`
	State       string `json:"state"`
	Input       Object `json:"input"`
	Reservation string `json:"reservation_id"`
	ReservedFen string `json:"reserved_fen"`
	Replayed    bool   `json:"replayed"`
}
type Begin struct {
	Manifest cipherwire.Manifest `json:"original_manifest"`
}
type Chunk struct {
	Index      string `json:"chunk_index"`
	Digest     string `json:"cipher_sha256"`
	Ciphertext string `json:"ciphertext"`
}

func (c Chunk) Bytes() ([]byte, int, error) {
	n, e := cipherwire.Counter(c.Index, true, 31)
	if e != nil || n >= uint64(MaximumChunks) || len(c.Ciphertext) == 0 || len(c.Ciphertext) > base64.RawURLEncoding.EncodedLen(ChunkBytes) || !cipherwire.ValidHash(c.Digest) {
		return nil, 0, cipherwire.ErrLimit
	}
	raw, e := base64.RawURLEncoding.Strict().DecodeString(c.Ciphertext)
	if e != nil || len(raw) == 0 || len(raw) > ChunkBytes || base64.RawURLEncoding.EncodeToString(raw) != c.Ciphertext || cipherwire.Hash(raw) != c.Digest {
		return nil, 0, cipherwire.ErrEnvelope
	}
	return raw, int(n), nil
}
func Chunks(n int64) int {
	if n < 1 || n > cipherwire.MaximumObjectBytes {
		return 0
	}
	return int((n + ChunkBytes - 1) / ChunkBytes)
}
func ChunkSize(n int64, index int) int {
	count := Chunks(n)
	if index < 0 || index >= count {
		return 0
	}
	if index == count-1 {
		return int(n - int64(index)*ChunkBytes)
	}
	return ChunkBytes
}

type Seal struct {
	ManifestHash string `json:"original_manifest_hash"`
}
type Revocation struct {
	Reason string `json:"reason"`
}
