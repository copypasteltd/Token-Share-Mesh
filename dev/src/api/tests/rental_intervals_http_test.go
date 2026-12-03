package api_test

// CODE_FIRST / NOT_RUN. This exercises access/disabled-host boundaries only;
// separate native-SQL fixtures cover actual independent archive transactions.
import (
	"net/http"
	"strings"
	"testing"
)

func TestHTTPIndependentIntervalControlsRequireIdentityAndConfiguredHost(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	digest := strings.Repeat("a", 64)
	routes := []struct{ method, path string }{{"POST", "/rental-sessions/rental_original/interval-meter-sources/applications"}, {"GET", "/rental-sessions/rental_original/interval-meter-sources/" + digest}, {"GET", "/rental-sessions/rental_original/interval-meter-sources"}, {"POST", "/admin/rental-interval-meter-sources/" + digest + "/review"}, {"POST", "/admin/rental-interval-meter-sources/" + digest + "/revoke"}, {"POST", "/rental-sessions/rental_original/interval-verifications"}, {"GET", "/rental-sessions/rental_original/interval-verifications/verification_original"}, {"GET", "/rental-sessions/rental_original/interval-verifications"}, {"POST", "/admin/rental-interval-verifications/verification_original/review"}, {"POST", "/admin/rental-interval-verifications/verification_original/revoke"}, {"GET", "/rental-sessions/rental_original/verified-availability"}}
	for _, r := range routes {
		expectError(t, h.request(t, r.method, r.path, nil, http.Header{}), 401, "UNAUTHENTICATED")
	}
	session, _ := h.login(t, "MINIAPP")
	for _, r := range routes {
		expectError(t, h.request(t, r.method, r.path, nil, bearer(session.AccessToken)), 503, "UNAVAILABLE")
	}
}
func TestHTTPIndependentIntervalWritesRequireBrowserOriginAndCSRF(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	_, cookie := h.login(t, "WEB")
	for _, path := range []string{"/rental-sessions/rental_original/interval-meter-sources/applications", "/rental-sessions/rental_original/interval-verifications", "/admin/rental-interval-verifications/verification_original/review", "/admin/rental-interval-meter-sources/" + strings.Repeat("b", 64) + "/revoke"} {
		expectError(t, h.request(t, "POST", path, map[string]any{}, http.Header{}, cookie), 403, "FORBIDDEN")
	}
}
func TestHTTPIndependentDurationAndVerificationQueriesRejectAmbiguity(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	session, _ := h.login(t, "MINIAPP")
	for _, path := range []string{"/rental-sessions/rental_original/verified-availability?after_sequence=1&after_sequence=2", "/rental-sessions/rental_original/verified-availability?through_sequence=2&through_sequence=3", "/rental-sessions/rental_original/verified-availability?accepted=true", "/rental-sessions/rental_original/interval-verifications?cursor=one&cursor=two", "/rental-sessions/rental_original/interval-verifications?billable=true"} {
		expectError(t, h.request(t, "GET", path, nil, bearer(session.AccessToken)), 400, "INVALID_REQUEST")
	}
}
