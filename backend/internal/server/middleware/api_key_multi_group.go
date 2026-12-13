package middleware

import (
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// resolveAPIKeyMultiGroup runs after key/user/IP checks and before ANY source
// group policy, subscription or billing checks. Body limits are mounted earlier.
func resolveAPIKeyMultiGroup(c *gin.Context, svc *service.APIKeyService, key *service.APIKey) (*service.APIKey, bool) {
	if !key.IsMultiGroup() {
		return key, true
	}
	fail := func(status int, message string) (*service.APIKey, bool) {
		groupModelAllowlistErrorWriter(c)(c, status, message)
		c.Abort()
		return nil, false
	}
	path := c.Request.URL.Path
	metadata := c.Request.Method == http.MethodGet && (path == "/v1/models" || path == "/models" || path == "/backend-api/codex/models" || path == "/v1/usage")
	text := c.Request.Method == http.MethodPost && (path == "/v1/messages" || path == "/v1/messages/count_tokens" || path == "/v1/chat/completions" || path == "/v1/responses" || path == "/responses" || path == "/chat/completions" || path == "/messages/count_tokens" || path == "/backend-api/codex/responses" || strings.HasPrefix(path, "/v1/responses/") || strings.HasPrefix(path, "/responses/"))
	if !metadata && !text {
		return fail(http.StatusBadRequest, "Aggregate keys currently support HTTP Messages, Responses and Chat Completions, model listing and usage; use a single-group key for this endpoint")
	}
	model, previous := "", ""
	if text {
		body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			if !RejectRequestBodyReadError(c, "middleware.api_key_multi_group", err) {
				AbortWithRequestBodyReadFailure(c, "middleware.api_key_multi_group", err)
			}
			return nil, false
		}
		requestmodel.ResetRequestBody(c.Request, body)
		if _, conflict := requestmodel.ConflictingField(c.GetHeader("Content-Type"), body); conflict {
			return fail(http.StatusBadRequest, "Conflicting request fields")
		}
		model = requestmodel.FromBodyForRoute(c.FullPath(), c.GetHeader("Content-Type"), body)
		if model == "" {
			return fail(http.StatusBadRequest, "model is required for an aggregate key")
		}
		previous = strings.TrimSpace(gjson.GetBytes(body, "previous_response_id").String())
	}
	resolved, err := svc.ResolveAPIKeyGroup(c.Request.Context(), key, model, previous)
	if err != nil {
		switch err {
		case service.ErrAPIKeyGroupModel:
			return fail(http.StatusNotFound, err.Error())
		case service.ErrAPIKeyGroupContinuation:
			return fail(http.StatusBadRequest, err.Error())
		default:
			return fail(http.StatusServiceUnavailable, "Selected group routing is temporarily unavailable")
		}
	}
	SetOpsFallbackAPIKey(c, resolved)
	return resolved, true
}
