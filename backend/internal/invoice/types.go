package invoice

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/shopspring/decimal"
)

const (
	StatusQueued     = "QUEUED"
	StatusSubmitting = "SUBMITTING"
	StatusUnknown    = "UNKNOWN"
	StatusPending    = "PENDING"
	StatusCompleted  = "COMPLETED"
	StatusCancelled  = "CANCELLED"
	StatusRejected   = "REJECTED"

	RedFlushStatusNone      = "NONE"
	RedFlushStatusCompleted = "COMPLETED"

	CategoryNormal  = "normal"
	CategorySpecial = "special"
	SellerDefault   = "default"
	SellerTech      = "tech"
)

type OptionsResponse struct {
	Rates          map[string]decimal.Decimal `json:"rates"`
	TaxRates       map[string][]string        `json:"tax_rates"`
	ProcessingDays string                     `json:"processing_days"`
	AIEnabled      bool                       `json:"ai_enabled"`
	Products       []ProductOption            `json:"products,omitempty"`
}

type ProductOption struct {
	ID                     string   `json:"id"`
	Label                  string   `json:"label"`
	CompanyNameRequired    bool     `json:"company_name_required"`
	InvoiceCategory        string   `json:"invoice_category"`
	CategoryName           string   `json:"category_name"`
	TaxRateBps             int      `json:"tax_rate_bps"`
	CustomerFeeRateBps     int      `json:"customer_fee_rate_bps"`
	MinAmountCent          string   `json:"min_amount_cent,omitempty"`
	MaxAmountCent          string   `json:"max_amount_cent,omitempty"`
	AllowedInvoiceItems    []string `json:"allowed_invoice_items"`
	AllowCustomInvoiceItem bool     `json:"allow_custom_invoice_item"`
	IssuanceTiming         string   `json:"issuance_timing"`
}

type BalanceResponse struct {
	Balance       string `json:"balance"`
	Currency      string `json:"currency"`
	Reserved      string `json:"reserved,omitempty"`
	Consumed      string `json:"consumed,omitempty"`
	TotalReceived string `json:"total_received,omitempty"`
	UpdatedAt     string `json:"updated_at,omitempty"`
}

type Buyer struct {
	Name  string `json:"name"`
	TaxID string `json:"tax_id,omitempty"`
}

type CreateInvoiceRequest struct {
	InvoiceOptionID string `json:"-"`
	OrderID         string `json:"order_id"`
	Buyer           Buyer  `json:"buyer"`
	Amount          string `json:"amount"`
	Item            string `json:"item"`
	Category        string `json:"category,omitempty"`
	Seller          string `json:"seller,omitempty"`
	TaxRate         string `json:"tax_rate,omitempty"`
	Specification   string `json:"specification,omitempty"`
	Unit            string `json:"unit,omitempty"`
	Remark          string `json:"remark,omitempty"`
}

type InvoiceSnapshot struct {
	ID                 string               `json:"id"`
	UserID             string               `json:"user_id,omitempty"`
	Username           string               `json:"username,omitempty"`
	Request            CreateInvoiceRequest `json:"request"`
	Current            json.RawMessage      `json:"current,omitempty"`
	Charge             string               `json:"charge"`
	Status             string               `json:"status"`
	Downloadable       bool                 `json:"downloadable"`
	Refunded           bool                 `json:"refunded"`
	RedFlushStatus     string               `json:"red_flush_status"`
	CreatedAt          int64                `json:"created_at,omitempty"`
	UpdatedAt          int64                `json:"updated_at,omitempty"`
	SourceStatus       string               `json:"source_status,omitempty"`
	ApplicationNo      string               `json:"application_no,omitempty"`
	CancelPending      bool                 `json:"cancel_pending,omitempty"`
	CancelReviewStatus string               `json:"cancel_review_status,omitempty"`
	CancelReviewNote   string               `json:"cancel_review_note,omitempty"`
	FileName           string               `json:"file_name,omitempty"`
	FileMimeType       string               `json:"file_mime_type,omitempty"`
	CompletedAt        int64                `json:"completed_at,omitempty"`
	Replayed           bool                 `json:"replayed,omitempty"`
	RawJSON            json.RawMessage      `json:"-"`
}

// DecodeInvoiceSnapshot validates a provider invoice and redacts the snapshot stored for reconciliation.
func DecodeInvoiceSnapshot(data []byte) (*InvoiceSnapshot, error) {
	var snapshot InvoiceSnapshot
	if json.Unmarshal(data, &snapshot) != nil || !validOrderID(snapshot.Request.OrderID) || strings.TrimSpace(snapshot.Status) == "" {
		return nil, errors.New("invalid invoice upstream snapshot")
	}
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&object); err != nil {
		return nil, errors.New("invalid invoice upstream snapshot")
	}
	redactSnapshot(object)
	var err error
	snapshot.RawJSON, err = json.Marshal(object)
	if err != nil {
		return nil, errors.New("could not store invoice upstream snapshot")
	}
	snapshot.Current = nil
	if current, exists := object["current"]; exists {
		snapshot.Current, err = json.Marshal(current)
		if err != nil {
			return nil, errors.New("could not store current invoice snapshot")
		}
	}
	return &snapshot, nil
}

func redactSnapshot(value any) {
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			canonicalKey := strings.Map(func(r rune) rune {
				if r >= 'a' && r <= 'z' {
					return r
				}
				return -1
			}, strings.ToLower(key))
			if strings.Contains(canonicalKey, "secret") || strings.Contains(canonicalKey, "token") ||
				strings.Contains(canonicalKey, "password") || strings.Contains(canonicalKey, "apikey") ||
				strings.Contains(canonicalKey, "credential") || strings.Contains(canonicalKey, "authorization") ||
				strings.HasSuffix(canonicalKey, "url") || strings.HasSuffix(canonicalKey, "link") || canonicalKey == "taxid" {
				delete(value, key)
				continue
			}
			redactSnapshot(child)
		}
	case []any:
		for _, child := range value {
			redactSnapshot(child)
		}
	}
}

type WebhookConfigResponse struct {
	URL       string `json:"url"`
	Enabled   bool   `json:"enabled"`
	UpdatedAt int64  `json:"updated_at,omitempty"`
	Secret    string `json:"-"`
}

type SaveWebhookRequest struct {
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
}

type WebhookTestResponse struct {
	Queued bool `json:"queued"`
}

type DownloadResult struct {
	ContentType        string
	ContentDisposition string
	Data               []byte
}

type UpstreamError struct {
	StatusCode            int
	Code                  string
	RequestID             string
	RetryAfter            string
	openV1                bool
	openV1InvoiceNotFound bool
	notSent               bool
}

const (
	openV1CodeNotFound              = "NOT_FOUND"
	OpenV1CodeConfigVersionInactive = "CONFIG_VERSION_INACTIVE"
	openV1CodeInsufficientQuota     = "INSUFFICIENT_AVAILABLE_QUOTA"
)

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("invoice upstream returned HTTP %d", e.StatusCode)
}

// IsOpenV1InvoiceNotFound reports the typed absence returned by an authenticated
// OpenAPI v1 lookup by trade number.
func (e *UpstreamError) IsOpenV1InvoiceNotFound() bool {
	return e != nil && e.openV1InvoiceNotFound
}

// IsDefiniteRejection identifies provider responses that refused a create request.
func (e *UpstreamError) IsDefiniteRejection() bool {
	if e == nil {
		return false
	}
	if e.notSent {
		return true
	}
	if e.openV1 {
		switch e.StatusCode {
		case http.StatusConflict:
			return e.Code == openV1CodeInsufficientQuota
		case http.StatusUnprocessableEntity:
			return e.Code == OpenV1CodeConfigVersionInactive
		}
	}
	switch e.StatusCode {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity:
		return true
	case http.StatusConflict:
		switch strings.ToLower(e.Code) {
		case "insufficient_balance", "balance_insufficient", "insufficient_quota", "quota_insufficient", "quota_exceeded":
			return true
		}
	}
	return false
}
