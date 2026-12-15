//go:build unit

package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestReleaseRateChecks(t *testing.T) {
	const astra = "gpt-6.3-astra"
	ctx := context.Background()
	price := 1.
	img := .2
	g := profitControlTestGroup(9, 0, 0)
	g.Platform = PlatformOpenAI
	g.RateMultiplier = .30
	g.ModelRateMultipliers = map[string]float64{astra: .12}
	g.ModelPricing = []ChannelModelPricing{{Models: []string{astra, "other"}, BillingMode: BillingModePerRequest, PerRequestPrice: &price}}
	g.ImageRateIndependent = true
	g.ImageRateMultiplier = 1
	g.ImagePrice1K = &img
	g.ImagePrice2K = &img
	g.ImagePrice4K = &img
	k := &APIKey{ID: 11, Group: g, GroupID: &g.ID, UserID: 20, User: &User{ID: 20}}
	s := newInflightEstimateGateway(t, nil)
	t.Run("plaza", func(t *testing.T) {
		svc := newPlazaService([]Channel{plazaPricedChannel(1, "standard", []int64{9}, PlatformOpenAI, astra, "other")}, []Group{*g}, nil)
		gs, e := svc.ListGroups(ctx)
		require.NoError(t, e)
		require.Len(t, gs, 1)
		require.Len(t, gs[0].Models, 2)
		require.Equal(t, .30, gs[0].RateMultiplier)
		require.NotNil(t, gs[0].Models[0].ModelRateMultiplier)
		require.Equal(t, .12, *gs[0].Models[0].ModelRateMultiplier)
		require.Nil(t, gs[0].Models[1].ModelRateMultiplier)
	})
	t.Run("single-reserve", func(t *testing.T) {
		for _, m := range []string{astra, "other", astra} {
			a, ok := s.EstimateInflightReservation(ctx, k, InflightEstimateRequest{Model: m, BodyBytes: 400})
			require.True(t, ok)
			require.Equal(t, g.rateForModel(m), a)
		}
	})
	t.Run("image", func(t *testing.T) {
		a, ok := s.EstimateInflightReservation(ctx, k, InflightEstimateRequest{Model: "gpt-image-1", Kind: InflightEstimateImage, Units: 2})
		require.True(t, ok)
		require.InDelta(t, .4, a, 1e-12)
	})
	for _, override := range []float64{0, .45, .65} {
		var custom *float64
		if override != 0 {
			custom = &override
		}
		o := &OpenAIGatewayService{userGroupRateResolver: newUserGroupRateResolver(profitControlUserRateRepo{rate: custom}, nil, time.Minute, nil, "release")}
		for _, m := range []string{astra, "other", astra} {
			c := context.WithValue(WithRateModel(profitControlTestCtx(g), m), ctxkey.UserID, int64(20))
			gate := o.resolveOpenAIProfitControlGate(c, &g.ID)
			require.NotNil(t, gate)
			want := g.rateForModel(m)
			if custom != nil {
				want = *custom
			}
			require.InDelta(t, want, gate.threshold, 1e-12)
			t.Logf("gate %s user override %g => %g", m, override, gate.threshold)
		}
	}
	t.Run("aggregate-reserve-and-debit", func(t *testing.T) {
		b := *g
		b.ID = 22
		b.RateMultiplier = .60
		b.ModelRateMultipliers = map[string]float64{astra: .50}
		k.GroupIDs = []int64{9, 22}
		k.PricingGroups = []*Group{g, &b}
		a, ok := s.EstimateInflightReservation(ctx, k, InflightEstimateRequest{Model: astra, BodyBytes: 400})
		require.True(t, ok)
		logs := &openAIRecordUsageLogRepoStub{inserted: true}
		u := &openAIRecordUsageUserRepoStub{}
		o := newOpenAIRecordUsageServiceForTest(logs, u, &openAIRecordUsageSubRepoStub{}, nil)
		o.resolver = NewModelPricingResolver(nil, o.billingService)
		err := o.RecordUsage(ctx, &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{RequestID: "test-aggregate", Model: astra, Usage: OpenAIUsage{InputTokens: 100}}, APIKey: k, User: k.User, Account: &Account{ID: 1, Platform: PlatformOpenAI}})
		require.NoError(t, err)
		require.Equal(t, 1, u.deductCalls)
		t.Logf("reserve=%g debit=%g logged rate=%g", a, u.lastAmount, logs.lastLog.RateMultiplier)
		require.InDelta(t, .5, u.lastAmount, 1e-10)
		require.InDelta(t, u.lastAmount, a, 1e-10)
	})
}

func TestReleaseRateImageBill(t *testing.T) {
	for _, size := range []string{ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K} {
		t.Run(size, func(t *testing.T) {
			price := .2
			g := &Group{ID: 9, Platform: PlatformOpenAI, RateMultiplier: .3, ModelRateMultipliers: map[string]float64{"gpt-6.3-astra": .12}, ImageRateIndependent: true, ImageRateMultiplier: 1, ImagePrice1K: &price, ImagePrice2K: &price, ImagePrice4K: &price}
			logs := &openAIRecordUsageLogRepoStub{inserted: true}
			u := &openAIRecordUsageUserRepoStub{}
			o := newOpenAIRecordUsageServiceForTest(logs, u, &openAIRecordUsageSubRepoStub{}, nil)
			err := o.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{RequestID: "image-" + size, Model: "gpt-image-1", ImageCount: 1, ImageSize: size, Duration: time.Second}, ChannelUsageFields: ChannelUsageFields{OriginalModel: "gpt-6.3-astra"}, APIKey: &APIKey{ID: 12, GroupID: &g.ID, Group: g}, User: &User{ID: 20}, Account: &Account{ID: 1, Platform: PlatformOpenAI}})
			require.NoError(t, err)
			require.NotNil(t, logs.lastLog)
			require.InDelta(t, .20, logs.lastLog.ActualCost, 1e-12)
			require.InDelta(t, .20, u.lastAmount, 1e-12)
		})
	}
}
