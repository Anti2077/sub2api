package service

import (
	"context"
	"log/slog"
	"time"
)

func aggregatePricingCost(cost *CostBreakdown, group *Group, rate float64) *CostBreakdown {
	if cost == nil || group == nil {
		return cost
	}
	cost.AggregatePricingGroupID = group.ID
	cost.AggregatePricingRate = rate
	return cost
}

// Compare full bills for the SAME actual usage, including caches, group/channel
// prices, peak factors and tool surcharges. Never sum maxima from separate groups.
func moreExpensiveAggregateCost(current, candidate *CostBreakdown) *CostBreakdown {
	if candidate != nil && (current == nil || candidate.ActualCost > current.ActualCost) {
		return candidate
	}
	return current
}

func logAggregatePricing(key *APIKey, cost *CostBreakdown, requestID string) {
	if key == nil || key.Group == nil || !key.IsMultiGroup() || cost == nil {
		return
	}
	slog.Info("aggregate_key_pricing", "request_id", requestID, "api_key_id", key.ID, "source_group_id", key.Group.ID, "pricing_group_id", cost.AggregatePricingGroupID, "pricing_rate", cost.AggregatePricingRate, "actual_cost", cost.ActualCost)
}

func (s *GatewayService) calculateRecordUsageCost(ctx context.Context, result *ForwardResult, key *APIKey, model string, multiplier, imageMultiplier float64, at time.Time) *CostBreakdown {
	cost := s.calculateRecordUsageCostSingleGroup(ctx, result, key, model, multiplier, imageMultiplier, at)
	if key == nil || !key.IsMultiGroup() {
		return cost
	}
	cost = aggregatePricingCost(cost, key.Group, multiplier)
	for _, group := range key.PricingGroups {
		if group.ID == key.Group.ID {
			continue
		}
		alternate := *key
		alternate.Group = group
		id := group.ID
		alternate.GroupID = &id
		alternate.PricingGroups = nil
		rate, imageRate, _ := s.recordUsageMultipliers(ctx, &alternate, key.User, result.Model, at)
		candidate := s.calculateRecordUsageCostSingleGroup(aggregatePricingContext(ctx, group), result, &alternate, model, rate, imageRate, at)
		cost = moreExpensiveAggregateCost(cost, aggregatePricingCost(candidate, group, rate))
	}
	return cost
}

func (s *OpenAIGatewayService) calculateOpenAIRecordUsageCost(ctx context.Context, result *OpenAIForwardResult, key *APIKey, models []string, multiplier, imageMultiplier, videoMultiplier, baseMultiplier float64, tokens UsageTokens, tier string, gate *bool, exempt bool, at time.Time) (*CostBreakdown, error) {
	cost, err := s.calculateOpenAIRecordUsageCostSingleGroup(ctx, result, key, models, multiplier, imageMultiplier, videoMultiplier, baseMultiplier, tokens, tier, gate, exempt, at)
	if err != nil || key == nil || !key.IsMultiGroup() {
		return cost, err
	}
	cost = aggregatePricingCost(cost, key.Group, multiplier)
	for _, group := range key.PricingGroups {
		if group.ID == key.Group.ID {
			continue
		}
		alternate := *key
		alternate.Group = group
		id := group.ID
		alternate.GroupID = &id
		alternate.PricingGroups = nil
		base := s.ResolveUserGroupRateMultiplier(ctx, key.UserID, id, group.rateForModel(rateModel(ctx, result.Model)))
		if s.settingService != nil && s.settingService.incentives != nil {
			base = s.settingService.incentives.ApplyRate(ctx, key.User, group, result.Model, base, at)
		}
		rate, imageRate := computePeakAwareMultipliers(&alternate, base, at)
		videoRate := resolveVideoRateMultiplier(&alternate, base)
		candidate, candidateErr := s.calculateOpenAIRecordUsageCostSingleGroup(aggregatePricingContext(ctx, group), result, &alternate, models, rate, imageRate, videoRate, base, tokens, tier, gate, exempt, at)
		if candidateErr != nil {
			return nil, candidateErr
		}
		cost = moreExpensiveAggregateCost(cost, aggregatePricingCost(candidate, group, rate))
	}
	return cost, nil
}

// A composite source's resolved platform must not leak into a different source
// group's channel lookup. Concrete groups keep their own pricing namespace.
func aggregatePricingContext(ctx context.Context, group *Group) context.Context {
	if group != nil && group.Platform != PlatformComposite {
		return WithoutCompositeRouteContext(ctx)
	}
	return ctx
}
