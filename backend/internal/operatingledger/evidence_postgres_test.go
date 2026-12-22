//go:build integration

package operatingledger_test

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func evidenceFixture(t *testing.T) (*ledger.Store, int64, string, string, []string) {
	t.Helper()
	s := ledger.NewStore(pg)
	b := run(t, s, "redeem-batches", unique(t, "basis"), ledger.Payload{Count: 1, Credit: "3", Reason: "evidence fixture"})
	price := "0.01"
	sale := run(t, s, "sales", unique(t, "sale"), ledger.Payload{CodeIDs: b.CodeIDs, FinalTotal: &price, Amount: price, Currency: "CNY", ReceivedAt: "2023-12-01T00:00:00+08:00", Reason: "settled consideration", ExpectedVersions: b.Versions})
	u := user(t, "0")
	tx, e := pg.Begin()
	require.NoError(t, e)
	_, e = tx.Exec(`UPDATE redeem_codes SET status='used',used_by=$2,used_at=clock_timestamp() WHERE id=$1`, b.CodeIDs[0], u)
	require.NoError(t, e)
	_, e = tx.Exec(`UPDATE users SET balance=balance+3 WHERE id=$1`, u)
	require.NoError(t, e)
	require.NoError(t, tx.Commit())
	repo := repository.NewUsageBillingRepository(nil, pg)
	for i := 0; i < 3; i++ {
		r, e := repo.Apply(context.Background(), &service.UsageBillingCommand{UserID: u, APIKeyID: 930001, RequestID: unique(t, fmt.Sprint(i)), BalanceCost: 1})
		require.NoError(t, e)
		require.True(t, r.Applied)
	}
	_, e = s.ProcessWallet(context.Background(), u, 500)
	require.NoError(t, e)
	var lot string
	require.NoError(t, pg.QueryRow(`SELECT lot_id::text FROM operating_ledger_lots WHERE user_id=$1`, u).Scan(&lot))
	rows, e := pg.Query(`SELECT a.id::text FROM operating_ledger_allocations a JOIN operating_ledger_events e USING(event_id) WHERE e.user_id=$1 AND a.kind='consume' ORDER BY a.id`, u)
	require.NoError(t, e)
	var allocations []string
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		allocations = append(allocations, id)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	require.Len(t, allocations, 3)
	return s, u, lot, sale.ID, allocations
}
func incomePayload(lot, sale, lotVersion, saleVersion, amount string) ledger.Payload {
	return ledger.Payload{TargetID: lot, SaleID: sale, Kind: "sale", Amount: amount, Currency: "CNY", ExternalRef: "sale attestation", Reason: "verified final consideration", ExpectedVersions: map[string]string{"lot:" + lot: lotVersion, "sale:" + sale: saleVersion}}
}
func costPayload(allocation, procurement, av, pv, amount string) ledger.Payload {
	return ledger.Payload{TargetID: allocation, ProcurementID: procurement, Kind: "known", Amount: amount, Currency: "CNY", ExternalRef: "request cost evidence", Reason: "supplier invoice consumption", ExpectedVersions: map[string]string{"allocation:" + allocation: av, "procurement:" + procurement: pv}}
}
func TestPostgresEvidenceRestatementConservationAndUnknownZero(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s, u, lot, sale, allocations := evidenceFixture(t)
	// Before any evidence, zero defaults must not invent free consumption.
	var count int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_consumption_evidence WHERE user_id=$1 AND revenue IS NULL AND cost IS NULL`, u).Scan(&count))
	require.Equal(t, 3, count)
	inc := run(t, s, "income-evidence", unique(t, "income"), incomePayload(lot, sale, "1", "1", "0.01"))
	require.Equal(t, "2", inc.Versions["lot:"+lot])
	purchase := run(t, s, "procurements", unique(t, "purchase"), ledger.Payload{Supplier: "invoice supplier", Amount: "0.01", Currency: "CNY", PaidAt: "2023-12-01T00:00:00+08:00", ExternalRef: unique(t, "invoice"), Reason: "prepaid evidence"})
	run(t, s, "cost-evidence", unique(t, "cost"), costPayload(allocations[0], purchase.ID, "1", "1", "0.0010000000"))
	// An explicit known zero cost is known; an absent record is unknown.
	run(t, s, "cost-evidence", unique(t, "free-cost"), costPayload(allocations[1], purchase.ID, "1", "2", "0"))
	var sum, first, last string
	require.NoError(t, pg.QueryRow(`SELECT SUM(revenue)::text,MIN(revenue)::text,MAX(revenue)::text FROM operating_ledger_consumption_evidence WHERE user_id=$1`, u).Scan(&sum, &first, &last))
	require.Equal(t, "0.0100000000", sum)
	require.Equal(t, "0.0033333333", first)
	require.Equal(t, "0.0033333334", last)
	var zeroKnown bool
	require.NoError(t, pg.QueryRow(`SELECT cost=0 AND cost IS NOT NULL FROM operating_ledger_consumption_evidence WHERE id=$1`, allocations[1]).Scan(&zeroKnown))
	require.True(t, zeroKnown)
	// Event timestamps are immutable. Use their real calendar month for consumption;
	// the fixture receipt and prepaid cash belong to an earlier calendar month.
	var from, to string
	require.NoError(t, pg.QueryRow(`SELECT date_trunc('month',occurred_at AT TIME ZONE 'Asia/Shanghai') AT TIME ZONE 'Asia/Shanghai', (date_trunc('month',occurred_at AT TIME ZONE 'Asia/Shanghai')+interval '1 month') AT TIME ZONE 'Asia/Shanghai' FROM operating_ledger_events WHERE user_id=$1 LIMIT 1`, u).Scan(&from, &to))
	period, e := ledger.ParsePeriod(from, to, ledger.Timezone)
	require.NoError(t, e)
	original, e := s.Report(ctx, period)
	require.NoError(t, e)
	require.Equal(t, "known", original.EvidencedConsumption.PairedContribution.Status)
	require.False(t, original.EvidencedConsumption.Complete)
	require.Nil(t, original.KnownMargin.Amount)
	require.NotNil(t, original.EvidencedConsumption.Coverage["paired"].Ratio)
	// Correction is appended and historical report remains byte-for-byte values.
	correction := run(t, s, "income-evidence", unique(t, "correct"), incomePayload(lot, sale, "2", "2", "0.00"))
	require.Equal(t, "3", correction.Versions["lot:"+lot])
	var reversed string
	require.NoError(t, pg.QueryRow(`SELECT amount::text FROM operating_ledger_evidence_journal WHERE domain='income' AND reversal_of=$1`, inc.ID).Scan(&reversed))
	require.Equal(t, "-0.0100000000", reversed)
	restated, e := s.Report(ctx, period)
	require.NoError(t, e)
	require.NotEqual(t, original.ReportVersion, restated.ReportVersion)
	require.Equal(t, "0.01", decimal.RequireFromString(*original.EvidencedConsumption.Revenue.Amount).Sub(decimal.RequireFromString(*restated.EvidencedConsumption.Revenue.Amount)).String())
	saved, e := s.StoredReport(ctx, original.ReportVersion, period)
	require.NoError(t, e)
	require.Equal(t, original.EvidencedConsumption, saved.EvidencedConsumption)
	var revisions int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_income_evidence WHERE lot_id=$1`, lot).Scan(&revisions))
	require.Equal(t, 2, revisions)
	for _, table := range []string{"operating_ledger_income_evidence", "operating_ledger_cost_evidence", "operating_ledger_procurements", "operating_ledger_report_versions", "operating_ledger_evidence_journal"} {
		_, e = pg.Exec(`UPDATE ` + table + ` SET created_at=created_at`)
		require.Error(t, e, table)
	}
	// Remove knownness by an explicit revision; do not silently turn it into zero.
	run(t, s, "income-evidence", unique(t, "unknown"), ledger.Payload{TargetID: lot, Kind: "unknown", ExternalRef: "withdraw disputed evidence", Reason: "evidence under review", ExpectedVersions: map[string]string{"lot:" + lot: "3"}})
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_consumption_evidence WHERE user_id=$1 AND revenue IS NULL`, u).Scan(&count))
	require.Equal(t, 3, count)
	// Prepaid cash occurred in 2023. Its consumption is in the actual event month.
	old, e := ledger.ParsePeriod("2023-12-01T00:00:00+08:00", "2024-01-01T00:00:00+08:00", ledger.Timezone)
	require.NoError(t, e)
	oldReport, e := s.Report(ctx, old)
	require.NoError(t, e)
	require.Equal(t, "0.0100000000", oldReport.CashOut.Amount)
	require.Nil(t, oldReport.EvidencedConsumption.Cost.Amount)
}
func TestPostgresEvidenceConcurrentBudgetAndRollback(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s, _, lot, sale, allocations := evidenceFixture(t)
	purchase := run(t, s, "procurements", unique(t, "budget"), ledger.Payload{Supplier: "supplier", Amount: "1", Currency: "CNY", PaidAt: "2022-12-01T00:00:00Z", ExternalRef: unique(t, "invoice"), Reason: "budget"})
	previews := []*ledger.Preview{}
	for _, id := range allocations[:2] {
		v, e := s.Preview(ctx, "tester", "cost-evidence", costPayload(id, purchase.ID, "1", "1", "0.75"))
		require.NoError(t, e)
		previews = append(previews, v)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i, v := range previews {
		wg.Add(1)
		go func(i int, v *ledger.Preview) {
			defer wg.Done()
			_, e := s.Commit(ctx, "tester", "cost-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, fmt.Sprint(i))})
			errs <- e
		}(i, v)
	}
	wg.Wait()
	close(errs)
	success := 0
	for e := range errs {
		if e == nil {
			success++
		} else {
			var le *ledger.Error
			require.ErrorAs(t, e, &le)
			require.Equal(t, "LEDGER_VERSION_CONFLICT", le.Code)
		}
	}
	require.Equal(t, 1, success)
	// Retrying with fresh version cannot exceed the shared cash evidence budget.
	var usedID string
	require.NoError(t, pg.QueryRow(`SELECT allocation_id::text FROM operating_ledger_latest_cost WHERE procurement_id=$1`, purchase.ID).Scan(&usedID))
	other := allocations[0]
	if other == usedID {
		other = allocations[1]
	}
	v, e := s.Preview(ctx, "tester", "cost-evidence", costPayload(other, purchase.ID, "1", "2", "0.75"))
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "cost-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "over")})
	require.Error(t, e)
	// Audit failure rolls back the evidence and all object version changes.
	mustExec(t, `CREATE FUNCTION ledger_evidence_test_fail() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.reason='evidence rollback' THEN RAISE EXCEPTION 'failure';END IF;RETURN NEW;END $$`)
	mustExec(t, `CREATE TRIGGER ledger_evidence_test_failure BEFORE INSERT ON operating_ledger_audit FOR EACH ROW EXECUTE FUNCTION ledger_evidence_test_fail()`)
	p := incomePayload(lot, sale, "1", "1", "0.01")
	p.Reason = "evidence rollback"
	v, e = s.Preview(ctx, "tester", "income-evidence", p)
	require.NoError(t, e)
	key := unique(t, "retry")
	_, e = s.Commit(ctx, "tester", "income-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: key})
	require.Error(t, e)
	var n int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_income_evidence WHERE lot_id=$1`, lot).Scan(&n))
	require.Zero(t, n)
	mustExec(t, `DROP TRIGGER ledger_evidence_test_failure ON operating_ledger_audit`)
	mustExec(t, `DROP FUNCTION ledger_evidence_test_fail()`)
	r, e := s.Commit(ctx, "tester", "income-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: key})
	require.NoError(t, e)
	replay, e := s.Commit(ctx, "tester", "income-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: key})
	require.NoError(t, e)
	require.Equal(t, r, replay)
}
func TestPostgresEvidenceGiftAndHalfEven(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	s := ledger.NewStore(pg)
	u := user(t, "1")
	_, e := s.ProcessWallet(context.Background(), u, 500)
	require.NoError(t, e)
	var lot string
	require.NoError(t, pg.QueryRow(`SELECT lot_id::text FROM operating_ledger_lots WHERE user_id=$1`, u).Scan(&lot))
	run(t, s, "income-evidence", unique(t, "gift"), ledger.Payload{TargetID: lot, Kind: "gift", Amount: "0", Currency: "CNY", ExternalRef: "promotion approval", Reason: "explicit promotional credit", ExpectedVersions: map[string]string{"lot:" + lot: "1"}})
	// A free customer lot still incurs its one evidenced supplier cost.
	repo := repository.NewUsageBillingRepository(nil, pg)
	_, e = repo.Apply(context.Background(), &service.UsageBillingCommand{UserID: u, APIKeyID: 940001, RequestID: unique(t, "gift-usage"), BalanceCost: 1})
	require.NoError(t, e)
	_, e = s.ProcessWallet(context.Background(), u, 500)
	require.NoError(t, e)
	var allocation string
	require.NoError(t, pg.QueryRow(`SELECT a.id::text FROM operating_ledger_allocations a JOIN operating_ledger_events e USING(event_id) WHERE e.user_id=$1 AND a.kind='consume'`, u).Scan(&allocation))
	purchase := run(t, s, "procurements", unique(t, "gift-purchase"), ledger.Payload{Supplier: "supplier", Amount: "0.05", Currency: "CNY", PaidAt: "2021-12-01T00:00:00Z", ExternalRef: unique(t, "gift-invoice"), Reason: "gift supplier cost"})
	run(t, s, "cost-evidence", unique(t, "gift-cost"), costPayload(allocation, purchase.ID, "1", "1", "0.05"))
	var contribution string
	require.NoError(t, pg.QueryRow(`SELECT (revenue-cost)::text FROM operating_ledger_consumption_evidence WHERE id=$1`, allocation).Scan(&contribution))
	require.Equal(t, "-0.0500000000", contribution)
	var expenseCount int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_expenses WHERE reason='gift supplier cost'`).Scan(&expenseCount))
	require.Zero(t, expenseCount)
	// A historical opening cannot be reclassified as free new credit.
	mustExec(t, `ALTER TABLE users DISABLE TRIGGER operating_ledger_users_capture`)
	historical := user(t, "1")
	mustExec(t, `ALTER TABLE users ENABLE TRIGGER operating_ledger_users_capture`)
	mustExec(t, `UPDATE users SET balance=balance+1 WHERE id=$1`, historical)
	_, e = s.ProcessWallet(context.Background(), historical, 500)
	require.NoError(t, e)
	var opening string
	require.NoError(t, pg.QueryRow(`SELECT lot_id::text FROM operating_ledger_lots WHERE user_id=$1 AND source_kind='opening_unknown'`, historical).Scan(&opening))
	v, e := s.Preview(context.Background(), "tester", "income-evidence", ledger.Payload{TargetID: opening, Kind: "gift", Amount: "0", Currency: "CNY", ExternalRef: "invalid relabel", Reason: "attempt to change opening", ExpectedVersions: map[string]string{"lot:" + opening: "1"}})
	require.NoError(t, e)
	_, e = s.Commit(context.Background(), "tester", "income-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "opening")})
	require.Error(t, e)
	var rounded string
	for input, expected := range map[string]string{"0.00000000005": "0.0000000000", "0.00000000015": "0.0000000002", "-0.00000000005": "0.0000000000", "-0.00000000015": "-0.0000000002"} {
		require.NoError(t, pg.QueryRow(`SELECT operating_ledger_round10($1)::numeric(38,10)::text`, input).Scan(&rounded))
		require.Equal(t, expected, rounded)
	}
}

func TestPostgresEvidenceMigrationReapplyAndImageBinding(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	// Reapply the complete layering in order: 258 intentionally refines a view
	// created by 257. Reapplying only an earlier migration would downgrade it.
	var e error
	for i := 0; i < 2; i++ {
		for _, file := range []string{"257_operating_ledger_evidence.sql", "258_operating_ledger_amendments.sql", "259_operating_ledger_wallet_sources.sql"} {
			migration, err := os.ReadFile("../../migrations/" + file)
			require.NoError(t, err)
			_, e = pg.Exec(string(migration))
			require.NoError(t, e)
		}
	}
	s := ledger.NewStore(pg)
	u := user(t, "2")
	repo := repository.NewUsageBillingRepository(nil, pg)
	batch := unique(t, "image-proof")
	_, e = repo.ReserveBatchImageBalance(context.Background(), &service.BatchImageBalanceHoldCommand{UserID: u, APIKeyID: 950001, BatchID: batch, RequestID: service.BatchImageHoldRequestID(batch), HoldAmount: 2})
	require.NoError(t, e)
	_, e = repo.CaptureBatchImageBalance(context.Background(), &service.BatchImageBalanceHoldCommand{UserID: u, APIKeyID: 950001, BatchID: batch, RequestID: unique(t, "image-capture"), HoldAmount: 2, ActualAmount: 1})
	require.NoError(t, e)
	_, e = s.ProcessWallet(context.Background(), u, 500)
	require.NoError(t, e)
	var linked, total int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(a.billing_fact_id),COUNT(*) FROM operating_ledger_allocations a JOIN operating_ledger_events e USING(event_id) WHERE e.user_id=$1 AND a.kind='consume'`, u).Scan(&linked, &total))
	require.Equal(t, 1, total)
	require.Equal(t, total, linked)
	// The period predicate is half-open at the exact event timestamp.
	var at time.Time
	require.NoError(t, pg.QueryRow(`SELECT occurred_at FROM operating_ledger_consumption_evidence WHERE user_id=$1 LIMIT 1`, u).Scan(&at))
	before, e := ledger.ParsePeriod(at.Add(-time.Second).Format(time.RFC3339Nano), at.Format(time.RFC3339Nano), ledger.Timezone)
	require.NoError(t, e)
	after, e := ledger.ParsePeriod(at.Format(time.RFC3339Nano), at.Add(time.Second).Format(time.RFC3339Nano), ledger.Timezone)
	require.NoError(t, e)
	b, e := s.Report(context.Background(), before)
	require.NoError(t, e)
	a, e := s.Report(context.Background(), after)
	require.NoError(t, e)
	require.NotEqual(t, b.EvidencedConsumption.AllocationCount, a.EvidencedConsumption.AllocationCount)
}
