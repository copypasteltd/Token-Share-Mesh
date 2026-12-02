package api_test

// CODE_FIRST / NOT_RUN. Signed candidate controls are never billable authority.
import (
	"net/http"
	"testing"
)

func TestHTTPAvailabilityCandidateControlsRequireIdentityAndDisabledHostFailsClosed(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	for _, r := range []struct{ method, path string }{{"POST", "/rental-sessions/session_original/availability"}, {"GET", "/rental-sessions/session_original/availability"}, {"GET", "/rental-sessions/session_original/availability/interval_original"}} {
		expectError(t, h.request(t, r.method, r.path, nil, http.Header{}), 401, "UNAUTHENTICATED")
	}
	session, _ := h.login(t, "MINIAPP")
	for _, path := range []string{"/rental-sessions/session_original/availability", "/rental-sessions/session_original/availability/interval_original"} {
		expectError(t, h.request(t, "GET", path, nil, bearer(session.AccessToken)), 503, "UNAVAILABLE")
	}
}
func TestHTTPAvailabilityCandidateWriteStillRequiresBrowserOriginCSRF(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	_, cookie := h.login(t, "WEB")
	expectError(t, h.request(t, "POST", "/rental-sessions/session_original/availability", map[string]any{}, http.Header{}, cookie), 403, "FORBIDDEN")
}
func TestHTTPAvailabilityCandidateRejectsAmbiguousCursorBeforeService(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	session, _ := h.login(t, "MINIAPP")
	for _, query := range []string{"?after_sequence=1&after_sequence=2", "?cursor=other", "?after_sequence=1&include_billable=true"} {
		expectError(t, h.request(t, "GET", "/rental-sessions/session_original/availability"+query, nil, bearer(session.AccessToken)), 400, "INVALID_REQUEST")
	}
}
