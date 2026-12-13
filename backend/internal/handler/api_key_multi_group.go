package handler

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// APIKeyGroupModels reuses the same catalog used by existing gateway clients.
func (h *GatewayHandler) APIKeyGroupModels(ctx context.Context, group *service.Group) []string {
	return h.codexModelIDsForGroup(ctx, group, "")
}

func (h *OpenAIGatewayHandler) APIKeyGroupCanContinue(ctx context.Context, groupID int64, previous string) bool {
	return h != nil && h.gatewayService != nil && h.gatewayService.HasPreviousResponseBinding(ctx, &groupID, previous)
}

func writeAggregateKeyModels(c *gin.Context, key *service.APIKey) bool {
	if !key.IsMultiGroup() {
		return false
	}
	writeOpenAIModelsList(c, key.AvailableModels)
	return true
}

func (h *GatewayHandler) APIKeyGroupCanContinue(ctx context.Context, key *service.APIKey, groupID int64, previous string) bool {
	return h != nil && h.geminiCompatService != nil && h.geminiCompatService.HasAggregateResponsesBinding(ctx, key, groupID, previous)
}
