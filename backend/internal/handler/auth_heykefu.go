package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

// GetHeyKefuIdentity handles GET /api/v1/user/heykefu/identity.
func (h *AuthHandler) GetHeyKefuIdentity(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	ctx := c.Request.Context()
	user, err := h.userService.GetByID(ctx, subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	identity, err := h.settingSvc.HeyKefuIdentity(ctx, user)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, identity)
}
