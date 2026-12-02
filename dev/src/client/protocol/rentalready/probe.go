package rentalready

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"time"

	"p11.local/compute/client/protocol/rentalaccess"
	"p11.local/compute/shared/ids"
)

const ProbePath = "/v1/p11/rental-preparation/probe"

// Target is owner-provisioned configuration, never a URL supplied in a network
// task or signed challenge. This profile supports literal loopback/private IPs;
// an independently approved relay must supply another separately named profile.
type Target struct {
	Base            string
	CertificateHash string
}

func (t Target) endpoint() (string, string, error) {
	u, e := url.Parse(t.Base)
	if e != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.RawFragment != "" || u.RawPath != "" || (u.Path != "" && u.Path != "/") {
		return "", "", ErrObservation
	}
	ip, e := netip.ParseAddr(u.Hostname())
	port, pe := strconv.Atoi(u.Port())
	pin, he := hex.DecodeString(t.CertificateHash)
	if e != nil || ip.Zone() != "" || ip.Is4In6() || ip.IsUnspecified() || ip.IsMulticast() || (!ip.IsPrivate() && !ip.IsLoopback()) || pe != nil || port < 1 || port > 65535 || strconv.Itoa(port) != u.Port() || he != nil || len(pin) != 32 || hex.EncodeToString(pin) != t.CertificateHash || u.Host != net.JoinHostPort(ip.String(), u.Port()) {
		return "", "", ErrObservation
	}
	return "https://" + u.Host + ProbePath, u.Host, nil
}
func (t Target) Validate() error { _, _, e := t.endpoint(); return e }

// Probe performs one actual TLS request. It has no configurable transport,
// proxy, redirect, Bearer, cookie, task content, network fallback or retry.
func Probe(ctx context.Context, t Target, s Source, key ed25519.PrivateKey, pins *rentalaccess.Verifier, c rentalaccess.ReadyChallenge, id string) (Bundle, error) {
	var result Bundle
	endpoint, address, e := t.endpoint()
	begin := time.Now().UTC().Truncate(time.Microsecond)
	if e != nil || ctx == nil || ctx.Err() != nil || pins == nil || !ids.Valid(id) || t.CertificateHash != s.CertificateHash || s.Matches(c, begin) != nil || pins.VerifyReadyChallenge(c, c.Scope, begin) != nil {
		return result, ErrObservation
	}
	public, pe := Public(s.PublicKey)
	if pe != nil || len(key) != ed25519.PrivateKeySize {
		return result, ErrObservation
	}
	derived := ed25519.NewKeyFromSeed(key.Seed())
	defer clear(derived)
	if !bytes.Equal(derived, key) || !bytes.Equal(public, derived.Public().(ed25519.PublicKey)) {
		return result, ErrObservation
	}
	expires, _ := rentalaccess.ReadyTimestamp(c.Expires)
	deadline := begin.Add(5 * time.Second)
	if expires.Before(deadline) {
		deadline = expires
	}
	life, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	config := &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) < 1 {
			return ErrObservation
		}
		leaf := state.PeerCertificates[0]
		sum := sha256.Sum256(leaf.Raw)
		now := time.Now()
		if hex.EncodeToString(sum[:]) != t.CertificateHash || now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) || leaf.VerifyHostname(mustTargetHost(address)) != nil {
			return ErrObservation
		}
		return nil
	}}
	transport := &http.Transport{Proxy: nil, TLSClientConfig: config, DisableKeepAlives: true, DisableCompression: true, ForceAttemptHTTP2: false, MaxResponseHeaderBytes: 8192, MaxConnsPerHost: 1, TLSHandshakeTimeout: 2 * time.Second, ResponseHeaderTimeout: 2 * time.Second,
		DialContext: func(ctx context.Context, network, target string) (net.Conn, error) {
			if network != "tcp" || target != address {
				return nil, ErrObservation
			}
			return (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: -1}).DialContext(ctx, "tcp", address)
		}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return ErrObservation }}
	raw, e := json.Marshal(c)
	if e != nil || len(raw) > rentalaccess.MaximumReadyBytes {
		return result, ErrObservation
	}
	// Hide GetBody so net/http cannot retry this POST after a connection failure.
	request, e := http.NewRequestWithContext(life, http.MethodPost, endpoint, io.NopCloser(bytes.NewReader(raw)))
	if e != nil {
		return result, ErrObservation
	}
	request.ContentLength = int64(len(raw))
	request.Header.Set("Content-Type", "application/json")
	response, e := client.Do(request)
	if e != nil {
		return result, ErrObservation
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.TLS == nil || len(response.Header.Values("Content-Type")) != 1 || response.Header.Get("Content-Type") != "application/json" || response.Header.Get("Content-Encoding") != "" || response.ContentLength > rentalaccess.MaximumReadyBytes {
		return result, ErrObservation
	}
	replyRaw, e := io.ReadAll(io.LimitReader(response.Body, rentalaccess.MaximumReadyBytes+1))
	if e != nil || len(replyRaw) > rentalaccess.MaximumReadyBytes || life.Err() != nil {
		return result, ErrObservation
	}
	defer clear(replyRaw)
	reply, e := rentalaccess.DecodeReadyReply(replyRaw)
	if e != nil {
		return result, ErrObservation
	}
	end := time.Now().UTC().Truncate(time.Microsecond)
	return Sign(s, key, id, c, reply, begin, end)
}
func mustTargetHost(address string) string { host, _, _ := net.SplitHostPort(address); return host }
