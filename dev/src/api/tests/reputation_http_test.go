package api_test

// SOURCE_ONLY: native HTTP fixture definitions, uncompiled/unexecuted.
import (
	"net/http"
	controlhttp "p11.local/compute/api/internal/http"
	"p11.local/compute/internal/reputation"
	"p11.local/compute/shared/ids"
	"testing"
)

func reputationHarness(t *testing.T) *harness {
	return newHarnessConfigured(t, 2000, 2000, func(c *controlhttp.Config) { c.Reputation = &reputation.Service{DB: c.Sessions.DB} }, nil)
}
func TestHTTPReputationRoutesRequireAuthenticatedAccount(t *testing.T) {
	h := reputationHarness(t)
	for _, path := range []string{"/orders/order_original/reviews", "/reviews/review_original", "/sellers/seller_original/reputation", "/support/reviews", "/reviews/review_original/history"} {
		expectError(t, h.request(t, http.MethodGet, path, nil, http.Header{}), 401, "UNAUTHENTICATED")
	}
}
func TestHTTPReviewUnavailableServiceNeverReturnsInventedScore(t *testing.T) {
	h := newHarness(t, 1000, 1000)
	s, _ := h.login(t, "MINIAPP")
	headers := bearer(s.AccessToken)
	expectError(t, h.request(t, http.MethodGet, "/sellers/seller_original/reputation", nil, headers), 503, "UNAVAILABLE")
}
func TestHTTPReviewMutationPreservesCookieCsrfBoundary(t *testing.T) {
	h := reputationHarness(t)
	_, cookie := h.login(t, "WEB")
	for _, path := range []string{"/orders/order_original/reviews", "/reviews/review_original/appeals", "/support/reviews/review_original/decisions"} {
		expectError(t, h.request(t, http.MethodPost, path, map[string]any{}, http.Header{}, cookie), 403, "FORBIDDEN")
	}
}
func TestHTTPReviewStrictBodyRejectsSecretsAmountsAndBuyerSuppliedAuthority(t *testing.T) {
	h := reputationHarness(t)
	s, _ := h.login(t, "MINIAPP")
	headers := bearer(s.AccessToken)
	headers.Set("Idempotency-Key", ids.New("reviewkey"))
	for _, field := range []string{"prompt", "content_key", "payout_fen", "approved", "seller_id"} {
		body := map[string]any{"expected_order_version": 1, "rating": 4, "comment": "服务体验", "visibility_consent_version": reputation.Consent, "dimensions": map[string]int{"reliability": 4, "communication": 4, "description_accuracy": 4}, "relationship_declared": false, field: "private-marker"}
		expectError(t, h.request(t, http.MethodPost, "/orders/order_original/reviews", body, headers), 400, "INVALID_REQUEST")
	}
}
func TestHTTPReputationPaginationRejectsUnknownDuplicateAndNoncanonicalQueries(t *testing.T) {
	h := reputationHarness(t)
	s, _ := h.login(t, "MINIAPP")
	for _, query := range []string{"?limit=20&private=marker", "?limit=20&limit=2", "?limit=020", "?cursor=private%20marker", "?limit=51"} {
		expectError(t, h.request(t, http.MethodGet, "/sellers/seller_original/reputation"+query, nil, bearer(s.AccessToken)), 400, "INVALID_REQUEST")
	}
}
func TestHTTPBuyerCannotEnterIndependentReviewModerationQueue(t *testing.T) {
	h := reputationHarness(t)
	s, _ := h.login(t, "MINIAPP")
	expectError(t, h.request(t, http.MethodGet, "/support/reviews", nil, bearer(s.AccessToken)), 403, "FORBIDDEN")
}
