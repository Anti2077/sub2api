// Package operatingledger provides the read-only bootstrap of operating accounts.
// Until durable ledger capture is implemented, existing usage is observation only:
// no legacy charge, price or zero default is treated as cash or procurement cost.
package operatingledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"
	_ "time/tzdata"
)

const SchemaVersion = "0.2-read-2"
const Timezone = "Asia/Shanghai"
const NotInitialized = "ledger_not_initialized"

var ErrInvalidPeriod = errors.New("invalid operating ledger period")

type Period struct {
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	Timezone string    `json:"timezone"`
}

// ParsePeriod accepts explicit instants and bounds each read to at most a year.
// Calendar-month boundaries are converted by the client using Asia/Shanghai.
func ParsePeriod(from, to, zone string) (Period, error) {
	if zone != "" && zone != Timezone {
		return Period{}, fmt.Errorf("%w: timezone must be %s", ErrInvalidPeriod, Timezone)
	}
	a, ea := time.Parse(time.RFC3339Nano, from)
	b, eb := time.Parse(time.RFC3339Nano, to)
	if ea != nil || eb != nil || !b.After(a) || a.Year() < 1970 || b.Year() > 9999 || b.Sub(a) > 366*24*time.Hour {
		return Period{}, ErrInvalidPeriod
	}
	loc, err := time.LoadLocation(Timezone)
	if err != nil {
		return Period{}, err
	}
	return Period{a.In(loc), b.In(loc), Timezone}, nil
}

type Money struct {
	Amount   *string `json:"amount"`
	Currency *string `json:"currency"`
	Status   string  `json:"status"`
	Reason   string  `json:"reason"`
}
type Coverage struct {
	Numerator   *string `json:"numerator"`
	Denominator *string `json:"denominator"`
	Ratio       *string `json:"ratio"`
	Unit        string  `json:"unit"`
	Status      string  `json:"status"`
	Reason      string  `json:"reason"`
}
type Summary struct {
	SchemaVersion          string               `json:"schema_version"`
	LedgerStatus           string               `json:"ledger_status"`
	FinancialCutoverStatus string               `json:"financial_cutover_status"`
	Runtime                *RuntimeStatus       `json:"runtime,omitempty"`
	RecordedSubtotals      RecordedSubtotals    `json:"recorded_subtotals"`
	Period                 Period               `json:"period"`
	AsOf                   time.Time            `json:"as_of"`
	ReportVersion          *string              `json:"report_version"`
	ProcessedWatermark     *string              `json:"processed_watermark"`
	PendingCount           *string              `json:"pending_count"`
	ObservedRequestCount   string               `json:"observed_request_count"`
	ObservationSource      string               `json:"observation_source"`
	RecognizedRevenue      Money                `json:"recognized_revenue"`
	ActualCost             Money                `json:"actual_cost"`
	OperatingExpense       Money                `json:"operating_expense"`
	CashIn                 Money                `json:"cash_in"`
	CashOut                Money                `json:"cash_out"`
	KnownMargin            Money                `json:"known_margin"`
	EstimatedUpstreamCost  *EstimatedCostReport `json:"estimated_upstream_cost,omitempty"`
	Completeness           map[string]Coverage  `json:"completeness"`
	Warnings               []string             `json:"warnings"`
}

// RecordedSubtotals are amounts explicitly entered into the ledger. They are
// useful known values, but do not claim complete business coverage or profit.
type RecordedSubtotals struct {
	Complete         bool  `json:"complete"`
	CashIn           Money `json:"cash_in"`
	CashOut          Money `json:"cash_out"`
	OperatingExpense Money `json:"operating_expense"`
}

type Reader struct{ db *sql.DB }

func NewReader(db *sql.DB) *Reader { return &Reader{db: db} }

// A single SELECT gives count and database observation time from one snapshot.
// Group the two columns directly so PostgreSQL can use ordinary grouping paths
// instead of sorting composite records inside COUNT(DISTINCT). NULL request IDs
// still form one group per API key, while empty IDs and different keys stay apart.
// Do not replace this with SUM(actual_cost): it is not procurement evidence.
const summarySQL = `SELECT COUNT(*), statement_timestamp(),
 EXISTS(SELECT 1 FROM operating_ledger_financial_cutover WHERE singleton)
 FROM (
 SELECT api_key_id, request_id FROM usage_logs
 WHERE created_at >= $1 AND created_at < $2 AND created_at <= statement_timestamp()
 GROUP BY api_key_id, request_id
) observed_requests`

func (r *Reader) Summary(ctx context.Context, p Period) (*Summary, error) {
	validated, err := ParsePeriod(p.From.Format(time.RFC3339Nano), p.To.Format(time.RFC3339Nano), p.Timezone)
	if err != nil {
		return nil, err
	}
	if r == nil || r.db == nil {
		return nil, errors.New("operating ledger reader unavailable")
	}
	var n int64
	var asOf time.Time
	var cutoverRecorded bool
	if err := r.db.QueryRowContext(ctx, summarySQL, validated.From.UTC(), validated.To.UTC()).Scan(&n, &asOf, &cutoverRecorded); err != nil {
		return nil, err
	}
	if n < 0 {
		return nil, errors.New("invalid observed request count")
	}
	ledgerStatus := "not_initialized"
	cutoverStatus := "not_initialized"
	unknownReason := NotInitialized
	if cutoverRecorded {
		// A recorded cutover is only an opening boundary; it does not prove that
		// historical or current income, costs, or policy are fully reconciled.
		ledgerStatus = "shadow_unreconciled"
		cutoverStatus = "recorded_unreconciled"
		unknownReason = "financial_cutover_recorded_reconciliation_incomplete"
	}
	unknown := Money{Status: "unknown", Reason: unknownReason}
	var cashIn, cashOut, expenses string
	if err := r.db.QueryRowContext(ctx, `SELECT
 (SELECT COALESCE(SUM(amount),0)::text FROM operating_ledger_cash WHERE direction='in' AND effective_at >= $1 AND effective_at < $2),
 (SELECT COALESCE(SUM(amount),0)::text FROM operating_ledger_cash WHERE direction='out' AND effective_at >= $1 AND effective_at < $2),
 (SELECT COALESCE(SUM(CASE WHEN reversal_of IS NULL THEN amount ELSE -amount END),0)::text FROM operating_ledger_expenses WHERE incurred_at >= $1 AND incurred_at < $2)`, validated.From, validated.To).Scan(&cashIn, &cashOut, &expenses); err != nil {
		return nil, err
	}
	known := func(amount string) Money {
		currency := "CNY"
		value := parseDecimal(amount).StringFixed(10)
		return Money{Amount: &value, Currency: &currency, Status: "known", Reason: "recorded_entries_only"}
	}
	runtime, err := runtimeStatus(ctx, r.db)
	if errors.Is(err, sql.ErrNoRows) {
		runtime = nil
	} else if err != nil {
		return nil, err
	}
	zero, denom, ratio := "0", strconv.FormatInt(n, 10), "0.0000000000"
	requests := Coverage{Numerator: &zero, Denominator: &denom, Ratio: &ratio, Unit: "observed_requests", Status: "known", Reason: "observed_usage_only"}
	if n == 0 {
		requests.Ratio = nil
		requests.Status = "not_applicable"
		requests.Reason = "no_observed_requests"
	}
	coverage := map[string]Coverage{"requests": requests}
	for name, unit := range map[string]string{"balance": "site_balance", "cost": "money", "receipts": "money", "paired_margin": "observed_requests"} {
		coverage[name] = Coverage{Unit: unit, Status: "unknown", Reason: unknownReason}
	}
	warnings := []string{"usage_observations_are_not_a_complete_ledger", "currency_and_exchange_rate_unverified"}
	if !cutoverRecorded {
		warnings = append(warnings, NotInitialized)
	} else {
		warnings = append(warnings, unknownReason)
	}
	estimate, err := r.EstimatedCosts(ctx, validated)
	if err != nil {
		return nil, err
	}
	return &Summary{SchemaVersion: SchemaVersion, LedgerStatus: ledgerStatus, FinancialCutoverStatus: cutoverStatus, Runtime: runtime, RecordedSubtotals: RecordedSubtotals{Complete: false, CashIn: known(cashIn), CashOut: known(cashOut), OperatingExpense: known(expenses)}, Period: validated, AsOf: asOf.UTC(), ObservedRequestCount: denom, ObservationSource: "usage_logs_distinct_api_key_request_id", RecognizedRevenue: unknown, ActualCost: unknown, OperatingExpense: unknown, CashIn: unknown, CashOut: unknown, KnownMargin: unknown, EstimatedUpstreamCost: estimate, Completeness: coverage, Warnings: warnings}, nil
}

type Capabilities struct {
	SchemaVersion          string          `json:"schema_version"`
	LedgerStatus           string          `json:"ledger_status"`
	FinancialCutoverStatus string          `json:"financial_cutover_status"`
	RuntimeStatus          string          `json:"runtime_status"`
	ReadOnly               bool            `json:"read_only"`
	Precision              map[string]int  `json:"precision"`
	Timezones              []string        `json:"timezones"`
	CreditUnits            []string        `json:"credit_units"`
	Currencies             []string        `json:"currencies"`
	Permissions            []string        `json:"permissions"`
	Features               map[string]bool `json:"features"`
	PolicyVersions         []string        `json:"policy_versions"`
	Cutover                *string         `json:"cutover"`
	MaxPeriodDays          int             `json:"max_period_days"`
	QuantityLimits         map[string]int  `json:"quantity_limits,omitempty"`
}

func ReadCapabilities() Capabilities {
	return Capabilities{SchemaVersion: SchemaVersion, LedgerStatus: "unknown", FinancialCutoverStatus: "unknown", RuntimeStatus: "unknown", ReadOnly: true, Precision: map[string]int{"credit": 8, "cny_cash": 2, "allocation": 10, "exchange_rate": 18}, Timezones: []string{Timezone}, CreditUnits: []string{"site_balance"}, Currencies: []string{}, Permissions: []string{"ledger:read"}, Features: map[string]bool{"capabilities": true, "summary": true, "monetary_reporting": false, "sales": false, "adjustments": false, "expenses": false, "export": false, "fifo": false}, PolicyVersions: []string{}, MaxPeriodDays: 366}
}

// WriteCapabilities describes only the delivered development slice. A complete
// income/cost report, policy adoption, export and production cutover stay closed.
func WriteCapabilities() Capabilities {
	c := ReadCapabilities()
	c.SchemaVersion = "0.2-write-1"
	c.LedgerStatus = "unknown"
	c.ReadOnly = false
	c.Currencies = []string{"CNY"}
	c.Permissions = []string{"ledger:finance", "ledger:runtime", "ledger:read", "ledger:batches", "ledger:code_delivery", "ledger:sales", "ledger:expense", "ledger:adjust", "ledger:shadow", "ledger:evidence"}
	for _, k := range []string{"subscription_settlements", "subscription_refunds", "subscription_refund_reversals", "financial_cutover", "financial_monthly", "financial_entries", "request_cost_evidence", "request_cost_reporting", "request_context_snapshots", "runtime_control", "runtime_status", "payment_source_observations", "sale_amendments", "procurement_refunds", "cost_evidence_transfers", "redeem_batches", "redeem_cost_preview", "sales", "expenses", "expense_payments", "expense_reversals", "cash_refund_recording", "operation_lookup", "audit", "shadow_fifo", "recorded_monthly_subtotals", "evidenced_consumption", "income_evidence", "cost_evidence", "procurements", "immutable_report_versions"} {
		c.Features[k] = true
	}
	c.QuantityLimits = map[string]int{"redeem_batches": 100, "sales_codes": 100, "page_size": 50, "snapshot_rows": 10000}
	c.Features["adjustments"] = false
	c.PolicyVersions = []string{"stable_cents_v1", "batch_last_remainder_v1", "shadow_fifo_v1"}
	return c
}
