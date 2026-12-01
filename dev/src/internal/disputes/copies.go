package disputes

import (
	"context"
	"encoding/base64"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"time"
)

func copyTx(ctx context.Context, tx pgx.Tx, id, dispute string) (copyRecord, error) {
	var g copyRecord
	e := tx.QueryRow(ctx, `SELECT g.grant_id,g.owner_id,g.reviewer_id,g.assignment_version,g.version,g.kind,g.field_label,g.state,g.expires_at,g.cipher_bytes,g.dispute_id,e.order_id,g.key_id,g.mime_type,g.cipher_hash,g.cipher_body,e.revoked_at IS NOT NULL
 FROM p11.dispute_copy_grants g JOIN p11.evidence_grants e ON e.id=g.grant_id AND e.granted_by=g.owner_id AND e.subject_id=g.reviewer_id AND e.expires_at=g.expires_at AND e.evidence_ref=g.grant_id AND e.purpose='P11_DISPUTE_SELECTED_COPY_1'
 WHERE g.grant_id=$1 AND g.dispute_id=$2 FOR UPDATE OF g,e`, id, dispute).Scan(&g.ID, &g.Owner, &g.Reviewer, &g.Assignment, &g.Version, &g.Kind, &g.Label, &g.State, &g.Expires, &g.Bytes, &g.Dispute, &g.Order, &g.Key, &g.Mime, &g.Hash, &g.Body, &g.Revoked)
	if e == pgx.ErrNoRows {
		return g, missing()
	}
	return g, e
}
func retireCopiesTx(ctx context.Context, tx pgx.Tx, id, state string) error {
	if !one(state, "REVOKED", "EXPIRED", "CLOSED") {
		return invalid()
	}
	if _, e := tx.Exec(ctx, `UPDATE p11.evidence_grants e SET revoked_at=clock_timestamp() FROM p11.dispute_copy_grants g WHERE g.grant_id=e.id AND g.dispute_id=$1 AND g.state='ACTIVE' AND e.revoked_at IS NULL`, id); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `UPDATE p11.dispute_copy_grants SET state=$2,cipher_body=NULL,version=version+1,updated_at=clock_timestamp() WHERE dispute_id=$1 AND state='ACTIVE'`, id, state)
	return e
}
func (s *Service) GrantCopy(ctx context.Context, p identity.Principal, id string, in CopyInput, key string) (Case, error) {
	if !ids.Valid(id) || in.Validate() != nil {
		return Case{}, invalid()
	}
	auth := func(ctx context.Context, tx pgx.Tx) (record, error) {
		r, e := authorization(ctx, p, id, "dispute:evidence", false)(ctx, tx)
		if e != nil {
			return r, e
		}
		state, e := copyOperationTx(ctx, tx, p, id, key)
		if e != nil {
			return r, e
		}
		if state == "ABANDONED" {
			return r, conflict()
		}
		return r, nil
	}
	return s.command(ctx, p, "createDisputeCopy", id, key, in, auth, func(ctx context.Context, tx pgx.Tx, r record) error {
		if s.activeKey == "" {
			return unavailable()
		}
		if r.Version != in.ExpectedVersion || !one(r.State, "REVIEWING", "DECIDED") || r.Reviewer != in.Reviewer || r.Assignment < 1 || in.TTLSeconds > r.Policy.CopyTTLSeconds {
			return conflict()
		}
		var active bool
		e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.users u JOIN p11.role_grants g ON g.user_id=u.id AND g.role_code='SUPPORT' AND g.scope_ref='self' AND g.revoked_at IS NULL AND (g.expires_at IS NULL OR g.expires_at>clock_timestamp()) WHERE u.id=$1 AND u.state='ACTIVE')`, r.Reviewer).Scan(&active)
		if e != nil {
			return e
		}
		if !active {
			return conflict()
		}
		// Serialize this owner's quota even across different original orders.
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('P11_DISPUTE_COPY_OWNER:'||$1,0))`, p.UserID); e != nil {
			return e
		}
		var total, live, ownerBytes int64
		e = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM p11.dispute_copy_grants WHERE dispute_id=$1),(SELECT count(*) FROM p11.dispute_copy_grants WHERE dispute_id=$1 AND state='ACTIVE'),COALESCE((SELECT sum(cipher_bytes) FROM p11.dispute_copy_grants WHERE owner_id=$2 AND state='ACTIVE'),0)`, id, p.UserID).Scan(&total, &live, &ownerBytes)
		if e != nil {
			return e
		}
		if total >= 64 || live >= 8 || ownerBytes+MaximumCopyBytes+28 > 8*1024*1024 {
			return fault.New(fault.Conflict, "Selected-copy capacity requires original-copy retirement")
		}
		plain, mime, e := normalizeCopy(in)
		if e != nil {
			return e
		}
		defer clear(plain)
		now, e := nowTx(ctx, tx)
		if e != nil {
			return e
		}
		g := copyRecord{Copy: Copy{ID: ids.New("disputecopy"), Owner: p.UserID, Reviewer: r.Reviewer, Assignment: r.Assignment, Version: 1, Kind: in.Kind, Label: in.Label, State: "ACTIVE", Expires: now.Add(time.Duration(in.TTLSeconds) * time.Second)}, Dispute: id, Order: r.Order, Key: s.activeKey, Mime: mime}
		body, hash, e := s.sealCopy(g, plain)
		if e != nil {
			return e
		}
		defer clear(body)
		if _, e = tx.Exec(ctx, `INSERT INTO p11.evidence_grants(id,order_id,granted_by,subject_id,evidence_ref,purpose,expires_at) VALUES($1,$2,$3,$4,$1,'P11_DISPUTE_SELECTED_COPY_1',$5)`, g.ID, r.Order, p.UserID, r.Reviewer, g.Expires); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_copy_grants(grant_id,dispute_id,owner_id,reviewer_id,assignment_version,kind,field_label,consent_version,key_id,mime_type,cipher_hash,cipher_bytes,cipher_body,state,expires_at,original_key_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'ACTIVE',$14,$15)`, g.ID, id, g.Owner, g.Reviewer, g.Assignment, g.Kind, g.Label, in.Consent, g.Key, mime, hash, len(body), body, g.Expires, outbox.Digest([]byte(key))); e != nil {
			return e
		}
		return actionTx(ctx, tx, r, &p, "COPY_GRANTED", "EXPLICIT_LIMITED_SELECTED_COPY", g.ID, r.State, "")
	})
}
func (s *Service) ReadCopy(ctx context.Context, p identity.Principal, id, copy string) (CopyContent, error) {
	var v CopyContent
	ctx, end, e := s.enter(ctx)
	if e != nil {
		return v, e
	}
	defer end()
	if !ids.Valid(id) || !ids.Valid(copy) {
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
		g, e := copyTx(ctx, tx, copy, id)
		if e != nil {
			return e
		}
		defer clear(g.Body)
		now, e := nowTx(ctx, tx)
		if e != nil {
			return e
		}
		if r.State == "CLOSED" || g.State != "ACTIVE" || g.Revoked || !g.Expires.After(now) || g.Order != r.Order || g.Reviewer != r.Reviewer || g.Assignment != r.Assignment {
			return fault.New(fault.Forbidden, "Original selected-copy grant is no longer current")
		}
		owner := p.UserID == g.Owner
		if owner {
			if e = member(p, r.o); e != nil {
				return e
			}
		} else {
			if e = staff(ctx, tx, p, r.o); e != nil {
				return e
			}
			if p.UserID != g.Reviewer {
				return missing()
			}
		}
		plain, e := s.openCopy(g)
		if e != nil {
			return e
		}
		defer clear(plain)
		v.Copy = g.Copy
		v.Mime = g.Mime
		v.Meaning = "OWNER_PREVIEW_NOT_REVIEWER_CONFIRMATION"
		if g.Kind == "TEXT_FIELD" {
			v.Text = string(plain)
		} else {
			v.PNG = base64.StdEncoding.EncodeToString(plain)
		}
		if !owner {
			v.Meaning = "SELECTED_COPY_ACCESS_NOT_COMPLETE_RESULT_OR_FINANCIAL_PROOF"
			receipt := ids.New("copyread")
			tag, e := tx.Exec(ctx, `INSERT INTO p11.dispute_copy_reads(id,grant_id,reviewer_id,assignment_version) VALUES($1,$2,$3,$4) ON CONFLICT(grant_id) DO NOTHING`, receipt, g.ID, p.UserID, g.Assignment)
			if e != nil {
				return e
			}
			if tag.RowsAffected() == 1 {
				raw := snapshotBytes(map[string]string{"dispute_id": id, "copy_id": copy, "read_receipt_id": receipt})
				if _, e = tx.Exec(ctx, `INSERT INTO p11.audit_events(id,actor_id,action,target_ref,request_id,safe_facts) VALUES($1,$2,'DISPUTE_COPY_ACCESS_GRANTED',$3,$4,$5)`, ids.New("aud"), p.UserID, id, ids.New("req"), raw); e != nil {
					return e
				}
			}
			if e = tx.QueryRow(ctx, `SELECT id FROM p11.dispute_copy_reads WHERE grant_id=$1 AND reviewer_id=$2 AND assignment_version=$3`, copy, p.UserID, g.Assignment).Scan(&v.Receipt); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		v = CopyContent{}
	}
	return v, e
}
func (s *Service) ConfirmCopy(ctx context.Context, p identity.Principal, id, copy string, in CopyActionInput, key string) (Case, error) {
	if !ids.Valid(id) || !ids.Valid(copy) || !version(in.ExpectedVersion) || !version(in.CopyVersion) || !ids.Valid(in.Receipt) {
		return Case{}, invalid()
	}
	return s.command(ctx, p, "confirmDisputeCopyRead", id+":"+copy, key, in, authorization(ctx, p, id, "admin:dispute", true), func(ctx context.Context, tx pgx.Tx, r record) error {
		if r.Version != in.ExpectedVersion || r.Reviewer != p.UserID || r.State == "CLOSED" {
			return conflict()
		}
		g, e := copyTx(ctx, tx, copy, id)
		if e != nil {
			return e
		}
		defer clear(g.Body)
		now, e := nowTx(ctx, tx)
		if e != nil {
			return e
		}
		if g.Version != in.CopyVersion || g.State != "ACTIVE" || g.Revoked || !g.Expires.After(now) || g.Reviewer != p.UserID || g.Assignment != r.Assignment {
			return conflict()
		}
		var confirmed bool
		e = tx.QueryRow(ctx, `SELECT confirmed_at IS NOT NULL FROM p11.dispute_copy_reads WHERE id=$1 AND grant_id=$2 AND reviewer_id=$3 AND assignment_version=$4`, in.Receipt, copy, p.UserID, r.Assignment).Scan(&confirmed)
		if e == pgx.ErrNoRows {
			return missing()
		}
		if e != nil {
			return e
		}
		if confirmed {
			return nil
		}
		if _, e = tx.Exec(ctx, `UPDATE p11.dispute_copy_reads SET confirmed_at=clock_timestamp() WHERE id=$1`, in.Receipt); e != nil {
			return e
		}
		return actionTx(ctx, tx, r, &p, "COPY_CONFIRMED", "REVIEWER_EXPLICIT_SELECTED_COPY_READ", copy, r.State, "")
	})
}
func (s *Service) RevokeCopy(ctx context.Context, p identity.Principal, id, copy string, in CopyActionInput, key string) (Case, error) {
	if !ids.Valid(id) || !ids.Valid(copy) || !version(in.ExpectedVersion) || !version(in.CopyVersion) || in.Receipt != "" {
		return Case{}, invalid()
	}
	return s.command(ctx, p, "revokeDisputeCopy", id+":"+copy, key, in, authorization(ctx, p, id, "dispute:evidence", false), func(ctx context.Context, tx pgx.Tx, r record) error {
		if r.Version != in.ExpectedVersion {
			return conflict()
		}
		g, e := copyTx(ctx, tx, copy, id)
		if e != nil {
			return e
		}
		defer clear(g.Body)
		if g.Owner != p.UserID {
			return missing()
		}
		if g.Version != in.CopyVersion {
			return conflict()
		}
		if g.State != "ACTIVE" {
			return nil
		}
		if _, e = tx.Exec(ctx, `UPDATE p11.evidence_grants SET revoked_at=clock_timestamp() WHERE id=$1 AND revoked_at IS NULL`, copy); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE p11.dispute_copy_grants SET state='REVOKED',cipher_body=NULL,version=version+1,updated_at=clock_timestamp() WHERE grant_id=$1`, copy); e != nil {
			return e
		}
		return actionTx(ctx, tx, r, &p, "COPY_REVOKED", "OWNER_REVOKED_SELECTED_COPY", copy, r.State, "")
	})
}
