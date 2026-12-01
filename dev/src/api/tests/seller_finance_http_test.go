package api_test

// SOURCE_ONLY: HTTP registration/authentication/disabled-capability boundaries.
import (
	"net/http"
	"p11.local/compute/shared/ids"
	"testing"
)

func TestHTTPSellerFinanceAllReadsRequireCurrentAccount(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	for _, path := range []string{"/seller/settlements", "/settlements/settlement_original", "/admin/settlement-batches", "/admin/settlement-batches/batch_original", "/orders/order_original/seller-finance", "/admin/settlement-routes?order_id=order_original", "/settlement-batches/batch_original/history", "/settlement-batches/batch_original/items", "/settlement-batches/batch_original/issues"} {
		expectError(t, h.request(t, http.MethodGet, path, nil, http.Header{}), 401, "UNAUTHENTICATED")
	}
}
func TestHTTPSellerFinanceUnconfiguredHostDoesNotInventZeroIncomeOrCredit(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	s, _ := h.login(t, "MINIAPP")
	for _, path := range []string{"/seller/settlements", "/settlements/settlement_original", "/orders/order_original/seller-finance", "/admin/settlement-batches"} {
		expectError(t, h.request(t, http.MethodGet, path, nil, bearer(s.AccessToken)), 503, "UNAVAILABLE")
	}
}
func TestHTTPSellerFinanceWritesPreserveCookieCsrfIncludingQuery(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	_, cookie := h.login(t, "WEB")
	for _, path := range []string{"/orders/order_original/finance-close", "/admin/settlement-batches", "/admin/settlement-batches/batch_original/approve", "/admin/settlement-batches/batch_original/submit", "/admin/settlement-batches/batch_original/query"} {
		expectError(t, h.request(t, http.MethodPost, path, map[string]any{}, http.Header{}, cookie), 403, "FORBIDDEN")
	}
}
func TestHTTPSellerFinanceDisabledSubmissionCannotBecomeOrdinaryTransfer(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	s, _ := h.login(t, "MINIAPP")
	headers := bearer(s.AccessToken)
	headers.Set("Idempotency-Key", ids.New("finance"))
	expectError(t, h.request(t, http.MethodPost, "/admin/settlement-batches/batch_original/submit", map[string]any{"expected_version": 1, "payee": "2088000000000001", "amount_fen": 500}, headers), 503, "UNAVAILABLE")
}
