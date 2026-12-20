//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestRecursiveFolderInheritedScopeIntegration(t *testing.T) {
	ctx := context.Background()
	repo := &accountFolderRepository{db: integrationDB}
	list := newAccountRepositoryWithSQL(integrationEntClient, integrationDB, nil)
	suffix := fmt.Sprint(time.Now().UnixNano())
	var ids []int64
	for i, tags := range [][]string{{"relay", "vendor", "GPT"}, {"relay", "other", "GPT"}, {"relay", "vendor", "image"}, {"GPT"}, {"vendor", "GPT"}, {}} {
		raw, err := json.Marshal(map[string]any{"account_tags": tags})
		require.NoError(t, err)
		var id int64
		status := "active"
		if i == 0 {
			status = "error"
		}
		require.NoError(t, integrationDB.QueryRowContext(ctx, `INSERT INTO accounts(name,platform,type,credentials,status,extra) VALUES($1,'openai','apikey','{}',$2,$3::jsonb) RETURNING id`, "recursive-"+suffix+fmt.Sprint(i), status, string(raw)).Scan(&id))
		ids = append(ids, id)
		t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, `DELETE FROM accounts WHERE id=$1`, id) })
	}
	save := func(name string, parent *int64, rules service.AccountFolderRules) *service.AccountFolder {
		f, err := repo.Save(ctx, 0, name+suffix, parent, &rules)
		require.NoError(t, err)
		t.Cleanup(func() { _ = repo.Delete(ctx, f.ID) })
		return f
	}
	root := save("relay", nil, service.AccountFolderRules{Name: suffix, Tags: []string{"relay"}})
	vendor := save("vendor", &root.ID, service.AccountFolderRules{InheritParent: true, Tags: []string{"vendor"}})
	bucket := save("model-purpose", &vendor.ID, service.AccountFolderRules{InheritParent: true})
	gpt := save("GPT", &bucket.ID, service.AccountFolderRules{InheritParent: true, Tags: []string{"GPT"}})
	legacy := save("legacy-independent", &root.ID, service.AccountFolderRules{Name: suffix, Tags: []string{"GPT"}})
	_ = save("duplicate", &bucket.ID, service.AccountFolderRules{InheritParent: true, Tags: []string{"GPT"}})
	check := func(f *service.AccountFolder, want []int64, errors int64) {
		t.Helper()
		scope, err := service.WithAccountFolderFilter(ctx, fmt.Sprint(f.ID))
		require.NoError(t, err)
		var got []int64
		// The same paginated query resolves select-all / filtered bulk target IDs.
		for page := 1; page <= len(want)+1; page++ {
			rows, p, err := list.ListWithFilters(scope, pagination.PaginationParams{Page: page, PageSize: 1}, "", "", "", suffix, 0, "")
			require.NoError(t, err)
			require.EqualValues(t, len(want), p.Total)
			for _, a := range rows {
				got = append(got, a.ID)
			}
			if len(rows) == 0 {
				break
			}
		}
		require.ElementsMatch(t, want, got)
		o, err := repo.Overview(ctx)
		require.NoError(t, err)
		found := false
		for _, x := range o.Folders {
			if x.ID == f.ID {
				found = true
				require.EqualValues(t, len(want), x.AccountCount)
				require.Equal(t, errors, x.ErrorCount)
			}
		}
		require.True(t, found)
		preview, err := repo.Preview(ctx, f.Rules, service.AccountFolderPreviewOptions{ID: f.ID, ParentID: f.ParentID})
		require.NoError(t, err)
		require.EqualValues(t, len(want), preview.Total)
		var previewIDs []int64
		for _, sample := range preview.Samples {
			previewIDs = append(previewIDs, sample.ID)
			require.Contains(t, sample.MatchingFolderIDs, f.ID)
		}
		require.ElementsMatch(t, want, previewIDs)
	}
	check(root, ids[:5], 1)
	check(vendor, []int64{ids[0], ids[2]}, 1)
	check(bucket, []int64{ids[0], ids[2]}, 1)
	check(gpt, ids[:1], 1)
	check(legacy, []int64{ids[0], ids[1], ids[3], ids[4]}, 1)
	// IDs 3 and 4 entered the root's aggregate via an independent descendant.
	// They must NEVER leak backwards into the inherited vendor/GPT chain.
	preview, err := repo.Preview(ctx, &service.AccountFolderRules{InheritParent: true, Tags: []string{"GPT"}}, service.AccountFolderPreviewOptions{ParentID: &vendor.ID})
	require.NoError(t, err)
	require.EqualValues(t, 1, preview.Total)
	// Preview a move with all descendants and ensure it does not persist anything.
	preview, err = repo.Preview(ctx, bucket.Rules, service.AccountFolderPreviewOptions{ID: bucket.ID, ParentID: &root.ID})
	require.NoError(t, err)
	require.EqualValues(t, 3, preview.Total)
	check(bucket, []int64{ids[0], ids[2]}, 1)
	moved, err := repo.Save(ctx, bucket.ID, bucket.Name, &root.ID, bucket.Rules)
	require.NoError(t, err)
	bucket = moved
	check(bucket, ids[:3], 1)
	check(gpt, ids[:2], 1)
	// An empty independent parent has no direct scope. Its independent child can
	// populate the aggregate; that aggregate is still not an inheritance source.
	empty := save("container", nil, service.AccountFolderRules{})
	emptyChild := save("empty-inherited", &empty.ID, service.AccountFolderRules{InheritParent: true, Name: suffix, Tags: []string{"GPT"}})
	check(emptyChild, nil, 0)
	check(empty, nil, 0)
	_ = save("independent-inside-container", &empty.ID, service.AccountFolderRules{Name: suffix, Tags: []string{"GPT"}})
	check(empty, []int64{ids[0], ids[1], ids[3], ids[4]}, 1)
	check(emptyChild, nil, 0)
	scope, err := service.WithAccountFolderFilter(ctx, "unfiled")
	require.NoError(t, err)
	unfiled, p, err := list.ListWithFilters(scope, pagination.PaginationParams{Page: 1, PageSize: 100}, "", "", "", suffix, 0, "")
	require.NoError(t, err)
	require.EqualValues(t, 1, p.Total)
	require.Equal(t, ids[5], unfiled[0].ID)
	// Overview and global unfiled selection agree without the fixture's search filter.
	_, allUnfiled, err := list.ListWithFilters(scope, pagination.PaginationParams{Page: 1, PageSize: 100}, "", "", "", "", 0, "")
	require.NoError(t, err)
	overview, err := repo.Overview(ctx)
	require.NoError(t, err)
	require.Equal(t, overview.Unfiled, allUnfiled.Total)
	// Contradictory cross-level rules are valid and match zero, without flattening
	// all/any/exclude predicates into an unsafe union of labels.
	impossible := save("contradiction", &vendor.ID, service.AccountFolderRules{InheritParent: true, ExcludeTags: []string{"vendor"}})
	check(impossible, nil, 0)
	// Soft deleted accounts cannot reappear in overview, preview or bulk selection.
	_, err = integrationDB.ExecContext(ctx, `UPDATE accounts SET deleted_at=NOW() WHERE id=$1`, ids[0])
	require.NoError(t, err)
	check(gpt, ids[1:2], 0)
}

func TestRecursiveFolderTopologyAndMigrationIntegration(t *testing.T) {
	ctx := context.Background()
	repo := &accountFolderRepository{db: integrationDB}
	suffix := fmt.Sprint(time.Now().UnixNano())
	root, err := repo.Save(ctx, 0, "depth-root"+suffix, nil, &service.AccountFolderRules{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.Delete(ctx, root.ID) })
	parent := root
	for depth := 2; depth <= 16; depth++ {
		f, err := repo.Save(ctx, 0, fmt.Sprintf("depth-%d-%s", depth, suffix), &parent.ID, &service.AccountFolderRules{})
		require.NoError(t, err)
		parent = f
	}
	_, err = repo.Save(ctx, 0, "depth17"+suffix, &parent.ID, &service.AccountFolderRules{})
	require.ErrorContains(t, err, "16 levels")
	_, err = repo.Save(ctx, root.ID, root.Name, &parent.ID, root.Rules)
	require.ErrorContains(t, err, "descendant")
	_, err = repo.Preview(ctx, root.Rules, service.AccountFolderPreviewOptions{ID: root.ID, ParentID: &parent.ID})
	require.ErrorContains(t, err, "descendant")
	_, err = repo.Save(ctx, root.ID, root.Name, &root.ID, root.Rules)
	require.ErrorContains(t, err, "descendant")
	missing := int64(9223372036854775800)
	_, err = repo.Save(ctx, 0, "missing"+suffix, &missing, root.Rules)
	require.ErrorContains(t, err, "no longer exists")
	_, err = repo.Preview(ctx, root.Rules, service.AccountFolderPreviewOptions{ID: missing})
	require.Error(t, err)
	_, err = repo.Save(ctx, 0, "inherited-root"+suffix, nil, &service.AccountFolderRules{InheritParent: true})
	require.ErrorContains(t, err, "require a parent")
	// Moving an entire existing subtree must account for its deepest descendant.
	other, err := repo.Save(ctx, 0, "other-root"+suffix, nil, &service.AccountFolderRules{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.Delete(ctx, other.ID) })
	_, err = repo.Save(ctx, root.ID, root.Name, &other.ID, root.Rules)
	require.ErrorContains(t, err, "16 levels")
	// The trigger also rejects direct SQL cycles, without relying on Go checks.
	_, err = integrationDB.ExecContext(ctx, `UPDATE account_folders SET parent_id=$2 WHERE id=$1`, root.ID, parent.ID)
	require.Error(t, err)
	// Migration is additive and idempotent, preserving the actual saved JSON.
	var before, after string
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT rules::text FROM account_folders WHERE id=$1`, root.ID).Scan(&before))
	migration, err := migrations.FS.ReadFile("256_recursive_account_folders.sql")
	require.NoError(t, err)
	_, err = integrationDB.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT rules::text FROM account_folders WHERE id=$1`, root.ID).Scan(&after))
	require.Equal(t, before, after)
	require.NoError(t, repo.Delete(ctx, root.ID))
	var count int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_folders WHERE id=$1`, parent.ID).Scan(&count))
	require.Zero(t, count)
}

func TestRecursiveFolderLegacyMatchersFailClosedIntegration(t *testing.T) {
	for _, rules := range []string{`{}`, `{"inherit_parent":true}`, `{"inherit_parent":true,"tags":["GPT"]}`} {
		var old8, old12 bool
		require.NoError(t, integrationDB.QueryRow(`SELECT
   account_matches_smart_folder('openai','apikey','active','test','{"account_tags":["GPT"]}',true,NULL,$1::jsonb),
   account_matches_smart_folder('openai','apikey','active','test','{"account_tags":["GPT"]}',true,NULL,true,NULL,NULL,NULL,$1::jsonb)`, rules).Scan(&old8, &old12))
		require.False(t, old8, rules)
		require.False(t, old12, rules)
	}
	var runtime bool
	require.NoError(t, integrationDB.QueryRow(`SELECT account_matches_smart_folder_chain('openai','apikey','active','test','{}',true,NULL,true,NULL,NULL,NOW()+INTERVAL '1 hour',ARRAY['{"runtime_states":["cooling"]}'::jsonb])`).Scan(&runtime))
	require.True(t, runtime)
}

func TestRecursiveFolderConcurrentMovesIntegration(t *testing.T) {
	ctx := context.Background()
	repo := &accountFolderRepository{db: integrationDB}
	suffix := fmt.Sprint(time.Now().UnixNano())
	a, err := repo.Save(ctx, 0, "concurrent-a"+suffix, nil, &service.AccountFolderRules{})
	require.NoError(t, err)
	b, err := repo.Save(ctx, 0, "concurrent-b"+suffix, nil, &service.AccountFolderRules{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = repo.Delete(ctx, a.ID); _ = repo.Delete(ctx, b.ID) })
	var wg sync.WaitGroup
	wg.Add(2)
	start := make(chan struct{})
	out := make(chan error, 2)
	go func() { defer wg.Done(); <-start; _, e := repo.Save(ctx, a.ID, a.Name, &b.ID, a.Rules); out <- e }()
	go func() { defer wg.Done(); <-start; _, e := repo.Save(ctx, b.ID, b.Name, &a.ID, b.Rules); out <- e }()
	close(start)
	wg.Wait()
	close(out)
	successes := 0
	for e := range out {
		if e == nil {
			successes++
		} else {
			require.ErrorContains(t, e, "descendant")
		}
	}
	require.Equal(t, 1, successes)
}
