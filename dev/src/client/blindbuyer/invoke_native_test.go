//go:build p11_sodium && cgo && (windows || linux)

package blindbuyer

// SOURCE_ONLY: real native crypto/custody/protocol composition against a
// synthetic public platform transport. No model, GPU, funds or real account.
import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	cryptogateway "p11.local/compute/client/crypto-gateway"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/client/protocol/cipherstream"
	relay "p11.local/compute/gateway/core"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/cipherwire"
	"p11.local/compute/shared/strictjson"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

type testCipherFiles struct{ root string }

func (f testCipherFiles) Create(name string) (ciphercustody.File, error) {
	return os.OpenFile(filepath.Join(f.root, name), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
}
func (f testCipherFiles) Open(name string) (ciphercustody.File, error) {
	return os.OpenFile(filepath.Join(f.root, name), os.O_RDONLY, 0600)
}
func (f testCipherFiles) OpenForResume(name string) (ciphercustody.File, error) {
	return os.OpenFile(filepath.Join(f.root, name), os.O_RDWR, 0600)
}
func (f testCipherFiles) Remove(name string) error { return os.Remove(filepath.Join(f.root, name)) }
func (f testCipherFiles) Names() ([]string, error) {
	entries, e := os.ReadDir(f.root)
	if e != nil {
		return nil, e
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

type fixtureOutput struct{ bytes.Buffer }

func (s *fixtureOutput) Write(ctx context.Context, b []byte) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	_, e := s.Buffer.Write(b)
	return e
}

type fixturePlatform struct {
	t                       *testing.T
	buyer, seller           *endpoint.Vault
	input                   blindwire.Object
	inputBytes, outputBytes []byte
	admission               testsupport.BlindAdmissionFixture
	view                    blinddelivery.View
	unknownOnce, badModel   bool
	stream                  bool
	issueUnknownOnce        bool
	prepares, issues, posts int
	postBodies              [][]byte
	postKeys                []string
}

func fixtureBuyer(t *testing.T) (*Store, *memoryJournal, string, *fixturePlatform) {
	return fixtureBuyerProfile(t, relay.ChatText)
}
func fixtureBuyerProfile(t *testing.T, protocol relay.Profile) (*Store, *memoryJournal, string, *fixturePlatform) {
	t.Helper()
	now := time.Now().UTC().Add(-time.Second)
	f := testsupport.BlindText(t, string(protocol), now)
	b, e := endpoint.OpenOwned(&memoryJournal{}, bytes.Repeat([]byte{1}, 32), strings.Repeat("b", 64), true)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(b.Close)
	seller, e := endpoint.OpenOwned(&memoryJournal{}, bytes.Repeat([]byte{2}, 32), strings.Repeat("c", 64), true)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(seller.Close)
	bb, e := b.CreateLocal("buyer_original", "buyer_endpoint", "BUYER", now, now.Add(time.Hour))
	if e != nil {
		t.Fatal(e)
	}
	sb, e := seller.CreateLocal("seller_original", "seller_endpoint", "SELLER", now, now.Add(time.Hour))
	if e != nil {
		t.Fatal(e)
	}
	if b.PinInitial(sb, endpoint.Verification{Source: "OUT_OF_BAND", Fingerprint: sb.Identity.Fingerprint, Reference: "test_independent_pin"}, now) != nil || seller.PinInitial(bb, endpoint.Verification{Source: "OUT_OF_BAND", Fingerprint: bb.Identity.Fingerprint, Reference: "test_independent_pin"}, now) != nil {
		t.Fatal("independent original pins")
	}
	o := f.Input
	o.Buyer = bb
	o.Seller = sb
	o.State = "AUTHORIZED"
	o.Manifest = nil
	o.ManifestHash = ""
	o.NextChunk = "0"
	o.TotalChunks = "0"
	o.Context.SenderKey = bb.Identity.ID
	o.Context.ReceiverKey = sb.Content.ID
	o.Context.ReceiverFingerprint = sb.Content.Fingerprint
	o.Context.BuyerResultKey = bb.Content.ID
	o.Context.BuyerResultFingerprint = bb.Content.Fingerprint
	approval := f.Admission.Approval
	approval.BuyerBundle = bb.Hash()
	approval.SellerBundle = sb.Hash()
	token := "p11b." + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{17}, 32))
	cfg := Config{Profile: Profile, ControlBase: "http://127.0.0.1:4188", IssuerPin: base64.RawURLEncoding.EncodeToString(f.Admission.Signer.Public().(ed25519.PublicKey)), Routes: []Route{{ID: "route_original", CredentialHash: cipherwire.Hash([]byte(token)), Approval: approval}}}
	policy := ciphercustody.Policy{Profile: ciphercustody.Profile, Bytes: "268435456", Objects: 8}
	custody, e := ciphercustody.OpenOwned(&memoryJournal{}, testCipherFiles{t.TempDir()}, bytes.Repeat([]byte{3}, 32), strings.Repeat("d", 64), &policy)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(custody.Close)
	j := &memoryJournal{}
	owner, e := OpenOwned(j, bytes.Repeat([]byte{19}, 32), strings.Repeat("f", 64), &cfg, b, custody)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(owner.Close)
	return owner, j, token, &fixturePlatform{t: t, buyer: b, seller: seller, input: o, unknownOnce: true}
}
func (r *fixturePlatform) reply(value any) (Reply, error) {
	raw, e := canonicaljson.Encode(value, 65536)
	return Reply{Status: 200, Body: raw}, e
}
func (r *fixturePlatform) issue() {
	r.t.Helper()
	r.admission = testsupport.BlindAdmission(r.t, r.input, time.Now().UTC())
	x := r.input.Context
	x.Direction = "SELLER_TO_BUYER"
	x.Purpose = "OUTPUT"
	x.Object = "output_original"
	x.Stream = "stream_output"
	x.Delivery = "delivery_original"
	x.DeliveryRevision = "1"
	x.Sender = r.input.Seller.Endpoint
	x.SenderKey = r.input.Seller.Identity.ID
	x.Receiver = r.input.Buyer.Endpoint
	x.ReceiverKey = r.input.Buyer.Content.ID
	x.ReceiverFingerprint = r.input.Buyer.Content.Fingerprint
	x.Deadline = time.Now().UTC().Add(time.Minute).Format(time.RFC3339Nano)
	o := blindwire.Object{Profile: blindwire.Profile, Call: r.input.Call, State: "READY", Context: x, Limits: blindwire.Bounds(cipherwire.DefaultLimits("OUTPUT")), PublicModel: r.input.PublicModel, Buyer: r.input.Buyer, Seller: r.input.Seller, IndependentTrustRequired: true}
	send := cryptogateway.Binding{Context: x, Limits: cipherwire.DefaultLimits("OUTPUT"), PublicModel: o.PublicModel, Local: endpoint.Scope{Owner: o.Seller.Owner, Endpoint: o.Seller.Endpoint, Role: "SELLER", BundleHash: o.Seller.Hash(), Purpose: "SIGN_STREAM"}, Peer: endpoint.PeerScope{Owner: o.Buyer.Owner, Endpoint: o.Buyer.Endpoint, Role: "BUYER", BundleHash: o.Buyer.Hash()}}
	model := o.PublicModel
	if r.badModel {
		model = "other_model"
	}
	body, _ := json.Marshal(map[string]any{"id": "chatcmpl_" + o.Call, "object": "chat.completion", "created": time.Now().Unix(), "model": model, "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": "private fixed fixture"}, "finish_reason": "stop", "logprobs": nil}}, "usage": map[string]int{"prompt_tokens": 3, "completion_tokens": 2, "total_tokens": 5}})
	contentType := "application/json"
	if r.stream {
		clear(body)
		body = segmentProtocolFixture(r.t, r.admission)
		contentType = "text/event-stream"
	}
	var raw bytes.Buffer
	m, e := cryptogateway.SealObject(context.Background(), r.seller, send, cipherstream.PrivateHeaders{Profile: "P11_PRIVATE_HEADERS_1", Status: 200, ContentType: contentType}, bytes.NewReader(body), &raw, "SUCCESS", time.Now().UTC().Add(45*time.Second), time.Now().UTC())
	clear(body)
	if e != nil {
		r.t.Fatal(e)
	}
	r.outputBytes = raw.Bytes()
	o.Manifest = &m
	o.ManifestHash = m.Hash()
	n := strconv.Itoa(blindwire.Chunks(int64(raw.Len())))
	o.NextChunk = n
	o.TotalChunks = n
	r.view = blinddelivery.View{Profile: blinddelivery.Profile, ID: x.Delivery, Call: o.Call, Lease: r.admission.Lease.ID, State: "READY", Output: o, Asset: "asset_original", Envelope: "envelope_original"}
}
func (r *fixturePlatform) Do(ctx context.Context, method, path, key string, body []byte) (Reply, error) {
	if ctx.Err() != nil {
		return Reply{}, ctx.Err()
	}
	base := "/v1/p11/blind-calls/" + r.input.Call
	switch {
	case path == base+"/execution/evidence":
		if r.issues == 0 {
			return Reply{Status: 404, Body: []byte(`{}`)}, nil
		}
		manifest, _ := r.admission.Manifest.Bytes()
		deny := false
		return r.reply(blindexecution.Evidence{Profile: blindexecution.EvidenceProfile, Call: r.input.Call, LeaseID: r.admission.Lease.ID, State: "ACKED", Action: "HISTORICAL_METADATA_ONLY", ExecutionPermitted: &deny, OriginalLease: canonical(r.admission.Lease), Manifest: manifest, Issuer: "issuer_original"})
	case path == "/v1/p11/orders/order_original/blind-calls":
		r.prepares++
		return r.reply(blindwire.Call{Profile: blindwire.CallProfile, ID: r.input.Call, State: "INPUT_PENDING", Input: r.input, Reservation: "reservation_original", ReservedFen: "1"})
	case path == base+"/objects/"+r.input.Context.Object+"/begin":
		var in blindwire.Begin
		if strictjson.Decode(body, &in, 65536) != nil {
			return Reply{}, ErrScope
		}
		r.input.Manifest = &in.Manifest
		r.input.ManifestHash = in.Manifest.Hash()
		return r.reply(r.input)
	case method == "POST" && strings.Contains(path, "/chunks/"):
		var in blindwire.Chunk
		if strictjson.Decode(body, &in, 65536) != nil {
			return Reply{}, ErrScope
		}
		raw, index, e := in.Bytes()
		if e != nil || index != len(r.inputBytes)/blindwire.ChunkBytes {
			return Reply{}, ErrScope
		}
		r.inputBytes = append(r.inputBytes, raw...)
		r.input.NextChunk = strconv.Itoa(index + 1)
		return r.reply(r.input)
	case strings.HasSuffix(path, "/seal"):
		r.input.State = "READY"
		r.input.TotalChunks = strconv.Itoa(blindwire.Chunks(int64(len(r.inputBytes))))
		r.input.NextChunk = r.input.TotalChunks
		return r.reply(r.input)
	case path == base+"/execution":
		r.issues++
		r.issue()
		if r.issueUnknownOnce {
			r.issueUnknownOnce = false
			return Reply{}, ErrPending
		}
		raw, _ := r.admission.Manifest.Bytes()
		return r.reply(blindexecution.Delivery{Profile: blindexecution.Profile, Call: r.input.Call, State: "ISSUED", Action: "EXECUTION_REQUIRES_PRIVATE_INPUT_AND_LOCAL_POLICY", Lease: &r.admission.Lease, Manifest: raw, Issuer: "issuer_original"})
	case path == base+"/delivery/receipt":
		var receipt blinddelivery.Receipt
		if canonicaljson.DecodeExact(body, &receipt, blinddelivery.MaximumReceipt) != nil || receipt.Verify(r.view.Output, time.Now().UTC()) != nil {
			return Reply{}, ErrScope
		}
		r.posts++
		r.postBodies = append(r.postBodies, bytes.Clone(body))
		r.postKeys = append(r.postKeys, key)
		r.view.Receipt = &receipt
		r.view.State = receipt.Outcome
		if r.unknownOnce {
			r.unknownOnce = false
			return Reply{}, ErrPending
		}
		return r.reply(r.view)
	case path == base+"/delivery":
		return r.reply(r.view)
	case method == "GET" && strings.Contains(path, "/chunks/"):
		parts := strings.Split(path, "/")
		index, e := strconv.Atoi(parts[len(parts)-1])
		if e != nil {
			return Reply{}, ErrScope
		}
		n := blindwire.ChunkSize(int64(len(r.outputBytes)), index)
		if n == 0 {
			return Reply{}, ErrScope
		}
		raw := r.outputBytes[index*blindwire.ChunkBytes : index*blindwire.ChunkBytes+n]
		return r.reply(blindwire.Chunk{Index: strconv.Itoa(index), Digest: cipherwire.Hash(raw), Ciphertext: base64.RawURLEncoding.EncodeToString(raw)})
	}
	return Reply{}, ErrScope
}
func TestBuyerNativeOriginalInvokeRecoversUnknownReceiptWithoutReexecution(t *testing.T) {
	s, _, token, remote := fixtureBuyer(t)
	var sink fixtureOutput
	e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &sink)
	if e == nil || sink.Len() != 0 || remote.posts != 1 {
		t.Fatal("unknown receipt did not preserve withheld response", e)
	}
	status, e := s.Snapshot()
	if e != nil || len(status.Commands) != 1 || status.Commands[0].Phase != "RECEIPT_PENDING" {
		t.Fatal("original signed receipt not persisted", e)
	}
	if e = s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &sink); e != nil || !strings.Contains(sink.String(), "private fixed fixture") {
		t.Fatal("original cached response recovery failed", e)
	}
	if remote.prepares != 1 || remote.issues != 1 || remote.posts != 2 || !bytes.Equal(remote.postBodies[0], remote.postBodies[1]) || remote.postKeys[0] != remote.postKeys[1] {
		t.Fatal("retry changed original bytes or invoked again")
	}
	if bytes.Contains(remote.inputBytes, []byte("private-marker")) {
		t.Fatal("original request sent as plaintext")
	}
}
func TestBuyerNativeReopenedJournalResumesExactReceiptWithNoPrivateConsumer(t *testing.T) {
	s, j, token, remote := fixtureBuyer(t)
	var sink fixtureOutput
	_ = s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &sink)
	status, e := s.Snapshot()
	if e != nil || len(status.Commands) != 1 {
		t.Fatal(e)
	}
	s.Close()
	owner, e := OpenOwned(j, bytes.Repeat([]byte{19}, 32), strings.Repeat("f", 64), nil, s.keys, s.cipher)
	if e != nil {
		t.Fatal(e)
	}
	defer owner.Close()
	if e = owner.ResumeReceipt(context.Background(), status.Commands[0].ID, remote); e != nil {
		t.Fatal(e)
	}
	if remote.issues != 1 || remote.posts != 2 || !bytes.Equal(remote.postBodies[0], remote.postBodies[1]) {
		t.Fatal("reopen regenerated original receipt or execution")
	}
}
func TestBuyerNativeAuthenticatedWrongProtocolCannotProduceReadReceipt(t *testing.T) {
	s, _, token, remote := fixtureBuyer(t)
	remote.badModel = true
	var sink fixtureOutput
	e := s.Invoke(context.Background(), token, relay.ChatText, "original-key", requestBody(), remote, &sink)
	if e == nil || sink.Len() != 0 || remote.posts != 0 {
		t.Fatal("wrong private model generated a signed read", e)
	}
	status, _ := s.Snapshot()
	if len(status.Commands) != 1 || status.Commands[0].Phase != "READING" || status.Commands[0].Receipt != "" {
		t.Fatal("interrupted original read was replaced")
	}
}
