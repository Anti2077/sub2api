package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func videoError(c *gin.Context, code int, msg string) {
	c.JSON(code, gin.H{"error": gin.H{"message": msg}})
}

func (h *OpenAIGatewayHandler) AsyncVideoModels(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	k, _ := middleware.GetAPIKeyFromContext(c)
	if !k.AsyncVideoGroup() {
		videoError(c, 404, "Video catalog unavailable")
		return
	}
	models, err := h.gatewayService.AsyncVideoModels(c.Request.Context(), k)
	if err != nil {
		videoError(c, 503, "Video catalog unavailable")
		return
	}
	c.JSON(200, gin.H{"data": models})
}
