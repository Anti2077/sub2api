package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

type videoJobs struct{ db *sql.DB }

const videoColumns = `id,user_id,api_key_id,group_id,account_id,account_fingerprint,idempotency_key,request_hash,model,resolution,seconds,unit,COALESCE(ratio,''),base_cost,charge,purchase,multiplier,status,COALESCE(upstream_id,''),COALESCE(result_ciphertext,''),attempts,mono_media,COALESCE(media_expires_at,0),COALESCE(vendor_refund_cny,0),COALESCE(vendor_resolved_model,''),COALESCE(mono_variant,''),COALESCE(expected_width,0),COALESCE(expected_height,0),COALESCE(reference_seconds,0),COALESCE(media_sha256,''),vendor_spend_cny`

func scanVideo(row *sql.Row) (j service.VideoJob, err error) {
	err = row.Scan(&j.ID, &j.UserID, &j.KeyID, &j.GroupID, &j.AccountID, &j.Fingerprint, &j.Token, &j.Hash, &j.Model, &j.Resolution, &j.Seconds, &j.Unit, &j.Ratio, &j.Quote.Base, &j.Quote.Charge, &j.Quote.Purchase, &j.Multiplier, &j.Status, &j.UpstreamID, &j.Ciphertext, &j.Attempts, &j.MonoMedia, &j.ExpiresAt, &j.RefundedCNY, &j.VendorResolvedModel, &j.Variant, &j.Width, &j.Height, &j.ReferenceSeconds, &j.Digest, &j.Spend)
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
 (id,user_id,api_key_id,group_id,account_id,account_fingerprint,idempotency_key,request_hash,model,resolution,seconds,unit,base_cost,charge,purchase,multiplier,ratio,status,poll_after,mono_media,mono_variant,expected_width,expected_height,reference_seconds)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,NULLIF($17,''),'submitting',now()+interval '2 minutes',$18,NULLIF($19,''),NULLIF($20,0),NULLIF($21,0),$22)
 ON CONFLICT(api_key_id,idempotency_key) DO NOTHING`, j.ID, j.UserID, j.KeyID, j.GroupID, j.AccountID, j.Fingerprint, j.Token, j.Hash, j.Model, j.Resolution, j.Seconds, j.Unit, j.Quote.Base, j.Quote.Charge, j.Quote.Purchase, j.Multiplier, j.Ratio, j.MonoMedia, j.Variant, j.Width, j.Height, j.ReferenceSeconds)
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
	if err = lockVideoCapacity(ctx, tx, j); err != nil {
		return j, false, err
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

func NewVideoJobs(db *sql.DB) service.VideoJobs { return &videoJobs{db} }

// Acquire owner locks before counting active reservations. Separate READ COMMITTED
// statements see the previous waiter's commit even on independent connections.
func lockVideoCapacity(ctx context.Context, tx *sql.Tx, j service.VideoJob) error {
	var userLimit, accountLimit int
	var keyID int64
	err := tx.QueryRowContext(ctx, `SELECT concurrency FROM users WHERE id=$1 AND status='active' AND deleted_at IS NULL FOR UPDATE`, j.UserID).Scan(&userLimit)
	if err == nil {
		err = tx.QueryRowContext(ctx, `SELECT id FROM api_keys WHERE id=$1 AND user_id=$2 AND group_id=$3 AND deleted_at IS NULL AND status='active' AND (expires_at IS NULL OR expires_at>now()) FOR UPDATE`, j.KeyID, j.UserID, j.GroupID).Scan(&keyID)
	}
	if err == nil {
		err = tx.QueryRowContext(ctx, `SELECT concurrency FROM accounts WHERE id=$1 AND status='active' AND deleted_at IS NULL AND schedulable AND EXISTS (SELECT 1 FROM account_groups WHERE account_id=$1 AND group_id=$2) FOR UPDATE`, j.AccountID, j.GroupID).Scan(&accountLimit)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrVideoUnavailable
	}
	if err != nil {
		return err
	}
	var ok bool
	err = tx.QueryRowContext(ctx, `WITH active AS (
 SELECT user_id,account_id,api_key_id,charge FROM async_video_jobs
 WHERE status NOT IN ('completed','failed') AND (user_id=$1 OR account_id=$2)
 ), pending AS (SELECT SUM(charge) AS amount FROM active WHERE api_key_id=$3)
 SELECT (SELECT count(*) FROM active WHERE user_id=$1)<=$4 AND (SELECT count(*) FROM active WHERE account_id=$2)<=$5
 AND (quota<=0 OR quota_used+amount<=quota)
 AND (rate_limit_5h<=0 OR amount+CASE WHEN window_5h_start+interval '5 hours'<=now() THEN 0 ELSE usage_5h END<=rate_limit_5h)
 AND (rate_limit_1d<=0 OR amount+CASE WHEN window_1d_start+interval '24 hours'<=now() THEN 0 ELSE usage_1d END<=rate_limit_1d)
 AND (rate_limit_7d<=0 OR amount+CASE WHEN window_7d_start+interval '7 days'<=now() THEN 0 ELSE usage_7d END<=rate_limit_7d)
 FROM api_keys,pending WHERE id=$3`, j.UserID, j.AccountID, j.KeyID, userLimit, accountLimit).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return service.ErrVideoUnavailable
	}
	return nil
}

// attempts is also a fencing token. A timed-out worker cannot overwrite a newer poll.
func (r *videoJobs) ClaimVideo(ctx context.Context) (service.VideoJob, error) {
	return scanVideo(r.db.QueryRowContext(ctx, `UPDATE async_video_jobs SET attempts=attempts+1,poll_after=now()+interval '90 seconds'
 WHERE id=(SELECT id FROM async_video_jobs WHERE poll_after<=now() AND status NOT IN ('failed','completed','unknown')
 ORDER BY poll_after,id LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING `+videoColumns))
}

func (r *videoJobs) UpdateVideo(ctx context.Context, claim service.VideoJob, status asyncvideo.State, upstream, ciphertext string) (service.VideoJob, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return claim, err
	}
	defer func() { _ = tx.Rollback() }()
	j, err := scanVideo(tx.QueryRowContext(ctx, `SELECT `+videoColumns+` FROM async_video_jobs WHERE id=$1 FOR UPDATE`, claim.ID))
	if err != nil {
		return claim, err
	}
	if j.Status == asyncvideo.Completed || j.Status == asyncvideo.Failed || j.Status == asyncvideo.Unknown || j.Attempts != claim.Attempts || j.Status != claim.Status {
		return j, nil
	}
	if j.UpstreamID != "" && upstream != j.UpstreamID {
		return j, service.ErrVideoConflict
	}
	var next any
	switch status {
	case asyncvideo.Queued, asyncvideo.Running:
		next = 2 << min(j.Attempts, 5)
	case asyncvideo.Completed, asyncvideo.Failed:
		if err = settleVideo(ctx, tx, j, status == asyncvideo.Completed); err != nil {
			return j, err
		}
	case asyncvideo.Unknown:
	default:
		return j, service.ErrVideoConflict
	}
	saved, err := scanVideo(tx.QueryRowContext(ctx, `UPDATE async_video_jobs SET vendor_spend_cny=COALESCE($9::numeric,vendor_spend_cny),media_sha256=NULLIF($10,''),status=$2,upstream_id=NULLIF($3,''),result_ciphertext=NULLIF($4,''),media_expires_at=NULLIF($6::bigint,0),vendor_refund_cny=NULLIF($7::numeric,0),vendor_resolved_model=COALESCE(NULLIF($8::text,''),vendor_resolved_model),updated_at=now(),poll_after=now()+$5::int*interval '1 second' WHERE id=$1 RETURNING `+videoColumns, j.ID, status, upstream, ciphertext, next, claim.ExpiresAt, claim.RefundedCNY, claim.VendorResolvedModel, claim.Spend, claim.Digest))
	if err != nil {
		return j, err
	}
	if err = tx.Commit(); err != nil {
		return j, err
	}
	return saved, nil
}

// Return the hold inside the same transaction as any successful charge. This
// keeps existing ledger, wallet and quota semantics without a visible credit gap.
func settleVideo(ctx context.Context, tx *sql.Tx, j service.VideoJob, success bool) error {
	source := map[string]any{"kind": "video_release", "request_id": j.ID, "api_key_id": strconv.FormatInt(j.KeyID, 10)}
	if err := setOperatingLedgerSource(ctx, tx, j.UserID, source); err != nil {
		return err
	}
	var uid int64
	err := tx.QueryRowContext(ctx, `UPDATE users SET balance=balance+$1,frozen_balance=frozen_balance-$1,updated_at=now() WHERE id=$2 AND frozen_balance>=$1 AND deleted_at IS NULL RETURNING id`, j.Quote.Charge, j.UserID).Scan(&uid)
	if err != nil || !success {
		return err
	}
	billing := &usageBillingRepository{}
	cmd := &service.UsageBillingCommand{RequestID: j.ID, RequestFingerprint: j.Hash, APIKeyID: j.KeyID, UserID: j.UserID, AccountID: j.AccountID, AccountType: service.AccountTypeAPIKey, Model: j.Model, MediaType: "video", BalanceCost: j.Quote.Charge, APIKeyQuotaCost: j.Quote.Charge, APIKeyRateLimitCost: j.Quote.Charge, AccountQuotaCost: j.Quote.Purchase, AccountQuotaHasDailyLimit: true, AccountQuotaHasWeeklyLimit: true}
	cmd.Normalize()
	ok, err := billing.claimUsageBillingKey(ctx, tx, cmd)
	if err != nil {
		return err
	}
	if !ok {
		return service.ErrVideoConflict
	}
	source["kind"] = "usage"
	source["balance_charge"] = usageBillingAmount(j.Quote.Charge).String()
	if err = setOperatingLedgerSource(ctx, tx, j.UserID, source); err != nil {
		return err
	}
	if err = billing.applyUsageBillingEffects(ctx, tx, cmd, &service.UsageBillingApplyResult{}); err != nil {
		return err
	}
	cmds := []*service.UsageBillingCommand{cmd}
	if err = recordOperatingLedgerBilling(ctx, tx, cmds, cmds, []bool{true}); err != nil {
		return err
	}
	mode, media, endpoint := string(service.BillingModeVideo), "video", "/v1/videos"
	log := &service.UsageLog{UserID: j.UserID, APIKeyID: j.KeyID, AccountID: j.AccountID, GroupID: &j.GroupID, RequestID: j.ID, Model: j.Model, RequestedModel: j.Model, TotalCost: j.Quote.Base, ActualCost: j.Quote.Charge, AccountStatsCost: &j.Quote.Purchase, RateMultiplier: j.Multiplier, BillingMode: &mode, BillingTier: &j.Unit, MediaType: &media, InboundEndpoint: &endpoint, VideoCount: 1, VideoResolution: &j.Resolution, VideoDurationSeconds: &j.Seconds, RequestType: service.RequestTypeSync, CreatedAt: time.Now()}
	inserted, err := (&usageLogRepository{}).createSingle(ctx, tx, log)
	if err != nil {
		return err
	}
	if !inserted {
		return service.ErrVideoConflict
	}
	return nil
}

// The request reference on a lost client receipt is searchable but never returned.
// A stable (created_at,id) cursor avoids duplicates if new orders arrive mid-page.
func (r *videoJobs) ListVideoOrders(ctx context.Context, q, status, before string) (service.VideoOrderPage, error) {
	page := service.VideoOrderPage{Items: make([]service.VideoOrder, 0, service.VideoOrderLimit)}
	rows, err := r.db.QueryContext(ctx, `
 SELECT j.id,COALESCE(u.username,''),COALESCE(a.name,''),j.model,j.resolution,j.seconds,
        j.charge::text,j.status,j.created_at,j.updated_at,COALESCE(j.vendor_resolved_model,'')
 FROM async_video_jobs j LEFT JOIN users u ON u.id=j.user_id LEFT JOIN accounts a ON a.id=j.account_id
 WHERE ($1::text='' OR j.id=$1 OR j.idempotency_key=$1 OR u.username=$1)
 AND ($2::text='' OR j.status=$2)
 AND ($3::text='' OR (j.created_at,j.id)<(SELECT created_at,id FROM async_video_jobs WHERE id=$3))
 ORDER BY j.created_at DESC,j.id DESC LIMIT $4`, q, status, before, service.VideoOrderLimit+1)
	if err != nil {
		return page, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if len(page.Items) == service.VideoOrderLimit {
			page.Next = page.Items[len(page.Items)-1].ID
			break
		}
		var item service.VideoOrder
		if err = rows.Scan(&item.ID, &item.Username, &item.Account, &item.Model, &item.Resolution, &item.Seconds, &item.Charge, &item.Status, &item.Created, &item.Updated, &item.VendorResolvedModel); err != nil {
			return page, err
		}
		page.Items = append(page.Items, item)
	}
	return page, rows.Err()
}
