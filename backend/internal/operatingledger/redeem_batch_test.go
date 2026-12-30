package operatingledger

import (
	"encoding/json"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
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

func TestConfiguredBatchCostPolicy(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	valid := `{"unit_cost_cny":"0.55","credit_unit":"site_balance","source":"synthetic-only","version":"test-cost-v1","effective_at":"2026-12-27T16:00:00+08:00"}`
	policy, err := parseBatchCostPolicy(valid, now)
	require.NoError(t, err)
	require.Equal(t, "0.55000000", policy.UnitCostCNY)
	require.Equal(t, "2026-12-27T08:00:00Z", policy.EffectiveAt)
	for _, tc := range []struct {
		received string
		margin   string
		loss     bool
	}{{"20.00", "3.50", false}, {"1.00", "-15.50", true}, {"16.50", "0.00", false}, {"0.00", "-16.50", true}} {
		t.Run(tc.received, func(t *testing.T) {
			p := Payload{Count: 3, Credit: "10", ReceivedAmountCNY: &tc.received, BatchCostPolicy: policy}
			q := batchEstimate(p)
			require.Equal(t, "16.50", *q.EstimatedCostCNY)
			require.Equal(t, tc.margin, *q.GrossMarginCNY)
			require.Equal(t, tc.loss, q.LossWarning)
			require.Equal(t, "estimated", q.Status)
			sumCost, sumMargin := decimal.Zero, decimal.Zero
			for _, a := range q.Allocations {
				sumCost = sumCost.Add(parseDecimal(*a.EstimatedCostCNY))
				sumMargin = sumMargin.Add(parseDecimal(*a.GrossMarginCNY))
			}
			require.Equal(t, "16.50", sumCost.StringFixed(2))
			require.Equal(t, tc.margin, sumMargin.StringFixed(2))
			require.Nil(t, q.FaceValueCNY, "cost policy must not pretend site credits are CNY face value")
		})
	}
	q := batchEstimate(Payload{Count: 3, Credit: "10", BatchCostPolicy: policy})
	require.Equal(t, "16.50", *q.EstimatedCostCNY)
	require.Nil(t, q.GrossMarginCNY)
	require.False(t, q.LossWarning)
	require.Equal(t, "pending", q.Status)
	zero := *policy
	zero.UnitCostCNY = "0.00000000"
	received := "0.00"
	q = batchEstimate(Payload{Count: 3, Credit: "10", ReceivedAmountCNY: &received, BatchCostPolicy: &zero})
	require.Equal(t, "0.00", *q.EstimatedCostCNY)
	require.Equal(t, "0.00", *q.GrossMarginCNY)
	require.False(t, q.LossWarning)
	rounding := *policy
	rounding.UnitCostCNY = "0.5"
	q = batchEstimate(Payload{Count: 3, Credit: "0.01", ReceivedAmountCNY: &received, BatchCostPolicy: &rounding})
	require.Equal(t, "0.02", *q.EstimatedCostCNY)
	require.Equal(t, "0.02", *q.Allocations[2].EstimatedCostCNY)
	require.Equal(t, "0.00", *q.Allocations[0].EstimatedCostCNY)
	for _, raw := range []string{"", "   "} {
		p, e := parseBatchCostPolicy(raw, now)
		require.NoError(t, e)
		require.Nil(t, p)
	}
	for _, raw := range []string{`{}`, `null`, valid + ` {}`, strings.Replace(valid, `"0.55"`, `"-1"`, 1), strings.Replace(valid, `"0.55"`, `"0.123456789"`, 1), strings.Replace(valid, `site_balance`, `USD`, 1), strings.Replace(valid, `synthetic-only`, ``, 1), strings.Replace(valid, `test-cost-v1`, ``, 1), strings.Replace(valid, `2026-12-27T16:00:00+08:00`, `yesterday`, 1), strings.Replace(valid, `{`, `{"extra":1,`, 1)} {
		_, e := parseBatchCostPolicy(raw, now)
		require.Error(t, e, raw)
	}
	future := strings.Replace(valid, `2026-12-27T16:00:00+08:00`, `2027-01-01T00:00:00Z`, 1)
	p, e := parseBatchCostPolicy(future, now)
	require.NoError(t, e)
	require.Nil(t, p)
	_, err = normalize("redeem-batches", Payload{Count: 3, Credit: "10", Reason: "spoof", BatchCostPolicy: policy})
	require.Error(t, err)
}
