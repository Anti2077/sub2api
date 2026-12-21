package operatingledger

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// FinancialReport is an explicit, versioned calculation over captured inputs.
// Even full coverage of captured requests cannot certify uncaptured business,
// adopt an accounting policy, or initialize financial cutover.
type FinancialReport struct {
	SubscriptionRevenue *FinancialMetric  `json:"subscription_revenue,omitempty"`
	SubscriptionCash    *SubscriptionCash `json:"subscription_cash,omitempty"`
	PolicyVersion       string            `json:"policy_version"`
	EntriesAvailable    bool              `json:"entries_available"`
	Complete            bool              `json:"complete"`
	Cutover             FinancialCutover  `json:"cutover"`
	BlockedReasons      []string          `json:"blocked_reasons"`
	RecognizedRevenue   FinancialMetric   `json:"recognized_revenue"`
	ActualCost          FinancialMetric   `json:"actual_cost"`
	GrossProfit         FinancialMetric   `json:"gross_profit"`
	OperatingExpense    FinancialMetric   `json:"operating_expense"`
	OperatingProfit     FinancialMetric   `json:"operating_profit"`
}

var errFinancialDetailLimit = errors.New("financial detail limit exceeded")

// Keep the existing monthly report usable when the new bounded financial
// breakdown cannot fit. Never silently return a truncated financial subtotal.
func unavailableFinancialReport() *FinancialReport {
	m := FinancialMetric{Money: Money{Status: "unknown", Reason: "financial_detail_limit_exceeded_narrow_period"}, KnownSubtotal: Money{Status: "unknown", Reason: "financial_calculation_not_completed"}, Coverage: Coverage{Status: "unknown", Reason: "financial_calculation_not_completed", Unit: "captured_inputs"}, Basis: "not_computed"}
	return &FinancialReport{PolicyVersion: "shadow_fifo_v1_request_net_v1", Cutover: FinancialCutover{Status: "not_initialized"}, BlockedReasons: []string{"financial_detail_limit_exceeded_narrow_period", "financial_cutover_not_initialized", "shadow_policy_not_adopted"}, RecognizedRevenue: m, ActualCost: m, GrossProfit: m, OperatingExpense: m, OperatingProfit: m}
}

type FinancialCutover struct {
	Status            string     `json:"status"`
	EffectiveAt       *time.Time `json:"effective_at"`
	OpeningReconciled bool       `json:"opening_reconciled"`
}
type FinancialMetric struct {
	Money
	KnownSubtotal         Money    `json:"known_subtotal"`
	Coverage              Coverage `json:"coverage"`
	CapturedScopeComplete bool     `json:"captured_scope_complete"`
	Basis                 string   `json:"basis"`
}
type FinancialEntry struct {
	EntryID      string    `json:"entry_id"`
	SourceType   string    `json:"source_type"`
	SourceID     string    `json:"source_id"`
	Metric       string    `json:"metric"`
	RecognizedAt time.Time `json:"recognized_at"`
	PeriodStart  time.Time `json:"period_start"`
	PeriodEnd    time.Time `json:"period_end"`
	Money
	ReversalOf *string `json:"reversal_of"`
}

// Collapse only complete pure-wallet income slices into request income. A
// wallet component of mixed subscription/benefit usage is not full request
// income. Cost comes from the existing mutually-exclusive whole-request view;
// never add its value to wallet slice costs a second time.
const financialRequestsSQL = `SELECT f.id::text,c.occurred_at,
 CASE WHEN f.balance_charge>0 AND f.subscription_charge=0 AND f.benefit_charge=0
  AND a.credit=f.balance_charge AND a.missing_income=0 THEN a.revenue END::text,
 c.cost::text,c.cost_origin
 FROM operating_ledger_billing_facts f JOIN operating_ledger_request_costs c ON c.billing_fact_id=f.id
 LEFT JOIN (SELECT billing_fact_id,SUM(credit) credit,COUNT(*) FILTER(WHERE revenue IS NULL) missing_income,SUM(revenue) revenue
  FROM operating_ledger_consumption_evidence GROUP BY billing_fact_id) a ON a.billing_fact_id=f.id
 WHERE c.occurred_at >= $1 AND c.occurred_at < $2 ORDER BY c.occurred_at,f.id LIMIT 5001`

func financialMetric(total decimal.Decimal, known, denominator int64, unit, basis string) FinancialMetric {
	num, den := strconv.FormatInt(known, 10), strconv.FormatInt(denominator, 10)
	coverage := Coverage{Numerator: &num, Denominator: &den, Unit: unit, Status: "known", Reason: "captured_inputs_only_not_business_completeness"}
	if denominator == 0 {
		coverage.Status = "not_applicable"
		coverage.Reason = "no_captured_inputs"
	} else {
		ratio := decimal.NewFromInt(known).DivRound(decimal.NewFromInt(denominator), 10).StringFixed(10)
		coverage.Ratio = &ratio
	}
	subtotal := subsetMoney(total, known)
	subtotal.Reason = "known_inputs_only_not_complete_business_accounts"
	return FinancialMetric{Money: Money{Status: "unknown", Reason: "financial_cutover_and_policy_not_adopted"}, KnownSubtotal: subtotal, Coverage: coverage, CapturedScopeComplete: denominator > 0 && known == denominator, Basis: basis}
}
func financialReport(ctx context.Context, tx *sql.Tx, p Period) (*FinancialReport, []FinancialEntry, error) {
	r := &FinancialReport{PolicyVersion: "shadow_fifo_v1_request_net_v1", EntriesAvailable: true, Cutover: FinancialCutover{Status: "not_initialized"}, BlockedReasons: []string{"financial_cutover_not_initialized", "shadow_policy_not_adopted", "historical_and_uncaptured_activity_not_reconciled", "subscription_period_revenue_not_reconciled", "benefit_revenue_not_reconciled", "payment_refund_fx_not_reconciled", "recorded_expenses_not_complete_accounts"}}
	entries := []FinancialEntry{}
	revenue, cost, expense := decimal.Zero, decimal.Zero, decimal.Zero
	var n, rn, cn, pn, en int64
	rows, err := tx.QueryContext(ctx, financialRequestsSQL, p.From, p.To)
	if err != nil {
		return nil, nil, err
	}
	add := func(id, typ, source, metric string, at time.Time, raw sql.NullString, reason string, reversal *string) {
		e := FinancialEntry{EntryID: id, SourceType: typ, SourceID: source, Metric: metric, RecognizedAt: at, PeriodStart: p.From, PeriodEnd: p.To, Money: Money{Status: "unknown", Reason: reason}, ReversalOf: reversal}
		if raw.Valid {
			amount, currency := parseDecimal(raw.String).StringFixed(10), "CNY"
			e.Amount = &amount
			e.Currency = &currency
			e.Status = "known"
			if metric == "recognized_revenue" {
				e.Reason = "complete_pure_wallet_income_evidence"
			}
		}
		entries = append(entries, e)
	}
	for rows.Next() {
		var id, origin string
		var at time.Time
		var rev, cst sql.NullString
		if err = rows.Scan(&id, &at, &rev, &cst, &origin); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		n++
		if n > 5000 {
			_ = rows.Close()
			return nil, nil, errFinancialDetailLimit
		}
		if rev.Valid {
			rn++
			revenue = revenue.Add(parseDecimal(rev.String))
		}
		if cst.Valid {
			cn++
			cost = cost.Add(parseDecimal(cst.String))
		}
		if rev.Valid && cst.Valid {
			pn++
		}
		add("request:"+id+":revenue", "wallet_request", id, "recognized_revenue", at, rev, "complete_pure_wallet_income_evidence_required", nil)
		add("request:"+id+":cost", "request_supplier_cost", id, "actual_cost", at, cst, origin, nil)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, nil, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT id::text,incurred_at,(CASE WHEN reversal_of IS NULL THEN amount ELSE -amount END)::text,reversal_of::text FROM operating_ledger_expenses WHERE incurred_at >= $1 AND incurred_at < $2 ORDER BY incurred_at,id LIMIT 5001`, p.From, p.To)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id, amount string
		var at time.Time
		var reversal sql.NullString
		if err = rows.Scan(&id, &at, &amount, &reversal); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		en++
		if en > 5000 {
			_ = rows.Close()
			return nil, nil, errFinancialDetailLimit
		}
		expense = expense.Add(parseDecimal(amount))
		var parent *string
		if reversal.Valid {
			s := "expense:" + reversal.String
			parent = &s
		}
		add("expense:"+id, "operating_expense", id, "operating_expense", at, sql.NullString{String: amount, Valid: true}, "recorded_incurred_expense_or_reversal", parent)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, nil, err
	}
	r.RecognizedRevenue = financialMetric(revenue, rn, n, "captured_requests", "pure_wallet_income_evidence")
	r.ActualCost = financialMetric(cost, cn, n, "captured_requests", "whole_request_or_complete_wallet_cost_once")
	r.GrossProfit = financialMetric(revenue.Sub(cost), pn, n, "captured_requests", "known_revenue_minus_all_known_request_cost_inputs")
	// A subtotal is useful only when both income and costs have known inputs.
	// Incomplete income must not turn all known costs into an asserted loss.
	if rn == 0 || cn == 0 {
		r.GrossProfit.KnownSubtotal = Money{Status: "unknown", Reason: "income_and_cost_inputs_required"}
	} else {
		r.GrossProfit.KnownSubtotal = subsetMoney(revenue.Sub(cost), 1)
		r.GrossProfit.KnownSubtotal.Reason = "net_known_inputs_not_complete_profit"
	}
	r.OperatingExpense = financialMetric(expense, en, en, "recorded_expense_entries", "incurred_expense_less_explicit_reversals")
	r.OperatingProfit = financialMetric(revenue.Sub(cost).Sub(expense), pn, n, "captured_requests", "net_known_inputs_less_recorded_expenses_only")
	r.OperatingProfit.KnownSubtotal = r.GrossProfit.KnownSubtotal
	if r.GrossProfit.KnownSubtotal.Amount != nil {
		r.OperatingProfit.KnownSubtotal = subsetMoney(revenue.Sub(cost).Sub(expense), 1)
		r.OperatingProfit.KnownSubtotal.Reason = "net_known_inputs_and_recorded_expenses_not_complete_profit"
	}
	if err = appendSubscriptionFinancial(ctx, tx, p, r, &entries, revenue, cost, expense, n, rn, cn, pn, en); err != nil {
		return nil, nil, err
	}
	return r, entries, nil
}

type FinancialEntriesPage struct {
	ReportVersion    string           `json:"report_version"`
	PolicyVersion    string           `json:"policy_version"`
	Metric           string           `json:"metric"`
	Items            []FinancialEntry `json:"items"`
	NextCursor       *string          `json:"next_cursor"`
	AsOf             time.Time        `json:"as_of"`
	DatabaseSnapshot string           `json:"database_snapshot"`
}
type financialCursor struct {
	Version string `json:"version"`
	Metric  string `json:"metric"`
	Offset  int    `json:"offset"`
}

// Entries are read solely from the immutable saved report. No current evidence
// joins or clocks can rewrite the breakdown of an older report version.
func (s *Store) FinancialEntries(ctx context.Context, version, metric, cursor string) (*FinancialEntriesPage, error) {
	if _, err := uuid.Parse(version); err != nil {
		return nil, invalid("version", "report UUID required")
	}
	switch metric {
	case "recognized_revenue", "actual_cost", "gross_profit", "operating_expense", "operating_profit":
	default:
		return nil, invalid("metric", "unsupported financial metric")
	}
	offset := 0
	if cursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(cursor)
		var c financialCursor
		if err != nil || json.Unmarshal(b, &c) != nil || c.Version != version || c.Metric != metric || c.Offset < 0 || c.Offset%50 != 0 {
			return nil, invalid("cursor", "cursor must match report version and metric")
		}
		offset = c.Offset
	}
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT report FROM operating_ledger_report_versions WHERE id=$1`, version).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, missing()
	}
	if err != nil {
		return nil, err
	}
	var report MonthlyReport
	if err = json.Unmarshal(raw, &report); err != nil {
		return nil, err
	}
	if report.Financial == nil {
		return nil, conflict("LEDGER_REPORT_FEATURE_UNAVAILABLE")
	}
	if !report.Financial.EntriesAvailable {
		return nil, conflict("LEDGER_FINANCIAL_DETAILS_UNAVAILABLE")
	}
	selected := []FinancialEntry{}
	for _, source := range report.FinancialEntries {
		include := source.Metric == metric
		sign := 1
		if metric == "gross_profit" || metric == "operating_profit" {
			include = source.Metric == "recognized_revenue" || source.Metric == "actual_cost" || (metric == "operating_profit" && source.Metric == "operating_expense")
			if source.Metric != "recognized_revenue" {
				sign = -1
			}
		}
		if !include {
			continue
		}
		e := source
		if sign < 0 && e.Amount != nil {
			amount := parseDecimal(*e.Amount).Neg().StringFixed(10)
			e.Amount = &amount
		}
		selected = append(selected, e)
	}
	if offset > len(selected) {
		return nil, invalid("cursor", "cursor offset outside snapshot")
	}
	end := offset + 50
	if end > len(selected) {
		end = len(selected)
	}
	page := &FinancialEntriesPage{ReportVersion: version, PolicyVersion: report.Financial.PolicyVersion, Metric: metric, Items: selected[offset:end], AsOf: report.AsOf, DatabaseSnapshot: report.DatabaseSnapshot}
	if end < len(selected) {
		b, _ := json.Marshal(financialCursor{version, metric, end})
		next := base64.RawURLEncoding.EncodeToString(b)
		page.NextCursor = &next
	}
	return page, nil
}
