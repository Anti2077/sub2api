package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func videoOwner(c *gin.Context) (int64, bool) {
	c.Header("Cache-Control", "private, no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return 0, false
	}
	return subject.UserID, true
}
func (h *OpenAIGatewayHandler) UserVideoModels(c *gin.Context) {
	uid, ok := videoOwner(c)
	if !ok {
		return
	}
	models, err := h.gatewayService.UserVideoModels(c.Request.Context(), h.apiKeyService, uid, c.GetHeader("Accept-Language"))
	if err != nil {
		response.InternalError(c, "Video catalog unavailable")
		return
	}
	response.Success(c, models)
}
func (h *OpenAIGatewayHandler) UserVideoTasks(c *gin.Context) {
	uid, ok := videoOwner(c)
	if !ok {
		return
	}
	page, e1 := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, e2 := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	key, e3 := strconv.ParseInt(c.DefaultQuery("api_key_id", "0"), 10, 64)
	if e1 != nil || e2 != nil || e3 != nil || (key == 0 && c.Query("api_key_id") != "") {
		response.BadRequest(c, "Invalid video task filter")
		return
	}
	result, err := h.gatewayService.UserVideoTasks(c.Request.Context(), uid, service.VideoTaskFilter{Page: page, PageSize: size, KeyID: key, Model: c.Query("model"), Status: c.Query("status"), TaskID: c.Query("task_id")})
	switch {
	case errors.Is(err, asyncvideo.ErrRequest):
		response.BadRequest(c, "Invalid video task filter")
	case err != nil:
		response.InternalError(c, "Unable to load video tasks")
	default:
		response.Success(c, result)
	}
}
func (h *OpenAIGatewayHandler) UserVideoContent(c *gin.Context) {
	uid, ok := videoOwner(c)
	if !ok {
		return
	}
	h.writeVideoContent(c, uid, nil)
}
func (h *OpenAIGatewayHandler) AsyncVideoContent(c *gin.Context) {
	uid, ok := videoOwner(c)
	if !ok {
		return
	}
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil {
		videoError(c, http.StatusUnauthorized, "API key required")
		return
	}
	h.writeVideoContent(c, uid, key)
}
func (h *OpenAIGatewayHandler) writeVideoContent(c *gin.Context, uid int64, key *service.APIKey) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 90*time.Second)
	defer cancel()
	resp, err := h.gatewayService.VideoContent(ctx, uid, key, c.Param("request_id"))
	if errors.Is(err, service.ErrVideoExpired) {
		videoError(c, http.StatusGone, "Video expired")
		return
	}
	if errors.Is(err, service.ErrVideoNotFound) {
		videoError(c, http.StatusNotFound, "Video unavailable")
		return
	}
	if err != nil {
		videoError(c, http.StatusBadGateway, "Video unavailable")
		return
	}
	defer func() { _ = resp.Body.Close() }()
	var prefix [12]byte
	if _, err = io.ReadFull(resp.Body, prefix[:]); err != nil || string(prefix[4:8]) != "ftyp" {
		videoError(c, http.StatusBadGateway, "Video unavailable")
		return
	}
	c.Header("Content-Type", "video/mp4")
	c.Header("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Header("Cross-Origin-Resource-Policy", "same-origin")
	if _, err = c.Writer.Write(prefix[:]); err == nil {
		_, _ = io.CopyN(c.Writer, resp.Body, resp.ContentLength-int64(len(prefix)))
	}
}

func (h *OpenAIGatewayHandler) KeyImageModels(c *gin.Context) {
	uid, ok := videoOwner(c)
	if !ok {
		return
	}
	key, _ := middleware.GetAPIKeyFromContext(c)
	if !key.AsyncVideoGroup() || key.UserID != uid || key.ID <= 0 {
		videoError(c, 403, "Image catalog unavailable")
		return
	}
	rows, err := h.gatewayService.KeyImageModels(c.Request.Context(), key, c.GetHeader("Accept-Language"))
	if err != nil {
		videoError(c, 503, "Image catalog unavailable")
		return
	}
	c.JSON(200, gin.H{"data": rows})
}

func (h *OpenAIGatewayHandler) UserImageModels(c *gin.Context) {
	uid, ok := videoOwner(c)
	if !ok {
		return
	}
	models, err := h.gatewayService.UserImageModels(c.Request.Context(), h.apiKeyService, uid, c.GetHeader("Accept-Language"))
	if err != nil {
		response.InternalError(c, "Image catalog unavailable")
		return
	}
	response.Success(c, models)
}
