//go:build integration

package operatingledger_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	admin "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/server/routes"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func financialClock(t *testing.T) time.Time {
	t.Helper()
	var at time.Time
	require.NoError(t, pg.QueryRow(`SELECT clock_timestamp()`).Scan(&at))
	return at
}
func financialPeriod(t *testing.T, from time.Time) ledger.Period {
	t.Helper()
	p, e := ledger.ParsePeriod(from.Format(time.RFC3339Nano), financialClock(t).Add(time.Microsecond).Format(time.RFC3339Nano), ledger.Timezone)
	require.NoError(t, e)
	return p
}
func knownFinancial(t *testing.T, m ledger.Money, want string) {
	t.Helper()
	require.Equal(t, "known", m.Status)
	require.NotNil(t, m.Amount)
	require.Equal(t, want, *m.Amount)
}
func financialEntrySum(t *testing.T, s *ledger.Store, version, metric string) decimal.Decimal {
	t.Helper()
	total := decimal.Zero
	cursor := ""
	for {
		p, e := s.FinancialEntries(context.Background(), version, metric, cursor)
		require.NoError(t, e)
		for _, x := range p.Items {
			if x.Amount != nil {
				total = total.Add(decimal.RequireFromString(*x.Amount))
			}
		}
		if p.NextCursor == nil {
			return total
		}
		cursor = *p.NextCursor
	}
}
func TestPostgresFinancialKnownInputsLossRestatementAndVersionedEntries(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	from := financialClock(t)
	s, u, lot, sale, alloc := evidenceFixture(t)
	run(t, s, "income-evidence", unique(t, "income"), incomePayload(lot, sale, "1", "1", "0.01"))
	purchase := run(t, s, "procurements", unique(t, "p"), ledger.Payload{Supplier: "financial-test", Amount: "1", Currency: "CNY", PaidAt: "2023-12-01T00:00:00+08:00", ExternalRef: unique(t, "invoice"), Reason: "known supplier consumption"})
	run(t, s, "cost-evidence", unique(t, "c1"), costPayload(alloc[0], purchase.ID, "1", "1", "0.006"))
	run(t, s, "cost-evidence", unique(t, "c2"), costPayload(alloc[1], purchase.ID, "1", "2", "0"))
	expense := run(t, s, "expenses", unique(t, "expense"), ledger.Payload{Amount: "0.02", Currency: "CNY", IncurredAt: financialClock(t).Format(time.RFC3339Nano), Category: "operations", Reason: "expense separate from prepaid supplier cash"})
	p := financialPeriod(t, from)
	partial, e := s.Report(ctx, p)
	require.NoError(t, e)
	f := partial.Financial
	require.NotNil(t, f)
	require.False(t, f.Complete)
	require.Equal(t, "not_initialized", f.Cutover.Status)
	require.False(t, f.Cutover.OpeningReconciled)
	knownFinancial(t, f.RecognizedRevenue.KnownSubtotal, "0.0100000000")
	knownFinancial(t, f.ActualCost.KnownSubtotal, "0.0060000000")
	knownFinancial(t, f.GrossProfit.KnownSubtotal, "0.0040000000")
	knownFinancial(t, f.OperatingProfit.KnownSubtotal, "-0.0160000000")
	require.False(t, f.ActualCost.CapturedScopeComplete)
	require.Equal(t, "2", *f.ActualCost.Coverage.Numerator)
	require.Equal(t, "3", *f.ActualCost.Coverage.Denominator)
	require.Nil(t, f.OperatingProfit.Amount)
	// Whole-request cost replaces neither existing slices nor adds them twice.
	var thirdFact string
	require.NoError(t, pg.QueryRow(`SELECT billing_fact_id::text FROM operating_ledger_allocations WHERE id=$1`, alloc[2]).Scan(&thirdFact))
	payload := requestCostPayload(thirdFact, purchase.ID, "1", "3", "0.1")
	preview, e := s.Preview(ctx, "tester", "request-cost-evidence", payload)
	require.NoError(t, e)
	key := unique(t, "same-key")
	first, e := s.Commit(ctx, "tester", "request-cost-evidence", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: key})
	require.NoError(t, e)
	replay, e := s.Commit(ctx, "tester", "request-cost-evidence", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: key})
	require.NoError(t, e)
	require.Equal(t, first, replay)
	different, e := s.Preview(ctx, "tester", "request-cost-evidence", requestCostPayload(thirdFact, purchase.ID, "2", "4", "0.11"))
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "request-cost-evidence", ledger.CommitInput{PreviewToken: different.Token, IdempotencyKey: key})
	require.Error(t, e)
	p = financialPeriod(t, from)
	full, e := s.Report(ctx, p)
	require.NoError(t, e)
	knownFinancial(t, full.Financial.ActualCost.KnownSubtotal, "0.1060000000")
	knownFinancial(t, full.Financial.OperatingProfit.KnownSubtotal, "-0.1160000000")
	require.True(t, full.Financial.GrossProfit.CapturedScopeComplete)
	require.False(t, full.Financial.Complete)
	require.Equal(t, "-0.1160000000", financialEntrySum(t, s, full.ReportVersion, "operating_profit").StringFixed(10))
	// A free/non-wallet request's known supplier cost is included, but its missing
	// income policy is unknown rather than an invented zero.
	freeUser := user(t, "0")
	freeFact := requestFact(t, freeUser, "0", "0", "1")
	run(t, s, "request-cost-evidence", unique(t, "free-cost"), requestCostPayload(freeFact, purchase.ID, "1", "4", "0.05"))
	p = financialPeriod(t, from)
	withFree, e := s.Report(ctx, p)
	require.NoError(t, e)
	knownFinancial(t, withFree.Financial.ActualCost.KnownSubtotal, "0.1560000000")
	knownFinancial(t, withFree.Financial.OperatingProfit.KnownSubtotal, "-0.1660000000")
	require.False(t, withFree.Financial.RecognizedRevenue.CapturedScopeComplete)
	// Correcting consideration to known zero restates income; prior report and
	// its signed breakdown remain unchanged. No receipt is counted as income.
	run(t, s, "income-evidence", unique(t, "zero"), incomePayload(lot, sale, "2", "2", "0"))
	p = financialPeriod(t, from)
	zero, e := s.Report(ctx, p)
	require.NoError(t, e)
	knownFinancial(t, zero.Financial.RecognizedRevenue.KnownSubtotal, "0.0000000000")
	saved, e := s.StoredReport(ctx, full.ReportVersion, full.Period)
	require.NoError(t, e)
	require.Equal(t, full.Financial, saved.Financial)
	require.Equal(t, "-0.1160000000", financialEntrySum(t, s, full.ReportVersion, "operating_profit").StringFixed(10))
	// Explicit expense reversal cancels the incurred expense, not cash or cost.
	run(t, s, "expense-reversals", unique(t, "reverse"), ledger.Payload{TargetID: expense.ID, EffectiveAt: financialClock(t).Format(time.RFC3339Nano), Reason: "cancel documented expense", ExpectedVersions: map[string]string{"expense:" + expense.ID: "1"}})
	p = financialPeriod(t, from)
	reversed, e := s.Report(ctx, p)
	require.NoError(t, e)
	knownFinancial(t, reversed.Financial.OperatingExpense.KnownSubtotal, "0.0000000000")
	page, e := s.FinancialEntries(ctx, reversed.ReportVersion, "operating_expense", "")
	require.NoError(t, e)
	require.Len(t, page.Items, 2)
	require.NotNil(t, page.Items[1].ReversalOf)
	// Withdraw income evidence: unknown cannot silently display as zero.
	run(t, s, "income-evidence", unique(t, "withdraw"), ledger.Payload{TargetID: lot, Kind: "unknown", ExternalRef: "disputed", Reason: "evidence withdrawn", ExpectedVersions: map[string]string{"lot:" + lot: "3"}})
	p = financialPeriod(t, from)
	unknown, e := s.Report(ctx, p)
	require.NoError(t, e)
	require.Nil(t, unknown.Financial.RecognizedRevenue.KnownSubtotal.Amount)
	require.Nil(t, unknown.Financial.OperatingProfit.KnownSubtotal.Amount)
	var balance string
	require.NoError(t, pg.QueryRow(`SELECT balance::text FROM users WHERE id=$1`, u).Scan(&balance))
	require.Equal(t, "0.00000000", balance)
}

func TestPostgresFinancialRegisteredHTTPWritesReadsPermissionsAndLegacyVersion(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	from := financialClock(t)
	r := gin.New()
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
		if role == "writer" {
			permissions = []string{"ledger:read", "ledger:expense"}
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 123})
		c.Set(string(middleware.ContextKeyUserRole), "admin")
		c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{KeyID: role, Policy: adminaccess.Policy{GlobalPermissions: permissions}}))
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
		req, e := http.NewRequest(method, server.URL+"/api/v1/admin/operating-ledger"+path, &buf)
		require.NoError(t, e)
		req.Header.Set("X-Ledger-Test-Role", role)
		req.Header.Set("Content-Type", "application/json")
		res, e := server.Client().Do(req)
		require.NoError(t, e)
		var data map[string]any
		if res.StatusCode != 401 {
			require.NoError(t, json.NewDecoder(res.Body).Decode(&data))
			require.Equal(t, "no-store", res.Header.Get("Cache-Control"))
		}
		require.NoError(t, res.Body.Close())
		transcript = append(transcript, map[string]any{"method": method, "path": path, "role": role, "status": res.StatusCode, "response": data})
		return res.StatusCode, data
	}
	status, data := request("POST", "/expenses/preview", "writer", ledger.Payload{Amount: "0", Currency: "CNY", IncurredAt: financialClock(t).Format(time.RFC3339Nano), Category: "fixture", Reason: "explicit known zero expense"})
	require.Equal(t, 200, status)
	preview := object(t, object(t, data["data"])["result"])
	commit := ledger.CommitInput{PreviewToken: preview["preview_token"].(string), IdempotencyKey: unique(t, "http-zero")}
	status, _ = request("POST", "/expenses", "writer", commit)
	require.Equal(t, 200, status)
	status, _ = request("POST", "/expenses", "writer", commit)
	require.Equal(t, 200, status)
	// Carry actual service-generated wallet revenue and supplier evidence all
	// the way through the registered monthly and versioned-entry HTTP routes.
	s, _, lot, sale, alloc := evidenceFixture(t)
	run(t, s, "income-evidence", unique(t, "http-income"), incomePayload(lot, sale, "1", "1", "0.01"))
	purchase := costPurchase(t, s, "1")
	run(t, s, "cost-evidence", unique(t, "http-cost"), costPayload(alloc[0], purchase.ID, "1", "1", "0.02"))
	p := financialPeriod(t, from)
	query := "?from=" + url.QueryEscape(p.From.Format(time.RFC3339Nano)) + "&to=" + url.QueryEscape(p.To.Format(time.RFC3339Nano)) + "&timezone=Asia%2FShanghai"
	status, data = requestMonthlyHTTP(t, request, "/monthly"+query, "reader")
	require.Equal(t, 200, status)
	report := object(t, object(t, data["data"])["result"])
	require.NotContains(t, report, "financial_entries")
	version := report["report_version"].(string)
	financial := object(t, report["financial"])
	require.Equal(t, false, financial["complete"])
	subtotal := object(t, object(t, financial["operating_expense"])["known_subtotal"])
	require.Equal(t, "0.0000000000", subtotal["amount"])
	profit := object(t, object(t, financial["operating_profit"])["known_subtotal"])
	require.Equal(t, "-0.0100000000", profit["amount"])
	require.Nil(t, object(t, financial["operating_profit"])["amount"])
	path := "/financial-entries?version=" + version + "&metric=operating_expense"
	status, data = request("GET", path, "reader", nil)
	require.Equal(t, 200, status)
	entries := object(t, object(t, data["data"])["result"])
	require.Equal(t, report["database_snapshot"], entries["database_snapshot"])
	require.Len(t, entries["items"], 1)
	status, profitData := request("GET", "/financial-entries?version="+version+"&metric=operating_profit", "reader", nil)
	require.Equal(t, 200, status)
	profitEntries := object(t, object(t, profitData["data"])["result"])
	require.Equal(t, report["database_snapshot"], profitEntries["database_snapshot"])
	require.Equal(t, "-0.0100000000", financialEntrySum(t, s, version, "operating_profit").StringFixed(10))
	status, _ = request("GET", path, "unrelated", nil)
	require.Equal(t, 403, status)
	status, _ = request("GET", path, "", nil)
	require.Equal(t, 401, status)
	status, _ = request("GET", "/financial-entries?version="+version+"&metric=bad", "reader", nil)
	require.Equal(t, 400, status)
	old := uuid.NewString()
	_, e := pg.Exec(`INSERT INTO operating_ledger_report_versions(id,report) VALUES($1,'{}')`, old)
	require.NoError(t, e)
	status, _ = request("GET", "/financial-entries?version="+old+"&metric=actual_cost", "reader", nil)
	require.Equal(t, 409, status)
	stored, e := ledger.NewStore(pg).StoredReport(ctx, version, p)
	require.NoError(t, e)
	require.NotEmpty(t, stored.FinancialEntries)
	if dir := os.Getenv("LEDGER_TEST_ARTIFACT_DIR"); dir != "" {
		require.NoError(t, os.MkdirAll(dir, 0700))
		raw, e := json.MarshalIndent(transcript, "", "  ")
		require.NoError(t, e)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "financial-http.json"), raw, 0600))
	}
}

func TestPostgresFinancialCrossMonthHalfOpenAndUncommittedExpense(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	s := ledger.NewStore(pg)
	ctx := context.Background()
	dec, e := ledger.ParsePeriod("2037-12-01T00:00:00+08:00", "2038-01-01T00:00:00+08:00", ledger.Timezone)
	require.NoError(t, e)
	jan, e := ledger.ParsePeriod("2038-01-01T00:00:00+08:00", "2038-02-01T00:00:00+08:00", ledger.Timezone)
	require.NoError(t, e)
	expense := run(t, s, "expenses", unique(t, "dec"), ledger.Payload{Amount: "7", Currency: "CNY", IncurredAt: "2037-12-31T23:59:59.999999+08:00", Category: "period-boundary", Reason: "before January exclusive boundary"})
	before, e := s.Report(ctx, dec)
	require.NoError(t, e)
	knownFinancial(t, before.Financial.OperatingExpense.KnownSubtotal, "7.0000000000")
	run(t, s, "expense-reversals", unique(t, "jan"), ledger.Payload{TargetID: expense.ID, EffectiveAt: "2038-01-01T00:00:00+08:00", Reason: "January reversal does not rewrite December", ExpectedVersions: map[string]string{"expense:" + expense.ID: "1"}})
	run(t, s, "expenses", unique(t, "feb"), ledger.Payload{Amount: "99", Currency: "CNY", IncurredAt: "2038-02-01T00:00:00+08:00", Category: "period-boundary", Reason: "excluded from January"})
	after, e := s.Report(ctx, dec)
	require.NoError(t, e)
	knownFinancial(t, after.Financial.OperatingExpense.KnownSubtotal, "7.0000000000")
	january, e := s.Report(ctx, jan)
	require.NoError(t, e)
	knownFinancial(t, january.Financial.OperatingExpense.KnownSubtotal, "-7.0000000000")
	require.Equal(t, "-7.0000000000", financialEntrySum(t, s, january.ReportVersion, "operating_expense").StringFixed(10))
	// A real uncommitted PostgreSQL write must not leak into a report snapshot.
	tx, e := pg.BeginTx(ctx, nil)
	require.NoError(t, e)
	defer func() { _ = tx.Rollback() }()
	_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_expenses(id,amount,currency,incurred_at,category,reason) VALUES($1,2,'CNY','2038-01-02T00:00:00+08:00','isolation','transaction fixture')`, uuid.NewString())
	require.NoError(t, e)
	uncommitted, e := s.Report(ctx, jan)
	require.NoError(t, e)
	knownFinancial(t, uncommitted.Financial.OperatingExpense.KnownSubtotal, "-7.0000000000")
	require.NoError(t, tx.Commit())
	committed, e := s.Report(ctx, jan)
	require.NoError(t, e)
	knownFinancial(t, committed.Financial.OperatingExpense.KnownSubtotal, "-5.0000000000")
	stored, e := s.StoredReport(ctx, uncommitted.ReportVersion, jan)
	require.NoError(t, e)
	knownFinancial(t, stored.Financial.OperatingExpense.KnownSubtotal, "-7.0000000000")
}

func TestPostgresFinancialEntriesPagingPinnedToVersionAndMetric(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	s := ledger.NewStore(pg)
	ctx := context.Background()
	from := financialClock(t)
	p := financialPeriod(t, from)
	report, e := s.Report(ctx, p)
	require.NoError(t, e)
	// A saved synthetic immutable report tests pagination and exact version binding;
	// transaction and numerical behavior use real services in the tests above.
	for i := 0; i < 105; i++ {
		amount, currency := "0.0000000000", "CNY"
		report.FinancialEntries = append(report.FinancialEntries, ledger.FinancialEntry{EntryID: fmt.Sprint(i), Metric: "actual_cost", Money: ledger.Money{Amount: &amount, Currency: &currency, Status: "known"}})
	}
	report.ReportVersion = uuid.NewString()
	raw, e := json.Marshal(report)
	require.NoError(t, e)
	_, e = pg.Exec(`INSERT INTO operating_ledger_report_versions(id,report) VALUES($1,$2)`, report.ReportVersion, string(raw))
	require.NoError(t, e)
	first, e := s.FinancialEntries(ctx, report.ReportVersion, "actual_cost", "")
	require.NoError(t, e)
	require.Len(t, first.Items, 50)
	require.NotNil(t, first.NextCursor)
	second, e := s.FinancialEntries(ctx, report.ReportVersion, "actual_cost", *first.NextCursor)
	require.NoError(t, e)
	require.Len(t, second.Items, 50)
	last, e := s.FinancialEntries(ctx, report.ReportVersion, "actual_cost", *second.NextCursor)
	require.NoError(t, e)
	require.Len(t, last.Items, 5)
	require.Nil(t, last.NextCursor)
	_, e = s.FinancialEntries(ctx, report.ReportVersion, "gross_profit", *first.NextCursor)
	require.Error(t, e)
	_, e = s.FinancialEntries(ctx, uuid.NewString(), "actual_cost", *first.NextCursor)
	require.Error(t, e)
}

func TestPostgresFinancialDetailLimitKeepsMonthlyReportAndRefusesPartialBreakdown(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	p, e := ledger.ParsePeriod("2041-01-01T00:00:00+08:00", "2041-02-01T00:00:00+08:00", ledger.Timezone)
	require.NoError(t, e)
	_, e = pg.Exec(`INSERT INTO operating_ledger_expenses(id,amount,currency,incurred_at,category,reason) SELECT md5($1 || i::text)::uuid,1,'CNY','2041-01-01T00:00:00+08:00','limit','bounded snapshot fixture' FROM generate_series(1,5001) i`, unique(t, "limit"))
	require.NoError(t, e)
	r, e := s.Report(ctx, p)
	require.NoError(t, e)
	require.Equal(t, "5001.0000000000", r.Expenses.Amount)
	require.False(t, r.Financial.EntriesAvailable)
	require.False(t, r.Financial.Complete)
	require.Nil(t, r.Financial.OperatingExpense.KnownSubtotal.Amount)
	require.Contains(t, r.Financial.BlockedReasons, "financial_detail_limit_exceeded_narrow_period")
	require.Empty(t, r.FinancialEntries)
	_, e = s.FinancialEntries(ctx, r.ReportVersion, "operating_expense", "")
	var le *ledger.Error
	require.ErrorAs(t, e, &le)
	require.Equal(t, "LEDGER_FINANCIAL_DETAILS_UNAVAILABLE", le.Code)
}
