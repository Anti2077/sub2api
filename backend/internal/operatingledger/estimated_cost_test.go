package operatingledger

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestEstimatedCostsReportsAmountAndPendingImageAccounts(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		mock.ExpectClose()
		require.NoError(t, db.Close())
	})
	p, err := ParsePeriod("2026-12-01T00:00:00+08:00", "2027-01-01T00:00:00+08:00", Timezone)
	require.NoError(t, err)
	mock.ExpectQuery("SELECT COALESCE.*FROM usage_logs WHERE created_at").WithArgs(p.From.UTC(), p.To.UTC()).WillReturnRows(sqlmock.NewRows([]string{"amount", "count"}).AddRow("4.2500000000", 3))
	mock.ExpectQuery("SELECT DISTINCT u.account_id::text").WithArgs(p.From.UTC(), p.To.UTC()).WillReturnRows(sqlmock.NewRows([]string{"account_id", "name"}).AddRow("91", "image-account"))
	r, err := NewReader(db).EstimatedCosts(context.Background(), p)
	require.NoError(t, err)
	require.Equal(t, "cost-estimate-v1", r.ReportVersion)
	require.Equal(t, "4.2500000000", *r.EstimatedUpstreamCostByCurrency[0].Amount)
	require.Equal(t, "pending", r.EstimatedUpstreamCostByCurrency[0].Status)
	require.Nil(t, r.EstimatedUpstreamCostCNY.Amount)
	require.Equal(t, "91", r.PendingImageMultiplierAccounts[0].AccountID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestEstimatedRequestCostUsesTotalAndAccountMultiplier(t *testing.T) {
	total, _ := decimal.NewFromString("1.25")
	multiplier, _ := decimal.NewFromString("1.2")
	require.Equal(t, "1.5000000000", estimatedRequestCost(total, multiplier).StringFixed(10))
}
