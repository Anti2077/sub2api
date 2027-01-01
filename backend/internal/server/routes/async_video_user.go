package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func registerUserVideoRoutes(authenticated *gin.RouterGroup, h *handler.OpenAIGatewayHandler, limit gin.HandlerFunc) {
	authenticated.GET("/image/models", limit, h.UserImageModels)
	video := authenticated.Group("/video", limit)
	video.GET("/models", h.UserVideoModels)
	video.GET("/tasks", h.UserVideoTasks)
	video.GET("/tasks/:request_id/content", h.UserVideoContent)
}
