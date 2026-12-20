package operatingledger

import (
	"context"
	"database/sql"
	"errors"

	"github.com/shopspring/decimal"
)

// applySaleAmendment appends consideration only. Receipts, refund cash and prior
// assertions/reports are immutable. Version locking is shared with receipts,
// refunds and income evidence so none can validate against an outdated price.
func (s *Store) applySaleAmendment(ctx context.Context, tx *sql.Tx, p Payload, r *Result) error {
	var previous sql.NullString
	var currency string
	e := tx.QueryRowContext(ctx, `SELECT final_total::text,currency FROM operating_ledger_effective_sales WHERE id=$1`, p.TargetID).Scan(&previous, &currency)
	if errors.Is(e, sql.ErrNoRows) {
		return missing()
	}
	if e != nil {
		return e
	}
	if currency != p.Currency {
		return invalid("currency", "sale currency mismatch")
	}
	rows, e := tx.QueryContext(ctx, `SELECT code_id::text,final_amount::text,basis_credit FROM operating_ledger_effective_sale_items WHERE sale_id=$1 ORDER BY code_id`, p.TargetID)
	if e != nil {
		return e
	}
	type item struct {
		id       string
		previous sql.NullString
		credit   decimal.NullDecimal
	}
	var items []item
	var weights []decimal.Decimal
	for rows.Next() {
		var i item
		if e = rows.Scan(&i.id, &i.previous, &i.credit); e != nil {
			_ = rows.Close()
			return e
		}
		items = append(items, i)
		if i.credit.Valid {
			weights = append(weights, i.credit.Decimal)
		}
	}
	e = rows.Err()
	_ = rows.Close()
	if e != nil {
		return e
	}
	if len(items) == 0 || len(weights) != len(items) {
		return business("target_id", "immutable source credit unavailable for sale items")
	}
	values, e := AllocateCents(parseDecimal(*p.FinalTotal), weights)
	if e != nil {
		return e
	}
	var prior any
	if previous.Valid {
		prior = previous.String
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_sale_amendments(id,sale_id,revision,final_total,previous_total,currency,evidence_ref,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, r.ID, p.TargetID, p.ExpectedVersions["sale:"+p.TargetID], *p.FinalTotal, prior, p.Currency, p.ExternalRef, p.Reason)
	if e != nil {
		return e
	}
	for n, i := range items {
		var old any
		if i.previous.Valid {
			old = i.previous.String
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_sale_amendment_items(amendment_id,code_id,previous_amount,final_amount,basis_credit) VALUES($1,$2,$3,$4,$5)`, r.ID, i.id, old, values[n], weights[n])
		if e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_consideration_journal(amendment_id,sale_id,code_id,direction,amount,currency) VALUES($1,$2,$3,'reverse',-$4::numeric,$6),($1,$2,$3,'replace',$5,$6)`, r.ID, p.TargetID, i.id, old, values[n], p.Currency)
		if e != nil {
			return e
		}
	}
	return nil
}
