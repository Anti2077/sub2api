package operatingledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Aggregate allocations once rather than rescanning them for every fact.
// The left join preserves facts without allocation and missing credit remains
// an observed gap, never evidence of a zero supplier cost.
const evidenceUnmappedSQL = `SELECT $3::bigint::text,
 COALESCE(SUM(GREATEST(f.balance_charge-COALESCE(a.allocated_credit,0),0)),0)::text,
 COUNT(*) FILTER(WHERE benefit_charge>0 OR subscription_charge>0)::text,
 COUNT(*) FILTER(WHERE balance_charge=0)::text
 FROM operating_ledger_billing_facts f
 LEFT JOIN operating_ledger_events e ON e.event_id=f.event_id
 LEFT JOIN (SELECT billing_fact_id,SUM(credit) allocated_credit
 FROM operating_ledger_allocations WHERE kind IN ('consume','unfunded_consume') GROUP BY billing_fact_id) a ON a.billing_fact_id=f.id
 WHERE f.phase IN ('settle','image_capture') AND COALESCE(e.occurred_at,f.observed_at)>=$1 AND COALESCE(e.occurred_at,f.observed_at)<$2`

// EvidenceConsumption is a restatable shadow subset, never total business
// profit. Expenses and prepaid cash are disclosed separately to avoid counting
// an attested supplier cost twice (including free customer credits).
type EvidenceConsumption struct {
	Revenue                Money               `json:"revenue"`
	Cost                   Money               `json:"cost"`
	PairedRevenue          Money               `json:"paired_revenue"`
	PairedCost             Money               `json:"paired_cost"`
	PairedContribution     Money               `json:"paired_contribution"`
	Coverage               map[string]Coverage `json:"coverage"`
	AllocationCount        string              `json:"allocation_count"`
	UnmappedRequestCredit  string              `json:"unmapped_request_credit"`
	NonWalletRequestCount  string              `json:"non_wallet_request_count"`
	ZeroWalletRequestCount string              `json:"zero_wallet_request_count"`
	Policy                 string              `json:"policy"`
	EvidenceTrust          string              `json:"evidence_trust"`
	Complete               bool                `json:"complete"`
}

func subsetMoney(n decimal.Decimal, count int64) Money {
	if count == 0 {
		return Money{Status: "unknown", Reason: "no_known_evidence_in_consumption_subset"}
	}
	amount, currency := n.StringFixed(10), "CNY"
	return Money{Amount: &amount, Currency: &currency, Status: "known", Reason: "evidenced_shadow_consumption_subset_only"}
}
func creditCoverage(n, d decimal.Decimal) Coverage {
	num, den := n.StringFixed(10), d.StringFixed(10)
	c := Coverage{Numerator: &num, Denominator: &den, Unit: "shadow_consumed_site_balance", Status: "known", Reason: "excludes_unmapped_and_non_wallet_requests"}
	if d.IsZero() {
		c.Status = "not_applicable"
		c.Reason = "no_projected_consumption"
		return c
	}
	ratio := n.DivRound(d, 10).StringFixed(10)
	c.Ratio = &ratio
	return c
}
func evidenceConsumption(ctx context.Context, tx *sql.Tx, p Period) (*EvidenceConsumption, error) {
	var total, revCredit, costCredit, pairedCredit, revenue, cost, pairedRevenue, pairedCost decimal.Decimal
	var n, rn, cn, pn int64
	e := tx.QueryRowContext(ctx, `SELECT COUNT(*),COUNT(revenue),COUNT(cost),COUNT(*) FILTER(WHERE revenue IS NOT NULL AND cost IS NOT NULL),
 COALESCE(SUM(credit),0),COALESCE(SUM(credit) FILTER(WHERE revenue IS NOT NULL),0),COALESCE(SUM(credit) FILTER(WHERE cost IS NOT NULL),0),COALESCE(SUM(credit) FILTER(WHERE revenue IS NOT NULL AND cost IS NOT NULL),0),
 COALESCE(SUM(revenue),0),COALESCE(SUM(cost),0),COALESCE(SUM(revenue) FILTER(WHERE revenue IS NOT NULL AND cost IS NOT NULL),0),COALESCE(SUM(cost) FILTER(WHERE revenue IS NOT NULL AND cost IS NOT NULL),0)
 FROM operating_ledger_consumption_evidence WHERE occurred_at >= $1 AND occurred_at < $2`, p.From, p.To).Scan(&n, &rn, &cn, &pn, &total, &revCredit, &costCredit, &pairedCredit, &revenue, &cost, &pairedRevenue, &pairedCost)
	if e != nil {
		return nil, e
	}
	r := &EvidenceConsumption{Revenue: subsetMoney(revenue, rn), Cost: subsetMoney(cost, cn), PairedRevenue: subsetMoney(pairedRevenue, pn), PairedCost: subsetMoney(pairedCost, pn), PairedContribution: subsetMoney(pairedRevenue.Sub(pairedCost), pn), Coverage: map[string]Coverage{"income": creditCoverage(revCredit, total), "cost": creditCoverage(costCredit, total), "paired": creditCoverage(pairedCredit, total)}, Policy: "shadow_fifo_v1", EvidenceTrust: "application_and_operator_evidence_not_supplier_verified", Complete: false}
	e = tx.QueryRowContext(ctx, evidenceUnmappedSQL, p.From, p.To, n).Scan(&r.AllocationCount, &r.UnmappedRequestCredit, &r.NonWalletRequestCount, &r.ZeroWalletRequestCount)
	return r, e
}

// StoredReport returns the original immutable snapshot, even after evidence
// corrections restate a historical period. It never recomputes an old version.
func (s *Store) StoredReport(ctx context.Context, id string, p Period) (*MonthlyReport, error) {
	if _, e := uuid.Parse(id); e != nil {
		return nil, invalid("version", "report UUID required")
	}
	var raw []byte
	e := s.db.QueryRowContext(ctx, `SELECT report FROM operating_ledger_report_versions WHERE id=$1`, id).Scan(&raw)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, missing()
	}
	if e != nil {
		return nil, e
	}
	var r MonthlyReport
	if e = json.Unmarshal(raw, &r); e != nil {
		return nil, e
	}
	if !r.Period.From.Equal(p.From) || !r.Period.To.Equal(p.To) || r.Period.Timezone != p.Timezone {
		return nil, invalid("version", "stored report period mismatch")
	}
	return &r, nil
}
