package handler

import (
	"errors"
	"io"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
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
	type keyOffer struct {
		service.KeyVideoModel
		GroupID int64 `json:"group_id,omitempty"`
	}
	rows := make([]keyOffer, 0, len(models))
	for _, m := range service.VideoCatalogWithCapabilities(models) {
		row := keyOffer{KeyVideoModel: m}
		if m.VideoCapabilities != nil {
			row.GroupID = *k.GroupID
		}
		rows = append(rows, row)
	}
	c.JSON(200, gin.H{"data": rows})
}

func writeVideoReceipt(c *gin.Context, code int, receipt service.VideoReceipt, err error) {
	if err == nil && (service.ManagedVideo(receipt.Model) || receipt.Managed) && receipt.URL != "" {
		receipt.URL = "/v1/videos/" + receipt.ID + "/content"
	}
	switch {
	case err == nil:
		c.JSON(code, receipt)
	case errors.Is(err, service.ErrVideoPriceChanged):
		c.JSON(http.StatusPreconditionFailed, gin.H{"error": gin.H{"code": "video_price_changed", "message": "Refresh the video price before submitting"}})
	case errors.Is(err, service.ErrVideoConflict):
		videoError(c, 409, "Idempotency key conflicts with a previous request")
	case errors.Is(err, service.ErrVideoNotFound):
		videoError(c, 404, "Video or model unavailable")
	case errors.Is(err, asyncvideo.ErrRequest):
		videoError(c, 400, "Invalid video request or idempotency key")
	case errors.Is(err, service.ErrVideoUnavailable):
		videoError(c, 429, "Insufficient balance, quota or video capacity")
	default:
		videoError(c, 503, "Video service unavailable")
	}
}

func (h *OpenAIGatewayHandler) AsyncVideoSubmit(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	k, _ := middleware.GetAPIKeyFromContext(c)
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || !k.AsyncVideoGroup() || subject.UserID != k.UserID || !service.GroupAllowsImageGeneration(k.Group) {
		videoError(c, 403, "Video generation unavailable")
		return
	}
	tokens := c.Request.Header.Values("Idempotency-Key")
	if len(tokens) != 1 {
		videoError(c, 400, "One Idempotency-Key is required")
		return
	}
	prices := c.Request.Header.Values("X-Video-Expected-Cost")
	if len(prices) > 1 || (len(prices) == 1 && (prices[0] == "" || len(prices[0]) > 32)) {
		videoError(c, 400, "Invalid expected cost")
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, (128<<10)+1))
	if err != nil || len(body) > 128<<10 {
		videoError(c, 400, "Invalid video body")
		return
	}
	input, err := asyncvideo.Decode(body)
	if err != nil {
		videoError(c, 400, "Invalid video request")
		return
	}
	info := service.GrokMediaRequestInfo{Prompt: input.Prompt, InputImageURLs: input.Images}
	for _, a := range input.Assets {
		if a.Type == "image" {
			info.InputImageURLs = append(info.InputImageURLs, a.URL)
		}
	}
	if len(input.Content) > 0 {
		info.Prompt = input.Content[0].Text
		for _, part := range input.Content[1:] {
			info.InputImageURLs = append(info.InputImageURLs, part.Image.URL)
		}
	}
	if d := h.checkSecurityAudit(c, requestLogger(c, "handler.async_video"), k, subject, service.ContentModerationProtocolOpenAIImages, input.Model, info.ModerationBody()); d != nil && !d.AllowNextStage {
		h.openAISecurityAuditError(c, d)
		return
	}
	release, ok := h.acquireImageGenerationSlot(c, false)
	if !ok {
		return
	}
	if release != nil {
		defer release()
	}
	receipt, err := h.gatewayService.SubmitVideo(c.Request.Context(), k, tokens[0], c.GetHeader("X-Video-Expected-Cost"), input, func(id int64) bool {
		if d := checkSelectedAccountModeration(c, id); d != nil && !d.AllowNextStage {
			h.openAISecurityAuditError(c, d)
			return false
		}
		return true
	})
	if !c.Writer.Written() {
		writeVideoReceipt(c, http.StatusAccepted, receipt, err)
	}
}

func (h *OpenAIGatewayHandler) AsyncVideoStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	k, _ := middleware.GetAPIKeyFromContext(c)
	receipt, err := h.gatewayService.VideoStatus(c.Request.Context(), k, c.Param("request_id"))
	writeVideoReceipt(c, http.StatusOK, receipt, err)
}

func (h *OpenAIGatewayHandler) AdminVideoOrders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	role, ok := middleware.GetUserRoleFromContext(c)
	if !ok || role != service.RoleAdmin || adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		response.Forbidden(c, "Admin access required")
		return
	}
	page, err := h.gatewayService.VideoOrders(c.Request.Context(), c.Query("q"), c.Query("status"), c.Query("before"))
	switch {
	case errors.Is(err, asyncvideo.ErrRequest):
		response.BadRequest(c, "Invalid video order filter")
	case err != nil:
		response.InternalError(c, "Unable to load video orders")
	default:
		response.Success(c, page)
	}
}
