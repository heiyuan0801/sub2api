package routes

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/invoice"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestInvoiceRoutesPostgresConfigAndWebhook(t *testing.T) {
	dsn := os.Getenv("SUB2API_INVOICE_ROUTE_TEST_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_INVOICE_ROUTE_TEST_DSN to a disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	adminDB, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, adminDB.Close()) })
	schema := "invoice_routes_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = adminDB.ExecContext(ctx, "CREATE SCHEMA "+pq.QuoteIdentifier(schema))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := adminDB.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE")
		require.NoError(t, err)
	})

	dbURL, err := url.Parse(dsn)
	require.NoError(t, err)
	params := dbURL.Query()
	params.Set("search_path", schema)
	dbURL.RawQuery = params.Encode()
	db, err := sql.Open("postgres", dbURL.String())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	db.SetMaxOpenConns(1)
	_, err = db.ExecContext(ctx, `
		CREATE TABLE settings (key text PRIMARY KEY, value text NOT NULL, updated_at timestamptz NOT NULL);
		CREATE TABLE users (id bigint PRIMARY KEY, email text, balance numeric, frozen_balance numeric, deleted_at timestamptz);
		CREATE TABLE invoice_webhook_events (event_id text PRIMARY KEY, event_type text, sequence bigint, invoice_no text);
		CREATE TABLE invoice_requests (id bigserial PRIMARY KEY, user_id bigint, invoice_no text, upstream_invoice_id text,
			status text, upstream_account text, submission_token text, red_flush_status text, invoice_option_id text NOT NULL DEFAULT '');
		INSERT INTO users (id, email, balance, frozen_balance) VALUES (1, 'invoice@example.test', 10, 0);
	`)
	require.NoError(t, err)

	var cfg config.Config
	cfg.Totp.EncryptionKey = strings.Repeat("ab", 32)
	encryptor, err := repository.NewAESEncryptor(&cfg)
	require.NoError(t, err)
	upstream := invoice.NewClient()
	settings := service.NewInvoiceSettingsService(db, encryptor, upstream)
	invoices := service.NewInvoiceService(db, settings, upstream, nil, nil)
	router := gin.New()
	auth := func(c *gin.Context) {
		if c.GetHeader("Authorization") != "test-authenticated-session" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Next()
	}
	RegisterInvoiceRoutes(router.Group("/api/v1"), handler.NewInvoiceHandler(invoices, settings),
		middleware.JWTAuthMiddleware(auth), middleware.AdminAuthMiddleware(auth),
		func(c *gin.Context) { c.Next() },
		func(c *gin.Context) {
			if c.GetHeader("X-Test-Step-Up") == "" {
				c.AbortWithStatus(http.StatusForbidden)
			}
		}, nil, nil)

	const testKey = "invoice-integration-bearer-placeholder"
	const testSecret = "invoice-integration-hmac-placeholder"
	const configPath = "/api/v1/admin/payment/invoices/config"
	const webhookPath = "/api/v1/payment/webhook/invoice"

	call := func(method, path, body string, stepUp bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "test-authenticated-session")
		req.Header.Set("Content-Type", "application/json")
		if stepUp {
			req.Header.Set("X-Test-Step-Up", "1")
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}

	res := call(http.MethodGet, "/api/v1/payment/invoices/availability", "", false)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), `"enabled":false`)
	require.NotContains(t, res.Body.String(), `"has_invoices"`)
	_, err = db.ExecContext(ctx, `INSERT INTO invoice_requests (user_id, status) VALUES (1, 'COMPLETED')`)
	require.NoError(t, err)
	res = call(http.MethodGet, "/api/v1/payment/invoices/availability", "", false)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), `"enabled":false`)
	require.NotContains(t, res.Body.String(), `"has_invoices"`)
	const userInvoicePath = "/api/v1/payment/invoices"
	for _, request := range []struct{ method, path, body string }{
		{http.MethodGet, "/options", ""},
		{http.MethodPost, "/eligibility", `{"payment_order_ids":[1]}`},
		{http.MethodPost, "/preview", `{"payment_order_ids":[1]}`},
		{http.MethodPost, "", `{"payment_order_ids":[1],"idempotency_key":"example","buyer_name":"Customer"}`},
		{http.MethodGet, "", ""},
		{http.MethodGet, "/1", ""},
		{http.MethodPost, "/1/sync", ""},
		{http.MethodGet, "/1/download", ""},
	} {
		res = call(request.method, userInvoicePath+request.path, request.body, false)
		require.Equal(t, http.StatusForbidden, res.Code, request.method+" "+request.path+": "+res.Body.String())
		require.Contains(t, res.Body.String(), `"INVOICE_DISABLED"`)
	}
	const retryPath = "/api/v1/admin/payment/invoices/1/retry-submission"
	res = call(http.MethodPost, retryPath, "", false)
	require.Equal(t, http.StatusForbidden, res.Code)
	res = call(http.MethodPost, retryPath, `{"invoice_option_id":"changed"}`, true)
	require.Equal(t, http.StatusBadRequest, res.Code)
	res = call(http.MethodPost, "/api/v1/payment/invoices/1/retry-submission", "", true)
	require.Equal(t, http.StatusNotFound, res.Code)

	patch := fmt.Sprintf(`{"invoice_api_base_url":"https://billing.example.test/api/v1","invoice_api_key":%q,"invoice_webhook_secret":%q}`, testKey, testSecret)
	res = call(http.MethodPut, configPath, patch, false)
	require.Equal(t, http.StatusForbidden, res.Code)
	res = call(http.MethodPut, configPath, patch, true)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	res = call(http.MethodGet, configPath, "", false)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), `"invoice_has_api_key":true`)
	require.Contains(t, res.Body.String(), `"invoice_has_webhook_secret":true`)
	require.NotContains(t, res.Body.String(), testKey)
	require.NotContains(t, res.Body.String(), testSecret)
	var stored string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT value FROM settings").Scan(&stored))
	require.NotContains(t, stored, testKey)
	require.NotContains(t, stored, testSecret)

	body := `{"id":"event-test-1", "type":"webhook.test", "sequence":0, "data":{"ping":true}}`
	signed := func(secret, payload string, stamp time.Time) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, webhookPath, strings.NewReader(payload))
		ts := strconv.FormatInt(stamp.Unix(), 10)
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(ts + "." + payload))
		req.Header.Set(invoice.HeaderWebhookID, "event-test-1")
		req.Header.Set(invoice.HeaderWebhookEvent, invoice.EventWebhookTest)
		req.Header.Set(invoice.HeaderWebhookTimestamp, ts)
		req.Header.Set(invoice.HeaderWebhookSignature, fmt.Sprintf("sha256=%x", mac.Sum(nil)))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}
	now := time.Now()
	require.Equal(t, http.StatusOK, signed(testSecret, body, now).Code)
	require.Equal(t, http.StatusOK, signed(testSecret, body, now).Code)
	require.Equal(t, http.StatusUnauthorized, signed("incorrect-secret", body, now).Code)
	require.Equal(t, http.StatusUnauthorized, signed(testSecret, body, now.Add(-6*time.Minute)).Code)
	require.Equal(t, http.StatusRequestEntityTooLarge, signed(testSecret, strings.Repeat("a", invoice.MaxWebhookBodyBytes+1), now).Code)
	var deliveries int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM invoice_webhook_events").Scan(&deliveries))
	require.Equal(t, 1, deliveries)

	loaded, err := settings.Load(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO invoice_requests (invoice_no, upstream_invoice_id, status, upstream_account,
		submission_token, red_flush_status) VALUES ('test-application', '', 'UNKNOWN', $1, 'persisted-claim', 'NONE')`, loaded.AccountScope)
	require.NoError(t, err)
	res = call(http.MethodPut, configPath, `{"invoice_api_key":"replacement-fixture"}`, true)
	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), "INVOICE_KEY_ROTATION_BLOCKED")

	switchEndpoint := `{"invoice_api_base_url":"https://other.example.test"}`
	res = call(http.MethodPut, configPath, switchEndpoint, true)
	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), "INVOICE_SCOPE_LOCKED")
	require.Contains(t, res.Body.String(), `"pending_review":"0"`)
	require.Contains(t, res.Body.String(), `"unsettled":"1"`)
	require.Contains(t, res.Body.String(), `"issued":"0"`)
	_, err = db.ExecContext(ctx, `UPDATE invoice_requests SET status = 'CANCELLED'`)
	require.NoError(t, err)
	res = call(http.MethodPut, configPath, switchEndpoint, true)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), `"invoice_has_api_key":false`)
	require.Contains(t, res.Body.String(), `"invoice_has_webhook_secret":false`)

	v1 := `{"invoice_api_base_url":"https://other.example.test/api/v1/open/v1","invoice_api_key":"v1-config-fixture"}`
	res = call(http.MethodPut, configPath, v1, true)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), `"invoice_protocol":"open_v1"`)
	loaded, err = settings.Load(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO invoice_requests (invoice_no, upstream_invoice_id, status, upstream_account,
		submission_token, red_flush_status, invoice_option_id) VALUES ('pending-v1', '', 'PENDING_REVIEW', $1, '', 'NONE', 'option:normal')`, loaded.AccountScope)
	require.NoError(t, err)
	res = call(http.MethodPut, configPath, `{"invoice_api_key":"different-account-fixture"}`, true)
	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), "INVOICE_KEY_ROTATION_BLOCKED")
}
