//go:build integration

package operatingledger_test

import (
	"bytes"
	"context"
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
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/server/routes"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPostgresCostV03BatchHTTP(t *testing.T) {
	if pg == nil {
		t.Skip("dedicated PostgreSQL required")
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery())
	auth := middleware.AdminAuthMiddleware(func(c *gin.Context) {
		permissions := []string{"ledger:read", "ledger:batches", "ledger:sales", "ledger:code_delivery"}
		role := c.GetHeader("X-Synthetic-Role")
		switch role {
		case "writer", "other":
		case "no-delivery":
			permissions = permissions[:3]
		case "no-sales":
			permissions = []string{"ledger:read", "ledger:batches", "ledger:code_delivery"}
		case "reader":
			permissions = permissions[:1]
		default:
			c.AbortWithStatus(401)
			return
		}
		actor := "costv03-synthetic"
		if role == "other" {
			actor = "costv03-other"
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 123})
		c.Set(string(middleware.ContextKeyUserRole), "admin")
		c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{KeyID: actor, Policy: adminaccess.Policy{GlobalPermissions: permissions}}))
		c.Next()
	})
	h := &handler.Handlers{Admin: &handler.AdminHandlers{Account: &admin.AccountHandler{}, OperatingLedger: admin.NewOperatingLedgerHandler(pg)}}
	routes.RegisterAdminRoutes(r.Group("/api/v1"), h, auth, middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() }), middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil)
	server := httptest.NewServer(r)
	defer server.Close()
	transcript := []map[string]any{}
	request := func(method, path, role string, body any) (int, map[string]any) {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			require.NoError(t, json.NewEncoder(&buf).Encode(body))
		}
		req, err := http.NewRequest(method, server.URL+"/api/v1/admin/operating-ledger"+path, &buf)
		require.NoError(t, err)
		req.Header.Set("X-Synthetic-Role", role)
		req.Header.Set("Content-Type", "application/json")
		resp, err := server.Client().Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		var data map[string]any
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&data))
		require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		redacted, _ := json.Marshal(data)
		var safe map[string]any
		require.NoError(t, json.Unmarshal(redacted, &safe))
		if d, ok := safe["data"].(map[string]any); ok {
			if v, ok := d["result"].(map[string]any); ok {
				if codes, ok := v["codes"].([]any); ok {
					for _, code := range codes {
						code.(map[string]any)["code"] = "[synthetic-code-redacted]"
					}
				}
			}
		}
		transcript = append(transcript, map[string]any{"method": method, "path": path, "role": role, "status": resp.StatusCode, "body": safe})
		return resp.StatusCode, data
	}
	result := func(v map[string]any) map[string]any { return v["data"].(map[string]any)["result"].(map[string]any) }
	for _, role := range []string{"writer", "no-delivery", "no-sales", "reader"} {
		status, data := request("GET", "/capabilities", role, nil)
		require.Equal(t, 200, status)
		caps := data["data"].(map[string]any)["capabilities"].(map[string]any)
		require.Equal(t, role == "writer", caps["features"].(map[string]any)["redeem_cost_preview"])
	}
	payload := map[string]any{"count": 3, "credit": "10", "expected_total": "30.00", "currency": "CNY", "received_amount_cny": "1.00", "expires_in_days": 7, "reason": "cost-v03-synthetic-http"}
	for _, role := range []string{"no-delivery", "no-sales", "reader"} {
		status, _ := request("POST", "/redeem-batches/preview", role, payload)
		require.Equal(t, 403, status)
	}
	status, pv := request("POST", "/redeem-batches/preview", "writer", payload)
	require.Equal(t, 200, status)
	q := result(pv)
	require.Equal(t, []any{"0.33", "0.33", "0.34"}, q["received_allocations_cny"])
	require.Nil(t, q["estimated_cost_cny"])
	require.Nil(t, q["gross_margin_cny"])
	require.Equal(t, false, q["loss_warning"])
	require.Equal(t, float64(7), q["payload"].(map[string]any)["expires_in_days"])
	key := unique(t, "http")
	commit := map[string]any{"preview_token": q["preview_token"], "idempotency_key": key}
	status, created := request("POST", "/redeem-batches", "writer", commit)
	require.Equal(t, 200, status)
	receipt := result(created)
	require.Equal(t, "succeeded", receipt["status"])
	require.Equal(t, "redeem-batches", receipt["operation"])
	for _, field := range []string{"face_value_cny", "received_amount_cny", "estimated_cost_cny", "gross_margin_cny", "allocations", "report_version", "loss_warning"} {
		require.Equal(t, q[field], receipt["operating_ledger"].(map[string]any)[field], field)
	}
	codes := receipt["codes"].([]any)
	require.Len(t, codes, 3)
	var expiry string
	for _, code := range codes {
		v := code.(map[string]any)
		require.Equal(t, float64(10), v["value"])
		expires, err := time.Parse(time.RFC3339Nano, v["expires_at"].(string))
		require.NoError(t, err)
		require.WithinDuration(t, time.Now().Add(7*24*time.Hour), expires, 10*time.Second)
		if expiry == "" {
			expiry = v["expires_at"].(string)
		}
		require.Equal(t, expiry, v["expires_at"])
	}
	var allocations, stored string
	var receipts, cashes int
	require.NoError(t, pg.QueryRow(`SELECT string_agg(s.final_amount::numeric(38,2)::text,',' ORDER BY c.item_order) FROM operating_ledger_sale_items s JOIN operating_ledger_code_items c ON c.code_id=s.code_id WHERE c.batch_id=$1`, receipt["id"]).Scan(&allocations))
	require.Equal(t, "0.33,0.33,0.34", allocations)
	require.NoError(t, pg.QueryRow(`SELECT result::text FROM operating_ledger_operations WHERE idempotency_key=$1`, key).Scan(&stored))
	for _, code := range codes {
		require.NotContains(t, stored, code.(map[string]any)["code"])
	}
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM operating_ledger_receipts WHERE sale_id=$1`, receipt["id"]).Scan(&receipts))
	require.Equal(t, 1, receipts)
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM operating_ledger_cash WHERE target_id=$1`, receipt["id"]).Scan(&cashes))
	require.Equal(t, 1, cashes)
	status, looked := request("GET", "/operations/"+key+"?operation=redeem-batches", "writer", nil)
	require.Equal(t, 200, status)
	require.Equal(t, codes, result(looked)["codes"])
	for _, role := range []string{"no-sales", "no-delivery", "reader"} {
		status, _ = request("GET", "/operations/"+key+"?operation=redeem-batches", role, nil)
		require.Equal(t, 403, status)
	}
	status, looked = request("GET", "/operations/"+key+"?operation=redeem-batches", "other", nil)
	require.Equal(t, 200, status)
	require.Equal(t, "not_found", result(looked)["status"])
	mustExec(t, `UPDATE operating_ledger_previews SET expires_at=clock_timestamp()-interval '1 minute' WHERE token=$1`, q["preview_token"])
	status, replayed := request("POST", "/redeem-batches", "writer", commit)
	require.Equal(t, 200, status)
	require.Equal(t, receipt["id"], result(replayed)["id"])
	payload["received_amount_cny"] = "2.00"
	status, pv = request("POST", "/redeem-batches/preview", "writer", payload)
	require.Equal(t, 200, status)
	status, conflict := request("POST", "/redeem-batches", "writer", map[string]any{"preview_token": result(pv)["preview_token"], "idempotency_key": key})
	require.Equal(t, 409, status)
	require.Equal(t, "LEDGER_IDEMPOTENCY_CONFLICT", conflict["reason"])
	// Same-key concurrent commits produce one batch and one receipt.
	payload["received_amount_cny"] = "0.00"
	delete(payload, "expires_in_days")
	status, pv = request("POST", "/redeem-batches/preview", "writer", payload)
	require.Equal(t, 200, status)
	token := result(pv)["preview_token"].(string)
	concurrentKey := unique(t, "parallel")
	ids := make(chan string, 6)
	errs := make(chan error, 6)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := ledger.NewStore(pg).Commit(context.Background(), "user:123/key:costv03-synthetic", "redeem-batches", ledger.CommitInput{PreviewToken: token, IdempotencyKey: concurrentKey})
			if err != nil {
				errs <- err
				return
			}
			ids <- v.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	same := ""
	for id := range ids {
		if same == "" {
			same = id
		}
		require.Equal(t, same, id)
	}
	require.NotEmpty(t, same)
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM operating_ledger_receipts WHERE sale_id=$1`, same).Scan(&receipts))
	require.Equal(t, 1, receipts)
	var noExpiry int
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM redeem_codes r JOIN operating_ledger_code_items i ON i.code_id=r.id WHERE i.batch_id=$1 AND r.expires_at IS NULL`, same).Scan(&noExpiry))
	require.Equal(t, 3, noExpiry)
	// A used code cannot be returned as an unused deliverable batch.
	mustExec(t, `UPDATE redeem_codes SET status='used' WHERE id=$1`, codes[0].(map[string]any)["id"])
	status, blocked := request("GET", "/operations/"+key+"?operation=redeem-batches", "writer", nil)
	require.Equal(t, 409, status)
	require.Equal(t, "LEDGER_CODE_DELIVERY_UNAVAILABLE", blocked["reason"])
	raw, _ := json.Marshal(blocked)
	for _, code := range codes {
		require.False(t, strings.Contains(string(raw), code.(map[string]any)["code"].(string)))
	}

	// Real usage-log estimate, frozen in a monthly report; no FX is invented.
	u := user(t, "0")
	var account, keyID int64
	require.NoError(t, pg.QueryRow(`INSERT INTO accounts(name,platform,type,status,schedulable) VALUES('synthetic-cost-image','openai','apikey','inactive',false) RETURNING id`).Scan(&account))
	require.NoError(t, pg.QueryRow(`INSERT INTO api_keys(user_id,key,name,status) VALUES($1,$2,'synthetic-cost','inactive') RETURNING id`, u, unique(t, "key")).Scan(&keyID))
	mustExec(t, `INSERT INTO usage_logs(user_id,api_key_id,account_id,model,request_id,total_cost,account_rate_multiplier,image_output_tokens,created_at) VALUES($1,$2,$3,'synthetic-cost',$4,1.25,0.2,0,'2021-01-10T00:00:00Z'),($1,$2,$3,'synthetic-image',$5,2,1,1,'2021-01-11T00:00:00Z')`, u, keyID, account, unique(t, "usage1"), unique(t, "usage2"))
	periodQuery := "?from=2021-01-01T00:00:00%2B08:00&to=2021-02-01T00:00:00%2B08:00&timezone=Asia/Shanghai"
	status, summary := request("GET", "/summary"+periodQuery, "writer", nil)
	require.Equal(t, 200, status)
	estimate := summary["data"].(map[string]any)["estimated_upstream_cost"].(map[string]any)
	require.Equal(t, "2.2500000000", estimate["estimated_upstream_cost_by_currency"].([]any)[0].(map[string]any)["amount"])
	require.Nil(t, estimate["estimated_upstream_cost_cny"].(map[string]any)["amount"])
	require.Len(t, estimate["pending_image_multiplier_accounts"], 1)
	status, monthly := requestMonthlyHTTP(t, request, "/monthly"+periodQuery, "writer")
	require.Equal(t, 200, status)
	require.Equal(t, estimate, result(monthly)["estimated_upstream_cost"])
	status, _ = request("GET", "/estimated-costs"+periodQuery, "reader", nil)
	require.Equal(t, 200, status)

	if out := os.Getenv("LEDGER_COSTV03_EVIDENCE"); out != "" {
		require.NoError(t, os.MkdirAll(out, 0700))
		raw, err := json.MarshalIndent(transcript, "", "  ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(out, "http-transcript-redacted.json"), raw, 0600))
	}
	t.Logf("real PG + registered HTTP: preview/persist .33,.33,.34; 7-day expiry; pending basis; controlled delivery; actor isolation; replay; six concurrent commits; 409 conflict; used-code refusal; codes redacted; batch=%s", fmt.Sprint(receipt["id"]))
}

func TestPostgresCostV03ReceivedRollback(t *testing.T) {
	if pg == nil {
		t.Skip("dedicated PostgreSQL required")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	mustExec(t, `CREATE OR REPLACE FUNCTION costv03_test_fail_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.reason='cost-v03-forced-rollback' THEN RAISE EXCEPTION 'synthetic rollback fixture'; END IF; RETURN NEW; END $$`)
	mustExec(t, `CREATE TRIGGER costv03_test_fail BEFORE INSERT ON operating_ledger_receipts FOR EACH ROW EXECUTE FUNCTION costv03_test_fail_receipt()`)
	t.Cleanup(func() {
		mustExec(t, `DROP TRIGGER costv03_test_fail ON operating_ledger_receipts`)
		mustExec(t, `DROP FUNCTION costv03_test_fail_receipt()`)
	})
	received := "1.00"
	key := unique(t, "rollback")
	actor := unique(t, "synthetic")
	v, err := s.Preview(ctx, actor, "redeem-batches", ledger.Payload{Count: 3, Credit: "1", ReceivedAmountCNY: &received, ExpiresInDays: 7, Reason: "cost-v03-forced-rollback"})
	require.NoError(t, err)
	var before, after int
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM redeem_codes`).Scan(&before))
	_, err = s.Commit(ctx, actor, "redeem-batches", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: key})
	require.Error(t, err)
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM redeem_codes`).Scan(&after))
	require.Equal(t, before, after, "codes roll back if receipt insertion fails")
	var batches, operations int
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM operating_ledger_batches WHERE actor=$1`, actor).Scan(&batches))
	require.Zero(t, batches)
	require.NoError(t, pg.QueryRow(`SELECT count(*) FROM operating_ledger_operations WHERE actor=$1`, actor).Scan(&operations))
	require.Zero(t, operations)
	raw, err := s.Operation(ctx, actor, "redeem-batches", key)
	require.NoError(t, err)
	require.JSONEq(t, `{"status":"not_found"}`, string(raw))
}

func TestPostgresConfiguredBatchCostSnapshot(t *testing.T) {
	if pg == nil {
		t.Skip("dedicated PostgreSQL required")
	}
	valid := `{"unit_cost_cny":"0.55","credit_unit":"site_balance","source":"synthetic-only","version":"test-cost-v1","effective_at":"2026-12-27T00:00:00+08:00"}`
	t.Setenv(ledger.BatchCostPolicyEnv, valid)
	store := ledger.NewStore(pg)
	actor := "user:synthetic-configured-cost"
	receipt := "1.00"
	q, err := store.Preview(context.Background(), actor, "redeem-batches", ledger.Payload{Count: 3, Credit: "10", ReceivedAmountCNY: &receipt, ExpiresInDays: 7, Reason: "synthetic-config-snapshot"})
	require.NoError(t, err)
	require.Equal(t, "16.50", *q.EstimatedCostCNY)
	require.Equal(t, "-15.50", *q.GrossMarginCNY)
	require.True(t, q.LossWarning)
	// Changing live config, even to an invalid value, cannot change a saved quote.
	t.Setenv(ledger.BatchCostPolicyEnv, `invalid-config`)
	key := unique(t, "cost-snapshot")
	in := ledger.CommitInput{PreviewToken: q.Token, IdempotencyKey: key}
	committed, err := store.Commit(context.Background(), actor, "redeem-batches", in)
	require.NoError(t, err)
	require.Equal(t, q.BatchEstimate, committed.OperatingLedger)
	require.True(t, committed.LossWarning)
	looked, err := store.DeliverBatch(context.Background(), actor, key)
	require.NoError(t, err)
	require.Equal(t, q.BatchEstimate, looked.OperatingLedger)
	replay, err := store.Commit(context.Background(), actor, "redeem-batches", in)
	require.NoError(t, err)
	require.Equal(t, committed, replay)
	var raw string
	require.NoError(t, pg.QueryRow(`SELECT payload::text FROM operating_ledger_previews WHERE token=$1`, q.Token).Scan(&raw))
	require.Contains(t, raw, "test-cost-v1")
	require.Contains(t, raw, "0.55000000")
	_, err = store.Preview(context.Background(), actor, "redeem-batches", ledger.Payload{Count: 1, Credit: "1", Reason: "invalid-config"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "LEDGER_BATCH_COST_CONFIG_INVALID")
	t.Setenv(ledger.BatchCostPolicyEnv, "")
	missing, err := store.Preview(context.Background(), actor, "redeem-batches", ledger.Payload{Count: 1, Credit: "1", Reason: "missing-config"})
	require.NoError(t, err)
	require.Nil(t, missing.EstimatedCostCNY)
	require.Equal(t, "pending", missing.Status)
	t.Setenv(ledger.BatchCostPolicyEnv, strings.Replace(valid, "0.55", "0", 1))
	zero := "0.00"
	free, err := store.Preview(context.Background(), actor, "redeem-batches", ledger.Payload{Count: 1, Credit: "1", ReceivedAmountCNY: &zero, Reason: "explicit-zero-config"})
	require.NoError(t, err)
	require.Equal(t, "0.00", *free.EstimatedCostCNY)
	require.Equal(t, "0.00", *free.GrossMarginCNY)
	require.False(t, free.LossWarning)
	t.Setenv(ledger.BatchCostPolicyEnv, valid)
	cases := []struct {
		value  string
		margin string
		loss   bool
	}{{"20.00", "3.50", false}, {"16.50", "0.00", false}, {"0.00", "-16.50", true}}
	for _, tc := range cases {
		preview, e := store.Preview(context.Background(), actor, "redeem-batches", ledger.Payload{Count: 3, Credit: "10", ReceivedAmountCNY: &tc.value, Reason: "synthetic-margin-" + tc.value})
		require.NoError(t, e)
		require.Equal(t, tc.margin, *preview.GrossMarginCNY)
		require.Equal(t, tc.loss, preview.LossWarning)
		result, e := store.Commit(context.Background(), actor, "redeem-batches", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: unique(t, "cost-case")})
		require.NoError(t, e)
		require.Equal(t, preview.BatchEstimate, result.OperatingLedger)
	}
}
