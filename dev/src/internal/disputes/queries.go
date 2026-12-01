package disputes

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/ids"
	"strconv"
)

func (s *Service) List(ctx context.Context, p identity.Principal, order, after string, limit int, queue bool) (Page, error) {
	v := Page{Items: []Case{}}
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	if limit < 1 || limit > 20 || after != "" && !ids.Valid(after) || !queue && !ids.Valid(order) {
		return v, invalid()
	}
	e = s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "dispute:read"); e != nil {
			return e
		}
		if queue {
			if e := identity.RequireRoleTx(ctx, tx, p, "admin:dispute", "SUPPORT", true); e != nil {
				return e
			}
		} else {
			o, e := orderTx(ctx, tx, order)
			if e != nil {
				return e
			}
			if e = member(p, o); e != nil {
				return e
			}
		}
		rows, e := tx.Query(ctx, `SELECT c.dispute_id FROM p11.dispute_contexts c WHERE c.dispute_id::text>$1 AND (($2 AND c.closed_at IS NULL AND $3 NOT IN(c.buyer_id,c.seller_id)) OR (NOT $2 AND c.order_id::text=$4)) ORDER BY c.dispute_id LIMIT $5`, after, queue, p.UserID, order, limit+1)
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
		// Public list order is ID order. Lock original orders in ID order as well,
		// preventing queue readers from creating cross-order lock cycles.
		if queue {
			orderRows, e := tx.Query(ctx, `SELECT DISTINCT order_id FROM p11.dispute_contexts WHERE dispute_id=ANY($1::text[]) ORDER BY order_id`, names)
			if e != nil {
				return e
			}
			orders := []string{}
			for orderRows.Next() {
				var id string
				if e = orderRows.Scan(&id); e != nil {
					orderRows.Close()
					return e
				}
				orders = append(orders, id)
			}
			e = orderRows.Err()
			orderRows.Close()
			if e != nil {
				return e
			}
			for _, id := range orders {
				if _, e = orderTx(ctx, tx, id); e != nil {
					return e
				}
			}
		}
		for _, id := range names {
			r, e := recordTx(ctx, tx, id)
			if e != nil {
				return e
			}
			item, e := s.viewTx(ctx, tx, r, p.UserID)
			if e != nil {
				return e
			}
			v.Items = append(v.Items, item)
		}
		return nil
	})
	return v, e
}
func (s *Service) History(ctx context.Context, p identity.Principal, id, after string, limit int) (HistoryPage, error) {
	v := HistoryPage{Dispute: id, Items: []HistoryEntry{}}
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	var cursor int64
	if after != "" {
		cursor, e = strconv.ParseInt(after, 10, 32)
		if e != nil || cursor < 1 || strconv.FormatInt(cursor, 10) != after {
			return v, invalid()
		}
	}
	if !ids.Valid(id) || limit < 1 || limit > 20 {
		return v, invalid()
	}
	e = s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "dispute:read"); e != nil {
			return e
		}
		r, e := recordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if e = access(ctx, tx, p, r.o); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT a.id,a.case_version,a.action,a.reason_code,COALESCE(a.reference_id,''),a.state,COALESCE(s.statement,d.statement,''),a.created_at FROM p11.dispute_actions a LEFT JOIN p11.dispute_statements s ON s.dispute_id=a.dispute_id AND s.case_version=a.case_version LEFT JOIN p11.dispute_decisions d ON d.dispute_id=a.dispute_id AND d.case_version=a.case_version WHERE a.dispute_id=$1 AND a.case_version>$2 ORDER BY a.case_version LIMIT $3`, id, cursor, limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var h HistoryEntry
			if e = rows.Scan(&h.ID, &h.Version, &h.Action, &h.Reason, &h.Reference, &h.State, &h.Text, &h.Created); e != nil {
				return e
			}
			v.Items = append(v.Items, h)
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
