package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *PaymentHandler) ListStripeDisputes(c *gin.Context) {
	page, size := response.ParsePagination(c)
	filter := service.StripeDisputeFilter{Status: c.Query("status"), MatchStatus: c.Query("match_status")}
	if filter.MatchStatus != "" && filter.MatchStatus != "matched" && filter.MatchStatus != "unmatched" {
		response.BadRequest(c, "Invalid match_status filter")
		return
	}
	if value := c.Query("restricted"); value != "" {
		restricted, err := strconv.ParseBool(value)
		if err != nil {
			response.BadRequest(c, "Invalid restricted filter")
			return
		}
		filter.Restricted = &restricted
	}
	items, total, err := h.paymentService.ListStripeDisputes(c.Request.Context(), page, size, filter)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, total, page, size)
}

func (h *PaymentHandler) GetStripeDispute(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	dispute, err := h.paymentService.StripeDisputeDetail(c.Request.Context(), id)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, dispute)
}

func (h *PaymentHandler) ResolveStripeDispute(c *gin.Context) {
	id, ok := parseIDParam(c, "id")
	if !ok {
		return
	}
	actor, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "Administrator identity is required")
		return
	}
	var req struct {
		Action string `json:"action" binding:"required"`
		Reason string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Action and reason are required")
		return
	}
	dispute, err := h.paymentService.ResolveStripeDispute(c.Request.Context(), id, actor.UserID, req.Action, req.Reason)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, dispute)
}

func (h *PaymentHandler) ListStripePaymentExceptions(c *gin.Context) {
	page, size := response.ParsePagination(c)
	var orderID int64
	if rawID := c.Query("order_id"); rawID != "" {
		var err error
		orderID, err = strconv.ParseInt(rawID, 10, 64)
		if err != nil || orderID <= 0 {
			response.BadRequest(c, "Invalid order_id filter")
			return
		}
	}
	items, total, err := h.paymentService.ListStripePaymentExceptions(c.Request.Context(), page, size, c.Query("reason"), orderID)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Paginated(c, items, total, page, size)
}
