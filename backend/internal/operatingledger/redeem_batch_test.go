package operatingledger

import (
	"encoding/json"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestBatchLastRemainderAndPendingBasis(t *testing.T) {
	for _, total := range []string{"0", "0.01", "1.00", "999999.99"} {
		for n := 1; n <= 100; n++ {
			parts, err := AllocateBatchCents(parseDecimal(total), n)
			require.NoError(t, err)
			sum := decimal.Zero
			for _, part := range parts {
				require.False(t, part.IsNegative())
				require.Equal(t, part.StringFixed(2), part.Truncate(2).StringFixed(2))
				sum = sum.Add(part)
			}
			require.True(t, sum.Equal(parseDecimal(total)))
		}
	}
	parts, err := AllocateBatchCents(parseDecimal("1.00"), 3)
	require.NoError(t, err)
	require.Equal(t, []string{"0.33", "0.33", "0.34"}, []string{parts[0].StringFixed(2), parts[1].StringFixed(2), parts[2].StringFixed(2)})
	receipt := "1.00"
	price := "30.00"
	p, err := normalize("redeem-batches", Payload{Count: 3, Credit: "10", ReceivedAmountCNY: &receipt, ExpectedTotal: &price, Currency: "CNY", ExpiresInDays: 7, Reason: "synthetic"})
	require.NoError(t, err)
	q := batchEstimate(p)
	require.Nil(t, q.EstimatedCostCNY)
	require.Nil(t, q.GrossMarginCNY)
	require.Nil(t, q.FaceValueCNY)
	require.False(t, q.LossWarning, "selling price variance is not supplier loss")
	require.Equal(t, "pending", q.Status)
	require.Equal(t, "30.00000000", q.FaceValueCredit)
	raw, err := json.Marshal(q)
	require.NoError(t, err)
	for _, field := range []string{"face_value_cny", "estimated_cost_cny", "gross_margin_cny"} {
		require.Contains(t, string(raw), `"`+field+`":null`)
	}
	require.Equal(t, "0.34", *q.Allocations[2].ReceivedAmountCNY)
	for _, days := range []int{-1, 3651} {
		_, err = normalize("redeem-batches", Payload{Count: 1, Credit: "1", ExpiresInDays: days, Reason: "test"})
		require.Error(t, err)
	}
	for _, value := range []string{"-1", "0.001", "NaN"} {
		_, err = normalize("redeem-batches", Payload{Count: 1, Credit: "1", ReceivedAmountCNY: &value, Reason: "test"})
		require.Error(t, err)
	}
	p.ReceivedAmountCNY = nil
	q = batchEstimate(p)
	require.Nil(t, q.ReceivedAmountCNY)
	require.Nil(t, q.Allocations[0].ReceivedAmountCNY)
	zero := "0.00"
	p.ReceivedAmountCNY = &zero
	q = batchEstimate(p)
	require.Equal(t, "0.00", *q.ReceivedAmountCNY)
	require.Equal(t, "0.00", *q.Allocations[0].ReceivedAmountCNY)
}
