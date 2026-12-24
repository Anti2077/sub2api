//go:build integration

package operatingledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestPostgresMonthlyQueueDeduplicatesAndPublishesPeriodBoundSnapshot(t *testing.T) {
	dsn := os.Getenv("LEDGER_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated local LEDGER_TEST_DSN required for direct queue integration test")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := NewStore(db)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err = db.ExecContext(ctx, `DELETE FROM operating_ledger_monthly_reads`)
	require.NoError(t, err)
	p := Period{From: time.Date(2001, 12, 1, 0, 0, 0, 0, time.FixedZone("CST", 8*3600)), To: time.Date(2002, 1, 1, 0, 0, 0, 0, time.FixedZone("CST", 8*3600)), Timezone: Timezone}
	first, err := s.Monthly(ctx, p)
	var pending *Error
	require.ErrorAs(t, err, &pending)
	require.Equal(t, "LEDGER_REPORT_PENDING", pending.Code)
	require.Nil(t, first)
	_, err = s.Monthly(ctx, p)
	require.ErrorAs(t, err, &pending)
	var jobs int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM operating_ledger_monthly_reads WHERE scope=$1 AND period_from=$2 AND period_to=$3 AND timezone=$4 AND format_version=$5`, monthlyScope, p.From.UTC().Format(time.RFC3339Nano), p.To.UTC().Format(time.RFC3339Nano), Timezone, monthlyFormat).Scan(&jobs))
	require.Equal(t, 1, jobs, "identical period and global scope must coalesce")

	worked, err := s.refreshMonthly(ctx, func(ctx context.Context, p Period) (*MonthlyReport, error) {
		id := uuid.NewString()
		r := &MonthlyReport{Period: p, ReportVersion: id, AsOf: time.Now().UTC(), LedgerStatus: "not_initialized", ActualCost: Money{Status: "unknown", Reason: NotInitialized}}
		body, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		_, err = db.ExecContext(ctx, `INSERT INTO operating_ledger_report_versions(id,report) VALUES($1,$2)`, id, string(body))
		return r, err
	})
	require.NoError(t, err)
	require.True(t, worked)
	read, err := s.Monthly(ctx, p)
	require.NoError(t, err)
	require.NotNil(t, read)
	require.True(t, p.From.Equal(read.Period.From))
	require.True(t, p.To.Equal(read.Period.To))
	require.Equal(t, Timezone, read.Period.Timezone)
	require.Nil(t, read.ActualCost.Amount)

	other := p
	other.To = other.To.Add(24 * time.Hour)
	_, err = s.Monthly(ctx, other)
	require.ErrorAs(t, err, &pending)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM operating_ledger_monthly_reads WHERE scope=$1 AND format_version=$2`, monthlyScope, monthlyFormat).Scan(&jobs))
	require.Equal(t, 2, jobs, "a different period must not reuse the completed snapshot")
	require.Zero(t, db.Stats().WaitCount, "worker must release the only connection before compute")
}

func TestPostgresMonthlyFailureBackoffAndExpiredLeaseRecovery(t *testing.T) {
	dsn := os.Getenv("LEDGER_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated local LEDGER_TEST_DSN required for direct queue integration test")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := NewStore(db)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err = db.ExecContext(ctx, `DELETE FROM operating_ledger_monthly_reads`)
	require.NoError(t, err)
	p := Period{From: time.Date(2003, 12, 1, 0, 0, 0, 0, time.FixedZone("CST", 8*3600)), To: time.Date(2004, 1, 1, 0, 0, 0, 0, time.FixedZone("CST", 8*3600)), Timezone: Timezone}
	_, err = s.Monthly(ctx, p)
	var pending *Error
	require.ErrorAs(t, err, &pending)
	_, err = s.refreshMonthly(ctx, func(context.Context, Period) (*MonthlyReport, error) { return nil, context.DeadlineExceeded })
	require.ErrorIs(t, err, context.DeadlineExceeded)
	_, err = db.ExecContext(ctx, `UPDATE operating_ledger_monthly_reads SET retry_after=clock_timestamp()+interval '10 minutes' WHERE scope=$1 AND period_from=$2 AND period_to=$3 AND timezone=$4 AND format_version=$5`, monthlyScope, p.From.UTC().Format(time.RFC3339Nano), p.To.UTC().Format(time.RFC3339Nano), Timezone, monthlyFormat)
	require.NoError(t, err)
	_, err = s.Monthly(ctx, p)
	var failed *Error
	require.ErrorAs(t, err, &failed)
	require.Equal(t, "LEDGER_REPORT_TIMEOUT", failed.Code)

	// Once the retry delay elapses, the same range may be queued again. An
	// expired worker lease is then reclaimable after an interrupted process.
	_, err = db.ExecContext(ctx, `UPDATE operating_ledger_monthly_reads SET retry_after=clock_timestamp()-interval '1 second',requested=TRUE,lease_token=$6,lease_until=clock_timestamp()-interval '1 second' WHERE scope=$1 AND period_from=$2 AND period_to=$3 AND timezone=$4 AND format_version=$5`, monthlyScope, p.From.UTC().Format(time.RFC3339Nano), p.To.UTC().Format(time.RFC3339Nano), Timezone, monthlyFormat, uuid.NewString())
	require.NoError(t, err)
	worked, err := s.refreshMonthly(ctx, func(ctx context.Context, p Period) (*MonthlyReport, error) {
		id := uuid.NewString()
		r := &MonthlyReport{Period: p, ReportVersion: id, AsOf: time.Now().UTC(), LedgerStatus: "not_initialized", ActualCost: Money{Status: "unknown", Reason: NotInitialized}}
		body, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		_, err = db.ExecContext(ctx, `INSERT INTO operating_ledger_report_versions(id,report) VALUES($1,$2)`, id, string(body))
		return r, err
	})
	require.NoError(t, err)
	require.True(t, worked)
	read, err := s.Monthly(ctx, p)
	require.NoError(t, err)
	require.NotNil(t, read)
	require.Nil(t, read.ActualCost.Amount)
}
