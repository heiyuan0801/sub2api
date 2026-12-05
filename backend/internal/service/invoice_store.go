package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

const invoiceColumns = `
	id, invoice_no, user_id, user_email, fingerprint, status, upstream_invoice_id,
	upstream_status, upstream_origin, submission_token, upstream_updated_at,
	red_flush_status, downloadable, upstream_refunded, order_count, invoice_amount_cny,
	credited_amount_total, upstream_fee_rate, surcharge_fee_rate, user_fee_rate,
	cny_to_balance_rate, fee_amount_cny, fee_balance_amount, used_override_rate, upstream_charge_cny,
	fee_deducted, fee_refunded, fee_refunded_at, fee_refund_reason, fee_ledger_id, refund_ledger_id,
	buyer_name, buyer_tax_id, category, seller, tax_rate, item_name, specification, unit, remark,
	reviewed_by, reviewed_at, reject_reason, submitted_at, completed_at, last_error,
	last_synced_at, last_webhook_sequence, upstream_snapshot, created_at, updated_at, upstream_account,
	invoice_option_id, invoice_option_label, category_name, application_no, cancel_pending, cancel_sync_required,
	cancel_review_status, cancel_review_note, upstream_operation_token
`

type invoiceQuery interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type invoiceScanner interface {
	Scan(...any) error
}

func scanInvoice(row invoiceScanner) (*InvoiceRequest, error) {
	var req InvoiceRequest
	err := row.Scan(
		&req.ID, &req.InvoiceNo, &req.UserID, &req.UserEmail, &req.fingerprint, &req.Status, &req.UpstreamInvoiceID,
		&req.UpstreamStatus, &req.UpstreamOrigin, &req.submissionToken, &req.upstreamUpdatedAt,
		&req.RedFlushStatus, &req.Downloadable, &req.UpstreamRefunded, &req.OrderCount, &req.InvoiceAmountCNY,
		&req.CreditedAmountTotal, &req.UpstreamFeeRate, &req.SurchargeFeeRate, &req.UserFeeRate,
		&req.CNYToBalanceRate, &req.FeeAmountCNY, &req.FeeBalanceAmount, &req.UsedOverrideRate, &req.UpstreamChargeCNY,
		&req.FeeDeducted, &req.FeeRefunded, &req.FeeRefundedAt, &req.FeeRefundReason, &req.FeeLedgerID, &req.RefundLedgerID,
		&req.BuyerName, &req.BuyerTaxID, &req.Category, &req.Seller, &req.TaxRate, &req.ItemName, &req.Specification, &req.Unit, &req.Remark,
		&req.ReviewedBy, &req.ReviewedAt, &req.RejectReason, &req.SubmittedAt, &req.CompletedAt, &req.LastError,
		&req.LastSyncedAt, &req.LastWebhookSequence, &req.UpstreamSnapshot, &req.CreatedAt, &req.UpdatedAt, &req.upstreamAccount,
		&req.InvoiceOptionID, &req.InvoiceOptionLabel, &req.CategoryName, &req.ApplicationNo, &req.CancelPending,
		&req.CancelSyncRequired, &req.CancelReviewStatus, &req.CancelReviewNote,
		&req.storedOperationToken,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvoiceNotFound
	}
	return &req, err
}

type invoiceBalance struct {
	Email     string
	Available decimal.Decimal
	Frozen    decimal.Decimal
	Subsite   bool
}

func invoiceUserBalance(ctx context.Context, q invoiceQuery, userID int64, lock bool) (invoiceBalance, error) {
	query := `SELECT email, balance, frozen_balance, COALESCE(to_jsonb(users)->>'subsite_id', '0') <> '0'
		FROM users WHERE id = $1 AND deleted_at IS NULL`
	if lock {
		query += " FOR UPDATE"
	}
	var b invoiceBalance
	err := q.QueryRowContext(ctx, query, userID).Scan(&b.Email, &b.Available, &b.Frozen, &b.Subsite)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrUserNotFound
	}
	return b, err
}

type invoiceEligibleOrder struct {
	ID         int64
	OutTradeNo string
	OrderType  string
	Credited   decimal.Decimal
	Paid       decimal.Decimal
	Eligible   bool
	Active     *OrderInvoiceSummary
}

func invoicePaymentOrders(ctx context.Context, q invoiceQuery, userID int64, ids []int64, lock bool) ([]invoiceEligibleOrder, error) {
	query := `
		SELECT po.id, po.out_trade_no, po.order_type,
			CASE WHEN po.order_type = 'balance' THEN COALESCE(rc.value, po.amount) ELSE 0 END,
			po.pay_amount, po.payment_type, COALESCE(po.provider_key, ''),
			COALESCE(po.provider_snapshot->>'currency', ''),
			COALESCE(po.provider_snapshot->>'provider_key', ''),
			po.status = 'COMPLETED' AND po.paid_at IS NOT NULL AND po.completed_at IS NOT NULL
				AND po.refund_amount = 0 AND po.refund_at IS NULL AND po.refund_requested_at IS NULL
				AND COALESCE(to_jsonb(po)->>'subsite_id', '0') = '0'
				AND NOT EXISTS (SELECT 1 FROM payment_stripe_disputes d WHERE d.order_id = po.id
					AND (d.restricted OR d.status IN ('needs_response','under_review','lost','charge_refunded'))),
			COALESCE(ir.id, 0), COALESCE(ir.invoice_no, ''), COALESCE(ir.status, ''),
			COALESCE(ir.red_flush_status, ''), COALESCE(ir.downloadable, FALSE)
		FROM payment_orders po
		LEFT JOIN redeem_codes rc ON rc.code = po.recharge_code AND rc.used_by = po.user_id
			AND rc.type = 'balance' AND rc.status = 'used'
		LEFT JOIN invoice_request_orders iro ON iro.payment_order_id = po.id AND iro.active
		LEFT JOIN invoice_requests ir ON ir.id = iro.invoice_request_id
		WHERE po.user_id = $1 AND po.id = ANY($2::bigint[])
		ORDER BY po.id`
	if lock {
		query += " FOR UPDATE OF po"
	}
	rows, err := q.QueryContext(ctx, query, userID, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var orders []invoiceEligibleOrder
	for rows.Next() {
		var order invoiceEligibleOrder
		var summary OrderInvoiceSummary
		var payType, providerKey, currency, snapshotKey string
		if err := rows.Scan(&order.ID, &order.OutTradeNo, &order.OrderType, &order.Credited, &order.Paid,
			&payType, &providerKey, &currency, &snapshotKey, &order.Eligible,
			&summary.InvoiceRequestID, &summary.InvoiceNo, &summary.Status, &summary.RedFlushStatus, &summary.Downloadable); err != nil {
			return nil, err
		}
		order.Eligible = order.Eligible && invoicePaymentIsCNY(payType, providerKey, snapshotKey, currency) &&
			order.Paid.GreaterThanOrEqual(decimal.New(1, -2)) &&
			(order.OrderType == payment.OrderTypeBalance || order.OrderType == payment.OrderTypeSubscription)
		if summary.InvoiceRequestID != 0 {
			order.Active = &summary
		}
		orders = append(orders, order)
	}
	return orders, rows.Err()
}

func invoicePaymentIsCNY(payType, providerKey, snapshotKey, currency string) bool {
	for _, channel := range []string{payType, providerKey, snapshotKey} {
		channel = strings.ToLower(strings.TrimSpace(channel))
		if strings.Contains(channel, "usdt") || strings.Contains(channel, "crypto") || channel == "usdc" {
			return false
		}
	}
	if currency = strings.ToUpper(strings.TrimSpace(currency)); currency != "" {
		return currency == "CNY"
	}
	// Legacy domestic providers charged in CNY. Dynamic-currency providers
	// require a persisted currency snapshot.
	channel := strings.TrimSpace(snapshotKey)
	if channel == "" {
		channel = strings.TrimSpace(providerKey)
	}
	if channel == "" {
		channel = payType
	}
	switch payment.GetBasePaymentType(strings.ToLower(channel)) {
	case payment.TypeEasyPay, "yipay", payment.TypeAlipay, payment.TypeWxpay:
		return true
	}
	return false
}

func attachInvoiceOrders(ctx context.Context, q invoiceQuery, requests []*InvoiceRequest) error {
	if len(requests) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(requests))
	index := make(map[int64]*InvoiceRequest, len(requests))
	for _, req := range requests {
		index[req.ID] = req
		ids = append(ids, req.ID)
	}
	rows, err := q.QueryContext(ctx, `
		SELECT id, invoice_request_id, payment_order_id, user_id, order_out_trade_no, order_type,
			order_pay_amount_cny, order_credited_amount, active, created_at
		FROM invoice_request_orders WHERE invoice_request_id = ANY($1::bigint[])
		ORDER BY invoice_request_id, payment_order_id`, pq.Array(ids))
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var order InvoiceRequestOrder
		if err := rows.Scan(&order.ID, &order.InvoiceRequestID, &order.PaymentOrderID, &order.UserID, &order.OrderOutTradeNo,
			&order.OrderType, &order.OrderPayAmountCNY, &order.OrderCreditedAmount, &order.Active, &order.CreatedAt); err != nil {
			return err
		}
		req := index[order.InvoiceRequestID]
		req.Orders = append(req.Orders, order)
	}
	return rows.Err()
}

func attachInvoiceAudits(ctx context.Context, q invoiceQuery, req *InvoiceRequest) error {
	rows, err := q.QueryContext(ctx, `
		SELECT actor_id, action, detail, created_at FROM invoice_request_audits
		WHERE invoice_request_id = $1 ORDER BY id DESC LIMIT 100`, req.ID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var entry InvoiceAuditEntry
		if err := rows.Scan(&entry.ActorID, &entry.Action, &entry.Detail, &entry.CreatedAt); err != nil {
			return err
		}
		req.Audits = append(req.Audits, entry)
	}
	return rows.Err()
}

func recordInvoiceAudit(ctx context.Context, tx *sql.Tx, reqID, actorID int64, action, detail string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO invoice_request_audits (invoice_request_id, actor_id, action, detail, created_at)
		VALUES ($1, NULLIF($2, 0), $3, $4, clock_timestamp())`, reqID, actorID, action, detail)
	return err
}

func writeInvoiceLedger(ctx context.Context, tx *sql.Tx, req *InvoiceRequest, refund bool, reason string) (*int64, error) {
	// Write directly to the existing ledger so the NUMERIC delta, history
	// entry, invoice transition and order links commit together.
	delta := req.FeeBalanceAmount.Decimal.Neg()
	kind := RedeemTypeInvoiceFee
	prefix := "ivf"
	notes := "发票服务费扣除 - " + req.InvoiceNo
	if refund {
		delta = req.FeeBalanceAmount.Decimal
		kind = RedeemTypeInvoiceFeeRefund
		prefix = "ivr"
		notes = "发票服务费退还 - " + req.InvoiceNo + "（" + reason + "）"
	}
	if delta.IsZero() {
		return nil, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET balance = balance + $1::numeric, updated_at = NOW() WHERE id = $2`,
		delta.String(), req.UserID); err != nil {
		return nil, err
	}
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO redeem_codes (code, type, value, status, used_by, used_at, notes, created_at)
		VALUES ($1, $2, $3, 'used', $4, NOW(), $5, NOW())
		RETURNING id`, fmt.Sprintf("%s_%d", prefix, req.ID), kind, delta.String(), req.UserID, notes).Scan(&id)
	return &id, err
}

func releaseInvoiceOrders(ctx context.Context, tx *sql.Tx, req *InvoiceRequest, reason string) (bool, error) {
	var changed bool
	if req.FeeDeducted && !req.FeeRefunded {
		ledgerID, err := writeInvoiceLedger(ctx, tx, req, true, reason)
		if err != nil {
			return false, err
		}
		req.RefundLedgerID = ledgerID
		req.FeeRefunded = true
		now := time.Now().UTC()
		req.FeeRefundedAt = &now
		req.FeeRefundReason = reason
		changed = ledgerID != nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE invoice_request_orders SET active = FALSE WHERE invoice_request_id = $1 AND active`, req.ID)
	return changed, err
}

func invoiceRefundGuardError(err error) error {
	var pgErr *pq.Error
	if errors.As(err, &pgErr) && pgErr.Constraint == "payment_order_active_invoice_refund_guard" {
		return ErrInvoiceOrderOccupied
	}
	return err
}

func (s *PaymentService) checkPaymentInvoice(ctx context.Context, orderID int64) error {
	if s.entClient.Driver().Dialect() != "postgres" {
		return nil
	}
	db, err := s.stripePaymentDB()
	if err != nil {
		return err
	}
	var active bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM invoice_request_orders WHERE payment_order_id = $1 AND active
	)`, orderID).Scan(&active); err != nil {
		return err
	}
	if active {
		return ErrInvoiceOrderOccupied
	}
	return nil
}
