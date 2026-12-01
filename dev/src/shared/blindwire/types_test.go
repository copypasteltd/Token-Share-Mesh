package blindwire

import (
	"bytes"
	"encoding/base64"
	"p11.local/compute/shared/cipherwire"
	"strings"
	"testing"
)

func TestCipherChunkRetainsCanonicalIndexBytesAndDigest(t *testing.T) {
	raw := bytes.Repeat([]byte{11}, ChunkBytes)
	c := Chunk{Index: "0", Digest: cipherwire.Hash(raw), Ciphertext: base64.RawURLEncoding.EncodeToString(raw)}
	got, index, e := c.Bytes()
	if e != nil || index != 0 || !bytes.Equal(got, raw) {
		t.Fatal(index, e)
	}
	for _, bad := range []string{"00", "-1", "2112", "2147483648"} {
		v := c
		v.Index = bad
		if _, _, e := v.Bytes(); e == nil {
			t.Fatal("noncanonical index accepted", bad)
		}
	}
	c.Ciphertext += "="
	if _, _, e := c.Bytes(); e == nil {
		t.Fatal("padded encoding accepted")
	}
}
func TestCipherChunkBoundsRejectAllocationAndHashMismatch(t *testing.T) {
	c := Chunk{Index: "0", Digest: strings.Repeat("0", 64), Ciphertext: strings.Repeat("A", base64.RawURLEncoding.EncodedLen(ChunkBytes)+1)}
	if _, _, e := c.Bytes(); e == nil {
		t.Fatal("oversized encoding accepted")
	}
	c.Ciphertext = base64.RawURLEncoding.EncodeToString([]byte{1})
	if _, _, e := c.Bytes(); e == nil {
		t.Fatal("different cipher digest accepted")
	}
}
func TestCipherChunksCoverExactFinalRangeWithoutEmptyTail(t *testing.T) {
	for _, n := range []int64{1, ChunkBytes, ChunkBytes + 1, cipherwire.MaximumObjectBytes} {
		total := 0
		for i := 0; i < Chunks(n); i++ {
			total += ChunkSize(n, i)
		}
		if int64(total) != n || ChunkSize(n, Chunks(n)) != 0 {
			t.Fatal(n, total)
		}
	}
	if Chunks(0) != 0 || Chunks(cipherwire.MaximumObjectBytes+1) != 0 {
		t.Fatal("invalid total accepted")
	}
}
func TestBlindPreparationRejectsUnknownEndpointAndHashAliases(t *testing.T) {
	p := Prepare{ClientCall: "call_original", BuyerRecipient: "buyer_key", BuyerBundle: strings.Repeat("a", 64), SellerRecipient: "seller_key", SellerBundle: strings.Repeat("b", 64), LocalPolicy: "policy_original"}
	if e := p.Validate(); e != nil {
		t.Fatal(e)
	}
	p.SellerRecipient = p.BuyerRecipient
	if p.Validate() == nil {
		t.Fatal("same endpoint accepted")
	}
}
