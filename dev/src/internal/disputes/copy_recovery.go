package disputes

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
)

func copyOperationTx(ctx context.Context, tx pgx.Tx, p identity.Principal, id, key string) (string, error) {
	var abandoned bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.dispute_copy_abandonments WHERE dispute_id=$1 AND owner_id=$2 AND original_key_digest=$3)`, id, p.UserID, outbox.Digest([]byte(key))).Scan(&abandoned)
	if e != nil {
		return "", e
	}
	if abandoned {
		return "ABANDONED", nil
	}
	var issued bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.dispute_copy_grants WHERE dispute_id=$1 AND owner_id=$2 AND original_key_digest=$3)`, id, p.UserID, outbox.Digest([]byte(key))).Scan(&issued)
	if e != nil {
		return "", e
	}
	if issued {
		return "ORIGINAL_CONFIRMED", nil
	}
	var state string
	e = tx.QueryRow(ctx, `SELECT state FROM p11.idempotency_records WHERE principal_id=$1 AND operation_id='createDisputeCopy' AND resource_scope=$2 AND key_digest=$3`, p.UserID, id, outbox.Digest([]byte(key))).Scan(&state)
	if e == pgx.ErrNoRows {
		return "NOT_OBSERVED", nil
	}
	if e != nil {
		return "", e
	}
	if state == "SUCCEEDED" {
		return "ORIGINAL_CONFIRMED", nil
	}
	return "ORIGINAL_PENDING", nil
}
func (s *Service) RecoverCopy(ctx context.Context, p identity.Principal, id string, in CopyRecoveryInput) (CopyRecovery, error) {
	var v CopyRecovery
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	if !ids.Valid(id) || !validKey(in.OriginalKey) || in.ExpectedVersion != 0 {
		return v, invalid()
	}
	e = s.db.Transaction(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "dispute:evidence"); e != nil {
			return e
		}
		r, e := recordTx(ctx, tx, id)
		if e != nil {
			return e
		}
		if e = member(p, r.o); e != nil {
			return e
		}
		v.State, e = copyOperationTx(ctx, tx, p, id, in.OriginalKey)
		if e != nil {
			return e
		}
		if v.State == "ORIGINAL_CONFIRMED" {
			e = tx.QueryRow(ctx, `SELECT grant_id FROM p11.dispute_copy_grants WHERE dispute_id=$1 AND owner_id=$2 AND original_key_digest=$3`, id, p.UserID, outbox.Digest([]byte(in.OriginalKey))).Scan(&v.Copy)
			if e != nil {
				return e
			}
		}
		v.Case, e = s.viewTx(ctx, tx, r, p.UserID)
		return e
	})
	return v, e
}

// A lost selected-copy body is never recovered from plaintext browser storage.
// An explicit abandonment under the original order lock either sees its commit
// or fences that key before the old request can create a grant. No fake digest.
func (s *Service) AbandonCopy(ctx context.Context, p identity.Principal, id string, in CopyRecoveryInput, key string) (Case, error) {
	if !ids.Valid(id) || !validKey(in.OriginalKey) || !version(in.ExpectedVersion) {
		return Case{}, invalid()
	}
	return s.command(ctx, p, "abandonDisputeCopy", id, key, in, authorization(ctx, p, id, "dispute:evidence", false), func(ctx context.Context, tx pgx.Tx, r record) error {
		state, e := copyOperationTx(ctx, tx, p, id, in.OriginalKey)
		if e != nil {
			return e
		}
		if state == "ORIGINAL_CONFIRMED" || state == "ABANDONED" {
			return nil
		}
		if state != "NOT_OBSERVED" {
			return conflict()
		}
		if r.Version != in.ExpectedVersion {
			return conflict()
		}
		var count int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM p11.dispute_copy_abandonments WHERE dispute_id=$1`, id).Scan(&count); e != nil {
			return e
		}
		if count >= 128 {
			return fault.New(fault.Conflict, "Original copy recovery capacity requires manual review")
		}
		ref := ids.New("copyabandonment")
		if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_copy_abandonments(id,dispute_id,owner_id,original_key_digest,case_version) VALUES($1,$2,$3,$4,$5)`, ref, id, p.UserID, outbox.Digest([]byte(in.OriginalKey)), r.Version+1); e != nil {
			return e
		}
		return actionTx(ctx, tx, r, &p, "COPY_ABANDONED", "OWNER_EXPLICIT_ORIGINAL_COPY_ABANDONMENT", ref, r.State, "")
	})
}
