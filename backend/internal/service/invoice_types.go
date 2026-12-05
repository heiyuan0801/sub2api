package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const (
	InvoiceStatusPendingReview = "PENDING_REVIEW"
	InvoiceStatusSubmitting    = "SUBMITTING"
	InvoiceStatusQueued        = "QUEUED"
	InvoiceStatusUnknown       = "UNKNOWN"
	InvoiceStatusPending       = "PENDING"
	InvoiceStatusCompleted     = "COMPLETED"
	InvoiceStatusRejected      = "REJECTED"
	InvoiceStatusCancelled     = "CANCELLED"

	InvoiceRedFlushNone      = "NONE"
	InvoiceRedFlushCompleted = "COMPLETED"
	InvoiceMaxOrders         = 100
	InvoiceAgreementVersion  = "invoice-notice-v1"

	RedeemTypeInvoiceFee       = "invoice_fee"
	RedeemTypeInvoiceFeeRefund = "invoice_fee_refund"
)

func IsInvoiceLedgerRedeemType(kind string) bool {
	return kind == RedeemTypeInvoiceFee || kind == RedeemTypeInvoiceFeeRefund
}

var (
	ErrInvoiceDisabled          = infraerrors.Forbidden("INVOICE_DISABLED", "invoicing is unavailable for this site")
	ErrInvoiceNotFound          = infraerrors.NotFound("INVOICE_NOT_FOUND", "invoice application not found")
	ErrInvoiceOrderOccupied     = infraerrors.Conflict("INVOICE_ORDER_OCCUPIED", "a payment order has an active invoice application")
	ErrInvoiceInvalidOrder      = infraerrors.BadRequest("INVOICE_INVALID_ORDER", "select eligible, paid CNY orders without refunds")
	ErrInvoiceBalance           = infraerrors.BadRequest("INVOICE_BALANCE_NOT_ENOUGH", "available balance is insufficient for the invoice fee")
	ErrInvoiceAgreementRequired = infraerrors.BadRequest("INVOICE_AGREEMENT_REQUIRED", "read and accept the current invoice notice before applying")
	ErrInvoiceIdempotency       = infraerrors.Conflict("INVOICE_IDEMPOTENCY_CONFLICT", "the idempotency key belongs to a different invoice application")
	ErrInvoiceInvalidOrderRatio = infraerrors.BadRequest("INVOICE_BALANCE_RATE_REQUIRED", "configure a fixed balance conversion rate for this order selection")
	ErrInvoiceState             = infraerrors.Conflict("INVOICE_INVALID_STATUS", "this operation is unavailable for the current invoice status")
	ErrInvoiceNotDownloadable   = infraerrors.Conflict("INVOICE_NOT_DOWNLOADABLE", "invoice file is not currently downloadable")
	ErrInvoiceSyncBusy          = infraerrors.Conflict("INVOICE_SYNC_BUSY", "an upstream invoice operation is in progress or was just attempted")
)

type InvoiceRuntimeConfigProvider interface {
	Load(ctx context.Context) (InvoiceConfig, error)
	LoadInTx(ctx context.Context, tx *sql.Tx) (InvoiceConfig, error)
	ProviderOptions(ctx context.Context, cfg InvoiceConfig) (*invoice.OptionsResponse, error)
}

type InvoiceUpstream interface {
	CreateInvoice(ctx context.Context, baseURL, apiKey string, request invoice.CreateInvoiceRequest) (*invoice.InvoiceSnapshot, error)
	GetInvoice(ctx context.Context, baseURL, apiKey, orderID string) (*invoice.InvoiceSnapshot, error)
	SyncInvoice(ctx context.Context, baseURL, apiKey, orderID string) (*invoice.InvoiceSnapshot, error)
	CancelInvoice(ctx context.Context, baseURL, apiKey, orderID string) (*invoice.InvoiceSnapshot, error)
	DownloadInvoice(ctx context.Context, baseURL, apiKey, orderID, format string) (*invoice.DownloadResult, error)
}

// InvoiceDecimal keeps database and calculation precision while exposing a JSON number.
type InvoiceDecimal struct{ decimal.Decimal }

func (value InvoiceDecimal) MarshalJSON() ([]byte, error) {
	return []byte(value.String()), nil
}

type InvoiceFeeCalculation struct {
	OrderCount          int            `json:"order_count"`
	InvoiceAmountCNY    InvoiceDecimal `json:"invoice_amount_cny"`
	CreditedAmountTotal InvoiceDecimal `json:"credited_amount_total"`
	UpstreamFeeRate     InvoiceDecimal `json:"upstream_fee_rate"`
	SurchargeFeeRate    InvoiceDecimal `json:"surcharge_fee_rate"`
	UserFeeRate         InvoiceDecimal `json:"user_fee_rate"`
	CNYToBalanceRate    InvoiceDecimal `json:"cny_to_balance_rate"`
	FeeAmountCNY        InvoiceDecimal `json:"fee_amount_cny"`
	FeeBalanceAmount    InvoiceDecimal `json:"fee_balance_amount"`
	UsedOverrideRate    bool           `json:"used_override_rate"`
}

type InvoiceUserFeeCalculation struct {
	OrderCount          int            `json:"order_count"`
	InvoiceAmountCNY    InvoiceDecimal `json:"invoice_amount_cny"`
	CreditedAmountTotal InvoiceDecimal `json:"credited_amount_total"`
	UserFeeRate         InvoiceDecimal `json:"user_fee_rate"`
	CNYToBalanceRate    InvoiceDecimal `json:"cny_to_balance_rate"`
	FeeAmountCNY        InvoiceDecimal `json:"fee_amount_cny"`
	FeeBalanceAmount    InvoiceDecimal `json:"fee_balance_amount"`
	UsedOverrideRate    bool           `json:"used_override_rate"`
}

func (f InvoiceFeeCalculation) userFee() InvoiceUserFeeCalculation {
	return InvoiceUserFeeCalculation{
		OrderCount: f.OrderCount, InvoiceAmountCNY: f.InvoiceAmountCNY, CreditedAmountTotal: f.CreditedAmountTotal,
		UserFeeRate: f.UserFeeRate, CNYToBalanceRate: f.CNYToBalanceRate, FeeAmountCNY: f.FeeAmountCNY,
		FeeBalanceAmount: f.FeeBalanceAmount, UsedOverrideRate: f.UsedOverrideRate,
	}
}

type InvoiceRequestOrder struct {
	ID                  int64          `json:"id"`
	InvoiceRequestID    int64          `json:"invoice_request_id"`
	PaymentOrderID      int64          `json:"payment_order_id"`
	UserID              int64          `json:"user_id"`
	OrderOutTradeNo     string         `json:"order_out_trade_no"`
	OrderType           string         `json:"order_type"`
	OrderPayAmountCNY   InvoiceDecimal `json:"order_pay_amount_cny"`
	OrderCreditedAmount InvoiceDecimal `json:"order_credited_amount"`
	Active              bool           `json:"active"`
	CreatedAt           time.Time      `json:"created_at"`
}

type InvoiceAuditEntry struct {
	ActorID   *int64    `json:"actor_id,omitempty"`
	Action    string    `json:"action"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type InvoiceUserFields struct {
	ID                 int64                 `json:"id"`
	InvoiceNo          string                `json:"invoice_no"`
	UserID             int64                 `json:"user_id"`
	UserEmail          string                `json:"user_email"`
	Status             string                `json:"status"`
	InvoiceOptionID    string                `json:"invoice_option_id,omitempty"`
	InvoiceOptionLabel string                `json:"invoice_option_label,omitempty"`
	CategoryName       string                `json:"category_name,omitempty"`
	ApplicationNo      string                `json:"application_no,omitempty"`
	UpstreamStatus     string                `json:"upstream_status,omitempty"`
	CancelPending      bool                  `json:"cancel_pending"`
	CancelSyncRequired bool                  `json:"cancel_sync_required"`
	CancelReviewStatus string                `json:"cancel_review_status,omitempty"`
	CancelReviewNote   string                `json:"cancel_review_note,omitempty"`
	RedFlushStatus     string                `json:"red_flush_status"`
	Downloadable       bool                  `json:"downloadable"`
	FeeDeducted        bool                  `json:"fee_deducted"`
	FeeRefunded        bool                  `json:"fee_refunded"`
	FeeRefundedAt      *time.Time            `json:"fee_refunded_at,omitempty"`
	FeeRefundReason    string                `json:"fee_refund_reason,omitempty"`
	BuyerName          string                `json:"buyer_name"`
	BuyerTaxID         string                `json:"buyer_tax_id,omitempty"`
	Category           string                `json:"category"`
	Seller             string                `json:"seller"`
	TaxRate            string                `json:"tax_rate"`
	ItemName           string                `json:"item_name"`
	Specification      string                `json:"specification,omitempty"`
	Unit               string                `json:"unit,omitempty"`
	Remark             string                `json:"remark,omitempty"`
	ReviewedAt         *time.Time            `json:"reviewed_at,omitempty"`
	RejectReason       string                `json:"reject_reason,omitempty"`
	SubmittedAt        *time.Time            `json:"submitted_at,omitempty"`
	CompletedAt        *time.Time            `json:"completed_at,omitempty"`
	Orders             []InvoiceRequestOrder `json:"orders,omitempty"`
	CreatedAt          time.Time             `json:"created_at"`
	UpdatedAt          time.Time             `json:"updated_at"`
}

type InvoiceAdminFields struct {
	UpstreamInvoiceID   string              `json:"upstream_invoice_id,omitempty"`
	UpstreamOrigin      string              `json:"upstream_origin,omitempty"`
	UpstreamRefunded    bool                `json:"upstream_refunded"`
	UpstreamChargeCNY   InvoiceDecimal      `json:"upstream_charge_cny"`
	FeeLedgerID         *int64              `json:"fee_ledger_id,omitempty"`
	RefundLedgerID      *int64              `json:"refund_ledger_id,omitempty"`
	ReviewedBy          *int64              `json:"reviewed_by,omitempty"`
	LastError           string              `json:"last_error,omitempty"`
	LastSyncedAt        *time.Time          `json:"last_synced_at,omitempty"`
	LastWebhookSequence int64               `json:"last_webhook_sequence"`
	UpstreamSnapshot    json.RawMessage     `json:"upstream_snapshot,omitempty"`
	Audits              []InvoiceAuditEntry `json:"audits,omitempty"`
}

type InvoiceRequest struct {
	InvoiceFeeCalculation
	InvoiceUserFields
	InvoiceAdminFields

	fingerprint          string
	submissionToken      string
	upstreamUpdatedAt    int64
	upstreamAccount      string
	storedOperationToken string
	operationToken       string
	userView             bool
}

func (r InvoiceRequest) MarshalJSON() ([]byte, error) {
	if r.userView {
		fields := r.InvoiceUserFields
		fields.InvoiceOptionLabel = publicInvoiceOptionLabel(fields.InvoiceOptionLabel)
		fields.CategoryName = publicInvoiceOptionLabel(fields.CategoryName)
		return json.Marshal(struct {
			InvoiceUserFeeCalculation
			InvoiceUserFields
		}{r.InvoiceFeeCalculation.userFee(), fields})
	}
	type record InvoiceRequest
	return json.Marshal(record(r))
}

type OrderInvoiceSummary struct {
	InvoiceRequestID int64  `json:"invoice_request_id"`
	InvoiceNo        string `json:"invoice_no"`
	Status           string `json:"status"`
	RedFlushStatus   string `json:"red_flush_status"`
	Downloadable     bool   `json:"downloadable"`
}

type InvoiceOrderEligibility struct {
	Eligible bool                 `json:"eligible"`
	Invoice  *OrderInvoiceSummary `json:"invoice,omitempty"`
}

type InvoiceUserOptions struct {
	Enabled          bool                      `json:"enabled"`
	Protocol         string                    `json:"protocol"`
	AgreementVersion string                    `json:"agreement_version"`
	Products         []InvoiceUserProduct      `json:"products"`
	UserRates        map[string]InvoiceDecimal `json:"user_rates"`
	TaxRates         map[string][]string       `json:"tax_rates"`
	CNYToBalanceRate InvoiceDecimal            `json:"cny_to_balance_rate"`
	DefaultItem      string                    `json:"default_item"`
	MinAmountCNY     InvoiceDecimal            `json:"min_amount_cny"`
	ProcessingDays   string                    `json:"processing_days"`
	AIEnabled        bool                      `json:"ai_enabled"`
	AvailableBalance InvoiceDecimal            `json:"available_balance"`
	UserBalance      InvoiceDecimal            `json:"user_balance"`
	UnsettledBalance InvoiceDecimal            `json:"unsettled_balance"`
}

type InvoiceUserProduct struct {
	InvoiceOptionID        string   `json:"invoice_option_id"`
	Label                  string   `json:"label"`
	CompanyNameRequired    bool     `json:"company_name_required"`
	InvoiceCategory        string   `json:"invoice_category"`
	CategoryName           string   `json:"category_name"`
	TaxRateBps             int64    `json:"tax_rate_bps"`
	UserFeeRateBps         int64    `json:"user_fee_rate_bps"`
	MinAmountCent          string   `json:"min_amount_cent"`
	MaxAmountCent          string   `json:"max_amount_cent"`
	AllowedInvoiceItems    []string `json:"allowed_invoice_items"`
	AllowCustomInvoiceItem bool     `json:"allow_custom_invoice_item"`
	IssuanceTiming         string   `json:"issuance_timing"`
}

type InvoicePreviewInput struct {
	PaymentOrderIDs []int64 `json:"payment_order_ids"`
	RedeemCodeIDs   []int64 `json:"redeem_code_ids"`
	Category        string  `json:"category"`
	Seller          string  `json:"seller"`
	TaxRate         string  `json:"tax_rate"`
	InvoiceOptionID string  `json:"invoice_option_id"`
	ItemName        string  `json:"item_name"`
}

type InvoicePreview struct {
	InvoiceUserFeeCalculation
	UserBalance       InvoiceDecimal `json:"user_balance"`
	UnsettledBalance  InvoiceDecimal `json:"unsettled_balance"`
	AvailableBalance  InvoiceDecimal `json:"available_balance"`
	RemainingBalance  InvoiceDecimal `json:"remaining_balance"`
	SufficientBalance bool           `json:"sufficient_balance"`
	InvoiceOptionID   string         `json:"invoice_option_id,omitempty"`
	ReceiptAmountCent string         `json:"receipt_amount_cent,omitempty"`
	QuoteFingerprint  string         `json:"quote_fingerprint,omitempty"`
}

type InvoiceCreateInput struct {
	PaymentOrderIDs  []int64 `json:"payment_order_ids"`
	RedeemCodeIDs    []int64 `json:"redeem_code_ids"`
	Category         string  `json:"category"`
	Seller           string  `json:"seller"`
	TaxRate          string  `json:"tax_rate"`
	IdempotencyKey   string  `json:"idempotency_key"`
	BuyerName        string  `json:"buyer_name"`
	BuyerTaxID       string  `json:"buyer_tax_id"`
	ItemName         string  `json:"item_name"`
	Specification    string  `json:"specification"`
	Unit             string  `json:"unit"`
	Remark           string  `json:"remark"`
	InvoiceOptionID  string  `json:"invoice_option_id,omitempty"`
	QuoteFingerprint string  `json:"quote_fingerprint,omitempty"`
	AgreementVersion string  `json:"agreement_version,omitempty"`
}

type InvoiceListFilter struct {
	Page, PageSize                           int
	Status, UpstreamStatus, Category, Search string
	InvoiceNo, BuyerName, UserEmail, OrderNo string
	UserID                                   int64
	Downloadable                             *bool
	From, To                                 *time.Time
}

type InvoiceListResult struct {
	Items    []InvoiceRequest `json:"items"`
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}

type InvoiceOverview struct {
	PendingReview      int64          `json:"pending_review"`
	Processing         int64          `json:"processing"`
	Completed          int64          `json:"completed"`
	RejectedCancelled  int64          `json:"rejected_cancelled"`
	TotalCount         int64          `json:"total_count"`
	RefundedCount      int64          `json:"refunded_count"`
	RefundedTotal      InvoiceDecimal `json:"refunded_total"`
	RetainedFeeBalance InvoiceDecimal `json:"retained_fee_balance"`
	PendingFeeBalance  InvoiceDecimal `json:"pending_fee_balance"`
	LastSyncedAt       *time.Time     `json:"last_synced_at,omitempty"`
	LastError          string         `json:"last_error,omitempty"`
}
