package payments

// Seller finance is a separate original-transaction capability. It never
// turns a Machine Pay verification into a second payment to the seller.
import (
	"encoding/json"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/money"
	"time"
)

const SellerFinanceProfile = "P11_ORIGINAL_SELLER_FINANCE_1"
const SellerDirectReceipt = "SELLER_DIRECT_RECEIPT_1"
const SellerOriginalRoyalty = "ORIGINAL_SELLER_ROYALTY_1"
const sellerReceiptMethod = "alipay.trade.query"
const sellerRoyaltyMethod = "alipay.trade.order.settle"
const sellerRoyaltyQueryMethod = "alipay.trade.order.settle.query"

type SellerFinanceRoute struct {
	Profile         string    `json:"profile_id"`
	Revision        string    `json:"revision"`
	Kind            string    `json:"kind"`
	BindingHash     string    `json:"original_binding_hash"`
	Evidence        string    `json:"evidence_ref"`
	EvidenceHash    string    `json:"evidence_hash"`
	SellerAccount   string    `json:"seller_account_id"`
	PlatformAccount string    `json:"platform_commission_account_id,omitempty"`
	CommissionBPS   int64     `json:"commission_bps"`
	CostPolicy      string    `json:"channel_cost_policy"`
	ValidFrom       time.Time `json:"valid_from"`
	ValidUntil      time.Time `json:"valid_until"`
	ResolveUntil    time.Time `json:"resolve_until"`
}

func sellerAccount(v string) bool {
	if len(v) != 16 || v[:4] != "2088" {
		return false
	}
	for _, c := range v {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
func (r SellerFinanceRoute) ValidAt(b Binding, now time.Time, submit bool) bool {
	if r.Profile != SellerFinanceProfile || !ids.Valid(r.Revision) || !ids.Valid(r.Evidence) || !hashPattern.MatchString(r.EvidenceHash) || r.BindingHash != b.Digest() || !sellerAccount(r.SellerAccount) || r.CostPolicy != "EXPLICIT_ZERO_CHANNEL_COST_1" || r.CommissionBPS < 0 || r.CommissionBPS > 10000 || !r.ValidUntil.After(r.ValidFrom) || r.ResolveUntil.Before(r.ValidUntil) || r.ResolveUntil.After(b.ResolveUntil) || now.Before(r.ValidFrom) || !now.Before(r.ResolveUntil) || submit && !now.Before(r.ValidUntil) {
		return false
	}
	switch r.Kind {
	case SellerDirectReceipt:
		return r.CommissionBPS == 0 && r.PlatformAccount == ""
	case SellerOriginalRoyalty:
		return r.CommissionBPS > 0 && sellerAccount(r.PlatformAccount) && r.PlatformAccount != r.SellerAccount
	default:
		return false
	}
}
func (r SellerFinanceRoute) Digest() string { raw, _ := json.Marshal(r); return outbox.Digest(raw) }

type SellerFinanceIntent struct {
	Original        Scope     `json:"original"`
	Batch           string    `json:"batch_id"`
	Kind            string    `json:"kind"`
	RouteHash       string    `json:"route_hash"`
	RequestKey      string    `json:"original_request_key"`
	Trade           string    `json:"original_trade_no"`
	Collected       money.Fen `json:"collected_fen"`
	Gross           money.Fen `json:"gross_fen"`
	Commission      money.Fen `json:"commission_fen"`
	SellerNet       money.Fen `json:"seller_net_fen"`
	ConfirmedRefund money.Fen `json:"confirmed_refund_fen"`
	SnapshotHash    string    `json:"snapshot_hash"`
}

func (i SellerFinanceIntent) Digest() string { raw, _ := json.Marshal(i); return outbox.Digest(raw) }
func (i SellerFinanceIntent) bound(r SellerFinanceRoute, b Binding) bool {
	if r.CommissionBPS < 0 || r.CommissionBPS > 10000 || !i.Original.Valid() || i.Original.Purpose != "ORDER" || i.Original.BindingHash != b.Digest() || i.Original.Seller != b.Seller || !ids.Valid(i.Batch) || i.Kind != r.Kind || i.RouteHash != r.Digest() || !merchantNumber.MatchString(i.RequestKey) || !transactionNumber.MatchString(i.Trade) || i.Collected < 1 || i.Collected > 5000 || i.Gross < 1 || i.Gross > i.Collected || i.Commission < 0 || i.Commission > i.Gross || i.SellerNet != i.Gross-i.Commission || i.ConfirmedRefund != i.Collected-i.Gross || !hashPattern.MatchString(i.SnapshotHash) {
		return false
	}
	commission := money.Fen(int64(i.Gross) * r.CommissionBPS / 10000)
	return commission == i.Commission && (r.Kind != SellerDirectReceipt || i.Commission == 0)
}

type financeObservation struct {
	intentHash, kind, method, evidence, code string
	amount                                   money.Fen
	observed                                 time.Time
	receipt                                  *receiptState
}

func (o financeObservation) Close() { Observation{receipt: o.receipt}.Close() }
