package operatingledger

import (
	"context"
	"database/sql"
	"strconv"

	"github.com/shopspring/decimal"
)

const CostEstimateMethod = "usage_logs.total_cost * COALESCE(account_rate_multiplier, 1); estimate only, separate from supplier evidence"

type PendingImageAccount struct {
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	Reason      string `json:"reason"`
}

type EstimatedCostReport struct {
	ReportVersion                   string                `json:"report_version"`
	Period                          Period                `json:"period"`
	EstimatedUpstreamCostByCurrency []Money               `json:"estimated_upstream_cost_by_currency"`
	EstimatedUpstreamCostCNY        Money                 `json:"estimated_upstream_cost_cny"`
	Methodology                     string                `json:"methodology"`
	RequestCount                    string                `json:"request_count"`
	PendingImageMultiplierAccounts  []PendingImageAccount `json:"pending_image_multiplier_accounts"`
	CurrencyConversion              string                `json:"currency_conversion"`
}

type estimatedCostQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// EstimatedCosts is deliberately an estimate over usage logs, not supplier-cost
// evidence. A null historical multiplier follows the documented 1.0 default.
func (r *Reader) EstimatedCosts(ctx context.Context, p Period) (*EstimatedCostReport, error) {
	if r == nil || r.db == nil {
		return nil, sql.ErrConnDone
	}
	return estimatedCosts(ctx, r.db, p)
}

func estimatedCosts(ctx context.Context, q estimatedCostQuerier, p Period) (*EstimatedCostReport, error) {
	var amount string
	var count int64
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(total_cost*COALESCE(account_rate_multiplier,1)),0)::text,COUNT(*)
 FROM usage_logs WHERE created_at >= $1 AND created_at < $2`, p.From.UTC(), p.To.UTC()).Scan(&amount, &count); err != nil {
		return nil, err
	}
	accounts := make([]PendingImageAccount, 0)
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT u.account_id::text,COALESCE(a.name,'(deleted account)')
 FROM usage_logs u LEFT JOIN accounts a ON a.id=u.account_id
 WHERE u.created_at >= $1 AND u.created_at < $2 AND (u.image_input_tokens>0 OR u.image_output_tokens>0)
 AND COALESCE(u.account_rate_multiplier,1)=1 ORDER BY 1`, p.From.UTC(), p.To.UTC())
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var account PendingImageAccount
		if err := rows.Scan(&account.AccountID, &account.AccountName); err != nil {
			_ = rows.Close()
			return nil, err
		}
		account.Reason = "image_usage_multiplier_is_1_or_missing; verify manually"
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	value := parseDecimal(amount).StringFixed(10)
	currency := "USD"
	status := "known"
	reason := "estimated_from_usage_logs"
	cny := Money{Status: "pending", Reason: "no_exchange_rate_with_source_and_observed_at"}
	if len(accounts) > 0 {
		status = "pending"
		reason = "image_account_multiplier_review_required"
	}
	return &EstimatedCostReport{
		ReportVersion: "cost-estimate-v1", Period: p,
		EstimatedUpstreamCostByCurrency: []Money{{Amount: &value, Currency: &currency, Status: status, Reason: reason}},
		EstimatedUpstreamCostCNY:        cny, Methodology: CostEstimateMethod,
		RequestCount: strconv.FormatInt(count, 10), PendingImageMultiplierAccounts: accounts,
		CurrencyConversion: "USD to CNY is not applied without a rate source and observation timestamp",
	}, nil
}

func estimatedRequestCost(totalCost, accountRateMultiplier decimal.Decimal) decimal.Decimal {
	return totalCost.Mul(accountRateMultiplier)
}
