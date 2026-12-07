package service

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var errInvoiceInvalidSnapshot = infraerrors.ServiceUnavailable("INVOICE_INVALID_UPSTREAM_STATE", "upstream invoice state could not be verified")

const (
	invoiceUpstreamLeaseSeconds    = 60
	invoiceSubmissionRetryTimeout  = 45 * time.Second
	invoiceSubmissionRetryInterval = 2 * time.Minute
	invoiceUserSyncCooldownSeconds = 30
)

var (
	errInvoiceOrderNoLongerEligible = infraerrors.Conflict("INVOICE_ORDER_NO_LONGER_ELIGIBLE", "a linked payment order no longer qualifies for invoicing")
	errInvoiceRetryTooSoon          = infraerrors.Conflict("INVOICE_RETRY_TOO_SOON", "wait at least two minutes after the last submission attempt before retrying")
)

func invoicePersistContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
}

func configuredInvoiceSource(cfg InvoiceConfig) bool {
	return invoice.BaseURLOrigin(cfg.BaseURL) != "" && cfg.APIKey != "" && cfg.AccountScope != ""
}

func invoiceSourceMatches(req *InvoiceRequest, cfg InvoiceConfig) bool {
	return configuredInvoiceSource(cfg) && (req.InvoiceOptionID != "") == invoice.IsOpenV1(cfg.BaseURL) &&
		req.UpstreamOrigin == invoice.BaseURLOrigin(cfg.BaseURL) && req.upstreamAccount == cfg.AccountScope
}

func (s *InvoiceService) invoiceForOperation(ctx context.Context, userID, id int64) (*InvoiceRequest, error) {
	if userID > 0 {
		if _, err := s.userBalance(ctx, s.db, userID, false); err != nil {
			return nil, err
		}
	}
	return scanInvoice(s.db.QueryRowContext(ctx, "SELECT "+invoiceColumns+
		" FROM invoice_requests WHERE id = $1 AND ($2 = 0 OR user_id = $2)", id, userID))
}

func lockInvoiceOwner(ctx context.Context, tx *sql.Tx, userID int64) error {
	// Keep the same balance -> invoice -> payment/link order used at creation.
	// An owner who was deactivated after paying still has a ledger to reconcile.
	var lockedID int64
	return tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&lockedID)
}

func validateInvoiceSubmissionOrders(ctx context.Context, tx *sql.Tx, req *InvoiceRequest) error {
	if err := attachInvoiceOrders(ctx, tx, []*InvoiceRequest{req}); err != nil {
		return err
	}
	if len(req.Orders) != req.OrderCount || len(req.Orders) == 0 {
		return errInvoiceOrderNoLongerEligible
	}
	ids := make([]int64, 0, len(req.Orders))
	for _, linked := range req.Orders {
		if !linked.Active || linked.UserID != req.UserID {
			return errInvoiceOrderNoLongerEligible
		}
		ids = append(ids, linked.PaymentOrderID)
	}
	orders, err := invoicePaymentOrders(ctx, tx, req.UserID, ids, true)
	if err != nil {
		return err
	}
	if len(orders) != len(ids) {
		return errInvoiceOrderNoLongerEligible
	}
	for i, order := range orders {
		if !order.Eligible || order.Active == nil || order.Active.InvoiceRequestID != req.ID ||
			order.ID != ids[i] || !order.Paid.Equal(req.Orders[i].OrderPayAmountCNY.Decimal) {
			return errInvoiceOrderNoLongerEligible
		}
	}
	return nil
}

func (s *InvoiceService) claimInvoiceApproval(ctx context.Context, adminID, id int64) (*InvoiceRequest, InvoiceConfig, error) {
	initial, err := s.invoiceForOperation(ctx, 0, id)
	if err != nil {
		return nil, InvoiceConfig{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, InvoiceConfig{}, err
	}
	defer func() { _ = tx.Rollback() }()
	cfg, err := s.invoiceConfigInTx(ctx, tx)
	if err != nil {
		return nil, cfg, err
	}
	if !configuredInvoiceSource(cfg) {
		return nil, cfg, infraerrors.Conflict("INVOICE_PROVIDER_UNCONFIGURED", "configure the upstream invoice service before submitting")
	}
	if err := lockInvoiceOwner(ctx, tx, initial.UserID); err != nil {
		return nil, cfg, err
	}
	req, err := scanInvoice(tx.QueryRowContext(ctx, "SELECT "+invoiceColumns+" FROM invoice_requests WHERE id = $1 FOR UPDATE", id))
	if err != nil {
		return nil, cfg, err
	}
	if req.Status != InvoiceStatusPendingReview || req.submissionToken != "" || req.FeeRefunded {
		return nil, cfg, ErrInvoiceState
	}
	var operationToken string
	if req.InvoiceOptionID != "" || invoice.IsOpenV1(cfg.BaseURL) {
		if !invoiceSourceMatches(req, cfg) {
			return nil, cfg, infraerrors.Conflict("INVOICE_UPSTREAM_SOURCE_CHANGED", "this invoice belongs to a different upstream configuration")
		}
		if err := validateInvoiceProductTaxID(req.BuyerTaxID, req.Category); err != nil {
			return nil, cfg, err
		}
		operationToken = uuid.NewString()
	}
	if err := validateInvoiceSubmissionOrders(ctx, tx, req); err != nil {
		return nil, cfg, err
	}
	claimed, err := scanInvoice(tx.QueryRowContext(ctx, `
		UPDATE invoice_requests SET status = $2, reviewed_by = $3, reviewed_at = clock_timestamp(), last_error = '',
			upstream_origin = $4, upstream_account = $5, submission_token = $6, updated_at = clock_timestamp(),
			upstream_operation_token = $7,
			upstream_operation_until = CASE WHEN $7::varchar <> '' THEN clock_timestamp() + make_interval(secs => $8) END
		WHERE id = $1 RETURNING `+invoiceColumns,
		id, InvoiceStatusSubmitting, adminID, invoice.BaseURLOrigin(cfg.BaseURL), cfg.AccountScope, uuid.NewString(),
		operationToken, invoiceUpstreamLeaseSeconds))
	if err != nil {
		return nil, cfg, err
	}
	if err := recordInvoiceAudit(ctx, tx, id, adminID, "APPROVAL_SUBMITTING", req.InvoiceOptionID); err != nil {
		return nil, cfg, err
	}
	if err := tx.Commit(); err != nil {
		return nil, cfg, err
	}
	claimed.operationToken = operationToken
	return claimed, cfg, nil
}

func (s *InvoiceService) Approve(ctx context.Context, adminID, id int64) (*InvoiceRequest, error) {
	claimed, cfg, err := s.claimInvoiceApproval(ctx, adminID, id)
	if err != nil {
		return nil, err
	}
	defer s.releaseInvoiceOperation(ctx, claimed, 0)
	return s.submitInvoice(ctx, adminID, claimed, cfg)
}

func retryableInvoiceSubmission(req *InvoiceRequest) bool {
	return req.InvoiceOptionID != "" && req.Status == InvoiceStatusUnknown && req.submissionToken != "" &&
		req.ReviewedBy != nil && *req.ReviewedBy > 0 && req.ReviewedAt != nil && !req.FeeRefunded &&
		req.SubmittedAt == nil && req.UpstreamInvoiceID == "" && req.ApplicationNo == ""
}

// RetrySubmission first reconciles the original trade number. The existing
// operation lease covers both provider calls, and the shared submission path
// uses the persisted payload to derive the original provider idempotency key.
func (s *InvoiceService) RetrySubmission(ctx context.Context, adminID, id int64) (*InvoiceRequest, error) {
	if adminID <= 0 {
		return nil, ErrInvoiceState
	}
	ctx, cancel := context.WithTimeout(ctx, invoiceSubmissionRetryTimeout)
	defer cancel()
	initial, err := s.invoiceForOperation(ctx, 0, id)
	if err != nil {
		return nil, err
	}
	if !retryableInvoiceSubmission(initial) {
		return nil, ErrInvoiceState
	}
	req, err := s.acquireInvoiceOperation(ctx, initial)
	if err != nil {
		return nil, err
	}
	cooldownSeconds := 0
	defer func() { s.releaseInvoiceOperation(ctx, req, cooldownSeconds) }()
	cfg, err := s.recordInvoiceSubmissionRetry(ctx, req, adminID, nil)
	if err != nil {
		return nil, err
	}
	cooldownSeconds = 3
	started := time.Now()
	snapshot, err := s.upstream.GetInvoice(ctx, cfg.BaseURL, cfg.APIKey, req.InvoiceNo)
	if err == nil {
		if snapshot == nil || snapshot.ID == "" || snapshot.Request.Amount == "" {
			return nil, errInvoiceInvalidSnapshot
		}
		persistCtx, cancelPersist := invoicePersistContext(ctx)
		defer cancelPersist()
		return s.applyInvoiceSnapshot(persistCtx, req, cfg, snapshot, nil, "", false)
	}
	var missing interface{ IsOpenV1InvoiceNotFound() bool }
	if !errors.As(err, &missing) || !missing.IsOpenV1InvoiceNotFound() {
		logInvoiceCallError("retry_lookup", req.InvoiceNo, started, err)
		return nil, infraerrors.ServiceUnavailable("INVOICE_SYNC_FAILED", "the upstream status could not be confirmed").WithCause(err)
	}
	if _, err := s.recordInvoiceSubmissionRetry(ctx, req, adminID, &cfg); err != nil {
		return nil, err
	}
	return s.submitInvoice(ctx, adminID, req, cfg)
}

func (s *InvoiceService) recordInvoiceSubmissionRetry(ctx context.Context, req *InvoiceRequest, adminID int64, lookupConfig *InvoiceConfig) (InvoiceConfig, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return InvoiceConfig{}, err
	}
	defer func() { _ = tx.Rollback() }()
	cfg, err := s.invoiceConfigInTx(ctx, tx)
	if err != nil {
		return cfg, err
	}
	if lookupConfig != nil {
		if err := lockInvoiceOwner(ctx, tx, req.UserID); err != nil {
			return cfg, err
		}
	}
	current, err := scanInvoice(tx.QueryRowContext(ctx, "SELECT "+invoiceColumns+" FROM invoice_requests WHERE id = $1 FOR UPDATE", req.ID))
	if err != nil {
		return cfg, err
	}
	if !retryableInvoiceSubmission(current) || current.submissionToken != req.submissionToken {
		return cfg, ErrInvoiceState
	}
	if current.storedOperationToken != req.operationToken {
		return cfg, ErrInvoiceSyncBusy
	}
	if !invoiceSourceMatches(current, cfg) || (lookupConfig != nil &&
		(cfg.BaseURL != lookupConfig.BaseURL || cfg.APIKey != lookupConfig.APIKey)) {
		return cfg, infraerrors.Conflict("INVOICE_UPSTREAM_SOURCE_CHANGED", "this invoice belongs to a different upstream configuration")
	}
	action := "SUBMISSION_RETRY_LOOKUP"
	if lookupConfig == nil {
		var tooSoon bool
		if err := tx.QueryRowContext(ctx, `SELECT $2::timestamptz > clock_timestamp() - make_interval(secs => $3) OR EXISTS (
			SELECT 1 FROM invoice_request_audits WHERE invoice_request_id = $1 AND action = 'SUBMISSION_RETRY_SUBMITTING'
				AND created_at > clock_timestamp() - make_interval(secs => $3))`, req.ID, *current.ReviewedAt,
			int(invoiceSubmissionRetryInterval/time.Second)).Scan(&tooSoon); err != nil {
			return cfg, err
		}
		if tooSoon {
			return cfg, errInvoiceRetryTooSoon
		}
	} else {
		if err := validateInvoiceProductTaxID(current.BuyerTaxID, current.Category); err != nil {
			return cfg, err
		}
		if err := validateInvoiceSubmissionOrders(ctx, tx, current); err != nil {
			return cfg, err
		}
		action = "SUBMISSION_RETRY_SUBMITTING"
	}
	if err := recordInvoiceAudit(ctx, tx, req.ID, adminID, action, ""); err != nil {
		return cfg, err
	}
	return cfg, tx.Commit()
}

func (s *InvoiceService) submitInvoice(ctx context.Context, adminID int64, claimed *InvoiceRequest, cfg InvoiceConfig) (*InvoiceRequest, error) {
	request := invoice.CreateInvoiceRequest{
		OrderID: claimed.InvoiceNo, Buyer: invoice.Buyer{Name: claimed.BuyerName, TaxID: claimed.BuyerTaxID},
		Amount: claimed.InvoiceAmountCNY.StringFixed(2), Item: claimed.ItemName, Category: claimed.Category,
		Seller: claimed.Seller, TaxRate: claimed.TaxRate, Specification: claimed.Specification,
		Unit: claimed.Unit, Remark: claimed.Remark, InvoiceOptionID: claimed.InvoiceOptionID,
	}
	started := time.Now()
	snapshot, err := s.upstream.CreateInvoice(ctx, cfg.BaseURL, cfg.APIKey, request)
	persistCtx, cancel := invoicePersistContext(ctx)
	defer cancel()
	if err == nil && claimed.Status == InvoiceStatusUnknown &&
		(snapshot == nil || snapshot.ID == "" || snapshot.Request.Amount == "") {
		err = errInvoiceInvalidSnapshot
	}
	if err == nil {
		var updated *InvoiceRequest
		updated, err = s.applyInvoiceSnapshot(persistCtx, claimed, cfg, snapshot, nil, "", false)
		if err == nil {
			return updated, nil
		}
	}
	logInvoiceCallError("create", claimed.InvoiceNo, started, err)
	var upstreamErr *invoice.UpstreamError
	isUpstreamError := errors.As(err, &upstreamErr)
	productInactive := isUpstreamError && upstreamErr.Code == "CONFIG_VERSION_INACTIVE"
	if claimed.InvoiceOptionID != "" && productInactive && upstreamErr.StatusCode == http.StatusUnprocessableEntity {
		s.invalidateInvoiceProviderOptions(persistCtx, cfg)
	}
	// A rejection of a retry does not establish the outcome of the first POST.
	rejected := claimed.Status == InvoiceStatusSubmitting && isUpstreamError && upstreamErr.IsDefiniteRejection()
	errText := invoiceSafeFailure(err)
	if err := s.saveInvoiceSubmissionFailure(persistCtx, claimed, adminID, rejected, errText); err != nil {
		return nil, err
	}
	if rejected {
		if productInactive {
			return nil, infraerrors.Conflict("INVOICE_PRODUCT_INACTIVE", "the selected invoice product is no longer active; review this application")
		}
		return nil, infraerrors.Conflict("INVOICE_UPSTREAM_REJECTED", "upstream explicitly did not accept the invoice; the application is available for review")
	}
	return nil, infraerrors.ServiceUnavailable("INVOICE_UPSTREAM_UNCERTAIN", "upstream submission outcome is uncertain; sync the invoice before taking further action")
}

func invoiceSafeFailure(err error) string {
	var upstreamErr *invoice.UpstreamError
	if errors.As(err, &upstreamErr) {
		return upstreamErr.Error()
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "upstream request was interrupted"
	}
	if errors.Is(err, errInvoiceInvalidSnapshot) {
		return "upstream invoice state could not be verified"
	}
	return "upstream operation could not be confirmed"
}

func logInvoiceCallError(operation, invoiceNo string, started time.Time, err error) {
	fields := []any{"operation", operation, "invoice_no", invoiceNo,
		"duration_ms", time.Since(started).Milliseconds(), "error", invoiceSafeFailure(err)}
	var upstreamErr *invoice.UpstreamError
	if errors.As(err, &upstreamErr) {
		fields = append(fields, "http_status", upstreamErr.StatusCode)
		if upstreamErr.Code != "" {
			fields = append(fields, "upstream_error_code", upstreamErr.Code)
		}
		if upstreamErr.RequestID != "" {
			fields = append(fields, "upstream_request_id", upstreamErr.RequestID)
		}
	}
	slog.Warn("invoice upstream operation failed", fields...)
}

func (s *InvoiceService) saveInvoiceSubmissionFailure(ctx context.Context, req *InvoiceRequest, adminID int64, rejected bool, message string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	status, action := InvoiceStatusUnknown, "SUBMISSION_UNKNOWN"
	if req.Status == InvoiceStatusUnknown {
		action = "SUBMISSION_RETRY_UNKNOWN"
	}
	if rejected {
		status, action = InvoiceStatusPendingReview, "SUBMISSION_NOT_ACCEPTED"
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE invoice_requests SET status = $4, last_error = $5, updated_at = NOW(),
			submission_token = CASE WHEN $6 THEN '' ELSE submission_token END,
			upstream_origin = CASE WHEN $6 AND invoice_option_id = '' THEN '' ELSE upstream_origin END,
			upstream_account = CASE WHEN $6 AND invoice_option_id = '' THEN '' ELSE upstream_account END
		WHERE id = $1 AND submission_token = $2 AND status = $3 AND submitted_at IS NULL
			AND ($7::varchar = '' OR upstream_operation_token = $7)`,
		req.ID, req.submissionToken, req.Status, status, message, rejected, req.operationToken)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 1 {
		if err := recordInvoiceAudit(ctx, tx, req.ID, adminID, action, message); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *InvoiceService) Reject(ctx context.Context, adminID, id int64, reason string) (*InvoiceRequest, error) {
	return s.closeLocalInvoice(ctx, adminID, id, InvoiceStatusRejected, reason)
}

func (s *InvoiceService) closeLocalInvoice(ctx context.Context, adminID, id int64, status, reason string) (*InvoiceRequest, error) {
	reason, err := invoiceText(reason, 500)
	if err != nil {
		return nil, err
	}
	if reason == "" {
		return nil, infraerrors.BadRequest("INVOICE_REASON_REQUIRED", "provide a reason for closing the invoice application")
	}
	initial, err := s.invoiceForOperation(ctx, 0, id)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockInvoiceOwner(ctx, tx, initial.UserID); err != nil {
		return nil, err
	}
	req, err := scanInvoice(tx.QueryRowContext(ctx, "SELECT "+invoiceColumns+" FROM invoice_requests WHERE id = $1 FOR UPDATE", id))
	if err != nil {
		return nil, err
	}
	if req.Status == status && req.submissionToken == "" {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return s.Get(ctx, 0, id)
	}
	if req.Status != InvoiceStatusPendingReview || req.submissionToken != "" {
		return nil, ErrInvoiceState
	}
	balanceChanged, err := releaseInvoiceOrders(ctx, tx, req, reason)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE invoice_requests SET status = $2, reviewed_by = $3, reviewed_at = NOW(), reject_reason = $4,
			fee_refunded = $5, fee_refunded_at = $6, fee_refund_reason = $7, refund_ledger_id = $8,
			last_error = '', updated_at = NOW() WHERE id = $1`,
		id, status, adminID, reason, req.FeeRefunded, req.FeeRefundedAt, req.FeeRefundReason, req.RefundLedgerID); err != nil {
		return nil, err
	}
	action := "REVIEW_REJECTED"
	if status == InvoiceStatusCancelled {
		action = "REVIEW_CANCELLED"
	}
	if err := recordInvoiceAudit(ctx, tx, id, adminID, action, reason); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if balanceChanged {
		s.invalidateInvoiceBalance(ctx, req.UserID)
	}
	return s.Get(ctx, 0, id)
}

func invoiceSyncAllowed(req *InvoiceRequest, userID int64) bool {
	if req.submissionToken == "" || req.Status == InvoiceStatusPendingReview {
		return false
	}
	if userID == 0 {
		return true
	}
	switch req.Status {
	case InvoiceStatusSubmitting, InvoiceStatusQueued, InvoiceStatusPending, InvoiceStatusUnknown:
		return req.RedFlushStatus != InvoiceRedFlushCompleted
	}
	return false
}

func (s *InvoiceService) Sync(ctx context.Context, userID, id int64) (*InvoiceRequest, error) {
	cfg, err := s.invoiceConfigForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	req, err := s.invoiceForOperation(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if !invoiceSyncAllowed(req, userID) {
		return nil, ErrInvoiceState
	}
	if !invoiceSourceMatches(req, cfg) {
		return nil, infraerrors.Conflict("INVOICE_UPSTREAM_SOURCE_CHANGED", "this invoice belongs to a different upstream configuration")
	}
	if req.InvoiceOptionID != "" || userID > 0 {
		req, err = s.acquireInvoiceOperation(ctx, req)
		if err != nil {
			return nil, err
		}
		if !invoiceSyncAllowed(req, userID) {
			s.releaseInvoiceOperation(ctx, req, 0)
			return nil, ErrInvoiceState
		}
		cooldownSeconds := 3
		if userID > 0 {
			cooldownSeconds = invoiceUserSyncCooldownSeconds
		}
		defer s.releaseInvoiceOperation(ctx, req, cooldownSeconds)
	}
	started := time.Now()
	var snap *invoice.InvoiceSnapshot
	if req.Status == InvoiceStatusSubmitting {
		snap, err = s.upstream.GetInvoice(ctx, cfg.BaseURL, cfg.APIKey, req.InvoiceNo)
	} else {
		snap, err = s.upstream.SyncInvoice(ctx, cfg.BaseURL, cfg.APIKey, req.InvoiceNo)
	}
	persistCtx, cancel := invoicePersistContext(ctx)
	defer cancel()
	if err != nil {
		logInvoiceCallError("sync", req.InvoiceNo, started, err)
		if req.Status == InvoiceStatusSubmitting && time.Since(req.UpdatedAt) > 2*time.Minute {
			// A process can disappear after claiming the order. Recover its
			// local state without assuming the missing upstream reply rejected it.
			if persistErr := s.saveInvoiceSubmissionFailure(persistCtx, req, 0, false, invoiceSafeFailure(err)); persistErr != nil {
				return nil, persistErr
			}
		} else if persistErr := s.recordInvoiceSyncFailure(persistCtx, req, err); persistErr != nil {
			return nil, persistErr
		}
		return nil, infraerrors.ServiceUnavailable("INVOICE_SYNC_FAILED", "the upstream status could not be confirmed").WithCause(err)
	}
	updated, err := s.applyInvoiceSnapshot(persistCtx, req, cfg, snap, nil, "", false)
	if err == nil && userID > 0 {
		hideInvoiceInternals(updated)
	}
	return updated, err
}

func (s *InvoiceService) acquireInvoiceOperation(ctx context.Context, req *InvoiceRequest) (*InvoiceRequest, error) {
	token := uuid.NewString()
	locked, err := scanInvoice(s.db.QueryRowContext(ctx, `
		UPDATE invoice_requests SET upstream_operation_token = $3,
			upstream_operation_until = clock_timestamp() + make_interval(secs => $4)
		WHERE id = $1 AND submission_token = $2
			AND (upstream_operation_until IS NULL OR upstream_operation_until <= clock_timestamp())
		RETURNING `+invoiceColumns, req.ID, req.submissionToken, token, invoiceUpstreamLeaseSeconds))
	if errors.Is(err, ErrInvoiceNotFound) {
		return nil, ErrInvoiceSyncBusy
	}
	if err != nil {
		return nil, err
	}
	locked.operationToken = token
	return locked, nil
}

func (s *InvoiceService) releaseInvoiceOperation(ctx context.Context, req *InvoiceRequest, cooldownSeconds int) {
	if req.operationToken == "" {
		return
	}
	ctx, cancel := invoicePersistContext(ctx)
	defer cancel()
	if _, err := s.db.ExecContext(ctx, `UPDATE invoice_requests
		SET upstream_operation_until = clock_timestamp() + make_interval(secs => $3), upstream_operation_token = ''
		WHERE id = $1 AND upstream_operation_token = $2`, req.ID, req.operationToken, cooldownSeconds); err != nil {
		slog.Warn("invoice upstream operation lease could not be released", "invoice_no", req.InvoiceNo, "error", err)
	}
}

func (s *InvoiceService) recordInvoiceSyncFailure(ctx context.Context, req *InvoiceRequest, cause error) error {
	_, err := s.db.ExecContext(ctx, `UPDATE invoice_requests SET last_error = $3, updated_at = NOW()
		WHERE id = $1 AND updated_at = $2 AND status <> 'SUBMITTING'
			AND ($4::varchar = '' OR upstream_operation_token = $4)`, req.ID, req.UpdatedAt, invoiceSafeFailure(cause), req.operationToken)
	return err
}

func (s *InvoiceService) Cancel(ctx context.Context, adminID, id int64, reason string) (*InvoiceRequest, error) {
	reason, err := invoiceText(reason, 500)
	if err != nil {
		return nil, err
	}
	req, err := s.invoiceForOperation(ctx, 0, id)
	if err != nil {
		return nil, err
	}
	switch req.Status {
	case InvoiceStatusPendingReview:
		if reason == "" {
			reason = "管理员取消申请"
		}
		return s.closeLocalInvoice(ctx, adminID, id, InvoiceStatusCancelled, reason)
	case InvoiceStatusCancelled:
		return s.Get(ctx, 0, id)
	case InvoiceStatusQueued, InvoiceStatusPending:
	default:
		return nil, ErrInvoiceState
	}
	cfg, err := s.config.Load(ctx)
	if err != nil {
		return nil, err
	}
	if req.submissionToken == "" || !invoiceSourceMatches(req, cfg) {
		return nil, infraerrors.Conflict("INVOICE_UPSTREAM_SOURCE_CHANGED", "this invoice belongs to a different upstream configuration")
	}
	if req.InvoiceOptionID != "" {
		req, err = s.acquireInvoiceOperation(ctx, req)
		if err != nil {
			return nil, err
		}
		defer s.releaseInvoiceOperation(ctx, req, 0)
		if req.Status == InvoiceStatusCancelled || req.CancelPending {
			return s.Get(ctx, 0, id)
		}
		if req.CancelSyncRequired {
			return nil, infraerrors.Conflict("INVOICE_CANCEL_SYNC_REQUIRED", "sync this invoice before retrying cancellation")
		}
		if req.CancelReviewStatus == "REJECTED" || req.CancelReviewStatus == "DENIED" {
			return nil, infraerrors.Conflict("INVOICE_CANCEL_REJECTED", "the invoice provider declined cancellation")
		}
		if req.Status != InvoiceStatusQueued && req.Status != InvoiceStatusPending {
			return nil, ErrInvoiceState
		}
		if err := s.markInvoiceCancellation(ctx, req, adminID, reason); err != nil {
			return nil, err
		}
	} else if _, err := s.db.ExecContext(ctx, `
		INSERT INTO invoice_request_audits (invoice_request_id, actor_id, action, detail)
		VALUES ($1, $2, 'CANCELLATION_REQUESTED', $3)`, id, adminID, reason); err != nil {
		return nil, err
	}
	started := time.Now()
	var snap *invoice.InvoiceSnapshot
	if cancelWithReason, ok := s.upstream.(interface {
		CancelInvoiceWithReason(context.Context, string, string, string, string) (*invoice.InvoiceSnapshot, error)
	}); ok && req.InvoiceOptionID != "" {
		snap, err = cancelWithReason.CancelInvoiceWithReason(ctx, cfg.BaseURL, cfg.APIKey, req.InvoiceNo, reason)
	} else {
		snap, err = s.upstream.CancelInvoice(ctx, cfg.BaseURL, cfg.APIKey, req.InvoiceNo)
	}
	persistCtx, cancel := invoicePersistContext(ctx)
	defer cancel()
	if err != nil {
		logInvoiceCallError("cancel", req.InvoiceNo, started, err)
		if persistErr := s.recordInvoiceSyncFailure(persistCtx, req, err); persistErr != nil {
			return nil, persistErr
		}
		return nil, infraerrors.ServiceUnavailable("INVOICE_CANCEL_UNCONFIRMED", "upstream has not confirmed cancellation; sync the invoice before retrying")
	}
	return s.applyInvoiceSnapshot(persistCtx, req, cfg, snap, nil, "", false)
}

func (s *InvoiceService) markInvoiceCancellation(ctx context.Context, req *InvoiceRequest, adminID int64, reason string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var id int64
	err = tx.QueryRowContext(ctx, `UPDATE invoice_requests SET cancel_sync_required = TRUE
		WHERE id = $1 AND upstream_operation_token = $2 RETURNING id`, req.ID, req.operationToken).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvoiceSyncBusy
	}
	if err != nil {
		return err
	}
	if err := recordInvoiceAudit(ctx, tx, id, adminID, "CANCELLATION_REQUESTED", reason); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *InvoiceService) Download(ctx context.Context, userID, id int64, format string) (*invoice.DownloadResult, error) {
	if format == "" {
		format = "pdf"
	}
	if format != "pdf" && format != "original" {
		return nil, infraerrors.BadRequest("INVOICE_INVALID_DOWNLOAD_FORMAT", "select pdf or original")
	}
	cfg, err := s.invoiceConfigForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	req, err := s.invoiceForOperation(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if req.Status != InvoiceStatusCompleted || !req.Downloadable || req.RedFlushStatus == InvoiceRedFlushCompleted {
		return nil, ErrInvoiceNotDownloadable
	}
	if !invoiceSourceMatches(req, cfg) {
		return nil, infraerrors.Conflict("INVOICE_UPSTREAM_SOURCE_CHANGED", "this invoice belongs to a different upstream configuration")
	}
	started := time.Now()
	result, err := s.upstream.DownloadInvoice(ctx, cfg.BaseURL, cfg.APIKey, req.InvoiceNo, format)
	if err != nil {
		logInvoiceCallError("download", req.InvoiceNo, started, err)
		var upstreamErr *invoice.UpstreamError
		if format == "pdf" && (errors.Is(err, invoice.ErrPDFUnavailable) ||
			(errors.As(err, &upstreamErr) && strings.EqualFold(upstreamErr.Code, "pdf_unavailable"))) {
			return nil, infraerrors.Conflict("PDF_UNAVAILABLE", "PDF is unavailable; download the original invoice file")
		}
		return nil, infraerrors.ServiceUnavailable("INVOICE_DOWNLOAD_FAILED", "the upstream invoice file is unavailable")
	}
	var stillDownloadable bool
	if err := s.db.QueryRowContext(ctx, `SELECT status = 'COMPLETED' AND downloadable AND red_flush_status <> 'COMPLETED'
		FROM invoice_requests WHERE id = $1`, id).Scan(&stillDownloadable); err != nil {
		return nil, err
	}
	if !stillDownloadable {
		return nil, ErrInvoiceNotDownloadable
	}
	return result, nil
}

func (s *InvoiceService) ApplyWebhook(ctx context.Context, event *invoice.WebhookEvent, expectedSecret string) error {
	if event == nil {
		return infraerrors.BadRequest("INVOICE_INVALID_WEBHOOK", "invalid invoice webhook")
	}
	if event.Type == invoice.EventWebhookTest {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		cfg, err := s.invoiceConfigInTx(ctx, tx)
		if err != nil {
			return err
		}
		if err := checkInvoiceWebhookSecret(cfg, expectedSecret); err != nil {
			return err
		}
		if _, err := insertInvoiceEvent(ctx, tx, event, ""); err != nil {
			return err
		}
		return tx.Commit()
	}
	if event.Type != invoice.EventInvoiceUpdated && event.Type != invoice.EventInvoiceAccepted {
		return nil
	}
	if event.Sequence <= 0 {
		return infraerrors.BadRequest("INVOICE_INVALID_WEBHOOK", "invoice webhook sequence is invalid")
	}
	snap, err := invoice.DecodeInvoiceSnapshot(event.Data)
	if err != nil {
		return infraerrors.BadRequest("INVOICE_INVALID_WEBHOOK", "invalid invoice webhook snapshot")
	}
	req, err := scanInvoice(s.db.QueryRowContext(ctx, "SELECT "+invoiceColumns+
		" FROM invoice_requests WHERE invoice_no = $1", snap.Request.OrderID))
	if errors.Is(err, ErrInvoiceNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	persistCtx, cancel := invoicePersistContext(ctx)
	defer cancel()
	_, err = s.applyInvoiceSnapshot(persistCtx, req, InvoiceConfig{}, snap, event, expectedSecret, true)
	return err
}

func checkInvoiceWebhookSecret(cfg InvoiceConfig, expectedSecret string) error {
	if invoice.IsOpenV1(cfg.BaseURL) {
		return infraerrors.Conflict("INVOICE_WEBHOOK_UNSUPPORTED", "the invoice provider uses status polling")
	}
	if expectedSecret == "" || subtle.ConstantTimeCompare([]byte(cfg.WebhookSecret), []byte(expectedSecret)) != 1 {
		return infraerrors.Unauthorized("INVOICE_WEBHOOK_SECRET_CHANGED", "invoice webhook credentials have changed")
	}
	return nil
}

func insertInvoiceEvent(ctx context.Context, tx *sql.Tx, event *invoice.WebhookEvent, invoiceNo string) (bool, error) {
	result, err := tx.ExecContext(ctx, `
		INSERT INTO invoice_webhook_events (event_id, event_type, sequence, invoice_no)
		VALUES ($1,$2,$3,$4) ON CONFLICT (event_id) DO NOTHING`, event.ID, event.Type, event.Sequence, invoiceNo)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

func invoiceStatusFromSnapshot(status string) string {
	switch status = strings.ToUpper(strings.TrimSpace(status)); status {
	case InvoiceStatusQueued, InvoiceStatusPending, InvoiceStatusCompleted, InvoiceStatusRejected, InvoiceStatusCancelled:
		return status
	case InvoiceStatusSubmitting:
		return InvoiceStatusQueued
	case InvoiceStatusUnknown:
		return InvoiceStatusUnknown
	}
	return ""
}

func invoiceMayTransition(current, next string) bool {
	switch current {
	case InvoiceStatusSubmitting, InvoiceStatusUnknown, InvoiceStatusQueued:
		return next != "" && (current != InvoiceStatusQueued || next != InvoiceStatusUnknown)
	case InvoiceStatusPending:
		return next != InvoiceStatusQueued && next != InvoiceStatusUnknown && next != ""
	case InvoiceStatusCompleted:
		return next == InvoiceStatusCompleted
	case InvoiceStatusCancelled, InvoiceStatusRejected:
		return current == next
	}
	return false
}

func (s *InvoiceService) applyInvoiceSnapshot(
	ctx context.Context, initial *InvoiceRequest, cfg InvoiceConfig, snap *invoice.InvoiceSnapshot,
	event *invoice.WebhookEvent, secret string, webhook bool,
) (*InvoiceRequest, error) {
	if snap == nil || snap.Request.OrderID != initial.InvoiceNo || invoiceStatusFromSnapshot(snap.Status) == "" {
		return nil, errInvoiceInvalidSnapshot
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	currentCfg, err := s.invoiceConfigInTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	if webhook {
		if err := checkInvoiceWebhookSecret(currentCfg, secret); err != nil {
			return nil, err
		}
	} else if cfg.AccountScope != currentCfg.AccountScope || invoice.BaseURLOrigin(cfg.BaseURL) != invoice.BaseURLOrigin(currentCfg.BaseURL) {
		return nil, infraerrors.Conflict("INVOICE_UPSTREAM_SOURCE_CHANGED", "the upstream invoice configuration has changed")
	}
	if err := lockInvoiceOwner(ctx, tx, initial.UserID); err != nil {
		return nil, err
	}
	req, err := scanInvoice(tx.QueryRowContext(ctx, "SELECT "+invoiceColumns+" FROM invoice_requests WHERE id = $1 FOR UPDATE", initial.ID))
	if err != nil {
		return nil, err
	}
	if event != nil {
		fresh, err := insertInvoiceEvent(ctx, tx, event, req.InvoiceNo)
		if err != nil {
			return nil, err
		}
		if !fresh || event.Sequence <= req.LastWebhookSequence {
			return req, tx.Commit()
		}
	}
	if req.submissionToken == "" || req.Status == InvoiceStatusPendingReview || !invoiceSourceMatches(req, currentCfg) {
		if webhook {
			// A valid event still needs an authorized, source-bound application.
			return req, tx.Commit()
		}
		return nil, ErrInvoiceState
	}
	if !webhook && req.submissionToken != initial.submissionToken {
		return nil, ErrInvoiceState
	}
	if initial.operationToken != "" && req.storedOperationToken != initial.operationToken {
		return nil, ErrInvoiceSyncBusy
	}
	if req.UpstreamInvoiceID != "" && snap.ID != "" && req.UpstreamInvoiceID != snap.ID {
		return nil, errInvoiceInvalidSnapshot
	}
	if req.InvoiceOptionID != "" && snap.Request.Amount != "" {
		amount, err := decimal.NewFromString(snap.Request.Amount)
		if err != nil || !amount.Equal(req.InvoiceAmountCNY.Decimal) {
			return nil, errInvoiceInvalidSnapshot
		}
	}
	if event != nil {
		req.LastWebhookSequence = event.Sequence
	}
	if event == nil && req.LastWebhookSequence > initial.LastWebhookSequence && snap.UpdatedAt <= req.upstreamUpdatedAt {
		// A signed event committed after this request began. On timestamp
		// ties, keep its sequence-ordered snapshot and try again on next sync.
		if err := attachInvoiceOrders(ctx, tx, []*InvoiceRequest{req}); err != nil {
			return nil, err
		}
		return req, tx.Commit()
	}
	balanceChanged, err := updateInvoiceFromSnapshot(ctx, tx, req, snap)
	if err != nil {
		return nil, err
	}
	if err := attachInvoiceOrders(ctx, tx, []*InvoiceRequest{req}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if balanceChanged {
		s.invalidateInvoiceBalance(ctx, req.UserID)
	}
	return req, nil
}

func updateInvoiceFromSnapshot(ctx context.Context, tx *sql.Tx, req *InvoiceRequest, snap *invoice.InvoiceSnapshot) (bool, error) {
	now := time.Now().UTC()
	next := invoiceStatusFromSnapshot(snap.Status)
	redFlush := strings.EqualFold(strings.TrimSpace(snap.RedFlushStatus), InvoiceRedFlushCompleted)
	stale := req.upstreamUpdatedAt > 0 && (snap.UpdatedAt < req.upstreamUpdatedAt || snap.UpdatedAt == 0)
	v1 := req.InvoiceOptionID != ""
	if v1 && next != InvoiceStatusCompleted {
		redFlush = false
	}
	sourceStatus := strings.ToUpper(strings.TrimSpace(snap.Status))
	if v1 {
		if value, err := invoiceText(snap.SourceStatus, 32); err == nil && value != "" {
			sourceStatus = value
		}
	}
	transition := invoiceMayTransition(req.Status, next)
	// Preserve confirmed progress while recording subsequent uncertain V1 results.
	keepProgress := v1 && next == InvoiceStatusUnknown && (req.Status == InvoiceStatusQueued || req.Status == InvoiceStatusPending)
	applyRedFlush := req.Status == InvoiceStatusCompleted && redFlush
	if req.RedFlushStatus == InvoiceRedFlushCompleted || stale || (!transition && !keepProgress && !applyRedFlush) {
		_, err := tx.ExecContext(ctx, `UPDATE invoice_requests SET last_webhook_sequence = $2, last_synced_at = $3 WHERE id = $1`,
			req.ID, req.LastWebhookSequence, now)
		req.LastSyncedAt = &now
		return false, err
	}
	prevStatus, prevRedFlush := req.Status, req.RedFlushStatus
	if transition {
		req.Status = next
	}
	if transition || keepProgress {
		req.UpstreamStatus = sourceStatus
	}
	if redFlush {
		req.RedFlushStatus = InvoiceRedFlushCompleted
	}
	req.LastError, req.LastSyncedAt = "", &now
	req.UpdatedAt = now
	req.Downloadable = req.Status == InvoiceStatusCompleted && (req.Downloadable || snap.Downloadable) && !redFlush
	if v1 {
		req.Downloadable = req.Status == InvoiceStatusCompleted && snap.Downloadable && !redFlush
		if snap.ApplicationNo != "" {
			req.ApplicationNo = snap.ApplicationNo
		}
		if status, err := invoiceText(snap.CancelReviewStatus, 32); err == nil && status != "" {
			req.CancelReviewStatus = status
			req.CancelReviewNote = snap.CancelReviewNote
		} else if snap.CancelReviewNote != "" {
			req.CancelReviewNote = snap.CancelReviewNote
		}
		switch {
		case redFlush, req.Status == InvoiceStatusCompleted, req.Status == InvoiceStatusRejected, req.Status == InvoiceStatusCancelled,
			snap.CancelReviewStatus == "REJECTED", snap.CancelReviewStatus == "DENIED":
			req.CancelPending = false
		case snap.CancelPending:
			req.CancelPending = true
		}
		if next != InvoiceStatusUnknown || snap.CancelPending || snap.CancelReviewStatus == "REJECTED" || snap.CancelReviewStatus == "DENIED" {
			req.CancelSyncRequired = false
		}
	}
	req.UpstreamRefunded = req.UpstreamRefunded || snap.Refunded
	if snap.UpdatedAt > req.upstreamUpdatedAt {
		req.upstreamUpdatedAt = snap.UpdatedAt
	}
	if snap.ID != "" {
		req.UpstreamInvoiceID = snap.ID
	}
	if charge, err := decimal.NewFromString(snap.Charge); err == nil && charge.Exponent() >= -8 &&
		charge.Exponent() <= 17 && !charge.IsNegative() && charge.LessThan(decimal.New(1, 18)) {
		req.UpstreamChargeCNY = InvoiceDecimal{charge.Round(2)}
	}
	if len(snap.RawJSON) > 0 && json.Valid(snap.RawJSON) {
		req.UpstreamSnapshot = snap.RawJSON
	}
	if len(req.UpstreamSnapshot) == 0 {
		req.UpstreamSnapshot = json.RawMessage("{}")
	}
	if req.SubmittedAt == nil {
		req.SubmittedAt = &now
		if v1 && snap.CreatedAt > 0 {
			submitted := time.Unix(snap.CreatedAt, 0).UTC()
			req.SubmittedAt = &submitted
		}
	}
	if req.Status == InvoiceStatusCompleted && req.CompletedAt == nil {
		req.CompletedAt = &now
		if v1 && snap.CompletedAt > 0 {
			completed := time.Unix(snap.CompletedAt, 0).UTC()
			req.CompletedAt = &completed
		}
	}

	var reason string
	switch {
	case redFlush:
		reason = "已确认发票红冲"
	case req.Status == InvoiceStatusCancelled:
		reason = "上游确认取消"
	case req.Status == InvoiceStatusRejected:
		reason = "上游确认拒绝"
	}
	var balanceChanged bool
	var err error
	if reason != "" {
		balanceChanged, err = releaseInvoiceOrders(ctx, tx, req, reason)
		if err != nil {
			return false, err
		}
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE invoice_requests SET status = $2, upstream_status = $3, red_flush_status = $4, downloadable = $5,
			upstream_refunded = $6, upstream_updated_at = $7, upstream_invoice_id = $8, upstream_charge_cny = $9,
			upstream_snapshot = $10::jsonb, submitted_at = $11, completed_at = $12, fee_refunded = $13,
			fee_refunded_at = $14, fee_refund_reason = $15, refund_ledger_id = $16, last_error = '',
			last_synced_at = $17, last_webhook_sequence = $18, updated_at = $17,
			application_no = $19, cancel_pending = $20, cancel_review_status = $21, cancel_review_note = $22,
			cancel_sync_required = $23
		WHERE id = $1`,
		req.ID, req.Status, req.UpstreamStatus, req.RedFlushStatus, req.Downloadable, req.UpstreamRefunded, req.upstreamUpdatedAt,
		req.UpstreamInvoiceID, req.UpstreamChargeCNY.String(), string(req.UpstreamSnapshot), req.SubmittedAt, req.CompletedAt,
		req.FeeRefunded, req.FeeRefundedAt, req.FeeRefundReason, req.RefundLedgerID, now, req.LastWebhookSequence,
		req.ApplicationNo, req.CancelPending, req.CancelReviewStatus, req.CancelReviewNote, req.CancelSyncRequired)
	if err != nil {
		return false, err
	}
	if prevStatus != req.Status || prevRedFlush != req.RedFlushStatus {
		detail := fmt.Sprintf("%s → %s", prevStatus, req.Status)
		if prevRedFlush != req.RedFlushStatus {
			detail += " / " + req.RedFlushStatus
		}
		if err := recordInvoiceAudit(ctx, tx, req.ID, 0, "UPSTREAM_STATE_CHANGED", detail); err != nil {
			return false, err
		}
	}
	return balanceChanged, nil
}
