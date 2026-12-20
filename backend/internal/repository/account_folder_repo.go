package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type accountFolderRepository struct{ db *sql.DB }

func NewAccountFolderRepository(db *sql.DB) service.AccountFolderRepository {
	return &accountFolderRepository{db: db}
}

func (r *accountFolderRepository) Overview(ctx context.Context) (*service.AccountFolderOverview, error) {
	result := &service.AccountFolderOverview{Folders: []service.AccountFolder{}}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `WITH scopes AS MATERIALIZED (SELECT * FROM account_folder_scope_rules)
        SELECT f.id,f.name,f.parent_id,f.rules,
        (SELECT COUNT(*) FROM accounts a WHERE a.deleted_at IS NULL AND EXISTS (
            SELECT 1 FROM scopes scope WHERE scope.root_id=f.id
            AND account_matches_smart_folder_chain(a.platform,a.type,a.status,a.name,a.extra,a.schedulable,a.expires_at,a.auto_pause_on_expired,a.rate_limit_reset_at,a.overload_until,a.temp_unschedulable_until,scope.rule_chain))),
        (SELECT COUNT(*) FROM accounts a WHERE a.deleted_at IS NULL AND a.status='error' AND EXISTS (
            SELECT 1 FROM scopes scope WHERE scope.root_id=f.id
            AND account_matches_smart_folder_chain(a.platform,a.type,a.status,a.name,a.extra,a.schedulable,a.expires_at,a.auto_pause_on_expired,a.rate_limit_reset_at,a.overload_until,a.temp_unschedulable_until,scope.rule_chain)))
        FROM account_folders f ORDER BY LOWER(f.name),f.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		f := service.AccountFolder{}
		var rules []byte
		if err = rows.Scan(&f.ID, &f.Name, &f.ParentID, &rules, &f.AccountCount, &f.ErrorCount); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(rules, &f.Rules); err != nil {
			return nil, err
		}
		result.Folders = append(result.Folders, f)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*),COUNT(*) FILTER (WHERE NOT EXISTS(SELECT 1 FROM account_folder_scope_rules f WHERE f.root_id=f.id AND account_matches_smart_folder_chain(a.platform,a.type,a.status,a.name,a.extra,a.schedulable,a.expires_at,a.auto_pause_on_expired,a.rate_limit_reset_at,a.overload_until,a.temp_unschedulable_until,f.rule_chain))) FROM accounts a WHERE a.deleted_at IS NULL`).Scan(&result.Total, &result.Unfiled)
	if err != nil {
		return nil, err
	}
	return result, tx.Commit()
}

func folderDBError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return infraerrors.NotFound("ACCOUNT_FOLDER_NOT_FOUND", "Folder or account no longer exists")
	}
	var pgerr *pq.Error
	if errors.As(err, &pgerr) {
		switch pgerr.Code {
		case "23505":
			return infraerrors.BadRequest("ACCOUNT_FOLDER_DUPLICATE", "A folder with this name already exists here")
		case "23503":
			return infraerrors.NotFound("ACCOUNT_FOLDER_NOT_FOUND", "Parent folder no longer exists")
		case "23514":
			switch pgerr.Constraint {
			case "account_folders_cycle":
				return infraerrors.BadRequest("ACCOUNT_FOLDER_CYCLE", "Cannot move a folder under itself or a descendant")
			case "account_folders_depth":
				return infraerrors.BadRequest("ACCOUNT_FOLDER_DEPTH", "Folders support at most 16 levels, including the moved subtree")
			case "account_folders_inherit_parent":
				return infraerrors.BadRequest("ACCOUNT_FOLDER_INHERIT_PARENT", "Inherited folders require a parent")
			}
		}
	}
	return err
}
func (r *accountFolderRepository) Save(ctx context.Context, id int64, name string, parent *int64, rules *service.AccountFolderRules) (*service.AccountFolder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// The database guard validates cycles and subtree depth, including direct
	// SQL writes; delete uses the same lock. Rules remain independent by default.
	if err = rules.Validate(); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(246,1)`); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(rules)
	if err != nil {
		return nil, err
	}
	f := &service.AccountFolder{Rules: rules}
	if id == 0 {
		err = tx.QueryRowContext(ctx, `INSERT INTO account_folders(name,parent_id,rules) VALUES($1,$2,$3) RETURNING id,name,parent_id`, name, parent, string(payload)).Scan(&f.ID, &f.Name, &f.ParentID)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE account_folders SET name=$2,parent_id=$3,rules=$4 WHERE id=$1 RETURNING id,name,parent_id`, id, name, parent, string(payload)).Scan(&f.ID, &f.Name, &f.ParentID)
	}
	if err != nil {
		return nil, folderDBError(err)
	}
	return f, tx.Commit()
}
func (r *accountFolderRepository) Delete(ctx context.Context, id int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(246,1)`); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM account_folders WHERE id=$1`, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return folderDBError(sql.ErrNoRows)
	}
	return tx.Commit()
}
func (r *accountFolderRepository) Tags(ctx context.Context) ([]service.AccountTag, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT tag,COUNT(DISTINCT a.id) FROM accounts a
 CROSS JOIN LATERAL jsonb_array_elements_text(CASE WHEN jsonb_typeof(a.extra->'account_tags')='array' THEN a.extra->'account_tags' ELSE '[]'::jsonb END) tag
 WHERE a.deleted_at IS NULL GROUP BY tag ORDER BY LOWER(tag),tag`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := []service.AccountTag{}
	for rows.Next() {
		var tag service.AccountTag
		if err = rows.Scan(&tag.Name, &tag.AccountCount); err != nil {
			return nil, err
		}
		result = append(result, tag)
	}
	return result, rows.Err()
}

// One statement updates only the label key. Row locks protect concurrent edits;
// any missing target or tag-limit failure rolls the entire transaction back.
func (r *accountFolderRepository) UpdateTags(ctx context.Context, ids []int64, tags []string, operation string) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `UPDATE accounts a SET extra=COALESCE(extra,'{}'::jsonb) || jsonb_build_object('account_tags',
   (SELECT COALESCE(jsonb_agg(tag ORDER BY tag),'[]'::jsonb) FROM (
      SELECT DISTINCT tag FROM (
         SELECT jsonb_array_elements_text(CASE WHEN jsonb_typeof(a.extra->'account_tags')='array' THEN a.extra->'account_tags' ELSE '[]'::jsonb END) AS tag
         UNION ALL SELECT UNNEST($2::text[]) WHERE $3='add'
      ) candidates WHERE $3='add' OR NOT tag=ANY($2::text[])
   ) labels)) , updated_at=NOW()
 WHERE a.id=ANY($1::bigint[]) AND a.deleted_at IS NULL RETURNING jsonb_array_length(extra->'account_tags')`, pq.Array(ids), pq.Array(tags), operation)
	if err != nil {
		return 0, err
	}
	count := int64(0)
	overflow := false
	for rows.Next() {
		var size int
		if err = rows.Scan(&size); err != nil {
			break
		}
		count++
		overflow = overflow || size > service.MaxAccountTags
	}
	if err == nil {
		err = rows.Err()
	}
	if closeErr := rows.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return 0, err
	}
	if count != int64(len(ids)) {
		return 0, folderDBError(sql.ErrNoRows)
	}
	if overflow {
		return 0, infraerrors.BadRequest("INVALID_ACCOUNT_TAGS", "An account supports at most 32 tags")
	}
	return count, tx.Commit()
}

func (r *accountFolderRepository) Preview(ctx context.Context, rules *service.AccountFolderRules, options ...service.AccountFolderPreviewOptions) (*service.AccountFolderPreview, error) {
	if err := rules.Validate(); err != nil {
		return nil, err
	}
	var opt service.AccountFolderPreviewOptions
	if len(options) > 0 {
		opt = options[0]
	}
	if opt.ID < 0 || (opt.ParentID != nil && *opt.ParentID <= 0) {
		return nil, infraerrors.BadRequest("INVALID_ACCOUNT_FOLDER", "Invalid folder ID or parent")
	}
	payload, err := json.Marshal(rules)
	if err != nil {
		return nil, err
	}
	// Validate and query the hypothetical tree from one consistent read snapshot.
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if opt.ID > 0 {
		var id int64
		if err = tx.QueryRowContext(ctx, `SELECT id FROM account_folders WHERE id=$1`, opt.ID).Scan(&id); err != nil {
			return nil, folderDBError(err)
		}
	}
	if _, err = tx.ExecContext(ctx, `SELECT account_folder_validate_topology($1,$2,$3::jsonb)`, opt.ID, opt.ParentID, string(payload)); err != nil {
		return nil, folderDBError(err)
	}
	result := &service.AccountFolderPreview{Samples: []service.AccountFolderPreviewSample{}}
	rows, err := tx.QueryContext(ctx, `WITH scopes AS MATERIALIZED (
   SELECT * FROM account_folder_rule_sets($1,$2,$3::jsonb)
  ) SELECT a.id,a.name,COUNT(*) OVER(),
  COALESCE((SELECT jsonb_agg(DISTINCT f.root_id ORDER BY f.root_id) FROM scopes f WHERE f.root_id>0 AND
   account_matches_smart_folder_chain(a.platform,a.type,a.status,a.name,a.extra,a.schedulable,a.expires_at,a.auto_pause_on_expired,a.rate_limit_reset_at,a.overload_until,a.temp_unschedulable_until,f.rule_chain)), '[]'::jsonb)
  FROM accounts a WHERE a.deleted_at IS NULL AND EXISTS (
   SELECT 1 FROM scopes f WHERE f.root_id=$1 AND
   account_matches_smart_folder_chain(a.platform,a.type,a.status,a.name,a.extra,a.schedulable,a.expires_at,a.auto_pause_on_expired,a.rate_limit_reset_at,a.overload_until,a.temp_unschedulable_until,f.rule_chain))
  ORDER BY a.id LIMIT 10`, opt.ID, opt.ParentID, string(payload))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var sample service.AccountFolderPreviewSample
		var ids []byte
		if err := rows.Scan(&sample.ID, &sample.Name, &result.Total, &ids); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(ids, &sample.MatchingFolderIDs); err != nil {
			return nil, err
		}
		result.Samples = append(result.Samples, sample)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	return result, tx.Commit()
}
