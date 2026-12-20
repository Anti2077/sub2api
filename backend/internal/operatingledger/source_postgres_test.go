//go:build integration

package operatingledger_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ledgercapture"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func sourceClient() *dbent.Client {
	return dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, pg)))
}
func paymentSourceFixture(t *testing.T, currency *string) (int64, int64, int64) {
	t.Helper()
	u := user(t, "0")
	var code, order int64
	rawCode := strings.ReplaceAll(uuid.NewString(), "-", "")
	require.NoError(t, pg.QueryRow(`INSERT INTO redeem_codes(code,type,value,status) VALUES($1,'balance',12,'unused') RETURNING id`, rawCode).Scan(&code))
	snapshot := `{}`
	if currency != nil {
		raw, e := json.Marshal(map[string]string{"currency": *currency})
		require.NoError(t, e)
		snapshot = string(raw)
	}
	require.NoError(t, pg.QueryRow(`INSERT INTO payment_orders(user_id,amount,pay_amount,bonus_amount,recharge_code,order_type,provider_snapshot,expires_at) VALUES($1,12,7.25,2,$2,'balance',$3,now()+interval '1 hour') RETURNING id`, u, rawCode, snapshot).Scan(&order))
	return u, code, order
}
func paySourceOrder(t *testing.T, order int64) {
	t.Helper()
	mustExec(t, `UPDATE payment_orders SET status='PAID',pay_amount=7.25,paid_at='2038-12-31T15:59:59Z' WHERE id=$1`, order)
	mustExec(t, `UPDATE payment_orders SET status='RECHARGING' WHERE id=$1`, order)
}
func redeemPaymentSource(t *testing.T, u, code, order int64) error {
	t.Helper()
	client := sourceClient()
	repo := repository.NewRedeemCodeRepository(client)
	users := repository.NewUserRepository(client, pg)
	svc := service.NewRedeemService(repo, users, nil, nil, nil, client, nil, nil)
	var rawCode string
	require.NoError(t, pg.QueryRow(`SELECT code FROM redeem_codes WHERE id=$1`, code).Scan(&rawCode))
	_, e := svc.Redeem(ledgercapture.WithPaymentOrder(context.Background(), order), u, rawCode)
	return e
}
func eventSource(t *testing.T, u int64) map[string]any {
	t.Helper()
	var raw []byte
	require.NoError(t, pg.QueryRow(`SELECT source FROM operating_ledger_events WHERE user_id=$1 ORDER BY event_seq DESC LIMIT 1`, u).Scan(&raw))
	var s map[string]any
	require.NoError(t, json.Unmarshal(raw, &s))
	return s
}
func TestPostgresPaymentSourceExactIdentityReceiptAndNoDuplicateSale(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	c := "cny"
	u, code, order := paymentSourceFixture(t, &c)
	paySourceOrder(t, order)
	// Later mutable order edits cannot rewrite observed payment evidence.
	mustExec(t, `UPDATE payment_orders SET pay_amount=8,provider_snapshot='{"currency":"USD"}' WHERE id=$1`, order)
	require.NoError(t, redeemPaymentSource(t, u, code, order))
	require.Error(t, redeemPaymentSource(t, u, code, order))
	src := eventSource(t, u)
	require.Equal(t, "payment", src["kind"])
	require.Equal(t, fmt.Sprint(order), src["order_id"])
	require.Equal(t, "7.2500000000", src["paid_amount"])
	require.Equal(t, "CNY", src["currency"])
	require.Equal(t, "10.0000000000", src["paid_credit"])
	require.Equal(t, "2.0000000000", src["bonus_credit"])
	var receipts, events int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_payment_receipts WHERE order_id=$1`, order).Scan(&receipts))
	require.Equal(t, 1, receipts)
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_events WHERE user_id=$1`, u).Scan(&events))
	require.Equal(t, 1, events)
	store := ledger.NewStore(pg)
	_, e := store.ProcessWallet(context.Background(), u, 500)
	require.NoError(t, e)
	var lot string
	require.NoError(t, pg.QueryRow(`SELECT lot_id::text FROM operating_ledger_lots WHERE user_id=$1 AND source_kind='payment'`, u).Scan(&lot))
	preview, e := store.Preview(context.Background(), "tester", "income-evidence", ledger.Payload{TargetID: lot, Kind: "gift", Amount: "0", Currency: "CNY", ExternalRef: "false-free", Reason: "must reject relabel", ExpectedVersions: map[string]string{"lot:" + lot: "1"}})
	require.NoError(t, e)
	_, e = store.Commit(context.Background(), "tester", "income-evidence", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: unique(t, "gift")})
	require.Error(t, e)
	var version string
	require.NoError(t, pg.QueryRow(`SELECT version::text FROM operating_ledger_versions WHERE target_type='code' AND target_id=$1`, fmt.Sprint(code)).Scan(&version))
	price := "7.25"
	v, e := store.Preview(context.Background(), "tester", "sales", ledger.Payload{CodeIDs: []string{fmt.Sprint(code)}, FinalTotal: &price, Amount: price, Currency: "CNY", ReceivedAt: "2038-12-31T23:59:59+08:00", Reason: "no duplicate offline receipt", ExpectedVersions: map[string]string{"code:" + fmt.Sprint(code): version}})
	require.NoError(t, e)
	_, e = store.Commit(context.Background(), "tester", "sales", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "sale")})
	require.Error(t, e)
	var sold int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_sale_items WHERE code_id=$1`, code).Scan(&sold))
	require.Zero(t, sold)
	page, e := store.List(context.Background(), "tester", "payment-receipts", "order", fmt.Sprint(order), "")
	require.NoError(t, e)
	require.Len(t, page.Items, 1)
	var row map[string]any
	require.NoError(t, json.Unmarshal(page.Items[0], &row))
	require.Nil(t, row["recognized_revenue"])
	require.Nil(t, row["cash_refund"])
}

func TestPostgresPaymentSourceUnverifiedAndNoInferredCurrency(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	u, code, order := paymentSourceFixture(t, nil)
	paySourceOrder(t, order)
	require.NoError(t, redeemPaymentSource(t, u, code, order))
	require.Nil(t, eventSource(t, u)["currency"])
	c := "USD"
	other, otherCode, otherOrder := paymentSourceFixture(t, &c)
	paySourceOrder(t, otherOrder)
	// Exact caller order does not match recipient/code. No time-window matching.
	require.NoError(t, redeemPaymentSource(t, other, otherCode, order))
	require.Equal(t, "payment_unverified", eventSource(t, other)["kind"])
	require.Equal(t, false, eventSource(t, other)["receipt_verified"])
	legacy, legacyCode, legacyOrder := paymentSourceFixture(t, &c)
	// Simulate an old order already paid before capture was installed.
	mustExec(t, `UPDATE payment_orders SET status='RECHARGING',paid_at=now() WHERE id=$1`, legacyOrder)
	require.NoError(t, redeemPaymentSource(t, legacy, legacyCode, legacyOrder))
	require.Equal(t, "payment_unverified", eventSource(t, legacy)["kind"])
	var n int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_payment_receipts WHERE order_id=$1`, legacyOrder).Scan(&n))
	require.Zero(t, n)
}

func TestPostgresPaymentReceiptTransactionRollbackAndReapply(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	c := "USD"
	_, _, order := paymentSourceFixture(t, &c)
	tx, e := pg.Begin()
	require.NoError(t, e)
	_, e = tx.Exec(`UPDATE payment_orders SET status='PAID',paid_at=now() WHERE id=$1`, order)
	require.NoError(t, e)
	require.NoError(t, tx.Rollback())
	var n int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_payment_receipts WHERE order_id=$1`, order).Scan(&n))
	require.Zero(t, n)
	paySourceOrder(t, order)
	for i := 0; i < 2; i++ {
		sql, e := os.ReadFile(filepath.Join("..", "..", "migrations", "259_operating_ledger_wallet_sources.sql"))
		require.NoError(t, e)
		mustExec(t, string(sql))
	}
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_payment_receipts WHERE order_id=$1`, order).Scan(&n))
	require.Equal(t, 1, n)
	_, e = pg.Exec(`UPDATE operating_ledger_payment_receipts SET paid_amount=0 WHERE order_id=$1`, order)
	require.Error(t, e)
	mustExec(t, `UPDATE payment_orders SET status='REFUND_PENDING' WHERE id=$1`, order)
	mustExec(t, `UPDATE payment_orders SET status='REFUNDED',refund_amount=12,refund_at=now() WHERE id=$1`, order)
	mustExec(t, `UPDATE payment_orders SET status=status WHERE id=$1`, order)
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_payment_states WHERE order_id=$1 AND status='REFUNDED'`, order).Scan(&n))
	require.Equal(t, 1, n)
	var paid string
	require.NoError(t, pg.QueryRow(`SELECT paid_amount::text FROM operating_ledger_payment_receipts WHERE order_id=$1`, order).Scan(&paid))
	require.Equal(t, "7.2500000000", paid)
}

func TestPostgresPromoServiceCaptureConcurrencyAndRollback(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	u := user(t, "0")
	client := sourceClient()
	promoRepo := repository.NewPromoCodeRepository(client)
	users := repository.NewUserRepository(client, pg)
	svc := service.NewPromoService(promoRepo, users, nil, client, nil)
	code := &service.PromoCode{Code: fmt.Sprintf("p%d", u), BonusAmount: 1.00000001, MaxUses: 10, Status: "active"}
	require.NoError(t, promoRepo.Create(ctx, code))
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- svc.ApplyPromoCode(ctx, u, code.Code) }()
	}
	wg.Wait()
	close(errs)
	successes := 0
	for e := range errs {
		if e == nil {
			successes++
		}
	}
	require.Equal(t, 1, successes)
	src := eventSource(t, u)
	require.Equal(t, "promo", src["kind"])
	require.Equal(t, fmt.Sprint(code.ID), src["source_id"])
	// A late usage-insert failure must roll back the already captured balance.
	other := user(t, "0")
	mustExec(t, `CREATE OR REPLACE FUNCTION ledger_test_reject_promo() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected promo usage failure'; END $$`)
	mustExec(t, `CREATE TRIGGER ledger_test_promo_failure BEFORE INSERT ON promo_code_usages FOR EACH ROW EXECUTE FUNCTION ledger_test_reject_promo()`)
	e := svc.ApplyPromoCode(ctx, other, code.Code)
	mustExec(t, `DROP TRIGGER ledger_test_promo_failure ON promo_code_usages`)
	require.Error(t, e)
	var n int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_events WHERE user_id=$1`, other).Scan(&n))
	require.Zero(t, n)
	require.NoError(t, svc.ApplyPromoCode(ctx, other, code.Code))
	require.Equal(t, "promo", eventSource(t, other)["kind"])
}

func TestPostgresSourceClearsNoopMismatchAndTransactionBoundary(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	u := user(t, "0")
	require.Error(t, ledgercapture.Set(ctx, ledgercapture.New("promo", u, "1")))
	client := sourceClient()
	tx, e := client.Tx(ctx)
	require.NoError(t, e)
	txCtx := dbent.NewTxContext(ctx, tx)
	require.NoError(t, ledgercapture.With(txCtx, ledgercapture.New("promo", u, "1"), func() error {
		_, e := tx.Client().ExecContext(txCtx, `UPDATE users SET balance=balance WHERE id=$1`, u)
		return e
	}))
	_, e = tx.Client().ExecContext(txCtx, `UPDATE users SET balance=balance+1 WHERE id=$1`, u)
	require.NoError(t, e)
	require.NoError(t, tx.Commit())
	require.Equal(t, "unknown", eventSource(t, u)["attribution"])
	tx, e = client.Tx(ctx)
	require.NoError(t, e)
	txCtx = dbent.NewTxContext(ctx, tx)
	require.NoError(t, ledgercapture.With(txCtx, ledgercapture.New("auth_first_bind", u+1000000, "oauth-test"), func() error {
		_, e := tx.Client().ExecContext(txCtx, `UPDATE users SET balance=balance+1 WHERE id=$1`, u)
		return e
	}))
	require.NoError(t, tx.Commit())
	require.Equal(t, "unknown", eventSource(t, u)["attribution"])
	mustExec(t, `UPDATE users SET balance=balance+1 WHERE id=$1`, u)
	require.Equal(t, "unknown", eventSource(t, u)["attribution"])
}

func TestPostgresAffiliateTransferCapturesOnceWithoutCash(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	u := user(t, "0")
	client := sourceClient()
	repo := repository.NewAffiliateRepository(client, pg)
	_, e := repo.EnsureUserAffiliate(ctx, u)
	require.NoError(t, e)
	mustExec(t, `UPDATE user_affiliates SET aff_quota=2.00000001 WHERE user_id=$1`, u)
	n, b, e := repo.TransferQuotaToBalance(ctx, u)
	require.NoError(t, e)
	require.InDelta(t, 2.00000001, n, 1e-10)
	require.Equal(t, n, b)
	_, _, e = repo.TransferQuotaToBalance(ctx, u)
	require.Error(t, e)
	src := eventSource(t, u)
	require.Equal(t, "affiliate_transfer", src["kind"])
	store := ledger.NewStore(pg)
	_, e = store.ProcessWallet(ctx, u, 500)
	require.NoError(t, e)
	var kind, status string
	require.NoError(t, pg.QueryRow(`SELECT source_kind,income_status FROM operating_ledger_lots WHERE user_id=$1`, u).Scan(&kind, &status))
	require.Equal(t, "affiliate_transfer", kind)
	require.Equal(t, "unknown", status)
}

func TestPostgresPaymentMonthRetainsNativeCurrencyUnknownAndSavedVersion(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	// Another month than all previous tests. Missing currency gets its own group.
	for _, currency := range []*string{nil, func() *string { s := "USD"; return &s }(), func() *string { s := "CNY"; return &s }()} {
		_, _, order := paymentSourceFixture(t, currency)
		mustExec(t, `UPDATE payment_orders SET status='PAID',pay_amount=1.25,paid_at='2040-01-31T15:59:59Z' WHERE id=$1`, order)
	}
	store := ledger.NewStore(pg)
	p, e := ledger.ParsePeriod("2040-01-01T00:00:00+08:00", "2040-02-01T00:00:00+08:00", ledger.Timezone)
	require.NoError(t, e)
	r, e := store.Report(context.Background(), p)
	require.NoError(t, e)
	require.Len(t, r.ProviderReceiptObservations, 3)
	for _, group := range r.ProviderReceiptObservations {
		require.Equal(t, "1.2500000000", group.PaidAmount)
		require.False(t, group.Complete)
	}
	require.Equal(t, "0.0000000000", r.CashIn.Amount)
	require.Nil(t, r.RecognizedRevenue.Amount)
	next, e := ledger.ParsePeriod("2040-02-01T00:00:00+08:00", "2040-03-01T00:00:00+08:00", ledger.Timezone)
	require.NoError(t, e)
	empty, e := store.Report(context.Background(), next)
	require.NoError(t, e)
	require.Empty(t, empty.ProviderReceiptObservations)
	saved, e := store.StoredReport(context.Background(), r.ReportVersion, p)
	require.NoError(t, e)
	require.Equal(t, r.ProviderReceiptObservations, saved.ProviderReceiptObservations)
}

func TestPostgresNativeIncomeBonusConservationRefundAndSnapshot(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	c := "CNY"
	u, code, order := paymentSourceFixture(t, &c)
	paySourceOrder(t, order)
	require.NoError(t, redeemPaymentSource(t, u, code, order))
	mustExec(t, `UPDATE payment_orders SET status='COMPLETED',completed_at=now() WHERE id=$1`, order)
	repo := repository.NewUsageBillingRepository(nil, pg)
	for i := 0; i < 3; i++ {
		_, e := repo.Apply(ctx, &service.UsageBillingCommand{UserID: u, APIKeyID: 930003, RequestID: unique(t, fmt.Sprint(i)), BalanceCost: 4})
		require.NoError(t, e)
	}
	store := ledger.NewStore(pg)
	_, e := store.ProcessWallet(ctx, u, 500)
	require.NoError(t, e)
	var revenue string
	require.NoError(t, pg.QueryRow(`SELECT SUM(revenue)::text FROM operating_ledger_consumption_evidence WHERE user_id=$1`, u).Scan(&revenue))
	require.Equal(t, "7.2500000000", revenue)
	var from, to string
	require.NoError(t, pg.QueryRow(`SELECT date_trunc('month',occurred_at AT TIME ZONE 'Asia/Shanghai') AT TIME ZONE 'Asia/Shanghai',(date_trunc('month',occurred_at AT TIME ZONE 'Asia/Shanghai')+interval '1 month') AT TIME ZONE 'Asia/Shanghai' FROM operating_ledger_events WHERE user_id=$1 LIMIT 1`, u).Scan(&from, &to))
	period, e := ledger.ParsePeriod(from, to, ledger.Timezone)
	require.NoError(t, e)
	original, e := store.Report(ctx, period)
	require.NoError(t, e)
	require.Nil(t, original.KnownMargin.Amount)
	var noCost int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_consumption_evidence WHERE user_id=$1 AND cost IS NULL`, u).Scan(&noCost))
	require.Equal(t, 3, noCost)
	purchase := run(t, store, "procurements", unique(t, "payment-cost"), ledger.Payload{Supplier: "native receipt supplier", Amount: "1.00", Currency: "CNY", PaidAt: "2042-01-01T00:00:00+08:00", ExternalRef: unique(t, "invoice"), Reason: "real prepaid evidence"})
	allocations, e := pg.Query(`SELECT a.id::text FROM operating_ledger_allocations a JOIN operating_ledger_events e USING(event_id) WHERE e.user_id=$1 AND a.kind='consume' ORDER BY a.id`, u)
	require.NoError(t, e)
	ids := []string{}
	for allocations.Next() {
		var id string
		require.NoError(t, allocations.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, allocations.Err())
	require.NoError(t, allocations.Close())
	require.Len(t, ids, 3)
	for i, id := range ids {
		run(t, store, "cost-evidence", unique(t, "payment-cost-evidence"), costPayload(id, purchase.ID, "1", fmt.Sprint(i+1), "0.2500000000"))
	}
	var contribution string
	require.NoError(t, pg.QueryRow(`SELECT SUM(revenue-cost)::text FROM operating_ledger_consumption_evidence WHERE user_id=$1`, u).Scan(&contribution))
	require.Equal(t, "6.5000000000", contribution, "bonus credits do not cause another cost deduction")
	// Refund states invalidate current recognition; the native receipt and the old
	// version remain unchanged. A credit-unit refund field is not cash proof.
	mustExec(t, `UPDATE payment_orders SET status='REFUND_PENDING',refund_amount=12 WHERE id=$1`, order)
	var unknown int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_consumption_evidence WHERE user_id=$1 AND revenue IS NULL`, u).Scan(&unknown))
	require.Equal(t, 3, unknown)
	saved, e := store.StoredReport(ctx, original.ReportVersion, period)
	require.NoError(t, e)
	require.Equal(t, original.EvidencedConsumption, saved.EvidencedConsumption)
	mustExec(t, `UPDATE payment_orders SET status='COMPLETED',refund_amount=0 WHERE id=$1`, order)
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_consumption_evidence WHERE user_id=$1 AND revenue IS NULL`, u).Scan(&unknown))
	require.Equal(t, 3, unknown, "refund lifecycle cannot silently restore pre-refund income")
}

func TestPostgresAutoGiftZeroUnknownCurrencyAndEvidenceOverride(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	client := sourceClient()
	u := user(t, "0")
	promoRepo := repository.NewPromoCodeRepository(client)
	promo := &service.PromoCode{Code: fmt.Sprintf("z%d", u), BonusAmount: 1, MaxUses: 10, Status: "active"}
	require.NoError(t, promoRepo.Create(ctx, promo))
	svc := service.NewPromoService(promoRepo, repository.NewUserRepository(client, pg), nil, client, nil)
	require.NoError(t, svc.ApplyPromoCode(ctx, u, promo.Code))
	repo := repository.NewUsageBillingRepository(nil, pg)
	_, e := repo.Apply(ctx, &service.UsageBillingCommand{UserID: u, APIKeyID: 930004, RequestID: unique(t, "gift-use"), BalanceCost: 1})
	require.NoError(t, e)
	store := ledger.NewStore(pg)
	_, e = store.ProcessWallet(ctx, u, 500)
	require.NoError(t, e)
	var zero bool
	require.NoError(t, pg.QueryRow(`SELECT revenue=0 AND cost IS NULL FROM operating_ledger_consumption_evidence WHERE user_id=$1`, u).Scan(&zero))
	require.True(t, zero)
	var lot string
	require.NoError(t, pg.QueryRow(`SELECT lot_id::text FROM operating_ledger_lots WHERE user_id=$1`, u).Scan(&lot))
	run(t, store, "income-evidence", unique(t, "unknown-override"), ledger.Payload{TargetID: lot, Kind: "unknown", ExternalRef: "grant requires review", Reason: "explicit unknown overrides application inference", ExpectedVersions: map[string]string{"lot:" + lot: "1"}})
	require.NoError(t, pg.QueryRow(`SELECT revenue IS NULL FROM operating_ledger_consumption_evidence WHERE user_id=$1`, u).Scan(&zero))
	require.True(t, zero)
	for _, currency := range []*string{nil, func() *string { s := "USD"; return &s }()} {
		wallet, code, order := paymentSourceFixture(t, currency)
		paySourceOrder(t, order)
		require.NoError(t, redeemPaymentSource(t, wallet, code, order))
		mustExec(t, `UPDATE payment_orders SET status='COMPLETED' WHERE id=$1`, order)
		_, e = repo.Apply(ctx, &service.UsageBillingCommand{UserID: wallet, APIKeyID: 930004, RequestID: unique(t, "fx-gap"), BalanceCost: 1})
		require.NoError(t, e)
		_, e = store.ProcessWallet(ctx, wallet, 500)
		require.NoError(t, e)
		require.NoError(t, pg.QueryRow(`SELECT revenue IS NULL FROM operating_ledger_consumption_evidence WHERE user_id=$1`, wallet).Scan(&zero))
		require.True(t, zero)
	}
}

func TestPostgresRepositorySourceTransactionsRefundReturnAndNoopError(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	u := user(t, "0")
	client := sourceClient()
	users := repository.NewUserRepository(client, pg)
	adminCtx := ledgercapture.ContextSource(ctx, ledgercapture.New("admin_balance", u, "add"))
	change, e := users.AdjustBalance(adminCtx, u, 5)
	require.NoError(t, e)
	require.Equal(t, float64(5), change.New)
	require.Equal(t, "admin_balance", eventSource(t, u)["kind"])
	type deductRepo interface {
		DeductAvailableBalance(context.Context, int64, float64) (float64, error)
	}
	deducted, e := users.(deductRepo).DeductAvailableBalance(ledgercapture.ContextSource(ctx, ledgercapture.New("payment_refund_debit", u, "123")), u, 2)
	require.NoError(t, e)
	require.Equal(t, float64(2), deducted)
	require.Equal(t, "payment_refund_debit", eventSource(t, u)["kind"])
	require.NoError(t, users.UpdateBalance(ledgercapture.ContextSource(ctx, ledgercapture.New("payment_refund_return", u, "123")), u, 2))
	require.Equal(t, "payment_refund_return", eventSource(t, u)["kind"])
	// Reuse an outer tx and roll back both source and wallet; no nested commit.
	tx, e := client.Tx(ctx)
	require.NoError(t, e)
	txCtx := dbent.NewTxContext(ctx, tx)
	_, e = users.SetBalance(ledgercapture.ContextSource(txCtx, ledgercapture.New("admin_balance", u, "set")), u, 9)
	require.NoError(t, e)
	require.NoError(t, tx.Rollback())
	var balance string
	require.NoError(t, pg.QueryRow(`SELECT balance::text FROM users WHERE id=$1`, u).Scan(&balance))
	require.Equal(t, "5.00000000", balance)
	// A business error that does not abort SQL still must clear the marker.
	tx, e = client.Tx(ctx)
	require.NoError(t, e)
	txCtx = dbent.NewTxContext(ctx, tx)
	_, e = users.AdjustBalance(ledgercapture.ContextSource(txCtx, ledgercapture.New("admin_balance", u, "subtract")), u, -10)
	require.Error(t, e)
	_, e = tx.Client().ExecContext(txCtx, `UPDATE users SET balance=balance+1 WHERE id=$1`, u)
	require.NoError(t, e)
	require.NoError(t, tx.Commit())
	require.Equal(t, "unknown", eventSource(t, u)["attribution"])
	store := ledger.NewStore(pg)
	_, e = store.ProcessWallet(ctx, u, 500)
	require.NoError(t, e)
	var known int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_resolved_income i JOIN operating_ledger_lots l USING(lot_id) WHERE l.user_id=$1 AND i.kind<>'unknown'`, u).Scan(&known))
	require.Zero(t, known)
}

func TestPostgresFirstBindGrantSourceAndDuplicatePaymentBecomeUnknown(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	client := sourceClient()
	u := user(t, "0")
	tx, e := client.Tx(ctx)
	require.NoError(t, e)
	txCtx := dbent.NewTxContext(ctx, tx)
	_, e = tx.Client().ExecContext(txCtx, `INSERT INTO user_provider_default_grants(user_id,provider_type,grant_reason) VALUES($1,'oidc','first_bind')`, u)
	require.NoError(t, e)
	require.NoError(t, ledgercapture.With(txCtx, ledgercapture.New("auth_first_bind", u, "oidc"), func() error {
		_, e := tx.Client().ExecContext(txCtx, `UPDATE users SET balance=balance+1 WHERE id=$1`, u)
		return e
	}))
	require.NoError(t, tx.Commit())
	store := ledger.NewStore(pg)
	_, e = store.ProcessWallet(ctx, u, 500)
	require.NoError(t, e)
	var free bool
	require.NoError(t, pg.QueryRow(`SELECT i.amount=0 FROM operating_ledger_resolved_income i JOIN operating_ledger_lots l USING(lot_id) WHERE l.user_id=$1`, u).Scan(&free))
	require.True(t, free)
	currency := "CNY"
	wallet, code, order := paymentSourceFixture(t, &currency)
	paySourceOrder(t, order)
	require.NoError(t, redeemPaymentSource(t, wallet, code, order))
	mustExec(t, `UPDATE payment_orders SET status='COMPLETED' WHERE id=$1`, order)
	_, e = store.ProcessWallet(ctx, wallet, 500)
	require.NoError(t, e)
	var count int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_source_income i JOIN operating_ledger_lots l USING(lot_id) WHERE l.user_id=$1`, wallet).Scan(&count))
	require.Equal(t, 1, count)
	// A damaged/reopened code must not create a second recognition basis.
	mustExec(t, `UPDATE redeem_codes SET status='unused',used_by=NULL,used_at=NULL WHERE id=$1`, code)
	mustExec(t, `UPDATE payment_orders SET status='RECHARGING' WHERE id=$1`, order)
	require.NoError(t, redeemPaymentSource(t, wallet, code, order))
	mustExec(t, `UPDATE payment_orders SET status='COMPLETED' WHERE id=$1`, order)
	_, e = store.ProcessWallet(ctx, wallet, 500)
	require.NoError(t, e)
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_source_income i JOIN operating_ledger_lots l USING(lot_id) WHERE l.user_id=$1`, wallet).Scan(&count))
	require.Zero(t, count)
}

func TestPostgresSourceListWithDerivedIncome(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	store, u, _, _, _ := evidenceFixture(t)
	for _, kind := range []string{"lots", "payment-receipts", "payment-states"} {
		page, e := store.List(context.Background(), "tester", kind, "", "", "")
		require.NoError(t, e, kind)
		require.NotNil(t, page)
	}
	page, e := store.List(context.Background(), "tester", "lots", "wallet", fmt.Sprint(u), "")
	require.NoError(t, e)
	require.NotEmpty(t, page.Items)
}
