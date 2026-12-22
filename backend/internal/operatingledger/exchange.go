package operatingledger

import "strings"

// The rate is CNY per original-currency unit from an operator's settlement
// document. It is never a live market quote or independently verified rate.
// amount remains the actual CNY cash payment, including any FX fees embodied
// in that effective rate. Procurement prepayment is not a consumption expense.
func normalizeProcurementExchange(p *Payload) error {
	if p.OriginalAmount == "" && p.OriginalCurrency == "" && p.ExchangeRate == "" && p.ExchangeRef == "" {
		return nil // Legacy explicit-CNY payment; never invent an FX document.
	}
	p.ExchangeRef = strings.TrimSpace(p.ExchangeRef)
	if p.OriginalAmount == "" || p.OriginalCurrency == "" || p.ExchangeRate == "" || p.ExchangeRef == "" || len(p.ExchangeRef) > 200 {
		return invalid("exchange_ref", "original amount, currency, rate and settlement reference required together")
	}
	switch p.OriginalCurrency {
	case "CNY", "USD", "EUR", "HKD", "JPY", "GBP", "SGD", "AUD", "CAD", "CHF":
	default:
		return invalid("original_currency", "unsupported procurement currency")
	}
	original, e := amount(p.OriginalAmount, 10, false)
	if e != nil {
		return invalid("original_amount", "nonnegative decimal with at most 10 places required")
	}
	rate, e := amount(p.ExchangeRate, 18, true)
	if e != nil {
		return invalid("exchange_rate", "positive CNY-per-original-unit decimal with at most 18 places required")
	}
	if p.OriginalCurrency == "CNY" && !rate.Equal(parseDecimal("1")) {
		return invalid("exchange_rate", "CNY rate must be one")
	}
	if !original.Mul(rate).RoundBank(2).Equal(parseDecimal(p.Amount)) {
		return invalid("amount", "CNY payment must equal original amount times evidenced rate, rounded half even to cents")
	}
	p.OriginalAmount = original.StringFixed(10)
	p.ExchangeRate = rate.StringFixed(18)
	return nil
}
