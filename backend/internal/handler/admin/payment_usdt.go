package admin

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/cryptopayhost"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func directOperator(c *gin.Context) bool {
	c.Header("Cache-Control", "private, no-store")
	role, ok := middleware.GetUserRoleFromContext(c)
	if !ok || role != service.RoleAdmin || c.GetString("auth_method") != "jwt" {
		response.Error(c, 403, "Admin session required")
		return false
	}
	return true
}

func (h *PaymentHandler) USDTReport(c *gin.Context) {
	if !directOperator(c) {
		return
	}
	rt := h.paymentService.DirectAdmin()
	if rt == nil {
		response.Success(c, gin.H{"configured": false})
		return
	}
	report, err := rt.Report(c.Request.Context())
	if err != nil {
		response.Error(c, 503, "USDT status unavailable")
		return
	}
	response.Success(c, gin.H{"configured": true, "report": report})
}

func (h *PaymentHandler) USDTReconcile(c *gin.Context) {
	if !directOperator(c) {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	rt := h.paymentService.DirectAdmin()
	if err != nil || id <= 0 || rt == nil {
		response.BadRequest(c, "Invalid sweep")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	result, err := rt.Engine.ReconcileSweep(ctx, id)
	if err != nil || result == nil {
		response.Error(c, 409, "Unable to reconcile this sweep")
		return
	}
	response.Success(c, gin.H{"action": result.Action, "status": result.Status})
}
func (h *PaymentHandler) USDTSave(c *gin.Context) {
	if !directOperator(c) {
		return
	}
	rt := h.paymentService.DirectAdmin()
	if rt == nil {
		response.Error(c, 503, "USDT wallet unavailable")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var req cryptopayhost.Policy
	if c.ShouldBindJSON(&req) != nil {
		response.BadRequest(c, "Invalid deposit settings")
		return
	}
	if err := rt.Save(c.Request.Context(), req); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"saved": true})
}
