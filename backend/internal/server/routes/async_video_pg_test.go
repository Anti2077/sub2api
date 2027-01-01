//go:build integration

package routes

import (
	"bufio"
	"context"
	"database/sql"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// Run the same scenarios in CI and against a private, socket-only local cluster.
// Never accept an external DSN. Each scenario owns a fresh migrated database.
func TestAsyncVideoPG(t *testing.T) {
	if os.Getenv("VIDEO_TEST_CHILD") == "post" {
		data, err := io.ReadAll(os.Stdin)
		require.NoError(t, err)
		db, err := sql.Open("postgres", string(data))
		require.NoError(t, err)
		defer func() { _ = db.Close() }()
		v := &mockVideoVendor{onPost: func() {
			_, _ = os.Stdout.WriteString("mock-post-started\n")
			<-t.Context().Done()
		}}
		router, _, _ := newVideoFlow(t, db, v)
		videoHTTP(router, "sk-mock-first", "POST", "", uuid.NewString(), testVideoInput)
		t.Fatal("mock post returned before termination")
	}
	var endpoint *url.URL
	dir := os.Getenv("VIDEO_TEST_SOCKET")
	if dir == "" {
		if os.Getenv("CI") == "" {
			ensureAuthRouteDockerAvailable(t)
		}
		instance, err := tcpostgres.Run(t.Context(), "postgres:18.1-alpine3.23", tcpostgres.WithDatabase("postgres"), tcpostgres.WithUsername("postgres"), tcpostgres.WithPassword(uuid.NewString()), tcpostgres.BasicWaitStrategies())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, instance.Terminate(context.Background())) })
		dsn, err := instance.ConnectionString(t.Context(), "sslmode=disable")
		require.NoError(t, err)
		endpoint, err = url.Parse(dsn)
		require.NoError(t, err)
	} else {
		require.Regexp(t, regexp.MustCompile(`^/tmp/video[a-zA-Z0-9.]+/cluster$`), dir)
	}
	dsnFor := func(name string) string {
		if endpoint == nil {
			return "host=" + dir + " port=57469 user=nobody sslmode=disable dbname=" + name
		}
		u := *endpoint
		u.Path = "/" + name
		return u.String()
	}
	cases := []struct {
		name string
		run  func(*testing.T, *sql.DB)
	}{
		{"ConfiguredMedia", checkConfiguredMedia}, {"MonoRuntimeImages", checkRuntimeImages}, {"MonoRuntimeVideos", checkRuntimeVideos},
		{"MonoImagePurchase", checkMonoImagePurchase},
		{"MonoImageCatalog", checkMonoImageCatalog},
		{"MonoContent", checkMonoContent}, {"MonoRefund", checkMonoRefund}, {"MonoPending", checkMonoPending}, {"MonoBlocked", checkMonoBlocked}, {"Muse", checkVideoMuse}, {"MuseRejected", checkVideoMuseRejected}, {"MuseLost", checkVideoMuseLost}, {"Schema", checkVideoSchema}, {"Reserve", checkVideoReserve},
		{"Complete", checkVideoComplete}, {"SettlementRollback", checkVideoSettlementRollback},
		{"LostReceiptAdmin", checkVideoLostReceiptAdmin}, {"DefiniteRejection", checkVideoDefiniteRejection},
		{"ExpiredLease", checkVideoExpiredLease},
	}
	t.Run("KilledDuringPost", func(t *testing.T) {
		db := videoTestDatabase(t, dsnFor)
		var name string
		require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&name))
		checkVideoKilledDuringPost(t, db, dsnFor(name))
	})
	for _, tc := range []struct{ name, status string }{
		{"Submit", "failed"}, {"Failure", "failure"}, {"Expired", "expired"}, {"Rejected", "rejected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkVideoSubmit(t, videoTestDatabase(t, dsnFor), tc.status)
		})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, videoTestDatabase(t, dsnFor)) })
	}
}

func videoTestDatabase(t *testing.T, dsnFor func(string) string) *sql.DB {
	t.Helper()
	name := "test_video_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	connect := func(dbname string) *sql.DB {
		db, err := sql.Open("postgres", dsnFor(dbname))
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

func checkVideoSchema(t *testing.T, db *sql.DB) {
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

func checkVideoReserve(t *testing.T, db *sql.DB) {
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

// The child has its own gateway, connection pool and memory. Interrupt it after
// the hold commits but before the mock vendor returns a task identifier.
func checkVideoKilledDuringPost(t *testing.T, db *sql.DB, dsn string) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	bin, err := os.Executable()
	require.NoError(t, err)
	child := exec.CommandContext(ctx, bin, "-test.run=^TestAsyncVideoPG$")
	child.Env = append(os.Environ(), "VIDEO_TEST_CHILD=post")
	child.Stdin = strings.NewReader(dsn)
	pipe, err := child.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, child.Start())
	scan := bufio.NewScanner(pipe)
	for scan.Scan() {
		if scan.Text() == "mock-post-started" {
			break
		}
	}
	require.Equal(t, "mock-post-started", scan.Text())
	require.NoError(t, child.Process.Kill())
	require.Error(t, child.Wait())
	videoBalances(t, db, 0, 6, 1)
	var token string
	require.NoError(t, db.QueryRow("UPDATE async_video_jobs SET poll_after=now() WHERE status='submitting' RETURNING idempotency_key").Scan(&token))
	v := &mockVideoVendor{}
	router, worker, _ := newVideoFlow(t, db, v)
	did, err := worker.PollOne(t.Context())
	require.NoError(t, err)
	require.True(t, did)
	w := videoHTTP(router, "sk-mock-first", "POST", "", token, testVideoInput)
	require.Equal(t, 202, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"status":"unknown"`)
	require.Zero(t, v.posts.Load())
	require.Zero(t, v.gets.Load())
	videoBalances(t, db, 0, 6, 1)
}
