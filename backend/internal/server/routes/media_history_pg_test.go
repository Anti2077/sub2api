//go:build integration

package routes

import (
	"database/sql"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Read a delivered order through both customer-facing handlers after changing
// the isolated catalog. No additional upstream call is needed for history.
func checkSettledMedia(t *testing.T, db *sql.DB, log *service.UsageLog, kind, unit string, price float64) {
	t.Helper()
	usage := service.NewUsageService(repository.NewUsageLogRepository(nil, db), nil, nil, nil)
	user := handler.NewUsageHandler(usage, nil, nil, nil, nil)
	gateway := handler.NewGatewayHandler(nil, nil, nil, nil, nil, nil, nil, usage, nil, nil, nil, nil, nil, nil, nil)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: log.UserID})
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: log.APIKeyID, UserID: log.UserID, Quota: 10, Status: service.StatusAPIKeyActive})
	})
	r.GET("/v1/usage", gateway.Usage)
	r.GET("/api/v1/usage/:id", user.GetByID)
	get := func(path string) gjson.Result {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 200, w.Code, w.Body.String())
		for _, hidden := range []string{"account_cost", "account_stats_cost", "purchase_fen", "edge.example.org"} {
			require.NotContains(t, w.Body.String(), hidden)
		}
		return gjson.ParseBytes(w.Body.Bytes())
	}
	exec := func(query string, args ...any) {
		result, e := db.Exec(query, args...)
		require.NoError(t, e)
		n, e := result.RowsAffected()
		require.NoError(t, e)
		require.EqualValues(t, 1, n)
	}
	// Use separate historical dates for the two real orders in this test database.
	day := time.Now().UTC().Truncate(24 * time.Hour).Add(-72 * time.Hour)
	if kind == "image" {
		day = day.Add(-96 * time.Hour)
	}
	exec("UPDATE usage_logs SET created_at=$1 WHERE id=$2", day.Add(10*time.Hour), log.ID)
	exec(`UPDATE accounts SET extra=jsonb_set(extra,'{media_catalog,variants,0,retail_fen}','99',false)
    WHERE id=$1 AND extra#>>'{media_catalog,variants,0,retail_fen}' IS NOT NULL`, log.AccountID)
	path := fmt.Sprintf("/api/v1/usage/%d", log.ID)
	totals := func() (gjson.Result, gjson.Result) {
		stats := get("/v1/usage?days=14&timezone=UTC")
		require.Equal(t, "USD", stats.Get("unit").String())
		model := stats.Get(fmt.Sprintf(`model_stats.#(model=="%s")`, log.RequestedModel))
		daily := stats.Get(fmt.Sprintf(`daily_usage.#(date=="%s")`, day.Format("2006-01-02")))
		require.True(t, model.Exists() && daily.Exists(), stats.Raw)
		return model, daily
	}
	verify := func(row gjson.Result, typ, u string, amount float64) {
		require.Equal(t, typ, row.Get("media_type").String(), row.Raw)
		require.Equal(t, typ, row.Get("billing_mode").String(), row.Raw)
		require.Equal(t, u, row.Get("unit").String(), row.Raw)
		require.Equal(t, gjson.Number, row.Get("actual_cost").Type, row.Raw)
		require.InDelta(t, amount, row.Get("actual_cost").Float(), 1e-9, row.Raw)
	}
	detail := get(path).Get("data")
	require.Equal(t, log.RequestID, detail.Get("request_id").String())
	require.Equal(t, unit, detail.Get("media_unit").String())
	m, d := totals()
	for _, row := range []gjson.Result{detail, m, d} {
		verify(row, kind, unit, price)
	}
	t.Logf("HISTORY %s unit=%s detail/model/day=%.2f after catalog change", kind, unit, price)
	if kind != "video" {
		return
	}
	// A zero-cost order with a nonzero list price is still a real zero.
	id := uuid.NewString()
	exec(`INSERT INTO usage_logs(user_id,api_key_id,account_id,request_id,model,requested_model,billing_mode,billing_tier,total_cost,actual_cost,created_at)
 SELECT user_id,api_key_id,account_id,$1,model,requested_model,'video','request',9,0,created_at FROM usage_logs WHERE id=$2`, id, log.ID)
	mixed := func() {
		model, daily := totals()
		for _, row := range []gjson.Result{model, daily} {
			verify(row, "", "", price)
			require.EqualValues(t, 2, row.Get("requests").Int())
			require.Greater(t, row.Get("cost").Float(), price)
		}
		verify(get(path).Get("data"), kind, unit, price)
	}
	mixed()
	exec("UPDATE usage_logs SET billing_tier=NULL WHERE request_id=$1", id)
	mixed()
	exec("UPDATE usage_logs SET billing_mode=NULL WHERE request_id=$1", id)
	mixed()
	exec("UPDATE usage_logs SET billing_mode='video',billing_tier='request',model='other',requested_model='other' WHERE request_id=$1", id)
	verify(get("/v1/usage?days=14").Get(`model_stats.#(model=="other")`), "video", "request", 0)
	exec("UPDATE usage_logs SET billing_mode='image',image_count=1,image_size='1K',model='other',requested_model='other' WHERE request_id=$1", id)
	m, d = totals()
	verify(m, kind, unit, price)
	verify(d, "", "", price)
	verify(get("/v1/usage?days=14").Get(`model_stats.#(model=="other")`), "image", "image", 0)
	t.Log("HISTORY mixed units, missing tier, missing mode, mixed day, zero charge verified")
}
