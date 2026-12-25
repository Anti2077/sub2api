//go:build integration

package operatingledger

import (
	"context"
	"database/sql"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
	"time"
)

func TestPostgresUnmappedCreditPreservesPartialMissingAndNonWalletFacts(t *testing.T) {
	dsn := os.Getenv("LEDGER_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated LEDGER_TEST_DSN required")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	at := time.Date(1995, 2, 10, 12, 0, 0, 0, time.UTC)
	var firstFact, firstEvent int64
	for i, charge := range []string{"10", "5", "0"} {
		var fact, event int64
		uid := int64(8000000000 + i)
		require.NoError(t, tx.QueryRowContext(ctx, `INSERT INTO operating_ledger_events(user_id,event_seq,occurred_at,available_before,available_after,frozen_before,frozen_after,source) VALUES($1,1,$2,10,0,0,0,'{}') RETURNING event_id`, uid, at).Scan(&event))
		benefit := "0"
		if i == 2 {
			benefit = "2"
		}
		require.NoError(t, tx.QueryRowContext(ctx, `INSERT INTO operating_ledger_billing_facts(user_id,api_key_id,request_id,phase,event_id,item_order,balance_charge,benefit_charge,subscription_charge,observed_at) VALUES($1,9000000,$2,'settle',$3,1,$4,$5,0,$6) RETURNING id`, uid, uuid.NewString(), event, charge, benefit, at).Scan(&fact))
		if i == 0 {
			firstFact, firstEvent = fact, event
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO operating_ledger_allocations(event_id,kind,credit,billing_fact_id) VALUES($1,'consume',3,$2),($1,'unfunded_consume',4,$2)`, firstEvent, firstFact)
	require.NoError(t, err)
	var count, unmapped, nonWallet, zeroWallet string
	require.NoError(t, tx.QueryRowContext(ctx, evidenceUnmappedSQL, at, at.Add(time.Second), 2).Scan(&count, &unmapped, &nonWallet, &zeroWallet))
	require.Equal(t, "2", count)
	require.Equal(t, "8.0000000000", unmapped)
	require.Equal(t, "1", nonWallet)
	require.Equal(t, "1", zeroWallet)
}
