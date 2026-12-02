package api_test

// SOURCE_ONLY / NOT_RUN: route registration, authentication, current host and
// cookie CSRF boundaries. No synthetic route grants physical or financial proof.
import (
	"net/http"
	"p11.local/compute/shared/ids"
	"testing"
)

func TestHTTPRentalCleanupRoutesRequireCurrentIdentity(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	for _, test := range []struct{ method, path string }{{"POST", "/rental-sessions/session_original/cleanup"}, {"POST", "/rental-sessions/session_original/cleanup/confirm"}, {"GET", "/rental-sessions/session_original/cleanup"}, {"GET", "/runner/rental-sessions/session_original/cleanup-context"}} {
		expectError(t, h.request(t, test.method, test.path, nil, http.Header{}), 401, "UNAUTHENTICATED")
	}
}
func TestHTTPRentalCleanupMissingHostCannotFabricateReceipt(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	session, _ := h.login(t, "MINIAPP")
	headers := bearer(session.AccessToken)
	headers.Set("Idempotency-Key", ids.New("cleanup"))
	for _, test := range []struct{ method, path string }{{"POST", "/rental-sessions/session_original/cleanup"}, {"POST", "/rental-sessions/session_original/cleanup/confirm"}, {"GET", "/rental-sessions/session_original/cleanup"}, {"GET", "/runner/rental-sessions/session_original/cleanup-context"}} {
		expectError(t, h.request(t, test.method, test.path, map[string]any{}, headers), 503, "UNAVAILABLE")
	}
}
func TestHTTPRentalCleanupCookieWritesKeepCSRFProtection(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	_, cookie := h.login(t, "WEB")
	for _, path := range []string{"/rental-sessions/session_original/cleanup", "/rental-sessions/session_original/cleanup/confirm"} {
		expectError(t, h.request(t, "POST", path, map[string]any{}, http.Header{}, cookie), 403, "FORBIDDEN")
	}
}
func TestHTTPRentalCleanupRejectsQueryBeforeDisabledService(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	session, _ := h.login(t, "MINIAPP")
	for _, path := range []string{"/rental-sessions/session_original/cleanup?session_id=session_other", "/runner/rental-sessions/session_original/cleanup-context?generation=8"} {
		expectError(t, h.request(t, "GET", path, nil, bearer(session.AccessToken)), 400, "INVALID_REQUEST")
	}
}
