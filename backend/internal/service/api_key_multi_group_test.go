//go:build unit

package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type aggregateGroupRepo struct {
	GroupRepository
	groups map[int64]*Group
}

func (r aggregateGroupRepo) GetByID(_ context.Context, id int64) (*Group, error) {
	g := r.groups[id]
	if g == nil {
		return nil, infraerrors.NotFound("NOT_FOUND", "missing")
	}
	return g, nil
}

type aggregateRatesRepo struct {
	UserGroupRateRepository
	rates map[int64]float64
	rpm   map[int64]*int
}

func (r aggregateRatesRepo) GetByUserID(context.Context, int64) (map[int64]float64, error) {
	return r.rates, nil
}
func (r aggregateRatesRepo) GetRPMOverrideByUserAndGroup(_ context.Context, _, id int64) (*int, error) {
	return r.rpm[id], nil
}
func (r aggregateRatesRepo) GetByUserAndGroup(_ context.Context, _, id int64) (*float64, error) {
	rate, ok := r.rates[id]
	if !ok {
		return nil, nil
	}
	return &rate, nil
}

func aggregateFixture() (*APIKeyService, *APIKey, map[int64]*Group) {
	groups := map[int64]*Group{
		1: {ID: 1, Name: "GPT", Platform: PlatformOpenAI, RateMultiplier: 0.6, Status: StatusActive},
		2: {ID: 2, Name: "Claude", Platform: PlatformAnthropic, RateMultiplier: 1.5, Status: StatusActive},
	}
	svc := &APIKeyService{groupRepo: aggregateGroupRepo{groups: groups}}
	svc.ConfigureMultiGroupRouting(func(_ context.Context, g *Group) []string {
		if g.Platform == PlatformOpenAI {
			return []string{"gpt-test", "shared"}
		}
		return []string{"claude-test", "shared"}
	}, nil)
	id := int64(1)
	key := &APIKey{ID: 10, UserID: 20, GroupID: &id, Group: groups[1], GroupIDs: []int64{1, 2}, User: &User{ID: 20, Status: StatusActive}}
	return svc, key, groups
}

func TestAggregateKeyCatalogRetainsAuthorizedSourcesOnly(t *testing.T) {
	service, key, groups := aggregateFixture()
	groups[2].ModelAllowlist = GroupModelAllowlist{Enabled: true, Models: []string{"shared"}}
	listed, err := service.ResolveAPIKeyGroup(context.Background(), key, "", "")
	require.NoError(t, err)
	require.Equal(t, map[int64][]string{1: {"gpt-test", "shared"}, 2: {"shared"}}, listed.ListingModelsByGroup)
	require.Nil(t, key.ListingModelsByGroup)
	routed, err := service.ResolveAPIKeyGroup(context.Background(), key, "shared", "")
	require.NoError(t, err)
	require.Nil(t, routed.ListingModelsByGroup)
}

func TestAggregateKeyRoutesByModelAndDoesNotMutateCachedKey(t *testing.T) {
	svc, key, groups := aggregateFixture()
	out, err := svc.ResolveAPIKeyGroup(context.Background(), key, "claude-test", "")
	require.NoError(t, err)
	require.Equal(t, int64(2), *out.GroupID)
	require.Equal(t, groups[2].ID, out.Group.ID)
	require.Equal(t, int64(1), *key.GroupID)
	require.Same(t, groups[1], key.Group)
	require.Equal(t, []string{"claude-test", "gpt-test", "shared"}, out.AvailableModels)
	require.Len(t, out.PricingGroups, 1)
	out, err = svc.ResolveAPIKeyGroup(context.Background(), key, "shared", "")
	require.NoError(t, err)
	require.Equal(t, int64(2), *out.GroupID)
	require.Len(t, out.PricingGroups, 2)
	svc.userGroupRateRepo = aggregateRatesRepo{rates: map[int64]float64{1: 2.0}}
	out, err = svc.ResolveAPIKeyGroup(context.Background(), key, "shared", "")
	require.NoError(t, err)
	require.Equal(t, int64(1), *out.GroupID)
}

func TestAggregateKeyRevocationDeletionAndUnknownModelsFailClosed(t *testing.T) {
	svc, key, groups := aggregateFixture()
	groups[1].Status = "inactive"
	out, err := svc.ResolveAPIKeyGroup(context.Background(), key, "claude-test", "")
	require.NoError(t, err)
	require.Equal(t, int64(2), *out.GroupID)
	_, err = svc.ResolveAPIKeyGroup(context.Background(), key, "gpt-test", "")
	require.ErrorIs(t, err, ErrAPIKeyGroupModel)
	delete(groups, 1)
	out, err = svc.ResolveAPIKeyGroup(context.Background(), key, "shared", "")
	require.NoError(t, err)
	require.Equal(t, int64(2), *out.GroupID)
	groups[2].IsExclusive = true
	_, err = svc.ResolveAPIKeyGroup(context.Background(), key, "shared", "")
	require.ErrorIs(t, err, ErrAPIKeyGroupModel)
}

func TestAggregateKeyContinuationPinsOriginalGroupAndRejectsUnknown(t *testing.T) {
	svc, key, _ := aggregateFixture()
	svc.multiGroupContinuation = func(_ context.Context, _ *APIKey, id int64, previous string) bool {
		return id == 1 && previous == "resp-owned"
	}
	out, err := svc.ResolveAPIKeyGroup(context.Background(), key, "shared", "resp-owned")
	require.NoError(t, err)
	require.Equal(t, int64(1), *out.GroupID)
	_, err = svc.ResolveAPIKeyGroup(context.Background(), key, "shared", "resp-unknown")
	require.ErrorIs(t, err, ErrAPIKeyGroupContinuation)
	_, err = svc.ResolveAPIKeyGroup(context.Background(), key, "claude-test", "resp-owned")
	require.ErrorIs(t, err, ErrAPIKeyGroupContinuation)
}

func TestAggregateKeySelectionValidatesEveryGroup(t *testing.T) {
	svc, key, groups := aggregateFixture()
	for _, ids := range [][]int64{nil, {}, {1, 1}, {0, 2}, {1, 2, 3, 4, 5, 6, 7, 8, 9}} {
		_, err := svc.validateSelectedGroups(context.Background(), key.User, nil, ids)
		require.Error(t, err)
	}
	_, err := svc.validateSelectedGroups(context.Background(), key.User, i64p(3), []int64{1, 2})
	require.Error(t, err)
	groups[2].IsExclusive = true
	_, err = svc.validateSelectedGroups(context.Background(), key.User, nil, []int64{1, 2})
	require.ErrorIs(t, err, ErrGroupNotAllowed)
}

func TestAggregateKeyAuthCacheRoundtripDoesNotShareMutableIDs(t *testing.T) {
	svc, key, _ := aggregateFixture()
	snapshot := svc.snapshotFromAPIKey(context.Background(), key)
	payload, err := json.Marshal(snapshot)
	require.NoError(t, err)
	var cached APIKeyAuthSnapshot
	require.NoError(t, json.Unmarshal(payload, &cached))
	out := svc.snapshotToAPIKey("sk-placeholder", &cached)
	require.Equal(t, key.GroupIDs, out.GroupIDs)
	out.GroupIDs[0] = 99
	require.Equal(t, int64(1), cached.GroupIDs[0])
	require.Nil(t, out.AvailableGroups)
}

// A higher multiplier does not necessarily mean a more expensive bill. These
// crossed prices prove that actual input/output usage chooses the full bill.
func TestAggregateKeyActualUsageSelectsHigherFullBillOnBothGateways(t *testing.T) {
	inputA, outputA, inputB, outputB := 0.00001, 0.000001, 0.000001, 0.00002
	a := &Group{ID: 1, RateMultiplier: 2, Platform: PlatformOpenAI, ModelPricing: []ChannelModelPricing{{Models: []string{"shared"}, BillingMode: BillingModeToken, InputPrice: &inputA, OutputPrice: &outputA}}}
	b := &Group{ID: 2, RateMultiplier: 1, Platform: PlatformOpenAI, ModelPricing: []ChannelModelPricing{{Models: []string{"shared"}, BillingMode: BillingModeToken, InputPrice: &inputB, OutputPrice: &outputB}}}
	cfg := &config.Config{}
	cfg.Default.RateMultiplier = 1
	billing := NewBillingService(cfg, nil)
	resolver := NewModelPricingResolver(nil, billing)
	generic := &GatewayService{cfg: cfg, billingService: billing, resolver: resolver}
	openAI := &OpenAIGatewayService{cfg: cfg, billingService: billing, resolver: resolver}
	key := &APIKey{ID: 10, UserID: 20, User: &User{ID: 20}, Group: a, GroupID: i64p(1), GroupIDs: []int64{1, 2}, PricingGroups: []*Group{a, b}}
	for _, tt := range []struct {
		in, out int
		group   int64
		want    float64
	}{{1000, 0, 1, 0.02}, {0, 1000, 2, 0.02}, {1000, 1000, 1, 0.022}} {
		at := time.Now()
		result := &ForwardResult{Model: "shared", Usage: ClaudeUsage{InputTokens: tt.in, OutputTokens: tt.out}}
		got := generic.calculateRecordUsageCost(context.Background(), result, key, "shared", 2, 2, at)
		require.InDelta(t, tt.want, got.ActualCost, 1e-10)
		require.Equal(t, tt.group, got.AggregatePricingGroupID)
		ores := &OpenAIForwardResult{Model: "shared"}
		ogot, err := openAI.calculateOpenAIRecordUsageCost(context.Background(), ores, key, []string{"shared"}, 2, 2, 2, 2, UsageTokens{InputTokens: tt.in, OutputTokens: tt.out}, "", nil, false, at)
		require.NoError(t, err)
		require.InDelta(t, tt.want, ogot.ActualCost, 1e-10)
		require.Equal(t, tt.group, ogot.AggregatePricingGroupID)
	}
}

func TestAggregateKeyHigherBillIsDebitedExactlyOnce(t *testing.T) {
	usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, &openAIRecordUsageSubRepoStub{}, nil)
	svc.resolver = NewModelPricingResolver(nil, svc.billingService)
	cheap, expensive := 0.000001, 0.00002
	a := &Group{ID: 1, RateMultiplier: 2, Platform: PlatformOpenAI, ModelPricing: []ChannelModelPricing{{Models: []string{"shared"}, BillingMode: BillingModeToken, InputPrice: &cheap, OutputPrice: &cheap}}}
	b := &Group{ID: 2, RateMultiplier: 1, Platform: PlatformOpenAI, ModelPricing: []ChannelModelPricing{{Models: []string{"shared"}, BillingMode: BillingModeToken, InputPrice: &cheap, OutputPrice: &expensive}}}
	key := &APIKey{ID: 10, UserID: 20, Quota: 1, User: &User{ID: 20}, Group: a, GroupID: i64p(1), GroupIDs: []int64{1, 2}, PricingGroups: []*Group{a, b}}
	quota := &openAIRecordUsageAPIKeyQuotaStub{}
	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &OpenAIForwardResult{Model: "shared", RequestID: "aggregate-actual-cost", Usage: OpenAIUsage{OutputTokens: 1000}},
		APIKey: key, User: key.User, Account: &Account{ID: 3, Platform: PlatformOpenAI}, APIKeyService: quota,
	})
	require.NoError(t, err)
	require.Equal(t, 1, userRepo.deductCalls)
	require.InDelta(t, 0.02, userRepo.lastAmount, 1e-10)
	require.Equal(t, 1, quota.quotaCalls)
	require.InDelta(t, 0.02, quota.lastAmount, 1e-10)
	require.Equal(t, 1, usageRepo.calls)
	require.Equal(t, int64(1), *usageRepo.lastLog.GroupID)
	require.InDelta(t, 0.02, usageRepo.lastLog.ActualCost, 1e-10)
}

func TestAggregateGeminiResponsesBindingRequiresOriginalGroupAndKey(t *testing.T) {
	svc := &GeminiMessagesCompatService{}
	key := &APIKey{ID: 10, UserID: 20, GroupID: i64p(2)}
	c := &gin.Context{}
	c.Set("api_key", key)
	svc.saveGeminiResponsesState(context.Background(), c, "resp-gemini-group", []json.RawMessage{json.RawMessage(`{"role":"user","content":"hello"}`)}, nil)
	require.True(t, svc.HasAggregateResponsesBinding(context.Background(), key, 2, "resp-gemini-group"))
	require.False(t, svc.HasAggregateResponsesBinding(context.Background(), key, 1, "resp-gemini-group"))
	other := *key
	other.ID = 11
	require.False(t, svc.HasAggregateResponsesBinding(context.Background(), &other, 2, "resp-gemini-group"))
	other.UserID = 21
	require.False(t, svc.HasAggregateResponsesBinding(context.Background(), &other, 2, "resp-gemini-group"))
}

func TestAggregateKeyDoesNotInheritUnselectedFallback(t *testing.T) {
	svc, key, groups := aggregateFixture()
	groups[2].FallbackGroupID = i64p(99)
	groups[2].FallbackGroupIDOnInvalidRequest = i64p(100)
	out, err := svc.ResolveAPIKeyGroup(context.Background(), key, "claude-test", "")
	require.NoError(t, err)
	require.Nil(t, out.Group.FallbackGroupID)
	require.Nil(t, out.Group.FallbackGroupIDOnInvalidRequest)
	require.Equal(t, int64(99), *groups[2].FallbackGroupID)
}

type aggregateUserRepo struct {
	UserRepository
	user *User
}

func (r aggregateUserRepo) GetByID(context.Context, int64) (*User, error) { return r.user, nil }

func TestAggregateKeyUpdatePreservesMembershipExceptExplicitGroupEdit(t *testing.T) {
	_, key, groups := aggregateFixture()
	svc, repo := newUpdateFieldsAPIKeyService(key)
	svc.groupRepo = aggregateGroupRepo{groups: groups}
	svc.userRepo = aggregateUserRepo{user: key.User}
	name := "Renamed"
	out, err := svc.Update(context.Background(), key.ID, key.UserID, UpdateAPIKeyRequest{Name: &name})
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2}, out.GroupIDs)
	require.False(t, repo.updateFields[0].GroupIDs)
	out, err = svc.Update(context.Background(), key.ID, key.UserID, UpdateAPIKeyRequest{GroupID: i64p(2)})
	require.NoError(t, err)
	require.Empty(t, out.GroupIDs)
	require.Equal(t, int64(2), *out.GroupID)
	require.True(t, repo.updateFields[1].GroupIDs)
}

func TestAggregateKeyRoutingHonorsWildcardCatalogAndWhitelist(t *testing.T) {
	svc, key, groups := aggregateFixture()
	svc.multiGroupModels = func(context.Context, *Group) []string { return []string{"gpt-*"} }
	out, err := svc.ResolveAPIKeyGroup(context.Background(), key, "gpt-new", "")
	require.NoError(t, err)
	require.Equal(t, int64(2), *out.GroupID)
	groups[2].ModelAllowlist = GroupModelAllowlist{Enabled: true, Models: []string{"claude-*"}}
	out, err = svc.ResolveAPIKeyGroup(context.Background(), key, "gpt-new", "")
	require.NoError(t, err)
	require.Equal(t, int64(1), *out.GroupID)
}

func TestAggregatePricingContextDoesNotLeakResolvedProvider(t *testing.T) {
	ctx := WithResolvedTargetPlatform(context.Background(), PlatformOpenAI)
	ctx = WithCompositeCandidatePlatforms(ctx, []string{PlatformOpenAI, PlatformDeepseek})
	scoped := aggregatePricingContext(ctx, &Group{Platform: PlatformAnthropic})
	_, ok := ResolvedTargetPlatformFromContext(scoped)
	require.False(t, ok)
	require.Empty(t, CompositeCandidatePlatformsFromContext(scoped))
	platform, ok := ResolvedTargetPlatformFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, PlatformOpenAI, platform)
}
