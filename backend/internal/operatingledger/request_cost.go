package operatingledger

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/shopspring/decimal"
)

func lockRequestCost(ctx context.Context, tx *sql.Tx, fact string) error {
	_, e := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('operating-ledger-cost-fact:'||$1::text,0))`, fact)
	return e
}

func (s *Store) applyRequestCost(ctx context.Context, tx *sql.Tx, p Payload, r *Result) error {
	if e := lockRequestCost(ctx, tx, p.TargetID); e != nil {
		return e
	}
	var phase string
	e := tx.QueryRowContext(ctx, `SELECT phase FROM operating_ledger_billing_facts WHERE id=$1`, p.TargetID).Scan(&phase)
	if errors.Is(e, sql.ErrNoRows) {
		return missing()
	}
	if e != nil {
		return e
	}
	if phase != "settle" && phase != "image_capture" {
		return business("target_id", "settled request required")
	}
	var prior string
	e = tx.QueryRowContext(ctx, `SELECT procurement_id::text FROM operating_ledger_latest_request_cost WHERE billing_fact_id=$1`, p.TargetID).Scan(&prior)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	if e == nil && prior != p.ProcurementID {
		if p.PreviousProcurementID != prior {
			return business("previous_procurement_id", "explicit original procurement and both versions required for a transfer")
		}
	} else if p.PreviousProcurementID != "" {
		return business("previous_procurement_id", "original procurement changed or no transfer required")
	}
	var amount, currency any
	if p.Kind == "known" {
		var conflictCost bool
		if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM operating_ledger_latest_cost c JOIN operating_ledger_allocations a ON a.id=c.allocation_id WHERE a.billing_fact_id=$1 AND c.amount IS NOT NULL)`, p.TargetID).Scan(&conflictCost); e != nil {
			return e
		}
		if conflictCost {
			return business("target_id", "withdraw known wallet allocation costs before evidencing the whole request")
		}
		var paid, assigned decimal.Decimal
		e = tx.QueryRowContext(ctx, `SELECT p.amount-p.refunded_total,COALESCE((SELECT SUM(amount) FROM operating_ledger_cost_commitments WHERE procurement_id=p.id AND NOT(domain='request' AND target_id=$2)),0) FROM operating_ledger_procurement_balance p WHERE p.id=$1`, p.ProcurementID, p.TargetID).Scan(&paid, &assigned)
		if errors.Is(e, sql.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		if assigned.Add(parseDecimal(p.Amount)).GreaterThan(paid) {
			return business("amount", "allocated costs exceed evidenced prepaid cash")
		}
		amount, currency = p.Amount, p.Currency
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_request_cost_evidence(id,billing_fact_id,revision,procurement_id,amount,currency,evidence_ref,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, r.ID, p.TargetID, p.ExpectedVersions["billing-fact:"+p.TargetID], p.ProcurementID, amount, currency, p.ExternalRef, p.Reason)
	return e
}

type RequestCostCoverage struct {
	Settlements     string `json:"settlements"`
	KnownRequests   string `json:"known_requests"`
	UnknownRequests string `json:"unknown_requests"`
	KnownCost       Money  `json:"known_cost"`
	Complete        bool   `json:"complete"`
	Reason          string `json:"reason"`
	EvidenceTrust   string `json:"evidence_trust"`
}

func requestCostCoverage(ctx context.Context, tx *sql.Tx, p Period) (*RequestCostCoverage, error) {
	var count, known int64
	var cost decimal.Decimal
	e := tx.QueryRowContext(ctx, `SELECT COUNT(*),COUNT(cost),COALESCE(SUM(cost),0) FROM operating_ledger_request_costs WHERE occurred_at>=$1 AND occurred_at<$2`, p.From, p.To).Scan(&count, &known, &cost)
	if e != nil {
		return nil, e
	}
	r := &RequestCostCoverage{Settlements: strconv.FormatInt(count, 10), KnownRequests: strconv.FormatInt(known, 10), UnknownRequests: strconv.FormatInt(count-known, 10), KnownCost: subsetMoney(cost, known), Reason: "settled_requests_only_not_complete_business_cost", EvidenceTrust: "operator_attested_supplier_consumption"}
	r.KnownCost.Reason = "evidenced_settled_request_subset_only"
	if known == 0 {
		r.KnownCost.Reason = "no_known_supplier_cost_for_captured_requests"
	}
	// This is a coverage assertion for captured requests, never a business-wide
	// completeness claim. Unobserved requests, settlement gaps and cutover stay open.
	return r, nil
}
