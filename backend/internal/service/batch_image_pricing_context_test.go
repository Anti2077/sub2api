//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type batchPricingKeyLookupFunc func(context.Context, int64) (*APIKey, error)

func (f batchPricingKeyLookupFunc) GetByID(ctx context.Context, id int64) (*APIKey, error) {
	return f(ctx, id)
}

type batchPricingGroupLookupFunc func(context.Context, int64) (*Group, error)

func (f batchPricingGroupLookupFunc) GetByIDLite(ctx context.Context, id int64) (*Group, error) {
	return f(ctx, id)
}

func TestBatchImagePricingContext_LegacyLoadFailures(t *testing.T) {
	ctx := context.Background()
	keyID, groupID := int64(321), int64(20)
	lookupErr := errors.New("pricing context unavailable")
	price := 0.09
	group := &Group{ID: groupID, Platform: PlatformGemini, ImagePrice1K: &price}
	for _, scenario := range []string{"key error", "key not found", "key repository missing", "group error", "group not found", "group repository missing", "success", "explicitly ungrouped"} {
		t.Run(scenario, func(t *testing.T) {
			resolver := newRealBatchImagePricingResolverForTest(t, loadBundledPricingServiceForBatchImageTest(t), nil, nil, nil)
			resolver.APIKeyRepo = batchPricingKeyLookupFunc(func(context.Context, int64) (*APIKey, error) {
				switch scenario {
				case "key error":
					return nil, lookupErr
				case "key not found":
					return nil, nil
				case "explicitly ungrouped":
					return &APIKey{ID: keyID}, nil
				default:
					return &APIKey{ID: keyID, GroupID: &groupID}, nil
				}
			})
			resolver.GroupRepo = batchPricingGroupLookupFunc(func(context.Context, int64) (*Group, error) {
				if scenario == "group error" {
					return nil, lookupErr
				}
				if scenario == "group not found" {
					return nil, nil
				}
				return group, nil
			})
			if scenario == "key repository missing" {
				resolver.APIKeyRepo = nil
			}
			if scenario == "group repository missing" {
				resolver.GroupRepo = nil
			}
			job := &BatchImageJob{APIKeyID: &keyID, Model: "gemini-2.5-flash-image", PricingSnapshotVersion: 0}
			settlement := &BatchImageSettlementService{Pricing: resolver}
			unit, err := settlement.settlementUnitPrice(ctx, job)
			switch scenario {
			case "success":
				require.NoError(t, err)
				require.InDelta(t, 0.09, unit, 1e-12)
			case "explicitly ungrouped":
				require.NoError(t, err)
				require.InDelta(t, 0.039, unit, 1e-12)
			default:
				require.ErrorIs(t, err, ErrBatchImageSettlementPricingMissing)
				require.Zero(t, unit)
				if scenario == "key error" || scenario == "group error" {
					require.ErrorIs(t, err, lookupErr)
				}
			}
			// Existing immutable snapshots settle without repository availability.
			job.PricingSnapshotVersion, job.BillableUnitPrice = 1, 0.075
			unit, err = settlement.settlementUnitPrice(ctx, job)
			require.NoError(t, err)
			require.InDelta(t, 0.075, unit, 1e-12)
		})
	}
}

func TestBatchImagePricingContext_ChannelFailureStopsPricing(t *testing.T) {
	ctx := context.Background()
	groupID := int64(20)
	price := 0.2
	group := &Group{ID: groupID, Platform: PlatformGemini, AllowBatchImageGeneration: true, ImagePrice1K: &price}
	for _, mode := range []string{"unavailable", "healthy no channel", "healthy restricted", "healthy allowed"} {
		t.Run(mode, func(t *testing.T) {
			repo := &mockChannelRepository{
				listAllFn: func(context.Context) ([]Channel, error) {
					if mode == "unavailable" {
						return nil, errors.New("channel repository unavailable")
					}
					if mode == "healthy no channel" {
						return nil, nil
					}
					models := []string{"gemini-other-image"}
					if mode == "healthy allowed" {
						models = []string{"gemini-2.5-flash-image"}
					}
					return []Channel{{ID: 1, Status: StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true, ModelPricing: []ChannelModelPricing{{Platform: PlatformGemini, Models: models, BillingMode: BillingModeImage, PerRequestPrice: &price}}}}, nil
				},
				getGroupPlatformsFn: func(context.Context, []int64) (map[int64]string, error) {
					return map[int64]string{groupID: PlatformGemini}, nil
				},
			}
			resolver := newRealBatchImagePricingResolverForTest(t, loadBundledPricingServiceForBatchImageTest(t), nil, nil, nil)
			resolver.Resolver.channelService = NewChannelService(repo, nil, nil, nil, nil)
			// Repeat with the error-backoff cache already populated as well.
			for attempt := 0; attempt < 2; attempt++ {
				unit, err := resolver.BatchImageUnitPrice(ctx, &BatchImageJob{Model: "gemini-2.5-flash-image", GroupID: &groupID, Group: group})
				if mode == "unavailable" || mode == "healthy restricted" {
					require.ErrorIs(t, err, ErrBatchImageSettlementPricingMissing)
					require.Zero(t, unit)
				} else {
					require.NoError(t, err)
					require.InDelta(t, 0.2, unit, 1e-12)
				}
			}
		})
	}
}

func TestBatchImagePricingContext_LookupFailureNeverCaptures(t *testing.T) {
	ctx := context.Background()
	resolver := newRealBatchImagePricingResolverForTest(t, loadBundledPricingServiceForBatchImageTest(t), nil, nil, nil)
	resolver.APIKeyRepo = batchPricingKeyLookupFunc(func(context.Context, int64) (*APIKey, error) {
		return nil, errors.New("key lookup temporarily unavailable")
	})
	repo := newFakeBatchImageRepository()
	job := testSettlingBatchImageJob("imgbatch_context_failure")
	job.Model, job.PricingSnapshotVersion = "gemini-2.5-flash-image", 0
	repo.jobs[job.BatchID] = job
	billing := &fakeBatchImageBillingRepo{}
	settlement := &BatchImageSettlementService{Repo: repo, BillingRepo: billing, Pricing: resolver}
	result, err := settlement.Settle(ctx, job.BatchID)
	require.ErrorIs(t, err, ErrBatchImageSettlementPricingMissing)
	require.Nil(t, result)
	require.Empty(t, billing.captures)
	require.Equal(t, BatchImageJobStatusSettling, repo.jobs[job.BatchID].Status)
	require.Equal(t, "SETTLEMENT_PRICING_MISSING", batchImageDerefString(repo.jobs[job.BatchID].LastErrorCode))
}
