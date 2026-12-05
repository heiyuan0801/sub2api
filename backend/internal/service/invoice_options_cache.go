package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	"github.com/google/uuid"
)

func invoiceOptionsRevision(settingsHash [sha256.Size]byte, epoch string) [sha256.Size]byte {
	return sha256.Sum256([]byte(string(settingsHash[:]) + epoch))
}

// Every node loads the epoch together with the configuration. Bumping it under
// the configuration lock also fences previews already in flight from committing a stale quote.
func (s *InvoiceSettingsService) InvalidateProviderOptions(ctx context.Context, observed InvoiceConfig) (InvoiceConfig, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return InvoiceConfig{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", InvoiceConfigLockID); err != nil {
		return InvoiceConfig{}, err
	}
	current, err := s.LoadInTx(ctx, tx)
	if err != nil {
		return InvoiceConfig{}, err
	}
	if current.BaseURL != observed.BaseURL || current.AccountScope != observed.AccountScope || current.APIKey != observed.APIKey {
		return InvoiceConfig{}, errInvoiceConfigChanged
	}
	epoch := uuid.NewString()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO settings (key, value, updated_at) VALUES ($1, $2, NOW())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = EXCLUDED.updated_at
	`, invoiceOptionsEpochKey, epoch); err != nil {
		return InvoiceConfig{}, err
	}
	if err := tx.Commit(); err != nil {
		return InvoiceConfig{}, err
	}
	current.optionsRevision = invoiceOptionsRevision(current.settingsRevision, epoch)
	return current, nil
}

func (s *InvoiceService) invalidateInvoiceProviderOptions(ctx context.Context, cfg InvoiceConfig) {
	settings, ok := s.config.(interface {
		InvalidateProviderOptions(context.Context, InvoiceConfig) (InvoiceConfig, error)
	})
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := settings.InvalidateProviderOptions(ctx, cfg); err != nil {
		slog.WarnContext(ctx, "could not invalidate invoice provider options", "error", err)
	}
}

func (s *InvoiceSettingsService) ProviderOptions(ctx context.Context, cfg InvoiceConfig) (*invoice.OptionsResponse, error) {
	if cfg.BaseURL == "" || cfg.APIKey == "" {
		return nil, errInvoiceConfigMissing
	}
	cacheKey := sha256.Sum256([]byte(cfg.BaseURL + "\x00" + cfg.APIKey + string(cfg.optionsRevision[:])))
	s.optionsMu.Lock()
	cached := s.options
	hit := s.optionsKey == cacheKey && time.Now().Before(s.optionsExpiresAt)
	s.optionsMu.Unlock()
	if hit {
		return cached, nil
	}
	result := s.optionsFetch.DoChan(hex.EncodeToString(cacheKey[:]), func() (any, error) {
		requestCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		options, err := s.upstream.GetOptions(requestCtx, cfg.BaseURL, cfg.APIKey)
		if err != nil {
			return nil, errInvoiceProvider
		}
		s.optionsMu.Lock()
		s.optionsKey, s.options, s.optionsExpiresAt = cacheKey, options, time.Now().Add(invoiceOptionsTTL)
		s.optionsMu.Unlock()
		return options, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case outcome := <-result:
		if outcome.Err != nil {
			return nil, outcome.Err
		}
		options, ok := outcome.Val.(*invoice.OptionsResponse)
		if !ok {
			return nil, errInvoiceProvider
		}
		return options, nil
	}
}
