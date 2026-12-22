package routes

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOperatingLedgerRegisteredBehindAdminAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &handler.Handlers{Admin: &handler.AdminHandlers{Account: &adminhandler.AccountHandler{}, OperatingLedger: adminhandler.NewOperatingLedgerHandler(nil)}}
	noOpAudit := middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() })
	stepUp := middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() })
	r := gin.New()
	RegisterAdminRoutes(r.Group("/api/v1"), h, middleware.NewAdminAuthMiddleware(nil, nil, nil, nil), noOpAudit, stepUp, nil, nil)
	for _, endpoint := range []string{"capabilities", "summary"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/operating-ledger/"+endpoint, nil))
		require.Equal(t, 401, w.Code, w.Body.String())
	}
	// Use a verified-auth test double only after asserting the real unauthenticated
	// chain above. The route and handler must still enforce the exact scoped grant.
	for _, permissions := range [][]string{{"dashboard.read"}, {"ledger:read"}} {
		r := gin.New()
		auth := middleware.AdminAuthMiddleware(func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
			c.Set(string(middleware.ContextKeyUserRole), "admin")
			c.Request = c.Request.WithContext(adminaccess.WithPrincipal(context.Background(), &adminaccess.Principal{Policy: adminaccess.Policy{GlobalPermissions: permissions}}))
			c.Next()
		})
		RegisterAdminRoutes(r.Group("/api/v1"), h, auth, noOpAudit, stepUp, nil, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/operating-ledger/capabilities", nil))
		if permissions[0] == "ledger:read" {
			require.Equal(t, 200, w.Code, w.Body.String())
		} else {
			require.Equal(t, 403, w.Code, w.Body.String())
		}
	}
}
