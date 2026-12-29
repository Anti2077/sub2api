//go:build unit

package routes

import (
	"database/sql"
	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// Opt in only with a scratch Unix socket. Create a fresh database for each run.
func videoTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dir := os.Getenv("VIDEO_TEST_SOCKET")
	if dir == "" {
		t.Skip("set VIDEO_TEST_SOCKET to an isolated PostgreSQL socket directory")
	}
	require.Regexp(t, regexp.MustCompile(`^/tmp/video[a-zA-Z0-9.]+/cluster$`), dir)
	name := "test_video_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	connect := func(dbname string) *sql.DB {
		db, err := sql.Open("postgres", "host="+dir+" port=57469 user=nobody sslmode=disable dbname="+dbname)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, db.Close()) })
		return db
	}
	admin := connect("postgres")
	_, err := admin.Exec("CREATE DATABASE " + name)
	require.NoError(t, err)
	t.Cleanup(func() { _, e := admin.Exec("DROP DATABASE " + name); require.NoError(t, e) })
	db := connect(name)
	require.NoError(t, repository.ApplyMigrations(t.Context(), db))
	_, err = db.Exec(`INSERT INTO users(id,email,password_hash,balance) VALUES(700,'video@example.invalid','disabled',6);
 INSERT INTO groups(id,name,platform,subscription_type) VALUES(701,'Video test','openai','standard');
 INSERT INTO accounts(id,name,platform,type) VALUES(702,'Mock video','openai','apikey');
 INSERT INTO account_groups(account_id,group_id) VALUES(702,701);
 INSERT INTO api_keys(id,user_id,group_id,key,name) VALUES(703,700,701,'mock-video','Video test');`)
	require.NoError(t, err)
	return db
}

func TestAsyncVideoPGSchema(t *testing.T) {
	db := videoTestDatabase(t)
	var n int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM async_video_jobs").Scan(&n))
	require.Zero(t, n)
}

func videoBalances(t *testing.T, db *sql.DB, available, frozen float64, count int) {
	t.Helper()
	var a, f float64
	var n int
	require.NoError(t, db.QueryRow("SELECT balance, frozen_balance, (SELECT count(*) FROM async_video_jobs) FROM users WHERE id=700").Scan(&a, &f, &n))
	require.Equal(t, available, a)
	require.Equal(t, frozen, f)
	require.Equal(t, count, n)
	t.Logf("available=%.8f frozen=%.8f jobs=%d", a, f, n)
}

func TestAsyncVideoPGReserve(t *testing.T) {
	db := videoTestDatabase(t)
	store := repository.NewVideoJobs(db)
	ctx := t.Context()
	j := service.VideoJob{Token: uuid.NewString(), Hash: strings.Repeat("a", 64), Fingerprint: strings.Repeat("b", 64), Model: "video-test", Unit: "request", Resolution: "720p", Seconds: 5, Multiplier: 2, Quote: asyncvideo.Quote{Base: 3, Charge: 6, Purchase: 2}, UserID: 700, GroupID: 701, AccountID: 702, KeyID: 703}
	const N = 12
	var jobs [N]service.VideoJob
	var created [N]bool
	var errs [N]error
	var wg sync.WaitGroup
	for i := range N {
		wg.Go(func() {
			item := j
			item.ID = "vid_" + uuid.NewString()
			jobs[i], created[i], errs[i] = store.ReserveVideo(ctx, item)
		})
	}
	wg.Wait()
	winners := 0
	for i := range N {
		require.NoError(t, errs[i])
		require.Equal(t, jobs[0].ID, jobs[i].ID)
		if created[i] {
			winners++
		}
	}
	require.Equal(t, 1, winners)
	videoBalances(t, db, 0, 6, 1)
	j.ID = "vid_" + uuid.NewString()
	j.Hash = strings.Repeat("c", 64)
	_, _, err := store.ReserveVideo(ctx, j)
	require.ErrorIs(t, err, service.ErrVideoConflict)
	j.Token = uuid.NewString()
	_, _, err = store.ReserveVideo(ctx, j)
	require.ErrorIs(t, err, service.ErrVideoUnavailable)
	videoBalances(t, db, 0, 6, 1)
	saved, err := store.UpdateVideo(ctx, jobs[0], asyncvideo.Queued, "mock-order", "")
	require.NoError(t, err)
	_, err = store.FindVideo(ctx, 700, 704, 701, saved.ID, "")
	require.ErrorIs(t, err, service.ErrVideoNotFound)
	for i := range N {
		wg.Go(func() { jobs[i], errs[i] = store.UpdateVideo(ctx, saved, asyncvideo.Failed, "mock-order", "") })
	}
	wg.Wait()
	for i := range N {
		require.NoError(t, errs[i])
		require.Equal(t, asyncvideo.Failed, jobs[i].Status)
	}
	videoBalances(t, db, 6, 0, 1)
	var refunds int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM operating_ledger_events WHERE source->>'kind'='video_release' AND available_after-available_before=6").Scan(&refunds))
	require.Equal(t, 1, refunds)
	t.Logf("concurrent=%d winners=%d refund_events=%d", N, winners, refunds)
}
