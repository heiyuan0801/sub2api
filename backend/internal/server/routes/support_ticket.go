package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func registerSupportTicketRoutes(group *gin.RouterGroup, h *handler.SupportTicketHandler, staff bool) {
	if h == nil {
		return
	}
	tickets := group.Group("/support/tickets")
	tickets.GET("", h.List(staff))
	if !staff {
		tickets.POST("", h.Create)
		tickets.GET("/ai", h.AIAvailability)
	} else {
		tickets.GET("/ai", h.AISettings(false))
		tickets.PUT("/ai", h.ConfigureAI(false, false))
		tickets.POST("/ai/test", h.ConfigureAI(true, false))
		tickets.GET("/ai/routing", h.AISettings(true))
		tickets.PUT("/ai/routing", h.ConfigureAI(false, true))
		tickets.POST("/ai/routing/test", h.ConfigureAI(true, true))
		tickets.GET("/email-settings", h.GetEmailSettings)
		tickets.PUT("/email-settings", h.UpdateEmailSettings)
	}
	tickets.GET("/:id", h.Detail(staff))
	tickets.GET("/:id/attachments/:attachmentId", h.Attachment(staff))
	tickets.POST("/:id/messages", h.Reply(staff))
	tickets.POST("/:id/handoff", h.Handoff(staff))
	tickets.POST("/:id/close", h.Close(staff))
}
