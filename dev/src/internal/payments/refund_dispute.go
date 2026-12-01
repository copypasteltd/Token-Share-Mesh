package payments

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// A support recommendation is historical context, never financial authority.
// All original unused-balance, route, reviewer and cumulative checks still run.
func disputeRecommendationTx(ctx context.Context, tx pgx.Tx, id, order, buyer, seller string) (string, error) {
	var current *string
	var decision, state string
	var round, decisionRound int
	var financial bool
	e := tx.QueryRow(ctx, `SELECT c.current_decision_id,q.decision_id,d.state,c.appeal_round,x.appeal_round,q.financial_authorization FROM p11.dispute_refund_recommendations q JOIN p11.dispute_contexts c ON c.dispute_id=q.dispute_id JOIN p11.disputes d ON d.id=c.dispute_id JOIN p11.dispute_decisions x ON x.id=q.decision_id
 WHERE q.id=$1 AND q.order_id=$2 AND q.buyer_id=$3 AND q.seller_id=$4 AND x.decision_code='REFUND_REVIEW_RECOMMENDED' FOR SHARE OF q,c,d,x`, id, order, buyer, seller).Scan(&current, &decision, &state, &round, &decisionRound, &financial)
	if e == pgx.ErrNoRows {
		return "", ErrBinding
	}
	if e != nil {
		return "", e
	}
	if financial {
		return "", ErrBinding
	}
	if current == nil || *current != decision || state == "APPEALED" || round > decisionRound {
		return "HISTORICAL_RECOMMENDATION_UNDER_APPEAL", nil
	}
	return "INDEPENDENT_REFUND_REVIEW_REQUIRED", nil
}
