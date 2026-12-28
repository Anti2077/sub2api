//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/stretchr/testify/require"
)

type videoGroupStub struct {
	GroupRepository
	group Group
}

func (r *videoGroupStub) GetByID(context.Context, int64) (*Group, error) { return &r.group, nil }

func testVideoAccount() *Account {
	return &Account{ID: 82, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 2,
		Credentials: map[string]any{"base_url": "https://upstream.example.org/v1", "api_key": "test-upstream-key"},
		Extra: map[string]any{VideoAdapterExtraKey: map[string]any{"enabled": true, "models": []any{map[string]any{
			"model": "kling", "unit": "request", "format": "prompt", "prices": map[string]any{"default": 3.0}, "costs": map[string]any{"default": 2.0},
		}}}}}
}

func TestAsyncVideoAccountIsolation(t *testing.T) {
	a := testVideoAccount()
	groups := &videoGroupStub{group: Group{Platform: PlatformOpenAI, SubscriptionType: SubscriptionTypeStandard}}
	s := &adminServiceImpl{groupRepo: groups}
	require.NoError(t, s.validateVideoAccount(t.Context(), a, []int64{12}))
	require.Error(t, s.validateVideoAccount(t.Context(), a, []int64{12, 13}))
	groups.group.Platform = PlatformGrok
	require.Error(t, s.validateVideoAccount(t.Context(), a, []int64{12}))
	require.True(t, a.schedulableByHealth())
	require.False(t, a.IsSchedulable())
	require.False(t, a.IsSchedulableForModelWithContext(t.Context(), "kling"))
	require.False(t, isPinnedCodexModelsAccountUsable(a))
	a.Extra[VideoAdapterExtraKey] = map[string]any{"enabled": true}
	require.Error(t, s.validateVideoAccount(t.Context(), a, []int64{12}))
	require.False(t, a.IsSchedulable())
	a.Extra[VideoAdapterExtraKey] = map[string]any{"enabled": false}
	require.NoError(t, s.validateVideoAccount(t.Context(), a, nil))
	require.True(t, a.IsSchedulable())
}

type videoHTTPStub struct {
	HTTPUpstream
	t *testing.T
}

func (s *videoHTTPStub) Do(r *http.Request, proxy string, id int64, n int) (*http.Response, error) {
	require.True(s.t, HTTPUpstreamRedirectsDisabled(r.Context()))
	require.True(s.t, HTTPUpstreamPublicHostsOnly(r.Context()))
	require.Empty(s.t, proxy)
	require.Equal(s.t, int64(82), id)
	require.Equal(s.t, 2, n)
	require.Equal(s.t, "Bearer test-upstream-key", r.Header.Get("Authorization"))
	require.Empty(s.t, r.Header.Get("Cookie"))
	require.Equal(s.t, "https://upstream.example.org/v1/videos/task_1", r.URL.String())
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"task_1","status":"processing"}`))}, nil
}
func TestAsyncVideoTransport(t *testing.T) {
	a := testVideoAccount()
	s := &OpenAIGatewayService{httpUpstream: &videoHTTPStub{t: t}}
	result, err := s.exchangeVideo(t.Context(), a, "task_1", nil)
	require.NoError(t, err)
	require.Equal(t, asyncvideo.Running, result.Status)
	a.ProxyID = &a.ID
	_, err = s.exchangeVideo(t.Context(), a, "task_1", nil)
	require.ErrorIs(t, err, asyncvideo.ErrConfig)
}
