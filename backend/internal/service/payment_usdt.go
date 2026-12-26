package service

import (
	"context"
	"database/sql"
	"log/slog"
	"os"

	"github.com/Wei-Shaw/sub2api/internal/cryptopayhost"
	infra "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

func (s *PaymentService) initDirectUSDT(db *sql.DB) {
	if s == nil || db == nil {
		return
	}
	runtime, err := cryptopayhost.Open(db, s.entClient, s, os.Getenv("SUB2API_USDT_CONFIG"))
	if err != nil {
		slog.Error("USDT direct deposits unavailable", "error", err)
		return
	}
	s.direct = runtime
}

func (s *PaymentService) DirectEnabled(cfg *PaymentConfig) bool {
	return s != nil && s.direct != nil && cfg != nil && cfg.Enabled && !cfg.BalanceDisabled && s.direct.Engine.Config().Enabled
}
func (s *PaymentService) DirectUSDT(ctx context.Context) (*cryptopayhost.Runtime, error) {
	cfg, err := s.configService.GetPaymentConfig(ctx)
	if err != nil {
		return nil, err
	}
	if !s.DirectEnabled(cfg) {
		return nil, infra.Forbidden("USDT_DISABLED", "USDT deposits are unavailable")
	}
	return s.direct, nil
}
func (s *PaymentService) DirectAdmin() *cryptopayhost.Runtime { return s.direct }
