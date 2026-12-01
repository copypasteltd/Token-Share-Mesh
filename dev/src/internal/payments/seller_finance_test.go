package payments

// SOURCE_ONLY. Signed synthetic envelopes/transport; no real seller, channel,
// funds, database, model or native runtime is exercised by this source stage.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"p11.local/compute/shared/money"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type financeFixture struct {
	payment *payFixture
	route   SellerFinanceRoute
	intent  SellerFinanceIntent
	channel *AlipaySellerFinance
	calls   atomic.Int32
	fields  func(map[string]any)
}

func newFinanceFixture(t *testing.T, kind string) *financeFixture {
	t.Helper()
	p := fixture(t, nil)
	r := SellerFinanceRoute{Profile: SellerFinanceProfile, Revision: "finance_revision", Kind: kind, BindingHash: p.binding.Digest(), Evidence: "evidence_finance", EvidenceHash: strings.Repeat("e", 64), SellerAccount: "2088000000000001", CostPolicy: "EXPLICIT_ZERO_CHANNEL_COST_1", ValidFrom: p.now.Add(-time.Hour), ValidUntil: p.now.Add(time.Hour), ResolveUntil: p.binding.ResolveUntil}
	commission := int64(0)
	if kind == SellerOriginalRoyalty {
		r.PlatformAccount = "2088000000000002"
		r.CommissionBPS = 1000
		commission = 40
	}
	f := &financeFixture{payment: p, route: r}
	f.intent = SellerFinanceIntent{Original: p.intent.Scope, Batch: "batch_original", Kind: kind, RouteHash: r.Digest(), RequestKey: "SF_original", Trade: strings.Repeat("1", 32), Collected: 500, Gross: 400, Commission: money.Fen(commission), SellerNet: money.Fen(400 - commission), ConfirmedRefund: 100, SnapshotHash: strings.Repeat("f", 64)}
	var e error
	f.channel, e = NewAlipaySellerFinance(AlipaySellerFinanceConfig{Channel: AlipayConfig{Binding: p.binding, PrivateKey: p.application, AlipayPublicKey: &p.provider.PublicKey, Now: func() time.Time { return p.now }, Transport: tripFunc(func(request *http.Request) (*http.Response, error) {
		f.calls.Add(1)
		if request.ParseForm() != nil {
			return nil, errors.New("synthetic finance form")
		}
		method := request.PostForm.Get("method")
		fields := map[string]any{"code": "10000", "trade_no": f.intent.Trade, "out_trade_no": f.intent.Original.OutTradeNo, "trade_status": "TRADE_SUCCESS", "total_amount": "5.00", "receipt_amount": "5.00", "send_pay_date": p.now.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05")}
		if method == sellerRoyaltyMethod {
			fields = map[string]any{"code": "10000", "trade_no": f.intent.Trade, "settle_no": "settle_original"}
		}
		if method == sellerRoyaltyQueryMethod {
			fields = map[string]any{"code": "10000", "out_request_no": f.intent.RequestKey, "royalty_detail_list": []map[string]string{{"operation_type": "transfer", "state": "SUCCESS", "trans_in": r.PlatformAccount, "trans_in_type": "userId", "amount": "0.40", "detail_id": "detail_original"}}}
		}
		if f.fields != nil {
			f.fields(fields)
		}
		raw, _ := json.Marshal(fields)
		return p.signed(t, method, raw), nil
	})}, Route: r})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if f.channel.Close(context.Background()) != nil {
			t.Error("finance channel not joined")
		}
	})
	return f
}
func TestFinanceRouteRequiresExactOriginalMerchantAndIndependentFiniteCostPolicy(t *testing.T) {
	f := newFinanceFixture(t, SellerDirectReceipt)
	for _, change := range []func(*SellerFinanceRoute){func(r *SellerFinanceRoute) { r.BindingHash = strings.Repeat("0", 64) }, func(r *SellerFinanceRoute) { r.CostPolicy = "ASSUME_ZERO" }, func(r *SellerFinanceRoute) { r.CommissionBPS = 100 }, func(r *SellerFinanceRoute) { r.ResolveUntil = f.payment.binding.ResolveUntil.Add(time.Second) }, func(r *SellerFinanceRoute) { r.SellerAccount = "ordinary_account" }} {
		r := f.route
		change(&r)
		if r.ValidAt(f.payment.binding, f.payment.now, true) {
			t.Fatal("unbound merchant/cost/horizon accepted")
		}
	}
}
func TestDirectFinanceAdapterNeverAcquiresPaymentRefundOrRoyaltyMethods(t *testing.T) {
	f := newFinanceFixture(t, SellerDirectReceipt)
	for _, method := range []string{precreateMethod, verifyMethod, refundMethod, refundQueryMethod, sellerRoyaltyMethod, sellerRoyaltyQueryMethod} {
		if f.channel.channel.permitsMethod(method) {
			t.Fatal("direct receipt acquired money method", method)
		}
	}
	if f.payment.channel.permitsMethod(sellerReceiptMethod) {
		t.Fatal("Machine Pay gained finance methods")
	}
}
func TestDirectFinanceSubmitOnlyQueriesTheOriginalSellerCredit(t *testing.T) {
	f := newFinanceFixture(t, SellerDirectReceipt)
	o, e := f.channel.Submit(context.Background(), f.intent)
	defer o.Close()
	if e != nil || o.kind != "DIRECT_ORIGINAL_CREDIT_CONFIRMED" || o.method != sellerReceiptMethod || o.amount != 500 || f.calls.Load() != 1 {
		t.Fatal(o.kind, o.amount, e)
	}
}
func TestFinanceIntentCannotRetargetSellerContractOrRefundAmount(t *testing.T) {
	f := newFinanceFixture(t, SellerDirectReceipt)
	for _, change := range []func(*SellerFinanceIntent){func(i *SellerFinanceIntent) { i.Original.Seller = "seller_other" }, func(i *SellerFinanceIntent) { i.Original.BindingHash = strings.Repeat("0", 64) }, func(i *SellerFinanceIntent) { i.ConfirmedRefund++ }, func(i *SellerFinanceIntent) { i.RouteHash = strings.Repeat("0", 64) }, func(i *SellerFinanceIntent) { i.SellerNet++ }, func(i *SellerFinanceIntent) { i.Trade = "not_original" }} {
		i := f.intent
		change(&i)
		if _, e := f.channel.Submit(context.Background(), i); e == nil {
			t.Fatal("changed original scope accepted")
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("unbound scope reached channel")
	}
}
func TestDirectReceiptMissingDateOrAmountRemainsUnknown(t *testing.T) {
	for _, field := range []string{"receipt_amount", "send_pay_date", "out_trade_no", "trade_no"} {
		f := newFinanceFixture(t, SellerDirectReceipt)
		f.fields = func(v map[string]any) { delete(v, field) }
		o, e := f.channel.Query(context.Background(), f.intent)
		o.Close()
		if e == nil || o.kind != "UNRESOLVED" {
			t.Fatal("incomplete signed receipt became credit", field)
		}
	}
}
func TestDirectReceiptDifferenceIsArchivedAsDiscrepancyWithoutInventedNet(t *testing.T) {
	f := newFinanceFixture(t, SellerDirectReceipt)
	f.fields = func(v map[string]any) { v["receipt_amount"] = "4.99" }
	o, e := f.channel.Query(context.Background(), f.intent)
	defer o.Close()
	if e != nil || o.kind != "DIRECT_RECEIPT_DISCREPANCY" || o.amount != 499 || o.receipt == nil {
		t.Fatal(o.kind, o.amount, e)
	}
}
func TestRoyaltyAcceptanceNeverMeansCompletedSharing(t *testing.T) {
	f := newFinanceFixture(t, SellerOriginalRoyalty)
	o, e := f.channel.Submit(context.Background(), f.intent)
	defer o.Close()
	if e != nil || o.kind != "SHARING_ACCEPTED_NOT_SETTLED" || o.amount != 0 {
		t.Fatal("request acceptance became money confirmation", o.kind, e)
	}
}
func TestRoyaltyQueryRequiresSingleExactRecipientOriginalNumberAndAmount(t *testing.T) {
	for _, change := range []func(map[string]any){func(v map[string]any) { v["out_request_no"] = "other_original" }, func(v map[string]any) {
		v["royalty_detail_list"] = []map[string]string{{"operation_type": "transfer", "state": "SUCCESS", "trans_in": "2088000000000003", "trans_in_type": "userId", "amount": "0.40", "detail_id": "detail_original"}}
	}, func(v map[string]any) {
		v["royalty_detail_list"] = []map[string]string{{"operation_type": "transfer", "state": "SUCCESS", "trans_in": "2088000000000002", "trans_in_type": "userId", "amount": "0.41", "detail_id": "detail_original"}}
	}, func(v map[string]any) { v["royalty_detail_list"] = []map[string]string{} }} {
		f := newFinanceFixture(t, SellerOriginalRoyalty)
		f.fields = change
		o, e := f.channel.Query(context.Background(), f.intent)
		o.Close()
		if e == nil {
			t.Fatal("foreign/incomplete sharing confirmed")
		}
	}
}
func TestRoyaltyQueryProcessingAndFailureStaySeparateFromConfirmedSuccess(t *testing.T) {
	for state, want := range map[string]string{"SUCCESS": "SHARING_CONFIRMED", "FAIL": "SHARING_CONFIRMED_FAILED", "PROCESSING": "SHARING_PROCESSING"} {
		f := newFinanceFixture(t, SellerOriginalRoyalty)
		f.fields = func(v map[string]any) { v["royalty_detail_list"].([]map[string]string)[0]["state"] = state }
		o, e := f.channel.Query(context.Background(), f.intent)
		o.Close()
		if e != nil || o.kind != want {
			t.Fatal(state, o.kind, e)
		}
	}
}
func TestRoyaltyOpenIDCannotBeSilentlyMatchedAsLegacyUserID(t *testing.T) {
	f := newFinanceFixture(t, SellerOriginalRoyalty)
	f.fields = func(v map[string]any) {
		v["royalty_detail_list"].([]map[string]string)[0]["trans_in_open_id"] = "different_namespace"
	}
	o, e := f.channel.Query(context.Background(), f.intent)
	o.Close()
	if e == nil {
		t.Fatal("account namespace silently changed")
	}
}
func TestFinanceReceiptArchiveBindsBatchGenerationAndOriginalIntent(t *testing.T) {
	f := newFinanceFixture(t, SellerDirectReceipt)
	o, e := f.channel.Query(context.Background(), f.intent)
	if e != nil {
		t.Fatal(e)
	}
	defer o.Close()
	v, e := NewVault("finance_archive", map[string][]byte{"finance_archive": bytes.Repeat([]byte{61}, 32)})
	if e != nil {
		t.Fatal(e)
	}
	defer v.Close()
	encoded, e := v.sealFinanceReceipt(f.intent, 1, o)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := v.openFinanceReceipt(f.intent, 1, encoded)
	if e != nil {
		t.Fatal(e)
	}
	defer clear(raw)
	if _, e = verifyFinanceArchive(raw, sellerReceiptMethod, o.evidence, &f.payment.provider.PublicKey); e != nil {
		t.Fatal(e)
	}
	if _, e = v.openFinanceReceipt(f.intent, 2, encoded); e == nil {
		t.Fatal("archive generation retargeted")
	}
	i := f.intent
	i.Batch = "batch_other"
	if _, e = v.openFinanceReceipt(i, 1, encoded); e == nil {
		t.Fatal("archive batch retargeted")
	}
}
func TestFinanceClosedObservationCannotBeArchivedAgain(t *testing.T) {
	f := newFinanceFixture(t, SellerDirectReceipt)
	o, e := f.channel.Query(context.Background(), f.intent)
	if e != nil {
		t.Fatal(e)
	}
	o.Close()
	v, e := NewVault("finance_archive", map[string][]byte{"finance_archive": bytes.Repeat([]byte{62}, 32)})
	if e != nil {
		t.Fatal(e)
	}
	defer v.Close()
	if _, e = v.sealFinanceReceipt(f.intent, 1, o); e == nil {
		t.Fatal("closed raw envelope retained")
	}
}
func TestFinanceExpiredNewUseStillAllowsApprovedOriginalQueryHorizon(t *testing.T) {
	f := newFinanceFixture(t, SellerDirectReceipt)
	f.payment.now = f.route.ValidUntil.Add(time.Second)
	if _, e := f.channel.Submit(context.Background(), f.intent); e == nil {
		t.Fatal("expired new submission accepted")
	}
	o, e := f.channel.Query(context.Background(), f.intent)
	defer o.Close()
	if e != nil {
		t.Fatal("original read resolution blocked", e)
	}
}
func TestDirectReceiptCannotHideNonzeroReportedChannelFee(t *testing.T) {
	f := newFinanceFixture(t, SellerDirectReceipt)
	f.fields = func(v map[string]any) { v["charge_amount"] = "0.01" }
	o, e := f.channel.Query(context.Background(), f.intent)
	defer o.Close()
	if e != nil || o.kind != "DIRECT_RECEIPT_DISCREPANCY" {
		t.Fatal("reported cost silently treated as zero", o.kind, e)
	}
}
func TestSellerFinanceServiceCloseCancelsAndActuallyJoinsOwnedWork(t *testing.T) {
	life, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &Machine{life: life, cancel: cancel, done: make(chan struct{})}
	owned, stop := context.WithCancel(context.Background())
	s := &SellerFinanceService{machine: m, life: owned, cancel: stop, done: make(chan struct{})}
	work, end, e := s.enter(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	closed := make(chan error, 1)
	go func() { closed <- s.Close(context.Background()) }()
	<-work.Done()
	select {
	case <-closed:
		t.Fatal("finance close returned before actual work joined")
	default:
	}
	end()
	if e = <-closed; e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.enter(context.Background()); e == nil {
		t.Fatal("closed finance service accepted work")
	}
}
