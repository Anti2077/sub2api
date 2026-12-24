//go:build integration

package operatingledger_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	admin "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/server/routes"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPostgresFinanceFXLifecycle(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	// Synthetic immutable historical receipts/grants exercise policy arithmetic
	// in real PostgreSQL. Real payment-service capture is verified separately below.
	uid := user(t, "17")
	var orderID int64
	require.NoError(t, pg.QueryRow(`SELECT 700000000000+nextval('payment_orders_id_seq')`).Scan(&orderID))
	start := time.Date(2026, 10, 16, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))
	end := start.Add(30 * 24 * time.Hour)
	paidAt := start.Add(-time.Hour)
	mustExec(t, `INSERT INTO operating_ledger_payment_receipts(order_id,user_id,order_type,paid_amount,currency,credited_amount,bonus_credit,paid_at) VALUES($1,$2,'subscription',100,'USD',30,0,$3)`, orderID, uid, paidAt)
	mustExec(t, `INSERT INTO operating_ledger_subscription_grants(order_id,assignment_audit_id,user_id,group_id,subscription_id,term_status,grant_starts_at,grant_expires_at,term_snapshot,receipt_snapshot) VALUES($1::bigint,$1::bigint,$2::bigint,1,1,'recorded',$3,$4,'{}',jsonb_build_object('order_id',($1::bigint)::text,'wallet_id',($2::bigint)::text,'paid_amount','100','currency','USD'))`, orderID, uid, start, end)
	store := ledger.NewStore(pg)

	p, e := ledger.ParsePeriod(start.Format(time.RFC3339Nano), end.Add(time.Hour).Format(time.RFC3339Nano), ledger.Timezone)
	require.NoError(t, e)
	unknown, e := store.Report(ctx, p)
	require.NoError(t, e)
	require.Contains(t, unknown.Financial.BlockedReasons, "subscription_grant_or_cny_settlement_missing")
	settled := paidAt.Add(time.Minute)
	settlement := run(t, store, "subscription-settlements", unique(t, "settle"), ledger.Payload{TargetID: fmt.Sprint(orderID), OriginalAmount: "100", OriginalCurrency: "USD", Amount: "720", Currency: "CNY", FeeCNY: "2", PaidAt: settled.Format(time.RFC3339Nano), ExternalRef: unique(t, "bank-credit"), Reason: "actual gross 720 CNY, fee 2 separately evidenced"})
	refundAt := start.Add(16 * 24 * time.Hour)
	refundPayload := ledger.Payload{TargetID: settlement.ID, OriginalAmount: "40", Amount: "300", Currency: "CNY", FeeCNY: "2", EffectiveAt: refundAt.Format(time.RFC3339Nano), ExternalRef: unique(t, "bank-debit"), Reason: "actual partial USD refund, actual CNY debit", ExpectedVersions: map[string]string{"subscription-settlement:" + settlement.ID: "1"}}
	preview, e := store.Preview(ctx, "tester", "subscription-refunds", refundPayload)
	require.NoError(t, e)
	idempotency := unique(t, "refund")
	refund, e := store.Commit(ctx, "tester", "subscription-refunds", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: idempotency})
	require.NoError(t, e)
	replay, e := store.Commit(ctx, "tester", "subscription-refunds", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: idempotency})
	require.NoError(t, e)
	require.Equal(t, refund, replay)
	var wg sync.WaitGroup
	results := make(chan *ledger.Result, 4)
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := store.Commit(ctx, "tester", "subscription-refunds", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: idempotency})
			results <- v
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	for v := range results {
		require.Equal(t, refund, v)
	}
	var committedCount int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_subscription_refunds WHERE settlement_id=$1`, settlement.ID).Scan(&committedCount))
	require.Equal(t, 1, committedCount)

	var book, fx string
	require.NoError(t, pg.QueryRow(`SELECT book_cny::text,fx_loss_cny::text FROM operating_ledger_subscription_refunds WHERE id=$1`, refund.ID).Scan(&book, &fx))
	require.Equal(t, "288.0000000000", book)
	require.Equal(t, "12.0000000000", fx)
	report, e := store.Report(ctx, p)
	require.NoError(t, e)
	knownFinancial(t, report.Financial.SubscriptionRevenue.KnownSubtotal, "432.0000000000")
	knownFinancial(t, report.Financial.SubscriptionCash.RefundOut, "300.0000000000")
	knownFinancial(t, report.Financial.SubscriptionCash.FXLoss, "12.0000000000")
	knownFinancial(t, report.Financial.OperatingProfit.KnownSubtotal, "418.0000000000")
	require.Equal(t, "418.0000000000", financialEntrySum(t, store, report.ReportVersion, "operating_profit").StringFixed(10))
	split, e := ledger.ParsePeriod(start.Format(time.RFC3339Nano), refundAt.Format(time.RFC3339Nano), ledger.Timezone)
	require.NoError(t, e)
	first, e := store.Report(ctx, split)
	require.NoError(t, e)
	knownFinancial(t, first.Financial.SubscriptionRevenue.KnownSubtotal, "384.0000000000")
	split, e = ledger.ParsePeriod(refundAt.Format(time.RFC3339Nano), p.To.Format(time.RFC3339Nano), ledger.Timezone)
	require.NoError(t, e)
	second, e := store.Report(ctx, split)
	require.NoError(t, e)
	knownFinancial(t, second.Financial.SubscriptionRevenue.KnownSubtotal, "48.0000000000")
	// Same key with a different body conflicts even after its target version moved.
	changed := refundPayload
	changed.OriginalAmount = "1"
	changed.ExpectedVersions = map[string]string{"subscription-settlement:" + settlement.ID: "2"}
	changed.ExternalRef = unique(t, "different")
	v, e := store.Preview(ctx, "tester", "subscription-refunds", changed)
	require.NoError(t, e)
	_, e = store.Commit(ctx, "tester", "subscription-refunds", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: idempotency})
	require.ErrorContains(t, e, "LEDGER_IDEMPOTENCY_CONFLICT")
	over := changed
	over.OriginalAmount = "61"
	v, e = store.Preview(ctx, "tester", "subscription-refunds", over)
	require.NoError(t, e)
	_, e = store.Commit(ctx, "tester", "subscription-refunds", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "over")})
	require.Error(t, e)
	reverse := run(t, store, "subscription-refund-reversals", unique(t, "reverse"), ledger.Payload{TargetID: refund.ID, EffectiveAt: end.Add(time.Minute).Format(time.RFC3339Nano), ExternalRef: unique(t, "reversal-bank-credit"), Reason: "bank cancelled partial refund", ExpectedVersions: map[string]string{"subscription-refund:" + refund.ID: "1"}})
	require.NotEmpty(t, reverse.ID)
	restored, e := store.Report(ctx, p)
	require.NoError(t, e)
	knownFinancial(t, restored.Financial.SubscriptionRevenue.KnownSubtotal, "720.0000000000")
	knownFinancial(t, restored.Financial.SubscriptionCash.RefundOut, "0.0000000000")
	old, e := store.StoredReport(ctx, report.ReportVersion, p)
	require.NoError(t, e)
	require.Equal(t, report.Financial, old.Financial)

	run(t, store, "expenses", unique(t, "loss"), ledger.Payload{Amount: "800", Currency: "CNY", IncurredAt: start.Add(time.Hour).Format(time.RFC3339Nano), Category: "finance-fixture", Reason: "documented cost exceeding earned subscription income"})
	loss, e := store.Report(ctx, p)
	require.NoError(t, e)
	knownFinancial(t, loss.Financial.OperatingProfit.KnownSubtotal, "-80.0000000000")
	assertGrantWalletUnchanged(t, uid)
	for _, table := range []string{"subscription_settlements", "subscription_refunds"} {
		_, e = pg.Exec(`UPDATE operating_ledger_` + table + ` SET reason=reason`)
		require.Error(t, e)
	}
	// Foreign settlement does not consume or write procurement / cash rows.
	var count int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_cash WHERE target_id IN ($1,$2,$3)`, settlement.ID, refund.ID, reverse.ID).Scan(&count))
	require.Zero(t, count)
}

// A dedicated, newly migrated database proves successful cutover independently
// of the deliberately unknown historical sources created by other regressions.
func TestPostgresFinanceHTTPAndOpening(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	dsn := os.Getenv("LEDGER_TEST_DSN")
	if !strings.Contains(dsn, "dbname=") {
		t.Skip("dedicated DSN required for isolated opening database")
	}
	name := fmt.Sprintf("operating_ledger_test_cutover_%d", time.Now().UnixNano())
	_, e := pg.Exec(`CREATE DATABASE ` + name + ` TEMPLATE template0`)
	require.NoError(t, e)
	fields := strings.Fields(dsn)
	for i, v := range fields {
		if strings.HasPrefix(v, "dbname=") {
			fields[i] = "dbname=" + name
		}
	}
	db, e := sql.Open("postgres", strings.Join(fields, " "))
	require.NoError(t, e)
	defer func() { _ = db.Close() }()
	require.NoError(t, repository.ApplyMigrations(context.Background(), db))
	require.NoError(t, repository.ApplyMigrations(context.Background(), db))
	originalPG := pg
	pg = db
	defer func() { pg = originalPG }()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	auth := middleware.AdminAuthMiddleware(func(c *gin.Context) {
		role := c.GetHeader("X-Ledger-Test-Role")
		if role == "" {
			c.AbortWithStatus(401)
			return
		}
		permissions := []string{"ledger:read"}
		if role == "writer" {
			permissions = append(permissions, "ledger:finance", "ledger:runtime")
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 123})
		c.Set(string(middleware.ContextKeyUserRole), "admin")
		c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{KeyID: role, Policy: adminaccess.Policy{GlobalPermissions: permissions}}))
		c.Next()
	})
	h := &handler.Handlers{Admin: &handler.AdminHandlers{Account: &admin.AccountHandler{}, OperatingLedger: admin.NewOperatingLedgerHandler(db)}}
	routes.RegisterAdminRoutes(router.Group("/api/v1"), h, auth, middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() }), middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil)
	server := httptest.NewServer(router)
	defer server.Close()
	transcript := []map[string]any{}
	request := func(method, path, role string, body any) (int, map[string]any) {
		t.Helper()
		var b bytes.Buffer
		if body != nil {
			require.NoError(t, json.NewEncoder(&b).Encode(body))
		}
		req, e := http.NewRequest(method, server.URL+"/api/v1/admin/operating-ledger"+path, &b)
		require.NoError(t, e)
		req.Header.Set("X-Ledger-Test-Role", role)
		req.Header.Set("Content-Type", "application/json")
		res, e := server.Client().Do(req)
		require.NoError(t, e)
		defer func() { _ = res.Body.Close() }()
		var data map[string]any
		if res.StatusCode != 401 {
			require.NoError(t, json.NewDecoder(res.Body).Decode(&data))
			require.Equal(t, "no-store", res.Header.Get("Cache-Control"))
		}
		transcript = append(transcript, map[string]any{"method": method, "path": path, "role": role, "status": res.StatusCode, "response": data})
		return res.StatusCode, data
	}
	commit := func(op string, p ledger.Payload) map[string]any {
		t.Helper()
		status, data := request("POST", "/"+op+"/preview", "writer", p)
		require.Equal(t, 200, status)
		v := object(t, object(t, data["data"])["result"])
		status, data = request("POST", "/"+op, "writer", ledger.CommitInput{PreviewToken: v["preview_token"].(string), IdempotencyKey: unique(t, op)})
		require.Equal(t, 200, status)
		return object(t, object(t, data["data"])["result"])
	}
	opening := ledger.Payload{Kind: "initialize", OpeningAvailableCredit: "0", OpeningFrozenCredit: "0", OpeningDeferredCNY: "0", ExternalRef: "empty-opening-document", Reason: "explicit empty opening reconciliation", ExpectedVersions: map[string]string{"financial-cutover:1": "1"}}
	status, _ := request("POST", "/financial-cutover/preview", "reader", opening)
	require.Equal(t, 403, status)
	status, data := request("POST", "/financial-cutover/preview", "writer", opening)
	require.Equal(t, 200, status)
	token := object(t, object(t, data["data"])["result"])["preview_token"].(string)
	status, _ = request("POST", "/financial-cutover", "writer", ledger.CommitInput{PreviewToken: token, IdempotencyKey: unique(t, "inactive")})
	require.Equal(t, 422, status)
	commit("runtime", ledger.Payload{Kind: "activate", Reason: "activate projection independently", ExpectedVersions: map[string]string{"runtime:1": "1"}})
	bad := opening
	bad.OpeningAvailableCredit = "1"
	status, data = request("POST", "/financial-cutover/preview", "writer", bad)
	require.Equal(t, 200, status)
	token = object(t, object(t, data["data"])["result"])["preview_token"].(string)
	status, _ = request("POST", "/financial-cutover", "writer", ledger.CommitInput{PreviewToken: token, IdempotencyKey: unique(t, "mismatch")})
	require.Equal(t, 409, status)
	result := commit("financial-cutover", opening)
	require.NotEmpty(t, result["id"])
	status, data = request("GET", "/financial-cutover", "reader", nil)
	require.Equal(t, 200, status)
	require.Len(t, object(t, object(t, data["data"])["result"])["items"], 1)
	from := financialClock(t).Add(-time.Minute)
	to := from.Add(2 * time.Minute)
	path := fmt.Sprintf("/monthly?from=%s&to=%s&timezone=Asia%%2FShanghai", from.UTC().Format(time.RFC3339Nano), to.UTC().Format(time.RFC3339Nano))
	status, data = requestMonthlyHTTP(t, request, path, "reader")
	require.Equal(t, 200, status)
	financial := object(t, object(t, object(t, data["data"])["result"])["financial"])
	require.Equal(t, "active", object(t, financial["cutover"])["status"])
	require.Equal(t, true, object(t, financial["cutover"])["opening_reconciled"])
	require.Equal(t, false, financial["complete"])

	client, payments, uid, gid, _ := paidSubscriptionFixture(t)
	actualOrder := paidSubscriptionOrder(t, client, uid, gid, 7)
	require.NoError(t, payments.ExecuteSubscriptionFulfillment(context.Background(), actualOrder))
	settlement := commit("subscription-settlements", ledger.Payload{TargetID: fmt.Sprint(actualOrder), OriginalAmount: "210", OriginalCurrency: "CNY", Amount: "210", FeeCNY: "0", Currency: "CNY", PaidAt: financialClock(t).Format(time.RFC3339Nano), ExternalRef: unique(t, "actual-cny-credit"), Reason: "actual-service fixture settlement"})
	require.NotEmpty(t, settlement["id"])
	path = fmt.Sprintf("/monthly?from=%s&to=%s&timezone=Asia%%2FShanghai", from.UTC().Format(time.RFC3339Nano), time.Now().Add(60*24*time.Hour).UTC().Format(time.RFC3339Nano))
	status, data = requestMonthlyHTTP(t, request, path, "reader")
	require.Equal(t, 200, status)
	financial = object(t, object(t, object(t, data["data"])["result"])["financial"])
	subscription := object(t, financial["subscription_revenue"])
	require.Equal(t, "0.0000000000", object(t, subscription["known_subtotal"])["amount"], "future actual grant cannot accrue before service begins")

	require.Equal(t, "0.0000000000", object(t, object(t, financial["subscription_cash"])["refund_out"])["amount"])
	refund := commit("subscription-refunds", ledger.Payload{TargetID: settlement["id"].(string), OriginalAmount: "20", Amount: "20", FeeCNY: "0", Currency: "CNY", EffectiveAt: financialClock(t).Format(time.RFC3339Nano), ExternalRef: unique(t, "actual-refund-debit"), Reason: "actual service refund evidence", ExpectedVersions: map[string]string{"subscription-settlement:" + settlement["id"].(string): "1"}})
	status, data = request("GET", "/subscription-refunds?target_type=settlement&target_id="+settlement["id"].(string), "reader", nil)
	require.Equal(t, 200, status)
	require.Len(t, object(t, object(t, data["data"])["result"])["items"], 1)
	commit("subscription-refund-reversals", ledger.Payload{TargetID: refund["id"].(string), EffectiveAt: financialClock(t).Format(time.RFC3339Nano), ExternalRef: unique(t, "actual-refund-reversal"), Reason: "bank evidence cancellation", ExpectedVersions: map[string]string{"subscription-refund:" + refund["id"].(string): "1"}})
	status, data = request("GET", "/subscription-refunds", "reader", nil)
	require.Equal(t, 200, status)
	require.Len(t, object(t, object(t, data["data"])["result"])["items"], 2)
	assertGrantWalletUnchanged(t, uid)
	// Read permissions never imply the newly registered finance write permission.
	status, _ = request("POST", "/subscription-settlements/preview", "reader", map[string]any{})
	require.Equal(t, 403, status)
	status, _ = request("GET", "/subscription-settlements", "", nil)
	require.Equal(t, 401, status)
	if dir := os.Getenv("LEDGER_TEST_ARTIFACT_DIR"); dir != "" {
		require.NoError(t, os.MkdirAll(dir, 0755))
		raw, e := json.MarshalIndent(transcript, "", "  ")
		require.NoError(t, e)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "subscription-finance-http.json"), raw, 0644))
	}
}
