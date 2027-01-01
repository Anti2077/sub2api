package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Only load candidate video groups. Membership and offer eligibility are checked
// by the same user and account policies as gateway submissions.
func (r *videoJobs) VideoGroupIDs(ctx context.Context) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT DISTINCT ag.group_id FROM account_groups ag JOIN accounts a ON a.id=ag.account_id
 WHERE a.deleted_at IS NULL AND a.status='active' AND a.schedulable AND a.extra->'video_adapter'->>'enabled'='true'
 ORDER BY ag.group_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
func (r *videoJobs) UserVideoResult(ctx context.Context, uid int64, id string) (service.VideoJob, error) {
	var j service.VideoJob
	err := r.db.QueryRowContext(ctx, `SELECT id,model,account_id,status,result_ciphertext,mono_media,COALESCE(media_expires_at,0),COALESCE(mono_variant,''),COALESCE(media_sha256,'') FROM async_video_jobs
 WHERE user_id=$1 AND id=$2 AND status='completed'`, uid, id).Scan(&j.ID, &j.Model, &j.AccountID, &j.Status, &j.Ciphertext, &j.MonoMedia, &j.ExpiresAt, &j.Variant, &j.Digest)
	if errors.Is(err, sql.ErrNoRows) {
		return j, service.ErrVideoNotFound
	}
	return j, err
}

func (r *videoJobs) ListUserVideoTasks(ctx context.Context, uid int64, f service.VideoTaskFilter) (service.VideoTaskPage, error) {
	page := service.VideoTaskPage{Items: []service.UserVideoTask{}, Page: f.Page, PageSize: f.PageSize}
	const filters = ` FROM async_video_jobs WHERE user_id=$1
 AND ($2::bigint=0 OR api_key_id=$2)
 AND ($3::text='' OR id=$3)
 AND ($4::text='' OR model=$4)
 AND ($5::text='' OR status=$5 OR ($5='queued' AND status='submitting'))`
	args := []any{uid, f.KeyID, f.TaskID, f.Model, f.Status}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return page, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = tx.QueryRowContext(ctx, "SELECT count(*)"+filters, args...).Scan(&page.Total); err != nil {
		return page, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,model,api_key_id,CASE WHEN status='submitting' THEN 'queued' ELSE status END,
 created_at,updated_at,charge,seconds,resolution,COALESCE(ratio,''),COALESCE(media_expires_at,0),mono_media`+filters+` ORDER BY created_at DESC,id DESC LIMIT $6 OFFSET $7`, append(args, f.PageSize, (f.Page-1)*f.PageSize)...)
	if err != nil {
		return page, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var t service.UserVideoTask
		if err = rows.Scan(&t.ID, &t.Model, &t.KeyID, &t.Status, &t.Created, &t.Updated, &t.Cost, &t.Seconds, &t.Resolution, &t.Ratio, &t.ExpiresAt, &t.MonoMedia); err != nil {
			return page, err
		}
		page.Items = append(page.Items, t)
	}
	if err = rows.Err(); err != nil {
		return page, err
	}
	return page, tx.Commit()
}
