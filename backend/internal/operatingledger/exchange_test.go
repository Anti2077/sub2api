package operatingledger

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProcurementExchangeRequiresSettlementEvidenceAndExactCash(t *testing.T) {
	p := Payload{Supplier: "supplier", Amount: "7.20", Currency: "CNY", PaidAt: "2026-12-01T00:00:00+08:00", ExternalRef: "invoice", Reason: "settled FX", OriginalAmount: "1", OriginalCurrency: "USD", ExchangeRate: "7.2", ExchangeRef: "bank debit"}
	v, e := normalize("procurements", p)
	require.NoError(t, e)
	require.Equal(t, "1.0000000000", v.OriginalAmount)
	require.Equal(t, "7.200000000000000000", v.ExchangeRate)
	for _, change := range []func(*Payload){
		func(p *Payload) { p.ExchangeRef = "" },
		func(p *Payload) { p.ExchangeRef = "  " },
		func(p *Payload) { p.ExchangeRate = "0" },
		func(p *Payload) { p.ExchangeRate = "7.2000000000000000001" },
		func(p *Payload) { p.Amount = "7.19" },
		func(p *Payload) { p.OriginalAmount = "1e0" },
		func(p *Payload) { p.OriginalCurrency = "usd" },
		func(p *Payload) { p.OriginalCurrency = "CNY" },
		func(p *Payload) { p.Currency = "USD" },
	} {
		bad := p
		change(&bad)
		_, e := normalize("procurements", bad)
		require.Error(t, e)
	}
	// Half-even cent ties must agree with the PostgreSQL constraint.
	p.OriginalAmount, p.ExchangeRate, p.Amount = "1", "7.205", "7.20"
	_, e = normalize("procurements", p)
	require.NoError(t, e)
	p.ExchangeRate, p.Amount = "7.215", "7.22"
	_, e = normalize("procurements", p)
	require.NoError(t, e)
	// Explicit free original payment is different from absent FX evidence.
	p.OriginalAmount, p.Amount = "0", "0"
	_, e = normalize("procurements", p)
	require.NoError(t, e)
}
