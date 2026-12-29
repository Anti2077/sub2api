package repository

import (
	"context"
	"database/sql"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

type videoJobs struct{ db *sql.DB }

const videoColumns = `id,user_id,api_key_id,group_id,account_id,account_fingerprint,idempotency_key,request_hash,model,resolution,seconds,unit,base_cost,charge,purchase,multiplier,status,COALESCE(upstream_id,''),COALESCE(result_ciphertext,''),attempts`

func scanVideo(row *sql.Row) (j service.VideoJob, err error) {
	err = row.Scan(&j.ID, &j.UserID, &j.KeyID, &j.GroupID, &j.AccountID, &j.Fingerprint, &j.Token, &j.Hash, &j.Model, &j.Resolution, &j.Seconds, &j.Unit, &j.Quote.Base, &j.Quote.Charge, &j.Quote.Purchase, &j.Multiplier, &j.Status, &j.UpstreamID, &j.Ciphertext, &j.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		err = service.ErrVideoNotFound
	}
	return
}

func (r *videoJobs) FindVideo(ctx context.Context, user, key, group int64, id, token string) (service.VideoJob, error) {
	return scanVideo(r.db.QueryRowContext(ctx, `SELECT `+videoColumns+` FROM async_video_jobs WHERE user_id=$1 AND api_key_id=$2 AND group_id=$3 AND (($4::text<>'' AND id=$4) OR ($4='' AND $5::text<>'' AND idempotency_key=$5))`, user, key, group, id, token))
}

func (r *videoJobs) ReserveVideo(ctx context.Context, j service.VideoJob) (service.VideoJob, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return j, false, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO async_video_jobs
 (id,user_id,api_key_id,group_id,account_id,account_fingerprint,idempotency_key,request_hash,model,resolution,seconds,unit,base_cost,charge,purchase,multiplier,status,poll_after)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,'submitting',now()+interval '2 minutes')
 ON CONFLICT(api_key_id,idempotency_key) DO NOTHING`, j.ID, j.UserID, j.KeyID, j.GroupID, j.AccountID, j.Fingerprint, j.Token, j.Hash, j.Model, j.Resolution, j.Seconds, j.Unit, j.Quote.Base, j.Quote.Charge, j.Quote.Purchase, j.Multiplier)
	if err != nil {
		return j, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return j, false, err
	}
	if n == 0 {
		old, e := scanVideo(tx.QueryRowContext(ctx, `SELECT `+videoColumns+` FROM async_video_jobs WHERE api_key_id=$1 AND idempotency_key=$2`, j.KeyID, j.Token))
		if e != nil {
			return j, false, e
		}
		if old.Hash != j.Hash || old.UserID != j.UserID || old.GroupID != j.GroupID {
			return j, false, service.ErrVideoConflict
		}
		return old, false, nil
	}
	if err = setOperatingLedgerSource(ctx, tx, j.UserID, map[string]any{"kind": "video_hold", "request_id": j.ID}); err != nil {
		return j, false, err
	}
	_, err = reserveUsageBillingBatchImageBalance(ctx, tx, &service.BatchImageBalanceHoldCommand{UserID: j.UserID, HoldAmount: j.Quote.Charge})
	if errors.Is(err, service.ErrBatchImageInsufficientBalance) {
		err = service.ErrVideoUnavailable
	}
	if err != nil {
		return j, false, err
	}
	if err = tx.Commit(); err != nil {
		return j, false, err
	}
	j.Status = "submitting"
	return j, true, nil
}
