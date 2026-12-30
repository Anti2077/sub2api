package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type ledgerReaderStub struct {
	calls int
	err   error
}

func (s *ledgerReaderStub) Summary(ctx context.Context, p operatingledger.Period) (*operatingledger.Summary, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return &operatingledger.Summary{Period: p, LedgerStatus: "not_initialized", RecognizedRevenue: operatingledger.Money{Status: "unknown", Reason: operatingledger.NotInitialized}}, nil
}
func ledgerTestRouter(subject bool, role string, policy *adminaccess.Policy, reader *ledgerReaderStub) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if subject {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
			c.Set(string(middleware.ContextKeyUserRole), role)
		}
		if policy != nil {
			c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{KeyID: "test", Policy: *policy}))
		}
		c.Next()
	})
	h := &OperatingLedgerHandler{reader: reader}
	r.GET("/api/v1/admin/operating-ledger/capabilities", h.Capabilities)
	r.GET("/api/v1/admin/operating-ledger/summary", h.Summary)
	return r
}

const ledgerSummaryQuery = "?from=2026-12-01T00:00:00%2B08:00&to=2027-01-01T00:00:00%2B08:00&timezone=Asia%2FShanghai"

func TestOperatingLedgerAccessMatrix(t *testing.T) {
	for _, tc := range []struct {
		name    string
		subject bool
		role    string
		policy  *adminaccess.Policy
		want    int
	}{
		{"anonymous", false, "", nil, 401},
		{"user", true, "user", nil, 403},
		{"admin-jwt", true, "admin", nil, 200},
		{"scoped-empty", true, "admin", &adminaccess.Policy{}, 403},
		{"unrelated-dashboard", true, "admin", &adminaccess.Policy{GlobalPermissions: []string{"dashboard.read", "usage.read", "payment.read"}}, 403},
		{"ledger-read", true, "admin", &adminaccess.Policy{GlobalPermissions: []string{"ledger:read"}}, 200},
		{"full-access", true, "admin", &adminaccess.Policy{FullAccess: true}, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, endpoint := range []string{"capabilities", "summary"} {
				reader := &ledgerReaderStub{}
				r := ledgerTestRouter(tc.subject, tc.role, tc.policy, reader)
				url := "/api/v1/admin/operating-ledger/" + endpoint
				if endpoint == "summary" {
					url += ledgerSummaryQuery
				}
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
				require.Equal(t, tc.want, w.Code, w.Body.String())
				require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
				require.NotEmpty(t, w.Header().Get("X-Request-ID"))
				if tc.want != 200 || endpoint == "capabilities" {
					require.Zero(t, reader.calls)
				} else {
					require.Equal(t, 1, reader.calls)
				}
			}
		})
	}
}
func TestOperatingLedgerPeriodAndDatabaseFailures(t *testing.T) {
	s := &ledgerReaderStub{}
	r := ledgerTestRouter(true, "admin", nil, s)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/operating-ledger/summary?from=invalid", nil))
	require.Equal(t, 400, w.Code)
	require.Zero(t, s.calls)
	s.err = errors.New("private-database-connection-detail")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/operating-ledger/summary"+ledgerSummaryQuery, nil))
	require.Equal(t, 503, w.Code)
	require.NotContains(t, w.Body.String(), s.err.Error())
	require.Contains(t, w.Body.String(), "LEDGER_READ_UNAVAILABLE")
}
func TestOperatingLedgerCapabilitiesEnvelope(t *testing.T) {
	r := ledgerTestRouter(true, "admin", nil, &ledgerReaderStub{})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/operating-ledger/capabilities", nil))
	require.Equal(t, 200, w.Code)
	var body struct {
		Code int `json:"code"`
		Data struct {
			RequestID    string                       `json:"request_id"`
			AsOf         time.Time                    `json:"as_of"`
			Capabilities operatingledger.Capabilities `json:"capabilities"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Zero(t, body.Code)
	require.Equal(t, w.Header().Get("X-Request-ID"), body.Data.RequestID)
	require.False(t, body.Data.AsOf.IsZero())
	require.False(t, body.Data.Capabilities.Features["fifo"])
}
func TestOperatingLedgerSummaryFlattened(t *testing.T) {
	r := ledgerTestRouter(true, "admin", nil, &ledgerReaderStub{})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/operating-ledger/summary"+ledgerSummaryQuery, nil))
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), `"recognized_revenue":{"amount":null`)
	require.NotContains(t, w.Body.String(), `"Summary"`)
}

func TestOperatingLedgerSummarySQLToHTTP(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		mock.ExpectClose()
		require.NoError(t, db.Close())
	})
	from := time.Date(2026, 11, 30, 16, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*), statement_timestamp(), EXISTS(SELECT 1 FROM operating_ledger_financial_cutover WHERE singleton) FROM ( SELECT api_key_id, request_id FROM usage_logs WHERE created_at >= $1 AND created_at < $2 AND created_at <= statement_timestamp() GROUP BY api_key_id, request_id ) observed_requests")).WithArgs(from, to).WillReturnRows(sqlmock.NewRows([]string{"count", "as_of", "cutover"}).AddRow(42, time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC), false))
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	mock.ExpectQuery("SELECT \\(SELECT COALESCE\\(SUM\\(amount\\),0\\)::text FROM operating_ledger_cash").WithArgs(from.In(loc), to.In(loc)).WillReturnRows(sqlmock.NewRows([]string{"cash_in", "cash_out", "expenses"}).AddRow("12.50", "0", "0"))
	mock.ExpectQuery("SELECT r.status,v.version::text").WillReturnRows(sqlmock.NewRows([]string{"status", "version", "activation_id", "activated_at", "policy", "snapshot_wallets", "pending_wallets", "pending_events", "failed_wallets", "last_attempt_at", "last_success_at"}).AddRow("active", "2", nil, nil, "shadow_fifo_v1", "0", "0", "0", "0", nil, time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC)))
	mock.ExpectQuery("SELECT COALESCE.*FROM usage_logs WHERE created_at").WithArgs(from, to).WillReturnRows(sqlmock.NewRows([]string{"amount", "count"}).AddRow("1.25", 42))
	mock.ExpectQuery("SELECT DISTINCT u.account_id::text").WithArgs(from, to).WillReturnRows(sqlmock.NewRows([]string{"account_id", "name"}))
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Set(string(middleware.ContextKeyUserRole), "admin")
		c.Next()
	})
	h := NewOperatingLedgerHandler(db)
	r.GET("/api/v1/admin/operating-ledger/summary", h.Summary)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/operating-ledger/summary"+ledgerSummaryQuery, nil))
	require.Equal(t, 200, w.Code, w.Body.String())
	var body struct {
		Data struct {
			operatingledger.Summary
			RequestID string `json:"request_id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, "42", body.Data.ObservedRequestCount)
	require.Nil(t, body.Data.KnownMargin.Amount)
	require.Equal(t, "unknown", body.Data.KnownMargin.Status)
	require.Equal(t, "0", *body.Data.Completeness["requests"].Numerator)
	require.Equal(t, "42", *body.Data.Completeness["requests"].Denominator)
	require.Nil(t, body.Data.Completeness["paired_margin"].Ratio)
	require.NotEmpty(t, body.Data.RequestID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOperatingLedgerCapabilitiesReflectCallerGrants(t *testing.T) {
	for _, tc := range []struct {
		name        string
		policy      *adminaccess.Policy
		permissions []string
		features    []string
		readOnly    bool
	}{
		{name: "runtime-key", policy: &adminaccess.Policy{GlobalPermissions: []string{"ledger:read", "ledger:runtime"}}, permissions: []string{"ledger:read", "ledger:runtime"}, features: []string{"runtime_control", "operation_lookup"}},
		{name: "read-only-key", policy: &adminaccess.Policy{GlobalPermissions: []string{"ledger:read"}}, permissions: []string{"ledger:read"}, readOnly: true},
		{name: "sales-key", policy: &adminaccess.Policy{GlobalPermissions: []string{"ledger:read", "ledger:sales"}}, permissions: []string{"ledger:read", "ledger:sales"}, features: []string{"sales", "operation_lookup"}},
		{name: "expense-key", policy: &adminaccess.Policy{GlobalPermissions: []string{"ledger:read", "ledger:expense"}}, permissions: []string{"ledger:read", "ledger:expense"}, features: []string{"expenses", "expense_payments", "expense_reversals", "operation_lookup"}},
		{name: "batch-key", policy: &adminaccess.Policy{GlobalPermissions: []string{"ledger:read", "ledger:batches"}}, permissions: []string{"ledger:read", "ledger:batches"}, features: []string{"operation_lookup"}},
		{name: "refund-key", policy: &adminaccess.Policy{GlobalPermissions: []string{"ledger:read", "ledger:adjust"}}, permissions: []string{"ledger:read", "ledger:adjust"}, features: []string{"cash_refund_recording", "operation_lookup"}},
		{name: "shadow-key", policy: &adminaccess.Policy{GlobalPermissions: []string{"ledger:read", "ledger:shadow"}}, permissions: []string{"ledger:read", "ledger:shadow"}, features: []string{"shadow_fifo"}},
		{name: "finance-key", policy: &adminaccess.Policy{GlobalPermissions: []string{"ledger:read", "ledger:finance"}}, permissions: []string{"ledger:read", "ledger:finance"}, features: []string{"subscription_settlements", "subscription_refunds", "subscription_refund_reversals", "financial_cutover", "operation_lookup"}},
		{name: "evidence-key", policy: &adminaccess.Policy{GlobalPermissions: []string{"ledger:read", "ledger:evidence"}}, permissions: []string{"ledger:read", "ledger:evidence"}, features: []string{"procurements", "income_evidence", "cost_evidence", "operation_lookup"}},
		{name: "admin-jwt", permissions: []string{"ledger:runtime", "ledger:read", "ledger:batches", "ledger:code_delivery", "ledger:sales", "ledger:expense", "ledger:adjust", "ledger:shadow", "ledger:evidence", "ledger:finance"}, features: []string{"runtime_control", "redeem_batches", "sales", "expenses", "expense_payments", "expense_reversals", "cash_refund_recording", "operation_lookup", "shadow_fifo", "procurements", "income_evidence", "cost_evidence", "subscription_settlements", "subscription_refunds", "subscription_refund_reversals", "financial_cutover"}},
		{name: "full-access-key", policy: &adminaccess.Policy{FullAccess: true}, permissions: []string{"ledger:runtime", "ledger:read", "ledger:batches", "ledger:code_delivery", "ledger:sales", "ledger:expense", "ledger:adjust", "ledger:shadow", "ledger:evidence", "ledger:finance"}, features: []string{"runtime_control", "redeem_batches", "sales", "expenses", "expense_payments", "expense_reversals", "cash_refund_recording", "operation_lookup", "shadow_fifo", "procurements", "income_evidence", "cost_evidence", "subscription_settlements", "subscription_refunds", "subscription_refund_reversals", "financial_cutover"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() {
				mock.ExpectClose()
				require.NoError(t, db.Close())
				require.NoError(t, mock.ExpectationsWereMet())
			})
			gin.SetMode(gin.TestMode)
			r := gin.New()
			r.Use(func(c *gin.Context) {
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
				c.Set(string(middleware.ContextKeyUserRole), "admin")
				if tc.policy != nil {
					c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{Policy: *tc.policy}))
				}
				c.Next()
			})
			mock.ExpectQuery("SELECT.*CASE WHEN EXISTS").WillReturnRows(sqlmock.NewRows([]string{"cutover", "runtime"}).AddRow("not_initialized", "active"))
			r.GET("/api/v1/admin/operating-ledger/capabilities", NewOperatingLedgerHandler(db).Capabilities)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/operating-ledger/capabilities", nil))
			require.Equal(t, 200, w.Code, w.Body.String())
			var body struct {
				Data struct {
					Capabilities operatingledger.Capabilities `json:"capabilities"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			effective := body.Data.Capabilities
			require.Equal(t, "not_initialized", effective.LedgerStatus, "active runtime must not imply financial cutover")
			require.Equal(t, "not_initialized", effective.FinancialCutoverStatus)
			require.Equal(t, "active", effective.RuntimeStatus)
			require.ElementsMatch(t, tc.permissions, effective.Permissions)
			require.Equal(t, tc.readOnly, effective.ReadOnly)
			for _, name := range []string{"subscription_settlements", "subscription_refunds", "subscription_refund_reversals", "financial_cutover", "runtime_control", "redeem_batches", "sales", "expenses", "expense_payments", "expense_reversals", "cash_refund_recording", "operation_lookup", "shadow_fifo", "procurements", "income_evidence", "cost_evidence"} {
				expected := false
				for _, enabled := range tc.features {
					expected = expected || enabled == name
				}
				require.Equal(t, expected, effective.Features[name], name)
			}
			require.True(t, effective.Features["recorded_monthly_subtotals"])
			for _, name := range []string{"fifo", "monetary_reporting", "adjustments", "export"} {
				require.False(t, effective.Features[name], name)
			}
		})
	}
}

func TestOperatingLedgerMonthlyReturnsRetryablePendingForColdRead(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() {
		mock.ExpectClose()
		require.NoError(t, db.Close())
		require.NoError(t, mock.ExpectationsWereMet())
	}()
	p, err := operatingledger.ParsePeriod("2026-12-01T00:00:00+08:00", "2027-01-01T00:00:00+08:00", operatingledger.Timezone)
	require.NoError(t, err)
	mock.ExpectQuery("SELECT q.report_id::text,q.failure_code").WithArgs("admin_global_v1", p.From.UTC().Format(time.RFC3339Nano), p.To.UTC().Format(time.RFC3339Nano), operatingledger.Timezone, "monthly_read_v2_cost_estimate").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT pg_try_advisory_xact_lock\\(1396853831,3\\)").WillReturnRows(sqlmock.NewRows([]string{"admitted"}).AddRow(true))
	mock.ExpectExec("DELETE FROM operating_ledger_monthly_reads").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("INSERT INTO operating_ledger_monthly_reads").WithArgs("admin_global_v1", p.From.UTC().Format(time.RFC3339Nano), p.To.UTC().Format(time.RFC3339Nano), operatingledger.Timezone, "monthly_read_v2_cost_estimate").
		WillReturnRows(sqlmock.NewRows([]string{"admitted"}).AddRow(true))
	mock.ExpectCommit()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Set(string(middleware.ContextKeyUserRole), "admin")
		c.Next()
	})
	r.GET("/api/v1/admin/operating-ledger/monthly", NewOperatingLedgerHandler(db).Monthly)
	request := "/api/v1/admin/operating-ledger/monthly" + ledgerSummaryQuery
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, request, nil))
	require.Equal(t, http.StatusAccepted, w.Code, w.Body.String())
	require.Equal(t, "5", w.Header().Get("Retry-After"))
	require.Contains(t, w.Body.String(), `"reason":"LEDGER_REPORT_PENDING"`)
	require.Contains(t, w.Body.String(), `"retryable":"true"`)
	require.NotContains(t, w.Body.String(), "query")
}
