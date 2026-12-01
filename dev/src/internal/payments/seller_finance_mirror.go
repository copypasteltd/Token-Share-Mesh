package payments

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/shared/ids"
	"p11.local/compute/shared/money"
)

// These are actual original UNUSED-balance refunds. They do not reverse earned
// service or a commission, debit a seller's external account, or invent cash.
func financeRefundMirrorsTx(ctx context.Context, tx pgx.Tx, o machineOrder, p machineRecord, refunds []financeRefund) error {
	for _, r := range refunds {
		var journal, evidence string
		var amount money.Fen
		e := tx.QueryRow(ctx, `SELECT journal_id,refund_evidence_hash,amount_fen FROM p11.finance_refund_mirrors WHERE refund_id=$1`, r.ID).Scan(&journal, &evidence, &amount)
		if e == nil {
			if evidence != r.Evidence || amount != r.Amount {
				return ErrConflict
			}
			continue
		}
		if e != pgx.ErrNoRows {
			return e
		}
		journal = ids.New("journal")
		_, e = tx.Exec(ctx, `INSERT INTO p11.journal_transactions(id,order_id,source_type,source_id) VALUES($1,$2,'ORIGINAL_UNUSED_REFUND_MIRROR_1',$3)`, journal, o.ID, r.ID)
		if e != nil {
			return e
		}
		for n, line := range []struct {
			code   string
			amount money.Fen
		}{{"SELLER_ORIGINAL_UNUSED_REFUND_MIRROR", r.Amount}, {"BUYER_ORIGINAL_REFUND_CONFIRMED_MIRROR", -r.Amount}} {
			var account string
			e = tx.QueryRow(ctx, `INSERT INTO p11.ledger_accounts(id,account_code,classification) VALUES($1,$2,'NON_CUSTODIAL_MIRROR') ON CONFLICT(account_code) DO NOTHING RETURNING id`, ids.New("account"), line.code).Scan(&account)
			if e == pgx.ErrNoRows {
				e = tx.QueryRow(ctx, `SELECT id FROM p11.ledger_accounts WHERE account_code=$1 AND classification='NON_CUSTODIAL_MIRROR' AND currency='CNY' FOR SHARE`, line.code).Scan(&account)
			}
			if e != nil {
				return e
			}
			_, e = tx.Exec(ctx, `INSERT INTO p11.journal_entries(id,journal_id,account_id,amount_fen,line_number) VALUES($1,$2,$3,$4,$5)`, ids.New("entry"), journal, account, line.amount, n+1)
			if e != nil {
				return e
			}
		}
		_, e = tx.Exec(ctx, `INSERT INTO p11.finance_refund_mirrors(refund_id,order_id,payment_id,refund_evidence_hash,journal_id,amount_fen,allocation) VALUES($1,$2,$3,$4,$5,$6,'ORIGINAL_UNUSED_BALANCE_ONLY')`, r.ID, o.ID, p.Intent.Scope.Payment, r.Evidence, journal, r.Amount)
		if e != nil {
			return e
		}
	}
	return nil
}
