package service

import (
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSyncOpusExplicitPriorityPrices(t *testing.T) {
	for _, model := range []string{"claude-opus-5-5", "claude-opus-5-6"} {
		t.Run(model, func(t *testing.T) {
			catalog := &PricingService{pricingData: map[string]*LiteLLMModelPricing{model: {
				InputCostPerToken: 6e-6, InputCostPerTokenPriority: 9e-6,
				OutputCostPerToken: 20e-6, OutputCostPerTokenPriority: 27e-6,
				CacheCreationInputTokenCost: 7e-6, CacheCreationInputTokenCostPriority: 11e-6,
				CacheReadInputTokenCost: 1e-6, CacheReadInputTokenCostPriority: 1.3e-6,
			}}}
			svc := NewBillingService(&config.Config{}, catalog)
			tokens := UsageTokens{InputTokens: 1000, OutputTokens: 1000, CacheCreationTokens: 1000, CacheReadTokens: 1000}
			for _, tier := range []string{"fast", "priority"} {
				cost, err := svc.CalculateCostWithServiceTier(model, tokens, 1.7, tier)
				require.NoError(t, err)
				require.InDelta(t, .009, cost.InputCost, 1e-12)
				require.InDelta(t, .027, cost.OutputCost, 1e-12)
				require.InDelta(t, .011, cost.CacheCreationCost, 1e-12)
				require.InDelta(t, .0013, cost.CacheReadCost, 1e-12)
				require.InDelta(t, cost.TotalCost*1.7, cost.ActualCost, 1e-12)
			}
			p, err := svc.GetModelPricingWithChannel(model, &ChannelModelPricing{InputPrice: pricingMultiplier(12e-6)})
			require.NoError(t, err)
			cost := svc.computeTokenBreakdown(p, UsageTokens{InputTokens: 1000}, 1, "fast", false)
			require.InDelta(t, .018, cost.InputCost, 1e-12)
			p, err = svc.GetModelPricingWithChannel(model, &ChannelModelPricing{FastMultiplier: pricingMultiplier(3)})
			require.NoError(t, err)
			cost = svc.computeTokenBreakdown(p, UsageTokens{InputTokens: 1000}, 1, "fast", false)
			require.InDelta(t, .018, cost.InputCost, 1e-12)
		})
	}
}

func TestSyncProviderClaudeThinkingTierPricing(t *testing.T) {
	for _, model := range []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-opus-5-6", "claude-sonnet-5-6"} {
		for _, tier := range []string{"high", "medium", "low"} {
			for _, prefix := range []string{"anthropic/", "vendor/anthropic/"} {
				name := prefix + model + "-" + tier
				t.Run(name, func(t *testing.T) {
					base := &LiteLLMModelPricing{InputCostPerToken: 6e-6}
					old := &LiteLLMModelPricing{InputCostPerToken: 99e-6}
					svc := &PricingService{pricingData: map[string]*LiteLLMModelPricing{model: base, "claude-opus-5": old, "claude-sonnet-4": old}}
					require.Same(t, base, svc.GetModelPricing(name))
					explicit := &LiteLLMModelPricing{InputCostPerToken: 7e-6}
					svc.pricingData[name] = explicit
					require.Same(t, explicit, svc.GetModelPricing(name))
					delete(svc.pricingData, name)
					delete(svc.pricingData, model)
					if model == "claude-opus-5-6" {
						require.InDelta(t, 4e-6, svc.GetModelPricing(name).InputCostPerToken, 1e-12)
					}
					if model == "claude-sonnet-5-6" {
						require.InDelta(t, 2e-6, svc.GetModelPricing(name).InputCostPerToken, 1e-12)
					}
				})
			}
		}
	}
}
