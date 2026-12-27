package operatingledger

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

type RecordedTotals struct {
	Amount   string `json:"known_total"`
	Currency string `json:"currency"`
	Status   string `json:"status"`
	Complete bool   `json:"complete"`
	Reason   string `json:"reason"`
}
type MonthlyReport struct {
	SnapshotStatus              string                       `json:"snapshot_status,omitempty"`
	RefreshStatus               string                       `json:"refresh_status,omitempty"`
	Financial                   *FinancialReport             `json:"financial,omitempty"`
	FinancialEntries            []FinancialEntry             `json:"financial_entries,omitempty"`
	RequestCosts                *RequestCostCoverage         `json:"request_costs"`
	EstimatedUpstreamCost       *EstimatedCostReport         `json:"estimated_upstream_cost"`
	RequestContexts             *RequestContextCoverage      `json:"request_contexts"`
	Runtime                     *RuntimeStatus               `json:"runtime"`
	ProviderReceiptObservations []ProviderReceiptObservation `json:"provider_receipt_observations"`
	EvidencedConsumption        *EvidenceConsumption         `json:"evidenced_consumption"`
	DatabaseSnapshot            string                       `json:"database_snapshot"`
	Period                      Period                       `json:"period"`
	AsOf                        time.Time                    `json:"as_of"`
	ReportVersion               string                       `json:"report_version"`
	LedgerStatus                string                       `json:"ledger_status"`
	PendingCount                string                       `json:"pending_count"`
	CashIn                      RecordedTotals               `json:"cash_in"`
	CashOut                     RecordedTotals               `json:"cash_out"`
	Expenses                    RecordedTotals               `json:"operating_expense"`
	RecognizedRevenue           Money                        `json:"recognized_revenue"`
	ActualCost                  Money                        `json:"actual_cost"`
	KnownMargin                 Money                        `json:"known_margin"`
	Coverage                    map[string]Coverage          `json:"coverage"`
	Wallets                     []json.RawMessage            `json:"wallet_watermarks"`
	Warnings                    []string                     `json:"warnings"`
}

// Report uses one repeatable-read snapshot for all totals and per-wallet
// progress. Known recorded cash is not a claim that all historical cash exists.
func (s *Store) Report(ctx context.Context, p Period) (*MonthlyReport, error) {
	validated, e := ParsePeriod(p.From.Format(time.RFC3339Nano), p.To.Format(time.RFC3339Nano), p.Timezone)
	if e != nil {
		return nil, e
	}
	p = validated
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, e
	}
	defer func() { _ = tx.Rollback() }()
	r := &MonthlyReport{Period: p, LedgerStatus: "shadow_unreconciled", Wallets: []json.RawMessage{}, Warnings: []string{"recorded_subtotals_are_not_complete_accounts", "production_cutover_not_initialized", "shadow_fifo_is_not_adopted_accounting_policy", "evidenced_subset_is_not_complete_accounts", "supplier_documents_are_operator_attested", "non_wallet_income_and_cost_not_reconciled"}}
	e = tx.QueryRowContext(ctx, `SELECT statement_timestamp(),pg_current_snapshot()::text,(SELECT COUNT(*)::text FROM operating_ledger_events e JOIN operating_ledger_wallets w USING(user_id) WHERE e.event_seq>w.processed_seq)`).Scan(&r.AsOf, &r.DatabaseSnapshot, &r.PendingCount)
	if e != nil {
		return nil, e
	}
	totals := []*RecordedTotals{&r.CashIn, &r.CashOut, &r.Expenses}
	queries := []string{`SELECT COALESCE(SUM(amount),0)::text FROM operating_ledger_cash WHERE direction='in' AND effective_at >= $1 AND effective_at < $2`, `SELECT COALESCE(SUM(amount),0)::text FROM operating_ledger_cash WHERE direction='out' AND effective_at >= $1 AND effective_at < $2`, `SELECT COALESCE(SUM(CASE WHEN reversal_of IS NULL THEN amount ELSE -amount END),0)::text FROM operating_ledger_expenses WHERE incurred_at >= $1 AND incurred_at < $2`}
	for i, q := range queries {
		var v string
		if e = tx.QueryRowContext(ctx, q, p.From, p.To).Scan(&v); e != nil {
			return nil, e
		}
		*totals[i] = RecordedTotals{Amount: parseDecimal(v).StringFixed(10), Currency: "CNY", Status: "known", Complete: false, Reason: "recorded_entries_only"}
	}
	unknown := Money{Status: "unknown", Reason: "evidence_and_policy_incomplete"}
	r.RecognizedRevenue = unknown
	r.ActualCost = unknown
	r.KnownMargin = unknown
	r.Coverage = map[string]Coverage{}
	for _, key := range []string{"balance", "cost", "receipts", "paired_margin"} {
		r.Coverage[key] = Coverage{Status: "unknown", Reason: "not_reconciled_or_complete", Unit: "site_balance"}
	}
	rows, e := tx.QueryContext(ctx, `SELECT jsonb_build_object('wallet_id',user_id::text,'event_seq',event_seq::text,'processed_seq',processed_seq::text,'opening_status',opening_status,'opening_available',opening_available::text,'opening_frozen',opening_frozen::text,'cutover_at',cutover_at) FROM operating_ledger_wallets ORDER BY user_id LIMIT 1001`)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			_ = rows.Close()
			return nil, e
		}
		r.Wallets = append(r.Wallets, json.RawMessage(raw))
	}
	e = rows.Err()
	_ = rows.Close()
	if e != nil {
		return nil, e
	}
	if len(r.Wallets) > 1000 {
		return nil, invalid("wallets", "report wallet limit exceeded; narrow reporting scope required")
	}
	r.Runtime, e = runtimeStatus(ctx, tx)
	if e != nil {
		return nil, e
	}
	if r.Runtime.ActivationID != nil {
		r.Warnings = append(r.Warnings, "activation_snapshot_is_not_income_reconciliation")
	}
	r.ProviderReceiptObservations, e = paymentReceiptObservations(ctx, tx, p)
	if e != nil {
		return nil, e
	}
	r.RequestCosts, e = requestCostCoverage(ctx, tx, p)
	if e != nil {
		return nil, e
	}
	r.EstimatedUpstreamCost, e = estimatedCosts(ctx, tx, p)
	if e != nil {
		return nil, e
	}
	r.RequestContexts, e = requestContextCoverage(ctx, tx, p)
	if e != nil {
		return nil, e
	}
	r.EvidencedConsumption, e = evidenceConsumption(ctx, tx, p)
	if e != nil {
		return nil, e
	}
	r.Financial, r.FinancialEntries, e = financialReport(ctx, tx, p)
	if errors.Is(e, errFinancialDetailLimit) {
		r.Financial, r.FinancialEntries = unavailableFinancialReport(), nil
		// A detail limit is a calculation failure, not proof that cutover is
		// absent. Preserve the actual financial boundary even in this fallback.
		var effective time.Time
		e = tx.QueryRowContext(ctx, `SELECT effective_at FROM operating_ledger_financial_cutover WHERE singleton`).Scan(&effective)
		if errors.Is(e, sql.ErrNoRows) {
			e = nil
		} else if e == nil {
			r.Financial.Cutover = FinancialCutover{Status: "active", EffectiveAt: &effective, OpeningReconciled: true}
			r.Financial.BlockedReasons = []string{"financial_detail_limit_exceeded_narrow_period", "business_coverage_incomplete_not_complete_accounts"}
		}
	}
	if e != nil {
		return nil, e
	}
	if r.Financial.Cutover.Status == "not_initialized" {
		r.LedgerStatus = "not_initialized"
	} else {
		warnings := r.Warnings[:0]
		for _, warning := range r.Warnings {
			if warning != "production_cutover_not_initialized" {
				warnings = append(warnings, warning)
			}
		}
		r.Warnings = warnings
	}
	r.ReportVersion = uuid.NewString()
	raw, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_report_versions(id,report) VALUES($1,$2)`, r.ReportVersion, string(raw)); e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return r, nil
}

type Page struct {
	Items      []json.RawMessage `json:"items"`
	NextCursor *string           `json:"next_cursor"`
	AsOf       time.Time         `json:"as_of"`
	Snapshot   string            `json:"snapshot"`
}
type pageCursor struct {
	Token  string `json:"t"`
	Offset int    `json:"o"`
}

// List materializes bounded read snapshots. A cursor never sees rows committed
// later, even if an older global sequence id committed out of order.
func (s *Store) List(ctx context.Context, actor, kind, targetType, targetID, cursor string) (*Page, error) {
	filters := targetType + "\x1f" + targetID
	var raw []byte
	var asOf time.Time
	var c pageCursor
	if cursor != "" {
		b, e := base64.RawURLEncoding.DecodeString(cursor)
		if e != nil || json.Unmarshal(b, &c) != nil || c.Offset < 0 || c.Offset%50 != 0 {
			return nil, invalid("cursor", "invalid cursor")
		}
		if _, e = uuid.Parse(c.Token); e != nil {
			return nil, invalid("cursor", "invalid token")
		}
		e = s.db.QueryRowContext(ctx, `SELECT rows,as_of FROM operating_ledger_read_snapshots WHERE token=$1 AND actor=$2 AND kind=$3 AND filters=$4 AND expires_at>clock_timestamp()`, c.Token, actor, kind, filters).Scan(&raw, &asOf)
		if errors.Is(e, sql.ErrNoRows) {
			return nil, conflict("LEDGER_CURSOR_EXPIRED")
		}
		if e != nil {
			return nil, e
		}
	} else {
		query, ok := listQueries[kind]
		if !ok {
			return nil, invalid("kind", "unsupported list")
		}
		// Materialize rows and their observation time in the same SELECT.
		e := s.db.QueryRowContext(ctx, `SELECT COALESCE(jsonb_agg(raw),'[]'::jsonb),statement_timestamp() FROM (`+query+`) AS snapshot(raw)`, targetType, targetID).Scan(&raw, &asOf)
		if e != nil {
			return nil, e
		}
		var bounded []json.RawMessage
		if e = json.Unmarshal(raw, &bounded); e != nil {
			return nil, e
		}
		if len(bounded) > 10000 {
			return nil, invalid("filters", "more than 10000 rows; narrow filters")
		}
		c.Token = uuid.NewString()
		_, e = s.db.ExecContext(ctx, `INSERT INTO operating_ledger_read_snapshots(token,actor,kind,filters,rows,as_of) VALUES($1,$2,$3,$4,$5,$6)`, c.Token, actor, kind, filters, string(raw), asOf)
		if e != nil {
			return nil, e
		}
	}
	var items []json.RawMessage
	if e := json.Unmarshal(raw, &items); e != nil {
		return nil, e
	}
	if c.Offset > len(items) {
		return nil, invalid("cursor", "invalid offset")
	}
	end := c.Offset + 50
	if end > len(items) {
		end = len(items)
	}
	r := &Page{Items: items[c.Offset:end], AsOf: asOf, Snapshot: c.Token}
	if end < len(items) {
		b, _ := json.Marshal(pageCursor{c.Token, end})
		next := base64.RawURLEncoding.EncodeToString(b)
		r.NextCursor = &next
	}
	return r, nil
}

// All financial NUMERIC and identifiers are explicitly serialized as strings.
// Queries never expose redeem code text, authentication or payment credentials.
var listQueries = map[string]string{
	"subscription-settlements": `SELECT jsonb_build_object('id',s.id::text,'order_id',s.order_id::text,'original_amount',s.original_amount::text,'original_currency',s.original_currency,'gross_cny',s.gross_cny::text,'fee_cny',s.fee_cny::text,'net_cash_cny',(s.gross_cny-s.fee_cny)::text,'settled_at',s.settled_at,'evidence_ref',s.evidence_ref,'version',v.version::text,'evidence_trust','operator_attested_actual_settlement') FROM operating_ledger_subscription_settlements s JOIN operating_ledger_versions v ON v.target_type='subscription-settlement' AND v.target_id=s.id::text WHERE ($1='' OR $1='order') AND ($2='' OR s.order_id::text=$2) ORDER BY s.created_at,s.id LIMIT 10001`,
	"subscription-refunds":     `SELECT jsonb_build_object('id',x.id::text,'settlement_id',x.settlement_id::text,'original_amount',x.original_amount::text,'original_currency',s.original_currency,'cash_cny',x.cash_cny::text,'fee_cny',x.fee_cny::text,'book_cny',x.book_cny::text,'fx_loss_cny',x.fx_loss_cny::text,'effective_at',x.effective_at,'reversal_of',x.reversal_of::text,'version',v.version::text,'evidence_ref',x.evidence_ref,'meaning','positive_magnitudes_reversal_of_defines_sign') FROM operating_ledger_subscription_refunds x JOIN operating_ledger_subscription_settlements s ON s.id=x.settlement_id JOIN operating_ledger_versions v ON v.target_type='subscription-refund' AND v.target_id=x.id::text WHERE ($1='' OR $1='settlement') AND ($2='' OR x.settlement_id::text=$2) ORDER BY x.effective_at,x.created_at,x.id LIMIT 10001`,
	"financial-cutover":        `SELECT jsonb_build_object('id',id::text,'policy_version',policy_version,'effective_at',effective_at,'opening_available_credit',opening_available_credit::text,'opening_frozen_credit',opening_frozen_credit::text,'opening_deferred_cny',opening_deferred_cny::text,'evidence_ref',evidence_ref,'reconciliation',reconciliation,'meaning','operator_attested_opening_history_excluded') FROM operating_ledger_financial_cutover WHERE ($1='' OR $1='cutover') AND ($2='' OR id::text=$2) LIMIT 10001`,
	"request-cost-evidence":    `SELECT jsonb_build_object('id',id::text,'billing_fact_id',billing_fact_id::text,'revision',revision::text,'procurement_id',procurement_id::text,'amount',amount::text,'currency',currency,'evidence_ref',evidence_ref,'reason',reason,'created_at',created_at) FROM operating_ledger_request_cost_evidence WHERE ($1='' OR $1='billing-fact') AND ($2='' OR billing_fact_id::text=$2) ORDER BY billing_fact_id,revision LIMIT 10001`,
	"request-cost-journal":     `SELECT jsonb_build_object('id',j.id::text,'evidence_id',j.evidence_id::text,'billing_fact_id',c.billing_fact_id::text,'reversal_of',j.reversal_of::text,'amount',j.amount::text,'currency',j.currency,'created_at',j.created_at) FROM operating_ledger_request_cost_journal j JOIN operating_ledger_request_cost_evidence c ON c.id=j.evidence_id WHERE ($1='' OR $1='billing-fact') AND ($2='' OR c.billing_fact_id::text=$2) ORDER BY j.id LIMIT 10001`,
	"request-facts":            `SELECT jsonb_build_object('billing_fact_id',f.id::text,'cost_version',v.version::text,'supplier_cost',rc.cost::text,'supplier_cost_origin',rc.cost_origin,'request_cost_evidence_id',rc.request_cost_evidence_id::text,'wallet_id',f.user_id::text,'api_key_id',f.api_key_id::text,'request_id',f.request_id,'phase',f.phase,'event_id',f.event_id::text,'balance_credit',f.balance_charge::text,'benefit_credit',f.benefit_charge::text,'subscription_credit',f.subscription_charge::text,'occurred_at',COALESCE(e.occurred_at,f.observed_at),'account_id',c.account_id::text,'model',c.model,'original_balance_credit',c.original_balance_credit::text,'original_subscription_credit',c.original_subscription_credit::text,'settled_balance_credit',c.settled_balance_credit::text,'settled_subscription_credit',c.settled_subscription_credit::text,'context_status',CASE WHEN c.billing_fact_id IS NULL THEN 'unknown' ELSE 'captured' END,'subscription_id',c.subscription_id::text,'subscription_snapshot',c.subscription_snapshot,'reward_receipt_id',c.reward_receipt_id::text,'reward_snapshot',c.reward_snapshot,'recognized_revenue',NULL,'actual_cost',rc.cost::text,'cost_status',CASE WHEN rc.cost IS NULL THEN 'unknown' ELSE 'known' END,'reason',CASE WHEN rc.cost IS NULL THEN 'source_snapshot_is_not_income_or_supplier_cost' ELSE 'operator_attested_supplier_cost_revenue_not_reconciled' END) FROM operating_ledger_billing_facts f LEFT JOIN operating_ledger_events e ON e.event_id=f.event_id LEFT JOIN operating_ledger_request_contexts c ON c.billing_fact_id=f.id LEFT JOIN operating_ledger_request_costs rc ON rc.billing_fact_id=f.id LEFT JOIN operating_ledger_versions v ON v.target_type='billing-fact' AND v.target_id=f.id::text WHERE ($1='' OR $1='wallet') AND ($2='' OR f.user_id::text=$2) ORDER BY f.id LIMIT 10001`,
	"payment-receipts":         `SELECT jsonb_build_object('order_id',r.order_id::text,'wallet_id',r.user_id::text,'order_type',r.order_type,'paid_amount',r.paid_amount::text,'currency',r.currency,'credited_amount',r.credited_amount::text,'paid_credit',(r.credited_amount-r.bonus_credit)::text,'bonus_credit',r.bonus_credit::text,'paid_at',r.paid_at,'observed_at',r.observed_at,'evidence_trust',r.evidence_trust,'current_status',o.status,'subscription_grant',CASE WHEN r.order_type='subscription' THEN jsonb_build_object('term_status',COALESCE(g.term_status,'unknown_not_captured'),'subscription_id',g.subscription_id::text,'grant_starts_at',g.grant_starts_at,'grant_expires_at',g.grant_expires_at,'receipt_snapshot',g.receipt_snapshot,'recognized_revenue',NULL,'reason','entitlement_source_not_revenue_policy_or_fx_settlement') END,'recognized_revenue',NULL,'cash_refund',NULL,'reason','native_receipt_observation_not_income_or_settlement') FROM operating_ledger_payment_receipts r LEFT JOIN payment_orders o ON o.id=r.order_id LEFT JOIN operating_ledger_subscription_grants g ON g.order_id=r.order_id WHERE ($1='' OR $1='order') AND ($2='' OR r.order_id::text=$2) ORDER BY r.order_id LIMIT 10001`,
	"payment-states":           `SELECT jsonb_build_object('id',id::text,'order_id',order_id::text,'wallet_id',user_id::text,'previous_status',previous_status,'status',status,'observed_at',observed_at) FROM operating_ledger_payment_states WHERE ($1='' OR $1='order') AND ($2='' OR order_id::text=$2) ORDER BY id LIMIT 10001`,
	"sale-amendments":          `SELECT jsonb_build_object('id',id::text,'sale_id',sale_id::text,'revision',revision::text,'final_total',final_total::text,'previous_total',previous_total::text,'currency',currency,'evidence_ref',evidence_ref,'reason',reason,'created_at',created_at) FROM operating_ledger_sale_amendments WHERE ($1='' OR $1='sale') AND ($2='' OR sale_id::text=$2) ORDER BY sale_id,revision LIMIT 10001`,
	"consideration-journal":    `SELECT jsonb_build_object('id',id::text,'amendment_id',amendment_id::text,'sale_id',sale_id::text,'code_id',code_id::text,'direction',direction,'amount',amount::text,'currency',currency) FROM operating_ledger_consideration_journal WHERE ($1='' OR $1='sale') AND ($2='' OR sale_id::text=$2) ORDER BY id LIMIT 10001`,
	"evidence-journal":         `SELECT jsonb_build_object('id',id::text,'domain',domain,'evidence_id',evidence_id::text,'reversal_of',reversal_of::text,'amount',amount::text,'currency',currency,'created_at',created_at) FROM operating_ledger_evidence_journal WHERE ($1='' OR domain=$1) AND ($2='' OR evidence_id::text=$2) ORDER BY id LIMIT 10001`,
	"consumption":              `SELECT jsonb_build_object('allocation_id',a.id::text,'allocation_version',v.version::text,'event_id',a.event_id::text,'wallet_id',a.user_id::text,'lot_id',a.lot_id::text,'billing_fact_id',a.billing_fact_id::text,'credit',a.credit::text,'occurred_at',a.occurred_at,'revenue',a.revenue::text,'cost',a.cost::text,'paired_contribution',CASE WHEN a.revenue IS NOT NULL AND a.cost IS NOT NULL THEN (a.revenue-a.cost)::text END,'currency','CNY','income_evidence_id',a.income_evidence_id::text,'cost_evidence_id',a.cost_evidence_id::text,'income_origin',(SELECT origin FROM operating_ledger_resolved_income WHERE lot_id=a.lot_id),'policy','shadow_fifo_v1') FROM operating_ledger_consumption_evidence a JOIN operating_ledger_versions v ON v.target_type='allocation' AND v.target_id=a.id::text WHERE ($1='' OR $1='wallet') AND ($2='' OR a.user_id::text=$2) ORDER BY a.event_id,a.id LIMIT 10001`,
	"procurements":             `SELECT jsonb_build_object('id',p.id::text,'supplier',p.supplier,'original_amount',fx.original_amount::text,'original_currency',fx.original_currency,'exchange_rate',fx.exchange_rate::text,'exchange_ref',fx.exchange_ref,'exchange_evidence_trust',CASE WHEN fx.original_amount IS NULL THEN 'no_original_currency_evidence' ELSE 'operator_attested_settlement' END,'amount',p.amount::text,'refunded_cash',p.refunded_total::text,'net_paid',(p.amount-p.refunded_total)::text,'currency',p.currency,'paid_at',p.paid_at,'evidence_ref',p.evidence_ref,'version',v.version::text,'allocated_cost',COALESCE((SELECT SUM(amount) FROM operating_ledger_cost_commitments WHERE procurement_id=p.id),0)::text,'unallocated_prepaid',(p.amount-p.refunded_total-COALESCE((SELECT SUM(amount) FROM operating_ledger_cost_commitments WHERE procurement_id=p.id),0))::text) FROM operating_ledger_procurement_balance p LEFT JOIN operating_ledger_procurement_exchange fx ON fx.procurement_id=p.id JOIN operating_ledger_versions v ON v.target_type='procurement' AND v.target_id=p.id::text WHERE ($1='' OR $1='procurement') AND ($2='' OR p.id::text=$2) ORDER BY p.created_at,p.id LIMIT 10001`,
	"income-evidence":          `SELECT jsonb_build_object('id',id::text,'lot_id',lot_id::text,'revision',revision::text,'kind',kind,'amount',amount::text,'basis_credit',basis_credit::text,'currency',currency,'sale_id',sale_id::text,'evidence_ref',evidence_ref,'reason',reason,'created_at',created_at) FROM operating_ledger_income_evidence WHERE ($1='' OR $1='lot') AND ($2='' OR lot_id::text=$2) ORDER BY lot_id,revision LIMIT 10001`,
	"cost-evidence":            `SELECT jsonb_build_object('id',id::text,'allocation_id',allocation_id::text,'revision',revision::text,'procurement_id',procurement_id::text,'amount',amount::text,'currency',currency,'evidence_ref',evidence_ref,'reason',reason,'created_at',created_at) FROM operating_ledger_cost_evidence WHERE ($1='' OR $1='allocation') AND ($2='' OR allocation_id::text=$2) ORDER BY allocation_id,revision LIMIT 10001`,
	"allocations":              `SELECT jsonb_build_object('event_id',e.event_id::text,'wallet_id',e.user_id::text,'wallet_delta',(e.available_after+e.frozen_after-e.available_before-e.frozen_before)::text,'source',e.source,'policy','shadow_fifo_v1','recognized_revenue',NULL,'actual_cost',NULL,'known_margin',NULL,'coverage_status','unknown','allocations',(SELECT COALESCE(jsonb_agg(jsonb_build_object('id',a.id::text,'lot_id',a.lot_id::text,'kind',a.kind,'credit',a.credit::text,'billing_fact_id',a.billing_fact_id::text) ORDER BY a.id),'[]'::jsonb) FROM operating_ledger_allocations a WHERE a.event_id=e.event_id),'billing_facts',(SELECT COALESCE(jsonb_agg(jsonb_build_object('id',f.id::text,'original_request_id',f.request_id,'api_key_id',f.api_key_id::text,'phase',f.phase,'wallet_charge',f.balance_charge::text,'benefit_charge',f.benefit_charge::text,'subscription_charge',f.subscription_charge::text) ORDER BY f.item_order,f.id),'[]'::jsonb) FROM operating_ledger_billing_facts f WHERE f.event_id=e.event_id)) FROM operating_ledger_events e WHERE ($1='' OR $1='event') AND ($2='' OR e.event_id::text=$2) ORDER BY e.user_id,e.event_seq LIMIT 10001`,
	"codes":                    `SELECT jsonb_build_object('code_id',r.id::text,'type',r.type,'credit',r.value::text,'status',r.status,'version',v.version::text,'sale_id',s.sale_id::text) FROM redeem_codes r JOIN operating_ledger_versions v ON v.target_type='code' AND v.target_id=r.id::text LEFT JOIN operating_ledger_sale_items s ON s.code_id=r.id WHERE ($1='' OR $1='code') AND ($2='' OR r.id::text=$2) ORDER BY r.id LIMIT 10001`,

	"audit":          `SELECT jsonb_build_object('id',id::text,'actor',actor,'operation',operation,'target_id',target_id,'reason',reason,'detail',detail,'created_at',created_at) FROM operating_ledger_audit WHERE ($1='' OR operation=$1) AND ($2='' OR target_id=$2) ORDER BY id DESC LIMIT 10001`,
	"redeem-batches": `SELECT jsonb_build_object('id',b.id::text,'credit',b.credit::text,'quantity',b.quantity,'expected_total',b.expected_total::text,'currency',b.currency,'created_at',b.created_at,'items',(SELECT jsonb_agg(jsonb_build_object('code_id',c.code_id::text,'expected_price',c.expected_price::text,'version',v.version::text) ORDER BY c.item_order) FROM operating_ledger_code_items c JOIN operating_ledger_versions v ON v.target_type='code' AND v.target_id=c.code_id::text WHERE c.batch_id=b.id)) FROM operating_ledger_batches b WHERE ($1='' OR $1='batch') AND ($2='' OR b.id::text=$2) ORDER BY b.created_at,b.id LIMIT 10001`,
	"sales":          `SELECT jsonb_build_object('id',s.id::text,'currency',s.currency,'final_total',s.final_total::text,'status',CASE WHEN s.final_total IS NULL THEN 'unrecorded' WHEN s.received_total-s.refunded_total>=s.final_total THEN 'settled' ELSE 'partial' END,'refunded_cash',s.refunded_total::text,'net_received',(s.received_total-s.refunded_total)::text,'overpayment',CASE WHEN s.final_total IS NOT NULL THEN GREATEST(s.received_total-s.refunded_total-s.final_total,0)::text END,'version',v.version::text,'received_total',s.received_total::text,'amendment_id',s.amendment_id::text,'items',(SELECT jsonb_agg(jsonb_build_object('code_id',code_id::text,'final_amount',final_amount::text,'basis_credit',basis_credit::text) ORDER BY code_id) FROM operating_ledger_effective_sale_items WHERE sale_id=s.id)) FROM operating_ledger_effective_sales s JOIN operating_ledger_versions v ON v.target_type='sale' AND v.target_id=s.id::text WHERE ($1='' OR $1='sale') AND ($2='' OR s.id::text=$2) ORDER BY s.created_at,s.id LIMIT 10001`,
	"expenses":       `SELECT jsonb_build_object('id',e.id::text,'amount',amount::text,'currency',currency,'incurred_at',incurred_at,'category',category,'reason',reason,'reversal_of',reversal_of::text,'version',v.version::text) FROM operating_ledger_expenses e LEFT JOIN operating_ledger_versions v ON v.target_type='expense' AND v.target_id=e.id::text WHERE ($1='' OR $1='expense') AND ($2='' OR e.id::text=$2) ORDER BY e.created_at,e.id LIMIT 10001`,
	"lots":           `SELECT jsonb_build_object('version',v.version::text,'lot_id',l.lot_id::text,'wallet_id',l.user_id::text,'source_event_id',l.source_event_id::text,'event_seq',l.event_seq::text,'source_kind',l.source_kind,'source',e.source,'code_id',l.code_id::text,'available',l.available::text,'frozen',l.frozen::text,'consumed',l.consumed::text,'income_status',CASE WHEN i.kind IN ('sale','gift','payment') THEN 'known' ELSE 'unknown' END,'income_origin',i.origin,'unknown_reason',CASE WHEN i.kind IS NULL OR i.kind='unknown' THEN 'source_evidence_or_policy_incomplete' END,'allocation_policy_version','shadow_fifo_v1') FROM operating_ledger_lots l JOIN operating_ledger_versions v ON v.target_type='lot' AND v.target_id=l.lot_id::text LEFT JOIN operating_ledger_events e ON e.event_id=l.source_event_id LEFT JOIN operating_ledger_resolved_income i ON i.lot_id=l.lot_id WHERE ($1='' OR $1='wallet') AND ($2='' OR l.user_id::text=$2) ORDER BY l.user_id,l.event_seq,l.lot_id LIMIT 10001`,
	"pending":        `SELECT jsonb_build_object('wallet_id',w.user_id::text,'event_seq',event_seq::text,'processed_seq',processed_seq::text,'missing',CASE WHEN processed_seq<event_seq THEN 'events' ELSE 'historical_source' END,'action','review_shadow_and_supply_evidence','version',event_seq::text,'unattributed_event_count',(SELECT COUNT(*)::text FROM operating_ledger_events e WHERE e.user_id=w.user_id AND e.source->>'attribution'='unknown'),'available_difference',(SELECT available_difference::text FROM operating_ledger_reconciliation r WHERE r.user_id=w.user_id ORDER BY r.event_id DESC LIMIT 1),'frozen_difference',(SELECT frozen_difference::text FROM operating_ledger_reconciliation r WHERE r.user_id=w.user_id ORDER BY r.event_id DESC LIMIT 1),'overdraft',(SELECT overdraft::text FROM operating_ledger_reconciliation r WHERE r.user_id=w.user_id ORDER BY r.event_id DESC LIMIT 1)) FROM operating_ledger_wallets w WHERE ($1='' OR $1='wallet') AND ($2='' OR w.user_id::text=$2) ORDER BY user_id LIMIT 10001`,
}
