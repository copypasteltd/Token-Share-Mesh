package disputes

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"image/png"
	"io"
	"p11.local/compute/shared/canonicaljson"
	"time"
)

type copyRecord struct {
	Copy
	Dispute, Order, Key, Mime, Hash string
	Body                            []byte
	Revoked                         bool
}

func copyAAD(g copyRecord) []byte {
	raw, _ := canonicaljson.Encode(struct {
		Domain, ID, Dispute, Order, Owner, Reviewer, Key, Kind, Label, Expiry string
		Assignment                                                            int64
	}{"P11_DISPUTE_SELECTED_COPY_1", g.ID, g.Dispute, g.Order, g.Owner, g.Reviewer, g.Key, g.Kind, g.Label, g.Expires.UTC().Format(time.RFC3339Nano), g.Assignment}, 4096)
	return raw
}
func (s *Service) copyAEAD(g copyRecord) (cipher.AEAD, error) {
	s.keyMu.RLock()
	defer s.keyMu.RUnlock()
	root := s.keys[g.Key]
	if len(root) != 32 {
		return nil, unavailable()
	}
	mac := hmac.New(sha256.New, root)
	_, _ = mac.Write([]byte("P11/DISPUTE/COPY_KEY/1\x00"))
	_, _ = mac.Write(copyAAD(g))
	key := mac.Sum(nil)
	defer clear(key)
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, unavailable()
	}
	return cipher.NewGCM(block)
}
func (s *Service) sealCopy(g copyRecord, plain []byte) ([]byte, string, error) {
	a, e := s.copyAEAD(g)
	if e != nil {
		return nil, "", e
	}
	nonce := make([]byte, a.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		return nil, "", unavailable()
	}
	out := a.Seal(nonce, nonce, plain, copyAAD(g))
	return out, canonicaljson.Digest("P11/DISPUTE/COPY_CIPHERTEXT/1\x00", out), nil
}
func (s *Service) openCopy(g copyRecord) ([]byte, error) {
	if canonicaljson.Digest("P11/DISPUTE/COPY_CIPHERTEXT/1\x00", g.Body) != g.Hash {
		return nil, unavailable()
	}
	a, e := s.copyAEAD(g)
	if e != nil || len(g.Body) < 28 {
		return nil, unavailable()
	}
	plain, e := a.Open(nil, g.Body[:a.NonceSize()], g.Body[a.NonceSize():], copyAAD(g))
	if e != nil {
		return nil, unavailable()
	}
	if len(plain) > MaximumCopyBytes {
		clear(plain)
		return nil, unavailable()
	}
	return plain, nil
}

type limitedCopyBuffer struct {
	bytes.Buffer
	maximum int
}

func (b *limitedCopyBuffer) Write(p []byte) (int, error) {
	if len(p) > b.maximum-b.Len() {
		return 0, io.ErrShortBuffer
	}
	return b.Buffer.Write(p)
}
func normalizeCopy(in CopyInput) ([]byte, string, error) {
	if in.Validate() != nil {
		return nil, "", invalid()
	}
	if in.Kind == "TEXT_FIELD" {
		return []byte(in.Text), "text/plain; charset=utf-8", nil
	}
	raw, e := base64.StdEncoding.Strict().DecodeString(in.PNG)
	if e != nil || len(raw) > MaximumCopyBytes || base64.StdEncoding.EncodeToString(raw) != in.PNG {
		clear(raw)
		return nil, "", invalid()
	}
	defer clear(raw)
	info, e := png.DecodeConfig(bytes.NewReader(raw))
	if e != nil || info.Width < 1 || info.Height < 1 || int64(info.Width)*int64(info.Height) > 1048576 {
		return nil, "", invalid()
	}
	reader := bytes.NewReader(raw)
	pixels, e := png.Decode(reader)
	if e != nil || reader.Len() != 0 {
		return nil, "", invalid()
	}
	// A new pixel-only PNG omits source ancillary/EXIF chunks. The selected copy
	// is an explicitly disclosed normalized screenshot, not a channel fact.
	out := &limitedCopyBuffer{maximum: MaximumCopyBytes}
	if png.Encode(out, pixels) != nil {
		clear(out.Bytes())
		return nil, "", invalid()
	}
	return out.Bytes(), "image/png", nil
}
