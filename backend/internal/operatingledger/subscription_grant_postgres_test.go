//go:build integration

package operatingledger_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	admin "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/server/routes"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func paidSubscriptionFixture(t *testing.T) (*dbent.Client, *service.PaymentService, int64, int64, time.Time) {
	t.Helper()
	client := sourceClient()
	uid := user(t, "17.00000000")
	var gid int64
	require.NoError(t, pg.QueryRow(`INSERT INTO groups(name,status,subscription_type) VALUES($1,'active','subscription') RETURNING id`, unique(t, "grant-group")).Scan(&gid))
	initial := time.Now().UTC().AddDate(0, 0, 10).Truncate(time.Microsecond)
	_, err := client.UserSubscription.Create().SetUserID(uid).SetGroupID(gid).
		SetStartsAt(initial.AddDate(0, 0, -30)).SetExpiresAt(initial).SetStatus(service.SubscriptionStatusActive).SetAssignedAt(time.Now()).Save(context.Background())
	require.NoError(t, err)
	groups := repository.NewGroupRepository(client, pg)
	subs := service.NewSubscriptionService(groups, repository.NewUserSubscriptionRepository(client), nil, client, nil)
	t.Cleanup(subs.Stop)
	payments := service.NewPaymentService(client, nil, nil, nil, subs, nil, repository.NewUserRepository(client, pg), groups, nil)
	return client, payments, uid, gid, initial
}

func paidSubscriptionOrder(t *testing.T, client *dbent.Client, uid, gid int64, days int) int64 {
	t.Helper()
	ctx := context.Background()
	key := fmt.Sprintf("grant-%d-%d", uid, time.Now().UnixNano())
	order, err := client.PaymentOrder.Create().SetUserID(uid).SetUserEmail("grant@example.test").SetUserName("grant-fixture").
		SetAmount(30).SetPayAmount(210).SetRechargeCode(key).SetOutTradeNo(key).
		SetPaymentType(payment.TypeAlipay).SetPaymentTradeNo(key).SetOrderType(payment.OrderTypeSubscription).
		SetSubscriptionGroupID(gid).SetSubscriptionDays(days).SetProviderSnapshot(map[string]any{"currency": "CNY"}).
		SetStatus(service.OrderStatusPending).SetExpiresAt(time.Now().Add(time.Hour)).SetClientIP("127.0.0.1").SetSrcHost("example.test").Save(ctx)
	require.NoError(t, err)
	_, err = client.PaymentOrder.UpdateOneID(order.ID).SetStatus(service.OrderStatusPaid).SetPaidAt(time.Now()).Save(ctx)
	require.NoError(t, err)
	return order.ID
}

func assertGrantWalletUnchanged(t *testing.T, uid int64) {
	t.Helper()
	var balance, frozen string
	require.NoError(t, pg.QueryRow(`SELECT balance::text,frozen_balance::text FROM users WHERE id=$1`, uid).Scan(&balance, &frozen))
	require.Equal(t, "17.00000000", balance)
	require.Equal(t, "0.00000000", frozen)
}

func TestPostgresSubscriptionGrantConcurrentRenewalsAndReceiptReadback(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	client, payments, uid, gid, initial := paidSubscriptionFixture(t)
	a, b := paidSubscriptionOrder(t, client, uid, gid, 7), paidSubscriptionOrder(t, client, uid, gid, 11)
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, id := range []int64{a, b} {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			<-start
			errs <- payments.ExecuteSubscriptionFulfillment(context.Background(), id)
		}(id)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	var expiry time.Time
	require.NoError(t, pg.QueryRow(`SELECT expires_at FROM user_subscriptions WHERE user_id=$1 AND group_id=$2`, uid, gid).Scan(&expiry))
	require.True(t, expiry.Equal(initial.AddDate(0, 0, 18)))
	rows, err := pg.Query(`SELECT grant_starts_at,grant_expires_at FROM operating_ledger_subscription_grants WHERE order_id IN ($1,$2) ORDER BY grant_starts_at`, a, b)
	require.NoError(t, err)
	var intervals [][2]time.Time
	for rows.Next() {
		var interval [2]time.Time
		require.NoError(t, rows.Scan(&interval[0], &interval[1]))
		intervals = append(intervals, interval)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	require.Len(t, intervals, 2)
	require.True(t, intervals[0][0].Equal(initial))
	require.True(t, intervals[0][1].Equal(intervals[1][0]), "no overlapping or missing paid grant intervals")
	require.True(t, intervals[1][1].Equal(expiry))
	store := ledger.NewStore(pg)
	page, err := store.List(context.Background(), "tester", "payment-receipts", "order", fmt.Sprint(a), "")
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(page.Items[0], &receipt))
	grant := receipt["subscription_grant"].(map[string]any)
	require.Equal(t, "recorded", grant["term_status"])
	require.Equal(t, "210.0000000000", grant["receipt_snapshot"].(map[string]any)["paid_amount"])
	require.Nil(t, grant["recognized_revenue"], "source capture does not invent income policy")
	require.NoError(t, payments.ExecuteSubscriptionFulfillment(context.Background(), a))
	var count int
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM operating_ledger_subscription_grants WHERE order_id IN ($1,$2)`, a, b).Scan(&count))
	require.Equal(t, 2, count)
	assertGrantWalletUnchanged(t, uid)
	subscriptionGrantHTTPReadback(t, a)
}

// Registered HTTP routes and PostgreSQL with explicit identity test doubles;
// this is not native login, browser rendering or production authorization.
func subscriptionGrantHTTPReadback(t *testing.T, order int64) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	auth := middleware.AdminAuthMiddleware(func(c *gin.Context) {
		role := c.GetHeader("X-Ledger-Test-Role")
		if role == "" {
			c.AbortWithStatus(401)
			return
		}
		permissions := []string{"payment.read"}
		if role == "reader" {
			permissions = []string{"ledger:read"}
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 123})
		c.Set(string(middleware.ContextKeyUserRole), "admin")
		c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{KeyID: role, Policy: adminaccess.Policy{GlobalPermissions: permissions}}))
		c.Next()
	})
	h := &handler.Handlers{Admin: &handler.AdminHandlers{Account: &admin.AccountHandler{}, OperatingLedger: admin.NewOperatingLedgerHandler(pg)}}
	routes.RegisterAdminRoutes(router.Group("/api/v1"), h, auth, middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() }), middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil)
	server := httptest.NewServer(router)
	defer server.Close()
	transcript := []map[string]any{}
	for _, role := range []string{"reader", "unrelated", ""} {
		url := fmt.Sprintf("%s/api/v1/admin/operating-ledger/payment-receipts?target_type=order&target_id=%d", server.URL, order)
		req, err := http.NewRequest("GET", url, nil)
		require.NoError(t, err)
		req.Header.Set("X-Ledger-Test-Role", role)
		res, err := server.Client().Do(req)
		require.NoError(t, err)
		var data map[string]any
		if res.StatusCode != 401 {
			require.NoError(t, json.NewDecoder(res.Body).Decode(&data))
		}
		require.NoError(t, res.Body.Close())
		transcript = append(transcript, map[string]any{"role": role, "status": res.StatusCode, "response": data})
		switch role {
		case "reader":
			require.Equal(t, 200, res.StatusCode)
			result := object(t, object(t, data["data"])["result"])
			items, ok := result["items"].([]any)
			require.True(t, ok, "registered ledger list response must contain result.items")
			require.Len(t, items, 1)
			item := object(t, items[0])
			grant := object(t, item["subscription_grant"])
			require.Equal(t, "recorded", grant["term_status"])
			require.Nil(t, item["recognized_revenue"])
			require.Nil(t, grant["recognized_revenue"])
		case "unrelated":
			require.Equal(t, 403, res.StatusCode)
		default:
			require.Equal(t, 401, res.StatusCode)
		}
	}
	if dir := os.Getenv("LEDGER_TEST_ARTIFACT_DIR"); dir != "" {
		require.NoError(t, os.MkdirAll(dir, 0700))
		raw, err := json.MarshalIndent(transcript, "", "  ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "subscription-grant-http.json"), raw, 0600))
	}
}

func TestPostgresSubscriptionGrantCaptureFailureRollsBackThenRetries(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	client, payments, uid, gid, initial := paidSubscriptionFixture(t)
	id := paidSubscriptionOrder(t, client, uid, gid, 7)
	// Test-only trigger rejects exactly this order after the source INSERT.
	function := fmt.Sprintf("ledger_test_reject_grant_%d", id)
	trigger := function
	_, err := pg.Exec(fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.order_id=%d THEN RAISE EXCEPTION 'test-only grant source failure'; END IF; RETURN NULL; END $$; CREATE TRIGGER %s AFTER INSERT ON operating_ledger_subscription_grants FOR EACH ROW EXECUTE FUNCTION %s()`, function, id, trigger, function))
	require.NoError(t, err)
	cleanup := func() {
		_, _ = pg.Exec(fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON operating_ledger_subscription_grants; DROP FUNCTION IF EXISTS %s()`, trigger, function))
	}
	t.Cleanup(cleanup)
	err = payments.ExecuteSubscriptionFulfillment(context.Background(), id)
	require.ErrorContains(t, err, "test-only grant source failure")
	var expiry time.Time
	var sources, audits int
	require.NoError(t, pg.QueryRow(`SELECT expires_at FROM user_subscriptions WHERE user_id=$1 AND group_id=$2`, uid, gid).Scan(&expiry))
	require.True(t, expiry.Equal(initial))
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM operating_ledger_subscription_grants WHERE order_id=$1`, id).Scan(&sources))
	require.Zero(t, sources)
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM payment_audit_logs WHERE order_id=$1 AND action='SUBSCRIPTION_ASSIGNED'`, fmt.Sprint(id)).Scan(&audits))
	require.Zero(t, audits)
	cleanup()
	require.NoError(t, payments.ExecuteSubscriptionFulfillment(context.Background(), id))
	require.NoError(t, pg.QueryRow(`SELECT expires_at FROM user_subscriptions WHERE user_id=$1 AND group_id=$2`, uid, gid).Scan(&expiry))
	require.True(t, expiry.Equal(initial.AddDate(0, 0, 7)))
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM operating_ledger_subscription_grants WHERE order_id=$1`, id).Scan(&sources))
	require.Equal(t, 1, sources)
	assertGrantWalletUnchanged(t, uid)
}

func TestPostgresSubscriptionGrantSourceSurvivesAuditAndOrderEdits(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	client, payments, uid, gid, _ := paidSubscriptionFixture(t)
	id := paidSubscriptionOrder(t, client, uid, gid, 5)
	require.NoError(t, payments.ExecuteSubscriptionFulfillment(context.Background(), id))
	var before, after []byte
	require.NoError(t, pg.QueryRow(`SELECT to_jsonb(g) FROM operating_ledger_subscription_grants g WHERE order_id=$1`, id).Scan(&before))
	mustExec(t, `UPDATE payment_audit_logs SET detail='{}' WHERE order_id=$1 AND action='SUBSCRIPTION_ASSIGNED'`, fmt.Sprint(id))
	mustExec(t, `UPDATE payment_orders SET pay_amount=999,provider_snapshot='{"currency":"USD"}' WHERE id=$1`, id)
	require.NoError(t, pg.QueryRow(`SELECT to_jsonb(g) FROM operating_ledger_subscription_grants g WHERE order_id=$1`, id).Scan(&after))
	require.JSONEq(t, string(before), string(after))
	_, err := pg.Exec(`UPDATE operating_ledger_subscription_grants SET term_status='unknown' WHERE order_id=$1`, id)
	require.Error(t, err)
	_, err = pg.Exec(`DELETE FROM operating_ledger_subscription_grants WHERE order_id=$1`, id)
	require.Error(t, err)
	_, err = pg.Exec(`TRUNCATE operating_ledger_subscription_grants`)
	require.Error(t, err)
	assertGrantWalletUnchanged(t, uid)
}
