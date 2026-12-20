package service

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const MaxAPIKeyGroups = 8

var ErrAPIKeyGroupSelection = infraerrors.BadRequest("INVALID_KEY_GROUPS", "Select between one and eight distinct, active groups; group_id must belong to group_ids")
var ErrAPIKeyGroupModel = infraerrors.NotFound("KEY_MODEL_NOT_AVAILABLE", "No authorized selected group offers this model")
var ErrAPIKeyGroupContinuation = infraerrors.BadRequest("KEY_CONTINUATION_UNAVAILABLE", "The previous response cannot be continued in an authorized selected group; resend the full conversation without previous_response_id")

func (k *APIKey) IsMultiGroup() bool { return k != nil && len(k.GroupIDs) > 1 }

// ConfigureMultiGroupRouting reuses the gateway's public catalog and existing
// group-scoped response bindings. Configuration happens once during route setup.
func (s *APIKeyService) ConfigureMultiGroupRouting(models func(context.Context, *Group) []string, continuation func(context.Context, *APIKey, int64, string) bool) {
	s.multiGroupModels = models
	s.multiGroupContinuation = continuation
}

func (s *APIKeyService) validateSelectedGroups(ctx context.Context, user *User, primary *int64, ids []int64) ([]int64, error) {
	if len(ids) == 0 || len(ids) > MaxAPIKeyGroups {
		return nil, ErrAPIKeyGroupSelection
	}
	seen := make(map[int64]bool, len(ids))
	result := slices.Clone(ids)
	for _, id := range result {
		if id <= 0 || seen[id] {
			return nil, ErrAPIKeyGroupSelection
		}
		seen[id] = true
		group, err := s.groupRepo.GetByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("get selected group: %w", err)
		}
		if group == nil || !group.IsActive() || group.Platform == PlatformTypeSafe || !s.canUserBindGroup(ctx, user, group) {
			return nil, ErrGroupNotAllowed
		}
	}
	if primary != nil && !seen[*primary] {
		return nil, ErrAPIKeyGroupSelection
	}
	return result, nil
}

// ResolveAPIKeyGroup never combines account pools or group policy. It makes a
// request-local copy and chooses the higher effective-rate source for duplicate
// model names. The source group's complete billing/policy path remains intact.
// A known continuation stays in its original group instead of being
// replayed into another provider. No cross-group failover is performed.
func (s *APIKeyService) ResolveAPIKeyGroup(ctx context.Context, key *APIKey, model, previous string) (*APIKey, error) {
	if !key.IsMultiGroup() {
		return key, nil
	}
	if key.User == nil || s.multiGroupModels == nil {
		return nil, ErrAPIKeyGroupModel
	}
	var rates map[int64]float64
	if s.userGroupRateRepo != nil {
		var err error
		rates, err = s.userGroupRateRepo.GetByUserID(ctx, key.UserID)
		if err != nil {
			return nil, fmt.Errorf("get selected group rates: %w", err)
		}
	}
	now := time.Now()
	out := *key
	out.Group = nil
	out.GroupID = nil
	out.PricingGroups = nil
	out.AvailableGroups = nil
	out.AvailableModels = nil
	out.ListingModelsByGroup = nil
	if model == "" {
		out.ListingModelsByGroup = make(map[int64][]string, len(key.GroupIDs))
	}
	seen := map[string]bool{}
	bestRate := -1.0
	var bound *Group
	for _, id := range key.GroupIDs {
		group, err := s.groupRepo.GetByID(ctx, id)
		if err != nil {
			if infraerrors.IsNotFound(err) {
				continue
			}
			return nil, fmt.Errorf("load selected group: %w", err)
		}
		if group == nil || !group.IsActive() || group.Platform == PlatformTypeSafe || !s.canUserBindGroup(ctx, key.User, group) {
			continue
		}
		models := s.multiGroupModels(ctx, group)
		if group.ModelAllowlistEnabled() {
			models = group.ModelAllowlist.FilterForListing(models)
		}
		out.AvailableGroups = append(out.AvailableGroups, group)
		if model == "" {
			out.ListingModelsByGroup[id] = models
		}
		for _, name := range models {
			if name != "" && !strings.Contains(name, "*") && !seen[name] {
				seen[name] = true
				out.AvailableModels = append(out.AvailableModels, name)
			}
		}
		if model != "" && !allowlistSourcePatternAllowsModel(models, model) {
			continue
		}
		if group.ModelAllowlistEnabled() && model != "" && !group.ModelAllowlist.Allows(model) {
			continue
		}
		if model != "" {
			out.PricingGroups = append(out.PricingGroups, group)
		}
		if previous != "" {
			if s.multiGroupContinuation != nil && s.multiGroupContinuation(ctx, key, id, previous) {
				if bound != nil {
					return nil, ErrAPIKeyGroupContinuation
				}
				bound = group
			}
			continue
		}
		rate := group.rateForModel(model)
		if override, ok := rates[id]; ok {
			rate = override
		}
		rate *= group.PeakMultiplierAt(now)
		if out.Group == nil || rate > bestRate || (rate == bestRate && group.ID < out.Group.ID) {
			out.Group = group
			bestRate = rate
		}
	}
	if previous != "" {
		out.Group = bound
		if bound == nil {
			return nil, ErrAPIKeyGroupContinuation
		}
	}
	if out.Group == nil {
		return nil, ErrAPIKeyGroupModel
	}
	// Aggregation does not grant access to any configured fallback outside the
	// explicitly selected set. Keep source account scheduling within this group.
	selected := *out.Group
	selected.FallbackGroupID = nil
	selected.FallbackGroupIDOnInvalidRequest = nil
	out.Group = &selected
	id := out.Group.ID
	out.GroupID = &id
	// Group-specific RPM overrides from the primary group's auth snapshot must
	// never apply to a different selected group.
	user := *key.User
	user.UserGroupRPMOverrideGroupID = 0
	user.UserGroupRPMOverride = nil
	if s.userGroupRateRepo != nil {
		override, err := s.userGroupRateRepo.GetRPMOverrideByUserAndGroup(ctx, key.UserID, id)
		if err != nil {
			return nil, fmt.Errorf("get selected group RPM: %w", err)
		}
		user.UserGroupRPMOverrideGroupID = id
		user.UserGroupRPMOverride = override
	}
	out.User = &user
	sort.Strings(out.AvailableModels)
	return &out, nil
}
