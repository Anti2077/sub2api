package operatingledger

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRequestSupplierCostRequiresExplicitKnownOrUnknownProof(t *testing.T) {
	valid := Payload{TargetID: "1", ProcurementID: "00000000-0000-4000-8000-000000000001", Kind: "known", Amount: "0", Currency: "CNY", ExternalRef: "supplier request receipt", Reason: "explicit free supplier consumption"}
	p, e := normalize("request-cost-evidence", valid)
	require.NoError(t, e)
	require.Equal(t, "0.0000000000", p.Amount)
	for _, mutate := range []func(*Payload){func(p *Payload) { p.Amount = "" }, func(p *Payload) { p.Amount = "-1" }, func(p *Payload) { p.Currency = "USD" }, func(p *Payload) { p.Kind = "gift" }, func(p *Payload) { p.ExternalRef = " " }, func(p *Payload) { p.Amount = "0.00000000001" }, func(p *Payload) { p.Kind = "unknown" }, func(p *Payload) { p.Count = 1 }} {
		p := valid
		mutate(&p)
		_, e := normalize("request-cost-evidence", p)
		require.Error(t, e)
	}
	unknown := valid
	unknown.Kind = "unknown"
	unknown.Amount = ""
	unknown.Currency = ""
	_, e = normalize("request-cost-evidence", unknown)
	require.NoError(t, e)
}
