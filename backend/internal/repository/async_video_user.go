package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Only load candidate video groups. Membership and offer eligibility are checked
// by the same user and account policies as gateway submissions.
func (r *videoJobs) VideoGroupIDs(ctx context.Context) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT DISTINCT ag.group_id FROM account_groups ag JOIN accounts a ON a.id=ag.account_id
 WHERE a.deleted_at IS NULL AND a.status='active' AND a.schedulable AND (a.extra->'video_adapter'->>'enabled'='true' OR
 (a.extra->'media_catalog'->>'enabled'='true' AND a.extra->'media_catalog'->>'media_type'='video'))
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

// Reserve the names even for disabled or unrecognized protocols. The
// public directory must not substitute a channel's token price for them.
func (r *videoJobs) MediaGroupModels(ctx context.Context) (map[int64]map[string]bool, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT DISTINCT ag.group_id, COALESCE(names.model,'')
 FROM account_groups ag JOIN accounts a ON a.id=ag.account_id
 LEFT JOIN LATERAL (
 SELECT jsonb_object_keys(CASE WHEN jsonb_typeof(a.credentials->'model_mapping')='object' THEN a.credentials->'model_mapping' ELSE '{}'::jsonb END) AS model
 UNION ALL
 SELECT v->>'model' FROM (VALUES (a.extra->'media_catalog'->'variants'),(a.extra->'mono_variants'->'variants')) AS catalogs(variants)
 CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(variants)='array' THEN variants ELSE '[]'::jsonb END) AS v
 ) AS names ON true
 WHERE a.deleted_at IS NULL AND (a.extra ? 'media_catalog' OR a.extra ? 'mono_variants')`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]map[string]bool{}
	for rows.Next() {
		var group int64
		var model string
		if err = rows.Scan(&group, &model); err != nil {
			return nil, err
		}
		if out[group] == nil {
			out[group] = map[string]bool{}
		}
		if model != "" {
			out[group][strings.ToLower(model)] = true
		}
	}
	return out, rows.Err()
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
 created_at,updated_at,charge,seconds,resolution,COALESCE(ratio,''),COALESCE(media_expires_at,0),mono_media,unit`+filters+` ORDER BY created_at DESC,id DESC LIMIT $6 OFFSET $7`, append(args, f.PageSize, (f.Page-1)*f.PageSize)...)
	if err != nil {
		return page, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var t service.UserVideoTask
		if err = rows.Scan(&t.ID, &t.Model, &t.KeyID, &t.Status, &t.Created, &t.Updated, &t.Cost, &t.Seconds, &t.Resolution, &t.Ratio, &t.ExpiresAt, &t.MonoMedia, &t.Unit); err != nil {
			return page, err
		}
		page.Items = append(page.Items, t)
	}
	if err = rows.Err(); err != nil {
		return page, err
	}
	return page, tx.Commit()
}
