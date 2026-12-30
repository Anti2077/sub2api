package operatingledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Every caller of /monthly has the same pre-existing global ledger:read scope.
// Actor-bound list snapshots cannot be used here. Bump the format when report
// semantics change: a historical version must never silently become current.
const monthlyScope = "admin_global_v1"
const monthlyFormat = "monthly_read_v2_cost_estimate"
const monthlyMaxAge = 5 * time.Minute
const monthlyComputeTimeout = 2 * time.Minute

func monthlyPending() error {
	return &Error{202, "LEDGER_REPORT_PENDING", "", "Monthly report is being prepared; retry shortly"}
}

// Monthly never computes a full-period report on the HTTP goroutine. Its only
// writes are bounded, derived queue state; all financial inputs remain intact.
// Fresh means observed within five minutes, not that no subsequent writes exist.
func (s *Store) Monthly(ctx context.Context, p Period) (*MonthlyReport, error) {
	p, err := ParsePeriod(p.From.Format(time.RFC3339Nano), p.To.Format(time.RFC3339Nano), p.Timezone)
	if err != nil {
		return nil, err
	}
	if !s.Available() {
		return nil, errors.New("ledger unavailable")
	}
	var raw []byte
	var reportID sql.NullString
	var failure sql.NullString
	var now time.Time
	var retryAfter time.Time
	from, to := monthlyPeriodKey(p)
	err = s.db.QueryRowContext(ctx, `SELECT q.report_id::text,q.failure_code,q.retry_after,clock_timestamp()
 FROM operating_ledger_monthly_reads q
 WHERE q.scope=$1 AND q.period_from=$2 AND q.period_to=$3 AND q.timezone=$4 AND q.format_version=$5`,
		monthlyScope, from, to, p.Timezone, monthlyFormat).Scan(&reportID, &failure, &retryAfter, &now)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		if reportID.Valid {
			if err = s.db.QueryRowContext(ctx, `SELECT report FROM operating_ledger_report_versions WHERE id=$1`, reportID.String).Scan(&raw); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
		}
		var report MonthlyReport
		if reportID.Valid && json.Unmarshal(raw, &report) == nil && matchingMonthlyReport(&report, reportID.String, p, now) {
			if usableMonthlyReport(&report, reportID.String, p, now) {
				return &report, nil
			}
			if failure.Valid && now.Before(retryAfter) {
				report.SnapshotStatus = "stale"
				report.RefreshStatus = "failed"
				return &report, nil
			}
			if err = s.enqueueMonthly(ctx, p); err != nil {
				return nil, err
			}
			report.SnapshotStatus = "stale"
			report.RefreshStatus = "pending"
			return &report, nil
		}
		if failure.Valid && now.Before(retryAfter) {
			return nil, &Error{503, failure.String, "", "Monthly report unavailable; retry shortly"}
		}
	}
	if err = s.enqueueMonthly(ctx, p); err != nil {
		return nil, err
	}
	return nil, monthlyPending()
}

func usableMonthlyReport(r *MonthlyReport, id string, p Period, now time.Time) bool {
	return matchingMonthlyReport(r, id, p, now) && now.Sub(r.AsOf) < monthlyMaxAge
}

func matchingMonthlyReport(r *MonthlyReport, id string, p Period, now time.Time) bool {
	return r != nil && r.ReportVersion == id && r.Period.From.Equal(p.From) && r.Period.To.Equal(p.To) &&
		r.Period.Timezone == p.Timezone && !r.AsOf.IsZero() && !r.AsOf.After(now)
}

func monthlyPeriodKey(p Period) (string, string) {
	return p.From.UTC().Format(time.RFC3339Nano), p.To.UTC().Format(time.RFC3339Nano)
}

func (s *Store) enqueueMonthly(ctx context.Context, p Period) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Nonblocking admission prevents many distinct periods from consuming an
	// unbounded queue or making HTTP readers wait behind a report computation.
	var admission bool
	if err = tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock(1396853831,3)`).Scan(&admission); err != nil {
		return err
	}
	if !admission {
		return monthlyPending()
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM operating_ledger_monthly_reads WHERE last_requested_at<clock_timestamp()-interval '1 day' AND (lease_until IS NULL OR lease_until<clock_timestamp())`); err != nil {
		return err
	}
	var admitted bool
	from, to := monthlyPeriodKey(p)
	err = tx.QueryRowContext(ctx, `INSERT INTO operating_ledger_monthly_reads(scope,period_from,period_to,timezone,format_version)
 SELECT $1,$2,$3,$4,$5 WHERE
 EXISTS(SELECT 1 FROM operating_ledger_monthly_reads WHERE scope=$1 AND period_from=$2 AND period_to=$3 AND timezone=$4 AND format_version=$5)
 OR (SELECT COUNT(*) FROM operating_ledger_monthly_reads)<64
 ON CONFLICT(scope,period_from,period_to,timezone,format_version) DO UPDATE
 SET requested=TRUE,last_requested_at=clock_timestamp()
 RETURNING TRUE`, monthlyScope, from, to, p.Timezone, monthlyFormat).Scan(&admitted)
	if errors.Is(err, sql.ErrNoRows) {
		return &Error{503, "LEDGER_UNAVAILABLE", "", "Monthly report queue is full; retry shortly"}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// RefreshMonthly claims one period in a short transaction and releases that
// connection before report computation. Durable leases prevent duplicate work;
// this also works when the database pool has only one connection.
func (s *Store) RefreshMonthly(ctx context.Context) (bool, error) {
	return s.refreshMonthly(ctx, s.Report)
}

func (s *Store) refreshMonthly(ctx context.Context, compute func(context.Context, Period) (*MonthlyReport, error)) (bool, error) {
	claim, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = claim.Rollback() }()
	token := uuid.NewString()
	var p Period
	var from, to string
	claimStarted := time.Now()
	err = claim.QueryRowContext(ctx, `WITH next AS (
 SELECT scope,period_from,period_to,timezone,format_version FROM operating_ledger_monthly_reads
 WHERE scope=$1 AND format_version=$2 AND requested AND retry_after<=clock_timestamp()
 AND (lease_until IS NULL OR lease_until<clock_timestamp()) ORDER BY last_requested_at LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE operating_ledger_monthly_reads q SET lease_token=$3,lease_until=clock_timestamp()+interval '150 seconds'
 FROM next n WHERE (q.scope,q.period_from,q.period_to,q.timezone,q.format_version)=(n.scope,n.period_from,n.period_to,n.timezone,n.format_version)
 RETURNING q.period_from,q.period_to,q.timezone`, monthlyScope, monthlyFormat, token).Scan(&from, &to, &p.Timezone)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		logMonthlyStage(token, "claim", claimStarted, err)
		return false, err
	}
	if err = claim.Commit(); err != nil {
		logMonthlyStage(token, "claim_commit", claimStarted, err)
		return true, err
	}
	p, err = ParsePeriod(from, to, p.Timezone)
	if err != nil {
		logMonthlyStage(token, "period_parse", claimStarted, err)
		return true, err
	}
	LogReadStage(token, "claim", claimStarted, nil)
	computeStarted := time.Now()
	job, cancel := context.WithTimeout(ctx, monthlyComputeTimeout)
	r, computeErr := compute(job, p)
	if job.Err() != nil {
		computeErr = job.Err()
	}
	cancel()
	if computeErr == nil && (r == nil || !usableMonthlyReport(r, r.ReportVersion, p, time.Now())) {
		computeErr = errors.New("invalid monthly report output")
	}
	if ctx.Err() != nil {
		// Shutdown does not publish a failure. The lease recovers on restart.
		return true, ctx.Err()
	}
	publication, end := context.WithTimeout(ctx, 2*time.Second)
	defer end()
	publicationStarted := time.Now()
	if computeErr != nil {
		logMonthlyStage(token, "compute", computeStarted, computeErr)
		code := "LEDGER_UNAVAILABLE"
		if errors.Is(computeErr, context.DeadlineExceeded) {
			code = "LEDGER_REPORT_TIMEOUT"
		}
		_, err = s.db.ExecContext(publication, `UPDATE operating_ledger_monthly_reads SET requested=FALSE,lease_token=NULL,lease_until=NULL,failure_code=$2,retry_after=clock_timestamp()+interval '30 seconds' WHERE lease_token=$1`, token, code)
		if err != nil {
			return true, err
		}
		return true, computeErr
	}
	LogReadStage(token, "compute", computeStarted, nil)
	result, err := s.db.ExecContext(publication, `UPDATE operating_ledger_monthly_reads SET report_id=$2,requested=FALSE,lease_token=NULL,lease_until=NULL,failure_code=NULL,retry_after=clock_timestamp() WHERE lease_token=$1 AND lease_until>clock_timestamp()`, token, r.ReportVersion)
	if err != nil {
		logMonthlyStage(token, "publish", publicationStarted, err)
		return true, err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		err = errors.New("monthly report lease lost before publication")
	}
	LogReadStage(token, "publish", publicationStarted, err)
	return true, err
}

// LogReadStage records correlation and diagnostic classifications without SQL,
// bound arguments, driver messages, or any financial values.
func LogReadStage(correlationID, stage string, started time.Time, err error) {
	if err == nil {
		log.Printf("[OperatingLedger] read_stage stage=%s correlation_id=%s outcome=success elapsed_ms=%d", stage, correlationID, time.Since(started).Milliseconds())
		return
	}
	var pending *Error
	if errors.As(err, &pending) && pending.Code == "LEDGER_REPORT_PENDING" {
		log.Printf("[OperatingLedger] read_stage stage=%s correlation_id=%s outcome=pending elapsed_ms=%d", stage, correlationID, time.Since(started).Milliseconds())
		return
	}
	outcome, code, sqlstate := "failed", "internal_error", "none"
	if err != nil {
		outcome, code = "failed", "internal_error"
		var pe *pq.Error
		var le *Error
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			code = "deadline_exceeded"
		case errors.Is(err, context.Canceled):
			code = "context_canceled"
		case errors.As(err, &pe):
			code, sqlstate = string(pe.Code.Name()), string(pe.Code)
		case errors.As(err, &le):
			code = le.Code
		}
	}
	log.Printf("[OperatingLedger] read_stage stage=%s correlation_id=%s outcome=%s error_type=%T error_code=%s sqlstate=%s elapsed_ms=%d", stage, correlationID, outcome, err, code, sqlstate, time.Since(started).Milliseconds())
}

func logMonthlyStage(taskID, stage string, started time.Time, err error) {
	LogReadStage(taskID, stage, started, err)
}

// A separate worker prevents slow monthly joins from blocking event projection.
// Stop cancels the in-flight SQL and waits for it; it never orphans a goroutine.
func (s *Store) StartMonthlyWorker() func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var once sync.Once
	go func() {
		defer close(done)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				tick, end := context.WithTimeout(ctx, monthlyComputeTimeout+5*time.Second)
				_, err := s.RefreshMonthly(tick)
				end()
				if err != nil && ctx.Err() == nil {
					logMonthlyStage(uuid.NewString(), "worker_tick", time.Now(), err)
				}
			}
		}
	}()
	return func() { once.Do(cancel); <-done }
}
