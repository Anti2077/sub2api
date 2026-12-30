//go:build integration

package operatingledger_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	admin "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/server/routes"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// Real registered routes and PostgreSQL; identity is a deliberately explicit
// test double. This is HTTP/backend integration, not production auth or UI E2E.
func TestPostgresRegisteredHTTPWriteAndPermissions(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL requires LEDGER_TEST_DSN or Docker")
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery())
	auth := middleware.AdminAuthMiddleware(func(c *gin.Context) {
		p := adminaccess.Policy{}
		switch c.GetHeader("X-Ledger-Test-Role") {
		case "writer":
			p.GlobalPermissions = []string{"ledger:read", "ledger:batches", "ledger:sales", "ledger:code_delivery", "ledger:expense", "ledger:adjust", "ledger:shadow", "ledger:evidence"}
		case "runtime":
			p.GlobalPermissions = []string{"ledger:read", "ledger:runtime"}
		case "read":
			p.GlobalPermissions = []string{"ledger:read"}
		case "unrelated":
			p.GlobalPermissions = []string{"payment.read"}
		default:
			c.AbortWithStatus(401)
			return
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 123})
		c.Set(string(middleware.ContextKeyUserRole), "admin")
		c.Request = c.Request.WithContext(adminaccess.WithPrincipal(context.Background(), &adminaccess.Principal{KeyID: c.GetHeader("X-Ledger-Test-Role"), Policy: p}))
		c.Next()
	})
	h := &handler.Handlers{Admin: &handler.AdminHandlers{Account: &admin.AccountHandler{}, OperatingLedger: admin.NewOperatingLedgerHandler(pg)}}
	routes.RegisterAdminRoutes(r.Group("/api/v1"), h, auth, middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() }), middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil)
	server := httptest.NewServer(r)
	defer server.Close()
	base := server.URL + "/api/v1/admin/operating-ledger"
	transcript := []map[string]any{}
	request := func(method, path, role string, body any) (int, map[string]any) {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			require.NoError(t, json.NewEncoder(&buf).Encode(body))
		}
		req, e := http.NewRequest(method, base+path, &buf)
		require.NoError(t, e)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Ledger-Test-Role", role)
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
	for _, role := range []string{"read", "unrelated"} {
		for _, path := range []string{"/request-cost-evidence/preview", "/runtime/preview", "/procurements/preview", "/sale-amendments/preview", "/income-evidence/preview", "/cost-evidence/preview"} {
			status, _ := request("POST", path, role, map[string]any{})
			require.Equal(t, 403, status)
		}
		status, _ := request("POST", "/expenses/preview", role, map[string]any{})
		require.Equal(t, 403, status)
	}
	status, _ := request("GET", "/capabilities", "", nil)
	require.Equal(t, 401, status)
	status, _ = request("POST", "/runtime/preview", "writer", map[string]any{})
	require.Equal(t, 403, status)
	status, _ = request("POST", "/runtime/preview", "runtime", map[string]any{"kind": "activate", "reason": "test explicit runtime scope", "expected_versions": map[string]string{"runtime:1": "1"}})
	require.Equal(t, 200, status)
	status, readCaps := request("GET", "/capabilities", "read", nil)
	require.Equal(t, 200, status)
	readCapability := object(t, object(t, readCaps["data"])["capabilities"])
	require.Equal(t, []any{"ledger:read"}, readCapability["permissions"])
	require.Equal(t, true, readCapability["read_only"])
	readFeatures := object(t, readCapability["features"])
	require.Equal(t, false, readFeatures["sales"])
	require.Equal(t, false, readFeatures["sale_amendments"])
	require.Equal(t, false, readFeatures["procurement_refunds"])
	require.Equal(t, false, readFeatures["expenses"])
	require.Equal(t, false, readFeatures["operation_lookup"])
	require.Equal(t, true, readFeatures["recorded_monthly_subtotals"])
	status, _ = requestMonthlyHTTP(t, request, "/monthly?from=2024-01-01T00:00:00Z&to=2024-03-01T00:00:00Z", "read")
	require.Equal(t, 200, status)
	status, _ = request("POST", "/expenses/preview", "writer", map[string]any{"amount": 1.23, "currency": "CNY", "reason": "numeric float rejected"})
	require.Equal(t, 400, status)
	status, preview := request("POST", "/expenses/preview", "writer", map[string]any{"amount": "0.00", "currency": "CNY", "incurred_at": "2024-02-01T00:00:00+08:00", "category": "integration", "reason": "HTTP known zero"})
	require.Equal(t, 200, status)
	result := object(t, object(t, preview["data"])["result"])
	token, ok := result["preview_token"].(string)
	require.True(t, ok)
	key := unique(t, "http")
	status, committed := request("POST", "/expenses", "writer", map[string]any{"preview_token": token, "idempotency_key": key})
	require.Equal(t, 200, status)
	status, replayed := request("POST", "/expenses", "writer", map[string]any{"preview_token": token, "idempotency_key": key})
	require.Equal(t, 200, status)
	require.Equal(t, object(t, committed["data"])["result"], object(t, replayed["data"])["result"])
	status, _ = request("GET", "/operations/"+key+"?operation=expenses", "read", nil)
	require.Equal(t, 403, status)
	status, operation := request("GET", "/operations/"+key+"?operation=expenses", "writer", nil)
	require.Equal(t, 200, status)
	require.Equal(t, object(t, committed["data"])["result"], object(t, operation["data"])["result"])
	status, preview = request("POST", "/procurements/preview", "writer", map[string]any{"supplier": "test supplier", "amount": "0.00", "currency": "CNY", "paid_at": "2024-02-01T00:00:00+08:00", "external_ref": unique(t, "http-proof"), "reason": "explicit zero supplier cost"})
	require.Equal(t, 200, status)
	result = object(t, object(t, preview["data"])["result"])
	status, requestPurchase := request("POST", "/procurements", "writer", map[string]any{"preview_token": result["preview_token"], "idempotency_key": unique(t, "http-proof-key")})
	require.Equal(t, 200, status)
	status, caps := request("GET", "/capabilities", "writer", nil)
	require.Equal(t, 200, status)
	require.Equal(t, "0.2-write-1", object(t, object(t, caps["data"])["capabilities"])["schema_version"])
	for _, path := range []string{"/request-cost-evidence", "/request-cost-journal", "/request-facts", "/runtime", "/payment-receipts", "/payment-states", "/audit", "/expenses", "/sales", "/lots", "/pending", "/redeem-batches", "/codes", "/procurements", "/sale-amendments", "/consideration-journal", "/income-evidence", "/cost-evidence", "/consumption", "/requests/1/allocations", "/monthly?from=2024-01-01T00:00:00Z&to=2024-03-01T00:00:00Z"} {
		if path == "/lots" {
			_, listErr := ledger.NewStore(pg).List(context.Background(), "tester", "lots", "", "", "")
			require.NoError(t, listErr, "direct lots read before registered HTTP route")
		}
		if len(path) >= 8 && path[:8] == "/monthly" {
			status, _ = requestMonthlyHTTP(t, request, path, "writer")
		} else {
			status, _ = request("GET", path, "writer", nil)
		}
		require.Equal(t, 200, status, path)
	}
	for _, path := range []string{"/request-cost-evidence", "/request-cost-journal", "/request-facts", "/payment-receipts", "/payment-states"} {
		status, _ = request("GET", path, "read", nil)
		require.Equal(t, 200, status)
		status, _ = request("GET", path, "unrelated", nil)
		require.Equal(t, 403, status)
	}
	_, _, _, testSale, _ := evidenceFixture(t)
	status, preview = request("POST", "/sale-amendments/preview", "writer", amendPayload(testSale, "1", "0.02", unique(t, "HTTP-price")))
	require.Equal(t, 200, status)
	result = object(t, object(t, preview["data"])["result"])
	priceKey := unique(t, "HTTP-price-key")
	status, committed = request("POST", "/sale-amendments", "writer", ledger.CommitInput{PreviewToken: result["preview_token"].(string), IdempotencyKey: priceKey})
	require.Equal(t, 200, status)
	status, operation = request("GET", "/operations/"+priceKey+"?operation=sale-amendments", "writer", nil)
	require.Equal(t, 200, status)
	require.Equal(t, object(t, committed["data"])["result"], object(t, operation["data"])["result"])
	status, _ = request("GET", "/operations/"+priceKey+"?operation=sale-amendments", "read", nil)
	require.Equal(t, 403, status)
	costUser := user(t, "0")
	costFact := requestFact(t, costUser, "0", "1", "0")
	purchaseID := object(t, object(t, requestPurchase["data"])["result"])["id"].(string)
	status, preview = request("POST", "/request-cost-evidence/preview", "writer", requestCostPayload(costFact, purchaseID, "1", "1", "0"))
	require.Equal(t, 200, status)
	result = object(t, object(t, preview["data"])["result"])
	costKey := unique(t, "http-request-cost")
	commitInput := ledger.CommitInput{PreviewToken: result["preview_token"].(string), IdempotencyKey: costKey}
	status, committed = request("POST", "/request-cost-evidence", "writer", commitInput)
	require.Equal(t, 200, status)
	status, replayed = request("POST", "/request-cost-evidence", "writer", commitInput)
	require.Equal(t, 200, status)
	require.Equal(t, object(t, committed["data"])["result"], object(t, replayed["data"])["result"])
	status, operation = request("GET", "/operations/"+costKey+"?operation=request-cost-evidence", "writer", nil)
	require.Equal(t, 200, status)
	require.Equal(t, object(t, committed["data"])["result"], object(t, operation["data"])["result"])
	status, _ = request("GET", "/operations/"+costKey+"?operation=request-cost-evidence", "read", nil)
	require.Equal(t, 403, status)
	for _, role := range []string{"read", "unrelated"} {
		status, _ = request("POST", "/request-cost-evidence", role, commitInput)
		require.Equal(t, 403, status)
	}
	if out := os.Getenv("LEDGER_HTTP_ARTIFACT"); out != "" {
		require.NoError(t, os.MkdirAll(filepath.Dir(out), 0700))
		b, e := json.MarshalIndent(transcript, "", "  ")
		require.NoError(t, e)
		require.NoError(t, os.WriteFile(out, b, 0600))
	}
}

func object(t *testing.T, value any) map[string]any {
	t.Helper()
	v, ok := value.(map[string]any)
	require.True(t, ok)
	return v
}
