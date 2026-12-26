//go:build integration

package service

import (
	"context"
	"database/sql"
	"time"

	cp "github.com/Wei-Shaw/sub2api/internal/cryptopay"
)

type LocalUSDTTestReader func(context.Context, int64, time.Time, map[int64]bool) (cp.CheckoutBatch, error)

func (f LocalUSDTTestReader) Scan(ctx context.Context, h int64, t time.Time, w map[int64]bool) (cp.CheckoutBatch, error) {
	return f(ctx, h, t, w)
}

// Test-only injection. The release binary always constructs a validating node.
func (s *PaymentService) TestLocalListener(db *sql.DB, secret SecretEncryptor, stub LocalUSDTTestReader) func(context.Context) {
	s.localUSDT = newLocalUSDTStore(db, secret)
	s.localUSDT.reader = func(chain, address, endpoint, key string) (usdtReader, error) {
		if _, err := cp.NewCheckoutNode(chain, address, endpoint, key); err != nil {
			return nil, err
		}
		return stub, nil
	}
	return s.pollLocalUSDT
}
