package reputation

// SOURCE_ONLY: validation boundaries; no test has been compiled or executed.
import (
	"context"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/fault"
	"strings"
	"testing"
)

func validWrite() Write {
	related := false
	return Write{ExpectedVersion: 1, Rating: 4, Comment: "服务体验记录", Consent: Consent, Dimensions: Dimensions{4, 3, 5}, Related: &related}
}
func TestReviewRequiresExplicitConsentRelationshipAndAllServiceDimensions(t *testing.T) {
	for _, change := range []func(*Write){func(w *Write) { w.Consent = "unaccepted" }, func(w *Write) { w.Related = nil }, func(w *Write) { w.Dimensions.Reliability = 0 }, func(w *Write) { w.Rating = 6 }, func(w *Write) { w.ExpectedVersion = 0 }} {
		w := validWrite()
		change(&w)
		if w.Validate() == nil {
			t.Fatal("missing original consent/decision accepted")
		}
	}
	if validWrite().Validate() != nil {
		t.Fatal("explicit bounded service review rejected")
	}
}
func TestReviewRejectsInvalidUTF8ControlsAndOverlongPublicText(t *testing.T) {
	for _, comment := range []string{string([]byte{0xff}), "服务\x00体验", strings.Repeat("字", 2001), " leading", "trailing "} {
		w := validWrite()
		w.Comment = comment
		if w.Validate() == nil {
			t.Fatal("unsafe or oversized public text accepted")
		}
	}
	w := validWrite()
	w.Comment = "<script>not markup</script>\n服务体验"
	if w.Validate() != nil {
		t.Fatal("plain escaped public text rejected")
	}
}
func TestReviewModerationCannotPurchaseRemovalOrInventAssociationEvidence(t *testing.T) {
	for _, in := range []DecisionInput{{ExpectedVersion: 1, Action: "REMOVE", Reason: "PAID_REMOVAL", Statement: "请求处理"}, {ExpectedVersion: 1, Action: "REMOVE", Reason: "PROVEN_MANIPULATION", Statement: "无独立证据"}, {ExpectedVersion: 1, Action: "CONFIRM", Reason: "ORIGINAL_DECISION_CONFIRMED", Statement: "没有原申诉"}} {
		if in.Validate() == nil {
			t.Fatal("unscoped governance accepted")
		}
	}
}
func TestReviewConfirmationRequiresOriginalAppealAndExplicitUphold(t *testing.T) {
	in := DecisionInput{ExpectedVersion: 2, Action: "CONFIRM", Reason: "ORIGINAL_DECISION_CONFIRMED", Statement: "独立复核原记录", Appeal: "reviewappeal_original", AppealOutcome: "UPHELD"}
	if in.Validate() != nil {
		t.Fatal("explicit original appeal rejected")
	}
	in.AppealOutcome = "OVERTURNED"
	if in.Validate() == nil {
		t.Fatal("unchanged state called overturned")
	}
}
func TestReviewAppealRejectsUnknownResolutionAndOversizedStatement(t *testing.T) {
	in := AppealInput{ExpectedVersion: 1, Reason: "MODERATION_DISAGREEMENT", Statement: "请核对本次服务事实"}
	if in.Validate() != nil {
		t.Fatal("original appeal rejected")
	}
	in.Reason = "PAY_FOR_REMOVAL"
	if in.Validate() == nil {
		t.Fatal("paid appeal accepted")
	}
	in.Reason = "PRIVACY_CONCERN"
	in.Statement = strings.Repeat("字", 1001)
	if in.Validate() == nil {
		t.Fatal("unbounded appeal accepted")
	}
}
func TestReviewUnconfiguredServiceCannotFabricateOriginalTrade(t *testing.T) {
	var s *Service
	if s.UsesDB(nil) {
		t.Fatal("nil ownership accepted")
	}
	if _, e := s.Create(context.Background(), identity.Principal{}, "order_original", validWrite(), "original-review-key"); !fault.Is(e, fault.Unavailable) {
		t.Fatal("missing store manufactured a review", e)
	}
}
