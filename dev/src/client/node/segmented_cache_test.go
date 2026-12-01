package node

// SOURCE_ONLY / NOT_EXECUTED. Native temporary files/AES/root-lock ownership
// with the existing synthetic master loader. No engine, funds or sodium run.
import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"p11.local/compute/client/segmentedcache"
)

func segmentPolicy() segmentedcache.Policy {
	return segmentedcache.Policy{Profile: segmentedcache.Profile, Bytes: "8388608", Objects: 8}
}
func nativeSegmentMetadata(t *testing.T) (*Store, *segmentedcache.Store) {
	t.Helper()
	s, cfg := nativeBuyerMetadata(t)
	if _, e := s.InitBlindBuyer(cfg); e != nil {
		t.Fatal(e)
	}
	s = reopen(t, s)
	cache, e := s.InitBuyerSegments(segmentPolicy())
	if e != nil {
		t.Fatal(e)
	}
	return s, cache
}
func nativeSegmentScope() segmentedcache.Scope {
	return segmentedcache.Scope{Profile: segmentedcache.Profile, Command: "command_original", Buyer: "buyer_original", Seller: "seller_original", Order: "order_original", Call: "call_original", Delivery: "delivery_original", Contract: strings.Repeat("1", 64), InputMAC: strings.Repeat("2", 64), OutputManifest: strings.Repeat("3", 64), Receipt: strings.Repeat("4", 64), LocalBundle: strings.Repeat("5", 64), PeerBundle: strings.Repeat("6", 64), Protocol: "P11_CHAT_TEXT_NATIVE_1", Expires: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano), Maximum: 65536}
}
func TestNodeSegmentCacheRequiresOriginalBuyerAndValidPolicyBeforeNewAnchor(t *testing.T) {
	s, _ := nativeBuyerMetadata(t)
	if _, e := s.InitBuyerSegments(segmentPolicy()); e == nil || s.s.SegmentID != "" {
		t.Fatal("cache created without original buyer anchor")
	}
	bad := segmentPolicy()
	bad.Bytes = "01"
	if _, e := s.InitBuyerSegments(bad); e == nil || s.s.SegmentID != "" {
		t.Fatal("invalid capacity mutated original root")
	}
}
func TestNodeSegmentCacheInitAuthenticatesOriginalBuyerJournalBeforeAddingRoot(t *testing.T) {
	s, cfg := nativeBuyerMetadata(t)
	if _, e := s.InitBlindBuyer(cfg); e != nil {
		t.Fatal(e)
	}
	s = reopen(t, s)
	if e := s.root.Remove(blindBuyerFile); e != nil {
		t.Fatal(e)
	}
	if _, e := s.InitBuyerSegments(segmentPolicy()); e == nil || s.s.SegmentID != "" {
		t.Fatal("missing original buyer journal minted cache root")
	}
	if _, e := s.root.Lstat(segmentedCacheFile); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("rejected original buyer mutated cache journal")
	}
}
func TestNodeSegmentCacheIsExplicitOptInAndSharesOriginalRootAfterReopen(t *testing.T) {
	s, cfg := nativeBuyerMetadata(t)
	if _, e := s.InitBlindBuyer(cfg); e != nil {
		t.Fatal(e)
	}
	if s.s.SegmentID != "" || s.buyerSegments != nil {
		t.Fatal("cache silently enabled")
	}
	if _, e := s.InitBuyerSegments(segmentPolicy()); e == nil {
		t.Fatal("cache attached by replacing a live buyer owner")
	}
	s = reopen(t, s)
	cache, e := s.InitBuyerSegments(segmentPolicy())
	if e != nil {
		t.Fatal(e)
	}
	anchor, binding := s.s.SegmentID, s.segmentBinding()
	if anchor == s.s.BuyerID || anchor == s.s.CipherID || anchor == s.s.CryptoID {
		t.Fatal("cache root identity reused")
	}
	if second, e := openWith(context.Background(), s.path, testLoader); !errors.Is(e, ErrLocked) {
		if second != nil {
			second.Close()
		}
		t.Fatal("cache opened separate writer/root")
	}
	raw, e := (segmentJournal{s}).Read()
	if e != nil || bytes.Contains(raw, []byte(segmentedcache.Profile)) {
		t.Fatal("cache journal not AEAD encrypted")
	}
	cache.Close()
	if wrong, e := segmentedcache.OpenOwned(segmentJournal{s}, segmentFiles{s}, s.master, binding, nil); e == nil {
		wrong.Close()
		t.Fatal("cache reused raw master key")
	}
	s = reopen(t, s)
	same, e := s.OpenBuyerSegments()
	if e != nil || s.s.SegmentID != anchor || s.segmentBinding() != binding {
		t.Fatal("cache root binding changed", e)
	}
	snapshot, e := same.Snapshot()
	if e != nil || snapshot.Policy != segmentPolicy() {
		t.Fatal("original cache policy lost", e)
	}
	if _, e := s.OpenBlindBuyer(); e != nil || s.buyerSegments != same {
		t.Fatal("buyer did not share original cache owner", e)
	}
}
func TestNodeSegmentMissingAnchoredJournalBlocksBuyerAndCannotMintAnotherRoot(t *testing.T) {
	s, _ := nativeSegmentMetadata(t)
	anchor, path := s.s.SegmentID, s.path
	s.Close()
	if e := os.Remove(filepath.Join(path, segmentedCacheFile)); e != nil {
		t.Fatal(e)
	}
	s = reopen(t, s)
	if _, e := s.OpenBuyerSegments(); e == nil {
		t.Fatal("missing cache journal regenerated")
	}
	if _, e := s.OpenBlindBuyer(); e == nil {
		t.Fatal("buyer silently downgraded without committed cache")
	}
	if _, e := s.InitBuyerSegments(segmentPolicy()); e == nil || s.s.SegmentID != anchor {
		t.Fatal("missing cache replaced original identity")
	}
}
func TestNodeSegmentUnknownStagingAndOrphanAreRetainedWithoutAdoption(t *testing.T) {
	for _, kind := range []string{"staging", "orphan"} {
		t.Run(kind, func(t *testing.T) {
			s, _ := nativeSegmentMetadata(t)
			name := "segment-next-" + strings.Repeat("a", 32)
			if kind == "orphan" {
				name = "segment-object-" + strings.Repeat("a", 32) + ".bin"
			}
			if e := s.writeNew(name, bytes.Repeat([]byte{7}, 28)); e != nil {
				t.Fatal(e)
			}
			s = reopen(t, s)
			if _, e := s.OpenBuyerSegments(); e == nil {
				t.Fatal("unknown original file adopted")
			}
			if _, e := s.root.Lstat(name); e != nil {
				t.Fatal("unknown file silently erased")
			}
		})
	}
}
func TestNodeSegmentREADYFileSurvivesOriginalOwnerAndCorruptionDoesNotRebuild(t *testing.T) {
	s, cache := nativeSegmentMetadata(t)
	scope := nativeSegmentScope()
	plain := []byte("private original cache response")
	r, e := cache.Produce(context.Background(), scope, time.Now().UTC(), func(_ context.Context, w io.Writer) error { _, e := w.Write(plain); return e })
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(s.path, "segment-object-"+r.Handle.ID+".bin")
	raw, e := os.ReadFile(path)
	if e != nil || bytes.Contains(raw, plain) {
		t.Fatal("plaintext on native disk")
	}
	s = reopen(t, s)
	cache, e = s.OpenBuyerSegments()
	if e != nil {
		t.Fatal(e)
	}
	var restored bytes.Buffer
	if e = cache.WithReader(context.Background(), scope, r.Handle, time.Now().UTC(), func(ctx context.Context, reader *segmentedcache.Reader) error {
		return reader.CopyRange(ctx, 0, reader.Size(), func(_ context.Context, b []byte) error { _, e := restored.Write(b); return e })
	}); e != nil || !bytes.Equal(restored.Bytes(), plain) {
		t.Fatal("native cache restore changed original response", e)
	}
	cache.Close()
	s = reopen(t, s)
	raw[0] ^= 1
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	cache, e = s.OpenBuyerSegments()
	if e != nil {
		t.Fatal("size-valid cache should authenticate at requested segment", e)
	}
	if e = cache.WithReader(context.Background(), scope, r.Handle, time.Now().UTC(), func(_ context.Context, reader *segmentedcache.Reader) error {
		var b [1]byte
		_, e := reader.ReadAt(b[:], 0)
		return e
	}); e == nil {
		t.Fatal("tampered native segment returned success")
	}
	snapshot, _ := cache.Snapshot()
	if len(snapshot.Objects) != 1 || snapshot.Objects[0].Handle != r.Handle {
		t.Fatal("corruption minted new original identity")
	}
}
func TestNodeCloseCancelsAndJoinsSegmentOwnerBeforeMasterAndOSRootRelease(t *testing.T) {
	s, cache := nativeSegmentMetadata(t)
	scope := nativeSegmentScope()
	key := s.master
	entered, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	releaseAll := sync.OnceFunc(func() { close(release) })
	defer releaseAll()
	produced := make(chan error, 1)
	go func() {
		_, e := cache.Produce(context.Background(), scope, time.Now().UTC(), func(ctx context.Context, _ io.Writer) error {
			close(entered)
			<-ctx.Done()
			close(canceled)
			<-release
			return ctx.Err()
		})
		produced <- e
	}()
	<-entered
	closed := make(chan struct{})
	go func() { s.Close(); close(closed) }()
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("parent did not cancel cache owner")
	}
	if bytes.Equal(key, make([]byte, len(key))) {
		t.Fatal("master erased before actual cache join")
	}
	if another, e := openWith(context.Background(), s.path, testLoader); !errors.Is(e, ErrLocked) {
		if another != nil {
			another.Close()
		}
		t.Fatal("root lock released before cache joined")
	}
	releaseAll()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("parent did not join actual cache callback")
	}
	if e := <-produced; e == nil {
		t.Fatal("canceled cache producer succeeded")
	}
	if !bytes.Equal(key, make([]byte, len(key))) {
		t.Fatal("master not erased after join")
	}
}
func TestNodeSegmentFilesRejectTraversalAndNonOriginalFileNames(t *testing.T) {
	s, _ := nativeSegmentMetadata(t)
	files := segmentFiles{s}
	for _, name := range []string{"../state.enc", "state.enc", "segment-object-xyz.bin", "segment-object-" + strings.Repeat("A", 32) + ".bin"} {
		if f, e := files.Create(name); e == nil {
			f.Close()
			t.Fatal("non-original filename created")
		}
		if _, e := files.Open(name); e == nil {
			t.Fatal("non-original filename opened")
		}
		if e := files.Remove(name); e == nil {
			t.Fatal("non-original filename removed")
		}
	}
}
