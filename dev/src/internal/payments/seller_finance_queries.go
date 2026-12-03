package payments

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/money"
	"sort"
	"strconv"
	"time"
)

type SellerFinanceOrder struct {
	Environment string             `json:"environment,omitempty"`
	Order       string             `json:"order_id"`
	Version     int64              `json:"order_version"`
	Closed      bool               `json:"closed"`
	Gross       money.Fen          `json:"earned_gross_fen"`
	Commission  money.Fen          `json:"accrued_commission_fen"`
	Provisional money.Fen          `json:"provisional_seller_fen"`
	Refund      money.Fen          `json:"confirmed_refund_fen"`
	Batch       *SellerFinanceView `json:"batch,omitempty"`
	Meaning     string             `json:"meaning"`
}
type SellerFinanceHistoryEntry struct {
	ID      string    `json:"action_id"`
	Version int64     `json:"case_version"`
	Action  string    `json:"action"`
	State   string    `json:"state"`
	Created time.Time `json:"created_at"`
}
type SellerFinanceHistory struct {
	Batch string                      `json:"batch_id"`
	Items []SellerFinanceHistoryEntry `json:"items"`
	Next  *string                     `json:"next_cursor"`
}
type SellerFinanceItem struct {
	ID            string    `json:"item_id"`
	Qualification string    `json:"qualification_id"`
	Journal       string    `json:"journal_id"`
	Gross         money.Fen `json:"gross_fen"`
	Commission    money.Fen `json:"commission_fen"`
	Cost          money.Fen `json:"channel_cost_fen"`
	Net           money.Fen `json:"seller_net_fen"`
	State         string    `json:"state"`
}
type SellerFinanceItems struct {
	Batch string              `json:"batch_id"`
	Items []SellerFinanceItem `json:"items"`
	Next  *string             `json:"next_cursor"`
}
type SellerFinanceIssue struct {
	ID         string    `json:"issue_id"`
	Reason     string    `json:"reason_code"`
	Generation int64     `json:"query_generation"`
	Created    time.Time `json:"created_at"`
}
type SellerFinanceIssues struct {
	Batch string               `json:"batch_id"`
	Items []SellerFinanceIssue `json:"items"`
	Next  *string              `json:"next_cursor"`
}

func financeAnyStaff(ctx context.Context, tx pgx.Tx, p identity.Principal) error {
	if e := financeAccount(ctx, tx, p, "finance:read"); e != nil {
		return e
	}
	for _, role := range []string{"FINANCE", "PAYMENT_REVIEWER", "OPERATOR", "AUDITOR"} {
		if identity.RequireRoleTx(ctx, tx, p, "finance:read", role, true) == nil {
			return nil
		}
	}
	return fault.New(fault.Forbidden, "Current financial staff required")
}
func (s *SellerFinanceService) OrderFinance(ctx context.Context, p identity.Principal, id string) (SellerFinanceOrder, error) {
	v := SellerFinanceOrder{}
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	if !ids.Valid(id) {
		return v, ErrIntent
	}
	e = s.machine.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		o, e := machineOrderTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if e = financeRead(ctx, tx, p, o); e != nil {
			return e
		}
		if e = tx.QueryRow(ctx, `SELECT COALESCE((SELECT environment FROM p11.payments WHERE order_id=$1 AND purpose='ORDER' AND state='SETTLED' ORDER BY id LIMIT 1),'')`, id).Scan(&v.Environment); e != nil {
			return e
		}
		v.Order, v.Version, v.Closed, v.Meaning = o.ID, o.Version, o.State == "CLOSED", "EARNED_PROVISIONAL_AND_ORIGINAL_CHANNEL_FACTS_ARE_SEPARATE"
		e = tx.QueryRow(ctx, `SELECT COALESCE(sum(gross_fen),0)::bigint,COALESCE(sum(commission_fen),0)::bigint,COALESCE(sum(provisional_seller_fen),0)::bigint FROM(SELECT gross_fen,commission_fen,provisional_seller_fen FROM p11.accepted_usage_settlements WHERE order_id=$1 UNION ALL SELECT gross_fen,commission_fen,provisional_seller_fen FROM p11.accepted_rental_settlements WHERE order_id=$1) accepted`, id).Scan(&v.Gross, &v.Commission, &v.Provisional)
		if e != nil {
			return e
		}
		if e = tx.QueryRow(ctx, `SELECT COALESCE(sum(amount_fen),0)::bigint FROM p11.refunds WHERE order_id=$1 AND state='SUCCEEDED'`, id).Scan(&v.Refund); e != nil {
			return e
		}
		var batch string
		e = tx.QueryRow(ctx, `SELECT batch_id FROM p11.finance_batch_contexts WHERE order_id=$1`, id).Scan(&batch)
		if e == pgx.ErrNoRows {
			return nil
		}
		if e != nil {
			return e
		}
		r, e := financeRecordTx(ctx, tx, batch)
		if e != nil {
			return e
		}
		view := r.view()
		v.Batch = &view
		return nil
	})
	return v, e
}
func (s *SellerFinanceService) GetBatch(ctx context.Context, p identity.Principal, id string, settlementID, staffOnly bool) (SellerFinanceView, error) {
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return SellerFinanceView{}, e
	}
	defer end()
	if !ids.Valid(id) {
		return SellerFinanceView{}, ErrIntent
	}
	var v SellerFinanceView
	e = s.machine.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if settlementID {
			var batch string
			e := tx.QueryRow(ctx, `SELECT x.batch_id FROM p11.finance_item_contexts x JOIN p11.settlement_items i ON i.id=x.item_id WHERE i.settlement_id=$1 ORDER BY x.batch_id LIMIT 1`, id).Scan(&batch)
			if e == pgx.ErrNoRows {
				return fault.New(fault.NotFound, "Original seller settlement not found")
			}
			if e != nil {
				return e
			}
			id = batch
		}
		r, e := financeRecordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if staffOnly {
			if e = financeAnyStaff(ctx, tx, p); e != nil {
				return e
			}
			if p.UserID == r.Order.Buyer || p.UserID == r.Order.Seller {
				return fault.New(fault.Forbidden, "Independent financial staff required")
			}
		} else if e = financeRead(ctx, tx, p, r.Order); e != nil {
			return e
		}
		v = r.view()
		return nil
	})
	return v, e
}
func (s *SellerFinanceService) ListBatches(ctx context.Context, p identity.Principal, after string, limit int, staff bool) (SellerFinancePage, error) {
	v := SellerFinancePage{Items: []SellerFinanceView{}}
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	if limit < 1 || limit > 20 || after != "" && !ids.Valid(after) {
		return v, ErrIntent
	}
	e = s.machine.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if staff {
			if e := financeAnyStaff(ctx, tx, p); e != nil {
				return e
			}
		} else if e := financeAccount(ctx, tx, p, "finance:read"); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT batch_id FROM p11.finance_batch_contexts WHERE batch_id::text>$1 AND (($2 AND $3 NOT IN(buyer_id,seller_id)) OR (NOT $2 AND seller_id=$3)) ORDER BY batch_id LIMIT $4`, after, staff, p.UserID, limit+1)
		if e != nil {
			return e
		}
		names := []string{}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			names = append(names, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(names) > limit {
			next := names[limit-1]
			v.Next = &next
			names = names[:limit]
		}
		orders, e := tx.Query(ctx, `SELECT DISTINCT order_id FROM p11.finance_batch_contexts WHERE batch_id=ANY($1::text[]) ORDER BY order_id`, names)
		if e != nil {
			return e
		}
		parents := []string{}
		for orders.Next() {
			var id string
			if e = orders.Scan(&id); e != nil {
				orders.Close()
				return e
			}
			parents = append(parents, id)
		}
		e = orders.Err()
		orders.Close()
		if e != nil {
			return e
		}
		for _, id := range parents {
			if _, e = machineOrderTx(ctx, tx, id); e != nil {
				return e
			}
		}
		for _, id := range names {
			r, e := financeRecordTx(ctx, tx, id)
			if e != nil {
				return e
			}
			v.Items = append(v.Items, r.view())
		}
		return nil
	})
	return v, e
}
func (s *SellerFinanceService) Routes(ctx context.Context, p identity.Principal, order string) ([]SellerFinanceRouteView, error) {
	v := []SellerFinanceRouteView{}
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	if !ids.Valid(order) {
		return v, ErrIntent
	}
	e = s.machine.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		o, paid, e := originalRefundPaymentTx(ctx, tx, order)
		if e != nil {
			return e
		}
		if e = financeStaff(ctx, tx, p, o, "finance:prepare", "FINANCE"); e != nil {
			return e
		}
		original, e := s.machine.registration(paid)
		if e != nil {
			return e
		}
		for _, r := range s.registrations {
			if r.OriginalCapability != paid.Capability {
				continue
			}
			route := r.Channel.route
			if e = s.requireRouteTx(ctx, tx, o, original, r); e != nil {
				continue
			}
			v = append(v, SellerFinanceRouteView{Ref: r.Ref, Kind: route.Kind, Seller: o.Seller, CommissionBPS: route.CommissionBPS, NewUse: route.Kind == SellerDirectReceipt && paid.Policy.Collection == "SELLER_DIRECT_NO_FEE", ValidUntil: route.ValidUntil})
		}
		sort.Slice(v, func(i, j int) bool { return v[i].Ref < v[j].Ref })
		return nil
	})
	return v, e
}
func (s *SellerFinanceService) History(ctx context.Context, p identity.Principal, id, after string, limit int) (SellerFinanceHistory, error) {
	v := SellerFinanceHistory{Batch: id, Items: []SellerFinanceHistoryEntry{}}
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	var cursor int64
	if after != "" {
		cursor, e = strconv.ParseInt(after, 10, 31)
		if e != nil || !financeVersion(cursor) || strconv.FormatInt(cursor, 10) != after {
			return v, ErrIntent
		}
	}
	if !ids.Valid(id) || limit < 1 || limit > 20 {
		return v, ErrIntent
	}
	e = s.machine.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := financeRecordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if e = financeRead(ctx, tx, p, r.Order); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT id,case_version,action,state,created_at FROM p11.finance_actions WHERE batch_id=$1 AND case_version>$2 ORDER BY case_version LIMIT $3`, id, cursor, limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var x SellerFinanceHistoryEntry
			if e = rows.Scan(&x.ID, &x.Version, &x.Action, &x.State, &x.Created); e != nil {
				return e
			}
			v.Items = append(v.Items, x)
		}
		if len(v.Items) > limit {
			next := strconv.FormatInt(v.Items[limit-1].Version, 10)
			v.Next = &next
			v.Items = v.Items[:limit]
		}
		return rows.Err()
	})
	return v, e
}
func (s *SellerFinanceService) Items(ctx context.Context, p identity.Principal, id, after string, limit int) (SellerFinanceItems, error) {
	v := SellerFinanceItems{Batch: id, Items: []SellerFinanceItem{}}
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	if !ids.Valid(id) || after != "" && !ids.Valid(after) || limit < 1 || limit > 20 {
		return v, ErrIntent
	}
	e = s.machine.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := financeRecordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if e = financeRead(ctx, tx, p, r.Order); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT i.id,x.qualification_id,i.journal_id,i.gross_fen,i.commission_fen,i.channel_cost_fen,i.seller_net_fen,i.state FROM p11.finance_item_contexts x JOIN p11.settlement_items i ON i.id=x.item_id WHERE x.batch_id=$1 AND i.id::text>$2 ORDER BY i.id LIMIT $3`, id, after, limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var x SellerFinanceItem
			if e = rows.Scan(&x.ID, &x.Qualification, &x.Journal, &x.Gross, &x.Commission, &x.Cost, &x.Net, &x.State); e != nil {
				return e
			}
			v.Items = append(v.Items, x)
		}
		if len(v.Items) > limit {
			next := v.Items[limit-1].ID
			v.Next = &next
			v.Items = v.Items[:limit]
		}
		return rows.Err()
	})
	return v, e
}
func (s *SellerFinanceService) Issues(ctx context.Context, p identity.Principal, id, after string, limit int) (SellerFinanceIssues, error) {
	v := SellerFinanceIssues{Batch: id, Items: []SellerFinanceIssue{}}
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	if !ids.Valid(id) || after != "" && !ids.Valid(after) || limit < 1 || limit > 20 {
		return v, ErrIntent
	}
	e = s.machine.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		r, e := financeRecordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if e = financeRead(ctx, tx, p, r.Order); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT id,reason,query_generation,created_at FROM p11.finance_issues WHERE batch_id=$1 AND id::text>$2 ORDER BY id LIMIT $3`, id, after, limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var x SellerFinanceIssue
			if e = rows.Scan(&x.ID, &x.Reason, &x.Generation, &x.Created); e != nil {
				return e
			}
			v.Items = append(v.Items, x)
		}
		if len(v.Items) > limit {
			next := v.Items[limit-1].ID
			v.Next = &next
			v.Items = v.Items[:limit]
		}
		return rows.Err()
	})
	return v, e
}
