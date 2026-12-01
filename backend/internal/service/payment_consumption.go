package service

import (
	"context"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var ErrPaymentConsumptionRestricted = infraerrors.Forbidden("PAYMENT_CONSUMPTION_RESTRICTED", "Consumption is restricted because of a payment dispute. Contact support.")

type PaymentConsumptionChecker interface {
	CheckPaymentConsumption(ctx context.Context, userID int64) error
}

// CheckPaymentConsumption reads the shared database before admitting an upstream
// request, including API-key cache hits and subscription or simple-mode requests.
func (s *BillingCacheService) CheckPaymentConsumption(ctx context.Context, userID int64) error {
	if s == nil {
		return nil
	}
	if checker, ok := s.userRepo.(PaymentConsumptionChecker); ok {
		return checker.CheckPaymentConsumption(ctx, userID)
	}
	return nil
}
