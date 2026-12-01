package segmentedcache

// SOURCE_ONLY / NOT_EXECUTED. Actual AES-GCM and native temporary files with
// constructed crash/IO boundaries. These definitions are not run evidence.
import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type testJournal struct {
	mu           sync.Mutex
	raw          []byte
	commits      int
	failAt       int
	unknownAfter bool
}

func (j *testJournal) Read() ([]byte, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.raw) == 0 {
		return nil, os.ErrNotExist
	}
	return bytes.Clone(j.raw), nil
}
func (j *testJournal) Commit(raw []byte) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.commits++
	fail := j.failAt == j.commits
	if !fail || j.unknownAfter {
		j.raw = bytes.Clone(raw)
	}
	if fail {
		return errors.New("constructed unknown commit")
	}
	return nil
}

type testFiles struct {
	root string
	wrap func(string, *os.File, bool) File
}

func (f testFiles) Create(name string) (File, error) {
	v, e := os.OpenFile(filepath.Join(f.root, name), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return nil, e
	}
	if f.wrap != nil {
		return f.wrap(name, v, true), nil
	}
	return v, nil
}
func (f testFiles) Open(name string) (File, error) {
	v, e := os.Open(filepath.Join(f.root, name))
	if e != nil {
		return nil, e
	}
	if f.wrap != nil {
		return f.wrap(name, v, false), nil
	}
	return v, nil
}
func (f testFiles) Remove(name string) error { return os.Remove(filepath.Join(f.root, name)) }
func (f testFiles) Names() ([]string, error) {
	entries, e := os.ReadDir(f.root)
	if e != nil {
		return nil, e
	}
	out := []string{}
	for _, v := range entries {
		out = append(out, v.Name())
	}
	sort.Strings(out)
	return out, nil
}
func testScope() Scope {
	return Scope{Profile: Profile, Command: "buyer_command", Buyer: "buyer_original", Seller: "seller_original", Order: "order_original", Call: "call_original", Delivery: "delivery_original", Contract: strings.Repeat("a", 64), InputMAC: strings.Repeat("b", 64), OutputManifest: strings.Repeat("c", 64), Receipt: strings.Repeat("d", 64), LocalBundle: strings.Repeat("e", 64), PeerBundle: strings.Repeat("f", 64), Protocol: "P11_CHAT_TEXT_NATIVE_1", Expires: time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano), Maximum: 3*SegmentBytes + 17}
}
func testPlain() []byte {
	raw := make([]byte, 3*SegmentBytes+17)
	for i := range raw {
		raw[i] = byte((i/SegmentBytes)*59 + i%251)
	}
	return raw
}
func testCache(t *testing.T) (*Store, *testJournal, testFiles, Scope) {
	t.Helper()
	j := &testJournal{}
	files := testFiles{root: t.TempDir()}
	policy := Policy{Profile: Profile, Bytes: "2097152", Objects: 4}
	s, e := OpenOwned(j, files, bytes.Repeat([]byte{7}, 32), strings.Repeat("8", 64), &policy)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	return s, j, files, testScope()
}
func produceTest(t *testing.T, s *Store, scope Scope, raw []byte) Result {
	t.Helper()
	r, e := s.Produce(context.Background(), scope, time.Now().UTC(), func(ctx context.Context, w io.Writer) error { _, e := w.Write(raw); return e })
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func readTest(t *testing.T, s *Store, scope Scope, r Result, offset int64, n int) []byte {
	t.Helper()
	out := make([]byte, n)
	e := s.WithReader(context.Background(), scope, r.Handle, time.Now().UTC(), func(_ context.Context, reader *Reader) error {
		read, e := reader.ReadAt(out, offset)
		if read != len(out) {
			return io.ErrUnexpectedEOF
		}
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	return out
}

func TestSegmentRandomAccessAuthenticatesBoundariesAndNeverPersistsPlaintext(t *testing.T) {
	s, j, files, scope := testCache(t)
	raw := testPlain()
	r := produceTest(t, s, scope, raw)
	for _, at := range []int64{2*SegmentBytes - 9, 0, SegmentBytes - 3, 3 * SegmentBytes, 17} {
		n := min(31, len(raw)-int(at))
		if !bytes.Equal(readTest(t, s, scope, r, at, n), raw[at:int(at)+n]) {
			t.Fatal("range changed original response")
		}
	}
	names, _ := files.Names()
	if len(names) != 1 {
		t.Fatal("unexpected files")
	}
	disk, e := os.ReadFile(filepath.Join(files.root, names[0]))
	if e != nil || int64(len(disk)) != cipherSize(int64(len(raw))) || bytes.Contains(disk, raw[:128]) {
		t.Fatal("plaintext or wrong ciphertext size")
	}
	meta, _ := j.Read()
	if bytes.Contains(meta, []byte(scope.InputMAC)) || bytes.Contains(meta, []byte(scope.Command)) {
		t.Fatal("scope metadata was not encrypted")
	}
}
func TestSegmentLRUHasOnlyTwoGlobalSlotsAndErasesEvictedAndReleasedBuffers(t *testing.T) {
	s, _, _, scope := testCache(t)
	raw := testPlain()
	r := produceTest(t, s, scope, raw)
	var first []byte
	e := s.WithReader(context.Background(), scope, r.Handle, time.Now().UTC(), func(_ context.Context, reader *Reader) error {
		for i := 0; i < 3; i++ {
			var b [1]byte
			if _, e := reader.ReadAt(b[:], int64(i*SegmentBytes)); e != nil {
				return e
			}
			s.cacheMu.Lock()
			count := 0
			for _, slot := range s.lru {
				if slot.plain != nil {
					count++
					if i == 0 {
						first = slot.plain
					}
				}
			}
			s.cacheMu.Unlock()
			if count > 2 {
				t.Fatal("more than two retained plaintext segments")
			}
		}
		if !bytes.Equal(first, make([]byte, len(first))) {
			t.Fatal("evicted plaintext not cleared")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	for _, slot := range s.lru {
		if slot.plain != nil {
			t.Fatal("plaintext retained after reader owner joined")
		}
	}
}
func TestSegmentTwoReadersShareTwoSlotsAndThirdAdmissionDoesNotOpenFile(t *testing.T) {
	s, _, _, a := testCache(t)
	b := a
	b.Command = "command_second"
	c := a
	c.Command = "command_third"
	raw := testPlain()
	ar := produceTest(t, s, a, raw)
	br := produceTest(t, s, b, raw)
	cr := produceTest(t, s, c, raw)
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	releaseAll := sync.OnceFunc(func() { close(release) })
	defer releaseAll()
	done := make(chan error, 2)
	for _, v := range []struct {
		scope  Scope
		result Result
	}{{a, ar}, {b, br}} {
		go func(v struct {
			scope  Scope
			result Result
		}) {
			done <- s.WithReader(context.Background(), v.scope, v.result.Handle, time.Now().UTC(), func(_ context.Context, r *Reader) error {
				var out [1]byte
				for i := 0; i < 3; i++ {
					if _, e := r.ReadAt(out[:], int64(i*SegmentBytes)); e != nil {
						return e
					}
				}
				entered <- struct{}{}
				<-release
				return nil
			})
		}(v)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatal("readers did not enter")
		}
	}
	called := false
	if e := s.WithReader(context.Background(), c, cr.Handle, time.Now().UTC(), func(context.Context, *Reader) error { called = true; return nil }); !errors.Is(e, ErrCapacity) || called {
		t.Fatal("third reader passed bounded admission")
	}
	s.cacheMu.Lock()
	count := 0
	for _, v := range s.lru {
		if v.plain != nil {
			count++
		}
	}
	s.cacheMu.Unlock()
	if count != 2 {
		t.Fatal("LRU was per-reader instead of global")
	}
	releaseAll()
	for i := 0; i < 2; i++ {
		if e := <-done; e != nil {
			t.Fatal(e)
		}
	}
}
func TestSegmentTamperSwapTruncateAndAppendNeverBecomeReadableSuccess(t *testing.T) {
	for _, kind := range []string{"tag", "swap", "truncate", "append"} {
		t.Run(kind, func(t *testing.T) {
			s, _, files, scope := testCache(t)
			r := produceTest(t, s, scope, testPlain())
			path := filepath.Join(files.root, "segment-object-"+r.Handle.ID+".bin")
			raw, _ := os.ReadFile(path)
			switch kind {
			case "tag":
				raw[SegmentBytes] ^= 1
			case "swap":
				first := bytes.Clone(raw[:SegmentBytes+16])
				copy(raw[:SegmentBytes+16], raw[SegmentBytes+16:2*(SegmentBytes+16)])
				copy(raw[SegmentBytes+16:2*(SegmentBytes+16)], first)
			case "truncate":
				raw = raw[:len(raw)-1]
			case "append":
				raw = append(raw, 0)
			}
			if os.WriteFile(path, raw, 0600) != nil {
				t.Fatal("fixture write")
			}
			var out [1]byte
			if e := s.WithReader(context.Background(), scope, r.Handle, time.Now().UTC(), func(_ context.Context, reader *Reader) error { _, e := reader.ReadAt(out[:], 0); return e }); e == nil {
				t.Fatal("altered object accepted")
			}
		})
	}
}
func TestSegmentScopeAndHandleCannotCrossOriginalPartiesRequestOrReceipt(t *testing.T) {
	s, _, _, scope := testCache(t)
	r := produceTest(t, s, scope, testPlain())
	for _, change := range []func(*Scope){func(v *Scope) { v.Seller = "other_seller" }, func(v *Scope) { v.InputMAC = strings.Repeat("1", 64) }, func(v *Scope) { v.Receipt = strings.Repeat("2", 64) }, func(v *Scope) { v.PeerBundle = strings.Repeat("3", 64) }, func(v *Scope) { v.Protocol = "P11_MESSAGES_TEXT_NATIVE_1" }} {
		other := scope
		change(&other)
		called := false
		if e := s.WithReader(context.Background(), other, r.Handle, time.Now().UTC(), func(context.Context, *Reader) error { called = true; return nil }); e == nil || called {
			t.Fatal("retargeted original scope read")
		}
	}
}
func TestSegmentFullReservationPrecedesProducerAndInterruptedWriteCannotReplayProducer(t *testing.T) {
	s, _, _, scope := testCache(t)
	called := 0
	stop := errors.New("constructed producer failure")
	if _, e := s.Produce(context.Background(), scope, time.Now().UTC(), func(_ context.Context, w io.Writer) error {
		called++
		snapshot, e := s.Snapshot()
		if e != nil || snapshot.Reserved != cipherSize(scope.Maximum) || snapshot.Objects[0].State != "WRITING" {
			t.Fatal("producer before full durable reservation")
		}
		_, _ = w.Write([]byte("private partial"))
		return stop
	}); !errors.Is(e, stop) {
		t.Fatal(e)
	}
	if _, e := s.Produce(context.Background(), scope, time.Now().UTC(), func(context.Context, io.Writer) error { called++; return nil }); !errors.Is(e, ErrInterrupted) || called != 1 {
		t.Fatal("interrupted cache implicitly regenerated")
	}
}
func TestSegmentCapacityRefusesBeforeAnyProducerAndRetiredObjectsFreeAdmission(t *testing.T) {
	s, _, _, scope := testCache(t)
	scope.Maximum = 1 << 20
	called := false
	r := produceTest(t, s, scope, []byte("original response"))
	other := scope
	other.Command = "other_original"
	if _, e := s.Produce(context.Background(), other, time.Now().UTC(), func(context.Context, io.Writer) error { called = true; return nil }); !errors.Is(e, ErrCapacity) || called {
		t.Fatal("partial instead of complete reservation")
	}
	if e := s.Retire(context.Background(), RetireRequest{r.Handle, "RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD"}); e != nil {
		t.Fatal(e)
	}
	produceTest(t, s, other, []byte("second original"))
}
func TestSegmentOverrunCannotPublishREADYOrAutomaticallyStartAgain(t *testing.T) {
	s, _, _, scope := testCache(t)
	scope.Maximum = 7
	if _, e := s.Produce(context.Background(), scope, time.Now().UTC(), func(_ context.Context, w io.Writer) error { _, e := w.Write([]byte("more than seven")); return e }); e == nil {
		t.Fatal("overrun published")
	}
	snap, _ := s.Snapshot()
	if len(snap.Objects) != 1 || snap.Objects[0].State != "WRITING" {
		t.Fatal("failed write not preserved")
	}
}
func TestSegmentREADYReplaysWithoutProducerAndSurvivesOriginalRootReopen(t *testing.T) {
	s, j, files, scope := testCache(t)
	raw := testPlain()
	original := produceTest(t, s, scope, raw)
	s.Close()
	reopened, e := OpenOwned(j, files, bytes.Repeat([]byte{7}, 32), strings.Repeat("8", 64), nil)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	called := false
	r, e := reopened.Produce(context.Background(), scope, time.Now().UTC(), func(context.Context, io.Writer) error { called = true; return errors.New("must not execute") })
	if e != nil || !r.Replayed || r.Handle != original.Handle || called {
		t.Fatal("original READY did not replay", e)
	}
	if !bytes.Equal(readTest(t, reopened, scope, r, SegmentBytes-2, 7), raw[SegmentBytes-2:SegmentBytes+5]) {
		t.Fatal("reopen changed range")
	}
}
func TestSegmentExplicitRetirementUsesNewKeyDomainAndRejectsLateOldHandle(t *testing.T) {
	s, _, files, scope := testCache(t)
	a := produceTest(t, s, scope, testPlain())
	request := RetireRequest{a.Handle, "RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD"}
	if e := s.Retire(context.Background(), request); e != nil {
		t.Fatal(e)
	}
	b := produceTest(t, s, scope, testPlain())
	if b.Handle.ID == a.Handle.ID || b.Handle.Generation != a.Handle.Generation+1 {
		t.Fatal("local key/nonce domain reused")
	}
	if e := s.Retire(context.Background(), request); e == nil {
		t.Fatal("late cleanup affected new generation")
	}
	if _, e := os.Stat(filepath.Join(files.root, "segment-object-"+b.Handle.ID+".bin")); e != nil {
		t.Fatal("new file deleted")
	}
	called := false
	if e := s.WithReader(context.Background(), scope, a.Handle, time.Now().UTC(), func(context.Context, *Reader) error { called = true; return nil }); e == nil || called {
		t.Fatal("old handle reopened")
	}
}
func TestSegmentInterruptedReopenKeepsWRITINGUntilExplicitRetirement(t *testing.T) {
	s, j, files, scope := testCache(t)
	_, _ = s.Produce(context.Background(), scope, time.Now().UTC(), func(_ context.Context, w io.Writer) error {
		_, _ = w.Write(testPlain()[:SegmentBytes])
		return errors.New("constructed interruption")
	})
	s.Close()
	owner, e := OpenOwned(j, files, bytes.Repeat([]byte{7}, 32), strings.Repeat("8", 64), nil)
	if e != nil {
		t.Fatal(e)
	}
	defer owner.Close()
	called := false
	if _, e = owner.Produce(context.Background(), scope, time.Now().UTC(), func(context.Context, io.Writer) error { called = true; return nil }); !errors.Is(e, ErrInterrupted) || called {
		t.Fatal("reopen reran interrupted producer")
	}
	snap, _ := owner.Snapshot()
	if e = owner.Retire(context.Background(), RetireRequest{snap.Objects[0].Handle, "RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD"}); e != nil {
		t.Fatal(e)
	}
	r := produceTest(t, owner, scope, testPlain())
	if r.Handle.Generation != 2 {
		t.Fatal("recovery replaced original history")
	}
}
func TestSegmentMissingJournalWrongRootAndOrphanFailClosed(t *testing.T) {
	for _, kind := range []string{"wrong_key", "wrong_binding", "missing_journal", "orphan"} {
		t.Run(kind, func(t *testing.T) {
			s, j, files, scope := testCache(t)
			produceTest(t, s, scope, testPlain())
			s.Close()
			key := bytes.Repeat([]byte{7}, 32)
			binding := strings.Repeat("8", 64)
			switch kind {
			case "wrong_key":
				key[0] ^= 1
			case "wrong_binding":
				binding = strings.Repeat("9", 64)
			case "missing_journal":
				j.raw = nil
			case "orphan":
				if e := os.WriteFile(filepath.Join(files.root, "segment-object-"+strings.Repeat("0", 32)+".bin"), []byte{0}, 0600); e != nil {
					t.Fatal(e)
				}
			}
			if other, e := OpenOwned(j, files, key, binding, nil); e == nil {
				other.Close()
				t.Fatal("unknown/wrong original state adopted")
			}
			policy := Policy{Profile: Profile, Bytes: "2097152", Objects: 4}
			if other, e := OpenOwned(j, files, key, binding, &policy); e == nil {
				other.Close()
				t.Fatal("unknown existing state reset")
			}
		})
	}
}
func TestSegmentUnknownREADYCommitPoisonsLiveOwnerWithoutReleasingSuccessfulTail(t *testing.T) {
	for _, after := range []bool{false, true} {
		t.Run(map[bool]string{false: "before_commit", true: "after_commit"}[after], func(t *testing.T) {
			s, j, files, scope := testCache(t)
			j.failAt = 3
			j.unknownAfter = after
			called := 0
			if _, e := s.Produce(context.Background(), scope, time.Now().UTC(), func(_ context.Context, w io.Writer) error {
				called++
				_, e := w.Write([]byte("complete private response"))
				return e
			}); e == nil {
				t.Fatal("unknown READY reported as complete")
			}
			if _, e := s.Snapshot(); e == nil {
				t.Fatal("unknown owner still admitted use")
			}
			s.Close()
			j.failAt = 0
			owner, e := OpenOwned(j, files, bytes.Repeat([]byte{7}, 32), strings.Repeat("8", 64), nil)
			if e != nil {
				t.Fatal(e)
			}
			defer owner.Close()
			_, e = owner.Produce(context.Background(), scope, time.Now().UTC(), func(context.Context, io.Writer) error { called++; return nil })
			if called != 1 || (after && e != nil) || (!after && !errors.Is(e, ErrInterrupted)) {
				t.Fatal("unknown boundary reran private source", e)
			}
		})
	}
}
func TestSegmentExpiredCleanupIsIdleOnlyAndCannotCancelAnotherSDKReader(t *testing.T) {
	s, _, _, scope := testCache(t)
	r := produceTest(t, s, scope, testPlain())
	entered := make(chan struct{})
	release := make(chan struct{})
	releaseAll := sync.OnceFunc(func() { close(release) })
	defer releaseAll()
	done := make(chan error, 1)
	go func() {
		done <- s.WithReader(context.Background(), scope, r.Handle, time.Now().UTC(), func(ctx context.Context, _ *Reader) error { close(entered); <-release; return ctx.Err() })
	}()
	<-entered
	if retired, e := s.RetireExpiredOne(context.Background(), time.Now().UTC().Add(2*time.Hour)); e != nil || retired {
		t.Fatal("automatic cleanup canceled active reader")
	}
	releaseAll()
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if retired, e := s.RetireExpiredOne(context.Background(), time.Now().UTC().Add(2*time.Hour)); e != nil || !retired {
		t.Fatal("idle expired original not retired", e)
	}
}
func TestSegmentRetireTimeoutRetainsGateAndResumesOnlyExactOriginalGeneration(t *testing.T) {
	s, _, _, scope := testCache(t)
	r := produceTest(t, s, scope, testPlain())
	entered := make(chan struct{})
	release := make(chan struct{})
	releaseAll := sync.OnceFunc(func() { close(release) })
	defer releaseAll()
	done := make(chan error, 1)
	go func() {
		done <- s.WithReader(context.Background(), scope, r.Handle, time.Now().UTC(), func(ctx context.Context, _ *Reader) error { close(entered); <-release; return ctx.Err() })
	}()
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	request := RetireRequest{r.Handle, "RETIRE_LOCAL_COPY_ALLOW_ORIGINAL_REBUILD"}
	if e := s.Retire(ctx, request); !errors.Is(e, ErrInterrupted) {
		t.Fatal(e)
	}
	snapshot, e := s.Snapshot()
	if e != nil || snapshot.Retiring == nil || *snapshot.Retiring != r.Handle {
		t.Fatal("timed-out retirement lost original gate")
	}
	called := false
	if _, e = s.Produce(context.Background(), scope, time.Now().UTC(), func(context.Context, io.Writer) error { called = true; return nil }); e == nil || called {
		t.Fatal("new producer entered pending retirement")
	}
	releaseAll()
	<-done
	if e = s.Retire(context.Background(), request); e != nil {
		t.Fatal("exact retirement did not resume", e)
	}
}

type closeBlockedRead struct {
	*os.File
	entered, closed  chan struct{}
	begin, closeOnce sync.Once
}

func (f *closeBlockedRead) Read(_ []byte) (int, error) {
	f.begin.Do(func() { close(f.entered) })
	<-f.closed
	return 0, io.ErrClosedPipe
}
func (f *closeBlockedRead) Close() error {
	var e error
	f.closeOnce.Do(func() { e = f.File.Close(); close(f.closed) })
	return e
}
func TestSegmentCloseCancelsActualBlockingFileAndJoinsBeforeErasingRoot(t *testing.T) {
	s, _, files, scope := testCache(t)
	r := produceTest(t, s, scope, testPlain())
	entered, closed := make(chan struct{}), make(chan struct{})
	files.wrap = func(_ string, f *os.File, write bool) File {
		if write {
			return f
		}
		return &closeBlockedRead{File: f, entered: entered, closed: closed}
	}
	s.files = files
	readDone := make(chan error, 1)
	go func() {
		readDone <- s.WithReader(context.Background(), scope, r.Handle, time.Now().UTC(), func(_ context.Context, reader *Reader) error { var b [1]byte; _, e := reader.ReadAt(b[:], 0); return e })
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("actual reader did not enter")
	}
	joined := make(chan struct{})
	go func() { s.Close(); close(joined) }()
	select {
	case <-joined:
	case <-time.After(2 * time.Second):
		t.Fatal("close waited on mutex instead of canceling original file")
	}
	if e := <-readDone; e == nil {
		t.Fatal("canceled read returned success")
	}
	if len(s.key) != 0 {
		t.Fatal("root key survived joined close")
	}
}
func TestSegmentExpiredScopeAndOutOfBoundsNeverReturnUnverifiedBytes(t *testing.T) {
	s, _, _, scope := testCache(t)
	r := produceTest(t, s, scope, testPlain())
	if e := s.WithReader(context.Background(), scope, r.Handle, time.Now().Add(2*time.Hour), func(context.Context, *Reader) error { t.Fatal("expired scope opened"); return nil }); e == nil {
		t.Fatal("expired scope admitted")
	}
	var retained *Reader
	if e := s.WithReader(context.Background(), scope, r.Handle, time.Now().UTC(), func(ctx context.Context, reader *Reader) error {
		retained = reader
		if _, e := reader.ReadAt(make([]byte, 1), -1); !errors.Is(e, ErrScope) {
			t.Fatal("negative offset")
		}
		if e := reader.CopyRange(ctx, reader.Size(), 1, func(context.Context, []byte) error { t.Fatal("out-of-bound data sent"); return nil }); !errors.Is(e, ErrScope) {
			t.Fatal("out-of-bound range")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if _, e := retained.ReadAt(make([]byte, 1), 0); !errors.Is(e, ErrClosed) {
		t.Fatal("escaped reader remained live")
	}
}
func TestSegmentAuthenticatedInvalidHistoryCannotUnderReserveOrReuseGeneration(t *testing.T) {
	for _, kind := range []string{"negative_reservation", "skipped_generation", "empty_ready", "unretired_predecessor", "duplicate_id"} {
		t.Run(kind, func(t *testing.T) {
			s, j, files, scope := testCache(t)
			r := produceTest(t, s, scope, testPlain())
			s.mu.Lock()
			switch kind {
			case "negative_reservation":
				s.state.Entries[0].Reserved = -1
			case "skipped_generation":
				s.state.Entries[0].Handle.Generation = 2
			case "empty_ready":
				s.state.Entries[0].Bytes = 0
			case "unretired_predecessor":
				v := s.state.Entries[0]
				v.Handle.ID = strings.Repeat("0", 32)
				v.Handle.Generation = 2
				v.File = "segment-object-" + v.Handle.ID + ".bin"
				s.state.Entries = append(s.state.Entries, v)
			case "duplicate_id":
				v := s.state.Entries[0]
				v.Handle.Generation = 2
				s.state.Entries = append(s.state.Entries, v)
			}
			e := s.saveLocked()
			s.mu.Unlock()
			if e != nil {
				t.Fatal(e)
			}
			s.Close()
			if other, e := OpenOwned(j, files, bytes.Repeat([]byte{7}, 32), strings.Repeat("8", 64), nil); e == nil {
				other.Close()
				t.Fatal("authenticated but invalid journal adopted", r.Handle)
			}
		})
	}
}
func TestSegmentMissingREADYFileNeverReexecutesProducer(t *testing.T) {
	s, j, files, scope := testCache(t)
	r := produceTest(t, s, scope, testPlain())
	s.Close()
	if e := files.Remove("segment-object-" + r.Handle.ID + ".bin"); e != nil {
		t.Fatal(e)
	}
	if other, e := OpenOwned(j, files, bytes.Repeat([]byte{7}, 32), strings.Repeat("8", 64), nil); e == nil {
		other.Close()
		t.Fatal("missing READY file adopted as fresh state")
	}
}
func TestSegmentEmptyProducerLeavesInterruptedIntentInsteadOfREADY(t *testing.T) {
	s, _, _, scope := testCache(t)
	if _, e := s.Produce(context.Background(), scope, time.Now().UTC(), func(context.Context, io.Writer) error { return nil }); e == nil {
		t.Fatal("empty cache published READY")
	}
	snapshot, e := s.Snapshot()
	if e != nil || snapshot.Objects[0].State != "WRITING" {
		t.Fatal("empty original intent not retained", e)
	}
}
