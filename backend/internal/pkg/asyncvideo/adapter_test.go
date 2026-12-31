package asyncvideo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const configJSON = `{"enabled":true,"models":[{"model":"kling","format":"prompt","unit":"second","prices":{"480p":0.133333,"1080p":0.266667},"costs":{"480p":0.1,"1080p":0.2}},{"model":"seedance","format":"content","unit":"request","prices":{"default":3},"costs":{"default":2.13333}}]}`
const promptJSON = `{"model":"kling","duration":"5","ratio":"16:9","resolution":"480p","prompt":"clouds","ref_images":["https://assets.example.org/test.jpg"]}`
const contentJSON = `{"model":"seedance","seconds":5,"ratio":"9:16","resolution":"720p","content":[{"type":"text","text":"clouds"},{"type":"image_url","image_url":{"url":"https://assets.example.org/a.jpg"}}]}`

func TestQuoteAndCatalog(t *testing.T) {
	cfg, err := Parse(json.RawMessage(configJSON))
	require.NoError(t, err)
	for i, tc := range []struct {
		body string
		want Quote
	}{
		{promptJSON, Quote{0.666665, 0.3333325, 0.5}},
		{contentJSON, Quote{3, 1.5, 2.13333}},
	} {
		req, err := Decode([]byte(tc.body))
		require.NoError(t, err)
		tariff := cfg.Models[i]
		q, err := tariff.Quote(req, 0.5)
		require.NoError(t, err)
		require.Equal(t, tc.want, q)
		public, err := tariff.Public(0.5)
		require.NoError(t, err)
		b, err := json.Marshal(public)
		require.NoError(t, err)
		require.NotContains(t, string(b), "costs")
		require.NotEqual(t, public.Prices, tariff.Prices)
		_, err = cfg.Models[1-i].Quote(req, 1)
		require.ErrorIs(t, err, ErrRequest)
		req.Model += "-mw"
		_, err = tariff.Quote(req, 1)
		require.ErrorIs(t, err, ErrRequest)
	}
	req, err := Decode([]byte(promptJSON))
	require.NoError(t, err)
	req.Resolution = "720p"
	_, err = cfg.Models[0].Quote(req, 1)
	require.ErrorIs(t, err, ErrRequest)
	_, err = cfg.Models[0].Public(0.000000001)
	require.ErrorIs(t, err, ErrConfig)
}

func TestRejectInvalidConfig(t *testing.T) {
	for _, replace := range [][2]string{
		{"seedance", "kling"}, {"kling", "*"}, {"second", "minute"}, {"prompt", "chat"}, {"0.133333", "0.123456789"}, {"0.133333", "-1"}, {"0.133333", "0"}, {"480p", "default"}, {"480p", "720p"}, {"480p", "4K"}, {"costs", "ignored"},
	} {
		_, err := Parse(json.RawMessage(strings.Replace(configJSON, replace[0], replace[1], 1)))
		require.ErrorIs(t, err, ErrConfig, replace)
	}
	for _, configuration := range []any{nil, map[string]any{"enabled": false}} {
		cfg, err := Parse(configuration)
		require.NoError(t, err)
		require.False(t, cfg.Enabled)
	}
}

func TestStrictVideoInput(t *testing.T) {
	for _, body := range []string{
		promptJSON + "{}", strings.Replace(promptJSON, "clouds", " ", 1),
		strings.Replace(promptJSON, `"5"`, `"61"`, 1), strings.Replace(promptJSON, `"5"`, `"05"`, 1),
		strings.Replace(promptJSON, "16:9", "x", 1), strings.Replace(promptJSON, "480p", "2k", 1),
		strings.Replace(promptJSON, "https:", "http:", 1), strings.Replace(promptJSON, "assets.example.org", "127.0.0.1", 1),
		strings.Replace(contentJSON, "image_url", "video_url", 1),
		strings.Replace(contentJSON, "5,", `5,"duration":"5",`, 1),
		strings.Replace(contentJSON, "5,", `5,"n":10,`, 1),
	} {
		_, err := Decode([]byte(body))
		require.ErrorIs(t, err, ErrRequest, body)
	}
}
func TestEndpoint(t *testing.T) {
	for _, path := range []string{"", "/", "/v1", "/v1/"} {
		u, err := Endpoint("https://api.example.org" + path)
		require.NoError(t, err)
		require.Equal(t, "https://api.example.org/v1/videos", u)
	}
	for _, url := range []string{"http://example.org", "https://localhost", "https://foo@api.example.org", "https://api.example.org?", "https://api.example.org/v1/v1", "https://api.example.org/#x", "https://192.168.0.1"} {
		_, err := Endpoint(url)
		require.ErrorIs(t, err, ErrConfig, url)
	}
}
func TestExchange(t *testing.T) {
	input, err := Decode([]byte(contentJSON))
	require.NoError(t, err)
	calls := 0
	send := func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "Bearer test-token", req.Header.Get("Authorization"))
		reply := `{"task_id":"up-1","status":"pending"}`
		if calls == 1 {
			require.Equal(t, "POST", req.Method)
			require.Equal(t, "/v1/videos", req.URL.Path)
			b, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.JSONEq(t, contentJSON, string(b))
		} else {
			require.Equal(t, "GET", req.Method)
			require.Equal(t, "/v1/videos/up-1", req.URL.Path)
			reply = `{"id":"up-1","status":"completed","video_url":"https://cdn.example.org/movie?sig=foo"}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	}
	const base = "https://api.example.org/v1"
	r, err := Exchange(t.Context(), send, base, "test-token", "", &input)
	require.NoError(t, err)
	require.Equal(t, Result{ID: "up-1", Status: Queued}, r)
	r, err = Exchange(t.Context(), send, base, "test-token", r.ID, nil)
	require.NoError(t, err)
	require.Equal(t, Completed, r.Status)
	require.Equal(t, "https://cdn.example.org/movie?sig=foo", r.URL)
	_, err = Exchange(t.Context(), send, base, "test-token", "../wrong", nil)
	require.ErrorIs(t, err, ErrRequest)
	require.Equal(t, 2, calls)
}
func TestSingleAttempt(t *testing.T) {
	input, err := Decode([]byte(promptJSON))
	require.NoError(t, err)
	for _, tc := range []struct {
		code  int
		state State
		poll  bool
	}{
		{0, Unknown, false}, {302, Unknown, false}, {422, Failed, false}, {404, Unknown, true}, {429, Unknown, false}, {500, Unknown, false}, {408, Unknown, false}, {200, Unknown, false},
	} {
		calls := 0
		send := func(*http.Request) (*http.Response, error) {
			calls++
			if tc.code == 0 {
				return nil, context.DeadlineExceeded
			}
			return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader("sensitive error"))}, nil
		}
		id, req := "", &input
		if tc.poll {
			id, req = "up-1", nil
		}
		r, err := Exchange(t.Context(), send, "https://example.org", "test-token", id, req)
		require.Equal(t, tc.state, r.Status)
		require.Equal(t, tc.state == Unknown, errors.Is(err, ErrUncertain))
		require.Equal(t, 1, calls)
	}
}
func TestResultSafety(t *testing.T) {
	for _, tc := range []struct {
		body  string
		state State
	}{
		{`{"status":"done","video":{"url":"https://example.org/x"}}`, Running},
		{`{"status":"completed"}`, Running},
		{`{"status":"completed","url":"https://localhost/x"}`, Running},
		{`{"status":"completed","url":"https://example.org/x"}`, Completed},
		{`{"id":"wrong","status":"completed","url":"https://example.org/x"}`, Unknown},
		{`{"id":"up-1","task_id":"wrong","status":"failed"}`, Unknown},
		{`{"status":"failed","url":"https://example.org/x"}`, Failed},
	} {
		r, err := parseResult([]byte(tc.body), "up-1")
		require.Equal(t, tc.state, r.Status)
		require.Equal(t, tc.state == Unknown, err != nil)
		if r.Status != Completed {
			require.Empty(t, r.URL)
		}
	}
}

func TestTerminalFailureAliases(t *testing.T) {
	for status, want := range map[string]State{
		"failed": Failed, "cancelled": Failed, "canceled": Failed,
		"failure": Failed, "expired": Failed, "rejected": Failed,
		"": Running, "unrecognized": Running, "not_failed": Running, "failure_pending": Running,
	} {
		for _, raw := range []string{status, " \t" + strings.ToUpper(status) + "\r\n"} {
			t.Run(raw, func(t *testing.T) {
				body, err := json.Marshal(map[string]string{"status": raw, "id": "up-1"})
				require.NoError(t, err)
				result, err := parseResult(body, "up-1")
				require.NoError(t, err)
				require.Equal(t, Result{ID: "up-1", Status: want}, result)
			})
		}
	}
}
