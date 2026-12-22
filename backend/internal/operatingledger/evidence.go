package operatingledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Evidence is explicit administrator attestation. An external reference is a
// document/debit identity, never a credential, and does not verify a supplier.
func normalizeEvidence(op string, p *Payload) error {
	p.ExternalRef = strings.TrimSpace(p.ExternalRef)
	if p.ExternalRef == "" {
		return invalid("external_ref", "evidence identity required")
	}
	if op == "procurements" {
		p.Supplier = strings.TrimSpace(p.Supplier)
		if p.Supplier == "" || len(p.Supplier) > 200 {
			return invalid("supplier", "1..200 characters required")
		}
		var e error
		p.Amount, e = canonicalMoney(p.Amount, 2, false)
		if e != nil {
			return e
		}
		if e = normalizeProcurementExchange(p); e != nil {
			return e
		}
		return stamp(p.PaidAt)
	}
	if !validID(p.TargetID) {
		return invalid("target_id", "positive id required")
	}
	if op == "cost-evidence" || op == "request-cost-evidence" {
		if _, e := uuid.Parse(p.ProcurementID); e != nil {
			return invalid("procurement_id", "UUID required")
		}
		if p.PreviousProcurementID != "" {
			if _, e := uuid.Parse(p.PreviousProcurementID); e != nil || p.PreviousProcurementID == p.ProcurementID {
				return invalid("previous_procurement_id", "different original procurement UUID required")
			}
		}
		if p.Kind != "known" && p.Kind != "unknown" {
			return invalid("kind", "known or unknown required")
		}
	} else {
		switch p.Kind {
		case "sale":
			if _, e := uuid.Parse(p.SaleID); e != nil {
				return invalid("sale_id", "UUID required for sale evidence")
			}
		case "gift", "unknown":
			if p.SaleID != "" {
				return invalid("sale_id", "not accepted for gift or unknown")
			}
		default:
			return invalid("kind", "sale, gift or unknown required")
		}
	}
	if p.Kind == "unknown" {
		if p.Amount != "" || p.Currency != "" {
			return invalid("amount", "unknown requires absent amount and currency")
		}
		return nil
	}
	places := 2
	if op == "cost-evidence" || op == "request-cost-evidence" {
		places = 10
	}
	var e error
	p.Amount, e = canonicalMoney(p.Amount, places, false)
	if e != nil {
		return e
	}
	if p.Kind == "gift" && !parseDecimal(p.Amount).IsZero() {
		return invalid("amount", "gift income must be explicitly zero")
	}
	return nil
}

func (s *Store) applyEvidence(ctx context.Context, tx *sql.Tx, op string, p Payload, r *Result) error {
	switch op {
	case "procurements":
		_, e := tx.ExecContext(ctx, `INSERT INTO operating_ledger_procurements(id,supplier,amount,currency,paid_at,evidence_ref,reason) VALUES($1,$2,$3,$4,$5,$6,$7)`, r.ID, p.Supplier, p.Amount, p.Currency, p.PaidAt, p.ExternalRef, p.Reason)
		if e != nil {
			return e
		}
		if p.OriginalAmount != "" {
			_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_procurement_exchange(procurement_id,original_amount,original_currency,exchange_rate,exchange_ref) VALUES($1,$2,$3,$4,$5)`, r.ID, p.OriginalAmount, p.OriginalCurrency, p.ExchangeRate, p.ExchangeRef)
			if e != nil {
				return e
			}
		}
		if e = addVersion(ctx, tx, "procurement", r.ID, r); e != nil {
			return e
		}
		// This is a prepaid cash asset, not an expense. Only evidenced consumption
		// below releases its cost, so purchase and usage cannot both reduce margin.
		return cash(ctx, tx, "procurement", r.ID, "out", p.Amount, p.Currency, p.PaidAt, p.ExternalRef, p.Reason)
	case "income-evidence":
		var basis decimal.Decimal
		var code sql.NullInt64
		var source string
		e := tx.QueryRowContext(ctx, `SELECT l.code_id,l.source_kind,CASE WHEN l.source_event_id IS NULL THEN w.opening_available+w.opening_frozen ELSE (e.available_after+e.frozen_after)-(e.available_before+e.frozen_before) END FROM operating_ledger_lots l JOIN operating_ledger_wallets w USING(user_id) LEFT JOIN operating_ledger_events e ON e.event_id=l.source_event_id WHERE l.lot_id=$1`, p.TargetID).Scan(&code, &source, &basis)
		if errors.Is(e, sql.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		if !basis.IsPositive() {
			return business("target_id", "positive source basis required")
		}
		// Historical opening cannot be relabelled as a new paid or free top-up.
		if source == "opening_unknown" && p.Kind != "unknown" {
			return business("target_id", "historical opening remains unknown")
		}
		if (source == "payment" || source == "payment_unverified") && p.Kind != "unknown" {
			return business("kind", "payment sources require native payment evidence; cannot relabel as offline sale or gift")
		}
		var sale any
		if p.Kind == "sale" {
			if !code.Valid {
				return business("sale_id", "lot has no captured redeem identity")
			}
			var sourceCount int
			if e = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM operating_ledger_lots WHERE code_id=$1`, code.Int64).Scan(&sourceCount); e != nil {
				return e
			}
			if sourceCount != 1 {
				return business("sale_id", "ambiguous duplicate redeem source")
			}
			var item, final sql.NullString
			var received decimal.Decimal
			var totalCredit decimal.NullDecimal
			e = tx.QueryRowContext(ctx, `SELECT i.final_amount::text,s.final_total::text,i.basis_credit,s.received_total-s.refunded_total FROM operating_ledger_effective_sale_items i JOIN operating_ledger_effective_sales s ON s.id=i.sale_id WHERE i.code_id=$1 AND s.id=$2`, code.Int64, p.SaleID).Scan(&item, &final, &totalCredit, &received)
			if errors.Is(e, sql.ErrNoRows) {
				return business("sale_id", "sale and captured source do not match")
			}
			if e != nil {
				return e
			}
			if !item.Valid || !final.Valid || received.LessThan(parseDecimal(final.String)) || (!totalCredit.Valid || !totalCredit.Decimal.Equal(basis)) {
				return business("sale_id", "settled final consideration and exact source credit required")
			}
			if parseDecimal(p.Amount).GreaterThan(parseDecimal(item.String)) {
				return business("amount", "income exceeds the code final consideration")
			}
			// A lower amount is an explicit appended correction, not an automatic cash
			// refund or an overwrite of the immutable sale/previous report.
			sale = p.SaleID
		}
		if p.Kind == "gift" && code.Valid {
			var sold bool
			if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM operating_ledger_sale_items WHERE code_id=$1)`, code.Int64).Scan(&sold); e != nil {
				return e
			}
			if sold {
				return business("kind", "sold code requires sale evidence, including a zero correction")
			}
		}
		var amount, currency any
		if p.Kind != "unknown" {
			amount = p.Amount
			currency = p.Currency
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_income_evidence(id,lot_id,revision,kind,amount,basis_credit,currency,sale_id,evidence_ref,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, r.ID, p.TargetID, p.ExpectedVersions["lot:"+p.TargetID], p.Kind, amount, basis, currency, sale, p.ExternalRef, p.Reason)
		return e
	case "cost-evidence":
		var fact sql.NullInt64
		var kind string
		e := tx.QueryRowContext(ctx, `SELECT billing_fact_id,kind FROM operating_ledger_allocations WHERE id=$1`, p.TargetID).Scan(&fact, &kind)
		if errors.Is(e, sql.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		if !fact.Valid || (kind != "consume" && kind != "unfunded_consume") {
			return business("target_id", "captured request consumption required")
		}
		if e = lockRequestCost(ctx, tx, fmt.Sprint(fact.Int64)); e != nil {
			return e
		}
		if p.Kind == "known" {
			var whole bool
			if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM operating_ledger_latest_request_cost WHERE billing_fact_id=$1 AND amount IS NOT NULL)`, fact.Int64).Scan(&whole); e != nil {
				return e
			}
			if whole {
				return business("target_id", "withdraw the whole-request supplier cost before evidencing wallet allocations")
			}
		}
		var priorPurchase string
		e = tx.QueryRowContext(ctx, `SELECT procurement_id::text FROM operating_ledger_latest_cost WHERE allocation_id=$1`, p.TargetID).Scan(&priorPurchase)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if e == nil && priorPurchase != p.ProcurementID {
			if p.PreviousProcurementID != priorPurchase {
				return business("previous_procurement_id", "explicit original procurement and both versions required for a transfer")
			}
		} else if p.PreviousProcurementID != "" {
			return business("previous_procurement_id", "original procurement changed or no transfer required")
		}
		var paid, assigned decimal.Decimal
		e = tx.QueryRowContext(ctx, `SELECT p.amount-p.refunded_total,COALESCE((SELECT SUM(amount) FROM operating_ledger_cost_commitments WHERE procurement_id=p.id AND NOT(domain='allocation' AND target_id=$2)),0) FROM operating_ledger_procurement_balance p WHERE p.id=$1`, p.ProcurementID, p.TargetID).Scan(&paid, &assigned)
		if errors.Is(e, sql.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		var amt, currency any
		if p.Kind == "known" {
			if assigned.Add(parseDecimal(p.Amount)).GreaterThan(paid) {
				return business("amount", "allocated costs exceed evidenced prepaid cash")
			}
			amt = p.Amount
			currency = p.Currency
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_cost_evidence(id,allocation_id,revision,procurement_id,amount,currency,evidence_ref,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, r.ID, p.TargetID, p.ExpectedVersions["allocation:"+p.TargetID], p.ProcurementID, amt, currency, p.ExternalRef, p.Reason)
		return e
	}
	return invalid("operation", "unsupported evidence operation")
}
