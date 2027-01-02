//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/stretchr/testify/require"
)

const museVideoModel = "muse-video-2.0"

type museCatalogAccounts struct {
	AccountRepository
	account Account
}

func (a *museCatalogAccounts) ListByGroup(context.Context, int64) ([]Account, error) {
	return []Account{a.account}, nil
}

type museTestSettings struct {
	SettingRepository
	values map[string]string
	err    error
}

func (r *museTestSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return r.values, r.err
}
func TestAsyncVideoMusePolicy(t *testing.T) {
	a := testVideoAccount()
	a.GroupIDs = []int64{22}
	tariff := map[string]any{"model": museVideoModel, "unit": "request", "format": "prompt", "prices": map[string]float64{"720p": 3}, "costs": map[string]float64{"720p": 1.6}}
	a.Extra = map[string]any{VideoAdapterExtraKey: map[string]any{"enabled": true, "models": []any{tariff}}}
	g := &Group{ID: 22, Platform: PlatformOpenAI, SubscriptionType: SubscriptionTypeStandard, Status: StatusActive, RateMultiplier: 2, VideoRateIndependent: true, VideoRateMultiplier: 1, AllowImageGeneration: true}
	k := &APIKey{ID: 7, GroupID: &g.ID, Group: g, UserID: 4, User: &User{ID: 4, Status: StatusActive}}
	settings := &museTestSettings{values: map[string]string{}}
	s := &OpenAIGatewayService{settingService: NewSettingService(settings, nil), accountRepo: &museCatalogAccounts{account: *a}}
	list := func() []asyncvideo.Model {
		m, e := s.AsyncVideoModels(t.Context(), k)
		require.NoError(t, e)
		return m
	}
	require.Len(t, list(), 1)
	require.Equal(t, 3.0, list()[0].Prices["720p"])
	for _, v := range []string{"0", "-1", "NaN", "Inf", "bad", "1.0000001", "2"} {
		settings.values[SettingBalanceRechargeMult] = v
		require.Empty(t, list(), v)
	}
	tariff["prices"] = map[string]float64{"720p": 6}
	require.Equal(t, 6.0, list()[0].Prices["720p"])
	settings.values[SettingRechargeFeeRate] = "1"
	require.Empty(t, list())
	settings.values = map[string]string{SettingBalanceRechargeMult: "1", SettingRechargeFeeRate: "0"}
	settings.err = context.Canceled
	_, readErr := s.AsyncVideoModels(t.Context(), k)
	require.ErrorIs(t, readErr, ErrVideoUnavailable)
	settings.err = nil
	tariff["prices"] = map[string]float64{"720p": 3}
	g.VideoRateIndependent = false
	require.Empty(t, list())
	g.VideoRateIndependent = true
	tariff["unit"] = "second"
	require.Empty(t, list())
	tariff["unit"] = "request"
	tariff["costs"] = map[string]float64{"720p": 3.01}
	require.Empty(t, list())
	tariff["costs"] = map[string]float64{"720p": 1.6}
	require.Len(t, list(), 1)
	k.GroupIDs = []int64{22, 23}
	_, err := s.AsyncVideoModels(t.Context(), k)
	require.Error(t, err)
}
func TestAsyncVideoMuseMedia(t *testing.T) {
	s := &OpenAIGatewayService{}
	require.True(t, s.allowedVideoMedia("https://test.r2.cloudflarestorage.com/a.mp4?signature=x", false))
	for _, raw := range []string{"http://test.r2.cloudflarestorage.com/a.mp4", "https://test.r2.cloudflarestorage.com.bad.example/a.mp4", "https://test.r2.cloudflarestorage.com/a.html", "https://user@test.r2.cloudflarestorage.com/a.mp4", "https://127.0.0.1/a.mp4"} {
		require.False(t, s.allowedVideoMedia(raw, false))
	}
}
