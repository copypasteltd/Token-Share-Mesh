package api_test

import (
	"net/http"
	controlhttp "p11.local/compute/api/internal/http"
	"p11.local/compute/internal/blindtransfer"
	"p11.local/compute/shared/ids"
	"testing"
)

func TestHTTPBlindExecutionRemainsExplicitlyUnconfiguredByDefault(t *testing.T) {
	h := blindHarness(t)
	view, cookie := h.login(t, "WEB")
	headers := endpointBrowserHeaders(h, view)
	r := h.request(t, "POST", "/blind-calls/"+ids.New("call")+"/execution", struct{}{}, headers, cookie)
	if r.status != 503 {
		t.Fatal("E2E issuer enabled without explicit owner configuration", r.status)
	}
}
func TestHTTPBlindExecutionNeverUsesAnonymousOrUnprotectedWrite(t *testing.T) {
	h := newHarnessConfigured(t, 2000, 2000, func(c *controlhttp.Config) {
		c.BlindTransfer = &blindtransfer.Service{DB: db, PaymentEnvironment: "SANDBOX"}
	}, nil)
	if r := h.request(t, "POST", "/runner/blind-leases/claim", struct{}{}, nil, nil); r.status != 401 {
		t.Fatal("anonymous private execution claim", r.status)
	}
	view, cookie := h.login(t, "WEB")
	headers := endpointBrowserHeaders(h, view)
	headers.Del("X-CSRF-Token")
	if r := h.request(t, "POST", "/blind-calls/"+ids.New("call")+"/execution", struct{}{}, headers, cookie); r.status != 403 {
		t.Fatal("execution issuer bypassed CSRF", r.status)
	}
}
func TestHTTPBlindReportIsSeparateFromPlaintextProgressPath(t *testing.T) {
	h := blindHarness(t)
	_, cookie := h.login(t, "WEB")
	headers := http.Header{"Origin": []string{h.origin}}
	path := "/runner/blind-leases/" + ids.New("lease") + "/reports"
	if r := h.request(t, "GET", path, nil, headers, cookie); r.status != 405 {
		t.Fatal("E2E report exposed as unprotected read", r.status)
	}
}
