package api_test

// SOURCE_ONLY; native HTTP/SQL definitions are not run in CODE_FIRST.
import (
	"net/http"
	controlhttp "p11.local/compute/api/internal/http"
	"p11.local/compute/internal/blindtransfer"
	"p11.local/compute/shared/blindwire"
	"p11.local/compute/shared/ids"
	"testing"
)

func blindHarness(t *testing.T) *harness {
	return newHarnessConfigured(t, 2000, 2000, func(c *controlhttp.Config) {
		c.BlindTransfer = &blindtransfer.Service{DB: db, PaymentEnvironment: "SANDBOX"}
	}, nil)
}
func TestHTTPBlindTransportRequiresRealSessionBeforeOriginalMetadata(t *testing.T) {
	h := blindHarness(t)
	r := h.request(t, "GET", "/blind-calls/"+ids.New("call"), nil, nil, nil)
	if r.status != 401 {
		t.Fatal("unauthenticated original metadata", r.status)
	}
}
func TestHTTPBlindMutationRequiresCSRFAndOriginalRequestKey(t *testing.T) {
	h := blindHarness(t)
	view, cookie := h.login(t, "WEB")
	headers := endpointBrowserHeaders(h, view)
	in := blindwire.Prepare{ClientCall: ids.New("call"), BuyerRecipient: ids.New("buyer_key"), SellerRecipient: ids.New("seller_key")}
	headers.Del("X-CSRF-Token")
	if r := h.request(t, "POST", "/orders/"+ids.New("order")+"/blind-calls", in, headers, cookie); r.status != 403 {
		t.Fatal("CSRF bypass", r.status)
	}
	headers.Set("X-CSRF-Token", view.CSRF)
	headers.Del("Idempotency-Key")
	if r := h.request(t, "POST", "/orders/"+ids.New("order")+"/blind-calls", in, headers, cookie); r.status != 400 {
		t.Fatal("original mutation key omitted", r.status)
	}
}
func TestHTTPBlindCipherChunkPathHasIndependentBoundAndNoQuery(t *testing.T) {
	h := blindHarness(t)
	_, cookie := h.login(t, "WEB")
	headers := http.Header{"Origin": []string{h.origin}}
	path := "/blind-calls/" + ids.New("call") + "/objects/" + ids.New("object") + "/chunks/"
	for _, index := range []string{"2112", "0001", "-1"} {
		if r := h.request(t, "GET", path+index, nil, headers, cookie); r.status != 404 {
			t.Fatal("noncanonical cipher path", index, r.status)
		}
	}
	if r := h.request(t, "GET", path+"2111?plaintext=true", nil, headers, cookie); r.status != 400 {
		t.Fatal("extra plaintext query accepted", r.status)
	}
}
