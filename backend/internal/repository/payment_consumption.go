package repository

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const paymentConsumptionRestrictedSQL = `SELECT EXISTS (
	SELECT 1 FROM payment_stripe_disputes WHERE user_id=$1 AND restricted
)`

type paymentConsumptionQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func checkPaymentConsumption(ctx context.Context, db paymentConsumptionQueryer, userID int64) error {
	rows, err := db.QueryContext(ctx, paymentConsumptionRestrictedSQL, userID)
	if err != nil {
		slog.Warn("payment consumption check unavailable", "error", err)
		return service.ErrBillingServiceUnavailable
	}
	defer func() { _ = rows.Close() }()
	var restricted bool
	if !rows.Next() {
		return service.ErrBillingServiceUnavailable
	}
	if err := rows.Scan(&restricted); err != nil {
		return service.ErrBillingServiceUnavailable
	}
	if restricted {
		return service.ErrPaymentConsumptionRestricted
	}
	return nil
}

func (r *userRepository) CheckPaymentConsumption(ctx context.Context, userID int64) error {
	return checkPaymentConsumption(ctx, r.client, userID)
}

func (r *userRepository) DeductFullRefundBalance(ctx context.Context, userID int64, amount float64) error {
	_, err := r.AdjustBalance(ctx, userID, -amount)
	return err
}

func (r *usageBillingRepository) CheckPaymentConsumption(ctx context.Context, userID int64) error {
	if r == nil || r.db == nil {
		return service.ErrBillingServiceUnavailable
	}
	return checkPaymentConsumption(ctx, r.db, userID)
}
