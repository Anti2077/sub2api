package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/operatingledger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
)

func ledgerActor(c *gin.Context) string {
	subject, _ := middleware.GetAuthSubjectFromContext(c)
	actor := "user:" + strconv.FormatInt(subject.UserID, 10)
	if p := adminaccess.FromContext(c.Request.Context()); p != nil {
		actor += "/key:" + p.KeyID
	}
	return actor
}
func ledgerDecode(c *gin.Context, out any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128*1024)
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return e
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return errors.New("single JSON object required")
	}
	return nil
}
func ledgerFailure(c *gin.Context, e error) {
	var pe *pq.Error
	if errors.As(e, &pe) && pe.Code == "23505" {
		response.ErrorWithDetails(c, 409, "Ledger identity already recorded", "LEDGER_DUPLICATE_IDENTITY", map[string]string{"request_id": c.GetString("operating_ledger_request_id")})
		return
	}
	var le *operatingledger.Error
	if errors.As(e, &le) {
		metadata := map[string]string{"request_id": c.GetString("operating_ledger_request_id"), "field": le.Field}
		if le.Code == "LEDGER_REPORT_PENDING" || le.Code == "LEDGER_REPORT_TIMEOUT" {
			metadata["retryable"] = "true"
			c.Header("Retry-After", "5")
		}
		if le.Code == "LEDGER_REPORT_PENDING" {
			response.ErrorWithDetails(c, http.StatusAccepted, le.Message, le.Code, metadata)
			return
		}
		response.ErrorWithDetails(c, le.Status, le.Message, le.Code, metadata)
		return
	}
	response.ErrorWithDetails(c, 503, "Ledger operation unavailable; query operation before retrying", "LEDGER_UNAVAILABLE", map[string]string{"request_id": c.GetString("operating_ledger_request_id"), "retryable": "true"})
}
func ledgerSuccess(c *gin.Context, data any) {
	response.Success(c, gin.H{"request_id": c.GetString("operating_ledger_request_id"), "result": data})
}
func (h *OperatingLedgerHandler) PreviewOperation(op string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !operatingLedgerAccess(c) {
			return
		}
		if !h.store.Available() {
			ledgerFailure(c, errors.New("ledger unavailable"))
			return
		}
		if op == "redeem-batches" && !requireLedgerBatchGrants(c) {
			return
		}
		var p operatingledger.Payload
		if ledgerDecode(c, &p) != nil {
			response.ErrorWithDetails(c, 400, "Invalid command JSON", "LEDGER_INVALID_INPUT", nil)
			return
		}
		if id := c.Param("id"); id != "" {
			if p.TargetID != "" && p.TargetID != id {
				response.BadRequest(c, "target_id mismatch")
				return
			}
			p.TargetID = id
		}
		r, e := h.store.Preview(c.Request.Context(), ledgerActor(c), op, p)
		if e != nil {
			ledgerFailure(c, e)
			return
		}
		ledgerSuccess(c, r)
	}
}
func (h *OperatingLedgerHandler) CommitOperation(op string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !operatingLedgerAccess(c) {
			return
		}
		if !h.store.Available() {
			ledgerFailure(c, errors.New("ledger unavailable"))
			return
		}
		if op == "redeem-batches" && !requireLedgerBatchGrants(c) {
			return
		}
		var p operatingledger.CommitInput
		if ledgerDecode(c, &p) != nil {
			response.ErrorWithDetails(c, 400, "Invalid commit JSON", "LEDGER_INVALID_INPUT", nil)
			return
		}
		r, e := h.store.CommitTarget(c.Request.Context(), ledgerActor(c), op, p, c.Param("id"))
		if e != nil {
			ledgerFailure(c, e)
			return
		}
		if op == "redeem-batches" {
			delivery, err := h.store.DeliverBatch(c.Request.Context(), ledgerActor(c), p.IdempotencyKey)
			if err != nil {
				ledgerFailure(c, err)
				return
			}
			ledgerSuccess(c, delivery)
			return
		}
		ledgerSuccess(c, r)
	}
}
func (h *OperatingLedgerHandler) Operation(c *gin.Context) {
	if !operatingLedgerAccess(c) {
		return
	}
	if !h.store.Available() {
		ledgerFailure(c, errors.New("ledger unavailable"))
		return
	}
	op := c.Query("operation")
	if !ledgerOperationPermission(c, op) {
		return
	}
	if op == "redeem-batches" {
		if !requireLedgerBatchGrants(c) {
			return
		}
		r, e := h.store.DeliverBatch(c.Request.Context(), ledgerActor(c), c.Param("key"))
		if e != nil {
			ledgerFailure(c, e)
			return
		}
		ledgerSuccess(c, r)
		return
	}
	r, e := h.store.Operation(c.Request.Context(), ledgerActor(c), op, c.Param("key"))
	if e != nil {
		ledgerFailure(c, e)
		return
	}
	ledgerSuccess(c, r)
}

// Result lookup rechecks the original write permission; read-only accounting
// access never permits replay of another operation's result.
func ledgerOperationPermission(c *gin.Context, op string) bool {
	routes := map[string]string{"subscription-settlements": "/subscription-settlements", "subscription-refunds": "/subscription-refunds", "subscription-refund-reversals": "/subscription-refund-reversals", "financial-cutover": "/financial-cutover", "runtime": "/runtime", "sale-amendments": "/sale-amendments", "redeem-batches": "/redeem-batches", "sales": "/sales", "expenses": "/expenses", "expense-reversals": "/expenses/:id/reversals", "expense-payments": "/expenses/:id/payments", "adjustments": "/adjustments", "procurements": "/procurements", "income-evidence": "/income-evidence", "cost-evidence": "/cost-evidence", "request-cost-evidence": "/request-cost-evidence"}
	path, ok := routes[op]
	if !ok {
		response.BadRequest(c, "operation required")
		return false
	}
	if p := adminaccess.FromContext(c.Request.Context()); p != nil && !adminaccess.RouteAllowed(p.Policy, "POST", "/api/v1/admin/operating-ledger"+path) {
		response.Forbidden(c, "Original ledger permission required")
		return false
	}
	return true
}
func (h *OperatingLedgerHandler) LedgerList(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !operatingLedgerAccess(c) {
			return
		}
		if !h.store.Available() {
			ledgerFailure(c, errors.New("ledger unavailable"))
			return
		}
		if len(c.Query("cursor")) > 1000 {
			response.BadRequest(c, "invalid cursor")
			return
		}
		r, e := h.store.List(c.Request.Context(), ledgerActor(c), kind, c.Query("target_type"), c.Query("target_id"), c.Query("cursor"))
		if e != nil {
			ledgerFailure(c, e)
			return
		}
		ledgerSuccess(c, r)
	}
}
func (h *OperatingLedgerHandler) ShadowProcess(c *gin.Context) {
	if !operatingLedgerAccess(c) {
		return
	}
	if !h.store.Available() {
		ledgerFailure(c, errors.New("ledger unavailable"))
		return
	}
	n, e := h.store.ProcessPending(c.Request.Context(), 50)
	if e != nil {
		ledgerFailure(c, e)
		return
	}
	ledgerSuccess(c, gin.H{"processed_events": strconv.Itoa(n), "policy": "shadow_fifo_v1", "production_cutover": false})
}
func (h *OperatingLedgerHandler) Monthly(c *gin.Context) {
	if !operatingLedgerAccess(c) {
		return
	}
	if !h.store.Available() {
		ledgerFailure(c, errors.New("ledger unavailable"))
		return
	}
	p, e := operatingledger.ParsePeriod(c.Query("from"), c.Query("to"), c.Query("timezone"))
	if e != nil {
		response.BadRequest(c, "Invalid report period")
		return
	}
	var r *operatingledger.MonthlyReport
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	started := time.Now()
	if version := c.Query("version"); version != "" {
		r, e = h.store.StoredReport(ctx, version, p)
	} else {
		r, e = h.store.Monthly(ctx, p)
	}
	operatingledger.LogReadStage(c.GetString("operating_ledger_request_id"), "monthly_read", started, e)
	if e != nil {
		ledgerFailure(c, e)
		return
	}
	// The full breakdown is frozen with the report, but served through its
	// bounded, version-bound endpoint instead of bloating the monthly response.
	r.FinancialEntries = nil
	ledgerSuccess(c, r)
}
func (h *OperatingLedgerHandler) Allocations(c *gin.Context) {
	if !operatingLedgerAccess(c) {
		return
	}
	if !h.store.Available() {
		ledgerFailure(c, errors.New("ledger unavailable"))
		return
	}
	r, e := h.store.List(c.Request.Context(), ledgerActor(c), "allocations", "event", c.Param("event_id"), c.Query("cursor"))
	if e != nil {
		ledgerFailure(c, e)
		return
	}
	ledgerSuccess(c, r)
}

func (h *OperatingLedgerHandler) FinancialEntries(c *gin.Context) {
	if !operatingLedgerAccess(c) {
		return
	}
	if !h.store.Available() {
		ledgerFailure(c, errors.New("ledger unavailable"))
		return
	}
	if len(c.Query("cursor")) > 1000 {
		response.BadRequest(c, "invalid cursor")
		return
	}
	r, e := h.store.FinancialEntries(c.Request.Context(), c.Query("version"), c.Query("metric"), c.Query("cursor"))
	if e != nil {
		ledgerFailure(c, e)
		return
	}
	ledgerSuccess(c, r)
}

func (h *OperatingLedgerHandler) Runtime(c *gin.Context) {
	if !operatingLedgerAccess(c) {
		return
	}
	r, e := h.store.Runtime(c.Request.Context())
	if e != nil {
		ledgerFailure(c, e)
		return
	}
	ledgerSuccess(c, r)
}
