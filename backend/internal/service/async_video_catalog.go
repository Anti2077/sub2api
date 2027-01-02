package service

import (
	"context"
	"slices"
	"sort"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

func (k *APIKey) AsyncVideoGroup() bool {
	return k != nil && !k.IsMultiGroup() && k.GroupID != nil && k.Group != nil &&
		*k.GroupID > 0 && *k.GroupID == k.Group.ID && k.Group.Platform == PlatformOpenAI && k.Group.SubscriptionType == SubscriptionTypeStandard
}

type videoOffer struct {
	account    *Account
	tariff     asyncvideo.Tariff
	public     asyncvideo.Model
	multiplier float64
}

// Use the identical account selection and pricing policy for listing and submission.
// A second provider must never silently substitute its price for a duplicate model.
func (s *OpenAIGatewayService) videoOffers(ctx context.Context, k *APIKey) (map[string]videoOffer, error) {
	if !k.AsyncVideoGroup() || !GroupAllowsImageGeneration(k.Group) || k.User == nil || !k.User.IsActive() || !k.Group.IsActive() || !k.User.CanBindGroup(k.Group.ID, k.Group.IsExclusive) || k.User.ID != k.UserID || k.ID <= 0 || s == nil || s.accountRepo == nil {
		return nil, asyncvideo.ErrConfig
	}
	return s.groupVideoOffers(ctx, k.User, k.Group)
}

// The console may show eligible groups before the user creates a key.
// Never fabricate an authenticated key or use this path to submit a job.
func (s *OpenAIGatewayService) groupVideoOffers(ctx context.Context, user *User, group *Group) (map[string]videoOffer, error) {
	accounts, err := s.accountRepo.ListByGroup(ctx, group.ID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(accounts, func(i, j int) bool {
		if accounts[i].Priority != accounts[j].Priority {
			return accounts[i].Priority < accounts[j].Priority
		}
		return accounts[i].ID < accounts[j].ID
	})
	now := timezone.Now()
	offers := make(map[string]videoOffer)
	for i := range accounts {
		a := &accounts[i]
		if !a.IsVideoOnly() || !a.schedulableByHealth() || len(a.GroupIDs) != 1 || !a.matchesSchedulingGroup(&group.ID) {
			continue
		}
		cfg, e := a.videoConfig()
		if e != nil || !cfg.Enabled {
			continue
		}
		for _, t := range cfg.Models {
			m := t.Model.Model
			if _, ok := offers[m]; ok {
				continue
			}
			if group.ModelAllowlistEnabled() && !group.ModelAllowlist.Allows(m) {
				continue
			}
			if mapping := a.GetModelMapping(); len(mapping) > 0 && mapping[m] != m {
				continue
			}
			rate := group.VideoRateMultiplier
			if user != nil {
				rate = s.ResolveUserGroupRateMultiplier(WithRateModel(ctx, m), user.ID, group.ID, group.rateForModel(m))
				if s.settingService != nil && s.settingService.incentives != nil {
					rate = s.settingService.incentives.ApplyRate(ctx, user, group, m, rate, now)
				}
			}
			rate = resolveVideoRateMultiplier(&APIKey{Group: group}, rate)
			public, e := t.Public(rate)
			if e != nil {
				continue
			}
			for tier, p := range public.Prices {
				if p < t.Costs[tier] {
					delete(public.Prices, tier)
				}
			}
			mono := a.receiptProtocol()
			_, explicit := a.Extra[MediaCatalogExtraKey]
			if _, configured := a.Extra[MonoVariantsExtraKey]; mono && (configured || explicit) {
				mult, err := s.mediaBalanceMultiplier(ctx)
				if err != nil {
					return nil, err
				}
				if a.ProxyID != nil || mult != 1 || rate != 1 || !group.IsActive() || !group.VideoRateIndependent || group.VideoRateMultiplier != 1 || !group.ModelAllowlistEnabled() || !slices.Contains(group.ModelAllowlist.Models, m) || a.GetModelMapping()[m] != m {
					continue
				}
				public = monoVideoCatalog(a, t, public)
				if len(public.SKUs) == 0 {
					continue
				}
			} else if mono || videoSpecs[m].ReceiptsOnly {
				spec, known := videoSpecs[m]
				mult, err := s.mediaBalanceMultiplier(ctx)
				if err != nil {
					return nil, err
				}
				if !mono || !known || !spec.matchesSupplier(m) || a.ProxyID != nil || mult != 1 || !group.VideoRateIndependent || group.VideoRateMultiplier != 1 || !group.ModelAllowlistEnabled() || !slices.Contains(group.ModelAllowlist.Models, m) || t.Unit != "request" || t.Format != "prompt" || t.Costs[spec.Resolution] != spec.Cost || public.Prices[spec.Resolution] <= spec.Cost {
					continue
				}
				public.Prices = map[string]float64{spec.Resolution: public.Prices[spec.Resolution]}
			}
			if pinned := videoSpecs[m]; pinned.Retail > 0 {
				mult, priceErr := s.mediaBalanceMultiplier(ctx)
				price := calculateCreditedBalance(pinned.Retail, mult)
				if priceErr != nil {
					return nil, priceErr
				}
				if mult <= 0 || price <= 0 || public.Format != "prompt" || public.Unit != "request" || public.Prices[pinned.Resolution] != price {
					continue
				}
				public.Prices = map[string]float64{pinned.Resolution: price}
			}
			if len(public.Prices) > 0 {
				offers[m] = videoOffer{a, t, public, rate}
			}
		}
	}
	return offers, nil
}

func (s *OpenAIGatewayService) AsyncVideoModels(ctx context.Context, k *APIKey) ([]asyncvideo.Model, error) {
	offers, err := s.videoOffers(ctx, k)
	if err != nil {
		return nil, err
	}
	models := make([]asyncvideo.Model, 0, len(offers))
	for _, o := range offers {
		models = append(models, o.public)
	}
	sort.Slice(models, func(i, j int) bool { return models[i].Model < models[j].Model })
	return models, nil
}
