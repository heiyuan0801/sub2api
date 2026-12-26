// Package cryptopayhost adapts kiss-kedaya/sub2api's crypto engine to
// WeiLai's sequence-backed Ent orders and existing fulfillment lease.
package cryptopayhost

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"

	"golang.org/x/sync/singleflight"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/cryptopay"
	"github.com/shopspring/decimal"
)

type Fulfillment interface {
	ExecuteBalanceFulfillment(context.Context, int64) error
}

type orderHost struct {
	flights singleflight.Group
	Fulfillment
	db  *ent.Client
	key []byte
}

var _ cryptopay.BalanceOrderHost = (*orderHost)(nil)

// Our redeem codes are also accepted by a public-facing redeem form. The
// transaction is public, so its digest alone is not a suitable redeem secret.
func (h *orderHost) PrivateRechargeCode(trade string) string {
	mac := hmac.New(sha256.New, h.key)
	_, _ = mac.Write([]byte("weilai/usdt/redeem/v1/" + trade))
	return "crypto-" + hex.EncodeToString(mac.Sum(nil)[:12])
}

func (*orderHost) TruncateToCents() bool { return true }

func orderView(o *ent.PaymentOrder) *cryptopay.BalanceOrder {
	return &cryptopay.BalanceOrder{ID: o.ID, UserID: o.UserID, UserEmail: o.UserEmail, UserName: o.UserName,
		PaymentType: o.PaymentType, OrderType: o.OrderType, RechargeCode: o.RechargeCode, PaymentTradeNo: o.PaymentTradeNo,
		Amount: o.Amount, PayAmount: o.PayAmount, Status: o.Status, ProviderSnapshot: o.ProviderSnapshot}
}

func (h *orderHost) FindBalanceOrderByOutTradeNo(ctx context.Context, trade string) (*cryptopay.BalanceOrder, bool, error) {
	o, err := h.db.PaymentOrder.Query().Where(paymentorder.OutTradeNo(trade)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return orderView(o), true, nil
}
func (h *orderHost) LoadBalanceOrderUser(ctx context.Context, id int64) (*cryptopay.BalanceOrderUser, error) {
	u, err := h.db.User.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if u.Status != "active" || u.DeletedAt != nil {
		return nil, errors.New("inactive deposit account")
	}
	return &cryptopay.BalanceOrderUser{ID: u.ID, Email: u.Email, Username: u.Username}, nil
}
func (h *orderHost) CreateBalanceOrder(ctx context.Context, r cryptopay.CreateBalanceOrderRequest) (*cryptopay.BalanceOrder, error) {
	// The exact token base units are retained in the snapshot. Do not round a
	// fractional cent up or use the reference fork's three-decimal order amount.
	amount := decimal.NewFromFloat(r.Amount).Truncate(2)
	if !amount.IsPositive() || r.Status != "PAID" || r.PaymentType != "crypto" || r.OrderType != "balance" || r.RechargeCode != h.PrivateRechargeCode(r.OutTradeNo) {
		return nil, errors.New("invalid direct deposit order")
	}
	o, err := h.db.PaymentOrder.Create().SetUserID(r.UserID).SetUserEmail(r.UserEmail).SetUserName(r.UserName).
		SetAmount(amount.InexactFloat64()).SetPayAmount(decimal.NewFromFloat(r.PayAmount).Truncate(2).InexactFloat64()).
		SetRechargeCode(r.RechargeCode).SetOutTradeNo(r.OutTradeNo).SetPaymentType(r.PaymentType).
		SetPaymentTradeNo(r.PaymentTradeNo).SetOrderType(r.OrderType).SetProviderKey(r.ProviderKey).
		SetStatus(r.Status).SetPaidAt(r.PaidAt).SetExpiresAt(r.ExpiresAt).SetClientIP(r.ClientIP).
		SetSrcHost(r.SrcHost).SetProviderSnapshot(r.ProviderSnapshot).Save(ctx)
	if ent.IsConstraintError(err) {
		return nil, fmt.Errorf("%w: %w", cryptopay.ErrBalanceOrderConstraint, err)
	}
	if err != nil {
		return nil, err
	}
	return orderView(o), nil
}
func (h *orderHost) GetBalanceOrder(ctx context.Context, id int64) (*cryptopay.BalanceOrder, error) {
	o, err := h.db.PaymentOrder.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return orderView(o), nil
}

// A zero requested ID lets PostgreSQL allocate the actual ID atomically.
// There is no random primary-key collision to retry on this host.
func (*orderHost) GenerateBalanceOrderID() (int64, error)                    { return 0, nil }
func (*orderHost) BalanceOrderIDExists(context.Context, int64) (bool, error) { return false, nil }
func (*orderHost) RevokeProvisionalDepositCredit(context.Context, cryptopay.ProvisionalDepositRevocation) (*cryptopay.ProvisionalRevocationResult, error) {
	return nil, errors.New("provisional credit is disabled on this installation")
}

// Coalesce a scanner and a customer lookup racing on this instance. The
// payment order lease remains authoritative across processes and restarts.
func (h *orderHost) ExecuteBalanceFulfillment(ctx context.Context, id int64) error {
	_, err, _ := h.flights.Do(strconv.FormatInt(id, 10), func() (any, error) {
		return nil, h.Fulfillment.ExecuteBalanceFulfillment(ctx, id)
	})
	return err
}
