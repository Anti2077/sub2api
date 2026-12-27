package operatingledger

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestParsePeriod(t *testing.T) {
	p, err := ParsePeriod("2026-12-01T00:00:00+08:00", "2027-01-01T00:00:00+08:00", Timezone)
	require.NoError(t, err)
	require.Equal(t, "2026-11-30T16:00:00Z", p.From.UTC().Format(time.RFC3339))
	require.Equal(t, "2026-12-31T16:00:00Z", p.To.UTC().Format(time.RFC3339))
	for _, tc := range [][3]string{
		{"", "2027-01-01T00:00:00Z", Timezone},
		{"2026-12-01", "2027-01-01", Timezone},
		{"2027-01-01T00:00:00Z", "2026-12-01T00:00:00Z", Timezone},
		{"2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z", Timezone},
		{"2025-01-01T00:00:00Z", "2027-01-01T00:00:00Z", Timezone},
		{"2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z", "UTC"},
	} {
		_, err := ParsePeriod(tc[0], tc[1], tc[2])
		require.ErrorIs(t, err, ErrInvalidPeriod)
	}
}
func TestSummaryUnknownIsNotZeroAndEmptyIsNotComplete(t *testing.T) {
	for _, count := range []int64{0, 7, 9007199254740993} {
		t.Run(time.Duration(count).String(), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() {
				mock.ExpectClose()
				require.NoError(t, db.Close())
			})
			p, err := ParsePeriod("2026-12-01T00:00:00+08:00", "2027-01-01T00:00:00+08:00", Timezone)
			require.NoError(t, err)
			asOf := time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC)
			mock.ExpectQuery(regexp.QuoteMeta(summarySQL)).WithArgs(p.From.UTC(), p.To.UTC()).WillReturnRows(sqlmock.NewRows([]string{"n", "as_of", "cutover"}).AddRow(count, asOf, false))
			mock.ExpectQuery("SELECT \\(SELECT COALESCE\\(SUM\\(amount\\),0\\)::text FROM operating_ledger_cash").WithArgs(p.From, p.To).WillReturnRows(sqlmock.NewRows([]string{"cash_in", "cash_out", "expenses"}).AddRow("0", "0", "0"))
			mock.ExpectQuery("SELECT r.status,v.version::text").WillReturnRows(sqlmock.NewRows([]string{"status", "version", "activation_id", "activated_at", "policy", "snapshot_wallets", "pending_wallets", "pending_events", "failed_wallets", "last_attempt_at", "last_success_at"}).AddRow("active", "2", nil, nil, "shadow_fifo_v1", "0", "0", "0", "0", nil, asOf))
			mock.ExpectQuery("SELECT COALESCE.*FROM usage_logs WHERE created_at").WithArgs(p.From.UTC(), p.To.UTC()).WillReturnRows(sqlmock.NewRows([]string{"amount", "count"}).AddRow("0", count))
			mock.ExpectQuery("SELECT DISTINCT u.account_id::text").WithArgs(p.From.UTC(), p.To.UTC()).WillReturnRows(sqlmock.NewRows([]string{"account_id", "name"}))
			result, err := NewReader(db).Summary(context.Background(), p)
			require.NoError(t, err)
			require.Equal(t, asOf, result.AsOf)
			require.Equal(t, "not_initialized", result.LedgerStatus)
			require.Equal(t, "not_initialized", result.FinancialCutoverStatus)
			require.Equal(t, "active", result.Runtime.Status)
			require.Equal(t, "known", result.RecordedSubtotals.CashIn.Status)
			require.Equal(t, "0.0000000000", *result.RecordedSubtotals.CashIn.Amount)
			require.False(t, result.RecordedSubtotals.Complete)
			require.Nil(t, result.ReportVersion)
			require.Nil(t, result.ProcessedWatermark)
			require.Nil(t, result.PendingCount)
			for _, m := range []Money{result.RecognizedRevenue, result.ActualCost, result.OperatingExpense, result.CashIn, result.CashOut, result.KnownMargin} {
				require.Nil(t, m.Amount)
				require.Nil(t, m.Currency)
				require.Equal(t, "unknown", m.Status)
			}
			if count == 0 {
				require.Nil(t, result.Completeness["requests"].Ratio)
				require.Equal(t, "not_applicable", result.Completeness["requests"].Status)
			} else {
				require.Equal(t, "0.0000000000", *result.Completeness["requests"].Ratio)
			}
			require.Nil(t, result.Completeness["paired_margin"].Ratio)
			payload, err := json.Marshal(result)
			require.NoError(t, err)
			require.Contains(t, string(payload), `"amount":null`)
			if count > 9007199254740992 {
				require.Contains(t, string(payload), `"observed_request_count":"9007199254740993"`)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
	zero, currency := "0.00", "CNY"
	b, err := json.Marshal(Money{Amount: &zero, Currency: &currency, Status: "known"})
	require.NoError(t, err)
	require.Contains(t, string(b), `"amount":"0.00"`)
}
func TestSummaryQueryFailureAndCancellation(t *testing.T) {
	p, err := ParsePeriod("2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z", "")
	require.NoError(t, err)
	for _, failure := range []error{errors.New("query unavailable"), context.Canceled} {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		mock.ExpectQuery(regexp.QuoteMeta(summarySQL)).WithArgs(p.From.UTC(), p.To.UTC()).WillReturnError(failure)
		result, err := NewReader(db).Summary(context.Background(), p)
		require.ErrorIs(t, err, failure)
		require.Nil(t, result)
		require.NoError(t, mock.ExpectationsWereMet())
		mock.ExpectClose()
		require.NoError(t, db.Close())
	}
	result, err := NewReader(nil).Summary(context.Background(), p)
	require.Error(t, err)
	require.Nil(t, result)
}
func TestCapabilitiesDoesNotEnableUnconfirmedPolicies(t *testing.T) {
	c := ReadCapabilities()
	require.True(t, c.ReadOnly)
	require.False(t, c.Features["fifo"])
	require.False(t, c.Features["monetary_reporting"])
	require.Empty(t, c.PolicyVersions)
	require.Nil(t, c.Cutover)
	require.Empty(t, c.Currencies)
}
