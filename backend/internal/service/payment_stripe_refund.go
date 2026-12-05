package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentauditlog"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

func (s *PaymentService) executeStripeRefund(ctx context.Context, p *RefundPlan) (*RefundResult, error) {
	if err := s.stageStripeRefund(ctx, p); err != nil {
		if errors.Is(err, ErrBalanceNegative) {
			if p.Order.RefundRequestedAt != nil {
				return nil, infraerrors.BadRequest("BALANCE_NOT_ENOUGH", "refund amount exceeds balance")
			}
			return &RefundResult{Warning: "user balance is insufficient for deduction, use force", RequireForce: true}, nil
		}
		return nil, err
	}
	s.invalidateStripeRefundCaches(p)
	resp, err := s.gwRefund(ctx, p)
	if saveErr := s.recordStripeRefundID(ctx, p.OrderID, p.stripeAttemptID, resp); saveErr != nil {
		return nil, saveErr
	}
	if err != nil {
		if ctx.Err() != nil {
			// The durable attempt remains pending if the request's context ended.
			return &RefundResult{Warning: "gateway refund is pending confirmation"}, nil
		}
		return s.finalizeRefundFailed(ctx, p, err)
	}
	switch resp.Status {
	case payment.ProviderStatusSuccess, payment.ProviderStatusRefunded:
		return s.finalizePendingRefundSuccess(ctx, p)
	default:
		return &RefundResult{Warning: "gateway refund is pending confirmation"}, nil
	}
}

// stageStripeRefund atomically claims the order, reclaims the entitlement, and
// persists the Stripe attempt before the first upstream call. A failed commit
// leaves the gateway untouched. A lost gateway response leaves a recoverable hold.
func (s *PaymentService) stageStripeRefund(ctx context.Context, p *RefundPlan) error {
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	txCtx := dbent.NewTxContext(ctx, tx)
	if err := s.lockPaymentRefundUser(txCtx, tx, p.Order.UserID); err != nil {
		return err
	}
	version := time.Now().UTC().Truncate(time.Microsecond)
	claimed, err := tx.PaymentOrder.Update().
		Where(paymentorder.IDEQ(p.OrderID), paymentorder.StatusEQ(p.Order.Status),
			paymentorder.StatusIn(OrderStatusCompleted, OrderStatusRefundRequested, OrderStatusRefundFailed),
			paymentorder.UpdatedAtEQ(p.Order.UpdatedAt)).
		SetStatus(OrderStatusRefundPending).
		SetRefundAmount(p.RefundAmount).
		SetRefundReason(p.Reason).
		ClearRefundAt().
		SetForceRefund(p.Force).
		ClearFailedAt().
		ClearFailedReason().
		SetUpdatedAt(version).
		Save(txCtx)
	if err != nil {
		return invoiceRefundGuardError(err)
	}
	if claimed != 1 {
		return infraerrors.Conflict("CONFLICT", "order status changed")
	}
	previousDeductionRetained, err := tx.PaymentAuditLog.Query().Where(
		paymentauditlog.OrderIDEQ(fmt.Sprint(p.OrderID)),
		paymentauditlog.ActionEQ("REFUND_ROLLBACK_FAILED"),
	).Exist(txCtx)
	if err != nil {
		return err
	}

	switch {
	case previousDeductionRetained:
		p.BalanceToDeduct, p.SubDaysToDeduct = 0, 0
	case p.DeductionType == payment.DeductionTypeBalance && p.BalanceToDeduct > 0:
		p.BalanceToDeduct, err = s.deductRefundBalance(txCtx, p)
	case p.DeductionType == payment.DeductionTypeSubscription && p.SubDaysToDeduct > 0 && p.SubscriptionID > 0:
		err = s.adjustStripeRefundSubscription(txCtx, p, -p.SubDaysToDeduct)
	}
	if err != nil {
		return err
	}
	if p.SubscriptionID == 0 {
		p.SubDaysToDeduct = 0
	}

	attemptID := uuid.NewString()
	if err := createPaymentAuditLogTx(txCtx, tx.Client(), p.OrderID, "REFUND_PENDING", map[string]any{
		"stripeAttemptID": attemptID, "stripeOrderVersion": version, "refundAmount": p.RefundAmount, "reason": p.Reason, "force": p.Force,
		"deductionHeld": true, "deductionType": p.DeductionType, "balanceDeducted": p.BalanceToDeduct,
		"subDaysDeducted": p.SubDaysToDeduct, "subscriptionID": p.SubscriptionID,
	}); err != nil {
		return err
	}
	order, err := tx.PaymentOrder.Get(txCtx, p.OrderID)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	p.Order, p.deductionHeld, p.stripeAttemptID = order, true, attemptID
	return nil
}

// Shift the stored expiry instead of deleting the subscription. A failed refund
// can restore the same duration and original usage history.
func (s *PaymentService) adjustStripeRefundSubscription(ctx context.Context, p *RefundPlan, days int) error {
	if s.subscriptionSvc == nil {
		return errors.New("subscription service unavailable")
	}
	repo := s.subscriptionSvc.userSubRepo
	sub, err := repo.GetByIDForUpdate(ctx, p.SubscriptionID)
	if err != nil {
		if p.Force && days < 0 && errors.Is(err, ErrSubscriptionNotFound) {
			p.SubscriptionID, p.SubDaysToDeduct = 0, 0
			return nil
		}
		return err
	}
	now := time.Now()
	if days < 0 && (!sub.ExpiresAt.After(now) || sub.Status != SubscriptionStatusActive) {
		if p.Force {
			p.SubDaysToDeduct = 0
			return nil
		}
		return infraerrors.Conflict("REFUND_SUBSCRIPTION_CHANGED", "The active subscription changed. Review the refund before retrying.")
	}
	expiry := sub.ExpiresAt.AddDate(0, 0, days)
	if err := repo.ExtendExpiry(ctx, sub.ID, expiry); err != nil {
		return err
	}
	if days > 0 && sub.Status == SubscriptionStatusExpired && expiry.After(now) {
		return repo.UpdateStatus(ctx, sub.ID, SubscriptionStatusActive)
	}
	return nil
}

func (s *PaymentService) invalidateStripeRefundCaches(p *RefundPlan) {
	if p.DeductionType == payment.DeductionTypeBalance && p.BalanceToDeduct > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.invalidateRefundBalanceCache(ctx, p.Order.UserID)
	}
	if p.SubDaysToDeduct > 0 && p.Order.SubscriptionGroupID != nil && s.subscriptionSvc != nil {
		if err := s.subscriptionSvc.invalidateSubscriptionCaches(p.Order.UserID, *p.Order.SubscriptionGroupID); err != nil {
			slog.Warn("Stripe refund subscription cache invalidation failed", "order_id", p.OrderID, "error", err)
		}
	}
}

func (s *PaymentService) recordStripeRefundID(ctx context.Context, orderID int64, attemptID string, resp *payment.RefundResponse) error {
	id := refundResponseID(resp)
	if id == "" {
		return nil
	}
	db, err := s.stripePaymentDB()
	if err != nil {
		return err
	}
	result, err := db.ExecContext(ctx, `INSERT INTO payment_stripe_refund_receipts (attempt_id, order_id, stripe_refund_id)
		VALUES ($1,$2,$3) ON CONFLICT (attempt_id) DO UPDATE SET stripe_refund_id=EXCLUDED.stripe_refund_id
		WHERE payment_stripe_refund_receipts.order_id=EXCLUDED.order_id
		AND payment_stripe_refund_receipts.stripe_refund_id=EXCLUDED.stripe_refund_id`, attemptID, orderID, id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return fmt.Errorf("could not record Stripe refund ID for order %d: affected %d, error %v", orderID, changed, err)
	}
	return nil
}

func (s *PaymentService) loadStripeRefundID(ctx context.Context, orderID int64, attemptID string) (string, error) {
	db, err := s.stripePaymentDB()
	if err != nil {
		return "", err
	}
	var id string
	err = db.QueryRowContext(ctx, `SELECT stripe_refund_id FROM payment_stripe_refund_receipts WHERE attempt_id=$1 AND order_id=$2`, attemptID, orderID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}
