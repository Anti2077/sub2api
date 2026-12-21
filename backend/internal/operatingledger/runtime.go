package operatingledger

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"sync"
	"time"
)

// RuntimeStatus describes processing, never financial completeness. Activating
// preserves the existing event stream and unknown historical opening balances.
type RuntimeStatus struct {
	Status          string     `json:"status"`
	Version         string     `json:"version"`
	ActivationID    *string    `json:"activation_id"`
	ActivatedAt     *time.Time `json:"activated_at"`
	Policy          string     `json:"policy"`
	SnapshotWallets string     `json:"snapshot_wallets"`
	PendingWallets  string     `json:"pending_wallets"`
	PendingEvents   string     `json:"pending_events"`
	FailedWallets   string     `json:"failed_wallets"`
	LastAttemptAt   *time.Time `json:"last_attempt_at"`
	LastSuccessAt   *time.Time `json:"last_success_at"`
}

func (s *Store) Runtime(ctx context.Context) (*RuntimeStatus, error) {
	if !s.Available() {
		return nil, errors.New("ledger unavailable")
	}
	return runtimeStatus(ctx, s.db)
}

type runtimeQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func runtimeStatus(ctx context.Context, q runtimeQueryer) (*RuntimeStatus, error) {
	r := &RuntimeStatus{}
	e := q.QueryRowContext(ctx, `SELECT r.status,v.version::text,r.activation_id::text,r.activated_at,r.policy,
 (SELECT COUNT(*)::text FROM operating_ledger_activation_wallets WHERE activation_id=r.activation_id),
 (SELECT COUNT(*)::text FROM operating_ledger_wallets WHERE processed_seq<event_seq),
 (SELECT COALESCE(SUM(event_seq-processed_seq),0)::text FROM operating_ledger_wallets),
 (SELECT COUNT(*)::text FROM operating_ledger_projection_failures),r.last_attempt_at,r.last_success_at
 FROM operating_ledger_runtime r JOIN operating_ledger_versions v ON v.target_type='runtime' AND v.target_id='1' WHERE r.id=1`).Scan(&r.Status, &r.Version, &r.ActivationID, &r.ActivatedAt, &r.Policy, &r.SnapshotWallets, &r.PendingWallets, &r.PendingEvents, &r.FailedWallets, &r.LastAttemptAt, &r.LastSuccessAt)
	return r, e
}

func (s *Store) applyRuntime(ctx context.Context, tx *sql.Tx, p Payload, r *Result) error {
	var status string
	if e := tx.QueryRowContext(ctx, `SELECT status FROM operating_ledger_runtime WHERE id=1 FOR UPDATE`).Scan(&status); e != nil {
		return e
	}
	switch p.Kind {
	case "activate":
		if status != "inactive" {
			return business("kind", "ledger already initialized; resume preserves the original snapshot")
		}
		// Drain existing wallet writes before capturing a single consistent point.
		// A short lock timeout makes a busy system fail atomically rather than stall
		// billing indefinitely. No balance, frozen balance or event is rewritten.
		if _, e := tx.ExecContext(ctx, `SET LOCAL lock_timeout='2s'`); e != nil {
			return e
		}
		if _, e := tx.ExecContext(ctx, `LOCK TABLE users IN SHARE MODE`); e != nil {
			return e
		}
		if _, e := tx.ExecContext(ctx, `INSERT INTO operating_ledger_wallets(user_id,opening_available,opening_frozen)
   SELECT id,balance,COALESCE(frozen_balance,0) FROM users ON CONFLICT DO NOTHING`); e != nil {
			return e
		}
		if _, e := tx.ExecContext(ctx, `INSERT INTO operating_ledger_activation_wallets(activation_id,user_id,event_seq,available,frozen,observed_at)
   SELECT $1,u.id,w.event_seq,u.balance,COALESCE(u.frozen_balance,0),statement_timestamp()
   FROM users u JOIN operating_ledger_wallets w ON w.user_id=u.id`, r.ID); e != nil {
			return e
		}
		_, e := tx.ExecContext(ctx, `UPDATE operating_ledger_runtime SET status='active',activation_id=$1,activated_at=clock_timestamp() WHERE id=1`, r.ID)
		return e
	case "pause":
		if status != "active" {
			return business("kind", "only an active ledger can be paused")
		}
	case "resume":
		if status != "paused" {
			return business("kind", "only an initialized paused ledger can resume")
		}
	default:
		return invalid("kind", "activate, pause or resume required")
	}
	next := "paused"
	if p.Kind == "resume" {
		next = "active"
	}
	_, e := tx.ExecContext(ctx, `UPDATE operating_ledger_runtime SET status=$1 WHERE id=1`, next)
	return e
}

type ProcessResult struct {
	ProcessedEvents  int  `json:"processed_events"`
	AttemptedWallets int  `json:"attempted_wallets"`
	FailedWallets    int  `json:"failed_wallets"`
	Active           bool `json:"active"`
	Leader           bool `json:"leader"`
}

// ProcessActive holds a transaction-scoped leader lock, so cancellation, crashes
// and connection loss release it. Each wallet commits its own event checkpoint.
// Round-robin progress is persisted even for failed wallets, avoiding starvation.
// Uses a leader connection and a wallet connection; the app pool has both.
func (s *Store) ProcessActive(ctx context.Context, limit int) (*ProcessResult, error) {
	if limit < 1 || limit > 50 {
		return nil, invalid("limit", "1..50 wallets required")
	}
	if !s.Available() {
		return nil, errors.New("ledger unavailable")
	}
	out := &ProcessResult{}
	leader, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer func() { _ = leader.Rollback() }()
	if e = leader.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock(1396853831,1)`).Scan(&out.Leader); e != nil {
		return nil, e
	}
	if !out.Leader {
		return out, nil
	}
	var cursor int64
	var status string
	if e = leader.QueryRowContext(ctx, `SELECT status,last_wallet_id FROM operating_ledger_runtime WHERE id=1`).Scan(&status, &cursor); e != nil {
		return nil, e
	}
	out.Active = status == "active"
	if !out.Active {
		return out, nil
	}
	rows, e := leader.QueryContext(ctx, `SELECT user_id FROM operating_ledger_wallets WHERE processed_seq<event_seq ORDER BY (user_id>$1) DESC,user_id LIMIT $2`, cursor, limit)
	if e != nil {
		return nil, e
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if e = rows.Scan(&id); e != nil {
			_ = rows.Close()
			return nil, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	_ = rows.Close()
	if e != nil {
		return nil, e
	}
	if _, e = s.db.ExecContext(ctx, `UPDATE operating_ledger_runtime SET last_attempt_at=clock_timestamp() WHERE id=1`); e != nil {
		return nil, e
	}
	for _, id := range ids {
		if e = ctx.Err(); e != nil {
			return out, e
		}
		if e = s.db.QueryRowContext(ctx, `SELECT status FROM operating_ledger_runtime WHERE id=1`).Scan(&status); e != nil {
			return out, e
		}
		if status != "active" {
			out.Active = false
			break
		}
		one, cancel := context.WithTimeout(ctx, 2*time.Second)
		n, err := s.ProcessWallet(one, id, 500)
		cancel()
		out.AttemptedWallets++
		out.ProcessedEvents += n
		if err != nil {
			out.FailedWallets++
			_, e = s.db.ExecContext(ctx, `INSERT INTO operating_ledger_projection_failures(user_id,code) VALUES($1,'LEDGER_PROJECTION_FAILED') ON CONFLICT(user_id) DO UPDATE SET observed_at=clock_timestamp()`, id)
		} else {
			_, e = s.db.ExecContext(ctx, `DELETE FROM operating_ledger_projection_failures WHERE user_id=$1`, id)
		}
		if e != nil {
			return out, e
		}
		if _, e = s.db.ExecContext(ctx, `UPDATE operating_ledger_runtime SET last_wallet_id=$1 WHERE id=1`, id); e != nil {
			return out, e
		}
	}
	if out.FailedWallets == 0 {
		if _, e = s.db.ExecContext(ctx, `UPDATE operating_ledger_runtime SET last_success_at=clock_timestamp() WHERE id=1`); e != nil {
			return out, e
		}
	}
	return out, nil
}

// StartRuntimeWorker is owned by the application's dependency-injection cleanup.
// Inactive migrations do not project wallet events. Expired temporary read
// snapshots are removed in bounded batches. Financial facts, report versions and
// idempotency identities are retained for replay and audit.
func (s *Store) StartRuntimeWorker() func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var stop sync.Once
	go func() {
		defer close(done)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				tick, end := context.WithTimeout(ctx, 10*time.Second)
				_, err := s.ProcessActive(tick, 25)
				if err != nil && ctx.Err() == nil {
					// Never log SQL errors or payloads: they may contain private data.
					log.Print("[OperatingLedger] LEDGER_RUNTIME_TICK_FAILED; next tick retries durable checkpoints")
				}
				if tick.Err() == nil {
					if _, err = s.CleanupReadSnapshots(tick); err != nil && ctx.Err() == nil {
						log.Print("[OperatingLedger] LEDGER_READ_SNAPSHOT_CLEANUP_FAILED")
					}
				}
				end()
			}
		}
	}()
	return func() { stop.Do(cancel); <-done }
}

// CleanupReadSnapshots bounds privacy retention for ephemeral pagination data.
// It never deletes previews, operations, money evidence or immutable reports.
func (s *Store) CleanupReadSnapshots(ctx context.Context) (int64, error) {
	if !s.Available() {
		return 0, errors.New("ledger unavailable")
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM operating_ledger_read_snapshots WHERE token IN
 (SELECT token FROM operating_ledger_read_snapshots WHERE expires_at<=clock_timestamp() ORDER BY expires_at LIMIT 500 FOR UPDATE SKIP LOCKED)`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
