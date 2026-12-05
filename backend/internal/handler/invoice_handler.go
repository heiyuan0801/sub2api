package handler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type InvoiceHandler struct {
	invoices *service.InvoiceService
	settings *service.InvoiceSettingsService
}

func NewInvoiceHandler(invoices *service.InvoiceService, settings *service.InvoiceSettingsService) *InvoiceHandler {
	return &InvoiceHandler{invoices: invoices, settings: settings}
}

func invoiceUserID(c *gin.Context) (int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Authentication required")
		return 0, false
	}
	return subject.UserID, true
}

func invoiceID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid invoice ID")
		return 0, false
	}
	return id, true
}

func invoiceResponse(c *gin.Context, data any, err error) {
	if !response.ErrorFrom(c, err) {
		response.Success(c, data)
	}
}

func invoiceJSON(c *gin.Context, dst any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	if err := c.ShouldBindJSON(dst); err != nil {
		response.BadRequest(c, "Invalid invoice request body")
		return false
	}
	return true
}

func (h *InvoiceHandler) Options(c *gin.Context) {
	userID, ok := invoiceUserID(c)
	if !ok {
		return
	}
	data, err := h.invoices.GetOptions(c.Request.Context(), userID)
	invoiceResponse(c, data, err)
}

func (h *InvoiceHandler) Availability(c *gin.Context) {
	userID, ok := invoiceUserID(c)
	if !ok {
		return
	}
	enabled, err := h.invoices.Availability(c.Request.Context(), userID)
	invoiceResponse(c, gin.H{"enabled": enabled}, err)
}

func (h *InvoiceHandler) Eligibility(c *gin.Context) {
	userID, ok := invoiceUserID(c)
	if !ok {
		return
	}
	var input struct {
		OrderIDs []int64 `json:"payment_order_ids"`
	}
	if !invoiceJSON(c, &input) {
		return
	}
	data, err := h.invoices.Eligibility(c.Request.Context(), userID, input.OrderIDs)
	invoiceResponse(c, data, err)
}

func (h *InvoiceHandler) Preview(c *gin.Context) {
	userID, ok := invoiceUserID(c)
	if !ok {
		return
	}
	var input service.InvoicePreviewInput
	if !invoiceJSON(c, &input) {
		return
	}
	data, err := h.invoices.Preview(c.Request.Context(), userID, input)
	invoiceResponse(c, data, err)
}

func (h *InvoiceHandler) Create(c *gin.Context) {
	userID, ok := invoiceUserID(c)
	if !ok {
		return
	}
	var input service.InvoiceCreateInput
	if !invoiceJSON(c, &input) {
		return
	}
	if headerKey := strings.TrimSpace(c.GetHeader("Idempotency-Key")); headerKey != "" {
		if bodyKey := strings.TrimSpace(input.IdempotencyKey); bodyKey != "" && bodyKey != headerKey {
			response.BadRequest(c, "Idempotency-Key and idempotency_key must match")
			return
		}
		input.IdempotencyKey = headerKey
	}
	data, replay, err := h.invoices.Create(c.Request.Context(), userID, input)
	if response.ErrorFrom(c, err) {
		return
	}
	if replay {
		response.Success(c, data)
		return
	}
	response.Created(c, data)
}

func (h *InvoiceHandler) ListUser(c *gin.Context) {
	userID, ok := invoiceUserID(c)
	if ok {
		h.list(c, userID)
	}
}

func (h *InvoiceHandler) ListAdmin(c *gin.Context) {
	h.list(c, 0)
}

func (h *InvoiceHandler) list(c *gin.Context, userID int64) {
	page, size := response.ParsePagination(c)
	filter := service.InvoiceListFilter{Page: page, PageSize: size, Status: strings.TrimSpace(c.Query("status"))}
	if userID == 0 {
		filter.UpstreamStatus = strings.TrimSpace(c.Query("upstream_status"))
		filter.Category = strings.TrimSpace(c.Query("category"))
		filter.Search = strings.TrimSpace(c.Query("search"))
		filter.InvoiceNo = strings.TrimSpace(c.Query("invoice_no"))
		filter.BuyerName = strings.TrimSpace(c.Query("buyer_name"))
		filter.UserEmail = strings.TrimSpace(c.Query("user_email"))
		filter.OrderNo = strings.TrimSpace(c.Query("order_no"))
		if !parseAdminInvoiceFilters(c, &filter) {
			return
		}
	}
	data, err := h.invoices.List(c.Request.Context(), userID, filter)
	invoiceResponse(c, data, err)
}

func parseAdminInvoiceFilters(c *gin.Context, filter *service.InvoiceListFilter) bool {
	if raw := c.Query("user_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			response.BadRequest(c, "Invalid user ID filter")
			return false
		}
		filter.UserID = id
	}
	if raw := c.Query("downloadable"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			response.BadRequest(c, "Invalid downloadable filter")
			return false
		}
		filter.Downloadable = &value
	}
	for _, bound := range []struct {
		key, alternative string
		target           **time.Time
	}{
		{"from", "start_date", &filter.From},
		{"to", "end_date", &filter.To},
	} {
		raw := c.Query(bound.key)
		if raw == "" {
			raw = c.Query(bound.alternative)
		}
		if raw == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			parsed, err = time.Parse(time.DateOnly, raw)
			if err != nil {
				response.BadRequest(c, "Invalid invoice date filter")
				return false
			}
			if bound.key == "to" {
				parsed = parsed.AddDate(0, 0, 1)
			}
		}
		*bound.target = &parsed
	}
	if filter.From != nil && filter.To != nil && !filter.From.Before(*filter.To) {
		response.BadRequest(c, "Invalid invoice date range")
		return false
	}
	return true
}

func (h *InvoiceHandler) GetUser(c *gin.Context) {
	userID, ok := invoiceUserID(c)
	if ok {
		h.recordAction(c, userID, h.invoices.Get)
	}
}

func (h *InvoiceHandler) GetAdmin(c *gin.Context) {
	h.recordAction(c, 0, h.invoices.Get)
}

func (h *InvoiceHandler) SyncUser(c *gin.Context) {
	userID, ok := invoiceUserID(c)
	if ok {
		h.recordAction(c, userID, h.invoices.Sync)
	}
}

func (h *InvoiceHandler) SyncAdmin(c *gin.Context) {
	h.recordAction(c, 0, h.invoices.Sync)
}

func (h *InvoiceHandler) Approve(c *gin.Context) {
	adminID, ok := invoiceUserID(c)
	if ok {
		h.recordAction(c, adminID, h.invoices.Approve)
	}
}

func (h *InvoiceHandler) RetrySubmission(c *gin.Context) {
	adminID, ok := invoiceUserID(c)
	if !ok {
		return
	}
	if c.Request.Body != nil {
		var body [1]byte
		if _, err := io.ReadFull(c.Request.Body, body[:]); err != io.EOF {
			response.BadRequest(c, "Invoice submission retry does not accept a request body")
			return
		}
	}
	h.recordAction(c, adminID, h.invoices.RetrySubmission)
}

func (h *InvoiceHandler) recordAction(c *gin.Context, actorID int64, action func(context.Context, int64, int64) (*service.InvoiceRequest, error)) {
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	data, err := action(c.Request.Context(), actorID, id)
	invoiceResponse(c, data, err)
}

func (h *InvoiceHandler) Reject(c *gin.Context) {
	h.reviewWithReason(c, h.invoices.Reject)
}

func (h *InvoiceHandler) Cancel(c *gin.Context) {
	h.reviewWithReason(c, h.invoices.Cancel)
}

func (h *InvoiceHandler) reviewWithReason(c *gin.Context, action func(context.Context, int64, int64, string) (*service.InvoiceRequest, error)) {
	adminID, ok := invoiceUserID(c)
	if !ok {
		return
	}
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if !invoiceJSON(c, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Reason == "" || len([]rune(input.Reason)) > 500 {
		response.BadRequest(c, "Provide a reason of up to 500 characters")
		return
	}
	data, err := action(c.Request.Context(), adminID, id, input.Reason)
	invoiceResponse(c, data, err)
}

func (h *InvoiceHandler) DownloadUser(c *gin.Context) {
	userID, ok := invoiceUserID(c)
	if ok {
		h.download(c, userID)
	}
}

func (h *InvoiceHandler) DownloadAdmin(c *gin.Context) {
	h.download(c, 0)
}

func (h *InvoiceHandler) download(c *gin.Context, userID int64) {
	id, ok := invoiceID(c)
	if !ok {
		return
	}
	format := c.DefaultQuery("format", "pdf")
	if format != "original" && format != "pdf" {
		response.BadRequest(c, "Invalid invoice download format")
		return
	}
	file, err := h.invoices.Download(c.Request.Context(), userID, id, format)
	if response.ErrorFrom(c, err) {
		return
	}
	c.Header("Content-Disposition", file.ContentDisposition)
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, file.ContentType, file.Data)
}

func (h *InvoiceHandler) GetConfig(c *gin.Context) {
	cfg, err := h.settings.Load(c.Request.Context())
	invoiceResponse(c, cfg, err)
}

func (h *InvoiceHandler) UpdateConfig(c *gin.Context) {
	var patch service.InvoiceConfigPatch
	if !invoiceJSON(c, &patch) {
		return
	}
	cfg, err := h.settings.Update(c.Request.Context(), patch)
	middleware.SetAuditExtra(c, map[string]any{
		"invoice_api_key_supplied":        patch.APIKey != nil,
		"invoice_webhook_secret_supplied": patch.WebhookSecret != nil,
		"enabled":                         cfg.Enabled,
	})
	invoiceResponse(c, cfg, err)
}

func (h *InvoiceHandler) TestConnection(c *gin.Context) {
	result, err := h.settings.TestConnection(c.Request.Context())
	invoiceResponse(c, result, err)
}

func (h *InvoiceHandler) SaveWebhook(c *gin.Context) {
	var input invoice.SaveWebhookRequest
	if !invoiceJSON(c, &input) {
		return
	}
	result, err := h.settings.SaveWebhook(c.Request.Context(), input)
	invoiceResponse(c, result, err)
}

func (h *InvoiceHandler) TestWebhook(c *gin.Context) {
	result, err := h.settings.TestWebhook(c.Request.Context())
	invoiceResponse(c, result, err)
}

func (h *InvoiceHandler) Summary(c *gin.Context) {
	summary, err := h.invoices.Overview(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	result := gin.H{
		"pending_count":            summary.PendingReview,
		"approving_count":          summary.Processing,
		"completed_count":          summary.Completed,
		"rejected_cancelled_count": summary.RejectedCancelled,
		"total_count":              summary.TotalCount,
		"refunded_count":           summary.RefundedCount,
		"retained_fee_balance":     summary.RetainedFeeBalance,
		"pending_fee_balance":      summary.PendingFeeBalance,
		"refunded_fee_balance":     summary.RefundedTotal,
		"last_synced_at":           summary.LastSyncedAt,
		"last_error":               summary.LastError,
	}
	if c.Query("refresh") == "true" {
		upstream, err := h.settings.TestConnection(c.Request.Context())
		if err != nil {
			result["upstream_error"] = "INVOICE_PROVIDER_UNAVAILABLE"
		} else {
			result["options"] = upstream.Options
			result["upstream_balance"] = upstream.Balance
			result["webhook_enabled"] = upstream.WebhookEnabled
			result["protocol"] = upstream.Protocol
		}
	}
	response.Success(c, result)
}

func (h *InvoiceHandler) Webhook(c *gin.Context) {
	for _, name := range []string{invoice.HeaderWebhookID, invoice.HeaderWebhookEvent, invoice.HeaderWebhookTimestamp, invoice.HeaderWebhookSignature} {
		if values := c.Request.Header.Values(name); len(values) != 1 || values[0] == "" {
			response.Unauthorized(c, "Missing invoice webhook signature headers")
			return
		}
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, invoice.MaxWebhookBodyBytes)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.Error(c, http.StatusRequestEntityTooLarge, "Invoice event exceeds the delivery limit")
		} else {
			response.BadRequest(c, "Invalid invoice event body")
		}
		return
	}
	ctx := c.Request.Context()
	cfg, err := h.settings.Load(ctx)
	if response.ErrorFrom(c, err) {
		return
	}
	if cfg.Protocol == "open_v1" {
		response.Unauthorized(c, "Invalid invoice webhook credentials")
		return
	}
	event, err := invoice.VerifyWebhook(c.Request.Header, body, cfg.WebhookSecret, time.Now())
	if err != nil {
		slog.WarnContext(ctx, "invoice webhook verification failed", "reason", err.Error())
		response.Unauthorized(c, "Invalid invoice webhook signature or payload")
		return
	}
	if err := h.invoices.ApplyWebhook(ctx, event, cfg.WebhookSecret); response.ErrorFrom(c, err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
