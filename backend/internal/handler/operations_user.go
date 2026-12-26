package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func (h *UserHandler) MyCorrections(c *gin.Context) {
	sub, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || sub.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	data, err := h.operations.Corrections(c.Request.Context(), sub.UserID)
	c.Header("Cache-Control", "private, no-store")
	if !response.ErrorFrom(c, err) {
		response.Success(c, data)
	}
}
func (h *UserHandler) Traffic(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		sub, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok || sub.UserID <= 0 {
			response.Unauthorized(c, "User not authenticated")
			return
		}
		uid := sub.UserID
		if admin {
			uid = 0
		}
		c.Header("Cache-Control", "private, no-store")
		response.Success(c, middleware.TrafficRows(uid))
	}
}
