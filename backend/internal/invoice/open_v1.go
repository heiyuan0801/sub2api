package invoice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/shopspring/decimal"
)

const (
	maxOpenV1RequestBytes  = 16 << 10
	maxOpenV1DownloadBytes = 20 << 20
	// MaxOpenV1AmountCent is the largest exact integer in the provider's JSON number range.
	MaxOpenV1AmountCent = 1<<53 - 1
)

const (
	openV1StatusUnknown             = "STATUS_UNKNOWN"
	openV1StatusFailed              = "FAILED"
	openV1StatusFailedConfirmed     = "FAILED_CONFIRMED"
	openV1StatusCancelPending       = "CANCEL_PENDING"
	openV1StatusCancelRequested     = "CANCEL_REQUESTED"
	openV1StatusRedFlushed          = "RED_FLUSHED"
	openV1CancelReviewPending       = "PENDING"
	openV1CancelReviewPendingReview = "PENDING_REVIEW"
	openV1CancelReviewApproved      = "APPROVED"
	openV1CancelReviewRejected      = "REJECTED"
	openV1CancelReviewDenied        = "DENIED"
)

// openV1Cents decodes a JSON integer or a quoted base-10 integer exactly.
type openV1Cents int64

func (cents *openV1Cents) UnmarshalJSON(data []byte) error {
	value := string(data)
	if len(data) > 0 && data[0] == '"' {
		if err := json.Unmarshal(data, &value); err != nil {
			return errors.New("invalid invoice amount in cents")
		}
	}
	digits := strings.TrimPrefix(value, "-")
	if digits == "" || strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return errors.New("invalid invoice amount in cents")
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return errors.New("invoice amount in cents is out of range")
	}
	*cents = openV1Cents(parsed)
	return nil
}

type openV1Time struct{ time.Time }

func (value *openV1Time) UnmarshalJSON(data []byte) error {
	if string(data) == "null" || string(data) == "\"\"" {
		value.Time = time.Time{}
		return nil
	}
	return value.Time.UnmarshalJSON(data)
}

type openV1Product struct {
	ID                     string   `json:"id"`
	Label                  string   `json:"label"`
	CompanyNameRequired    bool     `json:"companyNameRequired"`
	InvoiceCategory        string   `json:"invoiceCategory"`
	CategoryName           string   `json:"categoryName"`
	TaxRateBps             int      `json:"taxRateBps"`
	CustomerFeeRateBps     int      `json:"customerFeeRateBps"`
	MinAmountCent          string   `json:"minAmountCent"`
	MaxAmountCent          string   `json:"maxAmountCent"`
	AllowedInvoiceItems    []string `json:"allowedInvoiceItems"`
	AllowCustomInvoiceItem bool     `json:"allowCustomInvoiceItem"`
	IssuanceTiming         string   `json:"issuanceTiming"`
}

func (c *Client) getOpenV1Options(ctx context.Context, baseURL, apiKey string) (*OptionsResponse, error) {
	var response struct {
		Items []openV1Product `json:"items"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, baseURL, apiKey, "/invoice-options", nil, &response); err != nil {
		return nil, err
	}
	if response.Items == nil {
		return nil, errors.New("invoice upstream options omitted items")
	}
	products := make([]ProductOption, 0, len(response.Items))
	for _, item := range response.Items {
		item.InvoiceCategory = strings.ToUpper(strings.TrimSpace(item.InvoiceCategory))
		if item.InvoiceCategory == "VAT_SPECIAL" {
			item.InvoiceCategory = "SPECIAL"
		}
		if !validOpenV1ProductID(item.ID, apiKey) ||
			(item.InvoiceCategory != "NORMAL" && item.InvoiceCategory != "SPECIAL") ||
			item.TaxRateBps < 0 || item.CustomerFeeRateBps < 0 {
			return nil, errors.New("invoice upstream returned an invalid product option")
		}
		products = append(products, ProductOption(item))
	}
	return &OptionsResponse{Products: products}, nil
}

func (c *Client) getOpenV1Balance(ctx context.Context, baseURL, apiKey string) (*BalanceResponse, error) {
	var response struct {
		AvailableAmountCent     string `json:"availableAmountCent"`
		ReservedAmountCent      string `json:"reservedAmountCent"`
		ConsumedAmountCent      string `json:"consumedAmountCent"`
		TotalReceivedAmountCent string `json:"totalReceivedAmountCent"`
		UpdatedAt               string `json:"updatedAt"`
	}
	if _, err := c.doJSON(ctx, http.MethodGet, baseURL, apiKey, "/quota", nil, &response); err != nil {
		return nil, err
	}
	result := BalanceResponse{Currency: "CNY"}
	if _, err := time.Parse(time.RFC3339, response.UpdatedAt); err == nil {
		result.UpdatedAt = response.UpdatedAt
	}
	for _, money := range []struct {
		cents       string
		destination *string
		required    bool
	}{
		{response.AvailableAmountCent, &result.Balance, true},
		{response.ReservedAmountCent, &result.Reserved, false},
		{response.ConsumedAmountCent, &result.Consumed, false},
		{response.TotalReceivedAmountCent, &result.TotalReceived, false},
	} {
		if !money.required && money.cents == "" {
			continue
		}
		cents, err := strconv.ParseInt(money.cents, 10, 64)
		if err != nil {
			return nil, errors.New("invoice upstream returned invalid quota amounts")
		}
		*money.destination = centsAsCNY(cents)
	}
	return &result, nil
}

func centsAsCNY(cents int64) string {
	return decimal.New(cents, -2).StringFixed(2)
}

func openV1AmountCent(amount string) (int64, bool) {
	if len(amount) > 22 || strings.IndexFunc(amount, func(r rune) bool { return r != '.' && (r < '0' || r > '9') }) >= 0 {
		return 0, false
	}
	value, err := decimal.NewFromString(amount)
	if err != nil || !value.IsPositive() {
		return 0, false
	}
	cents := value.Shift(2)
	if !cents.Equal(cents.Truncate(0)) || cents.GreaterThan(decimal.NewFromInt(MaxOpenV1AmountCent)) {
		return 0, false
	}
	return cents.IntPart(), true
}

func (c *Client) createOpenV1Invoice(ctx context.Context, baseURL, apiKey string, input CreateInvoiceRequest) (*InvoiceSnapshot, error) {
	if !validOrderID(input.OrderID) || !validOpenV1ProductID(input.InvoiceOptionID, apiKey) || strings.TrimSpace(input.Item) == "" {
		return nil, &UpstreamError{StatusCode: http.StatusBadRequest, Code: "LOCAL_INVALID_INVOICE", notSent: true}
	}
	amountCent, validAmount := openV1AmountCent(input.Amount)
	if !validAmount {
		return nil, &UpstreamError{StatusCode: http.StatusBadRequest, Code: "LOCAL_INVALID_AMOUNT", notSent: true}
	}
	body := struct {
		OutTradeNo      string `json:"outTradeNo"`
		InvoiceOptionID string `json:"invoiceOptionId"`
		CompanyName     string `json:"companyName,omitempty"`
		TaxNumber       string `json:"taxNumber,omitempty"`
		AmountCent      int64  `json:"amountCent"`
		InvoiceType     string `json:"invoiceType"`
		Remark          string `json:"remark,omitempty"`
		Specification   string `json:"specification,omitempty"`
		Unit            string `json:"unit,omitempty"`
	}{
		OutTradeNo: input.OrderID, InvoiceOptionID: input.InvoiceOptionID,
		CompanyName: input.Buyer.Name, TaxNumber: input.Buyer.TaxID,
		AmountCent: amountCent, InvoiceType: input.Item,
		Remark: input.Remark, Specification: input.Specification, Unit: input.Unit,
	}
	request, err := newRequest(ctx, http.MethodPost, baseURL, apiKey, "/invoices", "application/json", body)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(input.OrderID))
	request.Header.Set("Idempotency-Key", "sub2api-invoice-"+hex.EncodeToString(digest[:]))
	var result struct {
		ID            string       `json:"id"`
		ApplicationNo string       `json:"applicationNo"`
		Status        string       `json:"status"`
		AmountCent    *openV1Cents `json:"amountCent"`
		FeeAmountCent *openV1Cents `json:"feeAmountCent"`
		AcceptedAt    openV1Time   `json:"acceptedAt"`
		Replayed      bool         `json:"replayed"`
	}
	if _, err := c.doJSONRequest(request, apiKey, &result); err != nil {
		return nil, err
	}
	if !validOpenV1ID(result.ID, apiKey) || !openV1AcceptedStatus(result.Status, result.Replayed) ||
		result.AmountCent == nil || int64(*result.AmountCent) != amountCent ||
		result.FeeAmountCent == nil || *result.FeeAmountCent < 0 {
		return nil, errors.New("invoice upstream returned an invalid acceptance")
	}
	// A replay can carry newer status fields. Only a verified status GET
	// can advance the invoice beyond submission or authorize a fee refund.
	return sealOpenV1Snapshot(InvoiceSnapshot{
		ID: result.ID, ApplicationNo: safeErrorMetadata(result.ApplicationNo, apiKey),
		Request: CreateInvoiceRequest{OrderID: input.OrderID, Amount: centsAsCNY(amountCent)},
		Status:  StatusSubmitting, SourceStatus: result.Status, Charge: centsAsCNY(int64(*result.FeeAmountCent)),
		CreatedAt: unixOpenV1Time(result.AcceptedAt.Time), Replayed: result.Replayed,
	})
}

func openV1AcceptedStatus(status string, replayed bool) bool {
	switch status {
	case StatusSubmitting:
		return true
	case StatusQueued, StatusPending, StatusCompleted, StatusCancelled, openV1StatusFailed, openV1StatusFailedConfirmed, openV1StatusRedFlushed:
		return replayed
	default:
		return false
	}
}

type openV1Invoice struct {
	ID                 string       `json:"id"`
	ApplicationNo      string       `json:"applicationNo"`
	OutTradeNo         string       `json:"outTradeNo"`
	AmountCent         *openV1Cents `json:"amountCent"`
	Status             string       `json:"status"`
	LocalStatus        string       `json:"localStatus"`
	Downloadable       bool         `json:"downloadable"`
	FileName           string       `json:"fileName"`
	FileMimeType       string       `json:"fileMimeType"`
	CreatedAt          openV1Time   `json:"createdAt"`
	CompletedAt        openV1Time   `json:"completedAt"`
	CancelReviewStatus string       `json:"cancelReviewStatus"`
	CancelReviewNote   string       `json:"cancelReviewNote"`
	ReversalStatus     string       `json:"reversalStatus"`
	Reversal           *struct {
		Status         string `json:"status"`
		ReversalStatus string `json:"reversalStatus"`
	} `json:"reversal"`
}

func openV1InvoicePath(orderID string) string {
	return "/invoices/by-out-trade-no/" + orderID
}

func (c *Client) getOpenV1Invoice(ctx context.Context, baseURL, apiKey, orderID string) (*InvoiceSnapshot, error) {
	if !validOrderID(orderID) {
		return nil, errors.New("invalid invoice order ID")
	}
	var result openV1Invoice
	if _, err := c.doJSON(ctx, http.MethodGet, baseURL, apiKey, openV1InvoicePath(orderID), nil, &result); err != nil {
		var upstreamErr *UpstreamError
		if errors.As(err, &upstreamErr) && upstreamErr.openV1 &&
			upstreamErr.StatusCode == http.StatusNotFound && upstreamErr.Code == openV1CodeNotFound {
			upstreamErr.openV1InvoiceNotFound = true
		}
		return nil, err
	}
	if !validOpenV1ID(result.ID, apiKey) || result.OutTradeNo != orderID ||
		strings.TrimSpace(result.Status) == "" || result.AmountCent == nil || *result.AmountCent <= 0 {
		return nil, errors.New("invoice upstream returned an invalid snapshot")
	}
	status, redFlush := result.normalizedStatus()
	sourceStatus := safeErrorMetadata(result.LocalStatus, apiKey)
	if sourceStatus == "" {
		sourceStatus = safeErrorMetadata(result.Status, apiKey)
	}
	reviewStatus := safeErrorMetadata(result.CancelReviewStatus, apiKey)
	return sealOpenV1Snapshot(InvoiceSnapshot{
		ID: result.ID, ApplicationNo: safeErrorMetadata(result.ApplicationNo, apiKey),
		Request: CreateInvoiceRequest{OrderID: orderID, Amount: centsAsCNY(int64(*result.AmountCent))},
		Status:  status, SourceStatus: sourceStatus, RedFlushStatus: redFlush,
		Downloadable: result.Downloadable && status == StatusCompleted && redFlush == "",
		FileName:     safeOpenV1Text(result.FileName, apiKey, 512), FileMimeType: safeOpenV1Text(result.FileMimeType, apiKey, 128),
		CreatedAt: unixOpenV1Time(result.CreatedAt.Time), CompletedAt: unixOpenV1Time(result.CompletedAt.Time),
		CancelPending:      openV1Nonterminal(status) && openV1CancelPending(sourceStatus, reviewStatus),
		CancelReviewStatus: reviewStatus, CancelReviewNote: safeOpenV1Text(result.CancelReviewNote, apiKey, 2048),
	})
}

func (i openV1Invoice) normalizedStatus() (string, string) {
	switch {
	case i.Status == openV1StatusUnknown || i.LocalStatus == openV1StatusUnknown:
		return StatusUnknown, ""
	case i.LocalStatus == openV1StatusFailedConfirmed:
		switch i.Status {
		case StatusPending, StatusCancelled, openV1StatusFailed, openV1StatusFailedConfirmed:
			if !openV1CancelReviewOpen(i.CancelReviewStatus) {
				return StatusRejected, ""
			}
		}
		return StatusUnknown, ""
	case i.Status == openV1StatusFailedConfirmed:
		if (i.LocalStatus == "" || i.LocalStatus == openV1StatusFailed) && !openV1CancelReviewOpen(i.CancelReviewStatus) {
			return StatusRejected, ""
		}
		return StatusUnknown, ""
	case i.Status == StatusCancelled || i.Status == StatusPending && i.LocalStatus == StatusCancelled:
		if openV1CancellationUnconfirmed(i.LocalStatus, i.CancelReviewStatus) {
			if i.Status == StatusPending {
				return StatusPending, ""
			}
			return StatusUnknown, ""
		}
		if i.LocalStatus == "" || i.LocalStatus == StatusCancelled {
			return StatusCancelled, ""
		}
		return StatusUnknown, ""
	}
	switch i.Status {
	case openV1StatusRedFlushed:
		return StatusCompleted, RedFlushStatusCompleted
	case StatusCompleted, StatusPending:
		if i.LocalStatus == StatusCompleted || i.Status == StatusCompleted && i.LocalStatus == "" {
			if i.ReversalStatus == StatusCompleted || i.Reversal != nil &&
				(i.Reversal.Status == StatusCompleted || i.Reversal.ReversalStatus == StatusCompleted) {
				return StatusCompleted, RedFlushStatusCompleted
			}
		}
		if i.Status == StatusCompleted && i.LocalStatus == StatusCancelled {
			return StatusUnknown, ""
		}
		return i.Status, ""
	default:
		return StatusUnknown, ""
	}
}

func openV1CancelReviewOpen(reviewStatus string) bool {
	return reviewStatus == openV1CancelReviewPending || reviewStatus == openV1CancelReviewPendingReview
}

func openV1CancelReviewWasDenied(reviewStatus string) bool {
	return reviewStatus == openV1CancelReviewRejected || reviewStatus == openV1CancelReviewDenied
}

func openV1CancellationUnconfirmed(localStatus, reviewStatus string) bool {
	return openV1CancelReviewOpen(reviewStatus) || openV1CancelReviewWasDenied(reviewStatus) ||
		localStatus == openV1StatusCancelPending || localStatus == openV1StatusCancelRequested
}

func openV1CancelPending(localStatus, reviewStatus string) bool {
	return !openV1CancelReviewWasDenied(reviewStatus) && (openV1CancellationUnconfirmed(localStatus, reviewStatus) ||
		reviewStatus == openV1CancelReviewApproved)
}

func openV1Nonterminal(status string) bool {
	return status == StatusPending || status == StatusSubmitting || status == StatusUnknown
}

func (c *Client) cancelOpenV1Invoice(ctx context.Context, baseURL, apiKey, orderID, reason string) (*InvoiceSnapshot, error) {
	if !validOrderID(orderID) {
		return nil, errors.New("invalid invoice order ID")
	}
	var body any
	if strings.TrimSpace(reason) != "" {
		body = struct {
			Reason string `json:"reason"`
		}{Reason: reason}
	}
	var result struct {
		ID           string `json:"id"`
		Queued       bool   `json:"queued"`
		Replayed     bool   `json:"replayed"`
		LocalStatus  string `json:"localStatus"`
		ReviewStatus string `json:"reviewStatus"`
		ReviewNote   string `json:"reviewNote"`
	}
	if _, err := c.doJSON(ctx, http.MethodPost, baseURL, apiKey, openV1InvoicePath(orderID)+"/cancel", body, &result); err != nil {
		return nil, err
	}
	if !validOpenV1ID(result.ID, apiKey) {
		return nil, errors.New("invoice upstream returned an invalid cancellation acknowledgement")
	}
	reviewStatus := safeErrorMetadata(result.ReviewStatus, apiKey)
	reviewNote := safeOpenV1Text(result.ReviewNote, apiKey, 2048)
	reviewDenied := openV1CancelReviewWasDenied(reviewStatus)
	cancelPending := !reviewDenied && (result.Queued || result.Replayed || openV1CancelPending(result.LocalStatus, reviewStatus))
	snapshot, err := c.getOpenV1Invoice(ctx, baseURL, apiKey, orderID)
	if err != nil {
		if !cancelPending && !reviewDenied {
			return nil, err
		}
		status, sourceStatus := StatusPending, StatusPending
		switch {
		case result.LocalStatus == openV1StatusUnknown:
			status, sourceStatus = StatusUnknown, openV1StatusUnknown
		case cancelPending && result.LocalStatus == openV1StatusCancelPending:
			sourceStatus = result.LocalStatus
		case cancelPending:
			sourceStatus = openV1StatusCancelRequested
		}
		return sealOpenV1Snapshot(InvoiceSnapshot{
			ID: result.ID, Request: CreateInvoiceRequest{OrderID: orderID},
			Status: status, SourceStatus: sourceStatus, CancelPending: cancelPending, Replayed: result.Replayed,
			CancelReviewStatus: reviewStatus, CancelReviewNote: reviewNote,
		})
	}
	if snapshot.ID != result.ID {
		return nil, errors.New("invoice upstream returned different cancellation and invoice IDs")
	}
	if openV1Nonterminal(snapshot.Status) {
		if snapshot.CancelReviewStatus == "" {
			snapshot.CancelReviewStatus = reviewStatus
			snapshot.CancelReviewNote = reviewNote
		}
		snapshot.CancelPending = !openV1CancelReviewWasDenied(snapshot.CancelReviewStatus) && (snapshot.CancelPending || cancelPending)
	}
	snapshot.Replayed = result.Replayed
	return sealOpenV1Snapshot(*snapshot)
}

func validOpenV1ID(value, apiKey string) bool {
	return value != "" && safeErrorMetadata(value, apiKey) == value
}

func validOpenV1ProductID(value, apiKey string) bool {
	return value != "" && safeOpenV1Text(value, apiKey, 128) == value
}

func safeOpenV1Text(value, apiKey string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) > limit || strings.Contains(value, strings.TrimSpace(apiKey)) || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return ""
	}
	return value
}

func unixOpenV1Time(value time.Time) int64 {
	if value.IsZero() {
		return 0
	}
	return value.Unix()
}

func sealOpenV1Snapshot(snapshot InvoiceSnapshot) (*InvoiceSnapshot, error) {
	data, err := json.Marshal(snapshot)
	if err != nil {
		return nil, errors.New("could not store invoice upstream snapshot")
	}
	snapshot.RawJSON = data
	return &snapshot, nil
}
