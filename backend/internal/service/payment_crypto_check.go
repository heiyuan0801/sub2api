package service

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var chainHexID = regexp.MustCompile(`^(?i)(?:0x)?[0-9a-f]{64}$`)
var chainSolID = regexp.MustCompile(`^[1-9A-HJ-NP-Za-km-z]{86,88}$`)

func normalizeChainTx(s string) string {
	s = strings.TrimSpace(s)
	if chainHexID.MatchString(s) {
		return strings.TrimPrefix(strings.ToLower(s), "0x")
	}
	if chainSolID.MatchString(s) {
		return s
	}
	return ""
}

// Accept a replay of the same proof only for the original order. The existing
// order fulfillment CAS remains the single writer of user credit.
func (op *OperationsService) recordReceipt(ctx context.Context, id int64, tx string) error {
	var bound int64
	err := op.db.QueryRowContext(ctx, `INSERT INTO bepusdt_receipts(order_id,tx_id) VALUES($1,$2)
 ON CONFLICT (tx_id) DO UPDATE SET tx_id=excluded.tx_id WHERE bepusdt_receipts.order_id=excluded.order_id RETURNING order_id`, id, tx).Scan(&bound)
	if err != nil || bound != id {
		return errors.New("could not confirm unique BEpusdt transaction")
	}
	return nil
}

func (s *PaymentService) CheckCryptoReceipt(ctx context.Context, uid int64, trade, tx string) (string, error) {
	tx = normalizeChainTx(tx)
	if tx == "" {
		return "", infraerrors.BadRequest("INVALID_TX", "Invalid transaction ID")
	}
	o, err := s.entClient.PaymentOrder.Query().Where(paymentorder.UserID(uid), paymentorder.OutTradeNo(strings.TrimSpace(trade)), paymentorder.PaymentType(payment.TypeBEpusdt)).Only(ctx)
	if err != nil {
		return "", infraerrors.NotFound("NOT_FOUND", "Order not found")
	}
	if s.operations == nil {
		return "", errors.New("receipt service unavailable")
	}
	// Only query the provider for this authenticated customer's own order. Never
	// forward user-entered transaction IDs to the provider or into fulfillment.
	if o.Status == OrderStatusPending || o.Status == OrderStatusExpired {
		o, err = s.VerifyOrderByOutTradeNo(ctx, o.OutTradeNo, uid)
		if err != nil {
			return "", err
		}
	}
	var verified string
	err = s.operations.db.QueryRowContext(ctx, "SELECT tx_id FROM bepusdt_receipts WHERE order_id=$1", o.ID).Scan(&verified)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if verified != "" && verified != tx {
		return "mismatch", nil
	}
	if o.Status == OrderStatusCompleted {
		if verified == tx {
			return "matched", nil
		}
		return "credited", nil
	}
	if verified == tx {
		return "processing", nil
	}
	if o.Status == OrderStatusExpired {
		return "expired", nil
	}
	return "unconfirmed", nil
}
