package service_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type missingOpenV1Invoice struct{}

func (missingOpenV1Invoice) Error() string                 { return "provider has no invoice for this trade" }
func (missingOpenV1Invoice) IsOpenV1InvoiceNotFound() bool { return true }

func TestInvoiceOpenV1PostgresSubmissionRecovery(t *testing.T) {
	db := testInvoicePostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var userID, adminID int64
	require.NoError(t, db.QueryRowContext(ctx, "INSERT INTO users(email,password_hash,balance) VALUES ('invoice-retry@example.test','test',100) RETURNING id").Scan(&userID))
	require.NoError(t, db.QueryRowContext(ctx, "INSERT INTO users(email,password_hash,balance) VALUES ('invoice-admin@example.test','test',100) RETURNING id").Scan(&adminID))
	const productID = "product-version:normal"
	cfg := &testInvoiceConfig{
		cfg: service.InvoiceConfig{Enabled: true, BaseURL: "https://invoice.example.test/api/v1/open/v1", APIKey: "fake", AccountScope: "account-A",
			DefaultItem: "服务费", SurchargePercent: decimal.NewFromInt(1), CNYToBalanceRate: decimal.NewFromInt(1), MinAmountCNY: decimal.New(1, -2)},
		products: []invoice.ProductOption{{ID: productID, Label: "普通发票", InvoiceCategory: "NORMAL", AllowedInvoiceItems: []string{"服务费"}}},
	}
	up := &testOpenV1InvoiceProvider{}
	svc := service.NewInvoiceService(db, cfg, up, nil, nil)
	place := func(t *testing.T, tradeNo string) *service.InvoiceRequest {
		t.Helper()
		var orderID int64
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO payment_orders (user_id, amount, pay_amount, order_type, payment_type,
			provider_snapshot, expires_at, paid_at, completed_at, status, out_trade_no)
			VALUES ($1,100,100,'balance','stripe','{"currency":"CNY"}',NOW(),NOW(),NOW(),'COMPLETED',$2) RETURNING id`, userID, tradeNo).Scan(&orderID))
		preview, err := svc.Preview(ctx, userID, service.InvoicePreviewInput{PaymentOrderIDs: []int64{orderID}, InvoiceOptionID: productID})
		require.NoError(t, err)
		req, replay, err := svc.Create(ctx, userID, service.InvoiceCreateInput{
			PaymentOrderIDs: []int64{orderID}, InvoiceOptionID: productID, IdempotencyKey: tradeNo,
			BuyerName: "测试企业", QuoteFingerprint: preview.QuoteFingerprint, Remark: "原申请备注", Specification: "标准", Unit: "次",
			AgreementVersion: service.InvoiceAgreementVersion,
		})
		require.NoError(t, err)
		require.False(t, replay)
		require.Empty(t, req.BuyerTaxID)
		return req
	}
	prepareUncertain := func(t *testing.T, req *service.InvoiceRequest) {
		t.Helper()
		up.createErr = context.DeadlineExceeded
		_, err := svc.Approve(ctx, adminID, req.ID)
		require.Equal(t, "INVOICE_UPSTREAM_UNCERTAIN", infraerrors.Reason(err))
	}
	clearCooldown := func(t *testing.T, id int64) {
		t.Helper()
		_, err := db.ExecContext(ctx, "UPDATE invoice_requests SET upstream_operation_until = NULL WHERE id = $1", id)
		require.NoError(t, err)
	}
	ageSubmission := func(t *testing.T, id int64) {
		t.Helper()
		_, err := db.ExecContext(ctx, "UPDATE invoice_requests SET reviewed_at = NOW() - INTERVAL '3 minutes' WHERE id = $1", id)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `UPDATE invoice_request_audits SET created_at = NOW() - INTERVAL '3 minutes'
			WHERE invoice_request_id = $1 AND action = 'SUBMISSION_RETRY_SUBMITTING'`, id)
		require.NoError(t, err)
		clearCooldown(t, id)
	}
	dispute := func(t *testing.T, req *service.InvoiceRequest, status string) {
		t.Helper()
		_, err := db.ExecContext(ctx, `INSERT INTO payment_stripe_disputes (provider_instance_id, livemode, stripe_dispute_id,
			charge_id, order_id, user_id, status, status_event_type, amount, currency, reason, last_event_at)
			VALUES (1,false,$1,'ch_test',$2,$3,$4,'charge.dispute.updated',10000,'cny','test',NOW())`,
			"dispute-"+req.InvoiceNo, req.Orders[0].PaymentOrderID, userID, status)
		require.NoError(t, err)
	}

	t.Run("approval rechecks recorded disputes", func(t *testing.T) {
		req := place(t, "dispute-before-approval")
		dispute(t, req, "charge_refunded")
		calls := up.createCalls
		_, err := svc.Approve(ctx, adminID, req.ID)
		require.Equal(t, "INVOICE_ORDER_NO_LONGER_ELIGIBLE", infraerrors.Reason(err))
		require.Equal(t, calls, up.createCalls)
		current, err := svc.Get(ctx, 0, req.ID)
		require.NoError(t, err)
		require.Equal(t, service.InvoiceStatusPendingReview, current.Status)
		require.Nil(t, current.ReviewedBy)
		current, err = svc.Reject(ctx, adminID, req.ID, "争议订单")
		require.NoError(t, err)
		require.True(t, current.FeeRefunded)
		require.False(t, current.Orders[0].Active)
	})

	t.Run("retry reconciliation validates identity before syncing", func(t *testing.T) {
		req := place(t, "retry-lookup-existing")
		prepareUncertain(t, req)
		calls := up.createCalls
		lookups := up.getCalls
		_, err := svc.RetrySubmission(ctx, adminID, req.ID)
		require.Equal(t, "INVOICE_RETRY_TOO_SOON", infraerrors.Reason(err))
		require.Equal(t, lookups, up.getCalls)
		ageSubmission(t, req.ID)
		up.getSnapshot = openV1TestSnapshot(req.InvoiceNo, invoice.StatusRejected, "FAILED_CONFIRMED", "")
		up.getSnapshot.Request.Amount = "10.00"
		_, err = svc.RetrySubmission(ctx, adminID, req.ID)
		require.Equal(t, "INVOICE_INVALID_UPSTREAM_STATE", infraerrors.Reason(err))
		current, err := svc.Get(ctx, 0, req.ID)
		require.NoError(t, err)
		require.Equal(t, service.InvoiceStatusUnknown, current.Status)
		require.False(t, current.FeeRefunded)
		require.True(t, current.Orders[0].Active)
		clearCooldown(t, req.ID)
		up.getSnapshot.Request.Amount = "100.00"
		current, err = svc.RetrySubmission(ctx, adminID, req.ID)
		require.NoError(t, err)
		require.Equal(t, service.InvoiceStatusRejected, current.Status)
		require.True(t, current.FeeRefunded)
		require.Equal(t, calls, up.createCalls)
		require.Equal(t, lookups+2, up.getCalls)
		up.getSnapshot = nil
	})

	t.Run("retry checks again after an authoritative lookup", func(t *testing.T) {
		req := place(t, "dispute-before-retry-post")
		prepareUncertain(t, req)
		ageSubmission(t, req.ID)
		up.getErr = missingOpenV1Invoice{}
		up.beforeGet = func() { dispute(t, req, "under_review") }
		defer func() { up.beforeGet = nil }()
		calls := up.createCalls
		_, err := svc.RetrySubmission(ctx, adminID, req.ID)
		require.Equal(t, "INVOICE_ORDER_NO_LONGER_ELIGIBLE", infraerrors.Reason(err))
		require.Equal(t, calls, up.createCalls)
		current, err := svc.Get(ctx, 0, req.ID)
		require.NoError(t, err)
		require.Equal(t, service.InvoiceStatusUnknown, current.Status)
		require.False(t, current.FeeRefunded)
		require.True(t, current.Orders[0].Active)
	})

	t.Run("retry only resubmits the original request and holds the operation lease", func(t *testing.T) {
		req := place(t, "retry-same-original-request")
		prepareUncertain(t, req)
		ageSubmission(t, req.ID)
		original := up.createRequest
		calls := up.createCalls
		lookups := up.getCalls
		cfg.cfg.AccountScope = "wrong-provider-scope"
		_, err := svc.RetrySubmission(ctx, adminID, req.ID)
		require.Equal(t, "INVOICE_UPSTREAM_SOURCE_CHANGED", infraerrors.Reason(err))
		require.Equal(t, lookups, up.getCalls)
		cfg.cfg.AccountScope = "account-A"
		up.getErr = &invoice.UpstreamError{StatusCode: http.StatusNotFound, Code: "NOT_FOUND"}
		_, err = svc.RetrySubmission(ctx, adminID, req.ID)
		require.Equal(t, "INVOICE_SYNC_FAILED", infraerrors.Reason(err))
		require.Equal(t, calls, up.createCalls)
		clearCooldown(t, req.ID)
		up.getErr = missingOpenV1Invoice{}
		up.createErr = &invoice.UpstreamError{StatusCode: http.StatusUnprocessableEntity, Code: "CONFIG_VERSION_INACTIVE"}
		invalidations := cfg.optionInvalidationCount
		_, err = svc.RetrySubmission(ctx, adminID, req.ID)
		require.Equal(t, "INVOICE_UPSTREAM_UNCERTAIN", infraerrors.Reason(err))
		require.Equal(t, invalidations+1, cfg.optionInvalidationCount)
		require.Equal(t, original, up.createRequest)
		require.Equal(t, calls+1, up.createCalls)
		current, err := svc.Get(ctx, 0, req.ID)
		require.NoError(t, err)
		require.Equal(t, service.InvoiceStatusUnknown, current.Status)
		require.False(t, current.FeeRefunded)
		require.True(t, current.Orders[0].Active)
		clearCooldown(t, req.ID)
		_, err = svc.RetrySubmission(ctx, adminID, req.ID)
		require.Equal(t, "INVOICE_RETRY_TOO_SOON", infraerrors.Reason(err))
		ageSubmission(t, req.ID)
		up.createErr = nil
		entered, release := make(chan struct{}), make(chan struct{})
		up.beforeGet = func() {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		defer func() {
			select {
			case <-release:
			default:
				close(release)
			}
		}()
		result := make(chan error, 1)
		go func() {
			_, retryErr := svc.RetrySubmission(ctx, adminID, req.ID)
			result <- retryErr
		}()
		select {
		case <-entered:
		case retryErr := <-result:
			t.Fatalf("retry returned before lookup: %v", retryErr)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		_, err = svc.RetrySubmission(ctx, adminID, req.ID)
		require.ErrorIs(t, err, service.ErrInvoiceSyncBusy)
		_, err = svc.Sync(ctx, userID, req.ID)
		require.ErrorIs(t, err, service.ErrInvoiceSyncBusy)
		close(release)
		require.NoError(t, <-result)
		up.beforeGet = nil
		require.Equal(t, calls+2, up.createCalls)
		require.Equal(t, original, up.createRequest)
		current, err = svc.Get(ctx, 0, req.ID)
		require.NoError(t, err)
		require.Equal(t, service.InvoiceStatusQueued, current.Status)
		require.False(t, current.FeeRefunded)
		require.True(t, current.Orders[0].Active)
		require.Equal(t, req.FeeLedgerID, current.FeeLedgerID)
		require.Equal(t, adminID, *current.ReviewedBy)
		var auditActions []string
		for _, item := range current.Audits {
			auditActions = append(auditActions, item.Action)
		}
		require.Contains(t, auditActions, "SUBMISSION_RETRY_LOOKUP")
		require.Contains(t, auditActions, "SUBMISSION_RETRY_SUBMITTING")
		require.Contains(t, auditActions, "SUBMISSION_RETRY_UNKNOWN")
	})
}
