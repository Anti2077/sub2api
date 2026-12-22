//go:build integration

package operatingledger_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/stretchr/testify/require"
)

func TestPostgresSummaryDedupBoundariesAndUnknown(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u := user(t, "0")
	var account int64
	require.NoError(t, pg.QueryRow(`INSERT INTO accounts(name,platform,type,status,schedulable) VALUES($1,'openai','apikey','inactive',false) RETURNING id`, unique(t, "summary-account")).Scan(&account))
	t.Cleanup(func() {
		_, err := pg.Exec(`DELETE FROM accounts WHERE id=$1`, account)
		require.NoError(t, err)
		_, err = pg.Exec(`DELETE FROM api_keys WHERE user_id=$1`, u)
		require.NoError(t, err)
		_, err = pg.Exec(`DELETE FROM users WHERE id=$1`, u)
		require.NoError(t, err)
	})
	var keys [2]int64
	for i := range keys {
		require.NoError(t, pg.QueryRow(`INSERT INTO api_keys(user_id,key,name,status) VALUES($1,$2,'isolated-summary','inactive') RETURNING id`, u, unique(t, fmt.Sprint(i))).Scan(&keys[i]))
	}
	p, err := ledger.ParsePeriod("2020-06-01T00:00:00+08:00", "2020-07-01T00:00:00+08:00", ledger.Timezone)
	require.NoError(t, err)
	reader := ledger.NewReader(pg)
	empty, err := reader.Summary(ctx, p)
	require.NoError(t, err)
	require.Equal(t, "0", empty.ObservedRequestCount)
	prefix := fmt.Sprintf("summary-%d-", time.Now().UnixNano())
	rows := []struct {
		key     int
		request any
		at      time.Time
	}{
		{0, prefix + "before", p.From.Add(-time.Microsecond)},
		{0, prefix + "same", p.From},
		{1, prefix + "same", p.From.Add(time.Second)},
		{0, nil, p.From.Add(2 * time.Second)},
		{0, nil, p.From.Add(3 * time.Second)},
		{1, nil, p.From.Add(4 * time.Second)},
		{0, "", p.From.Add(5 * time.Second)},
		{1, "", p.From.Add(6 * time.Second)},
		{0, prefix + "Case", p.From.Add(7 * time.Second)},
		{0, prefix + "case", p.From.Add(8 * time.Second)},
		{0, prefix + "same ", p.From.Add(9 * time.Second)},
		{0, prefix + "end", p.To},
	}
	for _, row := range rows {
		mustExec(t, `INSERT INTO usage_logs(user_id,api_key_id,account_id,model,request_id,created_at) VALUES($1,$2,$3,'isolated-summary',$4,$5)`, u, keys[row.key], account, row.request, row.at)
	}
	report, err := reader.Summary(ctx, p)
	require.NoError(t, err)
	require.Equal(t, "9", report.ObservedRequestCount, "NULL duplicates collapse per key, empty IDs differ from NULL, keys/case/space/boundaries retain original semantics")
	var original string
	require.NoError(t, pg.QueryRowContext(ctx, `SELECT COUNT(DISTINCT(api_key_id,request_id))::text FROM usage_logs WHERE created_at >= $1 AND created_at < $2 AND created_at <= statement_timestamp()`, p.From, p.To).Scan(&original))
	require.Equal(t, original, report.ObservedRequestCount)
	require.False(t, report.AsOf.IsZero())
	require.Equal(t, p, report.Period)
	require.Nil(t, report.ActualCost.Amount)
	require.Equal(t, "unknown", report.ActualCost.Status)
	require.Nil(t, report.KnownMargin.Amount)
	require.Equal(t, "unknown", report.KnownMargin.Status)
	require.Nil(t, report.ReportVersion)
	require.Nil(t, report.ProcessedWatermark)
	require.Equal(t, "9", *report.Completeness["requests"].Denominator)
	// The report's database observation time also excludes future-dated usage.
	now := time.Now().UTC()
	futurePeriod, err := ledger.ParsePeriod(now.Add(-time.Hour).Format(time.RFC3339Nano), now.Add(48*time.Hour).Format(time.RFC3339Nano), ledger.Timezone)
	require.NoError(t, err)
	before, err := reader.Summary(ctx, futurePeriod)
	require.NoError(t, err)
	mustExec(t, `INSERT INTO usage_logs(user_id,api_key_id,account_id,model,request_id,created_at) VALUES($1,$2,$3,'isolated-summary',$4,$5)`, u, keys[0], account, prefix+"future", now.Add(24*time.Hour))
	after, err := reader.Summary(ctx, futurePeriod)
	require.NoError(t, err)
	require.Equal(t, before.ObservedRequestCount, after.ObservedRequestCount)
}
