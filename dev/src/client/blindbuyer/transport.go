package blindbuyer

import (
	"bytes"
	"context"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/canonicaljson"
	"p11.local/compute/shared/ids"
	"strings"
	"sync"
	"time"
)

type Reply struct {
	Status int
	Body   []byte
}
type Remote interface {
	Do(context.Context, string, string, string, []byte) (Reply, error)
}

// Auth is ephemeral explicit account authorization, supplied only at startup.
// WEB retains the platform's same-origin CSRF rules; MINIAPP retains its native
// bearer rule. Neither account secret is accepted as a local SDK credential.
type Auth struct {
	ClientType string `json:"client_type"`
	Token      string `json:"token"`
	Origin     string `json:"origin,omitempty"`
	CSRF       string `json:"csrf_token,omitempty"`
}
type AccountClient struct {
	mu     sync.RWMutex
	base   *url.URL
	http   *http.Client
	auth   Auth
	closed bool
}

func NewAccountClient(base string, a Auth) (*AccountClient, error) {
	u, e := url.Parse(base)
	if e != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, ErrScope
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback())) {
		return nil, ErrScope
	}
	if len(a.Token) < 16 || len(a.Token) > 4096 || !credentialOctets(a.Token) || strings.HasPrefix(a.Token, "p11k.") || strings.HasPrefix(a.Token, "p11d.") || strings.HasPrefix(a.Token, "p11b.") {
		return nil, ErrScope
	}
	switch a.ClientType {
	case "MINIAPP":
		if a.Origin != "" || a.CSRF != "" {
			return nil, ErrScope
		}
	case "WEB":
		o, e := url.Parse(a.Origin)
		if e != nil || o.Host == "" || o.User != nil || o.Path != "" || o.RawQuery != "" || o.Fragment != "" || (o.Scheme != "https" && o.Scheme != "http") || len(a.CSRF) < 16 || len(a.CSRF) > 256 || strings.ContainsAny(a.CSRF, " \t\r\n\x00") {
			return nil, ErrScope
		}
	default:
		return nil, ErrScope
	}
	t := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 5 * time.Second, MaxResponseHeaderBytes: 16384, MaxConnsPerHost: 4, MaxIdleConnsPerHost: 4, IdleConnTimeout: 15 * time.Second, DisableCompression: true}
	return &AccountClient{base: u, auth: a, http: &http.Client{Transport: t, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func credentialOctets(value string) bool {
	for _, b := range []byte(value) {
		if b < 33 || b > 126 || b == '"' || b == ',' || b == ';' || b == '\\' {
			return false
		}
	}
	return true
}
func validKey(key string) bool {
	if len(key) < 8 || len(key) > 128 {
		return false
	}
	for _, b := range []byte(key) {
		if b < 33 || b > 126 {
			return false
		}
	}
	return true
}
func allowedPath(method, path string) bool {
	parts := strings.Split(strings.TrimPrefix(path, "/v1/p11/"), "/")
	if !strings.HasPrefix(path, "/v1/p11/") || strings.ContainsAny(path, "?%#\\") || strings.Contains(path, "//") {
		return false
	}
	if len(parts) == 3 && parts[0] == "orders" && ids.Valid(parts[1]) && parts[2] == "blind-calls" {
		return method == "POST"
	}
	if len(parts) < 2 || parts[0] != "blind-calls" || !ids.Valid(parts[1]) {
		return false
	}
	if len(parts) == 2 {
		return method == "GET"
	}
	if len(parts) == 3 && (parts[2] == "execution" || parts[2] == "delivery") {
		return method == "GET" || method == "POST"
	}
	if len(parts) == 4 && parts[2] == "delivery" && parts[3] == "receipt" {
		return method == "POST"
	}
	if len(parts) == 4 && parts[2] == "execution" && parts[3] == "evidence" {
		return method == "GET"
	}
	if len(parts) >= 4 && parts[2] == "objects" && ids.Valid(parts[3]) {
		if len(parts) == 4 {
			return method == "GET"
		}
		if len(parts) == 5 && (parts[4] == "begin" || parts[4] == "seal") {
			return method == "POST"
		}
		if len(parts) == 6 && parts[4] == "chunks" {
			n, ok := decimalIndex(parts[5])
			return ok && n >= 0 && n < blindwire.MaximumChunks && (method == "GET" || method == "POST")
		}
	}
	return false
}
func (c *AccountClient) Do(ctx context.Context, method, path, key string, body []byte) (Reply, error) {
	var out Reply
	if ctx == nil || !allowedPath(method, path) || len(body) > 65536 || method == "GET" && (len(body) != 0 || key != "") || method == "POST" && !validKey(key) {
		return out, ErrScope
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return out, ErrClosed
	}
	owned, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(owned, method, c.base.String()+path, bytes.NewReader(body))
	if e != nil {
		return out, ErrScope
	}
	req.Header.Set("Accept", "application/json")
	if method == "POST" {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
	}
	if c.auth.ClientType == "MINIAPP" {
		req.Header.Set("Authorization", "Bearer "+c.auth.Token)
	} else {
		name := "__Host-p11_session"
		if c.base.Scheme == "http" {
			name = "p11_session_dev"
		}
		req.AddCookie(&http.Cookie{Name: name, Value: c.auth.Token})
		req.Header.Set("Origin", c.auth.Origin)
		if method != "GET" {
			req.Header.Set("X-CSRF-Token", c.auth.CSRF)
		}
	}
	res, e := c.http.Do(req)
	if e != nil {
		return out, ErrPending
	}
	defer res.Body.Close()
	media, _, me := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if me != nil || media != "application/json" || res.Header.Get("Content-Encoding") != "" && res.Header.Get("Content-Encoding") != "identity" {
		return out, ErrPending
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, 65537))
	if e != nil || len(raw) > 65536 {
		clear(raw)
		return out, ErrPending
	}
	out.Status = res.StatusCode
	out.Body = raw
	return out, nil
}
func (c *AccountClient) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	c.http.CloseIdleConnections()
	c.auth = Auth{}
}
func request(ctx context.Context, remote Remote, method, path, key string, body any, out any) error {
	if remote == nil {
		return ErrScope
	}
	var raw []byte
	var e error
	if method != "GET" {
		raw, e = canonicaljson.Encode(body, 65536)
		if e != nil {
			return ErrScope
		}
		defer clear(raw)
	}
	reply, e := remote.Do(ctx, method, path, key, raw)
	defer clear(reply.Body)
	if e != nil {
		return e
	}
	if reply.Status != 200 && reply.Status != 201 {
		if reply.Status == 404 || reply.Status == 409 || reply.Status == 429 || reply.Status >= 500 {
			return ErrPending
		}
		return ErrScope
	}
	if canonicaljson.DecodeExact(reply.Body, out, 65536) != nil {
		return ErrScope
	}
	return nil
}
