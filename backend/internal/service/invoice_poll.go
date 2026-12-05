package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/invoice"
)

const (
	invoicePollInterval = 3 * time.Second
	invoicePollSuccess  = 8 * time.Second
	invoicePollTimeout  = 10 * time.Second
)

type InvoicePollWorker struct {
	invoices *InvoiceService
	settings *InvoiceSettingsService
	cancel   context.CancelFunc
	done     sync.WaitGroup
}

func ProvideInvoicePollWorker(invoices *InvoiceService, settings *InvoiceSettingsService, cfg *config.Config) *InvoicePollWorker {
	worker := &InvoicePollWorker{invoices: invoices, settings: settings}
	if cfg.RunsBackgroundJobs() {
		ctx, cancel := context.WithCancel(context.Background())
		worker.cancel = cancel
		worker.done.Add(1)
		go worker.run(ctx)
	}
	return worker
}

func (w *InvoicePollWorker) Stop() {
	if w != nil && w.cancel != nil {
		w.cancel()
		w.done.Wait()
	}
}

func (w *InvoicePollWorker) run(ctx context.Context) {
	defer w.done.Done()
	ticker := time.NewTicker(invoicePollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.poll(ctx); err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "invoice provider poll could not persist reconciliation", "error", err)
			}
		}
	}
}

type invoicePollClaim struct {
	id         int64
	failures   int
	leaseUntil time.Time
}

func claimInvoicePoll(ctx context.Context, db *sql.DB, cfg InvoiceConfig) (invoicePollClaim, error) {
	var claim invoicePollClaim
	err := db.QueryRowContext(ctx, `
		WITH due AS MATERIALIZED (
			SELECT id FROM invoice_requests
			WHERE upstream_account = $1 AND upstream_origin = $2
				AND submission_token <> '' AND status IN ('SUBMITTING','QUEUED','PENDING','UNKNOWN')
				AND poll_not_before <= NOW()
				AND (upstream_operation_until IS NULL OR upstream_operation_until <= NOW())
			ORDER BY poll_not_before, id
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		), slot AS (
			INSERT INTO invoice_provider_poll_schedule (upstream_account, next_attempt_at)
			SELECT $1, NOW() + INTERVAL '25 seconds' FROM due
			ON CONFLICT (upstream_account) DO UPDATE SET next_attempt_at = EXCLUDED.next_attempt_at
				WHERE invoice_provider_poll_schedule.next_attempt_at <= NOW()
			RETURNING upstream_account
		)
		UPDATE invoice_requests r
		SET poll_not_before = NOW() + INTERVAL '25 seconds'
		FROM due, slot
		WHERE r.id = due.id
		RETURNING r.id, r.poll_failures, r.poll_not_before
	`, cfg.AccountScope, cfg.BaseURL).Scan(&claim.id, &claim.failures, &claim.leaseUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return invoicePollClaim{}, nil
	}
	return claim, err
}

func (w *InvoicePollWorker) poll(ctx context.Context) error {
	lookupCtx, cancelLookup := context.WithTimeout(ctx, 3*time.Second)
	cfg, err := w.settings.Load(lookupCtx)
	if err != nil || cfg.Protocol != "open_v1" || cfg.APIKey == "" || cfg.AccountScope == "" {
		cancelLookup()
		return err
	}
	claim, err := claimInvoicePoll(lookupCtx, w.invoices.db, cfg)
	cancelLookup()
	if err != nil || claim.id == 0 {
		return err
	}

	pollCtx, cancelPoll := context.WithTimeout(ctx, invoicePollTimeout)
	_, syncErr := w.invoices.Sync(pollCtx, 0, claim.id)
	cancelPoll()

	finishCtx, cancelFinish := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancelFinish()
	return completeInvoicePoll(finishCtx, w.invoices.db, cfg.AccountScope, claim, syncErr)
}

func completeInvoicePoll(ctx context.Context, db *sql.DB, scope string, claim invoicePollClaim, syncErr error) error {
	now := time.Now()
	failures := 0
	delay := invoicePollSuccess
	if syncErr != nil && !errors.Is(syncErr, ErrInvoiceSyncBusy) {
		failures = min(claim.failures+1, 7)
		delay = time.Duration(8<<failures) * time.Second
		delay = min(delay, 10*time.Minute) + time.Duration(rand.IntN(5))*time.Second
	}
	pause := invoicePollProviderDelay(syncErr, now)
	if pause > delay {
		delay = pause
	}
	_, err := db.ExecContext(ctx, `
		WITH finished AS (
			UPDATE invoice_requests SET poll_not_before = NOW() + $6 * INTERVAL '1 millisecond', poll_failures = $4
			WHERE id = $2 AND poll_not_before = $3
			RETURNING id
		)
		UPDATE invoice_provider_poll_schedule
		SET next_attempt_at = GREATEST(next_attempt_at - INTERVAL '22 seconds', NOW() + $5 * INTERVAL '1 millisecond')
		WHERE upstream_account = $1 AND next_attempt_at = $3 AND EXISTS (SELECT 1 FROM finished)
	`, scope, claim.id, claim.leaseUntil, failures, pause.Milliseconds(), delay.Milliseconds())
	return err
}

func invoicePollProviderDelay(err error, now time.Time) time.Duration {
	var upstream *invoice.UpstreamError
	if !errors.As(err, &upstream) {
		return 0
	}
	switch upstream.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return 5 * time.Minute
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		var requestedWait time.Duration
		if seconds, err := strconv.ParseUint(upstream.RetryAfter, 10, 32); err == nil {
			requestedWait = time.Duration(seconds) * time.Second
		} else if retryAt, err := http.ParseTime(upstream.RetryAfter); err == nil {
			requestedWait = retryAt.Sub(now)
		}
		if requestedWait < 30*time.Second {
			requestedWait = 30 * time.Second
		}
		return requestedWait + time.Duration(1+rand.IntN(5))*time.Second
	}
	return 0
}
