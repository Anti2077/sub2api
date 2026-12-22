package operatingledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const SubscriptionFinancePolicy = "subscription_elapsed_deferred_first_v1"

func normalizeSubscriptionFinance(op string, p *Payload) error {
	p.ExternalRef = strings.TrimSpace(p.ExternalRef)
	if p.ExternalRef == "" {
		return invalid("external_ref", "independent settlement or reconciliation evidence identity required")
	}
	var err error
	switch op {
	case "subscription-settlements":
		if !validID(p.TargetID) {
			return invalid("target_id", "captured subscription order id required")
		}
		p.OriginalCurrency = strings.ToUpper(strings.TrimSpace(p.OriginalCurrency))
		if len(p.OriginalCurrency) != 3 {
			return invalid("original_currency", "native receipt currency required")
		}
		for _, c := range p.OriginalCurrency {
			if c < 'A' || c > 'Z' {
				return invalid("original_currency", "three uppercase letters required")
			}
		}
		p.OriginalAmount, err = canonicalMoney(p.OriginalAmount, 10, false)
		if err != nil {
			return err
		}
		if err = stamp(p.PaidAt); err != nil {
			return err
		}
	case "subscription-refunds":
		if _, err = uuid.Parse(p.TargetID); err != nil {
			return invalid("target_id", "settlement UUID required")
		}
		p.OriginalAmount, err = canonicalMoney(p.OriginalAmount, 10, true)
		if err != nil {
			return err
		}
		if err = stamp(p.EffectiveAt); err != nil {
			return err
		}
	case "subscription-refund-reversals":
		if _, err = uuid.Parse(p.TargetID); err != nil {
			return invalid("target_id", "refund UUID required")
		}
		return stamp(p.EffectiveAt)
	case "financial-cutover":
		if p.Kind != "initialize" {
			return invalid("kind", "initialize required; cutover is append-only")
		}
		p.OpeningAvailableCredit, err = canonicalMoney(p.OpeningAvailableCredit, 8, false)
		if err != nil {
			return err
		}
		p.OpeningFrozenCredit, err = canonicalMoney(p.OpeningFrozenCredit, 8, false)
		if err != nil {
			return err
		}
		p.OpeningDeferredCNY, err = canonicalMoney(p.OpeningDeferredCNY, 2, false)
		return err
	}
	if p.Currency != "CNY" {
		return invalid("currency", "actual CNY settlement required; procurement FX is not accepted")
	}
	p.Amount, err = canonicalMoney(p.Amount, 2, false)
	if err != nil {
		return err
	}
	p.FeeCNY, err = canonicalMoney(p.FeeCNY, 2, false)
	return err
}

func (s *Store) applySubscriptionFinance(ctx context.Context, tx *sql.Tx, op string, p Payload, r *Result) error {
	if op == "financial-cutover" {
		return s.applyFinancialCutover(ctx, tx, p, r)
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return err
	}
	evidenceAt := p.EffectiveAt
	if op == "subscription-settlements" {
		evidenceAt = p.PaidAt
	}
	atTime, _ := time.Parse(time.RFC3339Nano, evidenceAt)
	if atTime.After(now) {
		return business("date", "actual settlement evidence cannot be dated in the future")
	}

	if op == "subscription-settlements" {
		var raw []byte
		var paidAt time.Time
		var status, walletID string
		var original, currency sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT g.receipt_snapshot,g.term_status,r.paid_amount::text,r.currency,r.paid_at,r.user_id::text
   FROM operating_ledger_subscription_grants g JOIN operating_ledger_payment_receipts r ON r.order_id=g.order_id
   WHERE g.order_id=$1 AND r.order_type='subscription' AND r.user_id=g.user_id FOR SHARE OF g,r`, p.TargetID).Scan(&raw, &status, &original, &currency, &paidAt, &walletID)
		if errors.Is(err, sql.ErrNoRows) {
			return missing()
		}
		if err != nil {
			return err
		}
		var snapshot struct {
			OrderID  string `json:"order_id"`
			WalletID string `json:"wallet_id"`
			Amount   string `json:"paid_amount"`
			Currency string `json:"currency"`
		}
		if status != "recorded" || json.Unmarshal(raw, &snapshot) != nil || snapshot.OrderID != p.TargetID || snapshot.WalletID != walletID || !original.Valid || !currency.Valid || snapshot.Currency != p.OriginalCurrency || currency.String != p.OriginalCurrency || !parseDecimal(original.String).Equal(parseDecimal(p.OriginalAmount)) || !parseDecimal(snapshot.Amount).Equal(parseDecimal(p.OriginalAmount)) {
			return business("target_id", "immutable actual grant and matching native receipt evidence required")
		}
		if (p.OriginalCurrency == "CNY" && !parseDecimal(p.Amount).Equal(parseDecimal(p.OriginalAmount))) || (parseDecimal(p.OriginalAmount).IsZero() && !parseDecimal(p.Amount).IsZero()) {
			return business("amount", "CNY or zero-consideration settlement mismatch")
		}
		settled, _ := time.Parse(time.RFC3339Nano, p.PaidAt)
		if settled.Before(paidAt) {
			return business("paid_at", "settlement cannot predate receipt")
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO operating_ledger_subscription_settlements(id,order_id,original_amount,original_currency,gross_cny,fee_cny,settled_at,evidence_ref,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, r.ID, p.TargetID, p.OriginalAmount, p.OriginalCurrency, p.Amount, p.FeeCNY, p.PaidAt, p.ExternalRef, p.Reason)
		if err != nil {
			return err
		}
		return addVersion(ctx, tx, "subscription-settlement", r.ID, r)
	}
	settlementID := p.TargetID
	var originalRefund struct {
		amount, cash, fee, book string
		at                      time.Time
		reversal                sql.NullString
	}
	if op == "subscription-refund-reversals" {
		err := tx.QueryRowContext(ctx, `SELECT settlement_id::text,original_amount::text,cash_cny::text,fee_cny::text,book_cny::text,effective_at,reversal_of::text FROM operating_ledger_subscription_refunds WHERE id=$1 FOR UPDATE`, p.TargetID).Scan(&settlementID, &originalRefund.amount, &originalRefund.cash, &originalRefund.fee, &originalRefund.book, &originalRefund.at, &originalRefund.reversal)
		if errors.Is(err, sql.ErrNoRows) {
			return missing()
		}
		if err != nil {
			return err
		}
		if originalRefund.reversal.Valid {
			return business("target_id", "a reversal cannot itself be reversed; record corrected evidence separately")
		}
	}
	var original, gross, currency string
	var settled time.Time
	err := tx.QueryRowContext(ctx, `SELECT original_amount::text,gross_cny::text,original_currency,settled_at FROM operating_ledger_subscription_settlements WHERE id=$1 FOR UPDATE`, settlementID).Scan(&original, &gross, &currency, &settled)
	if errors.Is(err, sql.ErrNoRows) {
		return missing()
	}
	if err != nil {
		return err
	}
	var netOriginal, netBook string
	var latest sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN reversal_of IS NULL THEN original_amount ELSE -original_amount END),0)::text,COALESCE(SUM(CASE WHEN reversal_of IS NULL THEN book_cny ELSE -book_cny END),0)::text,MAX(effective_at) FROM operating_ledger_subscription_refunds WHERE settlement_id=$1`, settlementID).Scan(&netOriginal, &netBook, &latest)
	if err != nil {
		return err
	}
	at, _ := time.Parse(time.RFC3339Nano, p.EffectiveAt)
	if at.Before(settled) || (latest.Valid && at.Before(latest.Time)) {
		return business("effective_at", "refund evidence must be appended in effective-time order after settlement")
	}
	var reversal any
	var book decimal.Decimal
	if op == "subscription-refund-reversals" {
		p.OriginalAmount, p.Amount, p.FeeCNY = originalRefund.amount, originalRefund.cash, originalRefund.fee
		reversal = p.TargetID
		book = parseDecimal(originalRefund.book)
	} else {
		next := parseDecimal(netOriginal).Add(parseDecimal(p.OriginalAmount))
		if next.GreaterThan(parseDecimal(original)) || parseDecimal(original).IsZero() {
			return business("original_amount", "net partial refunds cannot exceed original native receipt")
		}
		// Cumulative endpoint rounding leaves the final refund exactly equal to the
		// original consideration, including repeated fractional partial refunds.
		book = parseDecimal(gross).Mul(next).DivRound(parseDecimal(original), 10).Sub(parseDecimal(netBook))
		if currency == "CNY" && !parseDecimal(p.Amount).Equal(parseDecimal(p.OriginalAmount)) {
			return business("amount", "CNY refund must match original amount; record fees separately")
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO operating_ledger_subscription_refunds(id,settlement_id,original_amount,cash_cny,fee_cny,book_cny,fx_loss_cny,effective_at,reversal_of,evidence_ref,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, r.ID, settlementID, p.OriginalAmount, p.Amount, p.FeeCNY, book.StringFixed(10), parseDecimal(p.Amount).Sub(book).StringFixed(10), p.EffectiveAt, reversal, p.ExternalRef, p.Reason)
	if err != nil {
		return err
	}
	return addVersion(ctx, tx, "subscription-refund", r.ID, r)
}
