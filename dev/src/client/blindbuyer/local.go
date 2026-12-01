package blindbuyer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	relay "p11.local/compute/gateway/core"
	"strconv"
	"strings"
	"sync"
	"time"
)

const LocalProfile = "P11_LOOPBACK_E2E_SDK_1"

type LocalConfig struct {
	Profile     string `json:"profile_id"`
	Listen      string `json:"listen"`
	WaitSeconds int    `json:"maximum_wait_seconds,omitempty"`
}

func (c LocalConfig) Validate() error {
	host, port, e := net.SplitHostPort(c.Listen)
	ip := net.ParseIP(host)
	n, pe := strconv.Atoi(port)
	if c.Profile != LocalProfile || e != nil || ip == nil || !ip.IsLoopback() || pe != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port || c.WaitSeconds < 0 || c.WaitSeconds > 600 {
		return ErrScope
	}
	return nil
}

type LocalServer struct {
	store  *Store
	remote Remote
	config LocalConfig
	life   context.Context
	cancel context.CancelFunc
	slots  chan struct{}
	mu     sync.Mutex
	closed bool
	active sync.WaitGroup
	done   chan struct{}
}

func NewLocal(s *Store, remote Remote, c LocalConfig) (*LocalServer, error) {
	if s == nil || remote == nil || c.Validate() != nil {
		return nil, ErrScope
	}
	if c.WaitSeconds == 0 {
		c.WaitSeconds = 120
	}
	life, cancel := context.WithCancel(context.Background())
	return &LocalServer{store: s, remote: remote, config: c, life: life, cancel: cancel, slots: make(chan struct{}, 2), done: make(chan struct{})}, nil
}
func (l *LocalServer) Close(ctx context.Context) error {
	l.mu.Lock()
	if !l.closed {
		l.closed = true
		l.cancel()
		go func() { l.active.Wait(); close(l.done) }()
	}
	l.mu.Unlock()
	select {
	case <-l.done:
		return nil
	case <-ctx.Done():
		return ErrPending
	}
}
func localProfile(path string) relay.Profile {
	switch path {
	case "/v1/chat/completions":
		return relay.ChatText
	case "/v1/responses":
		return relay.ResponsesText
	case "/v1/messages":
		return relay.MessagesText
	}
	return ""
}
func localToken(h http.Header, p relay.Profile) (string, error) {
	for _, name := range []string{"Cookie", "Origin", "Payment-Proof", "Proxy-Authorization", "Anthropic-Beta"} {
		if len(h.Values(name)) != 0 {
			return "", ErrScope
		}
	}
	a, x := h.Values("Authorization"), h.Values("X-Api-Key")
	if len(a) > 1 || len(x) > 1 || len(a)+len(x) != 1 {
		return "", ErrScope
	}
	var token string
	if len(a) == 1 {
		if !strings.HasPrefix(a[0], "Bearer ") || strings.Count(a[0], " ") != 1 {
			return "", ErrScope
		}
		token = strings.TrimPrefix(a[0], "Bearer ")
	} else {
		if p != relay.MessagesText {
			return "", ErrScope
		}
		token = x[0]
	}
	if p == relay.MessagesText {
		if len(h.Values("Anthropic-Version")) != 1 || h.Get("Anthropic-Version") != relay.AnthropicVersion {
			return "", ErrScope
		}
	} else if len(h.Values("Anthropic-Version")) != 0 {
		return "", ErrScope
	}
	if !validCredential(token) {
		return "", ErrScope
	}
	return token, nil
}
func localError(w http.ResponseWriter, p relay.Profile, status int) {
	message := "Original private request unavailable; retain the same Idempotency-Key and body."
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if p == relay.MessagesText {
		_ = json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": map[string]string{"type": "api_error", "message": message}})
	} else {
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"type": "api_error", "message": message, "code": "original_request_pending", "param": nil}})
	}
}

type localSink struct {
	w       http.ResponseWriter
	stream  bool
	written bool
}

func (s *localSink) Write(ctx context.Context, b []byte) error {
	if ctx.Err() != nil {
		return ErrClosed
	}
	control := http.NewResponseController(s.w)
	if e := control.SetWriteDeadline(time.Now().Add(5 * time.Second)); e != nil {
		return ErrClosed
	}
	if !s.written {
		content := "application/json"
		if s.stream {
			content = "text/event-stream"
		}
		s.w.Header().Set("Content-Type", content)
		s.w.WriteHeader(200)
		s.written = true
	}
	n, e := s.w.Write(b)
	if e != nil || n != len(b) {
		return ErrClosed
	}
	if s.stream {
		if e = control.Flush(); e != nil {
			return ErrClosed
		}
	}
	return ctx.Err()
}
func (l *LocalServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := localProfile(r.URL.Path)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	ip, _, e := net.SplitHostPort(r.RemoteAddr)
	remoteIP := net.ParseIP(ip)
	if e != nil || remoteIP == nil || !remoteIP.IsLoopback() || r.Host != l.config.Listen || r.URL.IsAbs() || r.URL.Host != "" || r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery || p == "" {
		localError(w, p, 403)
		return
	}
	if r.Method != "POST" {
		localError(w, p, 405)
		return
	}
	token, e := localToken(r.Header, p)
	if e != nil {
		localError(w, p, 401)
		return
	}
	if len(r.Header.Values("Idempotency-Key")) != 1 || !validKey(r.Header.Get("Idempotency-Key")) {
		localError(w, p, 400)
		return
	}
	media, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if len(r.Header.Values("Content-Type")) != 1 || e != nil || media != "application/json" || params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") || r.Header.Get("Content-Encoding") != "" && r.Header.Get("Content-Encoding") != "identity" {
		localError(w, p, 415)
		return
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		localError(w, p, 503)
		return
	}
	l.active.Add(1)
	l.mu.Unlock()
	defer l.active.Done()
	select {
	case l.slots <- struct{}{}:
		defer func() { <-l.slots }()
	default:
		localError(w, p, 429)
		return
	}
	if _, e = l.store.authenticate(token); e != nil {
		localError(w, p, 401)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(l.config.WaitSeconds)*time.Second)
	defer cancel()
	stop := context.AfterFunc(l.life, cancel)
	defer stop()
	body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	defer clear(body)
	if e != nil || len(body) == 0 {
		localError(w, p, 413)
		return
	}
	var meta struct {
		Stream bool `json:"stream"`
	}
	_ = json.Unmarshal(body, &meta)
	sink := &localSink{w: w, stream: meta.Stream}
	e = l.store.Invoke(ctx, token, p, r.Header.Get("Idempotency-Key"), body, l.remote, sink)
	if e != nil && !sink.written {
		status := 503
		if errors.Is(e, ErrScope) {
			status = 400
		}
		localError(w, p, status)
	}
}

// RunLocal owns the actual loopback listener and closes it, active handlers and
// request writers before returning to the node's key/journal owner. No LAN,
// browser session, wildcard host, forwarding proxy or auto-download is opened.
func RunLocal(ctx context.Context, s *Store, remote Remote, c LocalConfig) error {
	l, e := NewLocal(s, remote, c)
	if e != nil {
		return e
	}
	defer l.cancel()
	owned, finish, e := s.own(ctx, "P11_LOCAL_LISTENER_1")
	if e != nil {
		return e
	}
	defer finish()
	listener, e := net.Listen("tcp", c.Listen)
	if e != nil {
		return ErrState
	}
	stopMaintenance := s.startSegmentMaintenance(owned)
	defer stopMaintenance()
	h := &http.Server{Handler: l, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 16384}
	done := make(chan error, 1)
	go func() { done <- h.Serve(listener) }()
	select {
	case e = <-done:
	case <-owned.Done():
		e = owned.Err()
		_ = listener.Close()
		_ = h.Close()
		<-done
	}
	_ = listener.Close()
	_ = h.Close()
	stopMaintenance()
	closeCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if l.Close(closeCtx) != nil {
		return ErrPending
	}
	if e != nil && !errors.Is(e, http.ErrServerClosed) && owned.Err() == nil {
		return ErrState
	}
	return nil
}
