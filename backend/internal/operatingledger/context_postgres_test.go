//go:build integration

package operatingledger_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/rewards"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPostgresRequestContextSubscriptionBenefitConservationAndRetry(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	u := user(t, "5")
	var group, subscription int64
	require.NoError(t, pg.QueryRow(`INSERT INTO groups(name) VALUES($1) RETURNING id`, unique(t, "context-group")).Scan(&group))
	require.NoError(t, pg.QueryRow(`INSERT INTO user_subscriptions(user_id,group_id,starts_at,expires_at) VALUES($1,$2,now()-interval '1 day',now()+interval '30 days') RETURNING id`, u, group).Scan(&subscription))
	repo := repository.NewUsageBillingRepository(nil, pg)
	rate := 0.5
	// The test injects a capture fixture into the normal settlement path; the
	// durable reward receipt, subscription usage and ledger are real PG writes.
	cmd := &service.UsageBillingCommand{UserID: u, APIKeyID: 960001, RequestID: unique(t, "subscription-reward"), SubscriptionID: &subscription, SubscriptionCost: 1, Model: "test-model", AccountID: 3000000001, RewardTextCost: 1, RewardBaseRate: 1, RewardCapture: &rewards.Capture{UserID: u, GroupID: group, Model: "test-model", At: time.Now(), Rate: &rate, Cards: []int64{}, TextOnly: true}}
	r, e := repo.Apply(ctx, cmd)
	require.NoError(t, e)
	require.True(t, r.Applied)
	r, e = repo.Apply(ctx, cmd)
	require.NoError(t, e)
	require.False(t, r.Applied)
	var fact int64
	var benefit, sub, balance string
	require.NoError(t, pg.QueryRow(`SELECT id,benefit_charge::text,subscription_charge::text,balance_charge::text FROM operating_ledger_billing_facts WHERE api_key_id=$1 AND request_id=$2`, cmd.APIKeyID, cmd.RequestID).Scan(&fact, &benefit, &sub, &balance))
	require.Equal(t, "0.5000000000", benefit)
	require.Equal(t, "0.5000000000", sub)
	require.Equal(t, "0.0000000000", balance)
	var original, settled, contextBenefit string
	var account int64
	var subscriptionSnapshot, rewardSnapshot []byte
	require.NoError(t, pg.QueryRow(`SELECT original_subscription_credit::text,settled_subscription_credit::text,benefit_credit::text,account_id,subscription_snapshot,reward_snapshot FROM operating_ledger_request_contexts WHERE billing_fact_id=$1`, fact).Scan(&original, &settled, &contextBenefit, &account, &subscriptionSnapshot, &rewardSnapshot))
	require.Equal(t, "1.0000000000", original)
	require.Equal(t, sub, settled)
	require.Equal(t, benefit, contextBenefit)
	require.Equal(t, int64(3000000001), account)
	var snapshot map[string]any
	require.NoError(t, json.Unmarshal(subscriptionSnapshot, &snapshot))
	require.Equal(t, "active", snapshot["status"])
	require.NoError(t, json.Unmarshal(rewardSnapshot, &snapshot))
	require.Equal(t, "0.50000000", snapshot["benefit_credit"])
	// Later expiration or usage edits cannot reclassify this request snapshot.
	mustExec(t, `UPDATE user_subscriptions SET status='expired' WHERE id=$1`, subscription)
	var preserved []byte
	require.NoError(t, pg.QueryRow(`SELECT subscription_snapshot FROM operating_ledger_request_contexts WHERE billing_fact_id=$1`, fact).Scan(&preserved))
	require.JSONEq(t, string(subscriptionSnapshot), string(preserved))
	_, e = pg.Exec(`UPDATE operating_ledger_request_contexts SET model=model WHERE billing_fact_id=$1`, fact)
	require.Error(t, e)
	// Batch and single settlement preserve the same original=paid+benefit rule.
	cmd2 := *cmd
	cmd2.RequestID, cmd2.RequestFingerprint = unique(t, "subscription-batch"), ""
	cmd3 := *cmd
	cmd3.RequestID, cmd3.RequestFingerprint = unique(t, "subscription-free"), ""
	free := *cmd.RewardCapture
	free.Free = true
	cmd3.RewardCapture = &free
	out, e := repo.ApplyBatch(ctx, []*service.UsageBillingCommand{&cmd2, &cmd3})
	require.NoError(t, e)
	for _, item := range out {
		require.NoError(t, item.Err)
		require.True(t, item.Result.Applied)
	}
	var n int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_billing_facts f JOIN operating_ledger_request_contexts c ON c.billing_fact_id=f.id WHERE f.user_id=$1 AND c.original_subscription_credit=c.settled_subscription_credit+c.benefit_credit AND f.benefit_charge=c.benefit_credit`, u).Scan(&n))
	require.Equal(t, 3, n)
	require.NoError(t, pg.QueryRow(`SELECT balance::text FROM users WHERE id=$1`, u).Scan(&balance))
	require.Equal(t, "5.00000000", balance)
	require.NoError(t, pg.QueryRow(`SELECT daily_usage_usd::text FROM user_subscriptions WHERE id=$1`, subscription).Scan(&sub))
	require.Equal(t, "1.0000000000", sub)
	store := ledger.NewStore(pg)
	page, e := store.List(ctx, "tester", "request-facts", "wallet", fmt.Sprint(u), "")
	require.NoError(t, e)
	require.Len(t, page.Items, 3)
	for _, raw := range page.Items {
		var row map[string]any
		require.NoError(t, json.Unmarshal(raw, &row))
		require.Equal(t, "captured", row["context_status"])
		require.Nil(t, row["recognized_revenue"])
		require.Nil(t, row["actual_cost"])
	}
	period, e := ledger.ParsePeriod(time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano), time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano), ledger.Timezone)
	require.NoError(t, e)
	old, e := store.Report(ctx, period)
	require.NoError(t, e)
	require.False(t, old.RequestContexts.Complete)
	missingBefore, e := strconv.Atoi(old.RequestContexts.MissingContexts)
	require.NoError(t, e)
	// A historical fact has no immutable source snapshot: later live metadata
	// cannot silently make its original identity or financial evidence known.
	mustExec(t, `INSERT INTO operating_ledger_billing_facts(user_id,api_key_id,request_id,phase,item_order,balance_charge,benefit_charge,subscription_charge) VALUES($1,960003,$2,'settle',0,0,0,1)`, u, unique(t, "legacy-context"))
	current, e := store.Report(ctx, period)
	require.NoError(t, e)
	require.Equal(t, strconv.Itoa(missingBefore+1), current.RequestContexts.MissingContexts)
	saved, e := store.StoredReport(ctx, old.ReportVersion, period)
	require.NoError(t, e)
	require.Equal(t, old.RequestContexts, saved.RequestContexts)
}

func TestPostgresRequestContextFailureRollsBackWalletAndDedup(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	u := user(t, "2")
	repo := repository.NewUsageBillingRepository(nil, pg)
	mustExec(t, `CREATE FUNCTION ledger_test_context_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected context failure'; END $$`)
	mustExec(t, `CREATE TRIGGER ledger_test_context_failure BEFORE INSERT ON operating_ledger_request_contexts FOR EACH ROW EXECUTE FUNCTION ledger_test_context_fail()`)
	cmd := &service.UsageBillingCommand{UserID: u, APIKeyID: 960002, RequestID: unique(t, "context-rollback"), BalanceCost: 1}
	_, e := repo.Apply(ctx, cmd)
	require.Error(t, e)
	var balance string
	var n int
	require.NoError(t, pg.QueryRow(`SELECT balance::text FROM users WHERE id=$1`, u).Scan(&balance))
	require.Equal(t, "2.00000000", balance)
	for _, table := range []string{"operating_ledger_billing_facts", "usage_billing_dedup"} {
		require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE api_key_id=$1 AND request_id=$2`, cmd.APIKeyID, cmd.RequestID).Scan(&n))
		require.Zero(t, n)
	}
	mustExec(t, `DROP TRIGGER ledger_test_context_failure ON operating_ledger_request_contexts`)
	mustExec(t, `DROP FUNCTION ledger_test_context_fail()`)
	r, e := repo.Apply(ctx, cmd)
	require.NoError(t, e)
	require.True(t, r.Applied)
	r, e = repo.Apply(ctx, cmd)
	require.NoError(t, e)
	require.False(t, r.Applied)
}
