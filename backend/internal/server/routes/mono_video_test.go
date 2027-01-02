//go:build integration

package routes

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const testMonoHost = "bd-canvas-migration-sg-20260814-1348939546.cos.ap-singapore.myqcloud.com"
const magiVariantBody = `{"model":"magi-2-pack","variant_id":"magi-1080-7-landscape","prompt":"clouds","duration":"7","resolution":"1080p","ratio":"16:9"}`
const magiBody = `{"model":"magi-2-pack","prompt":"clouds","duration":"7","resolution":"1080p","ratio":"16:9"}`

func monoPoll(t *testing.T, db *sql.DB, worker *service.VideoRuntime) {
	_, err := db.Exec("UPDATE async_video_jobs SET poll_after=now()")
	require.NoError(t, err)
	worked, err := worker.PollOne(t.Context())
	require.NoError(t, err)
	require.True(t, worked)
}
func checkMonoContent(t *testing.T, db *sql.DB) {
	expires := time.Now().Add(time.Hour).Unix()
	v := &mockVideoVendor{mono: true, muse: true, poll: fmt.Sprintf(`{"id":"mock-task","status":"succeeded","resolved_model":"vendor-pack","video_url":"https://%s/a.mp4?signature=sensitive","expires_at":%d}`, testMonoHost, expires)}
	r, w, _ := newVideoFlow(t, db, v)
	m := museRead(t, r, "self", "models", 200)
	t.Logf("jwt-video=%s", m)
	keyList := videoHTTP(r, museKey, "GET", "/models", "", "")
	require.Equal(t, 200, keyList.Code)
	t.Logf("key-video=%s", keyList.Body.String())
	require.NotContains(t, keyList.Body.String(), "4.68")
	require.Contains(t, m, `"durations":[7]`)
	require.Contains(t, m, `"brand":"MAGI"`)
	require.NotContains(t, m, "4.68")
	require.Equal(t, 412, musePost(r, uuid.NewString(), magiBody, "3").Code)
	token := uuid.NewString()
	var j service.VideoReceipt
	require.Equal(t, 400, musePost(r, token, strings.Replace(magiVariantBody, "magi-1080-7-landscape", "muse-720-5-landscape", 1), "5.9").Code)
	require.Equal(t, 412, musePost(r, token, magiVariantBody, "4").Code)
	require.Zero(t, v.posts.Load())
	resp := musePost(r, token, magiVariantBody, "5.9")
	require.Equal(t, 202, resp.Code, resp.Body.String())
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &j))
	monoPoll(t, db, w)
	read := musePost(r, token, magiVariantBody, "5.9")
	require.NotContains(t, read.Body.String(), testMonoHost)
	require.NotContains(t, read.Body.String(), "vendor-pack")
	require.NotContains(t, museRead(t, r, "self", "tasks", 200), "vendor-pack")
	var records int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM async_video_jobs WHERE model='magi-2-pack' AND seconds=7 AND vendor_resolved_model='vendor-pack' AND charge=5.9 AND purchase=4.68").Scan(&records))
	require.Equal(t, 1, records)
	require.NoError(t, json.Unmarshal(read.Body.Bytes(), &j))
	require.Equal(t, expires, j.ExpiresAt)
	require.Equal(t, "/v1/videos/"+j.ID+"/content", j.URL)
	path := "tasks/" + j.ID + "/content"
	require.Equal(t, routeTestMP4Bytes(), []byte(museRead(t, r, "self", path, 200)))
	museRead(t, r, "other", path, 404)
	require.Equal(t, 404, videoHTTP(r, "sk-mock-other", "GET", "/"+j.ID+"/content", "", "").Code)
	require.Contains(t, museRead(t, r, "self", "tasks", 200), path)
	_, err := db.Exec("UPDATE async_video_jobs SET media_expires_at=1")
	require.NoError(t, err)
	museRead(t, r, "self", path, 410)
	require.Equal(t, 410, videoHTTP(r, museKey, "GET", "/"+j.ID+"/content", "", "").Code)
	require.NotContains(t, museRead(t, r, "self", "tasks", 200), path)
	require.NotContains(t, videoHTTP(r, museKey, "GET", "/"+j.ID, "", "").Body.String(), "/content")
	require.EqualValues(t, 1, v.posts.Load())
	require.EqualValues(t, 1, v.mediaRequests.Load())
	videoBalances(t, db, 0.1, 0, 1)
}
func checkMonoRefund(t *testing.T, db *sql.DB) {
	v := &mockVideoVendor{mono: true, muse: true, postCode: 502, postBody: `{"id":"mock-task","resolved_model":"vendor-refund","error":{"code":"generation_failed","retryable":false},"billing":{"status":"refunded","cost_rmb":0,"refunded_rmb":0.4}}`}
	r, w, _ := newVideoFlow(t, db, v)
	token := uuid.NewString()
	for range 2 {
		resp := musePost(r, token, museBody, "3")
		require.Contains(t, resp.Body.String(), `"status":"failed"`)
		require.NotContains(t, resp.Body.String(), "mock-task")
	}
	var n int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM async_video_jobs WHERE upstream_id='mock-task' AND model='muse-video-2.0' AND vendor_resolved_model='vendor-refund' AND vendor_refund_cny=0.40 AND status='failed' AND NOT EXISTS(SELECT 1 FROM usage_logs)").Scan(&n))
	require.Equal(t, 1, n)
	videoBalances(t, db, 6, 0, 1)
	worked, err := w.PollOne(t.Context())
	require.NoError(t, err)
	require.False(t, worked)
	require.EqualValues(t, 1, v.posts.Load())
}
func checkMonoPending(t *testing.T, db *sql.DB) {
	v := &mockVideoVendor{mono: true, muse: true, postCode: 502, postBody: `{"id":"mock-task"}`, poll: `{"id":"mock-task","status":"failed"}`}
	r, w, _ := newVideoFlow(t, db, v)
	resp := musePost(r, uuid.NewString(), museBody, "3")
	require.Contains(t, resp.Body.String(), string(asyncvideo.Running))
	videoBalances(t, db, 3, 3, 1)
	monoPoll(t, db, w)
	videoBalances(t, db, 6, 0, 1)
	require.EqualValues(t, 1, v.posts.Load())
	require.EqualValues(t, 1, v.gets.Load())
}
func checkMonoBlocked(t *testing.T, db *sql.DB) {
	v := &mockVideoVendor{mono: true, muse: true, poll: `{"id":"mock-task","status":"succeeded","video_url":"https://test.r2.cloudflarestorage.com/a.mp4","expires_at":4102444800}`}
	r, w, _ := newVideoFlow(t, db, v)
	require.Equal(t, 202, musePost(r, uuid.NewString(), museBody, "3").Code)
	monoPoll(t, db, w)
	require.Contains(t, museRead(t, r, "self", "tasks", 200), `"status":"unknown"`)
	videoBalances(t, db, 3, 3, 1)
	require.Zero(t, v.mediaRequests.Load())
}
