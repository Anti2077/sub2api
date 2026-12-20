package admin

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type operatingLedgerReader interface {
	Summary(context.Context, operatingledger.Period) (*operatingledger.Summary, error)
}
type OperatingLedgerHandler struct {
	reader operatingLedgerReader
	store  *operatingledger.Store
}

func NewOperatingLedgerHandler(db *sql.DB) *OperatingLedgerHandler {
	return &OperatingLedgerHandler{reader: operatingledger.NewReader(db), store: operatingledger.NewStore(db)}
}

// Defense in depth: requests must already carry a verified admin identity.
// Scoped keys require the explicit global ledger permission; unrelated read
// grants never imply financial access. Existing full-access admin semantics stay.
func operatingLedgerAccess(c *gin.Context) bool {
	c.Header("Cache-Control", "no-store")
	id, _ := c.Request.Context().Value(ctxkey.RequestID).(string)
	if id == "" {
		id = uuid.NewString()
	}
	c.Header("X-Request-ID", id)
	c.Set("operating_ledger_request_id", id)
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.ErrorWithDetails(c, http.StatusUnauthorized, "Authentication required", "UNAUTHORIZED", map[string]string{"request_id": id})
		return false
	}
	role, ok := middleware.GetUserRoleFromContext(c)
	if !ok || role != "admin" {
		response.ErrorWithDetails(c, http.StatusForbidden, "Ledger access required", "FORBIDDEN", map[string]string{"request_id": id})
		return false
	}
	if principal := adminaccess.FromContext(c.Request.Context()); principal != nil && !adminaccess.RouteAllowed(principal.Policy, c.Request.Method, c.FullPath()) {
		response.ErrorWithDetails(c, http.StatusForbidden, "Ledger read permission required", "LEDGER_READ_FORBIDDEN", map[string]string{"request_id": id})
		return false
	}
	return true
}
func (h *OperatingLedgerHandler) Capabilities(c *gin.Context) {
	if !operatingLedgerAccess(c) {
		return
	}
	caps := operatingledger.ReadCapabilities()
	if h.store != nil {
		caps = operatingledger.WriteCapabilities()
	}
	response.Success(c, gin.H{"request_id": c.GetString("operating_ledger_request_id"), "as_of": time.Now().UTC(), "capabilities": caps})
}
func (h *OperatingLedgerHandler) Summary(c *gin.Context) {
	if !operatingLedgerAccess(c) {
		return
	}
	id := c.GetString("operating_ledger_request_id")
	p, err := operatingledger.ParsePeriod(c.Query("from"), c.Query("to"), c.Query("timezone"))
	if err != nil {
		response.ErrorWithDetails(c, http.StatusBadRequest, "from/to must be ordered RFC3339 instants within 366 days; timezone must be Asia/Shanghai", "LEDGER_INVALID_PERIOD", map[string]string{"request_id": id, "fields": "from,to,timezone"})
		return
	}
	if h == nil || h.reader == nil {
		response.ErrorWithDetails(c, http.StatusServiceUnavailable, "Operating ledger read unavailable", "LEDGER_READ_UNAVAILABLE", map[string]string{"request_id": id})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	report, err := h.reader.Summary(ctx, p)
	if err != nil || report == nil {
		response.ErrorWithDetails(c, http.StatusServiceUnavailable, "Operating ledger read unavailable", "LEDGER_READ_UNAVAILABLE", map[string]string{"request_id": id})
		return
	}
	// Flatten the report inside the project's normal data envelope.
	response.Success(c, struct {
		*operatingledger.Summary
		RequestID string `json:"request_id"`
	}{report, id})
}
