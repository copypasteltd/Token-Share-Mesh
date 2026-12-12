package api_test

// CODE_FIRST/NOT_RUN. HTTP permissions and query bounds, not physical proof.
import (
	"net/http"
	"testing"
)

func TestHTTPGapControlsRequireIdentityAndConfiguredOriginalHost(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	routes := []struct{ method, path string }{{"GET", "/rental-sessions/session_original/gaps"}, {"POST", "/rental-sessions/session_original/gap-verifications"}, {"GET", "/rental-sessions/session_original/gap-verifications/verification_original"}, {"GET", "/rental-sessions/session_original/gap-verifications"}, {"POST", "/admin/rental-gap-verifications/verification_original/review"}, {"POST", "/admin/rental-gap-verifications/verification_original/revoke"}, {"GET", "/rental-sessions/session_original/meter-calculations/calculation_original/gaps"}}
	for _, r := range routes {
		expectError(t, h.request(t, r.method, r.path, nil, http.Header{}), 401, "UNAUTHENTICATED")
	}
	session, _ := h.login(t, "MINIAPP")
	for _, r := range routes {
		expectError(t, h.request(t, r.method, r.path, nil, bearer(session.AccessToken)), 503, "UNAVAILABLE")
	}
}
func TestHTTPGapCookieWritesRequireOriginalOriginAndCSRF(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	_, cookie := h.login(t, "WEB")
	for _, path := range []string{"/rental-sessions/session_original/gap-verifications", "/admin/rental-gap-verifications/verification_original/review", "/admin/rental-gap-verifications/verification_original/revoke"} {
		expectError(t, h.request(t, "POST", path, map[string]any{}, http.Header{}, cookie), 403, "FORBIDDEN")
	}
}
func TestHTTPGapQueryRejectsAmbiguousCursorAndAmountOverride(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	session, _ := h.login(t, "MINIAPP")
	for _, path := range []string{"/rental-sessions/session_original/gaps?after_sequence=0&after_sequence=1", "/rental-sessions/session_original/gap-verifications?cursor=a&cursor=b", "/rental-sessions/session_original/meter-calculations/calculation_original/gaps?charge_fen=0"} {
		expectError(t, h.request(t, "GET", path, nil, bearer(session.AccessToken)), 400, "INVALID_REQUEST")
	}
}
