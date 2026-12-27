package admin

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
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
	reader     operatingLedgerReader
	store      *operatingledger.Store
	stopWorker func()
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
	if h != nil && h.store.Available() {
		caps = operatingledger.WriteCapabilities()
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		cutover, runtimeStatus, err := h.store.InitializationStatus(ctx)
		if err != nil {
			response.ErrorWithDetails(c, http.StatusServiceUnavailable, "Operating ledger read unavailable", "LEDGER_READ_UNAVAILABLE", map[string]string{"request_id": c.GetString("operating_ledger_request_id")})
			return
		}
		caps.FinancialCutoverStatus = cutover
		caps.RuntimeStatus = runtimeStatus
		caps.LedgerStatus = "not_initialized"
		if cutover == "recorded_unreconciled" {
			caps.LedgerStatus = "shadow_unreconciled"
		}
	}
	caps = operatingLedgerCapabilitiesForCaller(c, caps)
	response.Success(c, gin.H{"request_id": c.GetString("operating_ledger_request_id"), "as_of": time.Now().UTC(), "capabilities": caps})
}

// Capabilities are effective grants for this verified caller. The catalog is
// only a list of implemented permissions; it must never be reported as grants
// on a scoped key. Keep every feature closed unless its actual route is allowed.
func operatingLedgerCapabilitiesForCaller(c *gin.Context, caps operatingledger.Capabilities) operatingledger.Capabilities {
	principal := adminaccess.FromContext(c.Request.Context())
	allowed := func(method, path string) bool {
		return principal == nil || adminaccess.RouteAllowed(principal.Policy, method, "/api/v1/admin/operating-ledger"+path)
	}
	routes := map[string]string{
		"ledger:finance": "/subscription-settlements", "ledger:runtime": "/runtime", "ledger:read": "/summary", "ledger:batches": "/redeem-batches",
		"ledger:sales": "/sales", "ledger:expense": "/expenses",
		"ledger:adjust": "/adjustments", "ledger:shadow": "/shadow/process", "ledger:evidence": "/procurements",
	}
	grants := make([]string, 0, len(caps.Permissions))
	for _, permission := range caps.Permissions {
		if permission == "ledger:code_delivery" {
			if ledgerHasGrant(c, permission) {
				grants = append(grants, permission)
			}
			continue
		}
		method := http.MethodPost
		if permission == "ledger:read" {
			method = http.MethodGet
		}
		if path, ok := routes[permission]; ok && allowed(method, path) {
			grants = append(grants, permission)
		}
	}
	caps.Permissions = grants
	writeAllowed := false
	for feature, path := range map[string]string{
		"subscription_settlements": "/subscription-settlements", "subscription_refunds": "/subscription-refunds", "subscription_refund_reversals": "/subscription-refund-reversals", "financial_cutover": "/financial-cutover", "runtime_control": "/runtime", "redeem_batches": "/redeem-batches", "sales": "/sales", "expenses": "/expenses",
		"expense_payments": "/expenses/:id/payments", "expense_reversals": "/expenses/:id/reversals",
		"request_cost_evidence": "/request-cost-evidence", "cost_evidence_transfers": "/cost-evidence", "sale_amendments": "/sale-amendments", "procurement_refunds": "/adjustments", "cash_refund_recording": "/adjustments", "shadow_fifo": "/shadow/process", "income_evidence": "/income-evidence", "cost_evidence": "/cost-evidence", "procurements": "/procurements",
	} {
		caps.Features[feature] = caps.Features[feature] && allowed(http.MethodPost, path)
		writeAllowed = writeAllowed || caps.Features[feature]
	}
	caps.Features["financial_monthly"] = caps.Features["financial_monthly"] && allowed(http.MethodGet, "/monthly")
	caps.Features["financial_entries"] = caps.Features["financial_entries"] && allowed(http.MethodGet, "/financial-entries")
	caps.Features["request_cost_reporting"] = caps.Features["request_cost_reporting"] && allowed(http.MethodGet, "/request-facts")
	caps.Features["request_context_snapshots"] = caps.Features["request_context_snapshots"] && allowed(http.MethodGet, "/request-facts")
	caps.Features["payment_source_observations"] = caps.Features["payment_source_observations"] && allowed(http.MethodGet, "/payment-receipts")
	caps.Features["operation_lookup"] = caps.Features["operation_lookup"] && allowed(http.MethodGet, "/operations/:key")
	caps.Features["redeem_batches"] = caps.Features["redeem_batches"] && ledgerBatchGrants(c)
	caps.Features["redeem_cost_preview"] = caps.Features["redeem_cost_preview"] && caps.Features["redeem_batches"] && caps.Features["operation_lookup"] && ledgerBatchGrants(c)
	caps.ReadOnly = caps.ReadOnly || !writeAllowed
	return caps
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
	started := time.Now()
	report, err := h.reader.Summary(ctx, p)
	operatingledger.LogReadStage(id, "summary", started, err)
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

// EstimatedCosts reports a usage-log estimate independently from supplier
// evidence and recognized revenue.
func (h *OperatingLedgerHandler) EstimatedCosts(c *gin.Context) {
	if !operatingLedgerAccess(c) {
		return
	}
	if h == nil || h.reader == nil {
		response.ErrorWithDetails(c, http.StatusServiceUnavailable, "Operating ledger read unavailable", "LEDGER_READ_UNAVAILABLE", map[string]string{"request_id": c.GetString("operating_ledger_request_id")})
		return
	}
	p, err := operatingledger.ParsePeriod(c.Query("from"), c.Query("to"), c.Query("timezone"))
	if err != nil {
		response.BadRequest(c, "Invalid report period")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	reader, ok := h.reader.(interface {
		EstimatedCosts(context.Context, operatingledger.Period) (*operatingledger.EstimatedCostReport, error)
	})
	if !ok {
		ledgerFailure(c, errors.New("estimate reader unavailable"))
		return
	}
	report, err := reader.EstimatedCosts(ctx, p)
	if err != nil {
		response.ErrorWithDetails(c, http.StatusServiceUnavailable, "Estimated cost read unavailable", "LEDGER_READ_UNAVAILABLE", map[string]string{"request_id": c.GetString("operating_ledger_request_id")})
		return
	}
	response.Success(c, gin.H{"request_id": c.GetString("operating_ledger_request_id"), "estimated_upstream_cost": report})
}

// Production wiring owns the worker lifetime. The ordinary constructor remains
// side-effect free for route fixtures and callers that only need HTTP handlers.
func ProvideOperatingLedgerHandler(db *sql.DB) *OperatingLedgerHandler {
	h := NewOperatingLedgerHandler(db)
	if db != nil {
		stopRuntime := h.store.StartRuntimeWorker()
		stopMonthly := h.store.StartMonthlyWorker()
		h.stopWorker = func() { stopMonthly(); stopRuntime() }
	}
	return h
}
func (h *OperatingLedgerHandler) Stop() {
	if h != nil && h.stopWorker != nil {
		h.stopWorker()
	}
}

// A route grant for operation lookup does not imply code delivery permission.
func ledgerHasGrant(c *gin.Context, permission string) bool {
	p := adminaccess.FromContext(c.Request.Context())
	return p == nil || p.Policy.FullAccess || slices.Contains(p.Policy.GlobalPermissions, permission)
}
func ledgerBatchGrants(c *gin.Context) bool {
	return ledgerHasGrant(c, "ledger:batches") && ledgerHasGrant(c, "ledger:sales") && ledgerHasGrant(c, "ledger:code_delivery")
}
func requireLedgerBatchGrants(c *gin.Context) bool {
	if ledgerBatchGrants(c) {
		return true
	}
	response.ErrorWithDetails(c, http.StatusForbidden, "Batch issuance requires batches, sales and code delivery grants", "LEDGER_BATCH_FORBIDDEN", nil)
	return false
}
