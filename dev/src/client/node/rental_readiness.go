package node

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/netip"
	"p11.local/compute/client/protocol/executionlease"
	"p11.local/compute/client/protocol/rentalaccess"
	"sync"
	"time"
)

const PreparationProbePath = "/v1/p11/rental-preparation/probe"

// PreparationProbe owns only bounded signed metadata operations. Callers must
// mount it on an explicitly approved TLS endpoint whose leaf digest is pinned.
// It never handles a rental Bearer, task input, output, or invocation request.
type PreparationProbe struct {
	node        *Store
	verifier    *rentalaccess.Verifier
	certificate string
	original    *rentalaccess.ReadyScope
	life        context.Context
	cancel      context.CancelFunc
	mu          sync.Mutex
	closing     bool
	active      int
	pending     sync.WaitGroup
	done        chan struct{}
	once        sync.Once
	cache       map[string]probeReply
	server      *http.Server
	serverDone  chan struct{}
	connections sync.WaitGroup
}
type probeReply struct {
	digest string
	wire   []byte
	until  time.Time
}

func (s *Store) OpenPreparationProbe(pins *rentalaccess.Verifier, certificate string) (*PreparationProbe, error) {
	if s == nil || pins == nil || !executionlease.Hash(certificate) {
		return nil, ErrRentalJournal
	}
	s.nativeMu.Lock()
	defer s.nativeMu.Unlock()
	for probe := range s.preparationProbes {
		select {
		case <-probe.Done():
			delete(s.preparationProbes, probe)
		default:
		}
	}
	if s.closingNative || s.root == nil || s.poisoned || len(s.preparationProbes) >= 4 {
		return nil, ErrRentalJournal
	}
	life, cancel := context.WithCancel(context.Background())
	p := &PreparationProbe{node: s, verifier: pins, certificate: certificate, life: life, cancel: cancel, done: make(chan struct{}), cache: map[string]probeReply{}}
	if s.preparationProbes == nil {
		s.preparationProbes = map[*PreparationProbe]bool{}
	}
	s.preparationProbes[p] = true
	return p, nil
}

// ServeTLS owns one explicitly bound private/loopback TCP listener and its
// original fixed certificate. No listener or certificate is auto-created.
func (p *PreparationProbe) ServeTLS(ctx context.Context, listener *net.TCPListener, certificate tls.Certificate) error {
	if p == nil || ctx == nil || listener == nil || ctx.Err() != nil || len(certificate.Certificate) != 1 || certificate.PrivateKey == nil {
		return ErrRentalJournal
	}
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return ErrRentalJournal
	}
	ip, ok := netip.AddrFromSlice(addr.IP)
	if !ok {
		return ErrRentalJournal
	}
	ip = ip.Unmap()
	if ip.IsUnspecified() || ip.IsMulticast() || (!ip.IsPrivate() && !ip.IsLoopback()) || addr.Zone != "" {
		return ErrRentalJournal
	}
	leaf, e := x509.ParseCertificate(certificate.Certificate[0])
	sum := sha256.Sum256(certificate.Certificate[0])
	now := time.Now()
	if e != nil || hex.EncodeToString(sum[:]) != p.certificate || leaf.VerifyHostname(ip.String()) != nil || now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) {
		return ErrRentalJournal
	}
	config := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{certificate}, NextProtos: []string{"http/1.1"}}
	p.mu.Lock()
	if p.closing || p.server != nil {
		p.mu.Unlock()
		return ErrRentalJournal
	}
	server := &http.Server{Handler: p, TLSConfig: config, ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: time.Second, MaxHeaderBytes: 8192, BaseContext: func(net.Listener) context.Context { return p.life }, ConnState: func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			p.connections.Add(1)
		} else if state == http.StateClosed || state == http.StateHijacked {
			p.connections.Done()
		}
	}}
	server.SetKeepAlivesEnabled(false)
	defer listener.Close()
	p.server = server
	p.serverDone = make(chan struct{})
	served := p.serverDone
	p.mu.Unlock()
	bounded := &preparationListener{Listener: listener, life: p.life, slots: make(chan struct{}, 8)}
	stop := context.AfterFunc(ctx, p.requestClose)
	defer stop()
	e = server.Serve(tls.NewListener(bounded, config))
	close(served)
	p.requestClose()
	<-p.done
	if e == http.ErrServerClosed && (ctx.Err() != nil || p.life.Err() != nil) {
		return nil
	}
	return e
}

// Backpressure begins before TLS goroutines: at most eight accepted original
// sockets can exist, and Close releases each slot exactly once.
type preparationListener struct {
	net.Listener
	life  context.Context
	slots chan struct{}
}
type preparationConn struct {
	net.Conn
	release func()
	once    sync.Once
}

func (c *preparationConn) Close() error { e := c.Conn.Close(); c.once.Do(c.release); return e }
func (l *preparationListener) Accept() (net.Conn, error) {
	select {
	case l.slots <- struct{}{}:
	case <-l.life.Done():
		return nil, net.ErrClosed
	}
	c, e := l.Listener.Accept()
	if e != nil {
		<-l.slots
		return nil, e
	}
	return &preparationConn{Conn: c, release: func() { <-l.slots }}, nil
}
func (p *PreparationProbe) Done() <-chan struct{} { return p.done }
func (p *PreparationProbe) requestClose() {
	if p == nil {
		return
	}
	p.once.Do(func() {
		p.cancel()
		p.mu.Lock()
		p.closing = true
		server, served := p.server, p.serverDone
		p.mu.Unlock()
		go func() {
			if server != nil {
				_ = server.Close()
				<-served
				p.connections.Wait()
			}
			p.pending.Wait()
			p.mu.Lock()
			for id, v := range p.cache {
				clear(v.wire)
				delete(p.cache, id)
			}
			p.mu.Unlock()
			close(p.done)
		}()
	})
}
func (p *PreparationProbe) Close(ctx context.Context) error {
	if p == nil {
		return ErrRentalJournal
	}
	p.requestClose()
	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		return ErrRentalJournal
	}
}
func (p *PreparationProbe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(3 * time.Second))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(code int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte("{\"error\":\"PREPARATION_UNAVAILABLE\"}"))
	}
	if p == nil || r.Method != "POST" || r.URL.Path != PreparationProbePath || r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.EscapedPath() != PreparationProbePath || r.TLS == nil || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
		fail(400)
		return
	}
	p.mu.Lock()
	if p.closing || p.active >= 4 {
		p.mu.Unlock()
		fail(503)
		return
	}
	p.active++
	p.pending.Add(1)
	p.mu.Unlock()
	defer func() { p.mu.Lock(); p.active--; p.mu.Unlock(); p.pending.Done() }()
	life, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	stopParent := context.AfterFunc(p.life, cancel)
	defer stopParent()
	readStopped := make(chan struct{})
	stopRead := context.AfterFunc(life, func() { defer close(readStopped); _ = r.Body.Close() })
	defer func() {
		if !stopRead() {
			<-readStopped
		}
	}()
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(2 * time.Second))
	wire, e := io.ReadAll(http.MaxBytesReader(w, r.Body, rentalaccess.MaximumReadyBytes))
	if e != nil {
		fail(400)
		return
	}
	defer clear(wire)
	challenge, e := rentalaccess.DecodeReadyChallenge(wire)
	if e != nil || challenge.CertificateHash != p.certificate || p.verifier.VerifyReadyChallenge(challenge, challenge.Scope, time.Now().UTC()) != nil || p.original != nil && (p.original.Original != challenge.Scope.Original || p.original.Connection != challenge.Scope.Connection) {
		fail(403)
		return
	}
	// Serializes duplicates, including their original response. This short metadata
	// operation has no model work and no background retry or resource release.
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	for id, v := range p.cache {
		if !now.Before(v.until) {
			clear(v.wire)
			delete(p.cache, id)
		}
	}
	if p.closing {
		fail(503)
		return
	}
	digest := challenge.Digest()
	cached, exists := p.cache[challenge.ID]
	if exists && cached.digest != digest {
		fail(409)
		return
	}
	if !exists && len(p.cache) >= 32 {
		fail(429)
		return
	}
	reply, e := p.node.preparedReply(life, p.verifier, challenge)
	if e != nil {
		fail(409)
		return
	}
	if exists {
		wire = cached.wire
	} else {
		wire, e = json.Marshal(reply)
		if e != nil {
			fail(503)
			return
		}
		until, _ := rentalaccess.ReadyTimestamp(challenge.Expires)
		p.cache[challenge.ID] = probeReply{digest, wire, until}
	}
	if life.Err() != nil {
		fail(503)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Second))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	_, _ = w.Write(wire)
}
func (s *Store) preparedReply(ctx context.Context, pins *rentalaccess.Verifier, c rentalaccess.ReadyChallenge) (rentalaccess.ReadyReply, error) {
	var reply rentalaccess.ReadyReply
	if pins == nil || pins.VerifyReadyChallenge(c, c.Scope, time.Now().UTC()) != nil {
		return reply, ErrRentalJournal
	}
	e := s.withPreparedRental(ctx, c.Scope, func(snapshot rentalaccess.ReadyReply) error {
		if pins.VerifyReadyChallenge(c, c.Scope, time.Now().UTC()) != nil {
			return ErrRentalJournal
		}
		key := s.key()
		defer clear(key)
		var e error
		reply, e = rentalaccess.SignReadyReply(key, c, snapshot)
		return e
	})
	return reply, e
}

// withPreparedRental observes only a currently owned, successfully handshaken
// original runtime, under the same node/session locks as shutdown. The callback
// is synchronous metadata-only; it may not run network or start model work.
func (s *Store) withPreparedRental(ctx context.Context, scope rentalaccess.ReadyScope, consume func(rentalaccess.ReadyReply) error) error {
	if s == nil || ctx == nil || consume == nil || scope.Validate() != nil {
		return ErrRentalJournal
	}
	s.nativeMu.Lock()
	defer s.nativeMu.Unlock()
	if s.closingNative || s.root == nil || s.poisoned || ctx.Err() != nil {
		return ErrRentalJournal
	}
	var provider *ProviderRental
	var alive func() bool
	if n := s.nativeRentals[scope.Original.Resource]; n != nil {
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.closing || n.backend == nil || n.runtime == nil || n.life.Err() != nil || !n.backend.PreparedAlive() {
			return ErrRentalJournal
		}
		provider = n.provider
		alive = n.backend.PreparedAlive
	}
	if n := s.comfyRentals[scope.Original.Resource]; n != nil {
		if provider != nil {
			return ErrRentalJournal
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.closing || n.process == nil || n.runtime == nil || n.life.Err() != nil || !n.process.PreparedAlive() {
			return ErrRentalJournal
		}
		provider = n.provider
		alive = n.process.PreparedAlive
	}
	if provider == nil {
		return ErrRentalJournal
	}
	provider.mu.RLock()
	defer provider.mu.RUnlock()
	p := provider.prepared
	if provider.closed || !provider.journal.matchesPreparation(p) || scope != rentalaccess.PreparationReadyScope(p, scope.Actor) || !p.ValidAt(time.Now().UTC()) {
		return ErrRentalJournal
	}
	state, e := provider.ledger.RentalCurrent(ctx, provider.hold)
	if e != nil || state.Phase != "PREPARING" || state.Grant != "" || state.ManifestHash != p.Digest() || state.ApprovalHash != p.ApprovalDigest() || state.Deadline.IsZero() {
		return ErrRentalJournal
	}
	until := p.Approval().PrepareUntil
	if state.Deadline.Before(until) {
		until = state.Deadline
	}
	until = until.UTC().Truncate(time.Microsecond)
	now := time.Now().UTC().Truncate(time.Microsecond)
	if ctx.Err() != nil || alive == nil || !alive() || !now.Before(until) {
		return ErrRentalJournal
	}
	m := p.Details()
	return consume(rentalaccess.ReadyReply{Scope: scope, LocalGeneration: provider.hold.LocalGeneration(), PhysicalHash: p.Approval().PhysicalHash, ApprovalHash: p.ApprovalDigest(), Engine: m.Engine, Release: m.Release, ModelHash: m.ModelHash, RecipeHash: m.RecipeHash, PreparedUntil: until.Format(time.RFC3339Nano), Observed: now.Format(time.RFC3339Nano)})
}
