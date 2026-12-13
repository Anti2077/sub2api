package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAggregateKeyRepositoryPersistsAuthProjectionAndSecondaryMembership(t *testing.T) {
	repo, client := newAPIKeyRepoSQLite(t)
	ctx := context.Background()
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "aggregate-key-repository@example.com")
	primary, err := client.Group.Create().SetName("aggregate-primary").SetPlatform(service.PlatformOpenAI).SetStatus(service.StatusActive).SetSubscriptionType(service.SubscriptionTypeStandard).SetRateMultiplier(1).Save(ctx)
	require.NoError(t, err)
	secondary, err := client.Group.Create().SetName("aggregate-secondary").SetPlatform(service.PlatformAnthropic).SetStatus(service.StatusActive).SetSubscriptionType(service.SubscriptionTypeStandard).SetRateMultiplier(2).Save(ctx)
	require.NoError(t, err)
	key := &service.APIKey{UserID: user.ID, Key: "sk-aggregate-repository-test", Name: "Aggregate", Status: service.StatusActive, GroupID: &primary.ID, GroupIDs: []int64{primary.ID, secondary.ID}}
	require.NoError(t, repo.Create(ctx, key))
	got, err := repo.GetByKeyForAuth(ctx, key.Key)
	require.NoError(t, err)
	require.Equal(t, key.GroupIDs, got.GroupIDs)
	got, err = repo.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, key.GroupIDs, got.GroupIDs)
	keys, err := repo.ListKeysByGroupID(ctx, secondary.ID)
	require.NoError(t, err)
	require.Contains(t, keys, key.Key)
	listed, _, err := repo.ListByUserID(ctx, user.ID, pagination.PaginationParams{Page: 1, PageSize: 10}, service.APIKeyListFilters{GroupID: &secondary.ID})
	require.NoError(t, err)
	require.Len(t, listed, 1)
	got.GroupIDs = nil
	require.NoError(t, repo.Update(ctx, got, service.APIKeyUpdateFields{GroupIDs: true}))
	got, err = repo.GetByKeyForAuth(ctx, key.Key)
	require.NoError(t, err)
	require.Empty(t, got.GroupIDs)
	keys, err = repo.ListKeysByGroupID(ctx, secondary.ID)
	require.NoError(t, err)
	require.NotContains(t, keys, key.Key)
}
