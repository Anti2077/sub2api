package handler

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// APIKeyGroupModels reuses the same catalog used by existing gateway clients.
func (h *GatewayHandler) APIKeyGroupModels(ctx context.Context, group *service.Group) []string {
	return h.codexModelIDsForGroup(ctx, group, "")
}

func (h *OpenAIGatewayHandler) APIKeyGroupCanContinue(ctx context.Context, groupID int64, previous string) bool {
	return h != nil && h.gatewayService != nil && h.gatewayService.HasPreviousResponseBinding(ctx, &groupID, previous)
}

func (h *GatewayHandler) aggregateModelIDs(ctx context.Context, key *service.APIKey, codex bool) []string {
	visible := make(map[string]bool, len(key.AvailableModels))
	for _, group := range key.AvailableGroups {
		models := key.ListingModelsByGroup[group.ID]
		var filter service.ChannelModelFilter
		if codex {
			models = service.FilterCodexModelIDsForGroup(models, group)
			filter = h.gatewayService.CodexChannelModelFilter(ctx, &group.ID)
		} else {
			filter = h.gatewayService.ChannelModelFilter(ctx, &group.ID)
		}
		for _, name := range models {
			if filter == nil || filter(name) {
				visible[name] = true
			}
		}
	}
	result := make([]string, 0, len(visible))
	for _, name := range key.AvailableModels {
		if visible[name] {
			result = append(result, name)
		}
	}
	return result
}

func (h *GatewayHandler) APIKeyGroupCanContinue(ctx context.Context, key *service.APIKey, groupID int64, previous string) bool {
	return h != nil && h.geminiCompatService != nil && h.geminiCompatService.HasAggregateResponsesBinding(ctx, key, groupID, previous)
}
