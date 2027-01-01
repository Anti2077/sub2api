//go:build integration

package routes

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type consoleVideoUsers struct{ service.UserRepository }

func (*consoleVideoUsers) GetByID(_ context.Context, id int64) (*service.User, error) {
	u := &service.User{ID: id, Status: service.StatusActive}
	if id == 700 {
		u.AllowedGroups = []int64{701}
	}
	return u, nil
}

const museBody = `{"model":"muse-video-2.0","prompt":"private-video-prompt","duration":"5","resolution":"720p","ratio":"16:9"}`
const museKey = "sk-mock-first"

func musePost(r *gin.Engine, token, body, price string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/v1/videos", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+museKey)
	req.Header.Set("Idempotency-Key", token)
	req.Header.Set("X-Video-Expected-Cost", price)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
func museRead(t *testing.T, r *gin.Engine, who, path string, code int) string {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/v1/video/"+path, nil)
	req.Header.Set("Test-Owner", who)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, code, w.Code, w.Body.String())
	require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
	require.Empty(t, w.Header().Get("Location"))
	require.Empty(t, w.Header().Get("Set-Cookie"))
	for _, s := range []string{"mock-upstream", "private-video-prompt", "mock-task", "upstream", "test.r2", "signature", "purchase", "account_id", "api_key\"", "ciphertext", "idempotency", "fingerprint", "request_hash", "sk-mock"} {
		require.NotContains(t, w.Body.String(), s)
	}
	return w.Body.String()
}

func checkVideoMuse(t *testing.T, db *sql.DB) {
	v := &mockVideoVendor{muse: true, poll: `{"id":"mock-task","status":"completed","url":"https://test.r2.cloudflarestorage.com/vendor/content.mp4?signature=private"}`}
	r, worker, keys := newVideoFlow(t, db, v)
	for _, path := range []string{"models", "tasks"} {
		museRead(t, r, "", path, 401)
	}
	require.JSONEq(t, `{"data":[{"model":"muse-video-2.0","format":"prompt","unit":"request","prices":{"720p":3},"media_type":"video","brand":"Muse","icon_key":"muse","available":true,"resolutions":["720p"],"durations":[5],"ratios":["16:9"],"supports_image":false,"disabled_reason":"","variants":[{"id":"muse-720-5-landscape","mode":"text_to_video","resolution":"720p","ratio":"16:9","seconds":5,"assets":[],"unit":"request","price":3,"total_cost":3,"total_cny":3,"cost":3,"price_cny":3,"available":true,"disabled_reason":""}],"group_id":701}]}`, videoHTTP(r, museKey, "GET", "/models", "", "").Body.String())
	var result struct {
		Data json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(museRead(t, r, "self", "models", 200)), &result))
	require.JSONEq(t, `[{"model":"muse-video-2.0","format":"prompt","unit":"request","prices":{"720p":3},"media_type":"video","brand":"Muse","icon_key":"muse","available":true,"resolutions":["720p"],"durations":[5],"ratios":["16:9"],"supports_image":false,"disabled_reason":"","variants":[{"id":"muse-720-5-landscape","mode":"text_to_video","resolution":"720p","ratio":"16:9","seconds":5,"assets":[],"unit":"request","price":3,"total_cost":3,"total_cny":3,"cost":3,"price_cny":3,"available":true,"disabled_reason":""}],"price_cny":3,"group_id":701,"group_name":"Studio"}]`, string(result.Data))
	require.NoError(t, json.Unmarshal([]byte(museRead(t, r, "other", "models", 200)), &result))
	require.JSONEq(t, "[]", string(result.Data))
	for _, q := range []string{"api_key_id=0", "page=-1", "page_size=101", "status=oops", "task_id=oops", "api_key_id=-1"} {
		museRead(t, r, "self", "tasks?"+q, 400)
	}
	for _, body := range []string{strings.Replace(museBody, "720p", "1080p", 1), strings.Replace(museBody, "16:9", "1:1", 1), strings.Replace(museBody, "5", "6", 1), strings.Replace(museBody, "}", `,"ref_images":["https://img.example.org/x.png"]}`, 1)} {
		require.Equal(t, 400, musePost(r, uuid.NewString(), body, "3").Code)
	}
	require.Equal(t, 412, musePost(r, uuid.NewString(), museBody, "3.01").Code)
	v.settings.multiplier = "2"
	require.JSONEq(t, `{"data":[]}`, videoHTTP(r, museKey, "GET", "/models", "", "").Body.String())
	require.Equal(t, 412, musePost(r, uuid.NewString(), museBody, "3").Code)
	v.settings.multiplier = "1"
	require.Zero(t, v.posts.Load())
	videoBalances(t, db, 6, 0, 0)
	token := uuid.NewString()
	var j service.VideoReceipt
	w := musePost(r, token, museBody, "3")
	require.Equal(t, 202, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &j))
	require.Equal(t, 3.0, j.Cost)
	require.True(t, service.ValidVideoTaskID(j.ID))
	require.Equal(t, 409, musePost(r, token, strings.Replace(museBody, "private-video-prompt", "changed", 1), "3").Code, "changed body must conflict")
	videoBalances(t, db, 3, 3, 1)
	list := func(who, query string) service.VideoTaskPage {
		var p struct {
			Data service.VideoTaskPage `json:"data"`
		}
		raw := museRead(t, r, who, "tasks?"+query, 200)
		require.NotContains(t, raw, token)
		require.NoError(t, json.Unmarshal([]byte(raw), &p))
		return p.Data
	}
	p := list("self", "page=1&page_size=1&model=muse-video-2.0&status=queued&api_key_id=703&task_id="+j.ID)
	require.Len(t, p.Items, 1)
	require.EqualValues(t, 1, p.Total)
	require.Equal(t, "16:9", p.Items[0].Ratio)
	require.Equal(t, 3.0, p.Items[0].Cost)
	require.Empty(t, p.Items[0].URL)
	require.Empty(t, list("self", "page=2&page_size=1").Items)
	for _, q := range []string{"model=other", "status=failed", "api_key_id=704", "task_id=vid_" + uuid.NewString()} {
		require.Zero(t, list("self", q).Total)
	}
	path := "tasks/" + j.ID + "/content"
	museRead(t, r, "self", path, 404)
	_, err := db.Exec("UPDATE async_video_jobs SET poll_after=now()")
	require.NoError(t, err)
	ok, err := worker.PollOne(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	videoBalances(t, db, 3, 0, 1)
	page := list("self", "status=completed")
	require.Len(t, page.Items, 1)
	require.Equal(t, "/api/v1/video/"+path, page.Items[0].URL)
	require.Zero(t, list("other", "user_id=700&api_key_id=703&task_id="+j.ID).Total)
	museRead(t, r, "", path, 401)
	museRead(t, r, "other", path, 404)
	require.Equal(t, 404, videoHTTP(r, "sk-mock-other", "GET", "/"+j.ID+"/content", "", "").Code)
	require.Zero(t, v.mediaRequests.Load())
	require.Equal(t, routeTestMP4Bytes(), []byte(museRead(t, r, "self", path, 200)))
	v.settings.multiplier = "2" // idempotent result survives a conversion change
	w = musePost(r, token, museBody, "3")
	require.Equal(t, 202, w.Code)
	require.Contains(t, w.Body.String(), "/v1/videos/"+j.ID+"/content")
	require.NotContains(t, w.Body.String(), "signature")
	keys.setBalance(museKey, 0)
	require.Equal(t, routeTestMP4Bytes(), videoHTTP(r, museKey, "GET", "/"+j.ID+"/content", "", "").Body.Bytes())
	require.EqualValues(t, 2, v.mediaRequests.Load())
	require.EqualValues(t, 1, v.posts.Load())
	var usageID int64
	var charges, logs, facts int
	var quota float64
	require.NoError(t, db.QueryRow(`SELECT (SELECT id FROM usage_logs WHERE request_id=$1 AND video_count=1 AND actual_cost=3 AND account_stats_cost=1.6),
 (SELECT count(*) FROM usage_billing_dedup WHERE request_id=$1),
 (SELECT count(*) FROM usage_logs),
 (SELECT count(*) FROM operating_ledger_billing_facts WHERE balance_charge=3),
 (SELECT quota_used FROM api_keys WHERE id=703)`, j.ID).Scan(&usageID, &charges, &logs, &facts, &quota))
	require.Equal(t, []int{1, 1, 1}, []int{charges, logs, facts})
	require.Equal(t, 3.0, quota)
	record, err := repository.NewUsageLogRepository(nil, db).GetByID(t.Context(), usageID)
	require.NoError(t, err)
	record.APIKey = keys.keys[museKey]
	mapped := dto.UsageLogFromService(record)
	require.Equal(t, j.ID, mapped.VideoTaskID)
	raw, err := json.Marshal(mapped)
	require.NoError(t, err)
	for _, s := range []string{"sk-mock", "account_id", "account_stats_cost", "upstream_id"} {
		require.NotContains(t, string(raw), s)
	}
	t.Logf("Muse hold=3 charge=3 purchase=1.60 quota=%.2f posts=1 dedup=1 usage=1 ledger=1 owner/key isolation and media proxy passed", quota)
}

func checkVideoMuseRejected(t *testing.T, db *sql.DB) { checkMuseUnsettled(t, db, false) }
func checkVideoMuseLost(t *testing.T, db *sql.DB)     { checkMuseUnsettled(t, db, true) }
func checkMuseUnsettled(t *testing.T, db *sql.DB, lost bool) {
	v := &mockVideoVendor{muse: true, postCode: 422}
	status := "failed"
	if lost {
		v.postError = io.ErrUnexpectedEOF
		status = "unknown"
	}
	r, worker, _ := newVideoFlow(t, db, v)
	token := uuid.NewString()
	for range 2 {
		w := musePost(r, token, museBody, "3")
		require.Equal(t, 202, w.Code)
		require.Contains(t, w.Body.String(), status)
	}
	page := museRead(t, r, "self", "tasks?status="+status, 200)
	require.Contains(t, page, `"total":1`)
	require.NotContains(t, page, `"url"`)
	if lost {
		videoBalances(t, db, 3, 3, 1)
	} else {
		videoBalances(t, db, 6, 0, 1)
	}
	ok, err := worker.PollOne(t.Context())
	require.NoError(t, err)
	require.False(t, ok)
	require.EqualValues(t, 1, v.posts.Load())
	var n int
	require.NoError(t, db.QueryRow(`SELECT (SELECT count(*) FROM usage_logs)+(SELECT count(*) FROM operating_ledger_billing_facts)+(SELECT count(*) FROM usage_billing_dedup)`).Scan(&n))
	require.Zero(t, n)
	t.Logf("Muse %s posts=1 usage=0 ledger=0 dedup=0", status)
}
