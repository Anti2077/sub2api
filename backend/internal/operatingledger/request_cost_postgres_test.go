//go:build integration

package operatingledger_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func requestFact(t *testing.T, u int64, balance, benefit, subscription string) string {
	t.Helper()
	var id string
	require.NoError(t, pg.QueryRow(`INSERT INTO operating_ledger_billing_facts(user_id,api_key_id,request_id,phase,item_order,balance_charge,benefit_charge,subscription_charge) VALUES($1,970001,$2,'settle',0,$3,$4,$5) RETURNING id::text`, u, unique(t, "whole-request"), balance, benefit, subscription).Scan(&id))
	return id
}
func requestCostPayload(fact, purchase, fv, pv, amount string) ledger.Payload {
	return ledger.Payload{TargetID: fact, ProcurementID: purchase, Kind: "known", Amount: amount, Currency: "CNY", ExternalRef: "supplier request debit", Reason: "supplier consumption receipt", ExpectedVersions: map[string]string{"billing-fact:" + fact: fv, "procurement:" + purchase: pv}}
}
func costPurchase(t *testing.T, s *ledger.Store, amount string) *ledger.Result {
	t.Helper()
	return run(t, s, "procurements", unique(t, "request-purchase"), ledger.Payload{Supplier: "request supplier", Amount: amount, Currency: "CNY", PaidAt: "2021-01-01T00:00:00Z", ExternalRef: unique(t, "request-invoice"), Reason: "supplier prepayment"})
}
func TestPostgresRequestCostNonWalletCorrectionRefundAndHistoricalReport(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	u := user(t, "2")
	fact := requestFact(t, u, "0", "0.4", "0.6")
	gift := requestFact(t, u, "0", "1", "0")
	purchase := costPurchase(t, s, "1")
	p := requestCostPayload(fact, purchase.ID, "1", "1", "0.5")
	preview, e := s.Preview(ctx, "tester", "request-cost-evidence", p)
	require.NoError(t, e)
	key := unique(t, "request-cost")
	cost, e := s.Commit(ctx, "tester", "request-cost-evidence", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: key})
	require.NoError(t, e)
	replay, e := s.Commit(ctx, "tester", "request-cost-evidence", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: key})
	require.NoError(t, e)
	require.Equal(t, cost, replay)
	p.Amount = "0.6"
	p.ExpectedVersions = cost.Versions
	otherPreview, e := s.Preview(ctx, "tester", "request-cost-evidence", p)
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "request-cost-evidence", ledger.CommitInput{PreviewToken: otherPreview.Token, IdempotencyKey: key})
	var le *ledger.Error
	require.ErrorAs(t, e, &le)
	require.Equal(t, "LEDGER_IDEMPOTENCY_CONFLICT", le.Code)
	period, e := ledger.ParsePeriod(time.Now().Add(-time.Hour).Format(time.RFC3339Nano), time.Now().Add(time.Hour).Format(time.RFC3339Nano), ledger.Timezone)
	require.NoError(t, e)
	before, e := s.Report(ctx, period)
	require.NoError(t, e)
	require.False(t, before.RequestCosts.Complete)
	require.Nil(t, before.KnownMargin.Amount)
	var value string
	require.NoError(t, pg.QueryRow(`SELECT cost::text FROM operating_ledger_request_costs WHERE billing_fact_id=$1`, fact).Scan(&value))
	require.Equal(t, "0.5000000000", value)
	free := run(t, s, "request-cost-evidence", unique(t, "zero-supplier-cost"), requestCostPayload(gift, purchase.ID, "1", "2", "0"))
	require.Equal(t, "3", free.Versions["procurement:"+purchase.ID])
	// The supplier can give an evidenced free request. A missing record did not
	// become zero automatically. Customer benefit value does not determine cost.
	require.NoError(t, pg.QueryRow(`SELECT cost::text FROM operating_ledger_request_costs WHERE billing_fact_id=$1`, gift).Scan(&value))
	require.Equal(t, "0.0000000000", value)
	other := costPurchase(t, s, "1")
	transfer := requestCostPayload(fact, other.ID, "2", "1", "0.6")
	transfer.PreviousProcurementID = purchase.ID
	transfer.ExpectedVersions["procurement:"+purchase.ID] = "3"
	corrected := run(t, s, "request-cost-evidence", unique(t, "transfer-request-cost"), transfer)
	require.NoError(t, pg.QueryRow(`SELECT amount::text FROM operating_ledger_request_cost_journal WHERE reversal_of=$1`, cost.ID).Scan(&value))
	require.Equal(t, "-0.5000000000", value)
	var n int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_cash WHERE target_id=$1 OR target_id=$2`, purchase.ID, other.ID).Scan(&n))
	require.Equal(t, 2, n)
	// The old prepayment becomes refundable, while the new prepaid budget is
	// protected by the same code used for wallet costs.
	run(t, s, "adjustments", unique(t, "refund-old-request-purchase"), ledger.Payload{TargetType: "procurement", TargetID: purchase.ID, Kind: "cash_refund", Amount: "1", Currency: "CNY", EffectiveAt: "2021-01-02T00:00:00Z", Reason: "unallocated supplier refund", ExpectedVersions: map[string]string{"procurement:" + purchase.ID: "4"}})
	refund := ledger.Payload{TargetType: "procurement", TargetID: other.ID, Kind: "cash_refund", Amount: "0.5", Currency: "CNY", EffectiveAt: "2021-01-02T00:00:00Z", Reason: "must preserve used budget", ExpectedVersions: map[string]string{"procurement:" + other.ID: "2"}}
	pv, e := s.Preview(ctx, "tester", "adjustments", refund)
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "adjustments", ledger.CommitInput{PreviewToken: pv.Token, IdempotencyKey: unique(t, "reject-refund")})
	require.ErrorAs(t, e, &le)
	require.Equal(t, 422, le.Status)
	withdrawn := ledger.Payload{TargetID: fact, ProcurementID: other.ID, Kind: "unknown", ExternalRef: "withdraw disputed receipt", Reason: "supplier dispute", ExpectedVersions: map[string]string{"billing-fact:" + fact: corrected.Versions["billing-fact:"+fact], "procurement:" + other.ID: "2"}}
	run(t, s, "request-cost-evidence", unique(t, "withdraw-cost"), withdrawn)
	var amount *string
	require.NoError(t, pg.QueryRow(`SELECT cost::text FROM operating_ledger_request_costs WHERE billing_fact_id=$1`, fact).Scan(&amount))
	require.Nil(t, amount)
	saved, e := s.StoredReport(ctx, before.ReportVersion, period)
	require.NoError(t, e)
	require.Equal(t, before.RequestCosts, saved.RequestCosts)
	page, e := s.List(ctx, "tester", "request-facts", "wallet", fmt.Sprint(u), "")
	require.NoError(t, e)
	require.Len(t, page.Items, 2)
	for _, raw := range page.Items {
		var row map[string]any
		require.NoError(t, json.Unmarshal(raw, &row))
		require.NotNil(t, row["cost_version"])
		require.Nil(t, row["recognized_revenue"])
		if row["billing_fact_id"] == gift {
			require.Equal(t, "0.0000000000", row["actual_cost"])
			require.Equal(t, "known", row["cost_status"])
		} else {
			require.Nil(t, row["actual_cost"])
			require.Equal(t, "unknown", row["cost_status"])
		}
	}
	var balance string
	require.NoError(t, pg.QueryRow(`SELECT balance::text FROM users WHERE id=$1`, u).Scan(&balance))
	require.Equal(t, "2.00000000", balance)
	for _, table := range []string{"operating_ledger_request_cost_evidence", "operating_ledger_request_cost_journal"} {
		_, e = pg.Exec(`UPDATE ` + table + ` SET created_at=created_at`)
		require.Error(t, e)
	}
}

func TestPostgresRequestCostExcludesWalletSlicesBothDirections(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s, _, _, _, allocations := evidenceFixture(t)
	purchase := costPurchase(t, s, "1")
	var fact string
	require.NoError(t, pg.QueryRow(`SELECT billing_fact_id::text FROM operating_ledger_allocations WHERE id=$1`, allocations[0]).Scan(&fact))
	wallet := run(t, s, "cost-evidence", unique(t, "wallet-cost"), costPayload(allocations[0], purchase.ID, "1", "1", "0.2"))
	p := requestCostPayload(fact, purchase.ID, "1", "2", "0.3")
	v, e := s.Preview(ctx, "tester", "request-cost-evidence", p)
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "request-cost-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "double-cost")})
	var le *ledger.Error
	require.ErrorAs(t, e, &le)
	require.Equal(t, 422, le.Status)
	run(t, s, "cost-evidence", unique(t, "withdraw-wallet-cost"), ledger.Payload{TargetID: allocations[0], ProcurementID: purchase.ID, Kind: "unknown", ExternalRef: "withdraw wallet slices", Reason: "switch to whole supplier receipt", ExpectedVersions: wallet.Versions})
	p.ExpectedVersions["procurement:"+purchase.ID] = "3"
	whole := run(t, s, "request-cost-evidence", unique(t, "whole-cost"), p)
	cp := costPayload(allocations[0], purchase.ID, "3", "4", "0.3")
	v, e = s.Preview(ctx, "tester", "cost-evidence", cp)
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "cost-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "double-slice")})
	require.ErrorAs(t, e, &le)
	require.Equal(t, 422, le.Status)
	// Database guards also reject contradictory direct inserts, including known
	// zero, rather than relying solely on handler validation.
	_, e = pg.Exec(`INSERT INTO operating_ledger_cost_evidence(id,allocation_id,revision,procurement_id,amount,currency,evidence_ref,reason) VALUES($1,$2,99,$3,0,'CNY','test','must reject double basis')`, uuid.NewString(), allocations[0], purchase.ID)
	require.Error(t, e)
	var cost string
	require.NoError(t, pg.QueryRow(`SELECT cost::text FROM operating_ledger_request_costs WHERE billing_fact_id=$1`, fact).Scan(&cost))
	require.Equal(t, "0.3000000000", cost)
	require.NotEmpty(t, whole.ID)
}

func TestPostgresRequestAndWalletCostShareConcurrentBudget(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s, u, _, _, allocations := evidenceFixture(t)
	fact := requestFact(t, u, "0", "1", "0")
	purchase := costPurchase(t, s, "1")
	payloads := []ledger.Payload{requestCostPayload(fact, purchase.ID, "1", "1", "0.75"), costPayload(allocations[0], purchase.ID, "1", "1", "0.75")}
	ops := []string{"request-cost-evidence", "cost-evidence"}
	previews := []*ledger.Preview{}
	for i, p := range payloads {
		v, e := s.Preview(ctx, "tester", ops[i], p)
		require.NoError(t, e)
		previews = append(previews, v)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i, v := range previews {
		wg.Add(1)
		go func(i int, v *ledger.Preview) {
			defer wg.Done()
			_, e := s.Commit(ctx, "tester", ops[i], ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: fmt.Sprintf("%s-%d", t.Name(), i)})
			errs <- e
		}(i, v)
	}
	wg.Wait()
	close(errs)
	success := 0
	for e := range errs {
		if e == nil {
			success++
		} else {
			var le *ledger.Error
			require.ErrorAs(t, e, &le)
			require.Equal(t, 409, le.Status)
		}
	}
	require.Equal(t, 1, success)
	var sum string
	require.NoError(t, pg.QueryRow(`SELECT SUM(amount)::text FROM operating_ledger_cost_commitments WHERE procurement_id=$1`, purchase.ID).Scan(&sum))
	require.Equal(t, "0.7500000000", sum)
	// On the latest version, trying to exceed the remaining budget is a business
	// error and leaves target, audit, operation result and cash unchanged.
	payloads[0].ExpectedVersions["procurement:"+purchase.ID] = "2"
	var factVersion string
	require.NoError(t, pg.QueryRow(`SELECT version::text FROM operating_ledger_versions WHERE target_type='billing-fact' AND target_id=$1`, fact).Scan(&factVersion))
	payloads[0].ExpectedVersions["billing-fact:"+fact] = factVersion
	payloads[0].Amount = "1.01"
	v, e := s.Preview(ctx, "tester", ops[0], payloads[0])
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", ops[0], ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "over-budget")})
	var le *ledger.Error
	require.ErrorAs(t, e, &le)
	require.Equal(t, 422, le.Status)
}

func TestPostgresRequestCostJournalFailureRollsBackWholeCommand(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	u := user(t, "1")
	fact := requestFact(t, u, "0", "0", "1")
	purchase := costPurchase(t, s, "1")
	mustExec(t, `CREATE FUNCTION ledger_test_request_cost_reject() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected supplier journal failure'; END $$`)
	mustExec(t, `CREATE TRIGGER ledger_test_request_cost_failure BEFORE INSERT ON operating_ledger_request_cost_journal FOR EACH ROW EXECUTE FUNCTION ledger_test_request_cost_reject()`)
	p := requestCostPayload(fact, purchase.ID, "1", "1", "0.1")
	preview, e := s.Preview(ctx, "tester", "request-cost-evidence", p)
	require.NoError(t, e)
	key := unique(t, "request-atomic")
	_, e = s.Commit(ctx, "tester", "request-cost-evidence", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: key})
	require.Error(t, e)
	mustExec(t, `DROP TRIGGER ledger_test_request_cost_failure ON operating_ledger_request_cost_journal`)
	mustExec(t, `DROP FUNCTION ledger_test_request_cost_reject()`)
	var count int
	var version string
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_request_cost_evidence WHERE billing_fact_id=$1`, fact).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, pg.QueryRow(`SELECT version::text FROM operating_ledger_versions WHERE target_type='billing-fact' AND target_id=$1`, fact).Scan(&version))
	require.Equal(t, "1", version)
	require.NoError(t, pg.QueryRow(`SELECT version::text FROM operating_ledger_versions WHERE target_type='procurement' AND target_id=$1`, purchase.ID).Scan(&version))
	require.Equal(t, "1", version)
	result, e := s.Operation(ctx, "tester", "request-cost-evidence", key)
	require.NoError(t, e)
	require.JSONEq(t, `{"status":"not_found"}`, string(result))
	applied, e := s.Commit(ctx, "tester", "request-cost-evidence", ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: key})
	require.NoError(t, e)
	var cost string
	require.NoError(t, pg.QueryRow(`SELECT cost::text FROM operating_ledger_request_costs WHERE billing_fact_id=$1`, fact).Scan(&cost))
	require.Equal(t, "0.1000000000", cost)
	require.NotEmpty(t, applied.AuditID)
}
