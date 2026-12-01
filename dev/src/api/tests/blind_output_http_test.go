package api_test

// SOURCE_ONLY. These route/identity/CSRF definitions have not been executed.
import (
	"net/http"
	"p11.local/compute/shared/ids"
	"testing"
)

func TestHTTPBlindOutputCannotReserveWithoutExplicitExecutionIssuer(t *testing.T) {
	h := blindHarness(t)
	view, cookie := h.login(t, "WEB")
	headers := endpointBrowserHeaders(h, view)
	if r := h.request(t, "POST", "/blind-calls/"+ids.New("call")+"/delivery", struct{}{}, headers, cookie); r.status != 503 {
		t.Fatal("unconfigured output issuer", r.status)
	}
}
func TestHTTPBlindOutputReadAndReceiptRequireCurrentOriginalCredentials(t *testing.T) {
	h := blindHarness(t)
	path := "/blind-calls/" + ids.New("call") + "/delivery"
	if r := h.request(t, "GET", path, nil, nil, nil); r.status != 401 {
		t.Fatal("anonymous output metadata", r.status)
	}
	if r := h.request(t, "POST", path+"/receipt", struct{}{}, nil, nil); r.status != 401 {
		t.Fatal("anonymous private-read claim", r.status)
	}
}
func TestHTTPBlindReadReceiptRequiresOriginalCSRFAndRejectsQueryChannels(t *testing.T) {
	h := blindHarness(t)
	view, cookie := h.login(t, "WEB")
	headers := endpointBrowserHeaders(h, view)
	headers.Del("X-CSRF-Token")
	path := "/blind-calls/" + ids.New("call") + "/delivery"
	if r := h.request(t, "POST", path+"/receipt", struct{}{}, headers, cookie); r.status != 403 {
		t.Fatal("read-claim CSRF bypass", r.status)
	}
	if r := h.request(t, "GET", path+"?prompt=private", nil, http.Header{"Origin": []string{h.origin}}, cookie); r.status != 400 {
		t.Fatal("private query accepted", r.status)
	}
}
