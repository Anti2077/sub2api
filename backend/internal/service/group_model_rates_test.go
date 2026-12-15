//go:build unit

package service

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestModelRateValidationAndInheritance(t *testing.T) {
	for _, bad := range []map[string]float64{{"": 1}, {"*": 1}, {"a": 1, " A ": 2}, {"x": 0}, {"x": -1}, {"x": math.Inf(1)}, {"x": math.NaN()}, {"x": 1.12345}, {"x": 1000000}} {
		_, err := normalizeModelRates(bad)
		require.Error(t, err)
	}
	repo := &groupRepoStubForAdmin{}
	svc := &adminServiceImpl{groupRepo: repo}
	g, err := svc.CreateGroup(context.Background(), &CreateGroupInput{Name: "standard", Platform: PlatformOpenAI, RateMultiplier: .3, ModelRateMultipliers: map[string]float64{" GPT-6.3-Astra ": .12}})
	require.NoError(t, err)
	require.Equal(t, .12, g.rateForModel("gpt-6.3-astra"))
	require.Equal(t, .3, g.rateForModel("gpt-6.3-astra-other"))
	copyGroup := cloneGroupForDuplicate(g, "id")
	copyGroup.ModelRateMultipliers["gpt-6.3-astra"] = .9
	repo.getByID = g
	g, err = svc.UpdateGroup(context.Background(), g.ID, &UpdateGroupInput{})
	require.NoError(t, err)
	require.Equal(t, .12, g.rateForModel("GPT-6.3-ASTRA"))
	g, err = svc.UpdateGroup(context.Background(), g.ID, &UpdateGroupInput{ModelRateMultipliers: map[string]float64{}})
	require.NoError(t, err)
	require.Equal(t, .3, g.rateForModel("gpt-6.3-astra"))
}

func TestModelRateRecordUsageAndCacheIsolation(t *testing.T) {
	for _, override := range []float64{0, .45, .65} {
		logs := &openAIRecordUsageLogRepoStub{inserted: true}
		users := &openAIRecordUsageUserRepoStub{}
		repo := &openAIUserGroupRateRepoStub{}
		if override != 0 {
			v := override
			repo.rate = &v
		}
		svc := newOpenAIRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{}, repo)
		group := &Group{ID: 9, RateMultiplier: .3, ModelRateMultipliers: map[string]float64{"gpt-6.3-astra": .12}}
		for _, tc := range []struct {
			name string
			want float64
		}{{"gpt-6.3-astra", .12}, {"other", .3}, {"GPT-6.3-ASTRA", .12}} {
			usage := OpenAIUsage{InputTokens: 1000, OutputTokens: 123, CacheReadInputTokens: 300}
			err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: &OpenAIForwardResult{RequestID: "test_" + tc.name, Usage: usage, Model: "gpt-5.1", Duration: time.Second}, ChannelUsageFields: ChannelUsageFields{OriginalModel: tc.name}, APIKey: &APIKey{ID: 1001, GroupID: &group.ID, Group: group}, User: &User{ID: 2001}, Account: &Account{ID: 3001}})
			require.NoError(t, err)
			require.NotNil(t, logs.lastLog)
			want := tc.want
			if override != 0 {
				want = override
			}
			require.Equal(t, want, logs.lastLog.RateMultiplier)
			base := expectedOpenAICost(t, svc, "gpt-5.1", usage, 1)
			require.Positive(t, base.TotalCost)
			require.InDelta(t, base.TotalCost, logs.lastLog.TotalCost, 1e-12)
			require.InDelta(t, base.TotalCost*want, users.lastAmount, 1e-12)
		}
		require.Equal(t, 1, repo.calls)
	}
}

func TestModelRateIndependentMedia(t *testing.T) {
	group := &Group{ID: 9, RateMultiplier: .3, ModelRateMultipliers: map[string]float64{"astra": .12}, ImageRateIndependent: true, ImageRateMultiplier: 1, VideoRateIndependent: true, VideoRateMultiplier: 2}
	key := &APIKey{GroupID: &group.ID, Group: group}
	svc := &GatewayService{}
	text, image, _ := svc.recordUsageMultipliers(WithRateModel(context.Background(), "astra"), key, nil, "mapped", time.Now())
	require.Equal(t, .12, text)
	require.Equal(t, .20, .20*image)
	require.Equal(t, 2., resolveVideoRateMultiplier(key, text))
}

func TestModelRateAstraAndLongContext(t *testing.T) {
	for _, tc := range []struct {
		name  string
		total float64
		long  bool
	}{
		{"gpt-6.3-astra", 1000*8e-6 + 123*40e-6 + 300*.4e-6 + 50*10e-6, false},
		{"gpt-5.4-2026-03-05", 300000*2.5e-6*2 + 2000*15e-6*1.5, true},
	} {
		logs := &openAIRecordUsageLogRepoStub{inserted: true}
		users := &openAIRecordUsageUserRepoStub{}
		svc := newOpenAIRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{}, nil)
		usage := OpenAIUsage{InputTokens: 1350, OutputTokens: 123, CacheReadInputTokens: 300, CacheCreationInputTokens: 50}
		if tc.long {
			swapInOpenAILadderCatalog(t, svc)
			usage = OpenAIUsage{InputTokens: 300000, OutputTokens: 2000}
		}
		key := openAIRecordUsageAPIKeyWithGroup(svc, 1015, true)
		key.GroupID = &key.Group.ID
		key.Group.RateMultiplier = .3
		key.Group.ModelRateMultipliers = map[string]float64{tc.name: .12}
		err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &OpenAIForwardResult{RequestID: "test_rate", Model: tc.name, Usage: usage, Duration: time.Second},
			APIKey: key, User: &User{ID: 2015}, Account: &Account{ID: 3015, Platform: PlatformOpenAI, Extra: map[string]any{"openai_long_context_billing_enabled": true}},
		})
		require.NoError(t, err)
		require.NotNil(t, logs.lastLog)
		require.Equal(t, tc.long, logs.lastLog.LongContextBillingApplied)
		require.InDelta(t, tc.total, logs.lastLog.TotalCost, 1e-10, tc.name)
		require.InDelta(t, tc.total*.12, users.lastAmount, 1e-10)
	}
}

func TestModelRateCacheSnapshotAndPerRequest(t *testing.T) {
	key := profitAuthTestAPIKey()
	key.Group.ModelRateMultipliers = map[string]float64{"shared": .12}
	key.Group.RateMultiplier = .3
	svc := &APIKeyService{}
	snapshot := svc.snapshotFromAPIKey(context.Background(), key)
	b, err := json.Marshal(snapshot)
	require.NoError(t, err)
	var decoded APIKeyAuthSnapshot
	require.NoError(t, json.Unmarshal(b, &decoded))
	key = svc.snapshotToAPIKey("test", &decoded)
	require.Equal(t, .12, key.Group.rateForModel("shared"))
	require.Equal(t, .3, key.Group.rateForModel("other"))
	price := .5
	key.Group.ModelPricing = []ChannelModelPricing{{Models: []string{"shared"}, BillingMode: BillingModePerRequest, PerRequestPrice: &price}}
	o := newOpenAIRecordUsageServiceForTest(&openAIRecordUsageLogRepoStub{inserted: true}, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	s := &GatewayService{cfg: o.cfg, billingService: o.billingService, resolver: NewModelPricingResolver(nil, o.billingService)}
	cost := s.QuoteUsageCost(context.Background(), &RecordUsageInput{APIKey: key, User: key.User, Account: &Account{ID: 1}, Result: &ForwardResult{Model: "shared", Usage: ClaudeUsage{InputTokens: 1}}})
	require.InDelta(t, .06, cost, 1e-10)
}
