package service

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestInvoicePollRetryAfter(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for _, retryAfter := range []string{"90", now.Add(90 * time.Second).Format(http.TimeFormat)} {
		wait := invoicePollProviderDelay(&invoice.UpstreamError{StatusCode: http.StatusTooManyRequests, RetryAfter: retryAfter}, now)
		require.GreaterOrEqual(t, wait, 91*time.Second)
		require.LessOrEqual(t, wait, 95*time.Second)
	}
	require.Zero(t, invoicePollProviderDelay(&invoice.UpstreamError{StatusCode: http.StatusNotFound}, now))
}

func TestInvoicePollPostgresLeasesAndRetry(t *testing.T) {
	dsn := os.Getenv("SUB2API_INVOICE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_INVOICE_TEST_POSTGRES_DSN for polling concurrency tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })
	schema := "invoice_poll_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.ExecContext(ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE")
		require.NoError(t, err)
	})

	dsnURL, err := url.Parse(dsn)
	require.NoError(t, err)
	query := dsnURL.Query()
	query.Set("search_path", schema)
	dsnURL.RawQuery = query.Encode()
	db, err := sql.Open("postgres", dsnURL.String())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	_, err = db.ExecContext(ctx, `
		CREATE TABLE invoice_requests (
			id BIGINT PRIMARY KEY, upstream_account TEXT, upstream_origin TEXT, status TEXT,
			submission_token TEXT, upstream_operation_until TIMESTAMPTZ
		)
	`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/270_invoice_open_v1_polling.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)

	cfg := defaultInvoiceConfig()
	cfg.AccountScope = "private-poll-fixture-scope"
	_, err = db.ExecContext(ctx, `
		INSERT INTO invoice_requests (id, upstream_account, upstream_origin, status, submission_token, upstream_operation_until)
		VALUES
			(1,$1,$2,'PENDING','claim-1',NULL),
			(2,$1,$2,'UNKNOWN','claim-2',NULL),
			(3,$1,$2,'COMPLETED','claim-3',NULL),
			(4,$1,$2,'SUBMITTING','claim-4',NOW()+INTERVAL '1 minute'),
			(5,$1,$2,'PENDING','',NULL),
			(6,$1,'https://other.example.test/api/v1/open/v1','PENDING','claim-6',NULL)
	`, cfg.AccountScope, cfg.BaseURL)
	require.NoError(t, err)

	claims := make(chan invoicePollClaim, 4)
	failures := make(chan error, 4)
	var attempts sync.WaitGroup
	for range 4 {
		attempts.Go(func() {
			claim, err := claimInvoicePoll(ctx, db, cfg)
			claims <- claim
			failures <- err
		})
	}
	attempts.Wait()
	close(claims)
	close(failures)
	for err := range failures {
		require.NoError(t, err)
	}
	var claimed []invoicePollClaim
	for claim := range claims {
		if claim.id != 0 {
			claimed = append(claimed, claim)
		}
	}
	require.Len(t, claimed, 1)
	require.Contains(t, []int64{1, 2}, claimed[0].id)

	err = completeInvoicePoll(ctx, db, cfg.AccountScope, claimed[0], &invoice.UpstreamError{
		StatusCode: http.StatusTooManyRequests, RetryAfter: "90",
	})
	require.NoError(t, err)
	var gateSeconds float64
	err = db.QueryRowContext(ctx, `
		SELECT EXTRACT(EPOCH FROM (next_attempt_at-NOW()))::double precision
		FROM invoice_provider_poll_schedule WHERE upstream_account = $1
	`, cfg.AccountScope).Scan(&gateSeconds)
	require.NoError(t, err)
	require.Greater(t, gateSeconds, 89.0)
	blocked, err := claimInvoicePoll(ctx, db, cfg)
	require.NoError(t, err)
	require.Zero(t, blocked.id)

	_, err = db.ExecContext(ctx, "UPDATE invoice_provider_poll_schedule SET next_attempt_at = NOW()")
	require.NoError(t, err)
	second, err := claimInvoicePoll(ctx, db, cfg)
	require.NoError(t, err)
	require.EqualValues(t, 3-claimed[0].id, second.id)
	require.NoError(t, completeInvoicePoll(ctx, db, cfg.AccountScope, second, nil))
	_, err = db.ExecContext(ctx, "UPDATE invoice_provider_poll_schedule SET next_attempt_at = NOW()")
	require.NoError(t, err)
	done, err := claimInvoicePoll(ctx, db, cfg)
	require.NoError(t, err)
	require.Zero(t, done.id)
}
