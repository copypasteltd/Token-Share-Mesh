package api_test

// SOURCE_ONLY / NOT_RUN: current identity/CSRF/disabled-host/route boundaries.
import (
	"net/http"
	"strings"
	"testing"
)

func TestHTTPReadinessObservationAllControlsRequireIdentity(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	for _, v := range []struct{ method, path string }{{"POST", "/rental-sessions/session_original/readiness/challenges"}, {"POST", "/rental-sessions/session_original/readiness/observations"}, {"GET", "/rental-sessions/session_original/readiness/observations"}, {"GET", "/rental-sessions/session_original/readiness/observations/observation_original"}, {"GET", "/rental-sessions/session_original/readiness/sources"}, {"POST", "/admin/rental-readiness-observations/observation_original/review"}, {"POST", "/admin/rental-readiness-observations/observation_original/revoke"}, {"POST", "/admin/rental-readiness-sources/" + strings.Repeat("0", 64) + "/revoke"}} {
		expectError(t, h.request(t, v.method, v.path, nil, http.Header{}), 401, "UNAUTHENTICATED")
	}
}
func TestHTTPReadinessDisabledHostDoesNotManufactureApprovedProbe(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	s, _ := h.login(t, "MINIAPP")
	for _, p := range []string{"/rental-sessions/session_original/readiness/observations", "/rental-sessions/session_original/readiness/observations/observation_original", "/rental-sessions/session_original/readiness/sources"} {
		expectError(t, h.request(t, "GET", p, nil, bearer(s.AccessToken)), 503, "UNAVAILABLE")
	}
	expectError(t, h.request(t, "POST", "/rental-sessions/session_original/readiness/challenges", map[string]any{}, bearer(s.AccessToken)), 503, "UNAVAILABLE")
}
func TestHTTPReadinessCookieWritesStillRequireExactCSRF(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	_, cookie := h.login(t, "WEB")
	for _, p := range []string{"/rental-sessions/session_original/readiness/challenges", "/rental-sessions/session_original/readiness/observations", "/admin/rental-readiness-observations/observation_original/review", "/admin/rental-readiness-observations/observation_original/revoke", "/admin/rental-readiness-sources/" + strings.Repeat("a", 64) + "/revoke"} {
		expectError(t, h.request(t, "POST", p, map[string]any{}, http.Header{}, cookie), 403, "FORBIDDEN")
	}
}
func TestHTTPReadinessCursorAndSourceDigestAliasesRejected(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	s, _ := h.login(t, "MINIAPP")
	expectError(t, h.request(t, "GET", "/rental-sessions/session_original/readiness/observations?cursor=observation_one&cursor=observation_two", nil, bearer(s.AccessToken)), 400, "INVALID_REQUEST")
	for _, digest := range []string{strings.Repeat("A", 64), strings.Repeat("a", 63), strings.Repeat("a", 65)} {
		expectError(t, h.request(t, "POST", "/admin/rental-readiness-sources/"+digest+"/revoke", map[string]any{}, bearer(s.AccessToken)), 404, "NOT_FOUND")
	}
}
