package operatingledger

import (
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestStableCentConservation(t *testing.T) {
	for _, s := range []string{"0", "0.01", "10.00", "999999.99"} {
		for n := 1; n <= 100; n++ {
			w := make([]decimal.Decimal, n)
			for i := range w {
				w[i] = decimal.NewFromInt(int64(i + 1))
			}
			total := parseDecimal(s)
			parts, e := AllocateCents(total, w)
			require.NoError(t, e)
			sum := decimal.Zero
			for _, p := range parts {
				require.False(t, p.IsNegative())
				require.True(t, p.Equal(p.Truncate(2)))
				sum = sum.Add(p)
			}
			require.True(t, sum.Equal(total))
		}
	}
	p, e := AllocateCents(parseDecimal("10"), []decimal.Decimal{decimal.NewFromInt(1), decimal.NewFromInt(1), decimal.NewFromInt(1)})
	require.NoError(t, e)
	require.Equal(t, []decimal.Decimal{parseDecimal("3.34"), parseDecimal("3.33"), parseDecimal("3.33")}, p)
}
func TestDecimalInputStrict(t *testing.T) {
	for _, v := range []string{"NaN", "1e2", "-1", "+1", "01", "1.001", "1000000000000", " 1"} {
		_, e := amount(v, 2, false)
		require.Error(t, e, v)
	}
	d, e := amount("0.00", 2, false)
	require.NoError(t, e)
	require.True(t, d.IsZero())
	_, e = amount("0", 8, true)
	require.Error(t, e)
}
func TestNormalizeRejectsIgnoredFields(t *testing.T) {
	_, e := normalize("expenses", Payload{Amount: "1", Currency: "CNY", IncurredAt: "2026-12-20T00:00:00Z", Category: "rent", Reason: "rent", SaleID: "ignored"})
	require.Error(t, e)
}
func TestNewCapabilitiesKeepFinancialGapsClosed(t *testing.T) {
	c := WriteCapabilities()
	require.False(t, c.ReadOnly)
	require.True(t, c.Features["sales"])
	for _, k := range []string{"fifo", "monetary_reporting", "adjustments", "export"} {
		require.False(t, c.Features[k], k)
	}
	require.Nil(t, c.Cutover)
}
