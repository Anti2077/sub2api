package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func registerOperatingLedgerRoutes(admin *gin.RouterGroup, h *handler.Handlers) {
	if h.Admin.OperatingLedger == nil {
		return
	}
	ledger := admin.Group("/operating-ledger")
	ledger.GET("/capabilities", h.Admin.OperatingLedger.Capabilities)
	ledger.GET("/summary", h.Admin.OperatingLedger.Summary)
}
