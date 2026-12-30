package operatingledger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func monthlyTestPeriod(t *testing.T) Period {
	t.Helper()
	p, err := ParsePeriod("2026-12-01T00:00:00+08:00", "2027-01-01T00:00:00+08:00", Timezone)
	require.NoError(t, err)
	return p
}

func TestMonthlySnapshotIdentityAndFreshness(t *testing.T) {
	p := monthlyTestPeriod(t)
	now := time.Now().UTC()
	id := uuid.NewString()
	base := MonthlyReport{Period: p, ReportVersion: id, AsOf: now.Add(-time.Minute)}
	require.True(t, usableMonthlyReport(&base, id, p, now))
	for _, change := range []func(*MonthlyReport){
		func(r *MonthlyReport) { r.ReportVersion = uuid.NewString() },
		func(r *MonthlyReport) { r.Period.From = p.From.Add(time.Second) },
		func(r *MonthlyReport) { r.Period.To = p.To.Add(time.Second) },
		func(r *MonthlyReport) { r.Period.Timezone = "UTC" },
		func(r *MonthlyReport) { r.AsOf = now.Add(-monthlyMaxAge) },
		func(r *MonthlyReport) { r.AsOf = now.Add(time.Second) },
		func(r *MonthlyReport) { r.AsOf = time.Time{} },
	} {
		r := base
		change(&r)
		require.False(t, usableMonthlyReport(&r, id, p, now))
	}
}

func TestMonthlyFreshReadOnlyUsesExactKey(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	p := monthlyTestPeriod(t)
	now := time.Now().UTC()
	r := MonthlyReport{Period: p, ReportVersion: uuid.NewString(), AsOf: now.Add(-time.Minute), ActualCost: Money{Status: "unknown"}}
	raw, err := json.Marshal(r)
	require.NoError(t, err)
	mock.ExpectQuery("SELECT q.report_id::text,q.failure_code").WithArgs(monthlyScope, p.From.UTC().Format(time.RFC3339Nano), p.To.UTC().Format(time.RFC3339Nano), Timezone, monthlyFormat).
		WillReturnRows(sqlmock.NewRows([]string{"id", "failure", "retry", "now"}).AddRow(r.ReportVersion, nil, now, now))
	mock.ExpectQuery("SELECT report FROM operating_ledger_report_versions").WithArgs(r.ReportVersion).
		WillReturnRows(sqlmock.NewRows([]string{"report"}).AddRow(raw))
	read, err := NewStore(db).Monthly(context.Background(), p)
	require.NoError(t, err)
	require.Equal(t, r.ReportVersion, read.ReportVersion)
	require.Nil(t, read.ActualCost.Amount)
	require.NoError(t, mock.ExpectationsWereMet())
	mock.ExpectClose()
}

func TestSummaryCutoverDoesNotAssertCompleteMoney(t *testing.T) {
	for _, runtime := range []string{"inactive", "active", "paused"} {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		p := monthlyTestPeriod(t)
		mock.ExpectQuery(regexp.QuoteMeta(summarySQL)).WithArgs(p.From.UTC(), p.To.UTC()).
			WillReturnRows(sqlmock.NewRows([]string{"n", "as_of", "cutover"}).AddRow(17, time.Now(), true))
		mock.ExpectQuery("SELECT \\(SELECT COALESCE\\(SUM\\(amount\\),0\\)::text FROM operating_ledger_cash").WithArgs(p.From, p.To).WillReturnRows(sqlmock.NewRows([]string{"cash_in", "cash_out", "expenses"}).AddRow("12.5", "3", "2"))
		mock.ExpectQuery("SELECT r.status,v.version::text").WillReturnRows(sqlmock.NewRows([]string{"status", "version", "activation_id", "activated_at", "policy", "snapshot_wallets", "pending_wallets", "pending_events", "failed_wallets", "last_attempt_at", "last_success_at"}).AddRow(runtime, "2", nil, nil, "shadow_fifo_v1", "0", "0", "0", "0", nil, time.Now()))
		mock.ExpectQuery("SELECT COALESCE.*FROM usage_logs WHERE created_at").WithArgs(p.From.UTC(), p.To.UTC()).WillReturnRows(sqlmock.NewRows([]string{"amount", "count"}).AddRow("2.5", 17))
		mock.ExpectQuery("SELECT DISTINCT u.account_id::text").WithArgs(p.From.UTC(), p.To.UTC()).WillReturnRows(sqlmock.NewRows([]string{"account_id", "name"}))
		r, err := NewReader(db).Summary(context.Background(), p)
		require.NoError(t, err)
		require.Equal(t, "17", r.ObservedRequestCount)
		require.Equal(t, "shadow_unreconciled", r.LedgerStatus)
		require.Equal(t, "recorded_unreconciled", r.FinancialCutoverStatus)
		require.Equal(t, runtime, r.Runtime.Status)
		require.Equal(t, "12.5000000000", *r.RecordedSubtotals.CashIn.Amount)
		require.Nil(t, r.ActualCost.Amount)
		require.Equal(t, "unknown", r.ActualCost.Status)
		require.NotContains(t, r.Warnings, NotInitialized)
		require.NoError(t, mock.ExpectationsWereMet())
		mock.ExpectClose()
		require.NoError(t, db.Close())
	}
}

func TestReadStageDiagnosticDoesNotLogDriverSecrets(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	err := errors.Join(errors.New("password=do-not-log"), &pq.Error{Code: "42703", Message: "SQL contains secret-data", Detail: "private token"})
	LogReadStage("request-123", "summary", time.Now(), err)
	require.Contains(t, buf.String(), "sqlstate=42703")
	require.Contains(t, buf.String(), "error_code=undefined_column")
	require.Contains(t, buf.String(), "correlation_id=request-123")
	require.NotContains(t, buf.String(), "do-not-log")
	require.NotContains(t, buf.String(), "secret-data")
	require.NotContains(t, buf.String(), "private token")
}
