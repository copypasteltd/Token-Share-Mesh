package integration_test

// SOURCE_ONLY. Original signed synthetic SANDBOX funding/admission/usage chain;
// no manual SETTLED/qualification bypass and no real trade/payment evidence.
import (
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/reputation"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"sync"
	"testing"
)

func reputationBuyer(f completionFixture) identity.Principal {
	p := f.buyer
	p.Scopes = append(p.Scopes, "review:create", "review:read", "review:appeal", "market:read")
	return p
}
func reputationWrite(version int64) reputation.Write {
	related := false
	return reputation.Write{ExpectedVersion: version, Rating: 4, Comment: "本次原服务体验", Consent: reputation.Consent, Dimensions: reputation.Dimensions{Reliability: 4, Communication: 3, Description: 5}, Related: &related}
}
func reputationOriginal(t *testing.T) (completionFixture, *reputation.Service, identity.Principal, reputation.Write) {
	t.Helper()
	f := completionOriginal(t)
	d := f.register(t)
	f.verify(t)
	if _, e := f.service.Decide(ctx, f.buyer, f.issued.JobID, f.decision(t, d), ids.New("accept")); e != nil {
		t.Fatal(e)
	}
	q, _ := f.counts(t)
	if q != 1 {
		t.Fatal("original qualified trade absent", q)
	}
	p := reputationBuyer(f)
	s := &reputation.Service{DB: db}
	o, e := s.Order(ctx, p, f.f.order.ID)
	if e != nil || !o.Eligible {
		t.Fatal("original review eligibility absent", o, e)
	}
	return f, s, p, reputationWrite(o.OrderVersion)
}
func reputationStaff(t *testing.T) identity.Principal {
	t.Helper()
	p := user(t)
	exec(t, `INSERT INTO p11.role_grants(id,user_id,role_code,scope_ref) VALUES($1,$2,'SUPPORT','self')`, ids.New("role"), p.UserID)
	p.Scopes = append(p.Scopes, "review:read", "review:moderate")
	return p
}
func createTradeReview(t *testing.T, s *reputation.Service, p identity.Principal, order string, in reputation.Write) reputation.Review {
	t.Helper()
	v, e := s.Create(ctx, p, order, in, ids.New("reviewkey"))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestReputationOriginalSandboxTradeStaysSeparateFromProductionScore(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	v := createTradeReview(t, s, p, f.f.order.ID, in)
	if v.Class != "SANDBOX" || v.Author != p.UserID || v.State != "VISIBLE" {
		t.Fatal(v)
	}
	page, e := s.Seller(ctx, p, v.Subject, "", 20)
	if e != nil || page.ScoredBuyers != 0 || page.ScoreHundredths != 0 || page.SampleCounts["SANDBOX"] != 1 {
		t.Fatal("sandbox became a normal scored trade", page, e)
	}
}
func TestReputationPaymentWithoutQualifiedAcceptanceCannotReview(t *testing.T) {
	f := completionOriginal(t)
	s := &reputation.Service{DB: db}
	p := reputationBuyer(f)
	o, e := s.Order(ctx, p, f.f.order.ID)
	if e != nil || o.Eligible {
		t.Fatal(o, e)
	}
	if _, e = s.Create(ctx, p, f.f.order.ID, reputationWrite(o.OrderVersion), ids.New("reviewkey")); !fault.Is(e, fault.Conflict) {
		t.Fatal("payment alone manufactured review qualification", e)
	}
}
func TestReputationForeignAccountCannotReadOrCreateOriginalReview(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	v := createTradeReview(t, s, p, f.f.order.ID, in)
	foreign := user(t)
	foreign.Scopes = append(foreign.Scopes, "review:create", "review:read", "review:appeal")
	if _, e := s.Get(ctx, foreign, v.ID); !fault.Is(e, fault.NotFound) {
		t.Fatal("foreign review leaked", e)
	}
	if _, e := s.Create(ctx, foreign, f.f.order.ID, in, ids.New("reviewkey")); !fault.Is(e, fault.NotFound) {
		t.Fatal("foreign review created", e)
	}
}
func TestReputationOriginalKeyReplaysAndChangedBodyCannotReplaceReview(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	key := ids.New("reviewkey")
	first, e := s.Create(ctx, p, f.f.order.ID, in, key)
	if e != nil {
		t.Fatal(e)
	}
	again, e := s.Create(ctx, p, f.f.order.ID, in, key)
	if e != nil || !again.Replayed || again.ID != first.ID {
		t.Fatal("original response not recovered", again, e)
	}
	in.Comment = "不同文字"
	if _, e = s.Create(ctx, p, f.f.order.ID, in, key); !fault.Is(e, fault.Conflict) {
		t.Fatal("original key/body changed", e)
	}
	if _, e = s.Create(ctx, p, f.f.order.ID, in, ids.New("newkey")); !fault.Is(e, fault.Conflict) {
		t.Fatal("second review created", e)
	}
}
func TestReputationConcurrentDistinctKeysStillCreateOneReviewPerParty(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := s.Create(ctx, p, f.f.order.ID, in, ids.New("reviewkey"))
			results <- e
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	for e := range results {
		if e == nil {
			success++
		} else if !fault.Is(e, fault.Conflict) {
			t.Fatal(e)
		}
	}
	if success != 1 {
		t.Fatal("original author review duplicated", success)
	}
}
func TestReputationSellerReciprocalReviewDoesNotScoreItsOwnPublicProfile(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	buyerReview := createTradeReview(t, s, p, f.f.order.ID, in)
	var seller identity.Principal
	seller.Kind = identity.UserSession
	seller.UserID = buyerReview.Subject
	seller.Scopes = []string{"review:create", "review:read", "review:appeal", "market:read"}
	if e := db.Pool.QueryRow(ctx, `SELECT version FROM p11.users WHERE id=$1`, seller.UserID).Scan(&seller.Version); e != nil {
		t.Fatal(e)
	}
	sellerReview := createTradeReview(t, s, seller, f.f.order.ID, in)
	if sellerReview.Subject != p.UserID || sellerReview.AuthorRole != "SELLER" {
		t.Fatal(sellerReview)
	}
	page, e := s.Seller(ctx, p, seller.UserID, "", 20)
	if e != nil || len(page.Items) != 1 || page.Items[0].ID != buyerReview.ID {
		t.Fatal("reciprocal opinion entered seller samples", page, e)
	}
}
func TestReputationCurrentRoleRevocationIsCheckedBeforeCachedReplay(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	key := ids.New("reviewkey")
	if _, e := s.Create(ctx, p, f.f.order.ID, in, key); e != nil {
		t.Fatal(e)
	}
	exec(t, `UPDATE p11.role_grants SET revoked_at=clock_timestamp() WHERE user_id=$1 AND role_code='BUYER'`, p.UserID)
	if _, e := s.Create(ctx, p, f.f.order.ID, in, key); !fault.Is(e, fault.Forbidden) {
		t.Fatal("cached replay bypassed current authority", e)
	}
}
func TestReputationHoldPreservesTradeJournalAndPrivateOriginalText(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	v := createTradeReview(t, s, p, f.f.order.ID, in)
	q, j := f.counts(t)
	staff := reputationStaff(t)
	held, e := s.Decide(ctx, staff, v.ID, reputation.DecisionInput{ExpectedVersion: 1, Action: "HOLD", Reason: "CONTENT_REVIEW", Statement: "核对本次公开文字"}, ids.New("moderate"))
	if e != nil || held.State != "HELD" || held.Version != 2 {
		t.Fatal(held, e)
	}
	q2, j2 := f.counts(t)
	if q != q2 || j != j2 {
		t.Fatal("opinion governance changed trade funds")
	}
	page, e := s.Seller(ctx, p, v.Subject, "", 20)
	if e != nil || len(page.Items) != 0 {
		t.Fatal("held text stayed public", page, e)
	}
	own, e := s.Get(ctx, p, v.ID)
	if e != nil || own.Comment != in.Comment {
		t.Fatal("original author lost its record", e)
	}
}
func TestReputationAppealRequiresDifferentIndependentModerator(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	v := createTradeReview(t, s, p, f.f.order.ID, in)
	a, b := reputationStaff(t), reputationStaff(t)
	v, e := s.Decide(ctx, a, v.ID, reputation.DecisionInput{ExpectedVersion: 1, Action: "HOLD", Reason: "CONTENT_REVIEW", Statement: "核对公开文字"}, ids.New("moderate"))
	if e != nil {
		t.Fatal(e)
	}
	v, e = s.Appeal(ctx, p, v.ID, reputation.AppealInput{ExpectedVersion: 2, Reason: "MODERATION_DISAGREEMENT", Statement: "请独立复核原服务说明"}, ids.New("appealkey"))
	if e != nil || len(v.OpenAppeals) != 1 {
		t.Fatal(v, e)
	}
	decision := reputation.DecisionInput{ExpectedVersion: 2, Action: "CONFIRM", Reason: "ORIGINAL_DECISION_CONFIRMED", Statement: "独立核对后维持原处理", Appeal: v.OpenAppeals[0].ID, AppealOutcome: "UPHELD"}
	if _, e = s.Decide(ctx, a, v.ID, decision, ids.New("recheck")); !fault.Is(e, fault.Forbidden) {
		t.Fatal("original moderator judged own appeal", e)
	}
	done, e := s.Decide(ctx, b, v.ID, decision, ids.New("recheck"))
	if e != nil || done.Version != 3 || done.State != "HELD" || len(done.OpenAppeals) != 0 {
		t.Fatal(done, e)
	}
}
func TestReputationRawSQLCannotRewriteOriginalOpinionOrGovernanceHistory(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	v := createTradeReview(t, s, p, f.f.order.ID, in)
	staff := reputationStaff(t)
	if _, e := s.Decide(ctx, staff, v.ID, reputation.DecisionInput{ExpectedVersion: 1, Action: "HOLD", Reason: "CONTENT_REVIEW", Statement: "原文字保留"}, ids.New("moderate")); e != nil {
		t.Fatal(e)
	}
	for _, sql := range []string{`UPDATE p11.reviews SET rating=1 WHERE id=$1`, `DELETE FROM p11.reviews WHERE id=$1`, `DELETE FROM p11.review_decisions WHERE review_id=$1`, `UPDATE p11.review_contexts SET subject_id=buyer_id WHERE review_id=$1`} {
		if _, e := db.Pool.Exec(ctx, sql, v.ID); e == nil {
			t.Fatal("immutable original record changed")
		}
	}
}
func TestReputationManipulationVerdictCannotUseUnapprovedEvidence(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	v := createTradeReview(t, s, p, f.f.order.ID, in)
	staff := reputationStaff(t)
	_, e := s.Decide(ctx, staff, v.ID, reputation.DecisionInput{ExpectedVersion: 1, Action: "REMOVE", Reason: "PROVEN_MANIPULATION", Statement: "请求核对独立证据", Evidence: ids.New("absent")}, ids.New("moderate"))
	if !fault.Is(e, fault.Forbidden) {
		t.Fatal("unapproved signal treated as a verdict", e)
	}
}
func TestReputationHistoryPagesRetainOriginalAppealAndDecisionReferences(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	v := createTradeReview(t, s, p, f.f.order.ID, in)
	staff := reputationStaff(t)
	if _, e := s.Decide(ctx, staff, v.ID, reputation.DecisionInput{ExpectedVersion: 1, Action: "HOLD", Reason: "CONTENT_REVIEW", Statement: "原公开文字需要核对"}, ids.New("moderate")); e != nil {
		t.Fatal(e)
	}
	v, e := s.Appeal(ctx, p, v.ID, reputation.AppealInput{ExpectedVersion: 2, Reason: "MODERATION_DISAGREEMENT", Statement: "请求独立复核"}, ids.New("appealkey"))
	if e != nil {
		t.Fatal(e)
	}
	page, e := s.History(ctx, p, v.ID, "", 1)
	if e != nil || len(page.Items) != 1 || page.Next == nil {
		t.Fatal(page, e)
	}
	next, e := s.History(ctx, p, v.ID, *page.Next, 1)
	if e != nil || len(next.Items) != 1 || next.Items[0].ID == page.Items[0].ID {
		t.Fatal(next, e)
	}
}
func TestReputationCounterpartDeclarationIsVisibleWithoutInventingFraud(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	v := createTradeReview(t, s, p, f.f.order.ID, in)
	seller := identity.Principal{Kind: identity.UserSession, UserID: v.Subject, Scopes: []string{"review:create", "review:read", "review:appeal"}}
	if e := db.Pool.QueryRow(ctx, `SELECT version FROM p11.users WHERE id=$1`, seller.UserID).Scan(&seller.Version); e != nil {
		t.Fatal(e)
	}
	related := true
	in.Related = &related
	createTradeReview(t, s, seller, f.f.order.ID, in)
	current, e := s.Get(ctx, p, v.ID)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, signal := range current.Signals {
		found = found || signal == "COUNTERPART_DECLARED_ASSOCIATION"
	}
	if !found || current.State != "VISIBLE" || current.Financial != "PAID" {
		t.Fatal("declaration lost or automatically punished original opinion", current)
	}
}
func TestReputationFormerSellerRetainsOriginalReadAndAppealRights(t *testing.T) {
	f, s, p, in := reputationOriginal(t)
	v := createTradeReview(t, s, p, f.f.order.ID, in)
	seller := identity.Principal{Kind: identity.UserSession, UserID: v.Subject, Scopes: []string{"review:read", "review:appeal"}}
	if e := db.Pool.QueryRow(ctx, `SELECT version FROM p11.users WHERE id=$1`, seller.UserID).Scan(&seller.Version); e != nil {
		t.Fatal(e)
	}
	exec(t, `UPDATE p11.role_grants SET revoked_at=clock_timestamp() WHERE user_id=$1 AND role_code='SELLER'`, seller.UserID)
	if _, e := s.Get(ctx, seller, v.ID); e != nil {
		t.Fatal("supply withdrawal removed original inspection right", e)
	}
	if _, e := s.Appeal(ctx, seller, v.ID, reputation.AppealInput{ExpectedVersion: 1, Reason: "PRIVACY_CONCERN", Statement: "请核对本人原订单评价"}, ids.New("appealkey")); e != nil {
		t.Fatal("supply withdrawal removed original appeal right", e)
	}
}
