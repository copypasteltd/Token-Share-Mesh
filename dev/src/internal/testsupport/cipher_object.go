package testsupport

// Synthetic opaque frames ONLY. Ed25519/JCS signatures are real; the sealed
// blob and record payloads are deliberately NOT decryptable native crypto.
// Never import this fixture in production or treat it as private END evidence.
import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"strconv"
	"testing"
)

func OpaqueCipherObject(t testing.TB, x cipherwire.Expected, key ed25519.PrivateKey, large bool) ([]byte, cipherwire.Manifest) {
	t.Helper()
	c := x.Context
	c.StreamHeader = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, cipherwire.HeaderBytes))
	sealed := bytes.Repeat([]byte{17}, 49)
	h := cipherwire.Header{Context: c, Sealed: base64.RawURLEncoding.EncodeToString(sealed), SealedHash: cipherwire.Hash(sealed), SignatureProfile: cipherwire.SignatureProfile}
	msg, e := cipherwire.SigningBytes("HEADER_SIGNATURE", h.Unsigned(), cipherwire.MaximumHeaderBytes)
	if e != nil {
		t.Fatal(e)
	}
	h.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, msg))
	header, e := canonicaljson.Encode(h, cipherwire.MaximumHeaderBytes)
	if e != nil {
		t.Fatal(e)
	}
	wire := binary.BigEndian.AppendUint32(nil, uint32(len(header)))
	wire = append(wire, header...)
	for i := 0; i < 2; i++ {
		size := cipherwire.MinimumRecordBody
		if large && i == 0 {
			size = cipherwire.MaximumRecordBody
		}
		body := make([]byte, size)
		binary.BigEndian.PutUint64(body[:8], uint64(i))
		wire = binary.BigEndian.AppendUint32(wire, uint32(size))
		wire = append(wire, body...)
	}
	unsigned, e := canonicaljson.Encode(h.Unsigned(), cipherwire.MaximumHeaderBytes)
	if e != nil {
		t.Fatal(e)
	}
	m := cipherwire.Manifest{Profile: "P11_CIPHER_MANIFEST_1", ContextHash: cipherwire.ContextHash(c), HeaderHash: canonicaljson.Digest("P11/E2E/BINARY_STREAM_1/HEADER_HASH\x00", unsigned), CipherBytes: strconv.Itoa(len(wire)), CipherHash: cipherwire.Hash(wire), Signer: c.SenderKey, Expires: c.Deadline, SignatureProfile: cipherwire.SignatureProfile}
	msg, e = cipherwire.SigningBytes("MANIFEST_SIGNATURE", m.Unsigned(), 8192)
	if e != nil {
		t.Fatal(e)
	}
	m.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, msg))
	return wire, m
}
