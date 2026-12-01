package integration_test

// SOURCE_ONLY: synthetic native SQL fixtures, no real financial/device proof.
import (
	"bytes"
	"encoding/json"
	"p11.local/compute/internal/disputes"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/trade"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"sync"
	"testing"
)

type disputeFixture struct {
	s             *disputes.Service
	policy        disputes.Policy
	buyer, seller identity.Principal
	order         trade.Order
}

func disputeActor(p identity.Principal) identity.Principal {
	p.Scopes = append(p.Scopes, "dispute:create", "dispute:read", "dispute:respond", "dispute:appeal", "dispute:evidence")
	return p
}
func disputePolicyFixture(t *testing.T) disputes.Policy {
	t.Helper()
	reviewer := user(t)
	exec(t, `INSERT INTO p11.role_grants(id,user_id,role_code,scope_ref) VALUES($1,$2,'AUDITOR','self')`, ids.New("role"), reviewer.UserID)
	p := disputes.Policy{Profile: disputes.PolicyProfile, ID: ids.New("policy"), Evidence: ids.New("evidence"), OpenSeconds: 86400, ResponseSeconds: 3600, DecisionSeconds: 7200, AppealSeconds: 3600, HoldSeconds: 7200, OrderHoldSeconds: 14400, AppealRounds: 2, CopyTTLSeconds: 900}
	scope, _ := json.Marshal(map[string]string{"profile_id": "P11_DISPUTE_POLICY_PUBLICATION_1", "policy_id": p.ID, "policy_digest": p.Digest()})
	exec(t, `INSERT INTO p11.evidence(id,evidence_type,content_ref,digest,scope_snapshot,decision,reviewed_by,valid_from,valid_until) VALUES($1,'DISPUTE_POLICY_1',$1,$2,$3,'APPROVED',$4,clock_timestamp()-interval '1 minute',clock_timestamp()+interval '1 hour')`, p.Evidence, p.Digest(), scope, reviewer.UserID)
	return p
}
func originalDispute(t *testing.T) disputeFixture {
	t.Helper()
	requireDB(t)
	o := offer(t, "E2E", ids.New("region"))
	p := buyer(t)
	tr := trade.Service{DB: db}
	q, e := tr.CreateQuote(ctx, p, o.input(), ids.New("quote"))
	if e != nil {
		t.Fatal(e)
	}
	order, e := tr.CreateOrder(ctx, p, confirm(q), ids.New("orderintent"))
	if e != nil {
		t.Fatal(e)
	}
	policy := disputePolicyFixture(t)
	s, e := disputes.New(disputes.Config{DB: db, Policy: policy, ActiveCopyKey: "copykey_fixture", CopyKeys: map[string][]byte{"copykey_fixture": bytes.Repeat([]byte{23}, 32)}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	return disputeFixture{s: s, policy: policy, buyer: disputeActor(p), seller: disputeActor(o.seller), order: order}
}
func (f disputeFixture) input() disputes.OpenInput {
	return disputes.OpenInput{Order: f.order.ID, ExpectedVersion: f.order.Version, Policy: f.policy.ID, Reason: "PRIVACY_OR_ACCESS", Statement: "请仅核对原合同元数据", Consent: disputes.StatementConsent, Resolution: "EXPLANATION"}
}
func (f disputeFixture) open(t *testing.T) disputes.Case {
	t.Helper()
	d, e := f.s.Open(ctx, f.buyer, f.input(), ids.New("disputekey"))
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func disputeReviewer(t *testing.T) identity.Principal {
	t.Helper()
	p := disputeActor(user(t))
	exec(t, `INSERT INTO p11.role_grants(id,user_id,role_code,scope_ref) VALUES($1,$2,'SUPPORT','self')`, ids.New("role"), p.UserID)
	p.Scopes = append(p.Scopes, "admin:dispute")
	return p
}
func claimDispute(t *testing.T, f disputeFixture, d disputes.Case, p identity.Principal) disputes.Case {
	t.Helper()
	v, e := f.s.Claim(ctx, p, d.ID, disputes.VersionInput{ExpectedVersion: d.Version}, ids.New("claimreview"))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func decideMetadata(t *testing.T, f disputeFixture, d disputes.Case, p identity.Principal) disputes.Case {
	t.Helper()
	in := disputes.DecisionInput{ExpectedVersion: d.Version, Code: "INSUFFICIENT_EVIDENCE", Responsibility: "UNDETERMINED", Reason: "FACTS_INSUFFICIENT", Statement: "元数据不足，保留判断边界", Evidence: []string{d.Order}}
	if d.Round > 0 {
		in.AppealResolution = "UPHELD"
	}
	v, e := f.s.Decide(ctx, p, d.ID, in, ids.New("decision"))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func grantDisputeText(t *testing.T, f disputeFixture, d disputes.Case) disputes.Case {
	t.Helper()
	v, e := f.s.GrantCopy(ctx, f.buyer, d.ID, disputes.CopyInput{ExpectedVersion: d.Version, Reviewer: d.Reviewer, Kind: "TEXT_FIELD", Label: "本人选定错误字段", Consent: disputes.CopyConsent, TTLSeconds: 300, Text: "PRIVATE_SELECTED_MARKER"}, ids.New("copykey"))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestDisputeOriginalPartiesAndPolicyRemainFrozen(t *testing.T) {
	f := originalDispute(t)
	d := f.open(t)
	if d.Order != f.order.ID || d.Buyer != f.buyer.UserID || d.Seller != f.seller.UserID || d.RequestedResolution != "EXPLANATION" || d.Policy.Digest() != f.policy.Digest() || d.Hold.State != "ACTIVE" {
		t.Fatal(d)
	}
	v, e := f.s.Get(ctx, f.seller, d.ID)
	if e != nil || v.ID != d.ID {
		t.Fatal(v, e)
	}
}
func TestDisputeForeignAccountCannotReadReplyOrOpen(t *testing.T) {
	f := originalDispute(t)
	d := f.open(t)
	p := disputeActor(user(t))
	_, e := f.s.Get(ctx, p, d.ID)
	assertCode(t, e, fault.NotFound)
	_, e = f.s.Open(ctx, p, f.input(), ids.New("foreign"))
	assertCode(t, e, fault.NotFound)
	_, e = f.s.Reply(ctx, p, d.ID, disputes.StatementInput{ExpectedVersion: d.Version, Reason: "OTHER_CONTRACT_ISSUE", Statement: "他人", Consent: disputes.StatementConsent}, ids.New("foreign"))
	assertCode(t, e, fault.NotFound)
}
func TestDisputeOriginalKeyReplaysButChangedBodyCannotReplaceIt(t *testing.T) {
	f := originalDispute(t)
	key := ids.New("openkey")
	in := f.input()
	d, e := f.s.Open(ctx, f.buyer, in, key)
	if e != nil {
		t.Fatal(e)
	}
	again, e := f.s.Open(ctx, f.buyer, in, key)
	if e != nil || !again.Replayed || again.ID != d.ID {
		t.Fatal(again, e)
	}
	in.Statement = "其他诉求"
	_, e = f.s.Open(ctx, f.buyer, in, key)
	assertCode(t, e, fault.Conflict)
}
func TestDisputeConcurrentNewKeysStillOpenOneOriginalCase(t *testing.T) {
	f := originalDispute(t)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := f.s.Open(ctx, f.buyer, f.input(), ids.New("openkey")); errs <- e }()
	}
	wg.Wait()
	close(errs)
	n := 0
	for e := range errs {
		if e == nil {
			n++
		} else {
			assertCode(t, e, fault.Conflict)
		}
	}
	if n != 1 {
		t.Fatal(n)
	}
}
func TestRevokedPublishedPolicyStopsNewIntakeButPreservesOldRights(t *testing.T) {
	f := originalDispute(t)
	d := f.open(t)
	exec(t, `UPDATE p11.evidence SET decision='REVOKED' WHERE id=$1`, f.policy.Evidence)
	if _, e := f.s.Policy(ctx, f.buyer); e == nil {
		t.Fatal("revoked publication accepted")
	}
	if _, e := f.s.Get(ctx, f.seller, d.ID); e != nil {
		t.Fatal("old rights erased", e)
	}
}
func TestOriginalPartyCannotReviewOwnDisputeEvenWithSupportRole(t *testing.T) {
	f := originalDispute(t)
	d := f.open(t)
	p := f.buyer
	p.Scopes = append(p.Scopes, "admin:dispute")
	exec(t, `INSERT INTO p11.role_grants(id,user_id,role_code,scope_ref) VALUES($1,$2,'SUPPORT','self')`, ids.New("role"), p.UserID)
	_, e := f.s.Claim(ctx, p, d.ID, disputes.VersionInput{ExpectedVersion: d.Version}, ids.New("claimkey"))
	assertCode(t, e, fault.Forbidden)
}
func TestDisputeIndependentAppealCannotBeClaimedByOriginalReviewer(t *testing.T) {
	f := originalDispute(t)
	p := disputeReviewer(t)
	d := decideMetadata(t, f, claimDispute(t, f, f.open(t), p), p)
	appealed, e := f.s.Appeal(ctx, f.buyer, d.ID, disputes.AppealInput{ExpectedVersion: d.Version, Decision: d.Decision.ID, Reason: "FACTS_INCOMPLETE", Statement: "请其他人核对", Consent: disputes.StatementConsent}, ids.New("appealkey"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.s.Claim(ctx, p, d.ID, disputes.VersionInput{ExpectedVersion: appealed.Version}, ids.New("claimkey"))
	assertCode(t, e, fault.Forbidden)
	other := disputeReviewer(t)
	next := claimDispute(t, f, appealed, other)
	_ = decideMetadata(t, f, next, other)
}
func TestSelectedCopyCipherAndOwnerPreviewNeverAuthorizeCounterparty(t *testing.T) {
	f := originalDispute(t)
	p := disputeReviewer(t)
	d := grantDisputeText(t, f, claimDispute(t, f, f.open(t), p))
	c := d.Copies[0]
	owner, e := f.s.ReadCopy(ctx, f.buyer, d.ID, c.ID)
	if e != nil || owner.Receipt != "" || owner.Text != "PRIVATE_SELECTED_MARKER" {
		t.Fatal(owner, e)
	}
	if _, e = f.s.ReadCopy(ctx, f.seller, d.ID, c.ID); e == nil {
		t.Fatal("counterparty read private content")
	}
	var cipher []byte
	if e = db.Pool.QueryRow(ctx, `SELECT cipher_body FROM p11.dispute_copy_grants WHERE grant_id=$1`, c.ID).Scan(&cipher); e != nil || bytes.Contains(cipher, []byte("PRIVATE_SELECTED_MARKER")) {
		t.Fatal("plaintext persisted", e)
	}
	metadata, e := f.s.Get(ctx, f.seller, d.ID)
	if e != nil || metadata.Copies[0].Label == c.Label {
		t.Fatal("private label leaked", e)
	}
}
func TestSelectedCopyDecisionRequiresExplicitCurrentReadConfirmation(t *testing.T) {
	f := originalDispute(t)
	p := disputeReviewer(t)
	d := grantDisputeText(t, f, claimDispute(t, f, f.open(t), p))
	c := d.Copies[0]
	in := disputes.DecisionInput{ExpectedVersion: d.Version, Code: "SELECTIVE_COPY_FINDING", Responsibility: "UNDETERMINED", Reason: "LIMITED_COPY_REVIEWED", Statement: "仅就选定片段处理", Evidence: []string{c.ID}}
	_, e := f.s.Decide(ctx, p, d.ID, in, ids.New("decision"))
	assertCode(t, e, fault.Forbidden)
	read, e := f.s.ReadCopy(ctx, p, d.ID, c.ID)
	if e != nil {
		t.Fatal(e)
	}
	confirmed, e := f.s.ConfirmCopy(ctx, p, d.ID, c.ID, disputes.CopyActionInput{ExpectedVersion: d.Version, CopyVersion: c.Version, Receipt: read.Receipt}, ids.New("confirmread"))
	if e != nil {
		t.Fatal(e)
	}
	in.ExpectedVersion = confirmed.Version
	if _, e = f.s.Decide(ctx, p, d.ID, in, ids.New("decision")); e != nil {
		t.Fatal(e)
	}
}
func TestSelectedCopyBaseRevocationImmediatelyBlocksReadAndMaintenancePurges(t *testing.T) {
	f := originalDispute(t)
	p := disputeReviewer(t)
	d := grantDisputeText(t, f, claimDispute(t, f, f.open(t), p))
	c := d.Copies[0]
	exec(t, `UPDATE p11.evidence_grants SET revoked_at=clock_timestamp() WHERE id=$1`, c.ID)
	if _, e := f.s.ReadCopy(ctx, p, d.ID, c.ID); e == nil {
		t.Fatal("revoked base grant read")
	}
	for i := 0; i < 256; i++ {
		_, e := f.s.RetireOne(ctx)
		if e != nil {
			t.Fatal(e)
		}
		var removed bool
		if e = db.Pool.QueryRow(ctx, `SELECT cipher_body IS NULL FROM p11.dispute_copy_grants WHERE grant_id=$1`, c.ID).Scan(&removed); e != nil {
			t.Fatal(e)
		}
		if removed {
			return
		}
	}
	t.Fatal("original revoked ciphertext not retired")
}
func TestLostCopyBodyRecoveryDoesNotCreateCopyAndExplicitAbandonmentFencesOldKey(t *testing.T) {
	f := originalDispute(t)
	p := disputeReviewer(t)
	d := claimDispute(t, f, f.open(t), p)
	key := ids.New("copykey")
	v, e := f.s.RecoverCopy(ctx, f.buyer, d.ID, disputes.CopyRecoveryInput{OriginalKey: key})
	if e != nil || v.State != "NOT_OBSERVED" {
		t.Fatal(v, e)
	}
	next, e := f.s.AbandonCopy(ctx, f.buyer, d.ID, disputes.CopyRecoveryInput{OriginalKey: key, ExpectedVersion: d.Version}, ids.New("abandon"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.s.GrantCopy(ctx, f.buyer, d.ID, disputes.CopyInput{ExpectedVersion: next.Version, Reviewer: p.UserID, Kind: "TEXT_FIELD", Label: "字段", Text: "迟到片段", Consent: disputes.CopyConsent, TTLSeconds: 60}, key)
	assertCode(t, e, fault.Conflict)
	v, e = f.s.RecoverCopy(ctx, f.buyer, d.ID, disputes.CopyRecoveryInput{OriginalKey: key})
	if e != nil || v.State != "ABANDONED" || len(v.Case.Copies) != 0 {
		t.Fatal(v, e)
	}
}
func TestSuccessfulCopyRecoveryReturnsOriginalHistoricalCopyID(t *testing.T) {
	f := originalDispute(t)
	p := disputeReviewer(t)
	d := claimDispute(t, f, f.open(t), p)
	key := ids.New("copykey")
	in := disputes.CopyInput{ExpectedVersion: d.Version, Reviewer: p.UserID, Kind: "TEXT_FIELD", Label: "字段", Text: "片段", Consent: disputes.CopyConsent, TTLSeconds: 60}
	v, e := f.s.GrantCopy(ctx, f.buyer, d.ID, in, key)
	if e != nil {
		t.Fatal(e)
	}
	recovered, e := f.s.RecoverCopy(ctx, f.buyer, d.ID, disputes.CopyRecoveryInput{OriginalKey: key})
	if e != nil || recovered.State != "ORIGINAL_CONFIRMED" || recovered.Copy != v.Copies[0].ID {
		t.Fatal(recovered, e)
	}
}
func TestDisputeMetadataDecisionCannotManufactureRefundOnUnpaidOrder(t *testing.T) {
	f := originalDispute(t)
	p := disputeReviewer(t)
	d := claimDispute(t, f, f.open(t), p)
	_, e := f.s.Decide(ctx, p, d.ID, disputes.DecisionInput{ExpectedVersion: d.Version, Code: "REFUND_REVIEW_RECOMMENDED", Responsibility: "UNDETERMINED", Reason: "INDEPENDENT_FINANCE_REQUIRED", Statement: "请求独立核对", Evidence: []string{d.Order}}, ids.New("decision"))
	assertCode(t, e, fault.Conflict)
	var count int
	if e = db.Pool.QueryRow(ctx, `SELECT count(*) FROM p11.refund_applications WHERE order_id=$1`, d.Order).Scan(&count); e != nil || count != 0 {
		t.Fatal("support moved money", count, e)
	}
}
func TestDisputeOriginalHistoryRetainsStatementsAndConsecutiveActions(t *testing.T) {
	f := originalDispute(t)
	d := f.open(t)
	next, e := f.s.Reply(ctx, f.seller, d.ID, disputes.StatementInput{ExpectedVersion: d.Version, Reason: "OTHER_CONTRACT_ISSUE", Statement: "卖方保留原说明", Consent: disputes.StatementConsent}, ids.New("reply"))
	if e != nil {
		t.Fatal(e)
	}
	h, e := f.s.History(ctx, f.buyer, d.ID, "", 20)
	if e != nil || len(h.Items) != int(next.Version) || h.Items[0].Text != "请仅核对原合同元数据" {
		t.Fatal(h, e)
	}
	if _, e = db.Pool.Exec(ctx, `UPDATE p11.dispute_statements SET statement='replaced' WHERE dispute_id=$1`, d.ID); e == nil {
		t.Fatal("append-only statement changed")
	}
}
func disputeRefundRecommendation(t *testing.T, r *originalRefundFixture) (disputeFixture, disputes.Case) {
	t.Helper()
	policy := disputePolicyFixture(t)
	s, e := disputes.New(disputes.Config{DB: db, Policy: policy})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	order := r.payment.order
	if e = db.Pool.QueryRow(ctx, `SELECT version FROM p11.orders WHERE id=$1`, order.ID).Scan(&order.Version); e != nil {
		t.Fatal(e)
	}
	f := disputeFixture{s: s, policy: policy, buyer: disputeActor(r.payment.buyer), seller: identity.Principal{UserID: order.SellerID, Kind: identity.UserSession, Version: 1}, order: order}
	p := disputeReviewer(t)
	d := claimDispute(t, f, f.open(t), p)
	d, e = s.Decide(ctx, p, d.ID, disputes.DecisionInput{ExpectedVersion: d.Version, Code: "REFUND_REVIEW_RECOMMENDED", Responsibility: "UNDETERMINED", Reason: "INDEPENDENT_FINANCE_REQUIRED", Statement: "请独立核对原路未消费额度", Evidence: []string{order.ID}}, ids.New("recommend"))
	if e != nil || d.Decision.Recommendation == nil || d.Decision.Recommendation.FinancialAuthorization {
		t.Fatal(d, e)
	}
	return f, d
}
func TestDisputeRecommendationLinksOnlyOriginalPendingRefundWithoutMoneyMovement(t *testing.T) {
	r := refundIntegrationFixture(t)
	_, d := disputeRefundRecommendation(t, r)
	in := refundApplicationInput(t, r, 100)
	in.DisputeRecommendation = d.Decision.Recommendation.ID
	a, e := r.service.Apply(ctx, r.payment.buyer, r.payment.order.ID, in, ids.New("refundapply"))
	if e != nil || a.DisputeRecommendation != in.DisputeRecommendation || a.DisputeRecommendationState != "INDEPENDENT_REFUND_REVIEW_REQUIRED" || a.ReviewState != "PENDING" || a.Confirmed != 0 || r.submits.Load() != 0 {
		t.Fatal(a, e)
	}
	if refundRowCount(t, "refunds", a.ID) != 0 {
		t.Fatal("support recommendation authorized refund")
	}
}
func TestDisputeRecommendationCannotRetargetAnotherOriginalPayment(t *testing.T) {
	first, second := refundIntegrationFixture(t), refundIntegrationFixture(t)
	_, d := disputeRefundRecommendation(t, first)
	in := refundApplicationInput(t, second, 100)
	in.DisputeRecommendation = d.Decision.Recommendation.ID
	if _, e := second.service.Apply(ctx, second.payment.buyer, second.payment.order.ID, in, ids.New("foreignrecommend")); e == nil {
		t.Fatal("recommendation retargeted another order")
	}
	if second.submits.Load() != 0 {
		t.Fatal("foreign recommendation moved money")
	}
}
