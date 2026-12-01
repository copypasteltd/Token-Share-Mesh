//go:build p11_sodium && cgo && (windows || linux)

package cryptogateway

// SOURCE_ONLY. Fixed native crypto, in-memory metadata journal and confined
// files. No model/GPU/payment/qualification is proved or invoked by the source.
import (
	"bytes"
	"context"
	"errors"
	"io"
	"p11.local/compute/client/crypto-gateway/ciphercustody"
	"p11.local/compute/client/crypto-gateway/endpoint"
	"p11.local/compute/client/protocol/cipherstream"
	"testing"
	"time"
)

func streamOutputBinding(t *testing.T) (transferFixture, Binding, Binding) {
	t.Helper()
	f := newTransfer(t)
	bp, _ := f.buyer.Public()
	sp, _ := f.seller.Public()
	b, s := bp[0].Bundle, sp[0].Bundle
	c := f.send.Context
	c.Purpose = "OUTPUT"
	c.Direction = "SELLER_TO_BUYER"
	c.Object = "dynamic_output"
	c.Stream = "dynamic_stream"
	c.Delivery = "delivery_original"
	c.DeliveryRevision = "1"
	c.Sender = s.Endpoint
	c.SenderKey = s.Identity.ID
	c.Receiver = b.Endpoint
	c.ReceiverKey = b.Content.ID
	c.ReceiverFingerprint = b.Content.Fingerprint
	send := Binding{Context: c, Limits: cipherstream.DefaultLimits("OUTPUT"), PublicModel: f.send.PublicModel, Local: endpoint.Scope{Owner: s.Owner, Endpoint: s.Endpoint, Role: "SELLER", BundleHash: s.Hash(), Purpose: "SIGN_STREAM"}, Peer: endpoint.PeerScope{Owner: b.Owner, Endpoint: b.Endpoint, Role: "BUYER", BundleHash: b.Hash()}}
	receive := send
	receive.Local = endpoint.Scope{Owner: b.Owner, Endpoint: b.Endpoint, Role: "BUYER", BundleHash: b.Hash(), Purpose: "OPEN_CONTENT"}
	receive.Peer = endpoint.PeerScope{Owner: s.Owner, Endpoint: s.Endpoint, Role: "SELLER", BundleHash: s.Hash()}
	return f, send, receive
}
func TestNativeDynamicCipherProducerRunsOnceAndReadyRecoveryKeepsOriginalBytes(t *testing.T) {
	f, b, _ := streamOutputBinding(t)
	store := transferCustody(t)
	calls := 0
	expires := f.now.Add(time.Minute)
	open := func(context.Context) (cipherstream.PrivateHeaders, func(context.Context, io.Writer) error, error) {
		calls++
		return cipherstream.PrivateHeaders{Profile: "P11_PRIVATE_HEADERS_1", Status: 200, ContentType: "application/json"}, func(_ context.Context, w io.Writer) error {
			_, err := w.Write([]byte(`{"private":"original response"}`))
			return err
		}, nil
	}
	first, err := SealStoredDynamicStream(context.Background(), f.seller, store, b, expires, f.now, open)
	if err != nil {
		t.Fatal(err)
	}
	same, err := SealStoredDynamicStream(context.Background(), f.seller, store, b, expires, time.Now().UTC(), open)
	if err != nil || calls != 1 || !same.Replayed || first.Handle != same.Handle || first.Manifest != same.Manifest {
		t.Fatal("original producer recreated", calls, err)
	}
	d, err := DescribeStored(f.seller, b, expires, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := store.RecoverReady(context.Background(), d, time.Now().UTC())
	if err != nil || recovered.Handle != first.Handle || recovered.Manifest != first.Manifest {
		t.Fatal("metadata-only recovery changed original cipher", err)
	}
	var a, c bytes.Buffer
	if _, err = CopyStoredRange(context.Background(), f.seller, store, b, d, first.Handle, 0, int64(streamCipherSize(first.Bytes)), &a, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err = CopyStoredRange(context.Background(), f.seller, store, b, d, recovered.Handle, 0, int64(streamCipherSize(recovered.Bytes)), &c, time.Now().UTC()); err != nil || !bytes.Equal(a.Bytes(), c.Bytes()) {
		t.Fatal("recovery regenerated cipher bytes", err)
	}
}
func streamCipherSize(raw string) uint64 { n, _ := cipherstream.Counter(raw, false, 63); return n }
func TestNativeDynamicCipherInterruptedProducerCannotBeInvokedAgain(t *testing.T) {
	f, b, _ := streamOutputBinding(t)
	store := transferCustody(t)
	calls := 0
	expires := f.now.Add(time.Minute)
	open := func(context.Context) (cipherstream.PrivateHeaders, func(context.Context, io.Writer) error, error) {
		calls++
		return cipherstream.PrivateHeaders{Profile: "P11_PRIVATE_HEADERS_1", Status: 200, ContentType: "application/json"}, func(context.Context, io.Writer) error { return errors.New("private producer interrupted") }, nil
	}
	if _, err := SealStoredDynamicStream(context.Background(), f.seller, store, b, expires, f.now, open); err == nil {
		t.Fatal("interrupted producer sealed a success tail")
	}
	if _, err := SealStoredDynamicStream(context.Background(), f.seller, store, b, expires, time.Now().UTC(), open); !errors.Is(err, ciphercustody.ErrInterrupted) || calls != 1 {
		t.Fatal("interrupted original stream recreated", calls, err)
	}
}
func TestNativeDynamicCipherRevocationCancelsAndJoinsPrivatePipeProducer(t *testing.T) {
	f, b, _ := streamOutputBinding(t)
	store := transferCustody(t)
	joined := make(chan struct{})
	open := func(context.Context) (cipherstream.PrivateHeaders, func(context.Context, io.Writer) error, error) {
		return cipherstream.PrivateHeaders{Profile: "P11_PRIVATE_HEADERS_1", Status: 200, ContentType: "application/json"}, func(active context.Context, w io.Writer) error {
			defer close(joined)
			if _, err := w.Write([]byte(`{"private":`)); err != nil {
				return err
			}
			if err := f.seller.RevokeLocal(b.Local.BundleHash); err != nil {
				return err
			}
			<-active.Done()
			return active.Err()
		}, nil
	}
	if _, err := SealStoredDynamicStream(context.Background(), f.seller, store, b, f.now.Add(time.Minute), f.now, open); err == nil {
		t.Fatal("revoked original key sealed output")
	}
	select {
	case <-joined:
	default:
		t.Fatal("private producer outlived its original pipe owner")
	}
}
