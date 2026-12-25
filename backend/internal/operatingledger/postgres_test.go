//go:build integration

package operatingledger_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"testing"
	"time"

	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

var pg *sql.DB

func TestMain(m *testing.M) {
	cleanup := func() {}
	dsn := os.Getenv("LEDGER_TEST_DSN")
	if dsn == "" {
		if exec.Command("docker", "info").Run() != nil {
			if os.Getenv("CI") != "" {
				fmt.Println("Docker required for ledger integration tests in CI")
				os.Exit(1)
			}
			os.Exit(m.Run())
		}
		container, err := tcpostgres.Run(context.Background(), "postgres:18.1-alpine3.23", tcpostgres.WithDatabase("operating_ledger_test"), tcpostgres.WithUsername("ledger"), tcpostgres.WithPassword("ledger-test-only"), tcpostgres.BasicWaitStrategies())
		if err != nil {
			panic(err)
		}
		dsn, err = container.ConnectionString(context.Background(), "sslmode=disable")
		if err != nil {
			panic(err)
		}
		// os.Exit below bypasses defer, so terminate explicitly after tests.
		cleanup = func() { _ = container.Terminate(context.Background()) }
	}
	var e error
	pg, e = sql.Open("postgres", dsn)
	if e != nil {
		panic(e)
	}
	var name string
	if e = pg.QueryRow(`SELECT current_database()`).Scan(&name); e != nil {
		panic(e)
	}
	if !regexp.MustCompile(`^operating_ledger_test(_[a-z0-9_]+)?$`).MatchString(name) {
		panic("dedicated operating_ledger_test or operating_ledger_test_<run> database required")
	}
	if e = repository.ApplyMigrations(context.Background(), pg); e != nil {
		panic(e)
	}
	if e = repository.ApplyMigrations(context.Background(), pg); e != nil {
		panic(e)
	}
	code := m.Run()
	_ = pg.Close()
	cleanup()
	os.Exit(code)
}
func run(t *testing.T, s *ledger.Store, op, key string, p ledger.Payload) *ledger.Result {
	t.Helper()
	v, e := s.Preview(context.Background(), "tester", op, p)
	require.NoError(t, e)
	r, e := s.Commit(context.Background(), "tester", op, ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: key})
	require.NoError(t, e)
	return r
}
func mustExec(t *testing.T, q string, args ...any) {
	t.Helper()
	_, e := pg.Exec(q, args...)
	require.NoError(t, e)
}

// Monthly HTTP now returns a retryable pending response for cold reads. The
// integration HTTP harness has no background app worker, so advance one
// durable queue item explicitly between requests to verify the user contract.
func requestMonthlyHTTP(t *testing.T, request func(string, string, string, any) (int, map[string]any), path, role string) (int, map[string]any) {
	t.Helper()
	for attempt := 0; attempt < 64; attempt++ {
		status, body := request("GET", path, role, nil)
		if status != 202 || body["reason"] != "LEDGER_REPORT_PENDING" {
			return status, body
		}
		worked, err := ledger.NewStore(pg).RefreshMonthly(context.Background())
		require.NoError(t, err)
		if !worked {
			t.Fatalf("monthly request stayed pending with no queued refresh: %s", path)
		}
	}
	t.Fatalf("monthly request remained pending after bounded refreshes: %s", path)
	return 0, nil
}
func unique(t *testing.T, suffix string) string {
	return t.Name() + suffix + fmt.Sprint(time.Now().UnixNano())
}
func TestPostgresAtomicBatchSalesExpensesAndMonth(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL requires LEDGER_TEST_DSN or Docker")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	expected := "10.00"
	r := run(t, s, "redeem-batches", unique(t, "batch"), ledger.Payload{Count: 3, Credit: "1.00000001", ExpectedTotal: &expected, Currency: "CNY", Reason: "test batch"})
	require.Len(t, r.CodeIDs, 3)
	var expectedSum string
	require.NoError(t, pg.QueryRow(`SELECT SUM(expected_price)::text FROM operating_ledger_code_items WHERE batch_id=$1`, r.ID).Scan(&expectedSum))
	require.Equal(t, "10.0000000000", expectedSum)
	var cash int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_cash WHERE target_id=$1`, r.ID).Scan(&cash))
	require.Zero(t, cash)
	final := "10.00"
	sale := run(t, s, "sales", unique(t, "sale"), ledger.Payload{CodeIDs: r.CodeIDs, FinalTotal: &final, Amount: "3.00", Currency: "CNY", ReceivedAt: "2026-12-31T23:59:59+08:00", Channel: "offline", Reason: "test partial", ExpectedVersions: r.Versions})
	receipt := run(t, s, "sales", unique(t, "receipt"), ledger.Payload{SaleID: sale.ID, Amount: "7.00", Currency: "CNY", ReceivedAt: "2027-01-01T00:00:00+08:00", Reason: "test remaining", ExpectedVersions: map[string]string{"sale:" + sale.ID: "1"}})
	require.Equal(t, "2", receipt.Versions["sale:"+sale.ID])
	var status string
	require.NoError(t, pg.QueryRow(`SELECT status FROM operating_ledger_sales WHERE id=$1`, sale.ID).Scan(&status))
	require.Equal(t, "settled", status)
	expense := run(t, s, "expenses", unique(t, "expense"), ledger.Payload{Amount: "2.00", Currency: "CNY", IncurredAt: "2026-12-31T23:59:59+08:00", Category: "test", Reason: "incurred in December"})
	payment := run(t, s, "expense-payments", unique(t, "payment"), ledger.Payload{TargetID: expense.ID, Amount: "1.00", Currency: "CNY", PaidAt: "2027-01-01T00:00:00+08:00", Reason: "paid January", ExpectedVersions: map[string]string{"expense:" + expense.ID: "1"}})
	require.Equal(t, "2", payment.Versions["expense:"+expense.ID])
	rev := run(t, s, "expense-reversals", unique(t, "reverse"), ledger.Payload{TargetID: expense.ID, EffectiveAt: "2027-01-01T00:00:01+08:00", Reason: "reverse expense only", ExpectedVersions: map[string]string{"expense:" + expense.ID: "2"}})
	require.NotEmpty(t, rev.ID)
	p, e := ledger.ParsePeriod("2026-12-01T00:00:00+08:00", "2027-01-01T00:00:00+08:00", ledger.Timezone)
	require.NoError(t, e)
	report, e := s.Report(ctx, p)
	require.NoError(t, e)
	require.Equal(t, "3.0000000000", report.CashIn.Amount)
	require.Equal(t, "2.0000000000", report.Expenses.Amount)
	require.Nil(t, report.KnownMargin.Amount)
	require.Equal(t, "unknown", report.KnownMargin.Status)
	require.False(t, report.Expenses.Complete)
	p, e = ledger.ParsePeriod("2027-01-01T00:00:00+08:00", "2027-02-01T00:00:00+08:00", ledger.Timezone)
	require.NoError(t, e)
	report, e = s.Report(ctx, p)
	require.NoError(t, e)
	require.Equal(t, "7.0000000000", report.CashIn.Amount)
	require.Equal(t, "1.0000000000", report.CashOut.Amount)
	require.Equal(t, "-2.0000000000", report.Expenses.Amount)
	for _, table := range []string{"operating_ledger_expenses", "operating_ledger_receipts", "operating_ledger_cash", "operating_ledger_audit"} {
		_, e = pg.Exec(`UPDATE ` + table + ` SET created_at=created_at`)
		require.Error(t, e, table)
	}
}
func TestPostgresIdempotencyVersionRollbackRetry(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL requires LEDGER_TEST_DSN or Docker")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	p := ledger.Payload{Amount: "1.00", Currency: "CNY", IncurredAt: "2025-01-01T00:00:00Z", Category: "test", Reason: "concurrent test"}
	v, e := s.Preview(ctx, "tester", "expenses", p)
	require.NoError(t, e)
	key := unique(t, "key")
	results := make(chan *ledger.Result, 8)
	errs := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, er := s.Commit(ctx, "tester", "expenses", ledger.CommitInput{v.Token, key})
			results <- r
			errs <- er
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for er := range errs {
		require.NoError(t, er)
	}
	var id string
	for r := range results {
		if id == "" {
			id = r.ID
		}
		require.Equal(t, id, r.ID)
	}
	p.Amount = "2.00"
	changed, e := s.Preview(ctx, "tester", "expenses", p)
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "expenses", ledger.CommitInput{changed.Token, key})
	var conflict *ledger.Error
	require.ErrorAs(t, e, &conflict)
	require.Equal(t, "LEDGER_IDEMPOTENCY_CONFLICT", conflict.Code)
	_, e = s.Commit(ctx, "other-actor", "expenses", ledger.CommitInput{v.Token, key})
	require.Error(t, e)
	mustExec(t, `UPDATE operating_ledger_previews SET expires_at=clock_timestamp()-interval '1 second' WHERE token=$1`, v.Token)
	again, e := s.Commit(ctx, "tester", "expenses", ledger.CommitInput{v.Token, key})
	require.NoError(t, e)
	require.Equal(t, id, again.ID)
	// Two different keys with one object version: exactly one full payment.
	pay := ledger.Payload{TargetID: id, Amount: "1.00", Currency: "CNY", PaidAt: "2025-01-02T00:00:00Z", Reason: "pay once", ExpectedVersions: map[string]string{"expense:" + id: "1"}}
	a, e := s.Preview(ctx, "tester", "expense-payments", pay)
	require.NoError(t, e)
	b, e := s.Preview(ctx, "tester", "expense-payments", pay)
	require.NoError(t, e)
	errs = make(chan error, 2)
	for i, token := range []string{a.Token, b.Token} {
		wg.Add(1)
		go func(i int, token string) {
			defer wg.Done()
			_, er := s.Commit(ctx, "tester", "expense-payments", ledger.CommitInput{token, fmt.Sprintf("%s%d", key, i)})
			errs <- er
		}(i, token)
	}
	wg.Wait()
	close(errs)
	success := 0
	for er := range errs {
		if er == nil {
			success++
		} else {
			require.ErrorAs(t, er, &conflict)
			require.Equal(t, "LEDGER_VERSION_CONFLICT", conflict.Code)
		}
	}
	require.Equal(t, 1, success)
	// Force failure after creating the expense and version, at immutable audit.
	mustExec(t, `CREATE FUNCTION ledger_test_fail() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.reason='forced rollback' THEN RAISE EXCEPTION 'test failure'; END IF;RETURN NEW; END $$`)
	mustExec(t, `CREATE TRIGGER ledger_test_failure BEFORE INSERT ON operating_ledger_audit FOR EACH ROW EXECUTE FUNCTION ledger_test_fail()`)
	p.Reason = "forced rollback"
	v, e = s.Preview(ctx, "tester", "expenses", p)
	require.NoError(t, e)
	key = unique(t, "retry")
	_, e = s.Commit(ctx, "tester", "expenses", ledger.CommitInput{v.Token, key})
	require.Error(t, e)
	var count int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_expenses WHERE reason='forced rollback'`).Scan(&count))
	require.Zero(t, count)
	raw, e := s.Operation(ctx, "tester", "expenses", key)
	require.NoError(t, e)
	require.JSONEq(t, `{"status":"not_found"}`, string(raw))
	mustExec(t, `DROP TRIGGER ledger_test_failure ON operating_ledger_audit`)
	mustExec(t, `DROP FUNCTION ledger_test_fail()`)
	_, e = s.Commit(ctx, "tester", "expenses", ledger.CommitInput{v.Token, key})
	require.NoError(t, e)
}
func user(t *testing.T, balance string) int64 {
	t.Helper()
	var id int64
	require.NoError(t, pg.QueryRow(`INSERT INTO users(email,password_hash,balance) VALUES($1,'test',$2) RETURNING id`, unique(t, "@example.test"), balance).Scan(&id))
	return id
}
func TestPostgresCaptureShadowFreezeReleaseAndFailure(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL requires LEDGER_TEST_DSN or Docker")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	id := user(t, "10.00000001")
	// Untagged credits are unknown sources, not invented sales income.
	mustExec(t, `UPDATE users SET balance=balance+5 WHERE id=$1`, id)
	repo := repository.NewUsageBillingRepository(nil, pg)
	hold := &service.BatchImageBalanceHoldCommand{UserID: id, APIKeyID: 900001, BatchID: "hold-A", RequestID: "hold-A-request", HoldAmount: 4}
	_, e := repo.ReserveBatchImageBalance(ctx, hold)
	require.NoError(t, e)
	// Interleaved later credit must not be released instead of the original lot.
	mustExec(t, `UPDATE users SET balance=balance+2 WHERE id=$1`, id)
	_, e = repo.CaptureBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{UserID: id, APIKeyID: 900001, BatchID: "hold-A", RequestID: "capture-A", HoldAmount: 4, ActualAmount: 1.12345678})
	require.NoError(t, e)
	n, e := s.ProcessWallet(ctx, id, 500)
	require.NoError(t, e)
	require.Greater(t, n, 0)
	n, e = s.ProcessWallet(ctx, id, 500)
	require.NoError(t, e)
	require.Zero(t, n)
	var available, frozen, consumed string
	require.NoError(t, pg.QueryRow(`SELECT SUM(available)::text,SUM(frozen)::text,SUM(consumed)::text FROM operating_ledger_lots WHERE user_id=$1`, id).Scan(&available, &frozen, &consumed))
	require.Equal(t, "15.8765432300", available)
	require.Equal(t, "0.0000000000", frozen)
	require.Equal(t, "1.1234567800", consumed)
	// On outbox failure the original wallet write and event_seq both roll back.
	mustExec(t, `CREATE FUNCTION ledger_event_test_fail() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.source->>'request_id'='fail-outbox' THEN RAISE EXCEPTION 'outbox unavailable'; END IF; RETURN NEW;END $$`)
	mustExec(t, `CREATE TRIGGER ledger_event_test_failure BEFORE INSERT ON operating_ledger_events FOR EACH ROW EXECUTE FUNCTION ledger_event_test_fail()`)
	cmd := &service.UsageBillingCommand{UserID: id, APIKeyID: 900001, RequestID: "fail-outbox", BalanceCost: 1}
	_, e = repo.Apply(ctx, cmd)
	require.Error(t, e)
	var balance string
	require.NoError(t, pg.QueryRow(`SELECT balance::text FROM users WHERE id=$1`, id).Scan(&balance))
	require.Equal(t, "15.87654323", balance)
	mustExec(t, `DROP TRIGGER ledger_event_test_failure ON operating_ledger_events`)
	mustExec(t, `DROP FUNCTION ledger_event_test_fail()`)
	result, e := repo.Apply(ctx, cmd)
	require.NoError(t, e)
	require.True(t, result.Applied)
	result, e = repo.Apply(ctx, cmd)
	require.NoError(t, e)
	require.False(t, result.Applied)
	_, e = repo.ApplyBatch(ctx, []*service.UsageBillingCommand{{UserID: id, APIKeyID: 900001, RequestID: "batch-one", BalanceCost: 1}, {UserID: id, APIKeyID: 900001, RequestID: "batch-two", BalanceCost: 2}})
	require.NoError(t, e)
	var source []byte
	require.NoError(t, pg.QueryRow(`SELECT source FROM operating_ledger_events WHERE user_id=$1 ORDER BY event_seq DESC LIMIT 1`, id).Scan(&source))
	var meta map[string]any
	require.NoError(t, json.Unmarshal(source, &meta))
	require.Equal(t, "usage_batch", meta["kind"])
	require.Len(t, meta["items"], 2)
	_, e = s.ProcessWallet(ctx, id, 500)
	require.NoError(t, e)
}
func TestPostgresZeroUnknownCursorAndTargetBinding(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL requires LEDGER_TEST_DSN or Docker")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	zero := "0.00"
	b := run(t, s, "redeem-batches", unique(t, "free"), ledger.Payload{Count: 1, Credit: "1", ExpectedTotal: &zero, Currency: "CNY", Reason: "explicit free expected only"})
	require.Len(t, b.CodeIDs, 1)
	p := ledger.Payload{Amount: "0", Currency: "CNY", IncurredAt: "2024-01-01T00:00:00Z", Category: "test", Reason: "explicit known zero"}
	v, e := s.Preview(ctx, "tester", "expenses", p)
	require.NoError(t, e)
	_, e = s.CommitTarget(ctx, "tester", "expenses", ledger.CommitInput{v.Token, unique(t, "mismatch")}, "wrong-target")
	require.Error(t, e)
	page, e := s.List(ctx, "tester", "audit", "", "", "")
	require.NoError(t, e)
	require.NotEmpty(t, page.Items)
	// Snapshot storage is tied to caller and filters, not an unsigned live offset.
	mustExec(t, `INSERT INTO operating_ledger_read_snapshots(token,actor,kind,filters,rows) SELECT '00000000-0000-4000-8000-000000000001','tester','audit',E'\x1f','[]'::jsonb`)
	_, e = s.List(ctx, "other", "audit", "", "", "eyJ0IjoiMDAwMDAwMDAtMDAwMC00MDAwLTgwMDAtMDAwMDAwMDAwMDAxIiwibyI6MH0")
	require.Error(t, e)
}
func TestPostgresAllMutationsSequenceAndOpeningImmutable(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL requires LEDGER_TEST_DSN or Docker")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	id := user(t, "1")
	const writers = 12
	errs := make(chan error, writers)
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := pg.Exec(`UPDATE users SET balance=balance+0.00000001 WHERE id=$1`, id)
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	var n, seq int64
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*),MAX(event_seq) FROM operating_ledger_events WHERE user_id=$1`, id).Scan(&n, &seq))
	require.Equal(t, int64(writers+1), n)
	require.Equal(t, n, seq)
	_, e := pg.Exec(`UPDATE operating_ledger_wallets SET opening_available=99 WHERE user_id=$1`, id)
	require.Error(t, e)
	tx, e := pg.Begin()
	require.NoError(t, e)
	_, e = tx.Exec(`UPDATE users SET balance=balance-1 WHERE id=$1`, id)
	require.NoError(t, e)
	require.NoError(t, tx.Rollback())
	var now int64
	require.NoError(t, pg.QueryRow(`SELECT event_seq FROM operating_ledger_wallets WHERE user_id=$1`, id).Scan(&now))
	require.Equal(t, seq, now)
	mustExec(t, `UPDATE users SET balance=balance-5 WHERE id=$1`, id)
	_, e = s.ProcessWallet(ctx, id, 500)
	require.NoError(t, e)
	var overdraft string
	require.NoError(t, pg.QueryRow(`SELECT overdraft::text FROM operating_ledger_reconciliation WHERE user_id=$1 ORDER BY event_id DESC LIMIT 1`, id).Scan(&overdraft))
	require.Equal(t, "3.9999998800", overdraft)
	mustExec(t, `UPDATE users SET balance=balance+6 WHERE id=$1`, id)
	_, e = s.ProcessWallet(ctx, id, 500)
	require.NoError(t, e)
	var repayment string
	require.NoError(t, pg.QueryRow(`SELECT credit::text FROM operating_ledger_allocations a JOIN operating_ledger_events e USING(event_id) WHERE e.user_id=$1 AND a.kind='overdraft_repayment'`, id).Scan(&repayment))
	require.Equal(t, overdraft, repayment)
}
func TestPostgresRedeemCapturedWithoutInventingReceipt(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL requires LEDGER_TEST_DSN or Docker")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	b := run(t, s, "redeem-batches", unique(t, "redeem"), ledger.Payload{Count: 1, Credit: "0.12345678", Reason: "unknown receipt"})
	id := user(t, "0")
	tx, e := pg.Begin()
	require.NoError(t, e)
	_, e = tx.Exec(`UPDATE redeem_codes SET status='used',used_by=$2,used_at=clock_timestamp() WHERE id=$1 AND status='unused'`, b.CodeIDs[0], id)
	require.NoError(t, e)
	_, e = tx.Exec(`UPDATE users SET balance=balance+0.12345678 WHERE id=$1`, id)
	require.NoError(t, e)
	require.NoError(t, tx.Commit())
	_, e = s.ProcessWallet(ctx, id, 500)
	require.NoError(t, e)
	var status, source, code string
	require.NoError(t, pg.QueryRow(`SELECT income_status,source_kind,code_id::text FROM operating_ledger_lots WHERE user_id=$1`, id).Scan(&status, &source, &code))
	require.Equal(t, "unknown", status)
	require.Equal(t, "redeem", source)
	require.Equal(t, b.CodeIDs[0], code)
	// A stale preview made before redemption cannot silently confirm new state.
	p := ledger.Payload{CodeIDs: b.CodeIDs, Amount: "0", Currency: "CNY", ReceivedAt: "2024-01-01T00:00:00Z", Reason: "stale preview", ExpectedVersions: map[string]string{"code:" + b.CodeIDs[0]: "1"}}
	_, e = s.Preview(ctx, "tester", "sales", p)
	require.Error(t, e)
}
func TestPostgresBatchRollbackAndSnapshotPaging(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL requires LEDGER_TEST_DSN or Docker")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	var before, after int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM redeem_codes`).Scan(&before))
	mustExec(t, `CREATE FUNCTION ledger_batch_test_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.item_order=1 THEN RAISE EXCEPTION 'test metadata failure'; END IF;RETURN NEW;END $$`)
	mustExec(t, `CREATE TRIGGER ledger_batch_test_failure BEFORE INSERT ON operating_ledger_code_items FOR EACH ROW EXECUTE FUNCTION ledger_batch_test_fail()`)
	p := ledger.Payload{Count: 3, Credit: "1", Reason: "all-or-nothing-batch"}
	v, e := s.Preview(ctx, "tester", "redeem-batches", p)
	require.NoError(t, e)
	key := unique(t, "atomic")
	_, e = s.Commit(ctx, "tester", "redeem-batches", ledger.CommitInput{v.Token, key})
	require.Error(t, e)
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM redeem_codes`).Scan(&after))
	require.Equal(t, before, after)
	mustExec(t, `DROP TRIGGER ledger_batch_test_failure ON operating_ledger_code_items`)
	mustExec(t, `DROP FUNCTION ledger_batch_test_fail()`)
	r, e := s.Commit(ctx, "tester", "redeem-batches", ledger.CommitInput{v.Token, key})
	require.NoError(t, e)
	require.Len(t, r.CodeIDs, 3)
	mustExec(t, `INSERT INTO operating_ledger_audit(actor,operation,target_id,reason,detail) SELECT 'tester','snapshot_test',i::text,'pagination test','{}'::jsonb FROM generate_series(1,51) i`)
	page, e := s.List(ctx, "tester", "audit", "snapshot_test", "", "")
	require.NoError(t, e)
	require.Len(t, page.Items, 50)
	require.NotNil(t, page.NextCursor)
	mustExec(t, `INSERT INTO operating_ledger_audit(actor,operation,target_id,reason,detail) VALUES('tester','snapshot_test','later','later commit','{}')`)
	next, e := s.List(ctx, "tester", "audit", "snapshot_test", "", *page.NextCursor)
	require.NoError(t, e)
	require.Len(t, next.Items, 1)
	require.Nil(t, next.NextCursor)
	require.Equal(t, page.AsOf, next.AsOf)
	_, e = s.List(ctx, "other-actor", "audit", "snapshot_test", "", *page.NextCursor)
	require.Error(t, e)
	_, e = s.List(ctx, "tester", "audit", "changed_filter", "", *page.NextCursor)
	require.Error(t, e)
}
func TestPostgresWorkerRollbackAndBenefitOnlyFacts(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL requires LEDGER_TEST_DSN or Docker")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	id := user(t, "2")
	repo := repository.NewUsageBillingRepository(nil, pg)
	r, e := repo.Apply(ctx, &service.UsageBillingCommand{UserID: id, APIKeyID: 910001, RequestID: unique(t, "zero")})
	require.NoError(t, e)
	require.True(t, r.Applied)
	var count int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_billing_facts WHERE user_id=$1 AND event_id IS NULL AND balance_charge=0`, id).Scan(&count))
	require.Equal(t, 1, count)
	_, e = s.ProcessWallet(ctx, id, 500)
	require.NoError(t, e)
	_, e = repo.ApplyBatch(ctx, []*service.UsageBillingCommand{{UserID: id, APIKeyID: 910001, RequestID: unique(t, "one"), BalanceCost: 0.00000001}, {UserID: id, APIKeyID: 910001, RequestID: unique(t, "two"), BalanceCost: 0.00000002}})
	require.NoError(t, e)
	var seq int64
	require.NoError(t, pg.QueryRow(`SELECT processed_seq FROM operating_ledger_wallets WHERE user_id=$1`, id).Scan(&seq))
	mustExec(t, `CREATE FUNCTION ledger_worker_test_fail() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.kind='consume' THEN RAISE EXCEPTION 'worker failure';END IF;RETURN NEW;END $$`)
	mustExec(t, `CREATE TRIGGER ledger_worker_test_failure BEFORE INSERT ON operating_ledger_allocations FOR EACH ROW EXECUTE FUNCTION ledger_worker_test_fail()`)
	_, e = s.ProcessWallet(ctx, id, 500)
	require.Error(t, e)
	var after int64
	require.NoError(t, pg.QueryRow(`SELECT processed_seq FROM operating_ledger_wallets WHERE user_id=$1`, id).Scan(&after))
	require.Equal(t, seq, after)
	mustExec(t, `DROP TRIGGER ledger_worker_test_failure ON operating_ledger_allocations`)
	mustExec(t, `DROP FUNCTION ledger_worker_test_fail()`)
	_, e = s.ProcessWallet(ctx, id, 500)
	require.NoError(t, e)
	var charge, allocated string
	require.NoError(t, pg.QueryRow(`SELECT SUM(balance_charge)::text FROM operating_ledger_billing_facts WHERE user_id=$1`, id).Scan(&charge))
	require.NoError(t, pg.QueryRow(`SELECT SUM(a.credit)::text FROM operating_ledger_allocations a JOIN operating_ledger_events e USING(event_id) WHERE e.user_id=$1 AND a.kind='consume'`, id).Scan(&allocated))
	require.Equal(t, "0.0000000300", charge)
	require.Equal(t, charge, allocated)
}
func TestPostgresImageReleaseReturnsOriginalLots(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL requires LEDGER_TEST_DSN or Docker")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	id := user(t, "5")
	repo := repository.NewUsageBillingRepository(nil, pg)
	batch := unique(t, "image")
	_, e := repo.ReserveBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{UserID: id, APIKeyID: 920001, BatchID: batch, RequestID: service.BatchImageHoldRequestID(batch), HoldAmount: 2})
	require.NoError(t, e)
	mustExec(t, `UPDATE users SET balance=balance+3 WHERE id=$1`, id)
	_, e = repo.ReleaseBatchImageBalance(ctx, &service.BatchImageBalanceHoldCommand{UserID: id, APIKeyID: 920001, BatchID: batch, RequestID: unique(t, "release"), HoldAmount: 2})
	require.NoError(t, e)
	_, e = s.ProcessWallet(ctx, id, 500)
	require.NoError(t, e)
	var available, frozen, consumed string
	require.NoError(t, pg.QueryRow(`SELECT available::text,frozen::text,consumed::text FROM operating_ledger_lots WHERE user_id=$1 ORDER BY event_seq LIMIT 1`, id).Scan(&available, &frozen, &consumed))
	require.Equal(t, "5.0000000000", available)
	require.Equal(t, "0.0000000000", frozen)
	require.Equal(t, "0.0000000000", consumed)
}
