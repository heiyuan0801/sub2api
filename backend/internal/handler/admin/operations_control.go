package admin

import (
	"context"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *ChannelHandler) Controls(c *gin.Context) {
	data, err := h.operations.Controls(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, data)
	}
}
func (h *ChannelHandler) SetControl(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		var req service.ControlRequest
		if c.ShouldBindJSON(&req) != nil {
			response.BadRequest(c, "Invalid rule")
			return
		}
		err := h.operations.SetControl(c.Request.Context(), kind, req, h.accountRepo)
		if !response.ErrorFrom(c, err) {
			response.Success(c, gin.H{"saved": true})
		}
	}
}

func (h *ChannelHandler) OutputReviews(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	data, err := h.operations.OutputReviews(ctx)
	if !response.ErrorFrom(c, err) {
		response.Success(c, data)
	}
}
func (h *ChannelHandler) Correction(apply bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		sub, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok || sub.UserID <= 0 || c.GetString("auth_method") != "jwt" {
			response.Error(c, 403, "Administrator session required")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		var req service.CorrectionRequest
		if c.ShouldBindJSON(&req) != nil {
			response.BadRequest(c, "Invalid adjustment")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
		defer cancel()
		plan, err := h.operations.CorrectPrices(ctx, sub.UserID, req, apply)
		if response.ErrorFrom(c, err) {
			return
		}
		if plan.Applied {
			finalize, stop := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer stop()
			var last int64
			for _, row := range plan.Lines {
				if row.UserID != last {
					_ = h.opsBilling.InvalidateUserBalance(finalize, row.UserID)
					h.opsKeys.InvalidateAuthCacheByUserID(finalize, row.UserID)
					last = row.UserID
				}
			}
		}
		response.Success(c, plan)
	}
}
func (h *ChannelHandler) Corrections(c *gin.Context) {
	data, err := h.operations.Corrections(c.Request.Context(), 0)
	if !response.ErrorFrom(c, err) {
		response.Success(c, data)
	}
}
