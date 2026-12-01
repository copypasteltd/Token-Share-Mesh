//go:build p11_sodium && cgo && (windows || linux)

package cryptogateway

// SOURCE_ONLY. Actual fixed libsodium composition; not compiled or run.
import (
	"bytes"
	"context"
	"fmt"
	"io"
	"p11.local/compute/client/protocol/blindexecution"
	"p11.local/compute/internal/testsupport"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/cipherwire"
	"strconv"
	"testing"
	"time"
)

func blindPrivateFixture(t *testing.T) (transferFixture, blindexecution.Accepted, []byte) {
	t.Helper()
	f := newTransfer(t)
	l := cipherwire.Limits{DataBytes: 2 << 20, WireBytes: 3 << 20, Records: 4096}
	f.send.Limits = l
	f.receive.Limits = l
	raw, m, e := f.seal(t, f.body)
	if e != nil {
		t.Fatal(e)
	}
	bp, e := f.buyer.Public()
	if e != nil {
		t.Fatal(e)
	}
	sp, e := f.seller.Public()
	if e != nil {
		t.Fatal(e)
	}
	count := strconv.Itoa(blindwire.Chunks(int64(len(raw))))
	o := blindwire.Object{Profile: blindwire.Profile, Call: f.send.Context.Job, State: "READY", Context: f.send.Context, Limits: blindwire.Bounds(l), PublicModel: f.send.PublicModel, Buyer: bp[0].Bundle, Seller: sp[0].Bundle, Manifest: &m, ManifestHash: m.Hash(), NextChunk: count, TotalChunks: count, IndependentTrustRequired: true}
	fixture := testsupport.BlindAdmission(t, o, f.now)
	return f, fixture.Accept(t, f.now), raw
}
func TestBlindPrivateInputExposesOnlyCompleteAuthenticatedOnceBoundBody(t *testing.T) {
	f, a, raw := blindPrivateFixture(t)
	p, e := OpenBlindInput(context.Background(), f.seller, a, f.receive, io.NopCloser(bytes.NewReader(raw)), f.now)
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = p.Close(ctx)
	}()
	calls := 0
	e = p.Use(context.Background(), a, func(active context.Context, body []byte) error {
		calls++
		if active.Err() != nil || !bytes.Equal(body, f.body) {
			t.Fatal("original private body differs")
		}
		return nil
	})
	if e != nil || calls != 1 {
		t.Fatal(calls, e)
	}
	if e = p.Use(context.Background(), a, func(context.Context, []byte) error { t.Fatal("private input consumed twice"); return nil }); e == nil {
		t.Fatal("duplicate private capability accepted")
	}
	if text := fmt.Sprintf("%#v", p); text != "[private E2E input]" {
		t.Fatal("private input diagnostic representation", text)
	}
}
func TestBlindPrivateInputRejectsMissingFinalBeforePublishingCapability(t *testing.T) {
	f, a, raw := blindPrivateFixture(t)
	if p, e := OpenBlindInput(context.Background(), f.seller, a, f.receive, io.NopCloser(bytes.NewReader(raw[:len(raw)-1])), f.now); e == nil || p != nil {
		t.Fatal("incomplete authenticated tail became executable")
	}
}
func TestBlindPrivateInputKeyRevocationCutsUnusedBodyAndOwnedLifetime(t *testing.T) {
	f, a, raw := blindPrivateFixture(t)
	p, e := OpenBlindInput(context.Background(), f.seller, a, f.receive, io.NopCloser(bytes.NewReader(raw)), f.now)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.seller.RevokeLocal(f.receive.Local.BundleHash); e != nil {
		t.Fatal(e)
	}
	if e = p.Use(context.Background(), a, func(context.Context, []byte) error { t.Fatal("revoked key reached native consumer"); return nil }); e == nil {
		t.Fatal("revoked original key retained input")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e = p.Close(ctx); e != nil {
		t.Fatal("original key lifetime did not join", e)
	}
}
