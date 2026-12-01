package cipherstream

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"time"
)

func (w *Writer) Manifest(expires time.Time, now time.Time) (Manifest, error) {
	if w == nil || w.closed || !w.state.ended || w.manifested {
		return Manifest{}, ErrClosed
	}
	m := Manifest{Profile: "P11_CIPHER_MANIFEST_1", ContextHash: contextHash(w.context), HeaderHash: hex.EncodeToString(w.headerHash[:]), CipherBytes: decimalBytes(w.wireBytes), CipherHash: hex.EncodeToString(w.wire.Sum(nil)), Signer: w.context.SenderKey, Expires: expires.UTC().Format(time.RFC3339Nano), SignatureProfile: SignatureProfile}
	msg, e := signedBytes("MANIFEST_SIGNATURE", m.Unsigned(), 8192)
	if e != nil {
		return Manifest{}, e
	}
	m.Signature = base64.RawURLEncoding.EncodeToString(ed25519.Sign(w.signer, msg))
	if m.Verify(w.context, m.HeaderHash, m.CipherHash, w.wireBytes, w.signer.Public().(ed25519.PublicKey), now) != nil {
		return Manifest{}, ErrEnvelope
	}
	w.manifested = true
	w.Close()
	return m, nil
}
