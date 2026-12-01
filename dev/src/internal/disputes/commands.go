package disputes

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/fault"
	"p11.local/compute/shared/ids"
	"time"
)

func (s *Service) Open(ctx context.Context, p identity.Principal, in OpenInput, key string) (Case, error) {
	if in.Validate() != nil {
		return Case{}, invalid()
	}
	id := ids.New("dispute")
	auth := func(ctx context.Context, tx pgx.Tx) (record, error) {
		r := record{}
		if e := account(ctx, tx, p, "dispute:create"); e != nil {
			return r, e
		}
		o, e := orderTx(ctx, tx, in.Order)
		if e != nil {
			return r, e
		}
		if e = member(p, o); e != nil {
			return r, e
		}
		r.o = o
		r.ID = id
		return r, nil
	}
	return s.command(ctx, p, "createDispute", in.Order, key, in, auth, func(ctx context.Context, tx pgx.Tx, r record) error {
		if in.Policy != s.policy.ID || r.o.version != in.ExpectedVersion {
			return conflict()
		}
		if e := s.publishedTx(ctx, tx); e != nil {
			return e
		}
		now, e := nowTx(ctx, tx)
		if e != nil {
			return e
		}
		if now.After(r.o.deadline.Add(time.Duration(s.policy.OpenSeconds) * time.Second)) {
			return fault.New(fault.Conflict, "Original dispute opening window has elapsed")
		}
		var active bool
		var count int
		var priorLimit *time.Time
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.dispute_contexts WHERE order_id=$1 AND closed_at IS NULL),(SELECT count(*) FROM p11.dispute_contexts WHERE order_id=$1),(SELECT min(hold_limit_at) FROM p11.dispute_contexts WHERE order_id=$1)`, in.Order).Scan(&active, &count, &priorLimit)
		if e != nil {
			return e
		}
		if active || count >= 32 {
			return conflict()
		}
		holdLimit := now.Add(time.Duration(s.policy.OrderHoldSeconds) * time.Second)
		if priorLimit != nil && priorLimit.Before(holdLimit) {
			holdLimit = priorLimit.UTC()
		}
		holdUntil := now.Add(time.Duration(s.policy.HoldSeconds) * time.Second)
		if holdLimit.Before(holdUntil) {
			holdUntil = holdLimit
		}
		holdState := "ACTIVE"
		if !holdUntil.After(now) {
			holdState = "EXPIRED"
		}
		facts, e := factsTx(ctx, tx, r.o)
		if e != nil {
			return e
		}
		statement := ids.New("disputestatement")
		if _, e = tx.Exec(ctx, `INSERT INTO p11.disputes(id,order_id,opened_by,state,reason_code,version,created_at) VALUES($1,$2,$3,'OPEN',$4,1,$5)`, id, in.Order, p.UserID, in.Reason, now); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_contexts(dispute_id,order_id,buyer_id,seller_id,contract_hash,policy_id,policy_digest,policy_raw,opening_facts,requested_resolution,response_due_at,decision_due_at,hold_limit_at,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$14,$10,$11,$12,$13,$13)`, id, in.Order, r.o.buyer, r.o.seller, r.o.contract, s.policy.ID, s.policy.Digest(), s.policy.Bytes(), snapshotBytes(facts), now.Add(time.Duration(s.policy.ResponseSeconds)*time.Second), now.Add(time.Duration(s.policy.DecisionSeconds)*time.Second), holdLimit, now, in.Resolution); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_statements(id,dispute_id,actor_id,case_version,reason_code,statement,consent_version) VALUES($1,$2,$3,1,$4,$5,$6)`, statement, id, p.UserID, in.Reason, in.Statement, in.Consent); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_holds(dispute_id,order_id,seller_id,state,expires_at,case_version) VALUES($1,$2,$3,$4,$5,1)`, id, in.Order, r.o.seller, holdState, holdUntil); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_actions(id,dispute_id,case_version,actor_id,action,reason_code,reference_id,state) VALUES($1,$2,1,$3,'OPEN',$4,$5,'OPEN')`, ids.New("disputeaction"), id, p.UserID, in.Reason, statement); e != nil {
			return e
		}
		return auditTx(ctx, tx, &p.UserID, id, 1, "DISPUTE_OPEN", statement)
	})
}
func (s *Service) Claim(ctx context.Context, p identity.Principal, id string, in VersionInput, key string) (Case, error) {
	if !ids.Valid(id) || !version(in.ExpectedVersion) {
		return Case{}, invalid()
	}
	return s.command(ctx, p, "claimDisputeReview", id, key, in, authorization(ctx, p, id, "admin:dispute", true), func(ctx context.Context, tx pgx.Tx, r record) error {
		if r.Version != in.ExpectedVersion || !one(r.State, "OPEN", "WAITING_PARTIES", "REVIEWING", "APPEALED") {
			return conflict()
		}
		if r.Round > 0 && r.priorReviewer == p.UserID {
			return fault.New(fault.Forbidden, "Appeal requires a different independent reviewer")
		}
		if r.Reviewer != "" && r.Reviewer != p.UserID {
			var active bool
			e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.users u JOIN p11.role_grants g ON g.user_id=u.id AND g.role_code='SUPPORT' AND g.scope_ref='self' AND g.revoked_at IS NULL AND (g.expires_at IS NULL OR g.expires_at>clock_timestamp()) WHERE u.id=$1 AND u.state='ACTIVE') AND $2>clock_timestamp()`, r.Reviewer, r.DecisionDue).Scan(&active)
			if e != nil {
				return e
			}
			if active {
				return conflict()
			}
		}
		if r.Reviewer == p.UserID {
			return conflict()
		}
		if e := retireCopiesTx(ctx, tx, r.ID, "REVOKED"); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `UPDATE p11.dispute_contexts SET assigned_to=$2,assignment_version=$3 WHERE dispute_id=$1`, r.ID, p.UserID, r.Version+1); e != nil {
			return e
		}
		return actionTx(ctx, tx, r, &p, "ASSIGN", "INDEPENDENT_REVIEW_ASSIGNED", "", "REVIEWING", "")
	})
}
func (s *Service) Reply(ctx context.Context, p identity.Principal, id string, in StatementInput, key string) (Case, error) {
	if !ids.Valid(id) || in.Validate() != nil {
		return Case{}, invalid()
	}
	return s.command(ctx, p, "replyDispute", id, key, in, authorization(ctx, p, id, "dispute:respond", false), func(ctx context.Context, tx pgx.Tx, r record) error {
		if r.Version != in.ExpectedVersion || !one(r.State, "OPEN", "WAITING_PARTIES", "REVIEWING", "APPEALED") {
			return conflict()
		}
		statement := ids.New("disputestatement")
		if _, e := tx.Exec(ctx, `INSERT INTO p11.dispute_statements(id,dispute_id,actor_id,case_version,reason_code,statement,consent_version) VALUES($1,$2,$3,$4,$5,$6,$7)`, statement, id, p.UserID, r.Version+1, in.Reason, in.Statement, in.Consent); e != nil {
			return e
		}
		state := r.State
		if state == "OPEN" {
			state = "WAITING_PARTIES"
		}
		return actionTx(ctx, tx, r, &p, "STATEMENT", in.Reason, statement, state, "")
	})
}
func (s *Service) Decide(ctx context.Context, p identity.Principal, id string, in DecisionInput, key string) (Case, error) {
	if !ids.Valid(id) || in.Validate() != nil {
		return Case{}, invalid()
	}
	return s.command(ctx, p, "recordDisputeDecision", id, key, in, authorization(ctx, p, id, "admin:dispute", true), func(ctx context.Context, tx pgx.Tx, r record) error {
		if r.Version != in.ExpectedVersion || r.State != "REVIEWING" || r.Reviewer != p.UserID || r.Assignment < 1 {
			return conflict()
		}
		if r.Round > 0 && r.priorReviewer == p.UserID {
			return fault.New(fault.Forbidden, "Original decision reviewer cannot resolve its appeal")
		}
		facts, e := factsTx(ctx, tx, r.o)
		if e != nil {
			return e
		}
		allowed := map[string]bool{}
		for _, f := range facts.Items {
			allowed[f.Ref] = true
		}
		selectedCopy := false
		for _, ref := range in.Evidence {
			if allowed[ref] {
				continue
			}
			var read bool
			e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.dispute_copy_grants g JOIN p11.dispute_copy_reads a ON a.grant_id=g.grant_id JOIN p11.evidence_grants e ON e.id=g.grant_id AND e.revoked_at IS NULL WHERE g.grant_id=$1 AND g.dispute_id=$2 AND g.reviewer_id=$3 AND g.assignment_version=$4 AND g.state='ACTIVE' AND g.expires_at>clock_timestamp() AND a.reviewer_id=$3 AND a.assignment_version=$4 AND a.confirmed_at IS NOT NULL)`, ref, id, p.UserID, r.Assignment).Scan(&read)
			if e != nil {
				return e
			}
			if !read {
				return fault.New(fault.Forbidden, "Original current evidence reference is required")
			}
			selectedCopy = true
		}
		if in.Code == "SELECTIVE_COPY_FINDING" && !selectedCopy {
			return fault.New(fault.Forbidden, "An explicitly confirmed current selected copy is required")
		}
		if in.Code != "SELECTIVE_COPY_FINDING" && selectedCopy {
			return invalid()
		}
		if r.Round == 0 && in.AppealResolution != "" || r.Round > 0 && in.AppealResolution == "" {
			return invalid()
		}
		if r.Round > 0 {
			var priorCode, priorResponsibility string
			e = tx.QueryRow(ctx, `SELECT decision_code,responsibility FROM p11.dispute_decisions WHERE id=$1 AND dispute_id=$2`, r.currentDecision, id).Scan(&priorCode, &priorResponsibility)
			if e != nil {
				return e
			}
			same := priorCode == in.Code && priorResponsibility == in.Responsibility
			if (in.AppealResolution == "UPHELD") != same {
				return invalid()
			}
		}
		if in.Code == "REFUND_REVIEW_RECOMMENDED" {
			var paid bool
			if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.payments WHERE order_id=$1 AND state='SETTLED')`, r.Order).Scan(&paid); e != nil {
				return e
			}
			if !paid {
				return conflict()
			}
		}
		now, e := nowTx(ctx, tx)
		if e != nil {
			return e
		}
		decision := ids.New("disputedecision")
		scope := "METADATA_ONLY"
		if selectedCopy {
			scope = "SELECTED_COPY_ONLY"
		}
		var prior *string
		var resolution *string
		if r.Round > 0 {
			prior = &r.currentDecision
			resolution = &in.AppealResolution
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_decisions(id,dispute_id,prior_decision_id,case_version,reviewer_id,appeal_round,decision_code,responsibility,finding_scope,reason_code,statement,evidence_refs,facts_snapshot,facts_digest,appeal_resolution) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`, decision, id, prior, r.Version+1, p.UserID, r.Round, in.Code, in.Responsibility, scope, in.Reason, in.Statement, snapshotBytes(in.Evidence), snapshotBytes(facts), factsDigest(facts), resolution); e != nil {
			return e
		}
		if in.Code == "REFUND_REVIEW_RECOMMENDED" {
			if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_refund_recommendations(id,dispute_id,decision_id,order_id,buyer_id,seller_id) VALUES($1,$2,$3,$4,$5,$6)`, ids.New("refundrecommendation"), id, decision, r.Order, r.Buyer, r.Seller); e != nil {
				return e
			}
		}
		if r.Round > 0 {
			if _, e = tx.Exec(ctx, `UPDATE p11.dispute_appeal_contexts SET resolved_by_decision_id=$2 WHERE dispute_id=$1 AND resolved_by_decision_id IS NULL`, id, decision); e != nil {
				return e
			}
		}
		if _, e = tx.Exec(ctx, `UPDATE p11.dispute_contexts SET current_decision_id=$2,appeal_due_at=$3 WHERE dispute_id=$1`, id, decision, now.Add(time.Duration(r.Policy.AppealSeconds)*time.Second)); e != nil {
			return e
		}
		return actionTx(ctx, tx, r, &p, "DECIDE", in.Reason, decision, "DECIDED", in.Code)
	})
}
func (s *Service) Appeal(ctx context.Context, p identity.Principal, id string, in AppealInput, key string) (Case, error) {
	if !ids.Valid(id) || in.Validate() != nil {
		return Case{}, invalid()
	}
	return s.command(ctx, p, "createAppeal", id, key, in, authorization(ctx, p, id, "dispute:appeal", false), func(ctx context.Context, tx pgx.Tx, r record) error {
		now, e := nowTx(ctx, tx)
		if e != nil {
			return e
		}
		if r.Version != in.ExpectedVersion || !(one(r.State, "DECIDED", "APPEALED") || r.State == "REVIEWING" && r.Round > r.decisionRound) || r.currentDecision != in.Decision || r.AppealDue == nil || now.After(*r.AppealDue) {
			return conflict()
		}
		var exists bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.dispute_appeal_contexts WHERE decision_id=$1 AND author_id=$2)`, in.Decision, p.UserID).Scan(&exists)
		if e != nil {
			return e
		}
		if exists {
			return conflict()
		}
		first := r.Round == r.decisionRound
		if first && r.Round >= r.Policy.AppealRounds {
			return conflict()
		}
		statement, appeal := ids.New("disputestatement"), ids.New("appeal")
		if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_statements(id,dispute_id,actor_id,case_version,reason_code,statement,consent_version) VALUES($1,$2,$3,$4,$5,$6,$7)`, statement, id, p.UserID, r.Version+1, in.Reason, in.Statement, in.Consent); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.appeals(id,dispute_id,author_id,reason_code,statement_ref) VALUES($1,$2,$3,$4,$5)`, appeal, id, p.UserID, in.Reason, statement); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO p11.dispute_appeal_contexts(appeal_id,dispute_id,decision_id,author_id,statement_id) VALUES($1,$2,$3,$4,$5)`, appeal, id, in.Decision, p.UserID, statement); e != nil {
			return e
		}
		if first {
			if e = retireCopiesTx(ctx, tx, id, "REVOKED"); e != nil {
				return e
			}
			if _, e = tx.Exec(ctx, `UPDATE p11.dispute_contexts SET assigned_to=NULL,assignment_version=0,appeal_round=appeal_round+1,response_due_at=$2,decision_due_at=$3,escalated=false WHERE dispute_id=$1`, id, now.Add(time.Duration(r.Policy.ResponseSeconds)*time.Second), now.Add(time.Duration(r.Policy.DecisionSeconds)*time.Second)); e != nil {
				return e
			}
			until := now.Add(time.Duration(r.Policy.HoldSeconds) * time.Second)
			if until.After(r.holdLimit) {
				until = r.holdLimit
			}
			state := "ACTIVE"
			if !until.After(now) {
				state = "EXPIRED"
			}
			if _, e = tx.Exec(ctx, `UPDATE p11.dispute_holds SET state=$2,expires_at=$3,case_version=$4,updated_at=clock_timestamp() WHERE dispute_id=$1`, id, state, until, r.Version+1); e != nil {
				return e
			}
		}
		state := r.State
		if state != "REVIEWING" || first {
			state = "APPEALED"
		}
		return actionTx(ctx, tx, r, &p, "APPEAL", in.Reason, appeal, state, "")
	})
}
func (s *Service) CloseCase(ctx context.Context, p identity.Principal, id string, in VersionInput, key string) (Case, error) {
	if !ids.Valid(id) || !version(in.ExpectedVersion) {
		return Case{}, invalid()
	}
	auth := func(ctx context.Context, tx pgx.Tx) (record, error) {
		if e := account(ctx, tx, p, "dispute:read"); e != nil {
			return record{}, e
		}
		r, e := recordTx(ctx, tx, id)
		if e != nil {
			return r, e
		}
		return r, access(ctx, tx, p, r.o)
	}
	return s.command(ctx, p, "closeDispute", id, key, in, auth, func(ctx context.Context, tx pgx.Tx, r record) error {
		now, e := nowTx(ctx, tx)
		if e != nil {
			return e
		}
		if r.Version != in.ExpectedVersion || r.State != "DECIDED" || r.AppealDue == nil || !now.After(*r.AppealDue) {
			return conflict()
		}
		return closeTx(ctx, tx, r, &p)
	})
}
func closeTx(ctx context.Context, tx pgx.Tx, r record, p *identity.Principal) error {
	if e := retireCopiesTx(ctx, tx, r.ID, "CLOSED"); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `UPDATE p11.dispute_holds SET state='RELEASED',case_version=$2,updated_at=clock_timestamp() WHERE dispute_id=$1`, r.ID, r.Version+1); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `UPDATE p11.dispute_contexts SET closed_at=clock_timestamp() WHERE dispute_id=$1`, r.ID); e != nil {
		return e
	}
	return actionTx(ctx, tx, r, p, "CLOSE", "APPEAL_WINDOW_COMPLETED", "", "CLOSED", "")
}
