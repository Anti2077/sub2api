package operatingledger

import (
	"context"
	"database/sql"
)

// ProviderReceiptObservation is gross payment-notification evidence in its native
// currency. It is deliberately separate from manually registered cash: combining
// the two requires explicit reconciliation, not adding two potentially equal receipts.
type ProviderReceiptObservation struct {
	Currency   *string `json:"currency"`
	PaidAmount string  `json:"paid_amount"`
	OrderCount string  `json:"order_count"`
	Complete   bool    `json:"complete"`
	Reason     string  `json:"reason"`
}

func paymentReceiptObservations(ctx context.Context, tx *sql.Tx, p Period) ([]ProviderReceiptObservation, error) {
	rows, e := tx.QueryContext(ctx, `SELECT currency,SUM(paid_amount)::text,COUNT(*)::text FROM operating_ledger_payment_receipts WHERE paid_at >= $1 AND paid_at < $2 GROUP BY currency ORDER BY currency NULLS LAST`, p.From, p.To)
	if e != nil {
		return nil, e
	}
	defer func() { _ = rows.Close() }()
	out := []ProviderReceiptObservation{}
	for rows.Next() {
		var currency sql.NullString
		var r ProviderReceiptObservation
		if e = rows.Scan(&currency, &r.PaidAmount, &r.OrderCount); e != nil {
			return nil, e
		}
		if currency.Valid {
			r.Currency = &currency.String
		}
		r.Reason = "gross_native_payment_observations_not_reconciled_cash_or_income"
		out = append(out, r)
	}
	return out, rows.Err()
}
