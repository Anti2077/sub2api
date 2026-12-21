//go:build integration

package operatingledger_test

import (
	"context"
	"encoding/json"
	"testing"

	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestPostgresProcurementOriginalCurrencyIsEvidenceNotAnotherCashEntry(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s, _, _, _, allocations := evidenceFixture(t)
	p := ledger.Payload{Supplier: "FX invoice supplier", Amount: "7.20", Currency: "CNY", PaidAt: "2020-12-01T00:00:00+08:00", ExternalRef: unique(t, "fx-invoice"), Reason: "bank settlement", OriginalAmount: "1", OriginalCurrency: "USD", ExchangeRate: "7.205", ExchangeRef: "test-bank-statement"}
	v, e := s.Preview(ctx, "tester", "procurements", p)
	require.NoError(t, e)
	key := unique(t, "fx-key")
	r, e := s.Commit(ctx, "tester", "procurements", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: key})
	require.NoError(t, e)
	replayed, e := s.Commit(ctx, "tester", "procurements", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: key})
	require.NoError(t, e)
	require.Equal(t, r, replayed)
	var n int
	var amount, rate, original, currency string
	require.NoError(t, pg.QueryRow(`SELECT fx.original_amount::text,fx.original_currency,fx.exchange_rate::text,p.amount::text FROM operating_ledger_procurements p JOIN operating_ledger_procurement_exchange fx ON fx.procurement_id=p.id WHERE p.id=$1`, r.ID).Scan(&original, &currency, &rate, &amount))
	require.Equal(t, "1.0000000000", original)
	require.Equal(t, "USD", currency)
	require.Equal(t, "7.205000000000000000", rate)
	require.Equal(t, "7.2000000000", amount)
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*),SUM(amount)::text FROM operating_ledger_cash WHERE target_type='procurement' AND target_id=$1`, r.ID).Scan(&n, &amount))
	require.Equal(t, 1, n)
	require.Equal(t, "7.2000000000", amount)
	page, e := s.List(ctx, "tester", "procurements", "procurement", r.ID, "")
	require.NoError(t, e)
	require.Len(t, page.Items, 1)
	var row map[string]any
	require.NoError(t, json.Unmarshal(page.Items[0], &row))
	require.Equal(t, "USD", row["original_currency"])
	require.Equal(t, "operator_attested_settlement", row["exchange_evidence_trust"])
	// A second valid FX proof with the same operation key conflicts, even if
	// the final CNY payment is unchanged. It cannot create another cash entry.
	p.ExchangeRate = "7.20"
	v2, e := s.Preview(ctx, "tester", "procurements", p)
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "procurements", ledger.CommitInput{PreviewToken: v2.Token, IdempotencyKey: key})
	var le *ledger.Error
	require.ErrorAs(t, e, &le)
	require.Equal(t, "LEDGER_IDEMPOTENCY_CONFLICT", le.Code)
	// Converted prepayment can fund one supplier-consumption assertion. A
	// partial cash refund reduces the remaining budget, without reconversion.
	cost := run(t, s, "cost-evidence", unique(t, "fx-cost"), costPayload(allocations[0], r.ID, "1", "1", "0.6"))
	require.NotEmpty(t, cost.ID)
	run(t, s, "adjustments", unique(t, "fx-refund"), ledger.Payload{TargetType: "procurement", TargetID: r.ID, Kind: "cash_refund", Amount: "1.20", Currency: "CNY", EffectiveAt: "2020-12-02T00:00:00+08:00", ExternalRef: unique(t, "refund-proof"), Reason: "partial supplier refund", ExpectedVersions: map[string]string{"procurement:" + r.ID: "2"}})
	require.NoError(t, pg.QueryRow(`SELECT amount-refunded_total FROM operating_ledger_procurement_balance WHERE id=$1`, r.ID).Scan(&amount))
	require.True(t, decimal.RequireFromString(amount).Equal(decimal.NewFromInt(6)))
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_expenses WHERE reason=$1`, p.Reason).Scan(&n))
	require.Zero(t, n)
	_, e = pg.Exec(`UPDATE operating_ledger_procurement_exchange SET exchange_rate=exchange_rate WHERE procurement_id=$1`, r.ID)
	require.Error(t, e)
}

func TestPostgresProcurementExchangeConstraintAndLegacyUnknownProof(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	legacy := run(t, s, "procurements", unique(t, "cny-only"), ledger.Payload{Supplier: "CNY only", Amount: "1", Currency: "CNY", PaidAt: "2020-12-01T00:00:00Z", ExternalRef: unique(t, "legacy"), Reason: "no historical FX evidence"})
	page, e := s.List(ctx, "tester", "procurements", "procurement", legacy.ID, "")
	require.NoError(t, e)
	require.Len(t, page.Items, 1)
	var row map[string]any
	require.NoError(t, json.Unmarshal(page.Items[0], &row))
	require.Nil(t, row["original_amount"])
	require.Nil(t, row["exchange_rate"])
	require.Equal(t, "no_original_currency_evidence", row["exchange_evidence_trust"])
	// DB constraints protect against incomplete or mismatching direct inserts,
	// rather than trusting preview validation alone.
	for _, values := range []struct{ original, rate, currency, ref any }{
		{"1", nil, "USD", "proof"},
		{nil, nil, "USD", nil},
		{"1", "0", "USD", "proof"},
		{"1", "7.2", "USD", "proof"},
		{"1", "7.2", "CNY", "proof"},
		{"1", "7.2", "USD", " "},
	} {
		_, e := pg.Exec(`INSERT INTO operating_ledger_procurement_exchange(procurement_id,original_amount,original_currency,exchange_rate,exchange_ref) VALUES($1,$2,$3,$4,$5)`, legacy.ID, values.original, values.currency, values.rate, values.ref)
		require.Error(t, e)
	}
	var down, up string
	require.NoError(t, pg.QueryRow(`SELECT operating_ledger_round2(7.205)::text,operating_ledger_round2(7.215)::text`).Scan(&down, &up))
	require.Equal(t, "7.20", down)
	require.Equal(t, "7.22", up)
}
