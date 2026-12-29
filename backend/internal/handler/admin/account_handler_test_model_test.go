package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type testModelAdminService struct {
	*availableModelsAdminService
}

func (s *testModelAdminService) GetAccount(ctx context.Context, id int64) (*service.Account, error) {
	if id != s.account.ID {
		return nil, errors.New("account not found")
	}
	return s.availableModelsAdminService.GetAccount(ctx, id)
}

func TestAccountHandlerGetTestModel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	account := service.Account{ID: 42, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
		Credentials: map[string]any{"model_mapping": map[string]any{"paint": "gpt-image-2"}}}
	adminSvc := &testModelAdminService{&availableModelsAdminService{stubAdminService: newStubAdminService(), account: account}}
	handler := NewAccountHandler(adminSvc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	handler.accountTestService = &service.AccountTestService{}
	router := gin.New()
	router.GET("/api/v1/admin/accounts/:id/test-model", handler.GetTestModel)
	for _, tc := range []struct {
		name, path string
		status     int
	}{
		{"image alias", "/api/v1/admin/accounts/42/test-model?model_id=paint", http.StatusOK},
		{"invalid account", "/api/v1/admin/accounts/invalid/test-model", http.StatusBadRequest},
		{"missing account", "/api/v1/admin/accounts/999/test-model", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			require.Equal(t, tc.status, rec.Code)
			if tc.status != http.StatusOK {
				return
			}
			var payload struct {
				Data service.AccountTestModel `json:"data"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
			require.Equal(t, "paint", payload.Data.ModelID)
			require.Equal(t, "gpt-image-2", payload.Data.ResolvedModelID)
			require.Equal(t, "image", payload.Data.TestKind)
			require.False(t, payload.Data.SupportsCompact)
		})
	}
}
