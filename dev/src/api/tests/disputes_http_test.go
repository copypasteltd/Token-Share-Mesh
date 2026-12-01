package api_test

// SOURCE_ONLY: HTTP boundary definitions, not compiled/executed.
import (
	"bytes"
	"net/http"
	controlhttp "p11.local/compute/api/internal/http"
	"p11.local/compute/internal/disputes"
	"p11.local/compute/shared/ids"
	"testing"
)

func disputesHarness(t *testing.T) *harness {
	return newHarnessConfigured(t, 2000, 2000, func(c *controlhttp.Config) {
		s, e := disputes.New(disputes.Config{DB: c.Sessions.DB, Policy: disputes.Policy{Profile: disputes.PolicyProfile, ID: "policy_fixture", Evidence: "evidence_fixture", OpenSeconds: 86400, ResponseSeconds: 3600, DecisionSeconds: 7200, AppealSeconds: 3600, HoldSeconds: 7200, OrderHoldSeconds: 14400, AppealRounds: 2, CopyTTLSeconds: 900}, ActiveCopyKey: "copykey_fixture", CopyKeys: map[string][]byte{"copykey_fixture": bytes.Repeat([]byte{22}, 32)}})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(s.Close)
		c.Disputes = s
	}, nil)
}
func TestHTTPOriginalDisputeReadsRequireCurrentAuthenticatedAccount(t *testing.T) {
	h := disputesHarness(t)
	for _, path := range []string{"/dispute-policy", "/orders/order_original/disputes", "/disputes/dispute_original", "/disputes/dispute_original/history", "/disputes/dispute_original/copies/copy_original/content", "/admin/disputes"} {
		expectError(t, h.request(t, http.MethodGet, path, nil, http.Header{}), 401, "UNAUTHENTICATED")
	}
}
func TestHTTPDisputeAbsentPolicyServiceReturnsUnavailable(t *testing.T) {
	h := newHarness(t, 2000, 2000)
	s, _ := h.login(t, "MINIAPP")
	expectError(t, h.request(t, http.MethodGet, "/dispute-policy", nil, bearer(s.AccessToken)), 503, "UNAVAILABLE")
}
func TestHTTPDisputeAllWritesIncludingReadOnlyRecoveryPreserveCookieCsrf(t *testing.T) {
	h := disputesHarness(t)
	_, cookie := h.login(t, "WEB")
	for _, path := range []string{"/disputes", "/disputes/dispute_original/statements", "/disputes/dispute_original/appeals", "/disputes/dispute_original/copies", "/disputes/dispute_original/copy-recoveries", "/disputes/dispute_original/copy-abandonments", "/admin/disputes/dispute_original/claim", "/admin/disputes/dispute_original/decisions"} {
		expectError(t, h.request(t, http.MethodPost, path, map[string]any{}, http.Header{}, cookie), 403, "FORBIDDEN")
	}
}
func TestHTTPDisputeRequestCannotSubmitContentKeysOrPretendFinancialAuthority(t *testing.T) {
	h := disputesHarness(t)
	s, _ := h.login(t, "MINIAPP")
	headers := bearer(s.AccessToken)
	headers.Set("Idempotency-Key", ids.New("disputekey"))
	for _, field := range []string{"prompt", "result", "content_key", "seller_id", "financial_authorization", "refund_fen"} {
		body := map[string]any{"order_id": "order_original", "expected_order_version": 1, "policy_id": "policy_fixture", "reason_code": "PRIVACY_OR_ACCESS", "statement": "请核对原合同", "visibility_consent_version": disputes.StatementConsent, "requested_resolution": "EXPLANATION", field: "PRIVATE_MARKER"}
		expectError(t, h.request(t, http.MethodPost, "/disputes", body, headers), 400, "INVALID_REQUEST")
	}
}
func TestHTTPDisputePaginationRejectsDuplicateUnknownAndNoncanonicalValues(t *testing.T) {
	h := disputesHarness(t)
	s, _ := h.login(t, "MINIAPP")
	for _, query := range []string{"?limit=21", "?limit=010", "?limit=10&limit=1", "?private=marker", "?cursor=private%20value"} {
		expectError(t, h.request(t, http.MethodGet, "/orders/order_original/disputes"+query, nil, bearer(s.AccessToken)), 400, "INVALID_REQUEST")
	}
	for _, cursor := range []string{"00", "01", "-1", "2147483647", "not_numeric"} {
		expectError(t, h.request(t, http.MethodGet, "/disputes/dispute_original/history?cursor="+cursor, nil, bearer(s.AccessToken)), 400, "INVALID_REQUEST")
	}
}
func TestHTTPDisputeSelectedCopyDecoderRejectsMixedAndUnknownPrivateFields(t *testing.T) {
	h := disputesHarness(t)
	s, _ := h.login(t, "MINIAPP")
	headers := bearer(s.AccessToken)
	headers.Set("Idempotency-Key", ids.New("copykey"))
	body := map[string]any{"expected_version": 2, "expected_reviewer_id": "user_reviewer", "kind": "TEXT_FIELD", "field_label": "字段", "visibility_consent_version": disputes.CopyConsent, "expires_in_seconds": 60, "selected_text": "片段", "content_key": "PRIVATE_KEY"}
	expectError(t, h.request(t, http.MethodPost, "/disputes/dispute_original/copies", body, headers), 400, "INVALID_REQUEST")
}
func TestHTTPBuyerCannotReadIndependentDisputeQueue(t *testing.T) {
	h := disputesHarness(t)
	s, _ := h.login(t, "MINIAPP")
	expectError(t, h.request(t, http.MethodGet, "/admin/disputes", nil, bearer(s.AccessToken)), 403, "FORBIDDEN")
}
