//go:build p11_sodium && cgo && (windows || linux)

package cryptogateway

// SOURCE_ONLY; the fixed native crypto ABI has not been loaded or executed.
import (
	"bytes"
	"context"
	"errors"
	"io"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/cipherstream"
	"p11.local/compute/shared/blinddelivery"
	"p11.local/compute/shared/blindwire"
	"strconv"
	"testing"
	"time"
)

type privateConsumer struct {
	records, ends, aborted int
	finished               bool
	fail                   bool
	onData                 func()
}

func (c *privateConsumer) Record(_ context.Context, r cipherstream.Record) error {
	c.records++
	if r.Type == cipherstream.DataRecord && c.onData != nil {
		c.onData()
	}
	if r.Type == cipherstream.EndRecord {
		c.ends++
	}
	return nil
}
func (c *privateConsumer) Finish(context.Context) error {
	if c.fail {
		return errors.New("private protocol incomplete")
	}
	c.finished = true
	return nil
}
func (c *privateConsumer) Abort() { c.aborted++ }

func privateOutput(t *testing.T) (transferFixture, Binding, blindwire.Object, []byte) {
	t.Helper()
	f := newTransfer(t)
	bp, _ := f.buyer.Public()
	sp, _ := f.seller.Public()
	b, s := bp[0].Bundle, sp[0].Bundle
	c := f.send.Context
	c.Purpose = "OUTPUT"
	c.Direction = "SELLER_TO_BUYER"
	c.Sender = s.Endpoint
	c.SenderKey = s.Identity.ID
	c.Receiver = b.Endpoint
	c.ReceiverKey = b.Content.ID
	c.ReceiverFingerprint = b.Content.Fingerprint
	c.Object = "output_original"
	c.Stream = "output_stream"
	c.Delivery = "delivery_original"
	c.DeliveryRevision = "1"
	c.HardDeadline = f.now.Add(-time.Minute).Format(time.RFC3339Nano)
	l := cipherstream.DefaultLimits("OUTPUT")
	send := Binding{Context: c, Limits: l, PublicModel: f.send.PublicModel, Local: endpoint.Scope{Owner: s.Owner, Endpoint: s.Endpoint, Role: "SELLER", BundleHash: s.Hash(), Purpose: "SIGN_STREAM"}, Peer: endpoint.PeerScope{Owner: b.Owner, Endpoint: b.Endpoint, Role: "BUYER", BundleHash: b.Hash()}}
	receive := Binding{Context: c, Limits: l, PublicModel: f.send.PublicModel, Local: endpoint.Scope{Owner: b.Owner, Endpoint: b.Endpoint, Role: "BUYER", BundleHash: b.Hash(), Purpose: "OPEN_CONTENT"}, Peer: endpoint.PeerScope{Owner: s.Owner, Endpoint: s.Endpoint, Role: "SELLER", BundleHash: s.Hash()}}
	var raw bytes.Buffer
	m, err := SealObject(context.Background(), f.seller, send, cipherstream.PrivateHeaders{Profile: "P11_PRIVATE_HEADERS_1", Status: 200, ContentType: "application/json"}, bytes.NewReader([]byte(`{"id":"private_response","choices":[]}`)), &raw, "SUCCESS", f.now.Add(time.Minute), f.now)
	if err != nil {
		t.Fatal(err)
	}
	n := strconv.Itoa(blindwire.Chunks(int64(raw.Len())))
	o := blindwire.Object{Profile: blindwire.Profile, Call: c.Job, State: "READY", Context: c, Limits: blindwire.Bounds(l), PublicModel: send.PublicModel, Buyer: b, Seller: s, Manifest: &m, ManifestHash: m.Hash(), NextChunk: n, TotalChunks: n, IndependentTrustRequired: true}
	return f, receive, o, raw.Bytes()
}
func TestBlindPrivateOutputSignsOnlyAfterFinalAndSuccessfulConsumer(t *testing.T) {
	f, b, o, raw := privateOutput(t)
	c := &privateConsumer{}
	r, err := ConsumeBlindOutput(context.Background(), f.buyer, b, o, "receipt_original", io.NopCloser(bytes.NewReader(raw)), c, f.now)
	if err != nil || r.Verify(o, time.Now().UTC()) != nil || r.Outcome != "READ_COMPLETE" || !c.finished || c.ends != 1 || c.aborted != 0 {
		t.Fatal("complete private-read claim unavailable", r, err)
	}
}
func TestBlindPrivateOutputCannotSignAuthenticatedPrefixWithoutCompleteTail(t *testing.T) {
	f, b, o, raw := privateOutput(t)
	c := &privateConsumer{}
	r, err := ConsumeBlindOutput(context.Background(), f.buyer, b, o, "receipt_original", io.NopCloser(bytes.NewReader(raw[:len(raw)-1])), c, f.now)
	if err == nil || r.Signature != "" || c.finished || c.aborted != 1 || c.ends != 0 {
		t.Fatal("incomplete tail signed private success", r, err)
	}
}
func TestBlindPrivateOutputProtocolFailureNeverBecomesReadComplete(t *testing.T) {
	f, b, o, raw := privateOutput(t)
	c := &privateConsumer{fail: true}
	r, err := ConsumeBlindOutput(context.Background(), f.buyer, b, o, "receipt_original", io.NopCloser(bytes.NewReader(raw)), c, f.now)
	if err == nil || r.Signature != "" || c.aborted != 1 {
		t.Fatal("protocol failure signed", r, err)
	}
}
func TestBlindPrivateOutputRevocationCutsOriginalReceiptKeyLifetime(t *testing.T) {
	f, b, o, raw := privateOutput(t)
	c := &privateConsumer{onData: func() {
		if err := f.buyer.RevokeLocal(b.Local.BundleHash); err != nil {
			t.Fatal(err)
		}
	}}
	r, err := ConsumeBlindOutput(context.Background(), f.buyer, b, o, "receipt_original", io.NopCloser(bytes.NewReader(raw)), c, f.now)
	if err == nil || r.Signature != "" || c.aborted != 1 {
		t.Fatal("revoked original key signed", r, err)
	}
}
func TestBlindPrivateOutputCannotUseReturnedCompanionAsIndependentLocalTrust(t *testing.T) {
	f, b, o, raw := privateOutput(t)
	b.Context.Delivery = "other_delivery"
	c := &privateConsumer{}
	r, err := ConsumeBlindOutput(context.Background(), f.buyer, b, o, "receipt_original", io.NopCloser(bytes.NewReader(raw)), c, f.now)
	if err == nil || r != (blinddelivery.Receipt{}) || c.records != 0 || c.aborted != 1 {
		t.Fatal("untrusted output context consumed", r, err)
	}
}
func TestBlindPrivateOutputExplicitRejectionNeverClaimsPrivateRead(t *testing.T) {
	f, b, o, _ := privateOutput(t)
	r, err := RejectBlindOutput(context.Background(), f.buyer, b, o, "receipt_rejected", f.now)
	if err != nil || r.Outcome != "REJECTED" || r.Verify(o, time.Now().UTC()) != nil {
		t.Fatal("explicit original rejection unavailable", r, err)
	}
}
