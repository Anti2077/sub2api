//go:build integration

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
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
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

type videoFlowSettings struct {
	service.SettingRepository
	multiplier string
}

func (s *videoFlowSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{service.SettingBalanceRechargeMult: s.multiplier, service.SettingRechargeFeeRate: "0"}, nil
}

type mockVideoVendor struct {
	custom   *variantVendor
	settings videoFlowSettings
	service.HTTPUpstream
	muse          bool
	imageOnly     bool
	mono          bool
	postBody      string
	mediaRequests atomic.Int32
	posts, gets   atomic.Int32
	poll          string
	postError     error
	postCode      int
	onPost        func()
}

func (v *mockVideoVendor) Do(req *http.Request, proxy string, account int64, n int) (*http.Response, error) {
	if v.custom != nil {
		return v.custom.Do(req, proxy, account, n)
	}
	if req.URL.Host == "test.r2.cloudflarestorage.com" || req.URL.Host == testMonoHost {
		if req.Method != "GET" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Header.Get("X-Forwarded-For") != "" || proxy != "" || !service.HTTPUpstreamRedirectsDisabled(req.Context()) || !service.HTTPUpstreamPublicHostsOnly(req.Context()) {
			return nil, fmt.Errorf("unsafe media request")
		}
		v.mediaRequests.Add(1)
		body := string(routeTestMP4Bytes())
		return &http.Response{StatusCode: 200, ContentLength: int64(len(body)), Header: http.Header{"Content-Type": {"video/mp4"}, "Set-Cookie": {"private"}, "Location": {"private"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	if account != 702 || req.Header.Get("Authorization") != "Bearer mock-upstream" || req.URL.Host != "video.example.org" && !(v.mono && req.URL.Host == "ops.monoai.cc") || req.Header.Get("Idempotency-Key") != "" {
		return nil, fmt.Errorf("unexpected vendor identity")
	}
	var reply string
	switch {
	case req.Method == "POST" && req.URL.Path == "/v1/videos":
		wire, err := io.ReadAll(req.Body)
		if err != nil || strings.Contains(string(wire), "variant_id") {
			return nil, fmt.Errorf("unexpected supplier payload")
		}
		v.posts.Add(1)
		if v.onPost != nil {
			v.onPost()
		}
		if v.postError != nil {
			return nil, v.postError
		}
		if v.postCode != 0 {
			return &http.Response{StatusCode: v.postCode, Body: io.NopCloser(strings.NewReader(v.postBody))}, nil
		}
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
	if v.muse {
		group.Name = "Studio"
		group.IsExclusive = true
		group.VideoRateIndependent = true
		group.VideoRateMultiplier = 1
		for _, key := range keys.keys {
			key.User.AllowedGroups = []int64{gid}
		}
		accounts.account.Extra = map[string]any{service.VideoAdapterExtraKey: map[string]any{"enabled": true, "models": []any{map[string]any{"model": "muse-video-2.0", "unit": "request", "format": "prompt", "prices": map[string]any{"720p": 3, "1080p": 30}, "costs": map[string]any{"720p": 1.60, "1080p": 12}}}}}
		_, err = db.Exec(`UPDATE accounts SET extra='{"video_adapter":{"enabled":true}}' WHERE id=702`)
		require.NoError(t, err)
	}
	if v.mono {
		accounts.account.Credentials["base_url"] = "https://ops.monoai.cc/v1"
		group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"magi-2-pack", "muse-video-2.0"}}
		accounts.account.Extra = map[string]any{service.VideoAdapterExtraKey: map[string]any{"enabled": true, "models": []any{
			map[string]any{"model": "magi-2-pack", "unit": "request", "format": "prompt", "prices": map[string]any{"1080p": 5.9}, "costs": map[string]any{"1080p": 4.68}},
			map[string]any{"model": "muse-video-2.0", "unit": "request", "format": "prompt", "prices": map[string]any{"720p": 3}, "costs": map[string]any{"720p": 0.40}},
		}}}
	}
	if v.imageOnly {
		price := 0.20
		group.ImagePrice1K = &price
		group.ImageCountBilling = true
		group.ImageRateIndependent = true
		group.ImageRateMultiplier = 1
		group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"sr-5.5"}}
		group.Name = "Studio Image"
		accounts.account.Extra = nil
		accounts.account.Credentials["base_url"] = "https://ops.monoai.cc/v1"
		accounts.account.Credentials["model_mapping"] = map[string]any{"sr-5.5": "sr-5.5"}
	}
	if v.custom != nil {
		v.custom.configure(group, &accounts.account)
		if v.custom.protocol != "" {
			raw, e := json.Marshal(accounts.account.Extra)
			require.NoError(t, e)
			_, e = db.Exec("UPDATE accounts SET extra=$1::jsonb WHERE id=$2", string(raw), accounts.account.ID)
			require.NoError(t, e)
		}
	}
	rates := &videoRouteRateRepo{}
	auth := service.NewAPIKeyService(keys, &consoleVideoUsers{}, &videoRouteGroupRepo{groups: map[int64]*service.Group{gid: group}}, nil, rates, nil, cfg)
	v.settings.multiplier = "1"
	gateway := service.NewOpenAIGatewayService(accounts, nil, nil, nil, nil, rates, nil, cfg, nil, nil, nil, nil, nil, v, nil, nil, nil, nil, nil, nil, service.NewSettingService(&v.settings, cfg), nil)
	runtime := gateway.ConfigureVideoJobs(repository.NewVideoJobs(db), cipher, nil)
	t.Cleanup(gateway.CloseOpenAIWSPool)
	h := &handler.Handlers{Gateway: &handler.GatewayHandler{}, OpenAIGateway: handler.NewOpenAIGatewayHandler(gateway, nil, nil, auth, nil, nil, nil, nil, cfg), AsyncImage: handler.NewAsyncImageHandler(nil, nil)}
	router := gin.New()
	registerUserVideoRoutes(router.Group("/api/v1"), h.OpenAIGateway, func(c *gin.Context) {
		var uid int64
		switch c.GetHeader("Test-Owner") {
		case "self":
			uid = 700
		case "other":
			uid = 701
		}
		if uid != 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: uid})
		}
		c.Next()
	})
	RegisterGatewayRoutes(router, h, middleware.NewAPIKeyAuthMiddleware(auth, nil, cfg), nil, nil, nil, nil, nil, cfg)
	h.Admin = &handler.AdminHandlers{Account: &adminhandler.AccountHandler{}}
	authAdmin := middleware.AdminAuthMiddleware(func(c *gin.Context) {
		role := c.GetHeader("Test-Role")
		if role == "" {
			c.AbortWithStatus(401)
			return
		}
		c.Set(string(middleware.ContextKeyUserRole), role)
		if c.GetHeader("Test-Scope") != "" {
			c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{}))
		}
		c.Next()
	})
	RegisterAdminRoutes(router.Group("/api/v1"), h, authAdmin, middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() }), middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() }), nil, nil)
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

func checkVideoSubmit(t *testing.T, db *sql.DB, status string) {
	v := &mockVideoVendor{poll: fmt.Sprintf(`{"id":"mock-task","status":%q}`, status)}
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
	var releases, logs, dedup, facts int
	require.NoError(t, db.QueryRow(`SELECT
 (SELECT count(*) FROM operating_ledger_events WHERE source->>'kind'='video_release' AND source->>'request_id'=$1),
 (SELECT count(*) FROM usage_logs WHERE request_id=$1),
 (SELECT count(*) FROM usage_billing_dedup WHERE request_id=$1),
 (SELECT count(*) FROM operating_ledger_billing_facts WHERE request_id=$1)`, id).Scan(&releases, &logs, &dedup, &facts))
	require.Equal(t, 1, releases)
	require.Zero(t, logs)
	require.Zero(t, dedup)
	require.Zero(t, facts)
	t.Logf("vendor_status=%s releases=%d usage=%d dedup=%d facts=%d", status, releases, logs, dedup, facts)
	t.Logf("requests=%d provider_posts=%d recovered_polls=%d", len(recs), v.posts.Load(), v.gets.Load())
}

func checkVideoComplete(t *testing.T, db *sql.DB) {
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
func checkVideoSettlementRollback(t *testing.T, db *sql.DB) {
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

const testVideoInput = `{"model":"video-test","prompt":"ocean-privacy","duration":"5","resolution":"720p","ratio":"16:9"}`

func checkVideoLostReceiptAdmin(t *testing.T, db *sql.DB) {
	_, err := db.Exec("UPDATE users SET username='video-tester' WHERE id=700")
	require.NoError(t, err)
	v := &mockVideoVendor{postError: io.ErrUnexpectedEOF}
	router, worker, _ := newVideoFlow(t, db, v)
	token := uuid.NewString()
	for range 2 {
		w := videoHTTP(router, "sk-mock-first", "POST", "", token, testVideoInput)
		require.Equal(t, 202, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), `"status":"unknown"`)
	}
	videoBalances(t, db, 0, 6, 1)
	require.EqualValues(t, 1, v.posts.Load())
	_, err = db.Exec("UPDATE async_video_jobs SET poll_after=now()")
	require.NoError(t, err)
	did, err := worker.PollOne(t.Context())
	require.NoError(t, err)
	require.False(t, did)
	require.Zero(t, v.gets.Load())
	list := func(role, scope, query string, code int) service.VideoOrderPage {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/v1/admin/video-orders?"+query, nil)
		req.Header.Set("Test-Role", role)
		req.Header.Set("Test-Scope", scope)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, code, w.Code, w.Body.String())
		var result struct {
			Data service.VideoOrderPage `json:"data"`
		}
		if code == 200 {
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			for _, s := range []string{"mock-upstream", "ocean-privacy", token, "api_key", "ciphertext", "fingerprint", "request_hash", "example.invalid", "upstream_id"} {
				require.NotContains(t, w.Body.String(), s)
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		}
		return result.Data
	}
	list("", "", "", 401)
	list("user", "", "", 403)
	list("admin", "limited", "", 403)
	list("admin", "", "status=oops", 400)
	list("admin", "", "before=oops", 400)
	page := list("admin", "", "q="+token+"&status=unknown", 200)
	require.Len(t, page.Items, 1)
	j := page.Items[0]
	require.Equal(t, "Mock video", j.Account)
	require.Equal(t, "video-tester", j.Username)
	require.Equal(t, "6.00000000", j.Charge)
	require.Equal(t, asyncvideo.Unknown, j.Status)
	require.Len(t, list("admin", "", "q="+j.ID, 200).Items, 1)
	require.Len(t, list("admin", "", "q=video-tester", 200).Items, 1)
	require.Empty(t, list("admin", "", "status=failed", 200).Items)
	require.Empty(t, list("admin", "", "before="+j.ID, 200).Items)
	t.Log("lost receipt retained one hold, no automatic resubmission; restricted reads denied")
}

func checkVideoDefiniteRejection(t *testing.T, db *sql.DB) {
	v := &mockVideoVendor{postCode: 422}
	router, _, _ := newVideoFlow(t, db, v)
	req := httptest.NewRequest("POST", "/v1/videos", strings.NewReader(testVideoInput))
	req.Header.Set("Authorization", "Bearer sk-mock-first")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", uuid.NewString())
	req.Header.Set("X-Video-Expected-Cost", "5.99")
	denied := httptest.NewRecorder()
	router.ServeHTTP(denied, req)
	require.Equal(t, 412, denied.Code, denied.Body.String())
	require.Contains(t, denied.Body.String(), "video_price_changed")
	require.Zero(t, v.posts.Load())
	videoBalances(t, db, 6, 0, 0)
	token := uuid.NewString()
	for range 2 {
		w := videoHTTP(router, "sk-mock-first", "POST", "", token, testVideoInput)
		require.Equal(t, 202, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), `"status":"failed"`)
	}
	require.EqualValues(t, 1, v.posts.Load())
	videoBalances(t, db, 6, 0, 1)
	var releases, facts, logs int
	require.NoError(t, db.QueryRow(`SELECT count(*),(SELECT count(*) FROM operating_ledger_billing_facts),(SELECT count(*) FROM usage_logs) FROM operating_ledger_events WHERE source->>'kind'='video_release'`).Scan(&releases, &facts, &logs))
	require.Equal(t, 1, releases)
	require.Zero(t, facts)
	require.Zero(t, logs)
}

func checkVideoExpiredLease(t *testing.T, db *sql.DB) {
	v := &mockVideoVendor{poll: `{"id":"mock-task","status":"failed"}`}
	router, first, _ := newVideoFlow(t, db, v)
	_, second, _ := newVideoFlow(t, db, v)
	w := videoHTTP(router, "sk-mock-first", "POST", "", uuid.NewString(), testVideoInput)
	require.Equal(t, 202, w.Code, w.Body.String())
	due := func() { _, err := db.Exec("UPDATE async_video_jobs SET poll_after=now()"); require.NoError(t, err) }
	due()
	store := repository.NewVideoJobs(db)
	stale, err := store.ClaimVideo(t.Context())
	require.NoError(t, err)
	due()
	var wg sync.WaitGroup
	var results [2]bool
	var errs [2]error
	for i, worker := range []*service.VideoRuntime{first, second} {
		wg.Go(func() { results[i], errs[i] = worker.PollOne(t.Context()) })
	}
	wg.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.NotEqual(t, results[0], results[1])
	saved, err := store.UpdateVideo(t.Context(), stale, asyncvideo.Completed, stale.UpstreamID, "stale")
	require.NoError(t, err)
	require.Equal(t, asyncvideo.Failed, saved.Status)
	videoBalances(t, db, 6, 0, 1)
	require.EqualValues(t, 1, v.gets.Load())
	require.EqualValues(t, 1, v.posts.Load())
}

func checkMonoImageCatalog(t *testing.T, db *sql.DB) {
	v := &mockVideoVendor{imageOnly: true}
	router, _, _ := newVideoFlow(t, db, v)
	for _, auth := range []bool{false, true} {
		req := httptest.NewRequest("GET", "/v1/images/models", nil)
		if auth {
			req.Header.Set("Authorization", "Bearer "+museKey)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if !auth {
			require.Equal(t, 401, w.Code)
			continue
		}
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		for _, field := range []string{"mock-upstream", "0.16", "costs", "purchase", "monoai.cc"} {
			require.NotContains(t, w.Body.String(), field)
		}
		require.Contains(t, w.Body.String(), `"id":"sr-square-1k"`)
		require.Contains(t, w.Body.String(), `"total_cost":0.2`)
		require.Contains(t, w.Body.String(), `"group_id":701`)
		t.Logf("key-image=%s", w.Body.String())
	}
	require.Zero(t, v.posts.Load())
}
