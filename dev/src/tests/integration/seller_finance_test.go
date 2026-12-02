package integration_test

// SOURCE_ONLY: full synthetic paid/native-admission/usage/acceptance/cleanup and
// signed original-refund fixtures. No manual SETTLED/qualification/deadline bypass.
import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"p11.local/compute/client/protocol/devicecontrol"
	"p11.local/compute/internal/disputes"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/internal/payments"
	"p11.local/compute/shared/ids"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type sellerFinanceFixture struct {
	f                                    completionFixture
	s                                    *payments.SellerFinanceService
	refunds                              *originalRefundFixture
	route                                payments.SellerFinanceRoute
	ref                                  string
	buyer, preparer, reviewer, submitter identity.Principal
	calls                                atomic.Int32
	fail                                 bool
	onCall                               func()
}

func financeTestActor(t *testing.T, role, scope string) identity.Principal {
	t.Helper()
	p := user(t)
	p.Scopes = append(p.Scopes, "finance:read", scope)
	exec(t, `INSERT INTO p11.role_grants(id,user_id,role_code,scope_ref,granted_by) VALUES($1,$2,$3,'self',$2)`, ids.New("role"), p.UserID, role)
	return p
}
func originalSellerFinance(t *testing.T, complete, refund bool) *sellerFinanceFixture {
	t.Helper()
	f := completionOriginal(t)
	p := f.payment
	var paymentID string
	if e := db.Pool.QueryRow(ctx, `SELECT id FROM p11.payments WHERE order_id=$1 AND purpose='ORDER' AND state='SETTLED'`, p.order.ID).Scan(&paymentID); e != nil {
		t.Fatal(e)
	}
	paid, e := p.machine.Get(ctx, p.buyer, paymentID)
	if e != nil {
		t.Fatal(e)
	}
	r := &sellerFinanceFixture{f: f, ref: ids.New("froute"), preparer: financeTestActor(t, "FINANCE", "finance:prepare"), reviewer: financeTestActor(t, "PAYMENT_REVIEWER", "finance:review"), submitter: financeTestActor(t, "OPERATOR", "finance:submit")}
	r.preparer.Scopes = append(r.preparer.Scopes, "finance:query")
	r.buyer = f.buyer
	r.buyer.Scopes = append(r.buyer.Scopes, "finance:read", "finance:close")
	r.refunds = refundForOriginalPayment(t, p, paid)
	if complete {
		d := f.register(t)
		f.verify(t)
		if _, e = f.service.Decide(ctx, f.buyer, f.issued.JobID, f.decision(t, d), ids.New("accept")); e != nil {
			t.Fatal(e)
		}
		l := *f.issued.Lease
		report, e := devicecontrol.SignCleanup(f.f.offer.DeviceKey, l, devicecontrol.CleanupWrite{Lease: l.ID, Fence: l.Fence, ManifestHash: outbox.Digest([]byte("synthetic cleanup acknowledgement")), State: "ACKED", WorkStopped: true, TokensRevoked: true, WorkspaceCleared: true, Recorded: time.Now().UTC().Format(time.RFC3339Nano), Profile: devicecontrol.CleanupProfile})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.claims.RecordCleanup(ctx, f.p, l.Attempt, report, ids.New("cleanup")); e != nil {
			t.Fatal(e)
		}
	}
	if complete && refund {
		bill, e := f.service.Bill(ctx, f.buyer, p.order.ID)
		if e != nil {
			t.Fatal(e)
		}
		unused := int64(paid.Amount - bill.Gross)
		if unused > 0 {
			v := r.refunds.create(t, unused, unused)
			if worked, e := r.refunds.service.RecoverOne(ctx); e != nil || !worked {
				t.Fatal("original refund submit", worked, e)
			}
			awaitOriginalRefundQuery(t, v.ID)
			if worked, e := r.refunds.service.RecoverOne(ctx); e != nil || !worked {
				t.Fatal("original refund query", worked, e)
			}
		}
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	r.route = payments.SellerFinanceRoute{Profile: payments.SellerFinanceProfile, Revision: ids.New("frev"), Kind: payments.SellerDirectReceipt, BindingHash: p.binding.Digest(), Evidence: ids.New("evidence"), EvidenceHash: strings.Repeat("a", 64), SellerAccount: "2088000000000001", CostPolicy: "EXPLICIT_ZERO_CHANNEL_COST_1", ValidFrom: now.Add(-time.Minute), ValidUntil: now.Add(time.Hour), ResolveUntil: p.binding.ResolveUntil}
	b, policy := p.binding, p.policy
	scope := map[string]string{"payment_profile": payments.Profile, "seller_id": b.Seller, "app_id": b.AppID, "service_id": b.ServiceID, "environment": b.Environment, "revision": b.Revision, "authority_subject": b.AuthoritySubject, "signing_key_hash": b.SigningKeyHash, "alipay_key_hash": b.AlipayKeyHash, "sku_id": policy.SKU, "mode": policy.Mode, "privacy": policy.Privacy, "collection": policy.Collection, "finance_profile": payments.SellerFinanceProfile, "finance_route_ref": r.ref, "finance_route_revision": r.route.Revision, "finance_route_hash": r.route.Digest(), "finance_kind": r.route.Kind, "commission_bps": "0", "channel_cost_policy": r.route.CostPolicy, "seller_account_hash": outbox.Digest([]byte("P11/FINANCE/ACCOUNT/1\x00" + r.route.SellerAccount)), "platform_commission_account_hash": outbox.Digest([]byte("P11/FINANCE/ACCOUNT/1\x00"))}
	raw, _ := json.Marshal(scope)
	exec(t, `INSERT INTO p11.evidence(id,evidence_type,seller_id,content_ref,digest,scope_snapshot,decision,reviewed_by,valid_from,valid_until) VALUES($1,'ORIGINAL_SELLER_FINANCE_ROUTE_1',$2,$1,$3,$4,'APPROVED',$5,$6,$7)`, r.route.Evidence, b.Seller, r.route.EvidenceHash, raw, r.reviewer.UserID, r.route.ValidFrom, r.route.ResolveUntil)
	keys, e := machineKeys()
	if e != nil {
		t.Fatal(e)
	}
	channel, e := payments.NewAlipaySellerFinance(payments.AlipaySellerFinanceConfig{Channel: payments.AlipayConfig{Binding: b, PrivateKey: keys.app, AlipayPublicKey: &keys.provider.PublicKey, Transport: machineTestTransport(func(request *http.Request) (*http.Response, error) {
		r.calls.Add(1)
		if request.ParseForm() != nil || request.PostForm.Get("method") != "alipay.trade.query" {
			return nil, fmt.Errorf("direct profile attempted a money method")
		}
		if r.onCall != nil {
			r.onCall()
		}
		if r.fail {
			return nil, fmt.Errorf("synthetic lost original query")
		}
		var number, trade string
		if e := db.Pool.QueryRow(ctx, `SELECT original_request_key,channel_reference FROM p11.payments WHERE id=$1`, paid.ID).Scan(&number, &trade); e != nil {
			return nil, e
		}
		fields := map[string]any{"code": "10000", "trade_no": trade, "out_trade_no": number, "trade_status": "TRADE_SUCCESS", "total_amount": "5.00", "receipt_amount": "5.00", "send_pay_date": time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05")}
		node, _ := json.Marshal(fields)
		sum := sha256.Sum256(node)
		signature, e := rsa.SignPKCS1v15(rand.Reader, keys.provider, crypto.SHA256, sum[:])
		if e != nil {
			return nil, e
		}
		envelope := fmt.Sprintf(`{"alipay_trade_query_response":%s,"sign":%q}`, node, base64.StdEncoding.EncodeToString(signature))
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(envelope))}, nil
	})}, Route: r.route})
	if e != nil {
		t.Fatal(e)
	}
	r.s, e = payments.NewSellerFinanceService(p.machine, r.refunds.service, []payments.SellerFinanceRegistration{{Ref: r.ref, OriginalCapability: p.capability, Channel: channel}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := r.s.Close(context.Background()); e != nil {
			t.Error(e)
		}
		if e := channel.Close(context.Background()); e != nil {
			t.Error(e)
		}
	})
	return r
}
func (r *sellerFinanceFixture) close(t *testing.T) payments.SellerFinanceClosure {
	t.Helper()
	o, e := r.s.OrderFinance(ctx, r.buyer, r.f.f.order.ID)
	if e != nil {
		t.Fatal(e)
	}
	v, e := r.s.CloseOrder(ctx, r.buyer, o.Order, payments.SellerFinanceVersion{Version: o.Version}, ids.New("close"))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func (r *sellerFinanceFixture) prepare(t *testing.T) payments.SellerFinanceView {
	t.Helper()
	closed := r.close(t)
	v, e := r.s.Prepare(ctx, r.preparer, payments.SellerFinancePrepare{Order: closed.Order, OrderVersion: closed.Version, Route: r.ref}, ids.New("prepare"))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func (r *sellerFinanceFixture) approve(t *testing.T, v payments.SellerFinanceView) payments.SellerFinanceView {
	t.Helper()
	v, e := r.s.ReviewBatch(ctx, r.reviewer, v.ID, payments.SellerFinanceReview{Version: v.Version, Snapshot: v.Digest, Decision: "APPROVED", Reason: "ORIGINAL_FACTS_CONFIRMED"}, ids.New("review"))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestSellerFinanceCannotCloseActiveExecutionOrInferIncomeFromPayment(t *testing.T) {
	r := originalSellerFinance(t, false, false)
	o, e := r.s.OrderFinance(ctx, r.buyer, r.f.f.order.ID)
	if e != nil || o.Gross != 0 {
		t.Fatal(o, e)
	}
	if _, e = r.s.CloseOrder(ctx, r.buyer, o.Order, payments.SellerFinanceVersion{Version: o.Version}, ids.New("close")); e == nil {
		t.Fatal("active resource silently closed")
	}
	if r.calls.Load() != 0 {
		t.Fatal("unearned service reached finance channel")
	}
}
func TestSellerFinanceRequiresConfirmedOriginalUnusedRefundBeforeBatch(t *testing.T) {
	r := originalSellerFinance(t, true, false)
	v := r.close(t)
	if _, e := r.s.Prepare(ctx, r.preparer, payments.SellerFinancePrepare{Order: v.Order, OrderVersion: v.Version, Route: r.ref}, ids.New("prepare")); e == nil {
		t.Fatal("unreturned unused consideration became seller earnings")
	}
	if r.calls.Load() != 0 {
		t.Fatal("incomplete facts reached channel")
	}
}
func TestSellerFinanceDirectOriginalChainSettlesWithoutASecondPayout(t *testing.T) {
	r := originalSellerFinance(t, true, true)
	v := r.approve(t, r.prepare(t))
	if r.calls.Load() != 0 {
		t.Fatal("preparation/review performed external call")
	}
	key := ids.New("submit")
	in := payments.SellerFinanceVersion{Version: v.Version}
	done, e := r.s.SubmitBatch(ctx, r.submitter, v.ID, in, key)
	if e != nil || done.State != "SETTLED" || done.Credit != 500 || done.Sharing != 0 || r.calls.Load() != 1 {
		t.Fatal(done, e)
	}
	again, e := r.s.SubmitBatch(ctx, r.submitter, v.ID, in, key)
	if e != nil || !again.Replayed || r.calls.Load() != 1 {
		t.Fatal("original replay called channel again", again, e)
	}
	raw, _ := json.Marshal(done)
	if strings.Contains(string(raw), r.route.SellerAccount) {
		t.Fatal("private channel account exposed")
	}
	var n, sum int64
	if e = db.Pool.QueryRow(ctx, `SELECT count(*),COALESCE(sum(e.amount_fen),0)::bigint FROM p11.finance_refund_mirrors m JOIN p11.journal_entries e ON e.journal_id=m.journal_id WHERE m.order_id=$1`, done.Order).Scan(&n, &sum); e != nil || n < 2 || sum != 0 {
		t.Fatal("original refund mirror not balanced", n, sum, e)
	}
}
func TestSellerFinanceSamePreparerCannotReviewEvenWithBothRoles(t *testing.T) {
	r := originalSellerFinance(t, true, true)
	v := r.prepare(t)
	p := r.preparer
	p.Scopes = append(p.Scopes, "finance:review")
	exec(t, `INSERT INTO p11.role_grants(id,user_id,role_code,scope_ref) VALUES($1,$2,'PAYMENT_REVIEWER','self')`, ids.New("role"), p.UserID)
	if _, e := r.s.ReviewBatch(ctx, p, v.ID, payments.SellerFinanceReview{Version: v.Version, Snapshot: v.Digest, Decision: "APPROVED", Reason: "ORIGINAL_FACTS_CONFIRMED"}, ids.New("review")); e == nil {
		t.Fatal("self reviewed batch")
	}
}
func TestSellerFinanceCurrentApprovalRevocationBlocksNewDispatch(t *testing.T) {
	r := originalSellerFinance(t, true, true)
	v := r.approve(t, r.prepare(t))
	exec(t, `UPDATE p11.role_grants SET revoked_at=clock_timestamp() WHERE user_id=$1 AND role_code='PAYMENT_REVIEWER'`, r.reviewer.UserID)
	if _, e := r.s.SubmitBatch(ctx, r.submitter, v.ID, payments.SellerFinanceVersion{Version: v.Version}, ids.New("submit")); e == nil {
		t.Fatal("revoked reviewer authorized dispatch")
	}
	if r.calls.Load() != 0 {
		t.Fatal("revoked batch reached channel")
	}
}
func TestSellerFinanceForeignAccountCannotReadOriginalSettlementOrCloseOrder(t *testing.T) {
	r := originalSellerFinance(t, true, false)
	p := user(t)
	p.Scopes = append(p.Scopes, "finance:read", "finance:close")
	if _, e := r.s.OrderFinance(ctx, p, r.f.f.order.ID); e == nil {
		t.Fatal("foreign order finance exposed")
	}
	if _, e := r.s.CloseOrder(ctx, p, r.f.f.order.ID, payments.SellerFinanceVersion{Version: 1}, ids.New("close")); e == nil {
		t.Fatal("foreign order closed")
	}
}
func TestSellerFinanceNewDisputeBlocksApprovalOfOriginalBatch(t *testing.T) {
	r := originalSellerFinance(t, true, true)
	v := r.prepare(t)
	policy := disputePolicyFixture(t)
	s, e := disputes.New(disputes.Config{DB: db, Policy: policy})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	p := disputeActor(r.buyer)
	_, e = s.Open(ctx, p, disputes.OpenInput{Order: v.Order, ExpectedVersion: v.Snapshot.OrderVersion, Policy: policy.ID, Reason: "BILLING_OR_PAYMENT", Statement: "请核对原金额", Consent: disputes.StatementConsent, Resolution: "EXPLANATION"}, ids.New("dispute"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.s.ReviewBatch(ctx, r.reviewer, v.ID, payments.SellerFinanceReview{Version: v.Version, Snapshot: v.Digest, Decision: "APPROVED", Reason: "ORIGINAL_FACTS_CONFIRMED"}, ids.New("approve")); e == nil {
		t.Fatal("new original hold ignored")
	}
}
func TestSellerFinanceUnknownReadRecoversOriginalBatchWithoutNewDispatch(t *testing.T) {
	r := originalSellerFinance(t, true, true)
	v := r.approve(t, r.prepare(t))
	r.fail = true
	pending, e := r.s.SubmitBatch(ctx, r.submitter, v.ID, payments.SellerFinanceVersion{Version: v.Version}, ids.New("submit"))
	if e != nil || pending.State != "UNKNOWN" || r.calls.Load() != 1 {
		t.Fatal(pending, e)
	}
	r.fail = false
	var next time.Time
	if e = db.Pool.QueryRow(ctx, `SELECT next_query_at FROM p11.finance_batch_contexts WHERE batch_id=$1`, v.ID).Scan(&next); e != nil {
		t.Fatal(e)
	}
	timer := time.NewTimer(time.Until(next) + 25*time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		t.Fatal("actual finance query horizon")
	case <-timer.C:
	}
	if worked, e := r.s.RecoverFinanceOne(ctx); e != nil || !worked {
		t.Fatal(worked, e)
	}
	done, e := r.s.GetBatch(ctx, r.preparer, v.ID, false, true)
	if e != nil || done.State != "SETTLED" || r.calls.Load() != 2 {
		t.Fatal(done, e)
	}
	var n int
	if e = db.Pool.QueryRow(ctx, `SELECT count(*) FROM p11.finance_dispatches WHERE batch_id=$1`, v.ID).Scan(&n); e != nil || n != 1 {
		t.Fatal("recovery created another dispatch", n, e)
	}
}
func TestSellerFinanceOriginalCreditCanStillRecordAfterDisputeDuringQuery(t *testing.T) {
	r := originalSellerFinance(t, true, true)
	v := r.approve(t, r.prepare(t))
	policy := disputePolicyFixture(t)
	s, e := disputes.New(disputes.Config{DB: db, Policy: policy})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	r.onCall = func() {
		if _, e := s.Open(ctx, disputeActor(r.buyer), disputes.OpenInput{Order: v.Order, ExpectedVersion: v.Snapshot.OrderVersion, Policy: policy.ID, Reason: "BILLING_OR_PAYMENT", Statement: "保留原渠道事实并继续核对", Consent: disputes.StatementConsent, Resolution: "EXPLANATION"}, ids.New("dispute")); e != nil {
			t.Error(e)
		}
	}
	done, e := r.s.SubmitBatch(ctx, r.submitter, v.ID, payments.SellerFinanceVersion{Version: v.Version}, ids.New("submit"))
	if e != nil || done.State != "SETTLED" || done.Credit != 500 {
		t.Fatal("true original credit erased by new dispute", done, e)
	}
}
