package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestInvoiceAgreementPreservesLegacyFingerprint(t *testing.T) {
	const legacy = `{"payment_order_ids":[7],"redeem_code_ids":null,"category":"normal","seller":"default","tax_rate":"EXEMPT",` +
		`"idempotency_key":"","buyer_name":"Invoice Customer","buyer_tax_id":"","item_name":"","specification":"","unit":"","remark":""}`
	expected := sha256.Sum256([]byte(legacy))
	for _, version := range []string{"", "invoice-notice-v0", InvoiceAgreementVersion} {
		_, fingerprint, err := normalizeInvoiceCreate(InvoiceCreateInput{
			PaymentOrderIDs: []int64{7}, IdempotencyKey: "existing-application", BuyerName: "Invoice Customer",
			Category: "normal", Seller: "default", TaxRate: "EXEMPT", AgreementVersion: version,
		})
		require.NoError(t, err)
		require.Equal(t, hex.EncodeToString(expected[:]), fingerprint)
	}
}

func TestInvoiceUserJSONOmitsAdminFields(t *testing.T) {
	id := int64(7)
	now := time.Now()
	record := InvoiceRequest{
		InvoiceFeeCalculation: InvoiceFeeCalculation{
			UpstreamFeeRate: InvoiceDecimal{decimal.NewFromInt(6)}, SurchargeFeeRate: InvoiceDecimal{decimal.NewFromInt(1)},
			UserFeeRate: InvoiceDecimal{decimal.NewFromInt(7)}, FeeAmountCNY: InvoiceDecimal{decimal.NewFromInt(14)},
		},
		InvoiceUserFields: InvoiceUserFields{
			ID: 11, InvoiceNo: "INV-FIXTURE", Status: InvoiceStatusCompleted, FeeRefunded: true,
			ApplicationNo: "customer-reference", BuyerName: "Customer", InvoiceOptionLabel: "文化公司 | 手续费6%",
		},
		InvoiceAdminFields: InvoiceAdminFields{
			UpstreamInvoiceID: "provider-record", UpstreamOrigin: "https://provider.example.test",
			UpstreamRefunded: true, UpstreamChargeCNY: InvoiceDecimal{decimal.NewFromInt(5)},
			FeeLedgerID: &id, RefundLedgerID: &id, ReviewedBy: &id, LastSyncedAt: &now, LastWebhookSequence: 17,
			UpstreamSnapshot: json.RawMessage(`{"internal":true}`), LastError: "internal", Audits: []InvoiceAuditEntry{{Action: "REVIEW"}},
		},
	}
	encode := func() map[string]any {
		t.Helper()
		data, err := json.Marshal(record)
		require.NoError(t, err)
		var fields map[string]any
		require.NoError(t, json.Unmarshal(data, &fields))
		return fields
	}
	admin := encode()
	require.Equal(t, "provider-record", admin["upstream_invoice_id"])
	require.EqualValues(t, 5, admin["upstream_charge_cny"])
	require.EqualValues(t, 6, admin["upstream_fee_rate"])
	require.EqualValues(t, 1, admin["surcharge_fee_rate"])
	require.Equal(t, "文化公司 | 手续费6%", admin["invoice_option_label"])
	hideInvoiceInternals(&record)
	public := encode()
	require.Equal(t, "INV-FIXTURE", public["invoice_no"])
	require.Equal(t, "customer-reference", public["application_no"])
	require.Equal(t, true, public["fee_refunded"])
	require.EqualValues(t, 7, public["user_fee_rate"])
	require.EqualValues(t, 14, public["fee_amount_cny"])
	require.Equal(t, "文化公司", public["invoice_option_label"])
	require.Equal(t, "文化公司 | 手续费6%", record.InvoiceOptionLabel)
	for _, key := range []string{
		"upstream_invoice_id", "upstream_charge_cny", "upstream_origin", "upstream_refunded", "upstream_fee_rate", "surcharge_fee_rate",
		"fee_ledger_id", "refund_ledger_id", "reviewed_by", "last_synced_at", "last_webhook_sequence", "upstream_snapshot", "last_error", "audits",
	} {
		require.NotContains(t, public, key)
	}
}

type invoiceReviewTestUpstream struct {
	invoiceSettingsUpstream
	productID string
	lookup    func(context.Context, string) (*invoice.InvoiceSnapshot, error)
}

func (u *invoiceReviewTestUpstream) GetOptions(context.Context, string, string) (*invoice.OptionsResponse, error) {
	return &invoice.OptionsResponse{Products: []invoice.ProductOption{{ID: u.productID}}}, nil
}

func (u *invoiceReviewTestUpstream) GetBalance(context.Context, string, string) (*invoice.BalanceResponse, error) {
	return &invoice.BalanceResponse{Currency: "CNY", Balance: "100.00"}, nil
}

func (u *invoiceReviewTestUpstream) GetInvoice(ctx context.Context, _, _, number string) (*invoice.InvoiceSnapshot, error) {
	return u.lookup(ctx, number)
}

type invoiceReviewTestEncryptor struct{}

func (invoiceReviewTestEncryptor) Encrypt(value string) (string, error) {
	return base64.StdEncoding.EncodeToString([]byte(value)), nil
}

func (invoiceReviewTestEncryptor) Decrypt(value string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(value)
	return string(data), err
}

func invoiceReviewSettingsDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("SUB2API_INVOICE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_INVOICE_TEST_POSTGRES_DSN for invoice settings concurrency tests")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	schema := "invoice_review_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema))
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE") })
	locator, err := url.Parse(dsn)
	require.NoError(t, err)
	query := locator.Query()
	query.Set("search_path", schema)
	locator.RawQuery = query.Encode()
	db, err := sql.Open("postgres", locator.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
		CREATE TABLE settings(key text PRIMARY KEY, value text NOT NULL, updated_at timestamptz NOT NULL);
		CREATE TABLE invoice_requests(
			id bigserial PRIMARY KEY, invoice_no text, upstream_invoice_id text, status text, upstream_account text,
			submission_token text, red_flush_status text NOT NULL DEFAULT 'NONE', invoice_option_id text NOT NULL DEFAULT ''
		)`)
	require.NoError(t, err)
	return db
}

func TestInvoiceProductInvalidationRefreshesOtherNodes(t *testing.T) {
	db := invoiceReviewSettingsDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	upstream := &invoiceReviewTestUpstream{productID: "old-version"}
	first := &InvoiceSettingsService{db: db, encryptor: invoiceReviewTestEncryptor{}, upstream: upstream}
	second := &InvoiceSettingsService{db: db, encryptor: invoiceReviewTestEncryptor{}, upstream: upstream}
	key := "fixture-access"
	_, err := first.Update(ctx, InvoiceConfigPatch{APIKey: &key})
	require.NoError(t, err)
	initial, err := second.Load(ctx)
	require.NoError(t, err)
	old, err := second.ProviderOptions(ctx, initial)
	require.NoError(t, err)
	require.Equal(t, "old-version", old.Products[0].ID)
	upstream.productID = "replacement-version"
	refreshed, err := first.InvalidateProviderOptions(ctx, initial)
	require.NoError(t, err)
	other, err := second.Load(ctx)
	require.NoError(t, err)
	require.Equal(t, refreshed.optionsRevision, other.optionsRevision)
	require.NotEqual(t, initial.optionsRevision, other.optionsRevision)
	require.False(t, sameInvoicePricing(initial, other), "an in-flight user request priced under the old revision cannot debit")
	fresh, err := second.ProviderOptions(ctx, other)
	require.NoError(t, err)
	require.Equal(t, "replacement-version", fresh.Products[0].ID)

	upstream.productID = "new-admin-refresh"
	report, err := first.TestConnection(ctx)
	require.NoError(t, err)
	require.Equal(t, "new-admin-refresh", report.Options.Products[0].ID)
	other, err = second.Load(ctx)
	require.NoError(t, err)
	fresh, err = second.ProviderOptions(ctx, other)
	require.NoError(t, err)
	require.Equal(t, "new-admin-refresh", fresh.Products[0].ID)
}

func TestInvoiceRotationRechecksReferencesWithoutLockingDuringHTTP(t *testing.T) {
	db := invoiceReviewSettingsDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	upstream := &invoiceReviewTestUpstream{}
	settings := &InvoiceSettingsService{db: db, encryptor: invoiceReviewTestEncryptor{}, upstream: upstream}
	oldKey, newKey := "fixture-old", "fixture-replacement"
	initial, err := settings.Update(ctx, InvoiceConfigPatch{APIKey: &oldKey})
	require.NoError(t, err)
	insert := func(execer interface {
		ExecContext(context.Context, string, ...any) (sql.Result, error)
	}, no string) {
		t.Helper()
		_, err := execer.ExecContext(ctx, `
			INSERT INTO invoice_requests (invoice_no, upstream_invoice_id, status, upstream_account, submission_token, invoice_option_id)
			VALUES ($1, $2, 'PENDING', $3, 'claim', 'v1-product')
		`, no, "up-"+no, initial.AccountScope)
		require.NoError(t, err)
	}
	insert(db, "a")
	lookupStarted, releaseLookup := make(chan struct{}), make(chan struct{})
	upstream.lookup = func(ctx context.Context, number string) (*invoice.InvoiceSnapshot, error) {
		close(lookupStarted)
		select {
		case <-releaseLookup:
			return &invoice.InvoiceSnapshot{ID: "up-" + number, Request: invoice.CreateInvoiceRequest{OrderID: number}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	outcome := make(chan error, 1)
	go func() {
		_, err := settings.Update(ctx, InvoiceConfigPatch{APIKey: &newKey})
		outcome <- err
	}()
	select {
	case <-lookupStarted:
	case <-ctx.Done():
		t.Fatal("key verification did not reach upstream")
	}
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	var sharedLockAvailable bool
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock_shared($1)`, InvoiceConfigLockID).Scan(&sharedLockAvailable))
	require.True(t, sharedLockAvailable, "waiting for upstream must not block invoice traffic")
	insert(tx, "b")
	require.NoError(t, tx.Commit())
	close(releaseLookup)
	require.ErrorIs(t, <-outcome, errInvoiceKeyRotation, "a new record was not verified under the new key")
	latest, err := settings.Load(ctx)
	require.NoError(t, err)
	require.Equal(t, oldKey, latest.APIKey)
	upstream.lookup = func(_ context.Context, number string) (*invoice.InvoiceSnapshot, error) {
		return &invoice.InvoiceSnapshot{ID: "up-" + number, Request: invoice.CreateInvoiceRequest{OrderID: number}}, nil
	}
	updated, err := settings.Update(ctx, InvoiceConfigPatch{APIKey: &newKey})
	require.NoError(t, err)
	require.Equal(t, newKey, updated.APIKey)
	require.Equal(t, initial.AccountScope, updated.AccountScope)
}
