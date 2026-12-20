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
	Period            Period              `json:"period"`
	AsOf              time.Time           `json:"as_of"`
	ReportVersion     string              `json:"report_version"`
	LedgerStatus      string              `json:"ledger_status"`
	PendingCount      string              `json:"pending_count"`
	CashIn            RecordedTotals      `json:"cash_in"`
	CashOut           RecordedTotals      `json:"cash_out"`
	Expenses          RecordedTotals      `json:"operating_expense"`
	RecognizedRevenue Money               `json:"recognized_revenue"`
	ActualCost        Money               `json:"actual_cost"`
	KnownMargin       Money               `json:"known_margin"`
	Coverage          map[string]Coverage `json:"coverage"`
	Wallets           []json.RawMessage   `json:"wallet_watermarks"`
	Warnings          []string            `json:"warnings"`
}

// Report uses one repeatable-read snapshot for all totals and per-wallet
// progress. Known recorded cash is not a claim that all historical cash exists.
func (s *Store) Report(ctx context.Context, p Period) (*MonthlyReport, error) {
	if _, e := ParsePeriod(p.From.Format(time.RFC3339Nano), p.To.Format(time.RFC3339Nano), p.Timezone); e != nil {
		return nil, e
	}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return nil, e
	}
	defer func() { _ = tx.Rollback() }()
	r := &MonthlyReport{Period: p, LedgerStatus: "shadow_unreconciled", Wallets: []json.RawMessage{}, Warnings: []string{"recorded_subtotals_are_not_complete_accounts", "production_cutover_not_initialized", "shadow_fifo_is_not_adopted_accounting_policy", "procurement_evidence_not_connected", "income_corrections_and_paired_margin_unavailable"}}
	e = tx.QueryRowContext(ctx, `SELECT statement_timestamp(),pg_current_snapshot()::text,(SELECT COUNT(*)::text FROM operating_ledger_events e JOIN operating_ledger_wallets w USING(user_id) WHERE e.event_seq>w.processed_seq)`).Scan(&r.AsOf, &r.ReportVersion, &r.PendingCount)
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
		rows, e := s.db.QueryContext(ctx, query, targetType, targetID)
		if e != nil {
			return nil, e
		}
		items := []json.RawMessage{}
		for rows.Next() {
			var b []byte
			if e = rows.Scan(&b); e != nil {
				_ = rows.Close()
				return nil, e
			}
			items = append(items, json.RawMessage(b))
		}
		e = rows.Err()
		_ = rows.Close()
		if e != nil {
			return nil, e
		}
		if len(items) > 10000 {
			return nil, invalid("filters", "more than 10000 rows; narrow filters")
		}
		raw, _ = json.Marshal(items)
		c.Token = uuid.NewString()
		e = s.db.QueryRowContext(ctx, `INSERT INTO operating_ledger_read_snapshots(token,actor,kind,filters,rows) VALUES($1,$2,$3,$4,$5) RETURNING as_of`, c.Token, actor, kind, filters, string(raw)).Scan(&asOf)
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
	"allocations": `SELECT jsonb_build_object('event_id',e.event_id::text,'wallet_id',e.user_id::text,'wallet_delta',(e.available_after+e.frozen_after-e.available_before-e.frozen_before)::text,'source',e.source,'policy','shadow_fifo_v1','recognized_revenue',NULL,'actual_cost',NULL,'known_margin',NULL,'coverage_status','unknown','allocations',(SELECT COALESCE(jsonb_agg(jsonb_build_object('id',a.id::text,'lot_id',a.lot_id::text,'kind',a.kind,'credit',a.credit::text,'billing_fact_id',a.billing_fact_id::text) ORDER BY a.id),'[]'::jsonb) FROM operating_ledger_allocations a WHERE a.event_id=e.event_id),'billing_facts',(SELECT COALESCE(jsonb_agg(jsonb_build_object('id',f.id::text,'original_request_id',f.request_id,'api_key_id',f.api_key_id::text,'phase',f.phase,'wallet_charge',f.balance_charge::text,'benefit_charge',f.benefit_charge::text,'subscription_charge',f.subscription_charge::text) ORDER BY f.item_order,f.id),'[]'::jsonb) FROM operating_ledger_billing_facts f WHERE f.event_id=e.event_id)) FROM operating_ledger_events e WHERE ($1='' OR $1='event') AND ($2='' OR e.event_id::text=$2) ORDER BY e.user_id,e.event_seq LIMIT 10001`,
	"codes":       `SELECT jsonb_build_object('code_id',r.id::text,'type',r.type,'credit',r.value::text,'status',r.status,'version',v.version::text,'sale_id',s.sale_id::text) FROM redeem_codes r JOIN operating_ledger_versions v ON v.target_type='code' AND v.target_id=r.id::text LEFT JOIN operating_ledger_sale_items s ON s.code_id=r.id WHERE ($1='' OR $1='code') AND ($2='' OR r.id::text=$2) ORDER BY r.id LIMIT 10001`,

	"audit":          `SELECT jsonb_build_object('id',id::text,'actor',actor,'operation',operation,'target_id',target_id,'reason',reason,'detail',detail,'created_at',created_at) FROM operating_ledger_audit WHERE ($1='' OR operation=$1) AND ($2='' OR target_id=$2) ORDER BY id DESC LIMIT 10001`,
	"redeem-batches": `SELECT jsonb_build_object('id',b.id::text,'credit',b.credit::text,'quantity',b.quantity,'expected_total',b.expected_total::text,'currency',b.currency,'created_at',b.created_at,'items',(SELECT jsonb_agg(jsonb_build_object('code_id',c.code_id::text,'expected_price',c.expected_price::text,'version',v.version::text) ORDER BY c.item_order) FROM operating_ledger_code_items c JOIN operating_ledger_versions v ON v.target_type='code' AND v.target_id=c.code_id::text WHERE c.batch_id=b.id)) FROM operating_ledger_batches b WHERE ($1='' OR $1='batch') AND ($2='' OR b.id::text=$2) ORDER BY b.created_at,b.id LIMIT 10001`,
	"sales":          `SELECT jsonb_build_object('id',s.id::text,'currency',s.currency,'final_total',s.final_total::text,'status',s.status,'refunded_cash',(SELECT COALESCE(SUM(amount),0)::text FROM operating_ledger_cash WHERE target_type='sale' AND target_id=s.id AND direction='out'),'version',v.version::text,'received_total',(SELECT COALESCE(SUM(amount),0)::text FROM operating_ledger_receipts WHERE sale_id=s.id),'items',(SELECT jsonb_agg(jsonb_build_object('code_id',code_id::text,'final_amount',final_amount::text) ORDER BY code_id) FROM operating_ledger_sale_items WHERE sale_id=s.id)) FROM operating_ledger_sales s JOIN operating_ledger_versions v ON v.target_type='sale' AND v.target_id=s.id::text WHERE ($1='' OR $1='sale') AND ($2='' OR s.id::text=$2) ORDER BY s.created_at,s.id LIMIT 10001`,
	"expenses":       `SELECT jsonb_build_object('id',e.id::text,'amount',amount::text,'currency',currency,'incurred_at',incurred_at,'category',category,'reason',reason,'reversal_of',reversal_of::text,'version',v.version::text) FROM operating_ledger_expenses e LEFT JOIN operating_ledger_versions v ON v.target_type='expense' AND v.target_id=e.id::text WHERE ($1='' OR $1='expense') AND ($2='' OR e.id::text=$2) ORDER BY e.created_at,e.id LIMIT 10001`,
	"lots":           `SELECT jsonb_build_object('lot_id',lot_id::text,'wallet_id',user_id::text,'source_event_id',source_event_id::text,'event_seq',event_seq::text,'source_kind',source_kind,'code_id',code_id::text,'available',available::text,'frozen',frozen::text,'consumed',consumed::text,'income_status',income_status,'unknown_reason','income_policy_not_final','allocation_policy_version','shadow_fifo_v1') FROM operating_ledger_lots WHERE ($1='' OR $1='wallet') AND ($2='' OR user_id::text=$2) ORDER BY user_id,event_seq,lot_id LIMIT 10001`,
	"pending":        `SELECT jsonb_build_object('wallet_id',w.user_id::text,'event_seq',event_seq::text,'processed_seq',processed_seq::text,'missing',CASE WHEN processed_seq<event_seq THEN 'events' ELSE 'historical_source' END,'action','review_shadow_and_supply_evidence','version',event_seq::text,'unattributed_event_count',(SELECT COUNT(*)::text FROM operating_ledger_events e WHERE e.user_id=w.user_id AND e.source->>'attribution'='unknown'),'available_difference',(SELECT available_difference::text FROM operating_ledger_reconciliation r WHERE r.user_id=w.user_id ORDER BY r.event_id DESC LIMIT 1),'frozen_difference',(SELECT frozen_difference::text FROM operating_ledger_reconciliation r WHERE r.user_id=w.user_id ORDER BY r.event_id DESC LIMIT 1),'overdraft',(SELECT overdraft::text FROM operating_ledger_reconciliation r WHERE r.user_id=w.user_id ORDER BY r.event_id DESC LIMIT 1)) FROM operating_ledger_wallets w WHERE ($1='' OR $1='wallet') AND ($2='' OR w.user_id::text=$2) ORDER BY user_id LIMIT 10001`,
}
