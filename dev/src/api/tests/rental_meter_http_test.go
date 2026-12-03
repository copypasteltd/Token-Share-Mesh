package api_test

// CODE_FIRST / NOT_RUN. HTTP auth boundaries, not independent time/funds proof.
import (
	"net/http"
	"testing"
)

func TestHTTPCompleteHourlyMeterControlsRequireIdentityAndConfiguredHost(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	routes := []struct{ method, path string }{{"POST", "/rental-sessions/session_original/meter-calculations"}, {"GET", "/rental-sessions/session_original/statement"}, {"GET", "/rental-sessions/session_original/meter-calculations/calculation_original"}, {"GET", "/rental-sessions/session_original/meter-calculations/calculation_original/items"}, {"POST", "/rental-sessions/session_original/meter-decision"}}
	for _, route := range routes {
		expectError(t, h.request(t, route.method, route.path, nil, http.Header{}), 401, "UNAUTHENTICATED")
	}
	session, _ := h.login(t, "MINIAPP")
	for _, route := range routes {
		expectError(t, h.request(t, route.method, route.path, nil, bearer(session.AccessToken)), 503, "UNAVAILABLE")
	}
}
func TestHTTPCompleteHourlyMeterCookieWritesRequireOriginAndCSRF(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	_, cookie := h.login(t, "WEB")
	for _, path := range []string{"/rental-sessions/session_original/meter-calculations", "/rental-sessions/session_original/meter-decision"} {
		expectError(t, h.request(t, "POST", path, map[string]any{}, http.Header{}, cookie), 403, "FORBIDDEN")
	}
}
func TestHTTPCompleteHourlyMeterRejectsAmbiguousAndMoneyOverrideQueries(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	session, _ := h.login(t, "MINIAPP")
	for _, path := range []string{"/rental-sessions/session_original/meter-calculations/calculation_original/items?after_sequence=1&after_sequence=2", "/rental-sessions/session_original/meter-calculations/calculation_original/items?charge_fen=0", "/rental-sessions/session_original/statement?paid=true"} {
		expectError(t, h.request(t, "GET", path, nil, bearer(session.AccessToken)), 400, "INVALID_REQUEST")
	}
}
