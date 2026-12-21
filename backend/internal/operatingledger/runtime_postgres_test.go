//go:build integration

package operatingledger_test

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestPostgresRuntimeLifecycleSnapshotReplayAndWorker(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	before, e := s.Runtime(ctx)
	require.NoError(t, e)
	require.Equal(t, "inactive", before.Status)
	out, e := s.ProcessActive(ctx, 1)
	require.NoError(t, e)
	require.False(t, out.Active)
	u := user(t, "7")
	mustExec(t, `UPDATE users SET frozen_balance=2 WHERE id=$1`, u)
	var realBefore string
	require.NoError(t, pg.QueryRow(`SELECT (balance+frozen_balance)::text FROM users WHERE id=$1`, u).Scan(&realBefore))
	p := ledger.Payload{Kind: "activate", Reason: "adopt durable projection; historical evidence remains unknown", ExpectedVersions: map[string]string{"runtime:1": "1"}}
	preview, e := s.Preview(ctx, "runtime-tester", "runtime", p)
	require.NoError(t, e)
	// A busy billing transaction must not leave half of an activation snapshot.
	blocker, e := pg.Begin()
	require.NoError(t, e)
	_, e = blocker.Exec(`UPDATE users SET balance=balance WHERE id=$1`, u)
	require.NoError(t, e)
	_, e = s.Commit(ctx, "runtime-tester", "runtime", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: "busy-activation"})
	require.Error(t, e)
	require.NoError(t, blocker.Rollback())
	state, e := s.Runtime(ctx)
	require.NoError(t, e)
	require.Equal(t, "inactive", state.Status)
	require.Nil(t, state.ActivationID)
	var n int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_activation_wallets`).Scan(&n))
	require.Zero(t, n)
	activation, e := s.Commit(ctx, "runtime-tester", "runtime", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: "activate-once"})
	require.NoError(t, e)
	state, e = s.Runtime(ctx)
	require.NoError(t, e)
	require.Equal(t, "active", state.Status)
	require.Equal(t, activation.ID, *state.ActivationID)
	require.Equal(t, "2", state.Version)
	var seq int64
	var snap, real string
	require.NoError(t, pg.QueryRow(`SELECT event_seq,(available+frozen)::text FROM operating_ledger_activation_wallets WHERE activation_id=$1 AND user_id=$2`, activation.ID, u).Scan(&seq, &snap))
	require.NoError(t, pg.QueryRow(`SELECT (balance+frozen_balance)::text FROM users WHERE id=$1`, u).Scan(&real))
	require.Equal(t, realBefore, real)
	require.True(t, decimal.RequireFromString(real).Equal(decimal.RequireFromString(snap)), "snapshot must preserve the exact numeric wallet balance")
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM users u LEFT JOIN operating_ledger_activation_wallets a ON a.activation_id=$1 AND a.user_id=u.id WHERE a.user_id IS NULL`, activation.ID).Scan(&n))
	require.Zero(t, n)
	again, e := s.Commit(ctx, "runtime-tester", "runtime", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: "activate-once"})
	require.NoError(t, e)
	require.Equal(t, activation, again)
	mustExec(t, `UPDATE users SET balance=balance+1 WHERE id=$1`, u)
	var afterSeq int64
	require.NoError(t, pg.QueryRow(`SELECT event_seq FROM operating_ledger_wallets WHERE user_id=$1`, u).Scan(&afterSeq))
	require.Greater(t, afterSeq, seq)
	var saved string
	require.NoError(t, pg.QueryRow(`SELECT (available+frozen)::text FROM operating_ledger_activation_wallets WHERE activation_id=$1 AND user_id=$2`, activation.ID, u).Scan(&saved))
	require.Equal(t, snap, saved)
	_, e = pg.Exec(`UPDATE operating_ledger_activation_wallets SET available=0 WHERE activation_id=$1`, activation.ID)
	require.Error(t, e)
	// Paused processing cannot advance a wallet, resume never replaces cutover.
	run(t, s, "runtime", unique(t, "pause"), ledger.Payload{Kind: "pause", Reason: "pause projection", ExpectedVersions: map[string]string{"runtime:1": "2"}})
	out, e = s.ProcessActive(ctx, 1)
	require.NoError(t, e)
	require.False(t, out.Active)
	require.Zero(t, out.AttemptedWallets)
	run(t, s, "runtime", unique(t, "resume"), ledger.Payload{Kind: "resume", Reason: "resume same snapshot", ExpectedVersions: map[string]string{"runtime:1": "3"}})
	resumed, e := s.Runtime(ctx)
	require.NoError(t, e)
	require.Equal(t, state.ActivationID, resumed.ActivationID)
	require.Equal(t, state.ActivatedAt, resumed.ActivatedAt)
	// Another instance already holds the transaction leader lock.
	leader, e := pg.Begin()
	require.NoError(t, e)
	_, e = leader.Exec(`SELECT pg_advisory_xact_lock(1396853831,1)`)
	require.NoError(t, e)
	out, e = s.ProcessActive(ctx, 1)
	require.NoError(t, e)
	require.False(t, out.Leader)
	require.NoError(t, leader.Rollback())
	// Missing captured billing identity fails only its wallet and preserves seq.
	bad := user(t, "0")
	mustExec(t, `UPDATE users SET balance=1 WHERE id=$1`, bad)
	tx, e := pg.Begin()
	require.NoError(t, e)
	source, _ := json.Marshal(map[string]string{"kind": "usage", "user_id": strconv.FormatInt(bad, 10)})
	_, e = tx.Exec(`SELECT set_config('sub2api.ledger_source',$1,true)`, string(source))
	require.NoError(t, e)
	_, e = tx.Exec(`UPDATE users SET balance=0 WHERE id=$1`, bad)
	require.NoError(t, e)
	require.NoError(t, tx.Commit())
	good := user(t, "0")
	mustExec(t, `UPDATE users SET balance=1 WHERE id=$1`, good)
	mustExec(t, `UPDATE operating_ledger_runtime SET last_wallet_id=$1 WHERE id=1`, bad-1)
	out, e = s.ProcessActive(ctx, 2)
	require.NoError(t, e)
	require.Equal(t, 2, out.AttemptedWallets)
	require.Equal(t, 1, out.FailedWallets)
	var done, pending int64
	require.NoError(t, pg.QueryRow(`SELECT processed_seq,event_seq FROM operating_ledger_wallets WHERE user_id=$1`, good).Scan(&done, &pending))
	require.Equal(t, pending, done)
	require.NoError(t, pg.QueryRow(`SELECT processed_seq FROM operating_ledger_wallets WHERE user_id=$1`, bad).Scan(&done))
	require.Zero(t, done)
	state, e = s.Runtime(ctx)
	require.NoError(t, e)
	require.Equal(t, "1", state.FailedWallets)
	require.NotNil(t, state.LastAttemptAt)
	// Repair by supplying missing capture data; retry resumes exactly once.
	mustExec(t, `INSERT INTO operating_ledger_billing_facts(event_id,user_id,item_order,request_id,api_key_id,balance_charge,benefit_charge,subscription_charge,phase) SELECT event_id,user_id,0,$2,930001,1,0,0,'settle' FROM operating_ledger_events WHERE user_id=$1 AND source->>'kind'='usage'`, bad, unique(t, "repair"))
	mustExec(t, `UPDATE operating_ledger_runtime SET last_wallet_id=$1 WHERE id=1`, bad-1)
	out, e = s.ProcessActive(ctx, 1)
	require.NoError(t, e)
	require.Zero(t, out.FailedWallets)
	require.NoError(t, pg.QueryRow(`SELECT processed_seq,event_seq FROM operating_ledger_wallets WHERE user_id=$1`, bad).Scan(&done, &pending))
	require.Equal(t, pending, done)
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_projection_failures WHERE user_id=$1`, bad).Scan(&n))
	require.Zero(t, n)
	var allocations int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_allocations a JOIN operating_ledger_events e USING(event_id) WHERE e.user_id=$1 AND a.kind='consume'`, bad).Scan(&allocations))
	require.Equal(t, 1, allocations)
	// Snapshot retention cannot remove current cursors or immutable report versions.
	expired := "a7aa67c6-40de-4265-83f7-43fcc13461fa"
	current := "77398c76-03be-4b0a-90ad-acf3e3358845"
	mustExec(t, `INSERT INTO operating_ledger_read_snapshots(token,actor,kind,filters,rows,expires_at) VALUES($1,'retention','sales','','[]',clock_timestamp()-interval '1 minute'),($2,'retention','sales','','[]',clock_timestamp()+interval '1 hour')`, expired, current)
	count, err := s.CleanupReadSnapshots(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, count, int64(1))
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_read_snapshots WHERE token=$1`, current).Scan(&n))
	require.Equal(t, 1, n)
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_read_snapshots WHERE token=$1`, expired).Scan(&n))
	require.Zero(t, n)
	// A subsequent tick, or full worker stop, cannot duplicate the same sequence.
	mustExec(t, `UPDATE operating_ledger_runtime SET last_wallet_id=$1 WHERE id=1`, bad-1)
	_, e = s.ProcessActive(ctx, 1)
	require.NoError(t, e)
	var repeated int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_allocations a JOIN operating_ledger_events e USING(event_id) WHERE e.user_id=$1 AND a.kind='consume'`, bad).Scan(&repeated))
	require.Equal(t, allocations, repeated)
	stop := s.StartRuntimeWorker()
	started := time.Now()
	stop()
	stop()
	require.Less(t, time.Since(started), 2*time.Second)
	state, e = s.Runtime(ctx)
	require.NoError(t, e)
	run(t, s, "runtime", unique(t, "final-pause"), ledger.Payload{Kind: "pause", Reason: "leave fixture paused", ExpectedVersions: map[string]string{"runtime:1": state.Version}})
}
