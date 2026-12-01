package reputation

import (
	"context"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/identity"
	"p11.local/compute/shared/ids"
)

var classes = []string{"QUALIFIED", "SANDBOX", "ASSOCIATED", "REFUND_PENDING", "REFUNDED", "DISPUTED", "UNVERIFIED"}
var financialStates = []string{"PAID", "REFUND_PENDING", "PARTIAL_REFUND", "FULL_REFUND", "FINANCIAL_REVIEW", "UNCONFIRMED"}

// Every buyer contributes at most their newest qualified visible review in
// 180 days. Classes are current original facts, not a cached score that can
// retain refunded samples or silently turn a repeated buyer into new buyers.
func (s *Service) Seller(ctx context.Context, p identity.Principal, id, after string, limit int) (PublicPage, error) {
	v := PublicPage{Seller: id, Policy: Policy, WindowDays: 180, SampleCounts: map[string]int64{}, FinancialCounts: map[string]int64{}, WithheldCounts: map[string]int64{"HELD": 0, "REMOVED": 0}, EvidenceMeaning: "SUBJECTIVE_SERVICE_ONLY_NOT_DEVICE_PRIVACY_OR_INCOME_PROOF", Items: []PublicReview{}}
	for _, class := range classes {
		v.SampleCounts[class] = 0
	}
	for _, state := range financialStates {
		v.FinancialCounts[state] = 0
	}
	if e := s.configured(); e != nil {
		return v, e
	}
	if !ids.Valid(id) || !page(after, limit) {
		return v, invalid()
	}
	e := s.DB.Transaction(ctx, pgx.RepeatableRead, func(tx pgx.Tx) error {
		if e := account(ctx, tx, p, "market:read"); e != nil {
			return e
		}
		var exists bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.seller_profiles WHERE id=$1)`, id).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			return missing()
		}
		counts, e := tx.Query(ctx, `SELECT state,sample_class,financial_state,dispute_open,count(*) FROM p11.review_sample_facts WHERE subject_id=$1 AND author_role='BUYER' AND created_at>=transaction_timestamp()-interval '180 days' GROUP BY state,sample_class,financial_state,dispute_open`, id)
		if e != nil {
			return e
		}
		for counts.Next() {
			var class string
			var visibility string
			var financial string
			var disputed bool
			var n int64
			if e = counts.Scan(&visibility, &class, &financial, &disputed, &n); e != nil {
				counts.Close()
				return e
			}
			if visibility != "VISIBLE" {
				v.WithheldCounts[visibility] += n
				continue
			}
			v.SampleCounts[class] += n
			v.FinancialCounts[financial] += n
			if disputed {
				v.DisputedSamples += n
			}
		}
		e = counts.Err()
		counts.Close()
		if e != nil {
			return e
		}
		e = tx.QueryRow(ctx, `WITH ranked AS(SELECT rating,reliability,communication,description_accuracy,row_number() OVER(PARTITION BY author_id ORDER BY created_at DESC,id DESC) AS position
   FROM p11.review_sample_facts WHERE subject_id=$1 AND author_role='BUYER' AND state='VISIBLE' AND sample_class='QUALIFIED' AND created_at>=transaction_timestamp()-interval '180 days')
   SELECT count(*),COALESCE(round(avg(rating)*100),0)::integer,COALESCE(round(avg(reliability)*100),0)::integer,COALESCE(round(avg(communication)*100),0)::integer,COALESCE(round(avg(description_accuracy)*100),0)::integer FROM ranked WHERE position=1`, id).Scan(&v.ScoredBuyers, &v.ScoreHundredths, &v.Dimensions.Reliability, &v.Dimensions.Communication, &v.Dimensions.Description)
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT id,rating,safe_text,reliability,communication,description_accuracy,sample_class,transaction_environment,financial_state,dispute_open,signals,created_at FROM p11.review_sample_facts
    WHERE subject_id=$1 AND author_role='BUYER' AND state='VISIBLE' AND created_at>=transaction_timestamp()-interval '180 days' AND id::text>$2 ORDER BY id LIMIT $3`, id, after, limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var r PublicReview
			if e = rows.Scan(&r.ID, &r.Rating, &r.Comment, &r.Dimensions.Reliability, &r.Dimensions.Communication, &r.Dimensions.Description, &r.Class, &r.Environment, &r.Financial, &r.Disputed, &r.Signals, &r.Created); e != nil {
				return e
			}
			if r.Signals == nil {
				r.Signals = []string{}
			}
			v.Items = append(v.Items, r)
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
