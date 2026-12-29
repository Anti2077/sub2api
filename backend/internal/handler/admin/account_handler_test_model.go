package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// GetTestModel resolves the selected probe locally. It neither discovers
// upstream models nor runs a probe or changes account state.
// GET /api/v1/admin/accounts/:id/test-model?model_id=...
func (h *AccountHandler) GetTestModel(c *gin.Context) {
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "Invalid account ID")
		return
	}
	account, err := h.adminService.GetAccount(c.Request.Context(), accountID)
	if err != nil {
		response.NotFound(c, "Account not found")
		return
	}
	if h.accountTestService == nil {
		response.InternalError(c, "Account test service is not configured")
		return
	}
	model, err := h.accountTestService.DescribeAccountTestModel(c.Request.Context(), account, c.Query("model_id"))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, model)
}
