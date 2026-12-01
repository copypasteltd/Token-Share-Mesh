//go:build p11_sodium && cgo && (windows || linux)

package cryptogateway

// SOURCE_ONLY: actual native crypto + concrete protocol consumer definitions;
// not a model, GPU, account-channel or full SDK composition acceptance.
import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/cipherstream"
	"p11.local/compute/client/protocol/textconsume"
	relay "p11.local/compute/gateway/core"
	"p11.local/compute/shared/blindwire"
	"strconv"
	"testing"
	"time"
)

func concreteBuyerCipher(t *testing.T, bad bool) (transferFixture, Binding, blindwire.Object, []byte, *textconsume.Consumer) {
	t.Helper()
	f, b, o, _ := privateOutput(t)
	content := map[string]any{"id": "chatcmpl_" + o.Call, "object": "chat.completion", "created": f.now.Unix(), "model": o.PublicModel, "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": "private native fixture"}, "finish_reason": "stop", "logprobs": nil}}, "usage": map[string]int{"prompt_tokens": 3, "completion_tokens": 2, "total_tokens": 5}}
	if bad {
		content["model"] = "other_model"
	}
	body, _ := json.Marshal(content)
	send := b
	send.Local = endpoint.Scope{Owner: o.Seller.Owner, Endpoint: o.Seller.Endpoint, Role: "SELLER", BundleHash: o.Seller.Hash(), Purpose: "SIGN_STREAM"}
	send.Peer = endpoint.PeerScope{Owner: o.Buyer.Owner, Endpoint: o.Buyer.Endpoint, Role: "BUYER", BundleHash: o.Buyer.Hash()}
	var raw bytes.Buffer
	m, e := SealObject(context.Background(), f.seller, send, cipherstream.PrivateHeaders{Profile: "P11_PRIVATE_HEADERS_1", Status: 200, ContentType: "application/json"}, bytes.NewReader(body), &raw, "SUCCESS", f.now.Add(45*time.Second), f.now)
	clear(body)
	if e != nil {
		t.Fatal(e)
	}
	o.Manifest = &m
	o.ManifestHash = m.Hash()
	n := strconv.Itoa(blindwire.Chunks(int64(raw.Len())))
	o.TotalChunks = n
	o.NextChunk = n
	c, e := textconsume.New(textconsume.Spec{Protocol: relay.ChatText, Model: o.PublicModel, Call: o.Call, InputLimit: 64, OutputLimit: 8}, nil)
	if e != nil {
		t.Fatal(e)
	}
	return f, b, o, raw.Bytes(), c
}
func TestBuyerConcreteNativeConsumerSignsOnlyCompleteOriginalPrivateProtocol(t *testing.T) {
	f, b, o, raw, c := concreteBuyerCipher(t, false)
	defer c.Abort()
	r, e := ConsumeBlindOutput(context.Background(), f.buyer, b, o, "receipt_concrete", io.NopCloser(bytes.NewReader(raw)), c, f.now)
	if e != nil || r.Outcome != "READ_COMPLETE" || r.Verify(o, time.Now().UTC()) != nil {
		t.Fatal("concrete protocol consumer did not authorize original read", e)
	}
}
func TestBuyerConcreteNativeConsumerRejectsAuthenticatedDifferentModel(t *testing.T) {
	f, b, o, raw, c := concreteBuyerCipher(t, true)
	defer c.Abort()
	r, e := ConsumeBlindOutput(context.Background(), f.buyer, b, o, "receipt_concrete", io.NopCloser(bytes.NewReader(raw)), c, f.now)
	if e == nil || r.Signature != "" {
		t.Fatal("AEAD alone signed a different private model")
	}
}
func TestBuyerConcreteNativeConsumerCannotSignMissingFinalCipherByte(t *testing.T) {
	f, b, o, raw, c := concreteBuyerCipher(t, false)
	defer c.Abort()
	r, e := ConsumeBlindOutput(context.Background(), f.buyer, b, o, "receipt_concrete", io.NopCloser(bytes.NewReader(raw[:len(raw)-1])), c, f.now)
	if e == nil || r.Signature != "" {
		t.Fatal("incomplete original cipher signed success")
	}
}
