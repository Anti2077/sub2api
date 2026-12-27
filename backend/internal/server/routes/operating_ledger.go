package routes

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func registerOperatingLedgerRoutes(admin *gin.RouterGroup, h *handler.Handlers) {
	if h.Admin.OperatingLedger == nil {
		return
	}
	ledger := admin.Group("/operating-ledger")
	ledger.Use(func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	ledger.GET("/runtime", h.Admin.OperatingLedger.Runtime)
	ledger.GET("/capabilities", h.Admin.OperatingLedger.Capabilities)
	ledger.GET("/summary", h.Admin.OperatingLedger.Summary)
	ledger.GET("/estimated-costs", h.Admin.OperatingLedger.EstimatedCosts)
	ledger.GET("/requests/:event_id/allocations", h.Admin.OperatingLedger.Allocations)
	ledger.GET("/codes", h.Admin.OperatingLedger.LedgerList("codes"))
	ledger.GET("/monthly", h.Admin.OperatingLedger.Monthly)
	ledger.GET("/financial-entries", h.Admin.OperatingLedger.FinancialEntries)
	ledger.GET("/operations/:key", h.Admin.OperatingLedger.Operation)
	ledger.GET("/audit", h.Admin.OperatingLedger.LedgerList("audit"))
	ledger.GET("/lots", h.Admin.OperatingLedger.LedgerList("lots"))
	ledger.GET("/pending", h.Admin.OperatingLedger.LedgerList("pending"))
	ledger.GET("/sales", h.Admin.OperatingLedger.LedgerList("sales"))
	ledger.GET("/expenses", h.Admin.OperatingLedger.LedgerList("expenses"))
	ledger.GET("/redeem-batches", h.Admin.OperatingLedger.LedgerList("redeem-batches"))
	for _, kind := range []string{"subscription-settlements", "subscription-refunds", "financial-cutover", "request-cost-evidence", "request-cost-journal", "request-facts", "payment-receipts", "payment-states", "sale-amendments", "consideration-journal", "evidence-journal", "consumption", "procurements", "income-evidence", "cost-evidence"} {
		ledger.GET("/"+kind, h.Admin.OperatingLedger.LedgerList(kind))
	}
	ledger.POST("/shadow/process", h.Admin.OperatingLedger.ShadowProcess)
	for _, op := range []string{"subscription-settlements", "subscription-refunds", "subscription-refund-reversals", "financial-cutover", "runtime", "redeem-batches", "sales", "sale-amendments", "expenses", "adjustments", "procurements", "income-evidence", "cost-evidence", "request-cost-evidence"} {
		ledger.POST("/"+op+"/preview", h.Admin.OperatingLedger.PreviewOperation(op))
		ledger.POST("/"+op, h.Admin.OperatingLedger.CommitOperation(op))
	}
	ledger.POST("/expenses/:id/reversals/preview", h.Admin.OperatingLedger.PreviewOperation("expense-reversals"))
	ledger.POST("/expenses/:id/reversals", h.Admin.OperatingLedger.CommitOperation("expense-reversals"))
	ledger.POST("/expenses/:id/payments/preview", h.Admin.OperatingLedger.PreviewOperation("expense-payments"))
	ledger.POST("/expenses/:id/payments", h.Admin.OperatingLedger.CommitOperation("expense-payments"))

}
