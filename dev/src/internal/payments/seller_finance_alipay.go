package payments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"p11.local/compute/shared/strictjson"
	"time"
)

type AlipaySellerFinanceConfig struct {
	Channel AlipayConfig
	Route   SellerFinanceRoute
}
type AlipaySellerFinance struct {
	channel *Alipay
	route   SellerFinanceRoute
}

func (c AlipaySellerFinanceConfig) Format(w fmt.State, _ rune) {
	_, _ = io.WriteString(w, "[seller finance configuration redacted]")
}
func (c AlipaySellerFinanceConfig) MarshalJSON() ([]byte, error) {
	return []byte(`{"redacted":true}`), nil
}
func (a *AlipaySellerFinance) Format(w fmt.State, _ rune) {
	_, _ = io.WriteString(w, "[original seller finance channel redacted]")
}
func (a *AlipaySellerFinance) MarshalJSON() ([]byte, error) { return []byte(`{"redacted":true}`), nil }
func NewAlipaySellerFinance(c AlipaySellerFinanceConfig) (*AlipaySellerFinance, error) {
	now := time.Now()
	if c.Channel.Now != nil {
		now = c.Channel.Now()
	}
	if !c.Route.ValidAt(c.Channel.Binding, now, false) {
		return nil, ErrBinding
	}
	a, e := NewAlipay(c.Channel)
	if e != nil {
		return nil, e
	}
	a.financeOnly = c.Route.Kind
	return &AlipaySellerFinance{a, c.Route}, nil
}
func (a *AlipaySellerFinance) Close(ctx context.Context) error {
	if a == nil || a.channel == nil {
		return nil
	}
	return a.channel.Close(ctx)
}
func (a *AlipaySellerFinance) unresolved(i SellerFinanceIntent, code string) financeObservation {
	return financeObservation{intentHash: i.Digest(), kind: "UNRESOLVED", code: code, observed: a.channel.now().UTC().Truncate(time.Microsecond)}
}
func (a *AlipaySellerFinance) observation(i SellerFinanceIntent, r *verifiedRPCReply, method, kind string) financeObservation {
	h := sha256.Sum256(r.node)
	return financeObservation{intentHash: i.Digest(), kind: kind, method: method, evidence: hex.EncodeToString(h[:]), observed: a.channel.now().UTC().Truncate(time.Microsecond), receipt: newReceiptState(r.envelope)}
}
func (a *AlipaySellerFinance) Submit(ctx context.Context, i SellerFinanceIntent) (financeObservation, error) {
	if a == nil || a.channel == nil || !i.bound(a.route, a.channel.binding) || !a.route.ValidAt(a.channel.binding, a.channel.now(), true) {
		return financeObservation{}, ErrBinding
	}
	if a.route.Kind == SellerDirectReceipt || i.Commission == 0 {
		return a.Query(ctx, i)
	}
	// This is a formally approved ORIGINAL seller's commission sharing, not a
	// platform-owned merchant paying a different C2C seller via an ordinary transfer.
	amountText, _ := Yuan(i.Commission)
	biz := map[string]any{"trade_no": i.Trade, "out_request_no": i.RequestKey, "royalty_mode": "async", "royalty_parameters": []map[string]string{{"royalty_type": "transfer", "trans_out_type": "userId", "trans_out": a.route.SellerAccount, "trans_in_type": "userId", "trans_in": a.route.PlatformAccount, "amount": amountText, "desc": "原订单已公示平台服务费"}}}
	r, code, e := a.channel.call(ctx, sellerRoyaltyMethod, biz)
	if e != nil {
		return a.unresolved(i, code), e
	}
	defer r.close()
	var fields map[string]json.RawMessage
	var trade, settle string
	if strictjson.Decode(r.node, &fields, MaximumChannelResponse) != nil || json.Unmarshal(fields["trade_no"], &trade) != nil || trade != i.Trade || json.Unmarshal(fields["settle_no"], &settle) != nil || !reference.MatchString(settle) {
		return a.unresolved(i, "ORIGINAL_SHARING_ACCEPTANCE_UNRESOLVED"), ErrUnknown
	}
	// Synchronous API success is acceptance only; only a later original query of
	// the single exact recipient/detail can confirm the commission movement.
	return a.observation(i, r, sellerRoyaltyMethod, "SHARING_ACCEPTED_NOT_SETTLED"), nil
}
func (a *AlipaySellerFinance) Query(ctx context.Context, i SellerFinanceIntent) (financeObservation, error) {
	if a == nil || a.channel == nil || !i.bound(a.route, a.channel.binding) || !a.route.ValidAt(a.channel.binding, a.channel.now(), false) {
		return financeObservation{}, ErrBinding
	}
	if a.route.Kind == SellerDirectReceipt || i.Commission == 0 {
		return a.queryDirect(ctx, i)
	}
	r, code, e := a.channel.call(ctx, sellerRoyaltyQueryMethod, map[string]string{"trade_no": i.Trade, "out_request_no": i.RequestKey})
	if e != nil {
		return a.unresolved(i, code), e
	}
	defer r.close()
	var fields map[string]json.RawMessage
	var number string
	var details []map[string]json.RawMessage
	if strictjson.Decode(r.node, &fields, MaximumChannelResponse) != nil || json.Unmarshal(fields["out_request_no"], &number) != nil || number != i.RequestKey || strictjson.Decode(fields["royalty_detail_list"], &details, MaximumChannelResponse) != nil || len(details) != 1 {
		return a.unresolved(i, "ORIGINAL_SHARING_QUERY_UNRESOLVED"), ErrUnknown
	}
	d := details[0]
	var operation, state, recipient, openID, recipientType, amount, detail string
	if json.Unmarshal(d["operation_type"], &operation) != nil || operation != "transfer" || json.Unmarshal(d["trans_in"], &recipient) != nil || recipient != a.route.PlatformAccount || json.Unmarshal(d["trans_in_type"], &recipientType) != nil || recipientType != "userId" || json.Unmarshal(d["amount"], &amount) != nil || json.Unmarshal(d["state"], &state) != nil || json.Unmarshal(d["detail_id"], &detail) != nil || !reference.MatchString(detail) {
		return a.unresolved(i, "ORIGINAL_SHARING_DETAIL_UNRESOLVED"), ErrUnknown
	}
	if v := d["trans_in_open_id"]; v != nil && (json.Unmarshal(v, &openID) != nil || openID != "") {
		return a.unresolved(i, "ORIGINAL_SHARING_ACCOUNT_NAMESPACE_CHANGED"), ErrUnknown
	}
	fen, e := parseRefundYuan(amount, false)
	if e != nil || fen != i.Commission {
		return a.unresolved(i, "ORIGINAL_SHARING_AMOUNT_MISMATCH"), ErrUnknown
	}
	kind := "SHARING_PROCESSING"
	switch state {
	case "SUCCESS":
		kind = "SHARING_CONFIRMED"
	case "FAIL":
		kind = "SHARING_CONFIRMED_FAILED"
	case "PROCESSING":
	default:
		return a.unresolved(i, "ORIGINAL_SHARING_STATUS_UNRESOLVED"), ErrUnknown
	}
	o := a.observation(i, r, sellerRoyaltyQueryMethod, kind)
	o.amount = fen
	return o, nil
}
func (a *AlipaySellerFinance) queryDirect(ctx context.Context, i SellerFinanceIntent) (financeObservation, error) {
	r, code, e := a.channel.call(ctx, sellerReceiptMethod, map[string]string{"out_trade_no": i.Original.OutTradeNo, "trade_no": i.Trade})
	if e != nil {
		return a.unresolved(i, code), e
	}
	defer r.close()
	var fields map[string]json.RawMessage
	var trade, number, state, total, receipt, paidAt string
	if strictjson.Decode(r.node, &fields, MaximumChannelResponse) != nil || json.Unmarshal(fields["trade_no"], &trade) != nil || trade != i.Trade || json.Unmarshal(fields["out_trade_no"], &number) != nil || number != i.Original.OutTradeNo || json.Unmarshal(fields["trade_status"], &state) != nil || (state != "TRADE_SUCCESS" && state != "TRADE_FINISHED") || json.Unmarshal(fields["total_amount"], &total) != nil || json.Unmarshal(fields["receipt_amount"], &receipt) != nil || json.Unmarshal(fields["send_pay_date"], &paidAt) != nil {
		return a.unresolved(i, "ORIGINAL_SELLER_RECEIPT_UNRESOLVED"), ErrUnknown
	}
	amount, e := parseRefundYuan(total, false)
	if e != nil || amount != i.Collected {
		return a.unresolved(i, "ORIGINAL_TRADE_AMOUNT_MISMATCH"), ErrUnknown
	}
	received, e := parseRefundYuan(receipt, true)
	if e != nil {
		return a.unresolved(i, "ORIGINAL_RECEIPT_AMOUNT_UNRESOLVED"), ErrUnknown
	}
	when, e := time.ParseInLocation("2006-01-02 15:04:05", paidAt, time.FixedZone("CST", 8*3600))
	if e != nil || when.After(a.channel.now().Add(time.Minute)) {
		return a.unresolved(i, "ORIGINAL_RECEIPT_TIME_UNRESOLVED"), ErrUnknown
	}
	kind := "DIRECT_ORIGINAL_CREDIT_CONFIRMED"
	for _, key := range []string{"trans_currency", "settle_currency"} {
		if value, ok := fields[key]; ok {
			var currency string
			if json.Unmarshal(value, &currency) != nil || currency != "CNY" {
				return a.unresolved(i, "ORIGINAL_CURRENCY_UNRESOLVED"), ErrUnknown
			}
		}
	}
	feeConflict := false
	if value, ok := fields["charge_amount"]; ok {
		var charge string
		if json.Unmarshal(value, &charge) != nil {
			return a.unresolved(i, "ORIGINAL_FEE_UNRESOLVED"), ErrUnknown
		}
		fee, e := parseRefundYuan(charge, true)
		if e != nil {
			return a.unresolved(i, "ORIGINAL_FEE_UNRESOLVED"), ErrUnknown
		}
		feeConflict = fee != 0
	}
	if received != i.Collected || feeConflict {
		kind = "DIRECT_RECEIPT_DISCREPANCY"
	}
	o := a.observation(i, r, sellerReceiptMethod, kind)
	o.amount = received
	return o, nil
}
