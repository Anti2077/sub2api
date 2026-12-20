//go:build integration

package operatingledger_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	ledger "github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/stretchr/testify/require"
)

func amendPayload(sale, version, final, ref string) ledger.Payload {
	return ledger.Payload{TargetID: sale, FinalTotal: &final, Currency: "CNY", ExternalRef: ref, Reason: "documented consideration correction", ExpectedVersions: map[string]string{"sale:" + sale: version}}
}
func TestPostgresSaleUnknownAmendmentRoundingAndReplay(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	b := run(t, s, "redeem-batches", unique(t, "batch"), ledger.Payload{Count: 3, Credit: "1", Reason: "source credits"})
	sale := run(t, s, "sales", unique(t, "sale"), ledger.Payload{CodeIDs: b.CodeIDs, Amount: "0.01", Currency: "CNY", ReceivedAt: "2031-12-31T23:59:59+08:00", Reason: "unknown final price, advance", ExpectedVersions: b.Versions})
	preview, e := s.Preview(ctx, "tester", "sale-amendments", amendPayload(sale.ID, "1", "0.02", unique(t, "price")))
	require.NoError(t, e)
	in := ledger.CommitInput{PreviewToken: preview.Token, IdempotencyKey: unique(t, "amend")}
	amended, e := s.Commit(ctx, "tester", "sale-amendments", in)
	require.NoError(t, e)
	replay, e := s.Commit(ctx, "tester", "sale-amendments", in)
	require.NoError(t, e)
	require.Equal(t, amended, replay)
	var originalNull bool
	var current, total string
	require.NoError(t, pg.QueryRow(`SELECT final_total IS NULL FROM operating_ledger_sales WHERE id=$1`, sale.ID).Scan(&originalNull))
	require.True(t, originalNull)
	require.NoError(t, pg.QueryRow(`SELECT final_total::text FROM operating_ledger_effective_sales WHERE id=$1`, sale.ID).Scan(&current))
	require.Equal(t, "0.0200000000", current)
	require.NoError(t, pg.QueryRow(`SELECT SUM(final_amount)::text FROM operating_ledger_effective_sale_items WHERE sale_id=$1`, sale.ID).Scan(&total))
	require.Equal(t, current, total)
	var nullReverse, nonzeroCash int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_consideration_journal WHERE sale_id=$1 AND direction='reverse' AND amount IS NULL`, sale.ID).Scan(&nullReverse))
	require.Equal(t, 3, nullReverse)
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_cash WHERE target_id=$1`, sale.ID).Scan(&nonzeroCash))
	require.Equal(t, 1, nonzeroCash)
	run(t, s, "sales", unique(t, "balance"), ledger.Payload{SaleID: sale.ID, Amount: "0.01", Currency: "CNY", ReceivedAt: "2032-01-01T00:00:00+08:00", Reason: "remaining consideration", ExpectedVersions: amended.Versions})
	page, e := s.List(ctx, "tester", "sales", "sale", sale.ID, "")
	require.NoError(t, e)
	var row map[string]any
	require.NoError(t, json.Unmarshal(page.Items[0], &row))
	require.Equal(t, "settled", row["status"])
	require.Equal(t, "0.0200000000", row["net_received"])
	_, e = pg.Exec(`UPDATE operating_ledger_sale_amendments SET reason=reason WHERE sale_id=$1`, sale.ID)
	require.Error(t, e)
}

func TestPostgresSaleRefundInvalidatesEvidenceAndCorrectionRestatesOnly(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	s, u, lot, sale, _ := evidenceFixture(t)
	inc := run(t, s, "income-evidence", unique(t, "income"), incomePayload(lot, sale, "1", "1", "0.01"))
	var revenue string
	require.NoError(t, pg.QueryRow(`SELECT SUM(revenue)::text FROM operating_ledger_consumption_evidence WHERE user_id=$1`, u).Scan(&revenue))
	require.Equal(t, "0.0100000000", revenue)
	refund := run(t, s, "adjustments", unique(t, "refund"), ledger.Payload{TargetType: "sale", TargetID: sale, Kind: "cash_refund", Amount: "0.01", Currency: "CNY", EffectiveAt: "2032-01-01T00:00:00+08:00", ExternalRef: unique(t, "refund-proof"), Reason: "refund actual cash only", ExpectedVersions: map[string]string{"sale:" + sale: inc.Versions["sale:"+sale]}})
	var unknown int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_consumption_evidence WHERE user_id=$1 AND revenue IS NULL`, u).Scan(&unknown))
	require.Equal(t, 3, unknown)
	amendment := run(t, s, "sale-amendments", unique(t, "zero-price"), amendPayload(sale, refund.Versions["sale:"+sale], "0", unique(t, "correction-proof")))
	// The old 0.01 assertion is still too high after price correction. It must not
	// turn into a zero assertion without an explicit evidence revision.
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_consumption_evidence WHERE user_id=$1 AND revenue IS NULL`, u).Scan(&unknown))
	require.Equal(t, 3, unknown)
	run(t, s, "income-evidence", unique(t, "zero-income"), incomePayload(lot, sale, inc.Versions["lot:"+lot], amendment.Versions["sale:"+sale], "0"))
	require.NoError(t, pg.QueryRow(`SELECT SUM(revenue)::text FROM operating_ledger_consumption_evidence WHERE user_id=$1`, u).Scan(&revenue))
	require.Equal(t, "0.0000000000", revenue)
	var receipts, cashEntries int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_receipts WHERE sale_id=$1`, sale).Scan(&receipts))
	require.Equal(t, 1, receipts)
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_cash WHERE target_id=$1`, sale).Scan(&cashEntries))
	require.Equal(t, 2, cashEntries)
}

func TestPostgresAmendmentRollbackAndConcurrentVersion(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s, _, _, sale, _ := evidenceFixture(t)
	a, e := s.Preview(ctx, "tester", "sale-amendments", amendPayload(sale, "1", "0.02", unique(t, "a")))
	require.NoError(t, e)
	b, e := s.Preview(ctx, "tester", "sale-amendments", amendPayload(sale, "1", "0.03", unique(t, "b")))
	require.NoError(t, e)
	var wg sync.WaitGroup
	ch := make(chan error, 2)
	for _, token := range []string{a.Token, b.Token} {
		wg.Add(1)
		go func(token string) {
			defer wg.Done()
			_, er := s.Commit(ctx, "tester", "sale-amendments", ledger.CommitInput{PreviewToken: token, IdempotencyKey: token})
			ch <- er
		}(token)
	}
	wg.Wait()
	close(ch)
	success, failed := 0, 0
	for er := range ch {
		if er == nil {
			success++
		} else {
			failed++
			require.ErrorContains(t, er, "LEDGER_VERSION_CONFLICT")
		}
	}
	require.Equal(t, 1, success)
	require.Equal(t, 1, failed)
	// A failing audit rolls back amendment, items, reverse/replacement and version.
	mustExec(t, `CREATE OR REPLACE FUNCTION ledger_fail_amend_test() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.reason='amend rollback test' THEN RAISE EXCEPTION 'test audit failure'; END IF; RETURN NEW; END $$`)
	mustExec(t, `CREATE TRIGGER ledger_amend_test BEFORE INSERT ON operating_ledger_audit FOR EACH ROW EXECUTE FUNCTION ledger_fail_amend_test()`)
	t.Cleanup(func() {
		_, _ = pg.Exec(`DROP TRIGGER IF EXISTS ledger_amend_test ON operating_ledger_audit`)
		_, _ = pg.Exec(`DROP FUNCTION IF EXISTS ledger_fail_amend_test()`)
	})
	p := amendPayload(sale, "2", "0.04", unique(t, "retry"))
	p.Reason = "amend rollback test"
	v, e := s.Preview(ctx, "tester", "sale-amendments", p)
	require.NoError(t, e)
	in := ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "retry")}
	_, e = s.Commit(ctx, "tester", "sale-amendments", in)
	require.Error(t, e)
	var count int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_sale_amendments WHERE sale_id=$1`, sale).Scan(&count))
	require.Equal(t, 1, count)
	mustExec(t, `DROP TRIGGER ledger_amend_test ON operating_ledger_audit`)
	_, e = s.Commit(ctx, "tester", "sale-amendments", in)
	require.NoError(t, e)
}

func TestPostgresProcurementRefundCannotReuseSpentBudget(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s, _, _, _, allocations := evidenceFixture(t)
	purchase := run(t, s, "procurements", unique(t, "purchase"), ledger.Payload{Supplier: "supplier", Amount: "1", Currency: "CNY", PaidAt: "2031-12-31T23:59:59+08:00", ExternalRef: unique(t, "invoice"), Reason: "prepaid asset"})
	cost := run(t, s, "cost-evidence", unique(t, "cost"), costPayload(allocations[0], purchase.ID, "1", "1", "0.6"))
	p := ledger.Payload{TargetType: "procurement", TargetID: purchase.ID, Kind: "cash_refund", Amount: "0.41", Currency: "CNY", EffectiveAt: "2032-01-01T00:00:00+08:00", ExternalRef: unique(t, "refund"), Reason: "supplier returned unused prepaid", ExpectedVersions: map[string]string{"procurement:" + purchase.ID: cost.Versions["procurement:"+purchase.ID]}}
	v, e := s.Preview(ctx, "tester", "adjustments", p)
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "adjustments", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "too-much")})
	require.Error(t, e)
	p.Amount = "0.40"
	refund := run(t, s, "adjustments", unique(t, "exact"), p)
	// A different request cannot spend the returned money again.
	v, e = s.Preview(ctx, "tester", "cost-evidence", costPayload(allocations[1], purchase.ID, "1", refund.Versions["procurement:"+purchase.ID], "0.0000000001"))
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "cost-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "overallocate")})
	require.Error(t, e)
	var n string
	require.NoError(t, pg.QueryRow(`SELECT SUM(amount)::text FROM operating_ledger_cash WHERE target_type='procurement' AND target_id=$1 AND direction='in'`, purchase.ID).Scan(&n))
	require.Equal(t, "0.4000000000", n)
	page, e := s.List(ctx, "tester", "procurements", "procurement", purchase.ID, "")
	require.NoError(t, e)
	var row map[string]any
	require.NoError(t, json.Unmarshal(page.Items[0], &row))
	require.Equal(t, "0.0000000000", row["unallocated_prepaid"])
}

func TestPostgresCostTransferRequiresBothBudgetsAndReversesOnce(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s, _, _, _, allocations := evidenceFixture(t)
	purchase := func(suffix string) *ledger.Result {
		return run(t, s, "procurements", unique(t, suffix), ledger.Payload{Supplier: "supplier", Amount: "1", Currency: "CNY", PaidAt: "2031-12-31T23:59:59+08:00", ExternalRef: unique(t, suffix+"proof"), Reason: "documented prepaid"})
	}
	a, b := purchase("first"), purchase("second")
	original := run(t, s, "cost-evidence", unique(t, "original"), costPayload(allocations[0], a.ID, "1", "1", "0.60"))
	p := costPayload(allocations[0], b.ID, "2", "1", "0.60")
	// Cannot silently change procurement or release an unconfirmed old budget.
	v, e := s.Preview(ctx, "tester", "cost-evidence", p)
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "cost-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "no-source")})
	require.ErrorContains(t, e, "LEDGER_CONSTRAINT")
	p.PreviousProcurementID = a.ID
	_, e = s.Preview(ctx, "tester", "cost-evidence", p)
	require.Error(t, e)
	p.ExpectedVersions["procurement:"+a.ID] = "2"
	v, e = s.Preview(ctx, "tester", "cost-evidence", p)
	require.NoError(t, e)
	in := ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "transfer")}
	transfer, e := s.Commit(ctx, "tester", "cost-evidence", in)
	require.NoError(t, e)
	replay, e := s.Commit(ctx, "tester", "cost-evidence", in)
	require.NoError(t, e)
	require.Equal(t, transfer, replay)
	require.Equal(t, "3", transfer.Versions["procurement:"+a.ID])
	require.Equal(t, "2", transfer.Versions["procurement:"+b.ID])
	var reversed string
	var reversalCount int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*),SUM(amount)::text FROM operating_ledger_evidence_journal WHERE reversal_of=$1`, original.ID).Scan(&reversalCount, &reversed))
	require.Equal(t, 1, reversalCount)
	require.Equal(t, "-0.6000000000", reversed)
	// The source has its entire unused cash available, while destination budget
	// retains 0.60. No new cash is created by the evidence transfer.
	run(t, s, "adjustments", unique(t, "refund-source"), ledger.Payload{TargetType: "procurement", TargetID: a.ID, Kind: "cash_refund", Amount: "1", Currency: "CNY", EffectiveAt: "2032-01-01T00:00:00+08:00", ExternalRef: unique(t, "supplier-refund"), Reason: "return unused original prepaid", ExpectedVersions: map[string]string{"procurement:" + a.ID: "3"}})
	v, e = s.Preview(ctx, "tester", "cost-evidence", costPayload(allocations[1], b.ID, "1", "2", "0.41"))
	require.NoError(t, e)
	_, e = s.Commit(ctx, "tester", "cost-evidence", ledger.CommitInput{PreviewToken: v.Token, IdempotencyKey: unique(t, "over-destination")})
	require.Error(t, e)
	var n int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_cash WHERE target_id=$1`, b.ID).Scan(&n))
	require.Equal(t, 1, n)
}

func TestPostgresLaterSaleDoesNotKeepPriorGiftAttestationKnown(t *testing.T) {
	if pg == nil {
		t.Skip("PostgreSQL required")
	}
	ctx := context.Background()
	s := ledger.NewStore(pg)
	b := run(t, s, "redeem-batches", unique(t, "batch"), ledger.Payload{Count: 1, Credit: "1", Reason: "initially donated code"})
	u := user(t, "0")
	tx, e := pg.Begin()
	require.NoError(t, e)
	_, e = tx.Exec(`UPDATE redeem_codes SET status='used',used_by=$2,used_at=clock_timestamp() WHERE id=$1`, b.CodeIDs[0], u)
	require.NoError(t, e)
	_, e = tx.Exec(`UPDATE users SET balance=balance+1 WHERE id=$1`, u)
	require.NoError(t, e)
	require.NoError(t, tx.Commit())
	_, e = s.ProcessWallet(ctx, u, 500)
	require.NoError(t, e)
	var lot, cv string
	require.NoError(t, pg.QueryRow(`SELECT lot_id::text FROM operating_ledger_lots WHERE user_id=$1`, u).Scan(&lot))
	gift := run(t, s, "income-evidence", unique(t, "gift"), ledger.Payload{TargetID: lot, Kind: "gift", Amount: "0", Currency: "CNY", ExternalRef: unique(t, "approval"), Reason: "operator attested gift", ExpectedVersions: map[string]string{"lot:" + lot: "1"}})
	require.NoError(t, pg.QueryRow(`SELECT version::text FROM operating_ledger_versions WHERE target_type='code' AND target_id=$1`, b.CodeIDs[0]).Scan(&cv))
	final := "1.00"
	sale := run(t, s, "sales", unique(t, "sale"), ledger.Payload{CodeIDs: b.CodeIDs, FinalTotal: &final, Amount: "1", Currency: "CNY", ReceivedAt: "2031-12-31T23:59:59+08:00", Reason: "corrected sale evidence", ExpectedVersions: map[string]string{"code:" + b.CodeIDs[0]: cv}})
	var valid int
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_valid_income WHERE lot_id=$1`, lot).Scan(&valid))
	require.Equal(t, 0, valid)
	run(t, s, "income-evidence", unique(t, "sale-income"), incomePayload(lot, sale.ID, gift.Versions["lot:"+lot], "1", "1"))
	require.NoError(t, pg.QueryRow(`SELECT COUNT(*) FROM operating_ledger_valid_income WHERE lot_id=$1`, lot).Scan(&valid))
	require.Equal(t, 1, valid)
}
