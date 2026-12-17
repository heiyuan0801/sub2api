package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"time"
)

func (h *RewardActivityHandler) AnnualStatus(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	cfg, err := h.service.Annual().AnnualSettings(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	now := time.Now()
	if !cfg.Enabled || !now.Before(cfg.Closes) {
		response.Success(c, gin.H{"enabled": false})
		return
	}
	response.Success(c, gin.H{"enabled": true, "entry": cfg.Entry, "year": cfg.Year, "headline": cfg.Headline, "opens": cfg.Opens, "now": now, "open": cfg.Open(now)})
}
func (h *RewardActivityHandler) AnnualPoster(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	v, err := h.service.Annual().AnnualPublic(c.Request.Context(), c.Param("token"))
	if !response.ErrorFrom(c, err) {
		response.Success(c, v)
	}
}
func (h *RewardActivityHandler) MyAnnual(c *gin.Context)      { h.annualStory(c, false) }
func (h *RewardActivityHandler) PreviewAnnual(c *gin.Context) { h.annualStory(c, true) }
func (h *RewardActivityHandler) annualStory(c *gin.Context, preview bool) {
	c.Header("Cache-Control", "private, no-store")
	user, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	ctx := c.Request.Context()
	cfg, err := h.service.Annual().AnnualSettings(ctx)
	if response.ErrorFrom(c, err) {
		return
	}
	v, err := h.service.Annual().AnnualRead(ctx, user.UserID, preview)
	if response.ErrorFrom(c, err) {
		return
	}
	if cfg.Year != v.Year {
		response.ErrorFrom(c, service.ErrAnnualConflict)
		return
	}
	cfg.Budget = 0
	cfg.Rules = nil
	cfg.Notify = false
	response.Success(c, gin.H{"config": cfg, "report": v})
}
func (h *RewardActivityHandler) AnnualAction(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	user, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	var a struct {
		Kind string `json:"kind" binding:"required,oneof=finish share revoke view poster active"`
		Year int    `json:"year" binding:"min=2026,max=2100"`
	}
	if c.ShouldBindJSON(&a) != nil {
		response.BadRequest(c, "无效的年报操作")
		return
	}
	key, err := h.service.ApplyAnnualAction(c.Request.Context(), user.UserID, a.Year, a.Kind)
	if !response.ErrorFrom(c, err) {
		response.Success(c, gin.H{"share_id": key})
	}
}
func (h *RewardActivityHandler) AnnualAdmin(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	v, err := h.service.Annual().AnnualManage(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, v)
	}
}
func (h *RewardActivityHandler) SaveAnnual(c *gin.Context) {
	user, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	var cfg service.AnnualConfig
	if c.ShouldBindJSON(&cfg) != nil {
		response.BadRequest(c, "请检查年报配置")
		return
	}
	if !response.ErrorFrom(c, h.service.Annual().AnnualSave(c.Request.Context(), cfg, user.UserID, c.Query("rebuild") == "1")) {
		h.AnnualAdmin(c)
	}
}
