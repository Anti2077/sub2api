package operatingledger

import (
	"context"
	"database/sql"
)

// RequestContextCoverage counts durable settlements, not usage-log estimates or
// financial proof. Missing historical contexts remain visible, never backfilled
// using current account, reward-card or subscription configuration.
type RequestContextCoverage struct {
	Settlements               string `json:"settlements"`
	CapturedContexts          string `json:"captured_contexts"`
	MissingContexts           string `json:"missing_contexts"`
	BenefitRequests           string `json:"benefit_requests"`
	SubscriptionRequests      string `json:"subscription_requests"`
	MissingSubscriptionSource string `json:"missing_subscription_source"`
	MissingRewardReceipt      string `json:"missing_reward_receipt"`
	Complete                  bool   `json:"complete"`
	Reason                    string `json:"reason"`
}

func requestContextCoverage(ctx context.Context, tx *sql.Tx, p Period) (*RequestContextCoverage, error) {
	r := &RequestContextCoverage{Reason: "captured_request_identity_is_not_financial_reconciliation"}
	e := tx.QueryRowContext(ctx, `SELECT COUNT(*)::text,COUNT(c.billing_fact_id)::text,
 COUNT(*) FILTER(WHERE c.billing_fact_id IS NULL)::text,
 COUNT(*) FILTER(WHERE f.benefit_charge>0)::text,
 COUNT(*) FILTER(WHERE f.subscription_charge>0 OR c.original_subscription_credit>0)::text,
 COUNT(*) FILTER(WHERE (f.subscription_charge>0 OR c.original_subscription_credit>0) AND c.subscription_snapshot IS NULL)::text,
 COUNT(*) FILTER(WHERE f.benefit_charge>0 AND c.reward_receipt_id IS NULL)::text
 FROM operating_ledger_billing_facts f LEFT JOIN operating_ledger_events e ON e.event_id=f.event_id
 LEFT JOIN operating_ledger_request_contexts c ON c.billing_fact_id=f.id
 WHERE f.phase IN ('settle','image_capture') AND COALESCE(e.occurred_at,f.observed_at)>=$1 AND COALESCE(e.occurred_at,f.observed_at)<$2`, p.From, p.To).
		Scan(&r.Settlements, &r.CapturedContexts, &r.MissingContexts, &r.BenefitRequests, &r.SubscriptionRequests, &r.MissingSubscriptionSource, &r.MissingRewardReceipt)
	return r, e
}
