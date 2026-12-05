package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func RegisterInvoiceRoutes(
	v1 *gin.RouterGroup,
	h *handler.InvoiceHandler,
	jwt middleware.JWTAuthMiddleware,
	admin middleware.AdminAuthMiddleware,
	audit middleware.AuditLogMiddleware,
	stepUp middleware.StepUpAuthMiddleware,
	settings *service.SettingService,
	limits *middleware.PanelRateLimiter,
) {
	if h == nil {
		return
	}
	user := v1.Group("/payment/invoices", gin.HandlerFunc(jwt), middleware.BackendModeUserGuard(settings), limits.Global())
	user.GET("/availability", h.Availability)
	user.GET("/options", h.Options)
	user.POST("/eligibility", h.Eligibility)
	user.POST("/preview", h.Preview)
	user.POST("", h.Create)
	user.GET("", h.ListUser)
	user.GET("/:id", h.GetUser)
	user.POST("/:id/sync", limits.Heavy(), h.SyncUser)
	user.GET("/:id/download", h.DownloadUser)

	management := v1.Group("/admin/payment/invoices", gin.HandlerFunc(admin), limits.Global(), gin.HandlerFunc(audit), middleware.AdminComplianceGuard(settings))
	verify := gin.HandlerFunc(stepUp)
	management.GET("", h.ListAdmin)
	management.GET("/summary", h.Summary)
	management.GET("/config", h.GetConfig)
	management.PUT("/config", verify, h.UpdateConfig)
	management.POST("/config/test", h.TestConnection)
	management.PUT("/config/webhook", verify, h.SaveWebhook)
	management.POST("/config/webhook/test", verify, h.TestWebhook)
	management.GET("/:id", h.GetAdmin)
	management.POST("/:id/approve", verify, h.Approve)
	management.POST("/:id/retry-submission", verify, h.RetrySubmission)
	management.POST("/:id/reject", verify, h.Reject)
	management.POST("/:id/sync", h.SyncAdmin)
	management.POST("/:id/cancel", verify, h.Cancel)
	management.GET("/:id/download", h.DownloadAdmin)

	v1.POST("/payment/webhook/invoice", h.Webhook)
}
