package integration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type testInvoiceConfig struct {
	cfg                     service.InvoiceConfig
	products                []invoice.ProductOption
	optionInvalidationCount int
}

func (s *testInvoiceConfig) Load(context.Context) (service.InvoiceConfig, error) { return s.cfg, nil }
func (s *testInvoiceConfig) LoadInTx(context.Context, *sql.Tx) (service.InvoiceConfig, error) {
	return s.cfg, nil
}
func (s *testInvoiceConfig) ProviderOptions(context.Context, service.InvoiceConfig) (*invoice.OptionsResponse, error) {
	return &invoice.OptionsResponse{
		Rates:    map[string]decimal.Decimal{"EXEMPT": decimal.NewFromInt(6)},
		TaxRates: map[string][]string{"default_normal": {"EXEMPT"}},
		Products: s.products,
	}, nil
}

func (s *testInvoiceConfig) InvalidateProviderOptions(context.Context, service.InvoiceConfig) (service.InvoiceConfig, error) {
	s.optionInvalidationCount++
	return s.cfg, nil
}

type testOpenV1InvoiceProvider struct {
	testInvoiceProvider
	createRequest invoice.CreateInvoiceRequest
	getSnapshot   *invoice.InvoiceSnapshot
	getErr        error
	getCalls      int
	beforeGet     func()
	cancelResult  *invoice.InvoiceSnapshot
	cancelErr     error
	cancelReason  string
	cancelCalls   int
}

func (p *testOpenV1InvoiceProvider) CreateInvoice(_ context.Context, _, _ string, request invoice.CreateInvoiceRequest) (*invoice.InvoiceSnapshot, error) {
	p.createCalls++
	p.createRequest = request
	if p.createErr != nil {
		return nil, p.createErr
	}
	snapshot := openV1TestSnapshot(request.OrderID, invoice.StatusSubmitting, "SUBMITTING", "3.76")
	snapshot.Request.Amount = request.Amount
	return snapshot, nil
}

func (p *testOpenV1InvoiceProvider) GetInvoice(context.Context, string, string, string) (*invoice.InvoiceSnapshot, error) {
	p.getCalls++
	if p.beforeGet != nil {
		p.beforeGet()
	}
	return p.getSnapshot, p.getErr
}

func (p *testOpenV1InvoiceProvider) SyncInvoice(ctx context.Context, baseURL, key, orderID string) (*invoice.InvoiceSnapshot, error) {
	return p.GetInvoice(ctx, baseURL, key, orderID)
}

func (p *testOpenV1InvoiceProvider) CancelInvoiceWithReason(_ context.Context, _, _, _, reason string) (*invoice.InvoiceSnapshot, error) {
	p.cancelReason = reason
	p.cancelCalls++
	return p.cancelResult, p.cancelErr
}

func openV1TestSnapshot(orderID, status, rawStatus, charge string) *invoice.InvoiceSnapshot {
	return &invoice.InvoiceSnapshot{
		ID: "provider_" + orderID, ApplicationNo: "app-001", Request: invoice.CreateInvoiceRequest{OrderID: orderID},
		Status: status, SourceStatus: rawStatus, Charge: charge, Downloadable: status == invoice.StatusCompleted,
	}
}

func invoiceJSONFields(t *testing.T, value any) map[string]any {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(data, &fields))
	return fields
}

func assertInvoiceCustomerFeeJSON(t *testing.T, value any, rate, fee, feeBalance float64) map[string]any {
	t.Helper()
	fields := invoiceJSONFields(t, value)
	for _, key := range []string{"upstream_fee_rate", "surcharge_fee_rate", "upstream_charge_cny"} {
		require.NotContains(t, fields, key)
	}
	require.Equal(t, rate, fields["user_fee_rate"])
	require.Equal(t, fee, fields["fee_amount_cny"])
	require.Equal(t, feeBalance, fields["fee_balance_amount"])
	return fields
}

func TestInvoiceOpenV1PostgresLifecycle(t *testing.T) {
	db := testInvoicePostgres(t)
	ctx := context.Background()
	var userID int64
	require.NoError(t, db.QueryRowContext(ctx, "INSERT INTO users(email,password_hash,balance) VALUES ('invoice-open-v1@example.test','test',100) RETURNING id").Scan(&userID))
	newOrder := func(number, paid string) int64 {
		t.Helper()
		var id int64
		require.NoError(t, db.QueryRowContext(ctx, `
			INSERT INTO payment_orders (user_id, amount, pay_amount, order_type, payment_type, provider_snapshot,
				expires_at, paid_at, completed_at, status, out_trade_no)
			VALUES ($1,100,$2,'balance','alipay','{"currency":"CNY"}',NOW(),NOW(),NOW(),'COMPLETED',$3)
			RETURNING id`, userID, paid, number).Scan(&id))
		return id
	}
	const productID = "product-version:special"
	const baseURL = "https://invoice.example.test/api/v1/open/v1"
	const providerProductLabel = "电子专票 | 手续费3.75%"
	const providerCategoryName = "订阅服务 · 平台加收1.25％"
	cfg := &testInvoiceConfig{
		cfg: service.InvoiceConfig{Enabled: true, BaseURL: baseURL, APIKey: "fake", AccountScope: "account-A",
			DefaultItem: "站点默认项目", SurchargePercent: decimal.New(125, -2), CNYToBalanceRate: decimal.NewFromInt(1),
			MinAmountCNY: decimal.New(1, -2)},
		products: []invoice.ProductOption{
			{ID: productID, Label: providerProductLabel, InvoiceCategory: "SPECIAL", CategoryName: providerCategoryName,
				TaxRateBps: 600, IssuanceTiming: "24小时内，手续费3.75%",
				CustomerFeeRateBps: 375, MinAmountCent: "10000", MaxAmountCent: "15000", AllowedInvoiceItems: []string{"订阅服务费"}},
			{ID: "company-required:normal", Label: "企业普票", InvoiceCategory: "NORMAL", CompanyNameRequired: true,
				AllowCustomInvoiceItem: true, CustomerFeeRateBps: 100, MaxAmountCent: "9007199254741000"},
		},
	}
	up := &testOpenV1InvoiceProvider{}
	svc := service.NewInvoiceService(db, cfg, up, nil, nil)
	options, err := svc.GetOptions(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, "open_v1", options.Protocol)
	require.Len(t, options.Products, 2)
	require.Equal(t, productID, options.Products[0].InvoiceOptionID)
	require.EqualValues(t, 500, options.Products[0].UserFeeRateBps)
	require.Equal(t, "15000", options.Products[0].MaxAmountCent)
	optionsJSON := invoiceJSONFields(t, options)
	require.Equal(t, "invoice-notice-v1", optionsJSON["agreement_version"])
	for _, key := range []string{"upstream_rates", "platform_surcharge_rate_bps", "surcharge_percent"} {
		require.NotContains(t, optionsJSON, key)
	}
	productJSON := invoiceJSONFields(t, options.Products[0])
	require.NotContains(t, productJSON, "customer_fee_rate_bps")
	require.NotContains(t, productJSON, "platform_surcharge_rate_bps")
	require.EqualValues(t, 500, productJSON["user_fee_rate_bps"])
	require.Equal(t, "电子专票", productJSON["label"])
	require.Equal(t, "订阅服务", productJSON["category_name"])
	require.Equal(t, "24小时内", productJSON["issuance_timing"])
	providerOptions, err := cfg.ProviderOptions(ctx, cfg.cfg)
	require.NoError(t, err)
	adminOptionsJSON := invoiceJSONFields(t, service.InvoiceProviderDiagnostics{Options: providerOptions})
	adminOptions, ok := adminOptionsJSON["options"].(map[string]any)
	require.True(t, ok)
	adminProducts, ok := adminOptions["products"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, adminProducts)
	adminProductJSON, ok := adminProducts[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, providerProductLabel, adminProductJSON["label"])
	require.EqualValues(t, 375, adminProductJSON["customer_fee_rate_bps"])

	orderID := newOrder("v1-eligible", "100.01")
	previewInput := service.InvoicePreviewInput{PaymentOrderIDs: []int64{orderID}, InvoiceOptionID: productID}
	preview, err := svc.Preview(ctx, userID, previewInput)
	require.NoError(t, err)
	require.Equal(t, "10001", preview.ReceiptAmountCent)
	assertInvoiceCustomerFeeJSON(t, preview, 5, 5, 5)
	require.Len(t, preview.QuoteFingerprint, 64)
	previewInput.ItemName = "未允许的项目"
	_, err = svc.Preview(ctx, userID, previewInput)
	require.Equal(t, "INVOICE_INVALID_ITEM", infraerrors.Reason(err))
	previewInput.ItemName = ""
	previewInput.PaymentOrderIDs = []int64{newOrder("v1-below-min", "99.99")}
	_, err = svc.Preview(ctx, userID, previewInput)
	require.Equal(t, "INVOICE_AMOUNT_BELOW_MINIMUM", infraerrors.Reason(err))
	previewInput.PaymentOrderIDs = []int64{newOrder("v1-above-max", "150.01")}
	_, err = svc.Preview(ctx, userID, previewInput)
	require.Equal(t, "INVOICE_AMOUNT_ABOVE_MAXIMUM", infraerrors.Reason(err))

	input := service.InvoiceCreateInput{PaymentOrderIDs: []int64{orderID}, InvoiceOptionID: productID,
		IdempotencyKey: "v1-selected-product", QuoteFingerprint: preview.QuoteFingerprint, BuyerTaxID: "913100001234567890",
		Category: "normal", TaxRate: "0%", Seller: "ignored", AgreementVersion: options.AgreementVersion}
	for _, version := range []string{"", "invoice-notice-v0"} {
		unaccepted := input
		unaccepted.AgreementVersion = version
		record, replay, err := svc.Create(ctx, userID, unaccepted)
		require.ErrorIs(t, err, service.ErrInvoiceAgreementRequired)
		require.Nil(t, record)
		require.False(t, replay)
	}
	var invoiceCount, linkCount, ledgerCount int
	var unchangedBalance decimal.Decimal
	require.NoError(t, db.QueryRowContext(ctx, `SELECT balance,
		(SELECT COUNT(*) FROM invoice_requests WHERE user_id = $1),
		(SELECT COUNT(*) FROM invoice_request_orders WHERE user_id = $1),
		(SELECT COUNT(*) FROM redeem_codes WHERE used_by = $1)
		FROM users WHERE id = $1`, userID).Scan(&unchangedBalance, &invoiceCount, &linkCount, &ledgerCount))
	require.Equal(t, "100", unchangedBalance.String())
	require.Zero(t, invoiceCount)
	require.Zero(t, linkCount)
	require.Zero(t, ledgerCount)
	invalid := input
	invalid.InvoiceOptionID = "company-required:normal"
	_, _, err = svc.Create(ctx, userID, invalid)
	require.Equal(t, "INVOICE_INVALID_BUYER", infraerrors.Reason(err))
	invalid = input
	invalid.BuyerTaxID = ""
	_, _, err = svc.Create(ctx, userID, invalid)
	require.Equal(t, "INVOICE_INVALID_BUYER", infraerrors.Reason(err))
	invalid = input
	invalid.BuyerTaxID = "lowercase123456789"
	_, _, err = svc.Create(ctx, userID, invalid)
	require.Equal(t, "INVOICE_INVALID_BUYER", infraerrors.Reason(err))
	invalid = input
	invalid.QuoteFingerprint = ""
	_, _, err = svc.Create(ctx, userID, invalid)
	require.Equal(t, "INVOICE_OPTIONS_CHANGED", infraerrors.Reason(err))
	cfg.cfg.SurchargePercent = decimal.New(126, -2)
	_, _, err = svc.Create(ctx, userID, input)
	require.Equal(t, "INVOICE_OPTIONS_CHANGED", infraerrors.Reason(err))
	hints, err := svc.Eligibility(ctx, userID, []int64{orderID})
	require.NoError(t, err)
	require.True(t, hints[orderID].Eligible)
	cfg.cfg.SurchargePercent = decimal.New(125, -2)

	req, replay, err := svc.Create(ctx, userID, input)
	require.NoError(t, err)
	require.False(t, replay)
	require.Equal(t, service.InvoiceStatusPendingReview, req.Status)
	require.Equal(t, productID, req.InvoiceOptionID)
	require.Equal(t, providerProductLabel, req.InvoiceOptionLabel)
	require.Equal(t, "special", req.Category)
	require.Equal(t, providerCategoryName, req.CategoryName)
	require.Equal(t, "6%", req.TaxRate)
	require.Equal(t, "订阅服务费", req.ItemName)
	require.Empty(t, req.BuyerName)
	require.Empty(t, req.UpstreamOrigin)
	require.True(t, req.FeeDeducted)
	createJSON := assertInvoiceCustomerFeeJSON(t, req, 5, 5, 5)
	require.Equal(t, "电子专票", createJSON["invoice_option_label"])
	require.Equal(t, "订阅服务", createJSON["category_name"])
	require.NotContains(t, createJSON, "audits")
	input.QuoteFingerprint = ""
	for _, version := range []string{"", "invoice-notice-v0"} {
		replayInput := input
		replayInput.AgreementVersion = version
		same, replay, err := svc.Create(ctx, userID, replayInput)
		require.NoError(t, err)
		require.True(t, replay)
		require.Equal(t, req.ID, same.ID)
		require.Equal(t, createJSON, assertInvoiceCustomerFeeJSON(t, same, 5, 5, 5))
	}
	cfg.cfg.BaseURL = "https://invoice.example.test"
	_, err = svc.Approve(ctx, userID, req.ID)
	require.Equal(t, "INVOICE_UPSTREAM_SOURCE_CHANGED", infraerrors.Reason(err))
	require.Zero(t, up.createCalls)
	cfg.cfg.BaseURL = baseURL

	approved, err := svc.Approve(ctx, userID, req.ID)
	require.NoError(t, err)
	require.Equal(t, service.InvoiceStatusQueued, approved.Status)
	require.Equal(t, "app-001", approved.ApplicationNo)
	require.Equal(t, "3.76", approved.UpstreamChargeCNY.String())
	require.Equal(t, productID, up.createRequest.InvoiceOptionID)
	require.Equal(t, req.InvoiceNo, up.createRequest.OrderID)
	require.Equal(t, "100.01", up.createRequest.Amount)

	cfg.cfg.Enabled = false
	available, err := svc.Availability(ctx, userID)
	require.NoError(t, err)
	require.False(t, available)
	_, err = svc.GetOptions(ctx, userID)
	require.ErrorIs(t, err, service.ErrInvoiceDisabled)
	_, err = svc.Eligibility(ctx, userID, []int64{orderID})
	require.ErrorIs(t, err, service.ErrInvoiceDisabled)
	_, err = svc.Preview(ctx, userID, service.InvoicePreviewInput{PaymentOrderIDs: []int64{orderID}, InvoiceOptionID: productID})
	require.ErrorIs(t, err, service.ErrInvoiceDisabled)
	_, _, err = svc.Create(ctx, userID, input)
	require.ErrorIs(t, err, service.ErrInvoiceDisabled)
	_, err = svc.List(ctx, userID, service.InvoiceListFilter{})
	require.ErrorIs(t, err, service.ErrInvoiceDisabled)
	_, err = svc.Get(ctx, userID, req.ID)
	require.ErrorIs(t, err, service.ErrInvoiceDisabled)
	_, err = svc.Sync(ctx, userID, req.ID)
	require.ErrorIs(t, err, service.ErrInvoiceDisabled)
	require.Zero(t, up.getCalls)
	adminList, err := svc.List(ctx, 0, service.InvoiceListFilter{})
	require.NoError(t, err)
	require.EqualValues(t, 1, adminList.Total)
	adminRecord, err := svc.Get(ctx, 0, req.ID)
	require.NoError(t, err)
	require.Equal(t, approved.ApplicationNo, adminRecord.ApplicationNo)
	var accepted []service.InvoiceAuditEntry
	for _, entry := range adminRecord.Audits {
		if entry.Action == "AGREEMENT_ACCEPTED" {
			accepted = append(accepted, entry)
		}
	}
	require.Len(t, accepted, 1)
	require.Equal(t, "invoice-notice-v1", accepted[0].Detail)
	require.Equal(t, &userID, accepted[0].ActorID)
	require.False(t, accepted[0].CreatedAt.Before(adminRecord.CreatedAt))
	for _, record := range []any{adminList.Items[0], adminRecord} {
		adminJSON := invoiceJSONFields(t, record)
		require.Equal(t, providerProductLabel, adminJSON["invoice_option_label"])
		require.Equal(t, providerCategoryName, adminJSON["category_name"])
		require.EqualValues(t, 3.75, adminJSON["upstream_fee_rate"])
		require.EqualValues(t, 1.25, adminJSON["surcharge_fee_rate"])
		require.EqualValues(t, 3.76, adminJSON["upstream_charge_cny"])
	}
	cfg.cfg.Enabled = true
	available, err = svc.Availability(ctx, userID)
	require.NoError(t, err)
	require.True(t, available)
	userList, err := svc.List(ctx, userID, service.InvoiceListFilter{})
	require.NoError(t, err)
	require.EqualValues(t, 1, userList.Total)
	assertInvoiceCustomerFeeJSON(t, userList.Items[0], 5, 5, 5)
	userRecord, err := svc.Get(ctx, userID, req.ID)
	require.NoError(t, err)
	require.Equal(t, approved.ID, userRecord.ID)
	assertInvoiceCustomerFeeJSON(t, userRecord, 5, 5, 5)

	up.cancelErr = context.DeadlineExceeded
	_, err = svc.Cancel(ctx, userID, req.ID, "客户暂停开票")
	require.Equal(t, "INVOICE_CANCEL_UNCONFIRMED", infraerrors.Reason(err))
	current, err := svc.Get(ctx, 0, req.ID)
	require.NoError(t, err)
	require.True(t, current.CancelSyncRequired)
	require.False(t, current.FeeRefunded)
	_, err = svc.Cancel(ctx, userID, req.ID, "客户暂停开票")
	require.Equal(t, "INVOICE_CANCEL_SYNC_REQUIRED", infraerrors.Reason(err))
	require.Equal(t, 1, up.cancelCalls)

	up.getSnapshot = openV1TestSnapshot(req.InvoiceNo, invoice.StatusUnknown, "STATUS_UNKNOWN", "")
	current, err = svc.Sync(ctx, 0, req.ID)
	require.NoError(t, err)
	require.Equal(t, "STATUS_UNKNOWN", current.UpstreamStatus)
	require.Equal(t, service.InvoiceStatusQueued, current.Status)
	require.False(t, current.FeeRefunded)
	require.True(t, current.CancelSyncRequired)
	_, err = svc.Sync(ctx, 0, req.ID)
	require.ErrorIs(t, err, service.ErrInvoiceSyncBusy)

	resetCooldown := func(id int64) {
		t.Helper()
		_, err := db.ExecContext(ctx, `UPDATE invoice_requests SET upstream_operation_until = NULL WHERE id = $1`, id)
		require.NoError(t, err)
	}
	resetCooldown(req.ID)
	up.getSnapshot = openV1TestSnapshot(req.InvoiceNo, invoice.StatusPending, "PROCESSING", "")
	current, err = svc.Sync(ctx, userID, req.ID)
	require.NoError(t, err)
	require.Equal(t, "3.76", current.UpstreamChargeCNY.String())
	assertInvoiceCustomerFeeJSON(t, current, 5, 5, 5)
	var userCooldownActive bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT upstream_operation_until > NOW() + INTERVAL '20 seconds'
		FROM invoice_requests WHERE id = $1`, req.ID).Scan(&userCooldownActive))
	require.True(t, userCooldownActive)
	providerLookups := up.getCalls
	_, err = svc.Sync(ctx, userID, req.ID)
	require.ErrorIs(t, err, service.ErrInvoiceSyncBusy)
	require.Equal(t, providerLookups, up.getCalls)
	require.False(t, current.CancelSyncRequired)

	resetCooldown(req.ID)
	up.cancelErr = nil
	up.cancelResult = openV1TestSnapshot(req.InvoiceNo, invoice.StatusPending, "CANCEL_REQUESTED", "")
	up.cancelResult.CancelPending = true
	current, err = svc.Cancel(ctx, userID, req.ID, "客户暂停开票")
	require.NoError(t, err)
	require.Equal(t, "客户暂停开票", up.cancelReason)
	require.True(t, current.CancelPending)
	require.False(t, current.CancelSyncRequired)
	require.False(t, current.FeeRefunded)
	require.True(t, current.Orders[0].Active)
	_, err = svc.Cancel(ctx, userID, req.ID, "再次点击")
	require.NoError(t, err)
	require.Equal(t, 2, up.cancelCalls)

	up.getSnapshot = openV1TestSnapshot(req.InvoiceNo, invoice.StatusCancelled, "CANCELLED", "")
	current, err = svc.Sync(ctx, 0, req.ID)
	require.NoError(t, err)
	require.Equal(t, service.InvoiceStatusCancelled, current.Status)
	require.True(t, current.FeeRefunded)
	require.False(t, current.Orders[0].Active)
	require.False(t, current.CancelPending)
	require.Equal(t, "3.76", current.UpstreamChargeCNY.String())
	providerLookups = up.getCalls
	_, err = svc.Sync(ctx, userID, req.ID)
	require.ErrorIs(t, err, service.ErrInvoiceState)
	require.Equal(t, providerLookups, up.getCalls)
	var balance decimal.Decimal
	require.NoError(t, db.QueryRowContext(ctx, "SELECT balance FROM users WHERE id = $1", userID).Scan(&balance))
	require.Equal(t, "100", balance.String())

	retry := input
	retry.QuoteFingerprint = preview.QuoteFingerprint
	retry.IdempotencyKey = "v1-submit-uncertain"
	second, _, err := svc.Create(ctx, userID, retry)
	require.NoError(t, err)
	up.createErr = context.DeadlineExceeded
	_, err = svc.Approve(ctx, userID, second.ID)
	require.Equal(t, "INVOICE_UPSTREAM_UNCERTAIN", infraerrors.Reason(err))
	current, err = svc.Get(ctx, 0, second.ID)
	require.NoError(t, err)
	require.Equal(t, service.InvoiceStatusUnknown, current.Status)
	require.False(t, current.FeeRefunded)
	require.True(t, current.Orders[0].Active)
	_, err = svc.Approve(ctx, userID, second.ID)
	require.ErrorIs(t, err, service.ErrInvoiceState)
	require.Equal(t, 2, up.createCalls)

	up.getSnapshot = openV1TestSnapshot(second.InvoiceNo, invoice.StatusRejected, "FAILED_CONFIRMED", "")
	current, err = svc.Sync(ctx, 0, second.ID)
	require.NoError(t, err)
	require.Equal(t, service.InvoiceStatusRejected, current.Status)
	require.Equal(t, "FAILED_CONFIRMED", current.UpstreamStatus)
	require.True(t, current.FeeRefunded)
	require.False(t, current.Orders[0].Active)
	providerLookups = up.getCalls
	_, err = svc.Sync(ctx, userID, second.ID)
	require.ErrorIs(t, err, service.ErrInvoiceState)
	require.Equal(t, providerLookups, up.getCalls)

	retry.IdempotencyKey = "v1-issued-and-red-flushed"
	third, _, err := svc.Create(ctx, userID, retry)
	require.NoError(t, err)
	up.createErr = nil
	_, err = svc.Approve(ctx, userID, third.ID)
	require.NoError(t, err)
	up.getSnapshot = openV1TestSnapshot(third.InvoiceNo, invoice.StatusPending, "PROCESSING", "")
	up.getSnapshot.CancelReviewStatus = "DENIED"
	up.getSnapshot.CancelReviewNote = "已进入开具流程"
	current, err = svc.Sync(ctx, 0, third.ID)
	require.NoError(t, err)
	require.Equal(t, "DENIED", current.CancelReviewStatus)
	require.Equal(t, "已进入开具流程", current.CancelReviewNote)
	resetCooldown(third.ID)
	_, err = svc.Cancel(ctx, userID, third.ID, "再次申请取消")
	require.Equal(t, "INVOICE_CANCEL_REJECTED", infraerrors.Reason(err))
	require.Equal(t, 2, up.cancelCalls)

	up.getSnapshot = openV1TestSnapshot(third.InvoiceNo, invoice.StatusCompleted, "COMPLETED", "")
	up.getSnapshot.CompletedAt = 1_800_000_000
	current, err = svc.Sync(ctx, 0, third.ID)
	require.NoError(t, err)
	require.Equal(t, up.getSnapshot.CompletedAt, current.CompletedAt.Unix())
	require.True(t, current.Downloadable)
	require.True(t, current.Orders[0].Active)
	require.False(t, current.FeeRefunded)
	providerLookups = up.getCalls
	_, err = svc.Sync(ctx, userID, third.ID)
	require.ErrorIs(t, err, service.ErrInvoiceState)
	require.Equal(t, providerLookups, up.getCalls)
	resetCooldown(third.ID)
	up.getSnapshot.Downloadable = false
	current, err = svc.Sync(ctx, 0, third.ID)
	require.NoError(t, err)
	require.False(t, current.Downloadable)

	resetCooldown(third.ID)
	up.getSnapshot.SourceStatus = "RED_FLUSHED"
	up.getSnapshot.RedFlushStatus = service.InvoiceRedFlushCompleted
	current, err = svc.Sync(ctx, 0, third.ID)
	require.NoError(t, err)
	require.Equal(t, service.InvoiceStatusCompleted, current.Status)
	require.Equal(t, service.InvoiceRedFlushCompleted, current.RedFlushStatus)
	require.False(t, current.Downloadable)
	require.True(t, current.FeeRefunded)
	require.False(t, current.Orders[0].Active)
	providerLookups = up.getCalls
	_, err = svc.Sync(ctx, userID, third.ID)
	require.ErrorIs(t, err, service.ErrInvoiceState)
	require.Equal(t, providerLookups, up.getCalls)
	refundLedgerID := current.RefundLedgerID
	resetCooldown(third.ID)
	current, err = svc.Sync(ctx, 0, third.ID)
	require.NoError(t, err)
	require.Equal(t, refundLedgerID, current.RefundLedgerID)
}

type testInvoiceProvider struct {
	createErr   error
	createCalls int
	syncStatus  string
}

func (s *testInvoiceProvider) CreateInvoice(_ context.Context, _, _ string, request invoice.CreateInvoiceRequest) (*invoice.InvoiceSnapshot, error) {
	s.createCalls++
	if s.createErr != nil {
		return nil, s.createErr
	}
	return testInvoiceSnapshot(request.OrderID, invoice.StatusQueued, "", 10), nil
}
func (s *testInvoiceProvider) GetInvoice(_ context.Context, _, _, orderID string) (*invoice.InvoiceSnapshot, error) {
	return testInvoiceSnapshot(orderID, s.syncStatus, "", 50), nil
}
func (s *testInvoiceProvider) SyncInvoice(ctx context.Context, baseURL, key, orderID string) (*invoice.InvoiceSnapshot, error) {
	return s.GetInvoice(ctx, baseURL, key, orderID)
}
func (s *testInvoiceProvider) CancelInvoice(_ context.Context, _, _, orderID string) (*invoice.InvoiceSnapshot, error) {
	return testInvoiceSnapshot(orderID, invoice.StatusPending, "", 15), nil
}
func (s *testInvoiceProvider) DownloadInvoice(context.Context, string, string, string, string) (*invoice.DownloadResult, error) {
	return &invoice.DownloadResult{ContentType: "application/pdf", Data: []byte("%PDF-1.7")}, nil
}

func testInvoiceSnapshot(orderID, status, redFlush string, version int64) *invoice.InvoiceSnapshot {
	return &invoice.InvoiceSnapshot{
		ID: "provider_" + orderID, Request: invoice.CreateInvoiceRequest{OrderID: orderID},
		Status: status, RedFlushStatus: redFlush, UpdatedAt: version, Downloadable: status == invoice.StatusCompleted,
	}
}

func testInvoicePostgres(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("SUB2API_INVOICE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_INVOICE_TEST_POSTGRES_DSN to test the PostgreSQL invoice lifecycle")
	}
	base, err := url.Parse(dsn)
	require.NoError(t, err)
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	name := "invoice_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec("CREATE DATABASE " + pq.QuoteIdentifier(name))
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = admin.Exec("DROP DATABASE " + pq.QuoteIdentifier(name)) })
	base.Path = "/" + name
	db, err := sql.Open("postgres", base.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, repository.ApplyMigrations(context.Background(), db))
	return db
}

func TestInvoicePostgresLifecycle(t *testing.T) {
	db := testInvoicePostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var userID, otherID int64
	require.NoError(t, db.QueryRowContext(ctx, "INSERT INTO users(email,password_hash,balance,frozen_balance) VALUES ('invoice@example.test','test',20,5) RETURNING id").Scan(&userID))
	require.NoError(t, db.QueryRowContext(ctx, "INSERT INTO users(email,password_hash,balance) VALUES ('other@example.test','test',1) RETURNING id").Scan(&otherID))
	order := func(owner int64, tradeNo, kind, provider, currency, amount, paid string) int64 {
		t.Helper()
		var id int64
		err := db.QueryRowContext(ctx, `
			INSERT INTO payment_orders (user_id, amount, pay_amount, order_type, payment_type, provider_snapshot,
				expires_at, paid_at, completed_at, status, out_trade_no)
			VALUES ($1,$2,$3,$4,$5,jsonb_build_object('currency', $6::text),NOW(),NOW(),NOW(),'COMPLETED',$7)
			RETURNING id`, owner, amount, paid, kind, provider, currency, tradeNo).Scan(&id)
		require.NoError(t, err)
		return id
	}
	first := order(userID, "invoice-100", "balance", "alipay", "CNY", "13.99", "100.01")
	second := order(userID, "invoice-200", "subscription", "wxpay", "CNY", "15.00", "50.00")
	foreign := order(otherID, "invoice-300", "balance", "alipay", "CNY", "10.00", "100.00")
	dollars := order(userID, "invoice-400", "balance", "card", "USD", "10.00", "10.00")
	crypto := order(userID, "invoice-500", "balance", "bepusdt", "CNY", "10.00", "100.00")
	cfg := &testInvoiceConfig{cfg: service.InvoiceConfig{
		Enabled: true, BaseURL: "https://invoice.example.com/api/v1", APIKey: "fake", AccountScope: "test-provider-scope",
		WebhookSecret: "test-secret", DefaultItem: "技术服务费", SurchargePercent: decimal.NewFromInt(1), MinAmountCNY: decimal.New(1, -2),
	}}
	up := &testInvoiceProvider{}
	svc := service.NewInvoiceService(db, cfg, up, nil, nil)
	input := service.InvoiceCreateInput{
		PaymentOrderIDs: []int64{first, second}, IdempotencyKey: "first-merged", BuyerName: "Invoice Customer",
		Category: "normal", Seller: "default", TaxRate: "EXEMPT", AgreementVersion: service.InvoiceAgreementVersion,
	}
	options, err := svc.GetOptions(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, "open_v2", options.Protocol)
	require.Equal(t, "7", options.UserRates["EXEMPT"].String())
	optionsJSON := invoiceJSONFields(t, options)
	require.Equal(t, "invoice-notice-v1", optionsJSON["agreement_version"])
	for _, key := range []string{"upstream_rates", "platform_surcharge_rate_bps", "surcharge_percent"} {
		require.NotContains(t, optionsJSON, key)
	}
	hints, err := svc.Eligibility(ctx, userID, []int64{first, second, foreign, dollars, crypto})
	require.NoError(t, err)
	require.True(t, hints[first].Eligible)
	require.True(t, hints[second].Eligible)
	require.NotContains(t, hints, foreign)
	require.False(t, hints[dollars].Eligible)
	require.False(t, hints[crypto].Eligible)
	preview, err := svc.Preview(ctx, userID, service.InvoicePreviewInput{
		PaymentOrderIDs: input.PaymentOrderIDs, Category: input.Category, Seller: input.Seller, TaxRate: input.TaxRate,
	})
	require.NoError(t, err)
	require.Equal(t, "150.01", preview.InvoiceAmountCNY.String())
	assertInvoiceCustomerFeeJSON(t, preview, 7, 10.5, 1.46880312)
	require.Equal(t, "25", preview.UserBalance.String())
	require.Equal(t, "20", preview.AvailableBalance.String())
	_, err = svc.Preview(ctx, userID, service.InvoicePreviewInput{PaymentOrderIDs: []int64{second},
		Category: input.Category, Seller: input.Seller, TaxRate: input.TaxRate})
	require.ErrorIs(t, err, service.ErrInvoiceInvalidOrderRatio)

	type createResult struct {
		req    *service.InvoiceRequest
		replay bool
		err    error
	}
	results := make(chan createResult, 2)
	var concurrent sync.WaitGroup
	for range 2 {
		concurrent.Add(1)
		go func() {
			defer concurrent.Done()
			req, replay, err := svc.Create(ctx, userID, input)
			results <- createResult{req, replay, err}
		}()
	}
	concurrent.Wait()
	one, two := <-results, <-results
	require.NoError(t, one.err)
	require.NoError(t, two.err)
	require.NotEqual(t, one.replay, two.replay)
	require.Equal(t, one.req.ID, two.req.ID)
	req := one.req
	require.NotNil(t, req.FeeLedgerID)
	require.Zero(t, up.createCalls)
	balance := func(want string) {
		t.Helper()
		var got decimal.Decimal
		require.NoError(t, db.QueryRowContext(ctx, "SELECT balance FROM users WHERE id=$1", userID).Scan(&got))
		require.Equal(t, want, got.String())
	}
	balance("18.53119688")
	// Simulate a legacy application created before agreement audits existed.
	_, err = db.ExecContext(ctx, `DELETE FROM invoice_request_audits WHERE invoice_request_id = $1 AND action = 'AGREEMENT_ACCEPTED'`, req.ID)
	require.NoError(t, err)
	legacy := input
	legacy.AgreementVersion = ""
	legacyRecord, legacyReplay, err := svc.Create(ctx, userID, legacy)
	require.NoError(t, err)
	require.True(t, legacyReplay)
	require.Equal(t, req.ID, legacyRecord.ID)
	balance("18.53119688")
	var legacyAgreementAudits int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM invoice_request_audits
		WHERE invoice_request_id = $1 AND action = 'AGREEMENT_ACCEPTED'`, req.ID).Scan(&legacyAgreementAudits))
	require.Zero(t, legacyAgreementAudits)
	changed := input
	changed.ItemName = "Different item"
	_, _, err = svc.Create(ctx, userID, changed)
	require.ErrorIs(t, err, service.ErrInvoiceIdempotency)
	changed = input
	changed.IdempotencyKey = "different-key"
	_, _, err = svc.Create(ctx, userID, changed)
	require.ErrorIs(t, err, service.ErrInvoiceOrderOccupied)
	_, err = svc.Get(ctx, otherID, req.ID)
	require.ErrorIs(t, err, service.ErrInvoiceNotFound)

	entClient := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	payments := service.NewPaymentService(entClient, nil, nil, nil, nil, nil, nil, nil, nil)
	entOrder, err := entClient.PaymentOrder.Get(ctx, first)
	require.NoError(t, err)
	_, err = payments.ExecuteRefund(ctx, &service.RefundPlan{Order: entOrder, OrderID: first})
	require.ErrorIs(t, err, service.ErrInvoiceOrderOccupied)
	stripeOrder, err := entClient.PaymentOrder.UpdateOneID(second).
		SetPaymentTradeNo("pi_invoice").SetProviderKey("stripe").Save(ctx)
	require.NoError(t, err)
	_, err = payments.ExecuteRefund(ctx, &service.RefundPlan{Order: stripeOrder, OrderID: second})
	require.ErrorIs(t, err, service.ErrInvoiceOrderOccupied)
	_, err = db.ExecContext(ctx, "UPDATE payment_orders SET status='REFUND_PENDING' WHERE id=$1", second)
	var pgError *pq.Error
	require.ErrorAs(t, err, &pgError)
	require.Equal(t, "payment_order_active_invoice_refund_guard", pgError.Constraint)

	webhook := func(id string, sequence int64, status, redFlush string, version int64) *invoice.WebhookEvent {
		t.Helper()
		raw, err := json.Marshal(testInvoiceSnapshot(req.InvoiceNo, status, redFlush, version))
		require.NoError(t, err)
		return &invoice.WebhookEvent{ID: id, Type: "invoice.updated", Sequence: sequence, Data: raw}
	}
	early := webhook("before-approval", 100, invoice.StatusRejected, "", 50)
	require.NoError(t, svc.ApplyWebhook(ctx, early, cfg.cfg.WebhookSecret))
	req, err = svc.Get(ctx, 0, req.ID)
	require.NoError(t, err)
	require.Equal(t, service.InvoiceStatusPendingReview, req.Status)
	req, err = svc.Approve(ctx, otherID, req.ID)
	require.NoError(t, err)
	require.Equal(t, service.InvoiceStatusQueued, req.Status)
	_, err = svc.Approve(ctx, otherID, req.ID)
	require.ErrorIs(t, err, service.ErrInvoiceState)
	require.Equal(t, 1, up.createCalls)
	require.NoError(t, svc.ApplyWebhook(ctx, early, cfg.cfg.WebhookSecret))
	req, err = svc.Cancel(ctx, otherID, req.ID, "customer requested cancellation")
	require.NoError(t, err)
	require.Equal(t, service.InvoiceStatusPending, req.Status)
	balance("18.53119688")
	require.NoError(t, svc.ApplyWebhook(ctx, webhook("completed", 2, invoice.StatusCompleted, "", 20), cfg.cfg.WebhookSecret))
	require.NoError(t, svc.ApplyWebhook(ctx, webhook("out-of-order", 1, invoice.StatusRejected, "", 19), cfg.cfg.WebhookSecret))
	require.NoError(t, svc.ApplyWebhook(ctx, webhook("older-cancel", 3, invoice.StatusCancelled, "", 19), cfg.cfg.WebhookSecret))
	_, err = svc.Download(ctx, userID, req.ID, "pdf")
	require.NoError(t, err)
	cfg.cfg.Enabled = false
	_, err = svc.Download(ctx, userID, req.ID, "pdf")
	require.ErrorIs(t, err, service.ErrInvoiceDisabled)
	_, err = svc.Download(ctx, 0, req.ID, "pdf")
	require.NoError(t, err)
	cfg.cfg.Enabled = true
	_, err = svc.Download(ctx, userID, req.ID, "pdf")
	require.NoError(t, err)
	red := webhook("red-completed", 4, invoice.StatusCompleted, service.InvoiceRedFlushCompleted, 21)
	require.NoError(t, svc.ApplyWebhook(ctx, red, cfg.cfg.WebhookSecret))
	require.NoError(t, svc.ApplyWebhook(ctx, red, cfg.cfg.WebhookSecret))
	req, err = svc.Get(ctx, 0, req.ID)
	require.NoError(t, err)
	require.True(t, req.FeeRefunded)
	require.NotNil(t, req.RefundLedgerID)
	require.Equal(t, service.InvoiceStatusCompleted, req.Status)
	require.False(t, req.Orders[0].Active)
	require.False(t, req.Orders[1].Active)
	_, err = svc.Download(ctx, userID, req.ID, "pdf")
	require.ErrorIs(t, err, service.ErrInvoiceNotDownloadable)
	balance("20")

	redeems := repository.NewRedeemCodeRepository(entClient)
	codes, _, err := redeems.ListWithFilters(ctx, pagination.PaginationParams{Page: 1, PageSize: 20}, "", "", "")
	require.NoError(t, err)
	require.Empty(t, codes)
	history, err := redeems.ListByUser(ctx, userID, 20)
	require.NoError(t, err)
	require.Len(t, history, 2)
	require.Equal(t, service.RedeemTypeInvoiceFeeRefund, history[0].Type)
	require.ErrorIs(t, redeems.Delete(ctx, history[0].ID), service.ErrRedeemCodeNotFound)
	_, err = db.ExecContext(ctx, "DELETE FROM redeem_codes WHERE id=$1", history[0].ID)
	require.ErrorAs(t, err, &pgError)
	require.Equal(t, "23503", string(pgError.Code))
	total, err := redeems.SumPositiveBalanceByUser(ctx, userID)
	require.NoError(t, err)
	require.Zero(t, total)
	list, err := svc.List(ctx, 0, service.InvoiceListFilter{Search: "invoice-100"})
	require.NoError(t, err)
	require.EqualValues(t, 1, list.Total)

	changed.IdempotencyKey = "retry-after-red-flush"
	req, _, err = svc.Create(ctx, userID, changed)
	require.NoError(t, err)
	up.createErr = &invoice.UpstreamError{StatusCode: 422, Code: "validation_failed"}
	_, err = svc.Approve(ctx, otherID, req.ID)
	require.Error(t, err)
	req, err = svc.Get(ctx, 0, req.ID)
	require.NoError(t, err)
	require.Equal(t, service.InvoiceStatusPendingReview, req.Status)
	up.createErr = errors.New("simulated transport timeout")
	_, err = svc.Approve(ctx, otherID, req.ID)
	require.Error(t, err)
	req, err = svc.Get(ctx, 0, req.ID)
	require.NoError(t, err)
	require.Equal(t, service.InvoiceStatusUnknown, req.Status)
	balance("18.53119688")
	_, err = svc.Reject(ctx, otherID, req.ID, "must not refund unknown")
	require.ErrorIs(t, err, service.ErrInvoiceState)
	cfg.cfg.Enabled = false
	changed.IdempotencyKey = "disabled"
	_, _, err = svc.Create(ctx, userID, changed)
	require.ErrorIs(t, err, service.ErrInvoiceDisabled)
	up.syncStatus = invoice.StatusRejected
	req, err = svc.Sync(ctx, 0, req.ID)
	require.NoError(t, err)
	require.True(t, req.FeeRefunded)
	balance("20")
	_, err = db.ExecContext(ctx, "UPDATE payment_orders SET status='REFUND_REQUESTED' WHERE id=$1", first)
	require.NoError(t, err)
	cfg.cfg.Enabled = true
	changed.IdempotencyKey = "refund-claimed-first"
	_, _, err = svc.Create(ctx, userID, changed)
	require.ErrorIs(t, err, service.ErrInvoiceInvalidOrder)
	balance("20")

	// Queue a real invoice placement and a payment refund behind the same
	// order row. The refund statement starts before the invoice commits and
	// must still see the new occupancy when it acquires the row lock.
	raceOrder := order(userID, "invoice-race", "balance", "alipay", "CNY", "10.00", "100.00")
	lock, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = lock.Rollback() }()
	var locked int64
	require.NoError(t, lock.QueryRowContext(ctx, "SELECT id FROM payment_orders WHERE id=$1 FOR UPDATE", raceOrder).Scan(&locked))
	raceInput := changed
	raceInput.IdempotencyKey = "concurrent-order-lock"
	raceInput.PaymentOrderIDs = []int64{raceOrder}
	go func() {
		placed, replay, err := svc.Create(ctx, userID, raceInput)
		results <- createResult{placed, replay, err}
	}()
	waitForQueryLock := func(fragment string) {
		t.Helper()
		require.Eventually(t, func() bool {
			var waiting bool
			err := db.QueryRowContext(ctx, `SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity WHERE datname = current_database()
					AND wait_event_type = 'Lock' AND strpos(query, $1) > 0
			)`, fragment).Scan(&waiting)
			return err == nil && waiting
		}, 3*time.Second, 10*time.Millisecond)
	}
	waitForQueryLock("SELECT po.id, po.out_trade_no")
	refundResult := make(chan error, 1)
	go func() {
		_, err := db.ExecContext(ctx, "UPDATE payment_orders SET status='REFUND_REQUESTED' WHERE id=$1 /* invoice refund race */", raceOrder)
		refundResult <- err
	}()
	waitForQueryLock("invoice refund race")
	require.NoError(t, lock.Commit())
	placed := <-results
	require.NoError(t, placed.err)
	require.ErrorAs(t, <-refundResult, &pgError)
	require.Equal(t, "payment_order_active_invoice_refund_guard", pgError.Constraint)
	rejected, err := svc.Reject(ctx, otherID, placed.req.ID, "明细核对拒绝")
	require.NoError(t, err)
	require.True(t, rejected.FeeRefunded)
	balance("20")
}
