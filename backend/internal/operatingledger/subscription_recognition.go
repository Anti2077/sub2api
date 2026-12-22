package operatingledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

type subscriptionRefund struct {
	ID              string
	At              time.Time
	Book, Cash, Fee decimal.Decimal
	Reversal        *string
}

// Each segment uses a cumulative rounded endpoint. Subtracting two endpoints
// conserves all ten decimal places across arbitrary adjacent report periods.
// Refunds cancel unearned consideration first. Reversals restore consideration
// prospectively over the unchanged actual remaining grant, or immediately after
// expiry. Neither operation changes the entitlement or calls a payment provider.
func subscriptionRecognitionAt(start, end time.Time, gross decimal.Decimal, events []subscriptionRefund, cut time.Time) (decimal.Decimal, decimal.Decimal) {
	recognized, deferred := decimal.Zero, gross
	cursor := start
	accrue := func(until time.Time) {
		if until.After(end) {
			until = end
		}
		if !until.After(cursor) || !end.After(cursor) {
			return
		}
		earned := deferred.Mul(decimal.NewFromInt(until.UnixMicro()-cursor.UnixMicro())).DivRound(decimal.NewFromInt(end.UnixMicro()-cursor.UnixMicro()), 10)
		recognized = recognized.Add(earned)
		deferred = deferred.Sub(earned)
		cursor = until
	}
	for _, event := range events {
		if !event.At.Before(cut) {
			break
		}
		accrue(event.At)
		if event.Reversal != nil {
			if !event.At.Before(end) {
				recognized = recognized.Add(event.Book)
			} else {
				deferred = deferred.Add(event.Book)
			}
		} else if event.Book.GreaterThan(deferred) {
			recognized = recognized.Sub(event.Book.Sub(deferred))
			deferred = decimal.Zero
		} else {
			deferred = deferred.Sub(event.Book)
		}
	}
	accrue(cut)
	return recognized, deferred
}

type subscriptionInputs struct {
	Entries                                               []FinancialEntry
	Revenue, Expense, GrossCash, RefundCash, Fees, FXLoss decimal.Decimal
	Count, Known                                          int64
}

func loadSubscriptionRefunds(ctx context.Context, tx *sql.Tx, settlement string) ([]subscriptionRefund, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id::text,effective_at,book_cny::text,cash_cny::text,fee_cny::text,reversal_of::text FROM operating_ledger_subscription_refunds WHERE settlement_id=$1 ORDER BY effective_at,created_at,id LIMIT 5001`, settlement)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []subscriptionRefund{}
	for rows.Next() {
		var x subscriptionRefund
		var book, cash, fee string
		var rev sql.NullString
		if err = rows.Scan(&x.ID, &x.At, &book, &cash, &fee, &rev); err != nil {
			return nil, err
		}
		if rev.Valid {
			x.Reversal = &rev.String
		}
		x.Book, x.Cash, x.Fee = parseDecimal(book), parseDecimal(cash), parseDecimal(fee)
		out = append(out, x)
		if len(out) > 5000 {
			return nil, errFinancialDetailLimit
		}
	}
	return out, rows.Err()
}
func financeMoney(value decimal.Decimal, reason string) Money {
	a, c := value.StringFixed(10), "CNY"
	return Money{Amount: &a, Currency: &c, Status: "known", Reason: reason}
}
func subscriptionFinancialInputs(ctx context.Context, tx *sql.Tx, p Period) (*subscriptionInputs, error) {
	var asOf time.Time
	if err := tx.QueryRowContext(ctx, `SELECT transaction_timestamp()`).Scan(&asOf); err != nil {
		return nil, err
	}
	endAt := p.To
	if endAt.After(asOf) {
		endAt = asOf
	}
	startAt := p.From
	if startAt.After(endAt) {
		startAt = endAt
	}

	rows, err := tx.QueryContext(ctx, `SELECT r.order_id::text,g.term_status,g.grant_starts_at,g.grant_expires_at,s.id::text,s.gross_cny::text,s.fee_cny::text,s.settled_at
 FROM operating_ledger_payment_receipts r LEFT JOIN operating_ledger_subscription_grants g ON g.order_id=r.order_id
 LEFT JOIN operating_ledger_subscription_settlements s ON s.order_id=r.order_id
 WHERE r.order_type='subscription' AND ((r.paid_at >= $1 AND r.paid_at < $2) OR (g.grant_starts_at < $2 AND g.grant_expires_at > $1)
 OR (s.settled_at >= $1 AND s.settled_at < $2) OR EXISTS(SELECT 1 FROM operating_ledger_subscription_refunds x WHERE x.settlement_id=s.id AND x.effective_at >= $1 AND x.effective_at < $2))
 ORDER BY r.order_id LIMIT 5001`, p.From, p.To)
	if err != nil {
		return nil, err
	}
	type input struct {
		order                          string
		status, settlement, gross, fee sql.NullString
		start, end, settled            sql.NullTime
	}
	sources := []input{}
	for rows.Next() {
		var x input
		if err = rows.Scan(&x.order, &x.status, &x.start, &x.end, &x.settlement, &x.gross, &x.fee, &x.settled); err != nil {
			_ = rows.Close()
			return nil, err
		}
		sources = append(sources, x)
		if len(sources) > 5000 {
			_ = rows.Close()
			return nil, errFinancialDetailLimit
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	out := &subscriptionInputs{Entries: []FinancialEntry{}}
	appendEntry := func(id, source, metric string, at time.Time, m Money, rev *string) {
		out.Entries = append(out.Entries, FinancialEntry{EntryID: id, SourceType: "subscription_settlement", SourceID: source, Metric: metric, RecognizedAt: at, PeriodStart: p.From, PeriodEnd: p.To, Money: m, ReversalOf: rev})
	}
	for _, x := range sources {
		out.Count++
		if x.status.String != "recorded" || !x.start.Valid || !x.end.Valid || !x.settlement.Valid {
			appendEntry("subscription:"+x.order+":revenue", x.order, "recognized_revenue", p.From, Money{Status: "unknown", Reason: "actual_grant_and_cny_settlement_required"}, nil)
			continue
		}
		events, e := loadSubscriptionRefunds(ctx, tx, x.settlement.String)
		if e != nil {
			return nil, e
		}
		if len(events)+len(out.Entries) > 10000 {
			return nil, errFinancialDetailLimit
		}
		before, _ := subscriptionRecognitionAt(x.start.Time, x.end.Time, parseDecimal(x.gross.String), events, startAt)
		after, _ := subscriptionRecognitionAt(x.start.Time, x.end.Time, parseDecimal(x.gross.String), events, endAt)
		rev := after.Sub(before)
		out.Revenue = out.Revenue.Add(rev)
		out.Known++
		appendEntry("subscription:"+x.order+":revenue", x.order, "recognized_revenue", p.From, financeMoney(rev, "actual_grant_elapsed_time_net_refunds"), nil)
		if !x.settled.Time.Before(p.From) && x.settled.Time.Before(p.To) && !x.settled.Time.After(asOf) {
			fee := parseDecimal(x.fee.String)
			out.GrossCash = out.GrossCash.Add(parseDecimal(x.gross.String))
			out.Fees = out.Fees.Add(fee)
			out.Expense = out.Expense.Add(fee)
			appendEntry("settlement:"+x.settlement.String+":fee", x.settlement.String, "operating_expense", x.settled.Time, financeMoney(fee, "actual_payment_settlement_fee"), nil)
		}
		for _, event := range events {
			if !event.At.Before(p.From) && event.At.Before(p.To) && !event.At.After(asOf) {
				sign := decimal.NewFromInt(1)
				var parent *string
				if event.Reversal != nil {
					sign = sign.Neg()
					value := "refund:" + *event.Reversal + ":expense"
					parent = &value
				}
				fx := event.Cash.Sub(event.Book).Mul(sign)
				fee := event.Fee.Mul(sign)
				out.RefundCash = out.RefundCash.Add(event.Cash.Mul(sign))
				out.FXLoss = out.FXLoss.Add(fx)
				out.Fees = out.Fees.Add(fee)
				out.Expense = out.Expense.Add(fx).Add(fee)
				appendEntry("refund:"+event.ID+":expense", event.ID, "operating_expense", event.At, financeMoney(fx.Add(fee), "actual_refund_fx_loss_and_fee_signed"), parent)
			}
		}
	}
	return out, nil
}

func (s *Store) applyFinancialCutover(ctx context.Context, tx *sql.Tx, p Payload, r *Result) error {
	// A short bounded lock drains capture and finance writers before reconciling
	// one database snapshot. No business balance, subscription or event is edited.
	if _, err := tx.ExecContext(ctx, `SET LOCAL lock_timeout='2s'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `LOCK TABLE users,operating_ledger_wallets,operating_ledger_lots,operating_ledger_payment_receipts,operating_ledger_subscription_grants,operating_ledger_subscription_settlements,operating_ledger_subscription_refunds,operating_ledger_runtime IN SHARE MODE`); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM operating_ledger_financial_cutover)`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return conflict("LEDGER_FINANCIAL_CUTOVER_ALREADY_INITIALIZED")
	}
	var available, frozen string
	var blocked int64
	var now time.Time
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(balance),0)::text,COALESCE(SUM(frozen_balance),0)::text,clock_timestamp() FROM users`).Scan(&available, &frozen, &now)
	if err != nil {
		return err
	}
	if !parseDecimal(available).Equal(parseDecimal(p.OpeningAvailableCredit)) || !parseDecimal(frozen).Equal(parseDecimal(p.OpeningFrozenCredit)) {
		return conflict("LEDGER_FINANCIAL_OPENING_MISMATCH")
	}
	err = tx.QueryRowContext(ctx, `SELECT
 (SELECT COUNT(*) FROM users u LEFT JOIN operating_ledger_wallets w ON w.user_id=u.id WHERE w.user_id IS NULL OR w.processed_seq<>w.event_seq)
 +(SELECT COUNT(*) FROM operating_ledger_lots l LEFT JOIN operating_ledger_resolved_income i ON i.lot_id=l.lot_id WHERE l.available+l.frozen>0 AND (i.kind IS NULL OR i.kind='unknown'))
 +(SELECT COUNT(*) FROM operating_ledger_projection_failures)
 +(SELECT COUNT(*) FROM users u WHERE u.balance<>(SELECT COALESCE(SUM(l.available),0) FROM operating_ledger_lots l WHERE l.user_id=u.id) OR COALESCE(u.frozen_balance,0)<>(SELECT COALESCE(SUM(l.frozen),0) FROM operating_ledger_lots l WHERE l.user_id=u.id))
 +(SELECT COUNT(*) FROM operating_ledger_payment_receipts r LEFT JOIN operating_ledger_subscription_grants g ON g.order_id=r.order_id LEFT JOIN operating_ledger_subscription_settlements s ON s.order_id=r.order_id WHERE r.order_type='subscription' AND (g.term_status IS DISTINCT FROM 'recorded' OR s.id IS NULL))
 +(SELECT COUNT(*) FROM operating_ledger_runtime WHERE status<>'active')`).Scan(&blocked)
	if err != nil {
		return err
	}
	if blocked > 0 {
		return business("opening_deferred_cny", "pending capture, unknown opening sources, subscription settlements or inactive processor block financial cutover")
	}
	rows, err := tx.QueryContext(ctx, `SELECT s.id::text,g.grant_starts_at,g.grant_expires_at,s.gross_cny::text FROM operating_ledger_subscription_settlements s JOIN operating_ledger_subscription_grants g USING(order_id) ORDER BY s.id LIMIT 5001`)
	if err != nil {
		return err
	}
	type source struct {
		id         string
		start, end time.Time
		gross      string
	}
	sources := []source{}
	for rows.Next() {
		var x source
		if err = rows.Scan(&x.id, &x.start, &x.end, &x.gross); err != nil {
			_ = rows.Close()
			return err
		}
		sources = append(sources, x)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	if len(sources) > 5000 {
		return business("opening_deferred_cny", "too many opening subscriptions; reviewed migration required")
	}
	deferred := decimal.Zero
	for _, x := range sources {
		events, e := loadSubscriptionRefunds(ctx, tx, x.id)
		if e != nil {
			return e
		}
		_, d := subscriptionRecognitionAt(x.start, x.end, parseDecimal(x.gross), events, now)
		deferred = deferred.Add(d)
	}
	// The attested statement is in CNY cents. Freeze the exact ten-place
	// computed opening at the transaction clock; do not require an impossible
	// nanosecond-identical operator preview of a continuously accruing balance.
	if !deferred.RoundBank(2).Equal(parseDecimal(p.OpeningDeferredCNY)) {
		return conflict("LEDGER_FINANCIAL_OPENING_MISMATCH")
	}
	reconciliation, _ := json.Marshal(map[string]string{"available_credit": available, "frozen_credit": frozen, "subscription_deferred_cny": deferred.StringFixed(10), "captured_subscription_count": fmt.Sprint(len(sources)), "evidence_status": "operator_attested_opening_not_audit_certification", "history": "excluded_before_effective_at"})
	_, err = tx.ExecContext(ctx, `INSERT INTO operating_ledger_financial_cutover(id,policy_version,effective_at,opening_available_credit,opening_frozen_credit,opening_deferred_cny,evidence_ref,reconciliation,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, r.ID, SubscriptionFinancePolicy, now, p.OpeningAvailableCredit, p.OpeningFrozenCredit, deferred.StringFixed(10), p.ExternalRef, string(reconciliation), p.Reason)
	return err
}

type SubscriptionCash struct {
	GrossIn   Money  `json:"gross_in"`
	RefundOut Money  `json:"refund_out"`
	Fees      Money  `json:"fees"`
	FXLoss    Money  `json:"fx_loss"`
	Complete  bool   `json:"complete"`
	Reason    string `json:"reason"`
}

func appendSubscriptionFinancial(ctx context.Context, tx *sql.Tx, p Period, r *FinancialReport, entries *[]FinancialEntry, revenue, cost, expense decimal.Decimal, n, rn, cn, pn, en int64) error {
	input, err := subscriptionFinancialInputs(ctx, tx, p)
	if err != nil {
		return err
	}
	r.PolicyVersion = "shadow_fifo_v1_request_net_v1+" + SubscriptionFinancePolicy
	metric := financialMetric(input.Revenue, input.Known, input.Count, "captured_subscription_receipts", "actual_immutable_grant_elapsed_time_deferred_refund_first")
	r.SubscriptionRevenue = &metric
	cashReason := "captured_subscription_settlements_only_not_total_cash"
	r.SubscriptionCash = &SubscriptionCash{GrossIn: financeMoney(input.GrossCash, cashReason), RefundOut: financeMoney(input.RefundCash, cashReason), Fees: financeMoney(input.Fees, cashReason), FXLoss: financeMoney(input.FXLoss, cashReason), Reason: cashReason}
	if input.Count > input.Known {
		r.BlockedReasons = append(r.BlockedReasons, "subscription_grant_or_cny_settlement_missing")
	}
	// Add one time-based income source per paid grant; request supplier cost is
	// still counted exactly once. This mixed-source coverage is explicitly named,
	// not displayed as a percentage of all sales or all site business.
	if input.Count > 0 {
		*entries = append(*entries, input.Entries...)
		revenue = revenue.Add(input.Revenue)
		expense = expense.Add(input.Expense)
		r.RecognizedRevenue = financialMetric(revenue, rn+input.Known, n+input.Count, "captured_requests_and_subscription_receipts", "wallet_request_income_plus_subscription_elapsed_income")
		if n == 0 {
			r.ActualCost.KnownSubtotal = financeMoney(cost, "no_captured_request_cost_inputs_not_site_completeness")
		}
		if rn+input.Known > 0 && (cn > 0 || n == 0) {
			r.GrossProfit.KnownSubtotal = financeMoney(revenue.Sub(cost), "net_known_income_and_request_cost_inputs")
			r.OperatingProfit.KnownSubtotal = financeMoney(revenue.Sub(cost).Sub(expense), "net_known_income_cost_recorded_expense_fx_and_fees")
		}
		r.GrossProfit.Coverage = financialMetric(decimal.Zero, pn+input.Known, n+input.Count, "captured_requests_and_subscription_receipts", "mixed_sources_not_money_coverage").Coverage
		r.GrossProfit.CapturedScopeComplete = (pn == n && input.Known == input.Count)
		r.OperatingProfit.Coverage = r.GrossProfit.Coverage
		r.OperatingProfit.CapturedScopeComplete = r.GrossProfit.CapturedScopeComplete
		r.OperatingExpense.KnownSubtotal = financeMoney(expense, "recorded_expenses_plus_subscription_settlement_fees_and_fx")
		r.OperatingExpense.Basis = "incurred_registered_expenses_plus_subscription_fees_and_refund_fx"
		// Expense coverage counts the signed breakdown rows, including explicit zero.
		var count int64
		for _, e := range *entries {
			if e.Metric == "operating_expense" && e.Amount != nil {
				count++
			}
		}
		r.OperatingExpense.Coverage = financialMetric(expense, count, count, "recorded_expense_and_settlement_entries", r.OperatingExpense.Basis).Coverage
	}
	var effective time.Time
	err = tx.QueryRowContext(ctx, `SELECT effective_at FROM operating_ledger_financial_cutover WHERE singleton`).Scan(&effective)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	r.BlockedReasons = []string{"historical_and_uncaptured_activity_not_reconciled", "wallet_refund_and_benefit_policies_not_reconciled", "recorded_expenses_not_complete_accounts"}
	if input.Count > input.Known {
		r.BlockedReasons = append(r.BlockedReasons, "subscription_grant_or_cny_settlement_missing")
	}
	if err == sql.ErrNoRows {
		r.BlockedReasons = append(r.BlockedReasons, "financial_cutover_not_initialized")
	} else {
		r.Cutover = FinancialCutover{Status: "active", EffectiveAt: &effective, OpeningReconciled: true}
		if p.From.Before(effective) {
			r.BlockedReasons = append(r.BlockedReasons, "report_includes_pre_cutover_history")
		}
	}
	// Opening reconciliation creates a defensible boundary, never a false claim
	// that every cost, expense or historical transaction has been captured.
	for _, metric := range []*FinancialMetric{&r.RecognizedRevenue, &r.ActualCost, &r.GrossProfit, &r.OperatingExpense, &r.OperatingProfit, r.SubscriptionRevenue} {
		metric.Money.Reason = "business_coverage_incomplete_not_complete_accounts"
	}
	return nil
}
