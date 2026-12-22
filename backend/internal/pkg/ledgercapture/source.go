// Package ledgercapture carries source identities inside the existing wallet
// transaction. Attribution is never a claim about cash or accounting income.
package ledgercapture

import (
	"context"
	"encoding/json"
	"entgo.io/ent/dialect"
	"errors"
	"strconv"

	dbent "github.com/Wei-Shaw/sub2api/ent"
)

type Source struct {
	Kind     string `json:"kind"`
	UserID   string `json:"user_id"`
	SourceID string `json:"source_id"`
}

func New(kind string, userID int64, sourceID string) Source {
	return Source{Kind: kind, UserID: strconv.FormatInt(userID, 10), SourceID: sourceID}
}

// Set refuses a pool client: the marker and wallet mutation must share a tx.
// It accepts identities only; raw codes, provider metadata and secrets never enter it.
func Set(ctx context.Context, s Source) error {
	tx := dbent.TxFromContext(ctx)
	if tx == nil {
		return errors.New("wallet source requires existing transaction")
	}
	switch s.Kind {
	case "payment", "promo", "auth_first_bind", "affiliate_transfer", "admin_balance", "payment_refund_debit", "payment_refund_return":
	default:
		return errors.New("unsupported wallet source")
	}
	id, err := strconv.ParseInt(s.UserID, 10, 64)
	if err != nil || id <= 0 || s.SourceID == "" || len(s.SourceID) > 100 {
		return errors.New("invalid wallet source identity")
	}
	// SQLite is the existing business-service test adapter and has no ledger
	// trigger/outbox schema. Preserve its business transaction behavior; actual
	// attribution is covered by the PostgreSQL integration suite.
	if tx.Client().Driver().Dialect() == dialect.SQLite {
		return nil
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = tx.Client().ExecContext(ctx, `SELECT set_config('sub2api.ledger_source',$1,true)`, string(data))
	return err
}
func Clear(ctx context.Context) error {
	tx := dbent.TxFromContext(ctx)
	if tx == nil {
		return errors.New("wallet source requires existing transaction")
	}
	if tx.Client().Driver().Dialect() == dialect.SQLite {
		return nil
	}
	_, err := tx.Client().ExecContext(ctx, `SELECT set_config('sub2api.ledger_source','{}',true)`)
	return err
}

// With clears even a zero/no-op wallet mutation before another mutation can
// inherit it. Failure propagates so the enclosing business transaction rolls back.
func With(ctx context.Context, s Source, fn func() error) error {
	if err := Set(ctx, s); err != nil {
		return err
	}
	callErr := fn()
	clearErr := Clear(ctx)
	if callErr != nil {
		return callErr
	}
	return clearErr
}

type paymentOrderKey struct{}

func WithPaymentOrder(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, paymentOrderKey{}, id)
}
func PaymentOrder(ctx context.Context) int64 {
	id, _ := ctx.Value(paymentOrderKey{}).(int64)
	return id
}

// ContextSource requests attribution for a repository wallet operation. Run
// owns a transaction only when there is no caller transaction to reuse.
type sourceKey struct{}

func ContextSource(ctx context.Context, source Source) context.Context {
	return context.WithValue(ctx, sourceKey{}, source)
}
func Run[T any](ctx context.Context, client *dbent.Client, fn func(context.Context) (T, error)) (out T, err error) {
	source, ok := ctx.Value(sourceKey{}).(Source)
	if !ok {
		return fn(ctx)
	}
	ctx = context.WithValue(ctx, sourceKey{}, nil)
	tx := dbent.TxFromContext(ctx)
	owned := tx == nil
	if owned {
		tx, err = client.Tx(ctx)
		if err != nil {
			return out, err
		}
		defer func() { _ = tx.Rollback() }()
		ctx = dbent.NewTxContext(ctx, tx)
	}
	err = With(ctx, source, func() error { var e error; out, e = fn(ctx); return e })
	if err != nil {
		return out, err
	}
	if owned {
		err = tx.Commit()
	}
	return out, err
}
