package handler

import (
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const ticketReadPermission = "tickets.read"

type SupportTicketHandler struct {
	tickets  service.SupportTicketRepository
	ai       *service.SupportTicketAI
	settings *service.SettingService
}

func NewSupportTicketHandler(tickets service.SupportTicketRepository, ai *service.SupportTicketAI, settings *service.SettingService) *SupportTicketHandler {
	return &SupportTicketHandler{tickets: tickets, ai: ai, settings: settings}
}

func (h *SupportTicketHandler) List(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := supportTicketActor(c, staff, ticketReadPermission)
		if !ok {
			return
		}
		status := c.Query("status")
		switch status {
		case "", service.SupportTicketOpen, service.SupportTicketAnswered, service.SupportTicketClosed:
		default:
			response.BadRequest(c, "Unknown ticket status")
			return
		}
		route := c.Query("route")
		if route != "" && !staff {
			response.BadRequest(c, "Routing filters are for staff only")
			return
		}
		switch route {
		case "", "billing", "engineering", "pending", "failed":
		default:
			response.BadRequest(c, "Unknown ticket route")
			return
		}
		page, pageSize := response.ParsePagination(c)
		pageSize = min(pageSize, 100)
		items, total, err := h.tickets.List(c.Request.Context(), actor, status, route, int64(page-1)*int64(pageSize), pageSize)
		if !response.ErrorFrom(c, err) {
			response.Paginated(c, items, total, page, pageSize)
		}
	}
}

func (h *SupportTicketHandler) Create(c *gin.Context) {
	actor, ok := supportTicketActor(c, false, "")
	if !ok {
		return
	}
	var input service.NewSupportTicket
	if !bindSupportTicketInput(c, &input, true) {
		return
	}
	input.Subject = strings.TrimSpace(input.Subject)
	input.RequestID = strings.TrimSpace(input.RequestID)
	switch {
	case !validTicketText(input.Subject, 1, 160):
		response.BadRequest(c, "Enter a subject of 1–160 characters")
	case !validTicketText(input.RequestID, 0, 128):
		response.BadRequest(c, "Request ID must be at most 128 characters")
	default:
		input.UseRouting = input.UseRouting && h.ai.RoutingAvailable(c.Request.Context())
		input.UseAI = input.UseAI && h.ai.Available(c.Request.Context())
		detail, err := h.tickets.Create(c.Request.Context(), actor.UserID, input)
		if !response.ErrorFrom(c, err) {
			response.Created(c, detail)
		}
	}
}

func (h *SupportTicketHandler) Detail(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, id, ok := supportTicketTarget(c, staff, ticketReadPermission)
		if !ok {
			return
		}
		// Human browser reads (user JWT or admin JWT) mark the ticket as read;
		// scripted admin API key reads do not suppress email notifications.
		actor.RecordRead = !staff || c.GetString("auth_method") == service.AuditAuthMethodJWT
		detail, err := h.tickets.Get(c.Request.Context(), actor, id)
		if !response.ErrorFrom(c, err) {
			response.Success(c, detail)
		}
	}
}

func (h *SupportTicketHandler) Reply(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, id, ok := supportTicketTarget(c, staff, "tickets.reply")
		if !ok {
			return
		}
		var input service.NewSupportTicket
		if !bindSupportTicketInput(c, &input, false) {
			return
		}
		detail, err := h.tickets.Reply(c.Request.Context(), actor, id, input.NewSupportTicketMessage)
		respondTicketMutation(c, detail, err)
	}
}

func (h *SupportTicketHandler) Attachment(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ticketID, ok := supportTicketTarget(c, staff, ticketReadPermission)
		if !ok {
			return
		}
		attachmentID, err := strconv.ParseInt(c.Param("attachmentId"), 10, 64)
		if err != nil || attachmentID <= 0 {
			response.BadRequest(c, "Invalid ticket image ID")
			return
		}
		image, err := h.tickets.GetAttachment(c.Request.Context(), actor, ticketID, attachmentID)
		if response.ErrorFrom(c, err) {
			return
		}
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
		c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": image.FileName}))
		c.Header("Content-Length", strconv.Itoa(len(image.Data)))
		c.Data(http.StatusOK, image.ContentType, image.Data)
	}
}

func (h *SupportTicketHandler) Close(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, id, ok := supportTicketTarget(c, staff, "tickets.close")
		if !ok {
			return
		}
		detail, err := h.tickets.Close(c.Request.Context(), actor, id)
		respondTicketMutation(c, detail, err)
	}
}

func (h *SupportTicketHandler) GetEmailSettings(c *gin.Context) {
	if _, ok := supportTicketActor(c, true, ""); !ok {
		return
	}
	if h.settings == nil {
		response.Error(c, http.StatusServiceUnavailable, "Settings service is unavailable")
		return
	}
	settings, err := h.settings.GetSupportTicketEmailSettings(c.Request.Context())
	if !response.ErrorFrom(c, err) {
		response.Success(c, settings)
	}
}

func (h *SupportTicketHandler) UpdateEmailSettings(c *gin.Context) {
	if _, ok := supportTicketActor(c, true, ""); !ok {
		return
	}
	if h.settings == nil {
		response.Error(c, http.StatusServiceUnavailable, "Settings service is unavailable")
		return
	}
	var input service.SupportTicketEmailSettings
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid ticket email settings payload")
		return
	}
	settings, err := h.settings.UpdateSupportTicketEmailSettings(c.Request.Context(), input)
	if !response.ErrorFrom(c, err) {
		response.Success(c, settings)
	}
}

func respondTicketMutation(c *gin.Context, detail *service.SupportTicketDetail, err error) {
	if response.ErrorFrom(c, err) {
		return
	}
	// 写入权限不包含读取历史对话、用户资料和附件的权限。
	if key := adminaccess.RestrictedFromContext(c.Request.Context()); key != nil && !slices.Contains(key.Policy.GlobalPermissions, ticketReadPermission) {
		response.Success(c, gin.H{"id": detail.Ticket.ID})
		return
	}
	response.Success(c, detail)
}

// 空权限保留管理员登录限制，包括转人工和 AI 设置。旧版单密钥没有授权主体。
func supportTicketActor(c *gin.Context, staff bool, keyPermission string) (service.SupportTicketActor, bool) {
	c.Header("Cache-Control", "private, no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Sign in to access support tickets")
		return service.SupportTicketActor{}, false
	}
	if staff && c.GetString("auth_method") != service.AuditAuthMethodJWT {
		key := adminaccess.FromContext(c.Request.Context())
		if keyPermission == "" || c.GetString("auth_method") != service.AuditAuthMethodAdminAPIKey || key == nil ||
			(!key.Policy.FullAccess && !slices.Contains(key.Policy.GlobalPermissions, keyPermission)) {
			response.Forbidden(c, "Administrator login or a permitted admin key is required")
			return service.SupportTicketActor{}, false
		}
	}
	return service.SupportTicketActor{UserID: subject.UserID, Staff: staff}, true
}

func supportTicketTarget(c *gin.Context, staff bool, keyPermission string) (service.SupportTicketActor, int64, bool) {
	actor, ok := supportTicketActor(c, staff, keyPermission)
	if !ok {
		return actor, 0, false
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid ticket ID")
		return actor, 0, false
	}
	return actor, id, true
}

func validTicketText(value string, minimum, maximum int) bool {
	length := utf8.RuneCountInString(value)
	return length >= minimum && length <= maximum && utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func (h *SupportTicketHandler) AIAvailability(c *gin.Context) {
	if _, ok := supportTicketActor(c, false, ""); !ok {
		return
	}
	response.Success(c, gin.H{"enabled": h.ai.Available(c.Request.Context()), "routing_enabled": h.ai.RoutingAvailable(c.Request.Context())})
}

func (h *SupportTicketHandler) AISettings(routing bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := supportTicketActor(c, true, ""); !ok {
			return
		}
		read := h.ai.Settings
		if routing {
			read = h.ai.RoutingSettings
		}
		settings, err := read(c.Request.Context())
		if !response.ErrorFrom(c, err) {
			response.Success(c, settings)
		}
	}
}

func (h *SupportTicketHandler) ConfigureAI(test, routing bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := supportTicketActor(c, true, ""); !ok {
			return
		}
		var input service.TicketAISettingsInput
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		if err := c.ShouldBindJSON(&input); err != nil {
			response.BadRequest(c, "Invalid AI settings")
			return
		}
		if test && routing {
			result, err := h.ai.TestRouting(c.Request.Context(), input)
			if !response.ErrorFrom(c, err) {
				response.Success(c, result)
			}
			return
		}
		if test {
			if !response.ErrorFrom(c, h.ai.Test(c.Request.Context(), input)) {
				response.Success(c, gin.H{"ok": true})
			}
			return
		}
		save := h.ai.Save
		if routing {
			save = h.ai.SaveRouting
		}
		settings, err := save(c.Request.Context(), input)
		if !response.ErrorFrom(c, err) {
			response.Success(c, settings)
		}
	}
}

func (h *SupportTicketHandler) Handoff(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, id, ok := supportTicketTarget(c, staff, "")
		if !ok {
			return
		}
		detail, err := h.tickets.Handoff(c.Request.Context(), actor, id)
		if !response.ErrorFrom(c, err) {
			response.Success(c, detail)
		}
	}
}
