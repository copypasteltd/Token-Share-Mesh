package ciphercustody

// SOURCE_ONLY: opaque signed structural bytes, not valid private secretstream.
import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"p11.local/compute/client/protocol/cipherstream"
	"strings"
	"sync"
	"testing"
	"time"
)

type resumeMemoryFiles struct{ *memoryFiles }

func (f resumeMemoryFiles) OpenForResume(name string) (File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	object := f.objects[name]
	if object == nil {
		return nil, os.ErrNotExist
	}
	return &memoryFile{o: object, name: name, writable: true}, nil
}
func interruptedInbound(t *testing.T) (*Store, Descriptor, []byte, cipherstream.Manifest, entry) {
	t.Helper()
	s, _, files := newCustody(t)
	s.files = resumeMemoryFiles{files}
	d, wire, m, now := opaqueFixture(t)
	d.Origin = "INBOUND"
	d.InboundManifest = m.Hash()
	cut := len(wire) / 2
	if _, err := s.Import(context.Background(), d, m, bytes.NewReader(wire[:cut]), now); err == nil {
		t.Fatal("fixture partial input accepted")
	}
	s.mu.Lock()
	r := s.state.Objects[0]
	s.mu.Unlock()
	if r.State != "INTERRUPTED" || r.Bytes == "0" {
		t.Fatal("original partial intent not retained")
	}
	return s, d, wire, m, r
}
func TestInboundCipherResumeKeepsOriginalFileIDPrefixManifestAndReservation(t *testing.T) {
	s, d, wire, m, old := interruptedInbound(t)
	before, _ := s.Snapshot()
	result, err := s.ResumeInbound(context.Background(), d, m, io.NopCloser(bytes.NewReader(wire)), time.Now().UTC())
	if err != nil || result.Handle.ID != old.ID || result.Manifest != m {
		t.Fatal("original incoming intent not recovered", err)
	}
	after, _ := s.Snapshot()
	if len(after.Objects) != 1 || after.Reserved != before.Reserved || after.Objects[0].ID != old.ID {
		t.Fatal("recovery created another object/reservation")
	}
	files := s.files.(resumeMemoryFiles)
	file, _ := files.Open(old.File)
	raw, _ := io.ReadAll(file)
	_ = file.Close()
	if !bytes.Equal(raw, wire) {
		t.Fatal("original ciphertext changed")
	}
}
func TestInboundCipherResumeRejectsChangedPrefixWithoutAppendingOrTruncating(t *testing.T) {
	s, d, wire, m, old := interruptedInbound(t)
	changed := bytes.Clone(wire)
	changed[8] ^= 1
	if _, err := s.ResumeInbound(context.Background(), d, m, io.NopCloser(bytes.NewReader(changed)), time.Now().UTC()); err == nil {
		t.Fatal("changed incoming prefix accepted")
	}
	s.mu.Lock()
	r := s.state.Objects[0]
	s.mu.Unlock()
	if r.State != "INTERRUPTED" || r.Bytes != old.Bytes || r.File != old.File {
		t.Fatal("mismatched original was changed")
	}
}
func TestInboundCipherResumeNeverResumesOutboundOrChangedManifest(t *testing.T) {
	s, d, wire, m, _ := interruptedInbound(t)
	outbound := d
	outbound.Origin = "OUTBOUND"
	outbound.InboundManifest = ""
	if _, err := s.ResumeInbound(context.Background(), outbound, m, io.NopCloser(bytes.NewReader(wire)), time.Now().UTC()); err == nil {
		t.Fatal("outbound push state resumed")
	}
	other := m
	other.CipherHash = strings.Repeat("a", 64)
	if _, err := s.ResumeInbound(context.Background(), d, other, io.NopCloser(bytes.NewReader(wire)), time.Now().UTC()); err == nil {
		t.Fatal("original signed manifest changed")
	}
}
func TestInboundCipherResumeRejectsMissingNonemptyOriginalFile(t *testing.T) {
	s, d, wire, m, old := interruptedInbound(t)
	if err := s.files.Remove(old.File); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResumeInbound(context.Background(), d, m, io.NopCloser(bytes.NewReader(wire)), time.Now().UTC()); err == nil {
		t.Fatal("missing nonempty original recreated")
	}
	if names, _ := s.files.Names(); len(names) != 0 {
		t.Fatal("replacement file created")
	}
}
func TestInboundCipherResumeReadyRetryDoesNotReadSource(t *testing.T) {
	s, d, wire, m, _ := interruptedInbound(t)
	first, err := s.ResumeInbound(context.Background(), d, m, io.NopCloser(bytes.NewReader(wire)), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	source := &unreadSource{}
	next, err := s.ResumeInbound(context.Background(), d, m, source, time.Now().UTC())
	if err != nil || first.Handle != next.Handle || source.reads != 0 || !source.closed {
		t.Fatal("ready retry consumed new ciphertext", err)
	}
}

type unreadSource struct {
	reads  int
	closed bool
}

func (r *unreadSource) Read([]byte) (int, error) {
	r.reads++
	return 0, errors.New("unexpected source read")
}
func (r *unreadSource) Close() error { r.closed = true; return nil }
func TestInboundCipherResumeRefusesConcurrentOwnerBeforeFileMutation(t *testing.T) {
	s, d, wire, m, old := interruptedInbound(t)
	until, _ := cipherstream.CanonicalTime(d.ManifestExpiry)
	s.mu.Lock()
	_, done, err := s.beginUseLocked(context.Background(), old.ID, until)
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	if _, err = s.ResumeInbound(context.Background(), d, m, io.NopCloser(bytes.NewReader(wire)), time.Now().UTC()); !errors.Is(err, ErrPending) {
		t.Fatal("concurrent original owner admitted", err)
	}
}
func TestInboundCipherResumeMayCreateOnlyRegisteredZeroByteOriginalName(t *testing.T) {
	s, d, wire, m, old := interruptedInbound(t)
	files := s.files.(resumeMemoryFiles)
	files.mu.Lock()
	delete(files.objects, old.File)
	files.mu.Unlock()
	s.mu.Lock()
	s.state.Objects[0].Bytes = "0"
	saveErr := s.saveLocked()
	s.mu.Unlock()
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	result, e := s.ResumeInbound(context.Background(), d, m, io.NopCloser(bytes.NewReader(wire)), time.Now().UTC())
	if e != nil || result.Handle.ID != old.ID {
		t.Fatal("registered empty intent not recovered", e)
	}
	names, _ := s.files.Names()
	if len(names) != 1 || names[0] != old.File {
		t.Fatal("new filename allocated")
	}
}

type blockedResumeSource struct {
	started, closed chan struct{}
	once            sync.Once
}

func (r *blockedResumeSource) Read([]byte) (int, error) {
	r.once.Do(func() { close(r.started) })
	<-r.closed
	return 0, io.EOF
}
func (r *blockedResumeSource) Close() error {
	select {
	case <-r.closed:
	default:
		close(r.closed)
	}
	return nil
}
func TestInboundCipherResumeCancellationClosesAndJoinsBlockedOriginalSource(t *testing.T) {
	s, d, _, m, _ := interruptedInbound(t)
	source := &blockedResumeSource{started: make(chan struct{}), closed: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, e := s.ResumeInbound(ctx, d, m, source, time.Now().UTC()); done <- e }()
	select {
	case <-source.started:
	case <-time.After(time.Second):
		t.Fatal("original prefix source not entered")
	}
	cancel()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("canceled source accepted")
		}
	case <-time.After(time.Second):
		t.Fatal("canceled original source not joined")
	}
}
