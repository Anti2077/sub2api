package operatingledger

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestEvidenceRejectsMissingProofAndImplicitZero(t *testing.T) {
	for _, p := range []Payload{
		{Supplier: "supplier", Amount: "1.00", Currency: "CNY", PaidAt: "2026-12-01T00:00:00Z", Reason: "missing proof"},
		{Supplier: "supplier", Amount: "1.001", Currency: "CNY", PaidAt: "2026-12-01T00:00:00Z", ExternalRef: "proof", Reason: "cash precision"},
		{Supplier: "supplier", Amount: "1.00", Currency: "USD", PaidAt: "2026-12-01T00:00:00Z", ExternalRef: "proof", Reason: "no trusted FX"},
	} {
		_, e := normalize("procurements", p)
		require.Error(t, e)
	}
	for _, p := range []Payload{
		{TargetID: "1", Kind: "gift", Amount: "1", Currency: "CNY", ExternalRef: "proof", Reason: "not free"},
		{TargetID: "1", Kind: "unknown", Amount: "0", Currency: "CNY", ExternalRef: "proof", Reason: "unknown not zero"},
		{TargetID: "1", Kind: "sale", Amount: "0", Currency: "CNY", ExternalRef: "proof", Reason: "sale missing"},
	} {
		_, e := normalize("income-evidence", p)
		require.Error(t, e)
	}
	p, e := normalize("income-evidence", Payload{TargetID: "1", Kind: "gift", Amount: "0", Currency: "CNY", ExternalRef: "proof", Reason: "explicit free"})
	require.NoError(t, e)
	require.Equal(t, "0.00", p.Amount)
	_, e = normalize("income-evidence", Payload{TargetID: "1", Kind: "unknown", ExternalRef: "proof", Reason: "remove certainty"})
	require.NoError(t, e)
	_, e = normalize("expenses", Payload{Supplier: "irrelevant", Amount: "0", Currency: "CNY", Reason: "reject unknown intent"})
	require.Error(t, e)
}
func TestEvidencedSubsetCoverageAndKnownZero(t *testing.T) {
	unknown := subsetMoney(decimal.Zero, 0)
	require.Nil(t, unknown.Amount)
	require.Equal(t, "unknown", unknown.Status)
	known := subsetMoney(decimal.Zero, 1)
	require.NotNil(t, known.Amount)
	require.Equal(t, "0.0000000000", *known.Amount)
	c := creditCoverage(decimal.NewFromInt(1), decimal.NewFromInt(3))
	require.Equal(t, "0.3333333333", *c.Ratio)
	c = creditCoverage(decimal.Zero, decimal.Zero)
	require.Nil(t, c.Ratio)
	require.Equal(t, "not_applicable", c.Status)
}
