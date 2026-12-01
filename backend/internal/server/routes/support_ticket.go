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
	}
	tickets.GET("/:id", h.Detail(staff))
	tickets.GET("/:id/attachments/:attachmentId", h.Attachment(staff))
	tickets.POST("/:id/messages", h.Reply(staff))
	tickets.POST("/:id/close", h.Close(staff))
}
