package node

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBlindInputReaderFetchesOnlyOriginalIndexedCipherBytes(t *testing.T) {
	f := testsupport.BlindText(t, "P11_CHAT_TEXT_NATIVE_1", time.Now().UTC())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefix := "/v1/p11/blind-calls/" + f.Input.Call + "/objects/" + f.Input.Context.Object + "/chunks/"
		if r.Method != "GET" || !strings.HasPrefix(r.URL.Path, prefix) || r.URL.RawQuery != "" {
			t.Error("cipher request changed original scope")
			http.Error(w, "invalid", 400)
			return
		}
		index, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, prefix))
		if err != nil {
			http.Error(w, "invalid", 400)
			return
		}
		start := index * blindwire.ChunkBytes
		end := min(start+blindwire.ChunkBytes, len(f.Cipher))
		part := f.Cipher[start:end]
		raw, _ := canonicaljson.Encode(blindwire.Chunk{Index: strconv.Itoa(index), Digest: cipherwire.Hash(part), Ciphertext: base64.RawURLEncoding.EncodeToString(part)}, 65536)
		_, _ = w.Write(raw)
	}))
	defer server.Close()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{63}, 32))
	client, err := devicecontrol.NewClient(server.URL, f.Input.Seller.Endpoint, key)
	clear(key)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	r, err := newBlindChunkReader(context.Background(), client, f.Input)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(raw, f.Cipher) {
		t.Fatal("original ciphertext changed", err)
	}
}
func TestBlindInputReaderRejectsSubstitutedCipherChunk(t *testing.T) {
	f := testsupport.BlindText(t, "P11_CHAT_TEXT_NATIVE_1", time.Now().UTC())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := canonicaljson.Encode(blindwire.Chunk{Index: "0", Digest: strings.Repeat("f", 64), Ciphertext: base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{1}, blindwire.ChunkBytes))}, 65536)
		_, _ = w.Write(raw)
	}))
	defer server.Close()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{64}, 32))
	client, err := devicecontrol.NewClient(server.URL, f.Input.Seller.Endpoint, key)
	clear(key)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	r, err := newBlindChunkReader(context.Background(), client, f.Input)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err = io.ReadAll(r); err == nil {
		t.Fatal("substituted cipher reached private decoder")
	}
}
