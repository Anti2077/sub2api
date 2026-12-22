package operatingledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
)

// ProcessWallet serializes one wallet projection using its durable event_seq.
// It does not lock users, and never writes real balances. No production cutover
// or accounting-policy adoption is inferred from running this shadow projection.
func (s *Store) ProcessWallet(ctx context.Context, userID int64, limit int) (int, error) {
	if limit < 1 || limit > 500 {
		return 0, invalid("limit", "1..500 required")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer func() { _ = tx.Rollback() }()
	var processed int64
	var opening, frozen decimal.Decimal
	e = tx.QueryRowContext(ctx, `SELECT processed_seq,opening_available,opening_frozen FROM operating_ledger_wallets WHERE user_id=$1 FOR UPDATE`, userID).Scan(&processed, &opening, &frozen)
	if errors.Is(e, sql.ErrNoRows) {
		return 0, nil
	}
	if e != nil {
		return 0, e
	}
	if processed == 0 {
		if opening.IsPositive() || frozen.IsPositive() {
			_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_lots(user_id,event_seq,source_kind,available,frozen) VALUES($1,0,'opening_unknown',$2,$3) ON CONFLICT DO NOTHING`, userID, decimal.Max(opening, decimal.Zero), decimal.Max(frozen, decimal.Zero))
			if e != nil {
				return 0, e
			}
		}
	}
	type event struct {
		id, seq    int64
		a, b, f, g decimal.Decimal
		source     []byte
	}
	var events []event
	rows, e := tx.QueryContext(ctx, `SELECT event_id,event_seq,available_before,available_after,frozen_before,frozen_after,source FROM operating_ledger_events WHERE user_id=$1 AND event_seq>$2 ORDER BY event_seq LIMIT $3`, userID, processed, limit)
	if e != nil {
		return 0, e
	}
	for rows.Next() {
		var ev event
		if e = rows.Scan(&ev.id, &ev.seq, &ev.a, &ev.b, &ev.f, &ev.g, &ev.source); e != nil {
			_ = rows.Close()
			return 0, e
		}
		events = append(events, ev)
	}
	e = rows.Err()
	_ = rows.Close()
	if e != nil {
		return 0, e
	}
	for _, ev := range events {
		if ev.seq != processed+1 {
			return 0, fmt.Errorf("wallet sequence gap")
		}
		da, df := ev.b.Sub(ev.a), ev.g.Sub(ev.f)
		total := da.Add(df)
		if df.IsPositive() && da.IsNegative() && total.IsZero() {
			e = moveLots(ctx, tx, userID, ev.id, df, "hold")
		} else if df.IsNegative() {
			// Capture consumes held credits; release returns the exact held lots. Hold
			// identity is carried where available; ambiguous external writes remain gaps.
			var source map[string]any
			_ = json.Unmarshal(ev.source, &source)
			kind, _ := source["kind"].(string)
			switch kind {
			case "image_release":
				e = releaseHold(ctx, tx, userID, ev.id, source, df.Neg(), decimal.Zero)
			case "image_capture":
				var factID int64
				e = tx.QueryRowContext(ctx, `SELECT id FROM operating_ledger_billing_facts WHERE event_id=$1 AND phase='image_capture'`, ev.id).Scan(&factID)
				if e != nil {
					return 0, e
				}
				e = releaseHold(context.WithValue(ctx, factContextKey{}, factID), tx, userID, ev.id, source, df.Neg(), total.Neg())
			default:
				e = allocation(ctx, tx, ev.id, nil, "unattributed_frozen_change", df.Abs())
			}
		} else if total.IsPositive() {
			// New credit first clears an existing overdraft. It never rewrites earlier
			// unfunded consumption as if that money had been available at the time.
			repayment := decimal.Min(total, decimal.Max(ev.a.Add(ev.f).Neg(), decimal.Zero))
			if repayment.IsPositive() {
				e = allocation(ctx, tx, ev.id, nil, "overdraft_repayment", repayment)
			}
			if e == nil && total.Sub(repayment).IsPositive() {
				var source map[string]any
				_ = json.Unmarshal(ev.source, &source)
				kind := "unknown_credit"
				var code any
				switch source["kind"] {
				case "redeem", "payment", "payment_unverified":
					kind, _ = source["kind"].(string)
					if id, ok := source["code_id"].(string); ok && validID(id) {
						code = id
					}
				case "promo", "auth_first_bind", "affiliate_transfer", "admin_balance", "payment_refund_return":
					kind, _ = source["kind"].(string)
				}
				_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_lots(user_id,event_seq,source_event_id,source_kind,code_id,available) VALUES($1,$2,$3,$4,$5,$6)`, userID, ev.seq, ev.id, kind, code, total.Sub(repayment))
			}
		} else if total.IsNegative() {
			var source map[string]any
			_ = json.Unmarshal(ev.source, &source)
			kind := "unattributed_debit"
			if source["kind"] == "usage" || source["kind"] == "usage_batch" {
				kind = "consume"
			}
			if kind == "consume" {
				e = consumeBillingFacts(ctx, tx, userID, ev.id, total.Neg())
			} else {
				e = moveLots(ctx, tx, userID, ev.id, total.Neg(), kind)
			}
		}
		if e != nil {
			return 0, e
		}
		var projectedAvailable, projectedFrozen decimal.Decimal
		e = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(available),0),COALESCE(SUM(frozen),0) FROM operating_ledger_lots WHERE user_id=$1`, userID).Scan(&projectedAvailable, &projectedFrozen)
		if e != nil {
			return 0, e
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_reconciliation(event_id,user_id,available_difference,frozen_difference,overdraft) VALUES($1,$2,$3,$4,$5)`, ev.id, userID, ev.b.Sub(projectedAvailable), ev.g.Sub(projectedFrozen), decimal.Max(ev.b.Add(ev.g).Neg(), decimal.Zero))
		if e != nil {
			return 0, e
		}
		processed = ev.seq
	}
	_, e = tx.ExecContext(ctx, `UPDATE operating_ledger_wallets SET processed_seq=$2 WHERE user_id=$1`, userID, processed)
	if e != nil {
		return 0, e
	}
	if e = tx.Commit(); e != nil {
		return 0, e
	}
	return len(events), nil
}
func allocation(ctx context.Context, tx *sql.Tx, event int64, lot any, kind string, n decimal.Decimal) error {
	if !n.IsPositive() {
		return nil
	}
	_, e := tx.ExecContext(ctx, `INSERT INTO operating_ledger_allocations(event_id,lot_id,kind,credit,billing_fact_id) VALUES($1,$2,$3,$4,$5)`, event, lot, kind, n, ctx.Value(factContextKey{}))
	return e
}
func moveLots(ctx context.Context, tx *sql.Tx, user, event int64, n decimal.Decimal, kind string) error {
	rows, e := tx.QueryContext(ctx, `SELECT lot_id,available FROM operating_ledger_lots WHERE user_id=$1 AND available>0 ORDER BY event_seq,lot_id FOR UPDATE`, user)
	if e != nil {
		return e
	}
	type lot struct {
		id int64
		n  decimal.Decimal
	}
	var lots []lot
	for rows.Next() {
		var l lot
		if e = rows.Scan(&l.id, &l.n); e != nil {
			_ = rows.Close()
			return e
		}
		lots = append(lots, l)
	}
	e = rows.Err()
	_ = rows.Close()
	if e != nil {
		return e
	}
	for _, l := range lots {
		take := decimal.Min(l.n, n)
		if take.IsZero() {
			break
		}
		column := "consumed"
		if kind == "hold" {
			column = "frozen"
		}
		_, e = tx.ExecContext(ctx, `UPDATE operating_ledger_lots SET available=available-$2,`+column+`=`+column+`+$2 WHERE lot_id=$1`, l.id, take)
		if e != nil {
			return e
		}
		if e = allocation(ctx, tx, event, l.id, kind, take); e != nil {
			return e
		}
		n = n.Sub(take)
	}
	if n.IsPositive() {
		return allocation(ctx, tx, event, nil, "unfunded_"+kind, n)
	}
	return nil
}
func releaseHold(ctx context.Context, tx *sql.Tx, user, event int64, source map[string]any, held, consume decimal.Decimal) error {
	batch, ok := source["batch_id"].(string)
	if !ok || batch == "" {
		return allocation(ctx, tx, event, nil, "unattributed_frozen_change", held)
	}
	// A hold/capture/release is single-use in the existing billing dedup. Locate
	// the original hold event by wallet and durable batch id, never wall clock.
	var holdID int64
	e := tx.QueryRowContext(ctx, `SELECT event_id FROM operating_ledger_events WHERE user_id=$1 AND source->>'kind'='image_hold' AND source->>'batch_id'=$2 AND event_id<$3 AND source->>'api_key_id'=$4 ORDER BY event_seq DESC LIMIT 1`, user, batch, event, source["api_key_id"]).Scan(&holdID)
	if errors.Is(e, sql.ErrNoRows) {
		return allocation(ctx, tx, event, nil, "opening_or_missing_hold", held)
	}
	if e != nil {
		return e
	}
	rows, e := tx.QueryContext(ctx, `SELECT a.lot_id,a.credit,l.frozen FROM operating_ledger_allocations a JOIN operating_ledger_lots l USING(lot_id) WHERE a.event_id=$1 AND a.kind='hold' ORDER BY a.id FOR UPDATE OF l`, holdID)
	if e != nil {
		return e
	}
	type part struct {
		id             int64
		credit, frozen decimal.Decimal
	}
	var parts []part
	for rows.Next() {
		var p part
		if e = rows.Scan(&p.id, &p.credit, &p.frozen); e != nil {
			_ = rows.Close()
			return e
		}
		parts = append(parts, p)
	}
	e = rows.Err()
	_ = rows.Close()
	if e != nil {
		return e
	}
	remaining := held
	for _, p := range parts {
		take := decimal.Min(p.credit, remaining)
		if take.GreaterThan(p.frozen) {
			return fmt.Errorf("held lot already released")
		}
		used := decimal.Min(take, decimal.Max(consume, decimal.Zero))
		returned := take.Sub(used)
		_, e = tx.ExecContext(ctx, `UPDATE operating_ledger_lots SET frozen=frozen-$2,available=available+$3,consumed=consumed+$4 WHERE lot_id=$1`, p.id, take, returned, used)
		if e != nil {
			return e
		}
		if e = allocation(ctx, tx, event, p.id, "consume", used); e != nil {
			return e
		}
		if e = allocation(ctx, tx, event, p.id, "release", returned); e != nil {
			return e
		}
		consume = consume.Sub(used)
		remaining = remaining.Sub(take)
	}
	if remaining.IsPositive() {
		if e = allocation(ctx, tx, event, nil, "opening_or_missing_hold", remaining); e != nil {
			return e
		}
	}
	if consume.IsPositive() {
		return moveLots(ctx, tx, user, event, consume, "consume")
	}
	return nil
}

// ProcessPending is an explicitly invoked bounded shadow worker; production
// scheduling and cutover remain disabled. Rerunning resumes per-wallet sequence.
func (s *Store) ProcessPending(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 50 {
		return 0, invalid("limit", "1..50 wallets required")
	}
	rows, e := s.db.QueryContext(ctx, `SELECT user_id FROM operating_ledger_wallets WHERE processed_seq<event_seq ORDER BY user_id LIMIT $1`, limit)
	if e != nil {
		return 0, e
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if e = rows.Scan(&id); e != nil {
			_ = rows.Close()
			return 0, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	_ = rows.Close()
	if e != nil {
		return 0, e
	}
	count := 0
	for _, id := range ids {
		n, er := s.ProcessWallet(ctx, id, 500)
		if er != nil {
			return count, er
		}
		count += n
	}
	return count, nil
}
func parseDecimal(s string) decimal.Decimal {
	d, e := decimal.NewFromString(s)
	if e != nil {
		panic(e)
	}
	return d
}

type factContextKey struct{}

func consumeBillingFacts(ctx context.Context, tx *sql.Tx, user, event int64, total decimal.Decimal) error {
	rows, e := tx.QueryContext(ctx, `SELECT id,balance_charge FROM operating_ledger_billing_facts WHERE event_id=$1 ORDER BY item_order,id`, event)
	if e != nil {
		return e
	}
	type fact struct {
		id int64
		n  decimal.Decimal
	}
	var facts []fact
	sum := decimal.Zero
	for rows.Next() {
		var f fact
		if e = rows.Scan(&f.id, &f.n); e != nil {
			_ = rows.Close()
			return e
		}
		facts = append(facts, f)
		sum = sum.Add(f.n)
	}
	e = rows.Err()
	_ = rows.Close()
	if e != nil {
		return e
	}
	if !sum.Equal(total) {
		return fmt.Errorf("billing facts and actual wallet delta differ")
	}
	for _, f := range facts {
		if e = moveLots(context.WithValue(ctx, factContextKey{}, f.id), tx, user, event, f.n, "consume"); e != nil {
			return e
		}
	}
	return nil
}
