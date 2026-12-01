package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *GroupHandler) allowGroupTranslation(c *gin.Context) bool {
	if c.GetString("auth_method") != service.AuditAuthMethodJWT {
		response.Error(c, http.StatusForbidden, "Group translation requires an administrator session")
		return false
	}
	if h.translationService == nil {
		response.Error(c, http.StatusServiceUnavailable, "Group translation is unavailable")
		return false
	}
	return true
}

func (h *GroupHandler) GetTranslationSettings(c *gin.Context) {
	if !h.allowGroupTranslation(c) {
		return
	}
	settings, err := h.translationService.GetSettings(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, settings)
	}
}

func (h *GroupHandler) UpdateTranslationSettings(c *gin.Context) {
	if !h.allowGroupTranslation(c) {
		return
	}
	var input service.GroupTranslationSettingsInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid group translation settings")
		return
	}
	settings, err := h.translationService.UpdateSettings(c.Request.Context(), input)
	if !response.ErrorFrom(c, err) {
		response.Success(c, settings)
	}
}

func (h *GroupHandler) TranslateGroupText(c *gin.Context) {
	if !h.allowGroupTranslation(c) {
		return
	}
	var input service.GroupTranslationInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid group translation input")
		return
	}
	translations, err := h.translationService.Translate(c.Request.Context(), input)
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"i18n": translations})
	}
}
