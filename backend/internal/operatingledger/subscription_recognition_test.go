package operatingledger

import (
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestSubscriptionElapsedRecognitionConservesAndRefundsDeferredFirst(t *testing.T) {
	at := func(s string) time.Time { v, e := time.Parse(time.RFC3339, s); require.NoError(t, e); return v }
	start, end := at("2026-12-16T00:00:00+08:00"), at("2027-01-15T00:00:00+08:00")
	jan := at("2027-01-01T00:00:00+08:00")
	a, _ := subscriptionRecognitionAt(start, end, decimal.NewFromInt(300), nil, jan)
	b, d := subscriptionRecognitionAt(start, end, decimal.NewFromInt(300), nil, end)
	require.Equal(t, "160.0000000000", a.StringFixed(10))
	require.True(t, b.Equal(decimal.NewFromInt(300)))
	require.True(t, d.IsZero())
	// 120 refund on Jan 1 consumes deferred 140, preserving already earned 160.
	events := []subscriptionRefund{{ID: "refund", At: jan, Book: decimal.NewFromInt(120)}}
	before, _ := subscriptionRecognitionAt(start, end, decimal.NewFromInt(300), events, jan)
	final, _ := subscriptionRecognitionAt(start, end, decimal.NewFromInt(300), events, end)
	require.True(t, before.Equal(a))
	require.Equal(t, "20.0000000000", final.Sub(a).StringFixed(10))
	// Refunding 200 consumes 140 deferred then reverses 60 previously earned.
	events[0].Book = decimal.NewFromInt(200)
	final, _ = subscriptionRecognitionAt(start, end, decimal.NewFromInt(300), events, end)
	require.Equal(t, "100.0000000000", final.StringFixed(10))
	parent := "refund"
	events = append(events, subscriptionRefund{ID: "reverse", At: end.Add(time.Hour), Book: decimal.NewFromInt(200), Reversal: &parent})
	final, _ = subscriptionRecognitionAt(start, end, decimal.NewFromInt(300), events, end.Add(2*time.Hour))
	require.Equal(t, "300.0000000000", final.StringFixed(10))
	// Uneven microsecond boundaries must telescope exactly, including a zero gift.
	prev := decimal.Zero
	sum := decimal.Zero
	for i := 1; i <= 30; i++ {
		cut := start.Add(time.Duration(i) * 24 * time.Hour)
		next, _ := subscriptionRecognitionAt(start, end, decimal.RequireFromString("0.01"), nil, cut)
		sum = sum.Add(next.Sub(prev))
		prev = next
	}
	require.Equal(t, "0.0100000000", sum.StringFixed(10))
	zero, _ := subscriptionRecognitionAt(start, end, decimal.Zero, nil, end)
	require.True(t, zero.IsZero())
}
