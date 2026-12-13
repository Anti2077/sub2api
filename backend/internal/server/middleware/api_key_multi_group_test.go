package middleware

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type aggregateMiddlewareGroups struct{ service.GroupRepository }

func (aggregateMiddlewareGroups) GetByID(_ context.Context, id int64) (*service.Group, error) {
	platform := service.PlatformOpenAI
	if id == 2 {
		platform = service.PlatformAnthropic
	}
	return &service.Group{ID: id, Platform: platform, Status: service.StatusActive, RateMultiplier: float64(id)}, nil
}

func TestAggregateMiddlewareSelectsBeforeGroupPolicyAndPreservesBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := service.NewAPIKeyService(nil, nil, aggregateMiddlewareGroups{}, nil, nil, nil, &config.Config{})
	svc.ConfigureMultiGroupRouting(func(_ context.Context, g *service.Group) []string {
		if g.ID == 1 {
			return []string{"gpt-test"}
		}
		return []string{"claude-test"}
	}, nil)
	for _, path := range []string{"/v1/messages", "/v1/responses", "/v1/chat/completions"} {
		t.Run(path, func(t *testing.T) {
			r := gin.New()
			body := `{"model":"claude-test","stream":true,"tools":[{"name":"lookup"}],"messages":[{"role":"user","content":"hello"}]}`
			r.POST(path, func(c *gin.Context) {
				resolved, ok := resolveAPIKeyMultiGroup(c, svc, &service.APIKey{ID: 1, UserID: 2, GroupIDs: []int64{1, 2}, User: &service.User{ID: 2, Status: service.StatusActive}})
				if !ok {
					return
				}
				require.Equal(t, int64(2), *resolved.GroupID)
				forwarded, err := io.ReadAll(c.Request.Body)
				require.NoError(t, err)
				require.Equal(t, body, string(forwarded))
				c.Status(204)
			})
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, 204, w.Code, w.Body.String())
		})
	}
}

func TestAggregateMiddlewareRejectsAmbiguousBodiesAndUnsupportedEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tt := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/v1/responses", `{"model":"a","model":"b"}`, 400},
		{"POST", "/v1/responses", `{"input":"hello"}`, 400},
		{"GET", "/v1/responses", "", 400},
		{"POST", "/v1/images/generations", `{"model":"image"}`, 400},
	} {
		r := gin.New()
		r.Handle(tt.method, tt.path, func(c *gin.Context) {
			_, ok := resolveAPIKeyMultiGroup(c, nil, &service.APIKey{GroupIDs: []int64{1, 2}})
			require.False(t, ok)
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		require.Equal(t, tt.status, w.Code)
	}
}
