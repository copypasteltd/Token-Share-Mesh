package api_test

// SOURCE_ONLY / NOT_RUN. Identity, disabled-host, CSRF and digest route bounds.
import (
	"net/http"
	"strings"
	"testing"
)

func TestHTTPManualInspectionAllRoutesRequireCurrentIdentity(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	for _, v := range []struct{ method, path string }{{"POST", "/rental-sessions/session_original/cleanup/inspections"}, {"GET", "/rental-sessions/session_original/cleanup/inspections"}, {"GET", "/rental-sessions/session_original/cleanup/inspection-sources"}, {"GET", "/admin/rental-cleanup-inspections/inspection_original"}, {"POST", "/admin/rental-cleanup-inspections/inspection_original/review"}, {"POST", "/admin/rental-cleanup-inspections/inspection_original/revoke"}, {"POST", "/admin/rental-cleanup-inspection-sources/" + strings.Repeat("0", 64) + "/revoke"}} {
		expectError(t, h.request(t, v.method, v.path, nil, http.Header{}), 401, "UNAUTHENTICATED")
	}
}
func TestHTTPManualInspectionDisabledHostNeverReturnsApprovedEvidence(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	s, _ := h.login(t, "MINIAPP")
	for _, path := range []string{"/rental-sessions/session_original/cleanup/inspections", "/rental-sessions/session_original/cleanup/inspection-sources", "/admin/rental-cleanup-inspections/inspection_original"} {
		expectError(t, h.request(t, "GET", path, nil, bearer(s.AccessToken)), 503, "UNAVAILABLE")
	}
	expectError(t, h.request(t, "POST", "/admin/rental-cleanup-inspection-sources/"+strings.Repeat("0", 64)+"/revoke", map[string]any{}, bearer(s.AccessToken)), 503, "UNAVAILABLE")
}
func TestHTTPManualInspectionWritesCannotBypassCookieCSRF(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	_, cookie := h.login(t, "WEB")
	for _, path := range []string{"/rental-sessions/session_original/cleanup/inspections", "/admin/rental-cleanup-inspections/inspection_original/review", "/admin/rental-cleanup-inspections/inspection_original/revoke", "/admin/rental-cleanup-inspection-sources/" + strings.Repeat("a", 64) + "/revoke"} {
		expectError(t, h.request(t, "POST", path, map[string]any{}, http.Header{}, cookie), 403, "FORBIDDEN")
	}
}
func TestHTTPManualInspectionQueryAndDigestAliasesRejected(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	s, _ := h.login(t, "MINIAPP")
	expectError(t, h.request(t, "GET", "/rental-sessions/session_original/cleanup/inspections?cursor=inspection_one&cursor=inspection_two", nil, bearer(s.AccessToken)), 400, "INVALID_REQUEST")
	for _, digest := range []string{strings.Repeat("A", 64), strings.Repeat("a", 63), strings.Repeat("a", 65)} {
		expectError(t, h.request(t, "POST", "/admin/rental-cleanup-inspection-sources/"+digest+"/revoke", map[string]any{}, bearer(s.AccessToken)), 404, "NOT_FOUND")
	}
}
