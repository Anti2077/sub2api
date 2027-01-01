package asyncvideo

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMonoReceipt(t *testing.T) {
	input, err := Decode([]byte(promptJSON))
	require.NoError(t, err)
	for _, tc := range []struct {
		code   int
		body   string
		status State
		id     string
	}{
		{200, `{"id":"vid_sample","status":"succeeded","video_url":"https://example.com/result.mp4","expires_at":1798871018}`, Completed, "vid_sample"},
		{502, `{"id":"vid_sample","error":{"code":"generation_failed","retryable":false},"billing":{"status":"refunded","cost_rmb":0,"refunded_rmb":2.68}}`, Failed, "vid_sample"},
		{502, `{"id":"vid_sample","billing":{"cost_rmb":"pending"}}`, Running, "vid_sample"},
		{502, `{"id":"vid_sample","status":"failed"}`, Running, "vid_sample"},
		{502, `{"id":"vid_sample","status":"succeeded","video_url":"https://example.com/a.mp4"}`, Running, "vid_sample"},
		{502, `{"id":"vid_sample","task_id":"other"}`, Unknown, ""},
		{502, `{"id":"../bad"}`, Unknown, ""},
		{502, `{"id":"vendor-secret"}`, Unknown, ""},
		{502, `{}`, Unknown, ""},
	} {
		t.Run(tc.body[:min(len(tc.body), 17)], func(t *testing.T) {
			calls := 0
			r, e := Exchange(t.Context(), func(*http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			}, "https://ops.monoai.cc/v1", "vendor-secret", "", &input)
			require.Equal(t, 1, calls)
			require.Equal(t, tc.id, r.ID)
			require.Equal(t, tc.status, r.Status)
			require.Equal(t, tc.status == Unknown, e != nil)
			if r.Status != Completed {
				require.Empty(t, r.URL)
			}
		})
	}
}

func TestMonoPollRequiresID(t *testing.T) {
	for _, body := range []string{`{"status":"failed"}`, `{"status":"succeeded","id":"vid_other","video_url":"https://example.com/file.mp4"}`} {
		r, e := Exchange(t.Context(), func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		}, "https://ops.monoai.cc", "demo-key", "vid_sample", nil)
		require.ErrorIs(t, e, ErrUncertain)
		require.Equal(t, Unknown, r.Status)
	}
}

func TestMonoPollRefund(t *testing.T) {
	for _, id := range []string{"vid_sample", "other", ""} {
		r, e := Exchange(t.Context(), func(req *http.Request) (*http.Response, error) {
			require.Equal(t, http.MethodGet, req.Method)
			body := `{"id":"` + id + `","error":{"code":"generation_failed","retryable":false},"billing":{"status":"refunded","cost_rmb":0,"refunded_rmb":2.68}}`
			return &http.Response{StatusCode: 502, Body: io.NopCloser(strings.NewReader(body))}, nil
		}, "https://ops.monoai.cc", "demo-key", "vid_sample", nil)
		if id != "vid_sample" {
			require.ErrorIs(t, e, ErrUncertain)
			require.Equal(t, Unknown, r.Status)
			continue
		}
		require.NoError(t, e)
		require.Equal(t, Failed, r.Status)
		require.Equal(t, 2.68, r.RefundedCNY)
	}
}

func TestMonoResolvedModel(t *testing.T) {
	for _, tc := range []struct{ alias, want string }{
		{"VT-kling-4.5-preview", "VT-kling-4.5-preview"},
		{"https://invalid.test", ""},
		{"prefix-demo-key", ""},
		{"", ""},
	} {
		r, e := Exchange(t.Context(), func(*http.Request) (*http.Response, error) {
			body := `{"id":"vid_sample","model":"kling-4.5-vt","resolved_model":"` + tc.alias + `","status":"failed","billing":{"cost_rmb":0,"refunded_rmb":2.68,"status":"refunded"},"error":{"code":"generation_failed","retryable":false}}`
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		}, "https://ops.monoai.cc", "demo-key", "vid_sample", nil)
		require.NoError(t, e)
		require.Equal(t, tc.want, r.ResolvedModel)
		require.Equal(t, Failed, r.Status)
		require.Equal(t, 2.68, r.RefundedCNY)
	}
}
