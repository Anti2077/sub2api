//go:build unit

package routes

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type videoFakeAccounts struct {
	service.AccountRepository
	account service.Account
}

func (a *videoFakeAccounts) ListByGroup(_ context.Context, g int64) ([]service.Account, error) {
	if g != 701 {
		return nil, service.ErrGroupNotFound
	}
	return []service.Account{a.account}, nil
}
func (a *videoFakeAccounts) GetByID(_ context.Context, id int64) (*service.Account, error) {
	if id != 702 {
		return nil, service.ErrAccountNotFound
	}
	return &a.account, nil
}

type mockVideoVendor struct {
	service.HTTPUpstream
	posts, gets atomic.Int32
	poll        string
}

func (v *mockVideoVendor) Do(req *http.Request, proxy string, account int64, n int) (*http.Response, error) {
	if account != 702 || req.Header.Get("Authorization") != "Bearer mock-upstream" || req.URL.Host != "video.example.org" || req.Header.Get("Idempotency-Key") != "" {
		return nil, fmt.Errorf("unexpected vendor identity")
	}
	var reply string
	switch {
	case req.Method == "POST" && req.URL.Path == "/v1/videos":
		v.posts.Add(1)
		reply = `{"id":"mock-task","status":"queued"}`
	case req.Method == "GET" && req.URL.Path == "/v1/videos/mock-task":
		v.gets.Add(1)
		reply = v.poll
	default:
		return nil, fmt.Errorf("unexpected vendor call")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
}

func newVideoFlow(t *testing.T, db *sql.DB, v *mockVideoVendor) (*gin.Engine, *service.VideoRuntime, *videoRouteAPIKeyRepo) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Gateway.MaxBodySize = 1 << 20
	cfg.Totp.EncryptionKey = strings.Repeat("ab", 32)
	cipher, err := repository.NewAESEncryptor(cfg)
	require.NoError(t, err)
	gid := int64(701)
	group := &service.Group{ID: gid, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, SubscriptionType: service.SubscriptionTypeStandard, RateMultiplier: 2, AllowImageGeneration: true}
	keys := &videoRouteAPIKeyRepo{keys: map[string]*service.APIKey{}}
	for i, name := range []string{"sk-mock-first", "sk-mock-other"} {
		keys.keys[name] = &service.APIKey{ID: int64(703 + i), Key: name, UserID: 700, Status: service.StatusActive, GroupID: &gid, Group: group, User: &service.User{ID: 700, Role: service.RoleUser, Status: service.StatusActive, Balance: 6, Concurrency: 5}}
	}
	accounts := &videoFakeAccounts{account: service.Account{ID: 702, GroupIDs: []int64{701}, Status: service.StatusActive, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Schedulable: true, Concurrency: 3, Credentials: map[string]any{"base_url": "https://video.example.org", "api_key": "mock-upstream"}, Extra: map[string]any{service.VideoAdapterExtraKey: map[string]any{"enabled": true, "models": []any{map[string]any{"model": "video-test", "unit": "request", "format": "prompt", "prices": map[string]any{"default": 3}, "costs": map[string]any{"default": 2}}}}}}}
	rates := &videoRouteRateRepo{}
	auth := service.NewAPIKeyService(keys, nil, &videoRouteGroupRepo{groups: map[int64]*service.Group{gid: group}}, nil, rates, nil, cfg)
	gateway := service.NewOpenAIGatewayService(accounts, nil, nil, nil, nil, rates, nil, cfg, nil, nil, nil, nil, nil, v, nil, nil, nil, nil, nil, nil, nil, nil)
	runtime := gateway.ConfigureVideoJobs(repository.NewVideoJobs(db), cipher, nil)
	t.Cleanup(gateway.CloseOpenAIWSPool)
	h := &handler.Handlers{Gateway: &handler.GatewayHandler{}, OpenAIGateway: handler.NewOpenAIGatewayHandler(gateway, nil, nil, auth, nil, nil, nil, nil, cfg), AsyncImage: handler.NewAsyncImageHandler(nil, nil)}
	router := gin.New()
	RegisterGatewayRoutes(router, h, middleware.NewAPIKeyAuthMiddleware(auth, nil, cfg), nil, nil, nil, nil, nil, cfg)
	return router, runtime, keys
}

func videoHTTP(r *gin.Engine, key, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/v1/videos"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	if token != "" {
		req.Header.Set("Idempotency-Key", token)
	}
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestAsyncVideoPGSubmit(t *testing.T) {
	db := videoTestDatabase(t)
	v := &mockVideoVendor{poll: `{"id":"mock-task","status":"failed"}`}
	router, _, _ := newVideoFlow(t, db, v)
	const key = "sk-mock-first"
	catalog := videoHTTP(router, key, "GET", "/models", "", "")
	require.Equal(t, 200, catalog.Code, catalog.Body.String())
	require.JSONEq(t, `{"data":[{"model":"video-test","format":"prompt","unit":"request","prices":{"default":6}}]}`, catalog.Body.String())
	token := uuid.NewString()
	const body = `{"model":"video-test","prompt":"sea","duration":"5","resolution":"720p","ratio":"16:9"}`
	var wg sync.WaitGroup
	var recs [8]*httptest.ResponseRecorder
	for i := range recs {
		wg.Go(func() { recs[i] = videoHTTP(router, key, "POST", "", token, body) })
	}
	wg.Wait()
	var id string
	for _, w := range recs {
		require.Equal(t, 202, w.Code, w.Body.String())
		var j service.VideoReceipt
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &j))
		if id == "" {
			id = j.ID
		}
		require.NotEmpty(t, id)
		require.Equal(t, id, j.ID)
		require.Equal(t, asyncvideo.Queued, j.Status)
		require.Equal(t, 6.0, j.Cost)
	}
	require.EqualValues(t, 1, v.posts.Load())
	videoBalances(t, db, 0, 6, 1)
	require.Equal(t, 409, videoHTTP(router, key, "POST", "", token, strings.Replace(body, "sea", "sun", 1)).Code)
	require.Equal(t, 404, videoHTTP(router, "sk-mock-other", "GET", "/"+id, "", "").Code)
	// A freshly built service has no in-memory receipt. Only PostgreSQL survives.
	router2, runtime, keys := newVideoFlow(t, db, v)
	keys.setBalance(key, 0)
	w := videoHTTP(router2, key, "GET", "/"+id, "", "")
	require.Equal(t, 200, w.Code, w.Body.String())
	_, err := db.Exec("UPDATE async_video_jobs SET poll_after=now() WHERE id=$1", id)
	require.NoError(t, err)
	processed, err := runtime.PollOne(t.Context())
	require.NoError(t, err)
	require.True(t, processed)
	processed, err = runtime.PollOne(t.Context())
	require.NoError(t, err)
	require.False(t, processed)
	videoBalances(t, db, 6, 0, 1)
	require.EqualValues(t, 1, v.gets.Load())
	require.EqualValues(t, 1, v.posts.Load())
	require.JSONEq(t, fmt.Sprintf(`{"id":%q,"model":"video-test","status":"failed","cost":6}`, id), videoHTTP(router2, key, "GET", "/"+id, "", "").Body.String())
	t.Logf("requests=%d provider_posts=%d recovered_polls=%d", len(recs), v.posts.Load(), v.gets.Load())
}

func TestAsyncVideoPGComplete(t *testing.T) {
	db := videoTestDatabase(t)
	v := &mockVideoVendor{poll: `{"id":"mock-task","status":"completed","url":"https://cdn.example.org/ok.mp4"}`}
	router, runtime, _ := newVideoFlow(t, db, v)
	const key = "sk-mock-first"
	token := uuid.NewString()
	const body = `{"model":"video-test","prompt":"sea","duration":"5","resolution":"720p","ratio":"16:9"}`
	w := videoHTTP(router, key, "POST", "", token, body)
	require.Equal(t, 202, w.Code, w.Body.String())
	var j service.VideoReceipt
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &j))
	videoBalances(t, db, 0, 6, 1)
	_, err := db.Exec("UPDATE async_video_jobs SET poll_after=now() WHERE id=$1", j.ID)
	require.NoError(t, err)
	processed, err := runtime.PollOne(t.Context())
	require.NoError(t, err)
	require.True(t, processed)
	videoBalances(t, db, 0, 0, 1)
	var ciphertext string
	var logs, facts int
	require.NoError(t, db.QueryRow(`SELECT result_ciphertext,
 (SELECT count(*) FROM usage_logs WHERE request_id=$1 AND actual_cost=6 AND account_stats_cost=2 AND video_count=1),
 (SELECT count(*) FROM operating_ledger_billing_facts WHERE request_id=$1 AND balance_charge=6)
 FROM async_video_jobs WHERE id=$1 AND status='completed'`, j.ID).Scan(&ciphertext, &logs, &facts))
	require.NotEmpty(t, ciphertext)
	require.NotContains(t, ciphertext, "cdn.example.org")
	require.Equal(t, 1, logs)
	require.Equal(t, 1, facts)
	recovered, worker, keys := newVideoFlow(t, db, v)
	keys.setBalance(key, 0)
	read := videoHTTP(recovered, key, "GET", "/"+j.ID, "", "")
	require.Equal(t, 200, read.Code)
	require.JSONEq(t, fmt.Sprintf(`{"id":%q,"model":"video-test","status":"completed","url":"https://cdn.example.org/ok.mp4","cost":6}`, j.ID), read.Body.String())
	processed, err = worker.PollOne(t.Context())
	require.NoError(t, err)
	require.False(t, processed)
	require.EqualValues(t, 1, v.posts.Load())
	require.EqualValues(t, 1, v.gets.Load())
	t.Logf("usage_logs=%d billing_facts=%d charge=6 purchase=2 encrypted_result_recovered=true", logs, facts)
}

// A failure late in settlement must roll back every side effect. A new worker
// can then poll the original provider order without a second submission.
func TestAsyncVideoPGSettlementRollback(t *testing.T) {
	db := videoTestDatabase(t)
	v := &mockVideoVendor{poll: `{"id":"mock-task","status":"completed","url":"https://cdn.example.org/ok.mp4"}`}
	router, worker, _ := newVideoFlow(t, db, v)
	w := videoHTTP(router, "sk-mock-first", "POST", "", uuid.NewString(), `{"model":"video-test","prompt":"sea","duration":"5","resolution":"720p","ratio":"16:9"}`)
	require.Equal(t, 202, w.Code, w.Body.String())
	var j service.VideoReceipt
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &j))
	_, err := db.Exec("ALTER TABLE usage_logs ADD CONSTRAINT video_test_failure CHECK (video_count=0)")
	require.NoError(t, err)
	due := func() {
		t.Helper()
		_, e := db.Exec("UPDATE async_video_jobs SET poll_after=now() WHERE id=$1", j.ID)
		require.NoError(t, e)
	}
	due()
	processed, err := worker.PollOne(t.Context())
	require.True(t, processed)
	require.ErrorContains(t, err, "video_test_failure")
	videoBalances(t, db, 0, 6, 1)
	var facts int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM operating_ledger_billing_facts WHERE request_id=$1", j.ID).Scan(&facts))
	require.Zero(t, facts)
	_, err = db.Exec("ALTER TABLE usage_logs DROP CONSTRAINT video_test_failure")
	require.NoError(t, err)
	_, recovered, _ := newVideoFlow(t, db, v)
	due()
	processed, err = recovered.PollOne(t.Context())
	require.NoError(t, err)
	require.True(t, processed)
	videoBalances(t, db, 0, 0, 1)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM operating_ledger_billing_facts WHERE request_id=$1 AND balance_charge=6", j.ID).Scan(&facts))
	require.Equal(t, 1, facts)
	require.EqualValues(t, 1, v.posts.Load())
	require.EqualValues(t, 2, v.gets.Load())
	t.Log("injected usage insert failure: hold preserved, facts 0 -> 1 on retry, provider_posts=1")
}
