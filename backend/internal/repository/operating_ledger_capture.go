package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

// Persist context for every successful billing fact, including benefit-only and
// zero balance charges. Actual wallet delta comes from the trigger's NUMERIC
// before/after values, not from a float reconstructed from usage_logs.
func recordOperatingLedgerBilling(ctx context.Context, tx *sql.Tx, original, settled []*service.UsageBillingCommand, applied []bool) error {
	var user int64
	var weighted []int
	total := decimal.Zero
	for i, c := range settled {
		if applied[i] {
			user = c.UserID
			if c.BalanceCost > 0 {
				weighted = append(weighted, i)
				total = total.Add(usageBillingAmount(c.BalanceCost))
			}
		}
	}
	var event sql.NullInt64
	actual := decimal.Zero
	if len(weighted) > 0 {
		var before, after decimal.Decimal
		e := tx.QueryRowContext(ctx, `SELECT event_id,available_before,available_after FROM operating_ledger_events WHERE user_id=$1 AND transaction_id=txid_current() AND source->>'kind' IN ('usage','usage_batch') ORDER BY event_seq DESC LIMIT 1`, user).Scan(&event, &before, &after)
		if errors.Is(e, sql.ErrNoRows) {
			return errors.New("ledger wallet charge event missing")
		}
		if e != nil {
			return e
		}
		actual = before.Sub(after)
		if actual.IsNegative() {
			return errors.New("ledger charge delta invalid")
		}
	}
	remaining := actual
	for i, c := range settled {
		if !applied[i] {
			continue
		}
		charge := decimal.Zero
		if c.BalanceCost > 0 {
			if i == weighted[len(weighted)-1] {
				charge = remaining
			} else {
				charge = actual.Mul(usageBillingAmount(c.BalanceCost)).DivRound(total, 8)
				if charge.GreaterThan(remaining) {
					charge = remaining
				}
			}
			remaining = remaining.Sub(charge)
		}
		benefit := operatingLedgerBenefitCredit(original[i], c)
		var ev any
		if event.Valid && c.BalanceCost > 0 {
			ev = event.Int64
		}
		var fact int64
		e := tx.QueryRowContext(ctx, `INSERT INTO operating_ledger_billing_facts(user_id,api_key_id,request_id,phase,event_id,item_order,balance_charge,benefit_charge,subscription_charge) VALUES($1,$2,$3,'settle',$4,$5,$6,$7,$8) RETURNING id`, c.UserID, c.APIKeyID, c.RequestID, ev, i, charge, benefit, usageBillingAmount(c.SubscriptionCost)).Scan(&fact)
		if e != nil {
			return e
		}
		if e = recordOperatingLedgerContext(ctx, tx, fact, original[i], c); e != nil {
			return e
		}
	}
	return nil
}

func operatingLedgerBenefitCredit(original, settled *service.UsageBillingCommand) decimal.Decimal {
	return usageBillingAmount(original.BalanceCost).Add(usageBillingAmount(original.SubscriptionCost)).
		Sub(usageBillingAmount(settled.BalanceCost)).Sub(usageBillingAmount(settled.SubscriptionCost))
}

func recordOperatingLedgerContext(ctx context.Context, tx *sql.Tx, fact int64, original, settled *service.UsageBillingCommand) error {
	// Receipt and subscription are read within the same settlement transaction.
	// Missing identity remains NULL and cannot later be filled from mutable rows.
	_, e := tx.ExecContext(ctx, `INSERT INTO operating_ledger_request_contexts(
 billing_fact_id,account_id,model,original_balance_credit,original_subscription_credit,
 settled_balance_credit,settled_subscription_credit,benefit_credit,subscription_id,
 subscription_snapshot,reward_receipt_id,reward_snapshot)
 SELECT $1,NULLIF($2::bigint,0),$3,$4,$5,$6,$7,$8,$9,
 (SELECT jsonb_build_object('id',s.id::text,'wallet_id',s.user_id::text,'group_id',s.group_id::text,'starts_at',s.starts_at,'expires_at',s.expires_at,'status',s.status)
  FROM user_subscriptions s WHERE s.id=$9 AND s.user_id=$10 AND s.deleted_at IS NULL),
 r.id,CASE WHEN r.id IS NOT NULL THEN jsonb_build_object('id',r.id::text,'group_id',r.group_id::text,'model',r.model,'original_credit',r.original_cost::text,'benefit_credit',r.discount::text,'settled_credit',r.paid_cost::text) END
 FROM (SELECT 1) seed LEFT JOIN reward_usage r ON r.api_key_id=$11 AND r.request_id=$12 AND r.user_id=$10`, fact, original.AccountID, original.Model,
		usageBillingAmount(original.BalanceCost), usageBillingAmount(original.SubscriptionCost),
		usageBillingAmount(settled.BalanceCost), usageBillingAmount(settled.SubscriptionCost),
		operatingLedgerBenefitCredit(original, settled), original.SubscriptionID, original.UserID, original.APIKeyID, original.RequestID)
	return e
}

func recordOperatingLedgerImage(ctx context.Context, tx *sql.Tx, c *service.BatchImageBalanceHoldCommand, phase string) error {
	var event sql.NullInt64
	charge := decimal.Zero
	var total decimal.Decimal
	err := tx.QueryRowContext(ctx, `SELECT event_id,(available_before+frozen_before)-(available_after+frozen_after) FROM operating_ledger_events WHERE user_id=$1 AND transaction_id=txid_current() AND source->>'kind'=$2 AND source->>'request_id'=$3 ORDER BY event_seq DESC LIMIT 1`, c.UserID, phase, c.RequestID).Scan(&event, &total)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if phase == "image_capture" && event.Valid {
		charge = total
	}
	var ev any
	if event.Valid {
		ev = event.Int64
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO operating_ledger_billing_facts(user_id,api_key_id,request_id,phase,event_id,item_order,balance_charge,benefit_charge,subscription_charge) VALUES($1,$2,$3,$4,$5,0,$6,0,0)`, c.UserID, c.APIKeyID, c.RequestID, phase, ev, charge)
	return err
}
