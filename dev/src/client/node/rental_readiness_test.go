package node

// CODE_FIRST / NOT_RUN. Metadata and TLS test fixtures are not physical
// preparation, model qualification, availability accounting or paid work.
import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
)

type preparationSlowBody struct {
	entered  chan struct{}
	closed   chan struct{}
	once     sync.Once
	readOnce sync.Once
}

func (b *preparationSlowBody) Read([]byte) (int, error) {
	b.readOnce.Do(func() { close(b.entered) })
	<-b.closed
	return 0, io.EOF
}
func (b *preparationSlowBody) Close() error { b.once.Do(func() { close(b.closed) }); return nil }
func preparationTestProbe(t *testing.T) (*Store, *PreparationProbe) {
	t.Helper()
	s := testStore(t, "http://127.0.0.1:1")
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{74}, 32))
	defer clear(key)
	v, e := rentalaccess.NewVerifier(map[string]ed25519.PublicKey{"platform_test": key.Public().(ed25519.PublicKey)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(v.Close)
	p, e := s.OpenPreparationProbe(v, strings.Repeat("a", 64))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { p.Close(context.Background()) })
	return s, p
}
func TestPreparationProbeRequiresTLSFixedRouteAndNoTaskCredentials(t *testing.T) {
	_, p := preparationTestProbe(t)
	for _, kind := range []string{"plaintext", "get", "query", "bearer", "cookie", "content_type"} {
		r := httptest.NewRequest("POST", PreparationProbePath, strings.NewReader("{}"))
		r.TLS = &tls.ConnectionState{}
		r.Header.Set("Content-Type", "application/json")
		switch kind {
		case "plaintext":
			r.TLS = nil
		case "get":
			r.Method = "GET"
		case "query":
			r.URL.RawQuery = "invoke=1"
		case "bearer":
			r.Header.Set("Authorization", "Bearer forbidden")
		case "cookie":
			r.Header.Set("Cookie", "forbidden=1")
		case "content_type":
			r.Header.Add("Content-Type", "text/plain")
		}
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "PREPARATION_UNAVAILABLE") {
			t.Fatal("probe accepted task authority", kind, w.Code)
		}
	}
}
func TestPreparationProbeCloseCancelsAndJoinsOriginalBodyReader(t *testing.T) {
	_, p := preparationTestProbe(t)
	body := &preparationSlowBody{entered: make(chan struct{}), closed: make(chan struct{})}
	r := httptest.NewRequest("POST", PreparationProbePath, body)
	r.TLS = &tls.ConnectionState{}
	r.Header.Set("Content-Type", "application/json")
	done := make(chan struct{})
	go func() { defer close(done); p.ServeHTTP(httptest.NewRecorder(), r) }()
	select {
	case <-body.entered:
	case <-time.After(time.Second):
		t.Fatal("original body not entered")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e := p.Close(ctx); e != nil {
		t.Fatal("cancel/join original request", e)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("handler did not return after owned body joined")
	}
	select {
	case <-body.closed:
	default:
		t.Fatal("body not cancelled")
	}
}
func TestPreparationProbeWithoutOwnedReadyRuntimeCannotSignMetadata(t *testing.T) {
	s, p := preparationTestProbe(t)
	c := rentalaccess.ReadyChallenge{Scope: rentalaccess.ReadyScope{Original: rentalaccess.CleanupScope{Resource: "resource_unknown"}}}
	if _, e := s.preparedReply(context.Background(), p.verifier, c); e == nil {
		t.Fatal("unowned process produced ready signature")
	}
	if p.certificate == "" {
		t.Fatal("unbound certificate")
	}
}
func TestPreparationProbeParentCloseRetainsMasterUntilAcceptedRequestJoins(t *testing.T) {
	s, p := preparationTestProbe(t)
	master := s.master
	p.mu.Lock()
	p.pending.Add(1)
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if s.closeNativeRentalsWithin(ctx) {
		t.Fatal("unjoined probe released parent")
	}
	if bytes.Equal(master, make([]byte, len(master))) {
		t.Fatal("master cleared before probe request joined")
	}
	p.pending.Done()
	select {
	case <-p.Done():
	case <-time.After(time.Second):
		t.Fatal("probe did not join")
	}
	s.finishClose()
	if !bytes.Equal(master, make([]byte, len(master))) {
		t.Fatal("joined probe retained master")
	}
}
func TestPreparationProbeListenerHasBoundedTLSConnectionsAndSingleRelease(t *testing.T) {
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	life, cancel := context.WithCancel(context.Background())
	defer cancel()
	l := &preparationListener{Listener: listener, life: life, slots: make(chan struct{}, 1)}
	remote, e := net.Dial("tcp", listener.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	defer remote.Close()
	first, e := l.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer first.Close()
	done := make(chan error, 1)
	go func() {
		c, e := l.Accept()
		if c != nil {
			c.Close()
		}
		done <- e
	}()
	cancel()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("accepted beyond original slot")
		}
	case <-time.After(time.Second):
		t.Fatal("full listener ignored cancellation")
	}
	first.Close()
	first.Close()
	if len(l.slots) != 0 {
		t.Fatal("socket slot not released exactly once")
	}
}

var _ http.Handler = (*PreparationProbe)(nil)
