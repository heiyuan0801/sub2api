package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

const (
	// InvoiceConfigLockID serializes configuration changes with invoice submissions and webhook updates.
	InvoiceConfigLockID    int64 = 742918126702
	invoiceConfigKey             = "invoice_openapi_v2_config"
	invoiceOptionsEpochKey       = "invoice_provider_options_epoch"
	invoiceOptionsTTL            = 5 * time.Minute
	defaultInvoiceBaseURL        = "https://bill.aitokengw.com/api/v1/open/v1"
)

var (
	errInvoiceConfigInvalid      = infraerrors.BadRequest("INVOICE_CONFIG_INVALID", "Check the invoice configuration values")
	errInvoiceConfigMissing      = infraerrors.Conflict("INVOICE_CONFIG_MISSING", "Configure the invoice provider URL and API key first")
	errInvoiceConfigChanged      = infraerrors.Conflict("INVOICE_CONFIG_CHANGED", "Invoice settings changed during verification; reload and try again")
	errInvoiceScopeLocked        = infraerrors.Conflict("INVOICE_SCOPE_LOCKED", "Existing invoices still require access to the current provider for review, reconciliation, download or red-flush")
	errInvoiceKeyRotation        = infraerrors.Conflict("INVOICE_KEY_ROTATION_BLOCKED", "Reconcile unknown submissions and verify access to existing invoices before rotating the key")
	errInvoiceProvider           = infraerrors.ServiceUnavailable("INVOICE_PROVIDER_UNAVAILABLE", "The invoice provider could not be reached or rejected the request")
	errInvoiceWebhookSecret      = infraerrors.Conflict("INVOICE_WEBHOOK_SECRET_MISSING", "Register the webhook or configure its signing secret first")
	errInvoiceWebhookPersist     = infraerrors.InternalServer("INVOICE_WEBHOOK_PERSIST_FAILED", "The provider updated the webhook, but its signing secret could not be saved. Register it again.")
	errInvoiceWebhookUnsupported = infraerrors.BadRequest("INVOICE_WEBHOOK_UNSUPPORTED", "This invoice protocol uses status queries")
)

type InvoiceConfig struct {
	Enabled          bool            `json:"invoice_enabled"`
	BaseURL          string          `json:"invoice_api_base_url"`
	Protocol         string          `json:"invoice_protocol"`
	HasAPIKey        bool            `json:"invoice_has_api_key"`
	SurchargePercent decimal.Decimal `json:"invoice_fee_surcharge_percent"`
	CNYToBalanceRate decimal.Decimal `json:"invoice_cny_to_balance_rate"`
	DefaultItem      string          `json:"invoice_default_item"`
	MinAmountCNY     decimal.Decimal `json:"invoice_min_amount_cny"`
	WebhookURL       string          `json:"invoice_webhook_url"`
	WebhookEnabled   bool            `json:"invoice_webhook_enabled"`
	HasWebhookSecret bool            `json:"invoice_has_webhook_secret"`
	APIKey           string          `json:"-"`
	WebhookSecret    string          `json:"-"`
	AccountScope     string          `json:"-"`
	settingsRevision [sha256.Size]byte
	optionsRevision  [sha256.Size]byte
}

type InvoiceConfigPatch struct {
	Enabled          *bool            `json:"invoice_enabled"`
	BaseURL          *string          `json:"invoice_api_base_url"`
	APIKey           *string          `json:"invoice_api_key"`
	SurchargePercent *decimal.Decimal `json:"invoice_fee_surcharge_percent"`
	CNYToBalanceRate *decimal.Decimal `json:"invoice_cny_to_balance_rate"`
	DefaultItem      *string          `json:"invoice_default_item"`
	MinAmountCNY     *decimal.Decimal `json:"invoice_min_amount_cny"`
	WebhookURL       *string          `json:"invoice_webhook_url"`
	WebhookSecret    *string          `json:"invoice_webhook_secret"`
}

type storedInvoiceConfig struct {
	InvoiceConfig
	EncryptedAPIKey        string `json:"invoice_api_key,omitempty"`
	EncryptedWebhookSecret string `json:"invoice_webhook_secret,omitempty"`
	Scope                  string `json:"account_scope,omitempty"`
}

type InvoiceProviderDiagnostics struct {
	Protocol       string                   `json:"protocol"`
	Options        *invoice.OptionsResponse `json:"options"`
	Balance        *invoice.BalanceResponse `json:"balance"`
	WebhookEnabled *bool                    `json:"webhook_enabled,omitempty"`
}

type InvoiceSettingsService struct {
	db        *sql.DB
	encryptor SecretEncryptor
	upstream  invoiceSettingsUpstream

	optionsMu        sync.Mutex
	optionsKey       [sha256.Size]byte
	optionsExpiresAt time.Time
	options          *invoice.OptionsResponse
	optionsFetch     singleflight.Group
}

type invoiceSettingsUpstream interface {
	GetOptions(context.Context, string, string) (*invoice.OptionsResponse, error)
	GetBalance(context.Context, string, string) (*invoice.BalanceResponse, error)
	GetInvoice(context.Context, string, string, string) (*invoice.InvoiceSnapshot, error)
	GetWebhook(context.Context, string, string) (*invoice.WebhookConfigResponse, error)
	SaveWebhook(context.Context, string, string, invoice.SaveWebhookRequest) (*invoice.WebhookConfigResponse, error)
	TestWebhook(context.Context, string, string) (*invoice.WebhookTestResponse, error)
}

func NewInvoiceSettingsService(db *sql.DB, encryptor SecretEncryptor, upstream *invoice.Client) *InvoiceSettingsService {
	return &InvoiceSettingsService{db: db, encryptor: encryptor, upstream: upstream}
}

func defaultInvoiceConfig() InvoiceConfig {
	return InvoiceConfig{
		BaseURL:          defaultInvoiceBaseURL,
		Protocol:         "open_v1",
		SurchargePercent: decimal.NewFromInt(1),
		CNYToBalanceRate: decimal.Zero,
		DefaultItem:      "技术服务费",
		MinAmountCNY:     decimal.New(1, -2),
	}
}

func invoiceProtocol(baseURL string) string {
	if invoice.IsOpenV1(baseURL) {
		return "open_v1"
	}
	return "open_v2"
}

type invoiceConfigQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *InvoiceSettingsService) Load(ctx context.Context) (InvoiceConfig, error) {
	return s.load(ctx, s.db)
}

func (s *InvoiceSettingsService) LoadInTx(ctx context.Context, tx *sql.Tx) (InvoiceConfig, error) {
	return s.load(ctx, tx)
}

func (s *InvoiceSettingsService) load(ctx context.Context, db invoiceConfigQueryer) (InvoiceConfig, error) {
	const query = `SELECT (SELECT value FROM settings WHERE key = $1), COALESCE((SELECT value FROM settings WHERE key = $2), '')`
	var raw sql.NullString
	var epoch string
	err := db.QueryRowContext(ctx, query, invoiceConfigKey, invoiceOptionsEpochKey).Scan(&raw, &epoch)
	if err != nil {
		return InvoiceConfig{}, err
	}
	stored := storedInvoiceConfig{InvoiceConfig: defaultInvoiceConfig()}
	if raw.Valid {
		if err := json.Unmarshal([]byte(raw.String), &stored); err != nil {
			return InvoiceConfig{}, errors.New("invalid stored invoice configuration")
		}
	}
	cfg := stored.InvoiceConfig
	cfg.AccountScope = stored.Scope
	cfg.Protocol = invoiceProtocol(cfg.BaseURL)
	cfg.settingsRevision = sha256.Sum256([]byte(raw.String))
	cfg.optionsRevision = invoiceOptionsRevision(cfg.settingsRevision, epoch)
	ciphertexts := []struct {
		ciphertext string
		dst        *string
	}{
		{stored.EncryptedAPIKey, &cfg.APIKey},
		{stored.EncryptedWebhookSecret, &cfg.WebhookSecret},
	}
	for _, secret := range ciphertexts {
		if secret.ciphertext == "" {
			continue
		}
		plain, err := s.encryptor.Decrypt(secret.ciphertext)
		if err != nil {
			return InvoiceConfig{}, errors.New("could not decrypt invoice provider configuration")
		}
		*secret.dst = plain
	}
	cfg.HasAPIKey = cfg.APIKey != ""
	cfg.HasWebhookSecret = cfg.WebhookSecret != ""
	return cfg, nil
}

func (s *InvoiceSettingsService) save(ctx context.Context, tx *sql.Tx, cfg InvoiceConfig) error {
	cfg.HasAPIKey = cfg.APIKey != ""
	cfg.HasWebhookSecret = cfg.WebhookSecret != ""
	stored := storedInvoiceConfig{InvoiceConfig: cfg, Scope: cfg.AccountScope}
	for _, secret := range []struct {
		plaintext string
		dst       *string
	}{
		{cfg.APIKey, &stored.EncryptedAPIKey},
		{cfg.WebhookSecret, &stored.EncryptedWebhookSecret},
	} {
		if secret.plaintext == "" {
			continue
		}
		ciphertext, err := s.encryptor.Encrypt(secret.plaintext)
		if err != nil {
			return errors.New("could not encrypt invoice provider configuration")
		}
		*secret.dst = ciphertext
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO settings (key, value, updated_at) VALUES ($1, $2, NOW())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = EXCLUDED.updated_at
	`, invoiceConfigKey, string(raw))
	return err
}

func (s *InvoiceSettingsService) update(ctx context.Context, change func(context.Context, *sql.Tx, InvoiceConfig) (InvoiceConfig, error)) (InvoiceConfig, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return InvoiceConfig{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", InvoiceConfigLockID); err != nil {
		return InvoiceConfig{}, err
	}
	cfg, err := s.LoadInTx(ctx, tx)
	if err != nil {
		return InvoiceConfig{}, err
	}
	next, err := change(ctx, tx, cfg)
	if err != nil {
		return InvoiceConfig{}, err
	}
	if err := s.save(ctx, tx, next); err != nil {
		return InvoiceConfig{}, err
	}
	if err := tx.Commit(); err != nil {
		return InvoiceConfig{}, err
	}
	next.HasAPIKey = next.APIKey != ""
	next.HasWebhookSecret = next.WebhookSecret != ""
	return next, nil
}

func (s *InvoiceSettingsService) Update(ctx context.Context, patch InvoiceConfigPatch) (InvoiceConfig, error) {
	prior, err := s.Load(ctx)
	if err != nil {
		return InvoiceConfig{}, err
	}
	proposed, err := applyInvoiceConfigPatch(prior, patch)
	if err != nil {
		return InvoiceConfig{}, err
	}
	verified := make(map[string]string)
	rotating := prior.BaseURL != "" && prior.BaseURL == proposed.BaseURL && proposed.APIKey != "" && prior.APIKey != proposed.APIKey
	if rotating {
		references, err := invoiceRotationReferences(ctx, s.db, prior)
		if err != nil {
			return InvoiceConfig{}, err
		}
		if err := s.verifyInvoiceRotation(ctx, proposed, references); err != nil {
			return InvoiceConfig{}, err
		}
		for _, ref := range references {
			verified[ref.number] = ref.id
		}
	}
	return s.update(ctx, func(ctx context.Context, tx *sql.Tx, current InvoiceConfig) (InvoiceConfig, error) {
		if current.settingsRevision != prior.settingsRevision {
			return InvoiceConfig{}, errInvoiceConfigChanged
		}
		if current.BaseURL != "" && (proposed.BaseURL != current.BaseURL || current.APIKey != "" && proposed.APIKey == "") {
			if err := checkInvoiceProviderScope(ctx, tx, current); err != nil {
				return InvoiceConfig{}, err
			}
		}
		if rotating {
			references, err := invoiceRotationReferences(ctx, tx, current)
			if err != nil {
				return InvoiceConfig{}, err
			}
			for _, ref := range references {
				if verified[ref.number] != ref.id {
					return InvoiceConfig{}, errInvoiceKeyRotation
				}
			}
		}
		return proposed, nil
	})
}

func applyInvoiceConfigPatch(cfg InvoiceConfig, patch InvoiceConfigPatch) (InvoiceConfig, error) {
	if patch.BaseURL != nil {
		base := strings.TrimSpace(*patch.BaseURL)
		if base != "" {
			var err error
			base, err = invoice.NormalizeBaseURL(base)
			if err != nil || len(base) > 512 {
				return InvoiceConfig{}, errInvoiceConfigInvalid
			}
		}
		if base != cfg.BaseURL {
			cfg.APIKey = ""
			cfg.WebhookSecret = ""
			cfg.WebhookURL = ""
			cfg.WebhookEnabled = false
			cfg.AccountScope = ""
		}
		cfg.BaseURL = base
	}
	if patch.APIKey != nil {
		cfg.APIKey = strings.TrimSpace(*patch.APIKey)
	}
	if patch.WebhookSecret != nil {
		cfg.WebhookSecret = strings.TrimSpace(*patch.WebhookSecret)
	}
	if patch.WebhookURL != nil {
		url := strings.TrimSpace(*patch.WebhookURL)
		if url != "" {
			var err error
			url, err = invoice.ValidateWebhookURL(url)
			if err != nil || len(url) > 1024 {
				return InvoiceConfig{}, errInvoiceConfigInvalid
			}
		}
		if url != cfg.WebhookURL {
			cfg.WebhookEnabled = false
		}
		cfg.WebhookURL = url
	}
	if patch.Enabled != nil {
		cfg.Enabled = *patch.Enabled
	}
	cfg.Protocol = invoiceProtocol(cfg.BaseURL)
	if cfg.Protocol == "open_v1" && (cfg.WebhookURL != "" || cfg.WebhookSecret != "") {
		return InvoiceConfig{}, errInvoiceWebhookUnsupported
	}
	if patch.SurchargePercent != nil {
		cfg.SurchargePercent = *patch.SurchargePercent
	}
	if patch.CNYToBalanceRate != nil {
		cfg.CNYToBalanceRate = *patch.CNYToBalanceRate
	}
	if patch.MinAmountCNY != nil {
		cfg.MinAmountCNY = *patch.MinAmountCNY
	}
	if patch.DefaultItem != nil {
		cfg.DefaultItem = strings.TrimSpace(*patch.DefaultItem)
	}
	if !invoiceConfigDecimalInRange(cfg.SurchargePercent, decimal.Zero, decimal.NewFromInt(100), 2) ||
		!invoiceConfigDecimalInRange(cfg.CNYToBalanceRate, decimal.Zero, decimal.New(1, 12).Sub(decimal.New(1, -8)), 8) ||
		!invoiceConfigDecimalInRange(cfg.MinAmountCNY, decimal.New(1, -2), decimal.New(1, 18).Sub(decimal.New(1, -2)), 2) ||
		cfg.DefaultItem == "" || len([]rune(cfg.DefaultItem)) > 255 ||
		strings.ContainsAny(cfg.DefaultItem, "\r\n") || !validInvoiceSecret(cfg.APIKey) || !validInvoiceSecret(cfg.WebhookSecret) {
		return InvoiceConfig{}, errInvoiceConfigInvalid
	}
	if cfg.BaseURL == "" && (cfg.APIKey != "" || cfg.WebhookSecret != "" || cfg.WebhookEnabled) {
		return InvoiceConfig{}, errInvoiceConfigMissing
	}
	if cfg.Enabled && (cfg.BaseURL == "" || cfg.APIKey == "") {
		return InvoiceConfig{}, errInvoiceConfigMissing
	}
	if cfg.BaseURL != "" && cfg.AccountScope == "" {
		cfg.AccountScope = uuid.NewString()
	}
	return cfg, nil
}

func invoiceConfigDecimalInRange(value, min, max decimal.Decimal, scale int32) bool {
	// Bound the exponent before decimal operations to reject unreasonably large inputs.
	return value.Exponent() >= -64 && value.Exponent() <= 24 && value.Equal(value.Round(scale)) &&
		value.GreaterThanOrEqual(min) && value.LessThanOrEqual(max)
}

func validInvoiceSecret(value string) bool {
	return len(value) <= 4096 && strings.IndexFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) < 0
}

const invoiceRotationConstraint = `upstream_account = $1 AND submission_token <> ''
	AND (status IN ('SUBMITTING', 'UNKNOWN', 'QUEUED', 'PENDING')
		OR (status = 'COMPLETED' AND red_flush_status <> 'COMPLETED'))`

func checkInvoiceProviderScope(ctx context.Context, tx *sql.Tx, current InvoiceConfig) error {
	var pendingReview, unsettled, issued int64
	err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FILTER (WHERE status = 'PENDING_REVIEW'),
		       COUNT(*) FILTER (WHERE status IN ('SUBMITTING', 'UNKNOWN', 'QUEUED', 'PENDING')),
		       COUNT(*) FILTER (WHERE status = 'COMPLETED')
		FROM invoice_requests
		WHERE (`+invoiceRotationConstraint+`) OR
		      (upstream_account = $1 AND status = 'PENDING_REVIEW' AND invoice_option_id <> '')
	`, current.AccountScope).Scan(&pendingReview, &unsettled, &issued)
	if err != nil {
		return err
	}
	if pendingReview+unsettled+issued != 0 {
		return errInvoiceScopeLocked.WithMetadata(map[string]string{
			"pending_review": strconv.FormatInt(pendingReview, 10),
			"unsettled":      strconv.FormatInt(unsettled, 10),
			"issued":         strconv.FormatInt(issued, 10),
		})
	}
	return nil
}

type invoiceRotationReference struct{ number, id, status string }

func invoiceRotationReferences(ctx context.Context, db invoiceQuery, current InvoiceConfig) ([]invoiceRotationReference, error) {
	// Check unsettled requests individually and use the latest issued invoice as an account canary.
	// Changing to a key from another account would orphan downloads and red-flush reconciliation.
	rows, err := db.QueryContext(ctx, `
		SELECT invoice_no, upstream_invoice_id, status FROM invoice_requests
			WHERE `+invoiceRotationConstraint+` AND status <> 'COMPLETED'
		UNION ALL
		SELECT invoice_no, upstream_invoice_id, status FROM (
			SELECT invoice_no, upstream_invoice_id, status FROM invoice_requests
			WHERE `+invoiceRotationConstraint+` AND status = 'COMPLETED' ORDER BY id DESC LIMIT 1
		) AS latest_completed
	`, current.AccountScope)
	if err != nil {
		return nil, err
	}
	var references []invoiceRotationReference
	for rows.Next() {
		var ref invoiceRotationReference
		if err := rows.Scan(&ref.number, &ref.id, &ref.status); err != nil {
			_ = rows.Close()
			return nil, err
		}
		references = append(references, ref)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	if len(references) == 0 && current.Protocol == "open_v1" {
		var pendingReview bool
		err := db.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT 1 FROM invoice_requests WHERE upstream_account = $1 AND status = 'PENDING_REVIEW' AND invoice_option_id <> ''
		)`, current.AccountScope).Scan(&pendingReview)
		if err != nil {
			return nil, err
		}
		if pendingReview {
			var ref invoiceRotationReference
			err = db.QueryRowContext(ctx, `
				SELECT invoice_no, upstream_invoice_id, status FROM invoice_requests
				WHERE upstream_account = $1 AND submission_token <> '' AND upstream_invoice_id <> ''
				ORDER BY id DESC LIMIT 1
			`, current.AccountScope).Scan(&ref.number, &ref.id, &ref.status)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, errInvoiceKeyRotation
			}
			if err != nil {
				return nil, err
			}
			references = append(references, ref)
		}
	}
	for _, ref := range references {
		if ref.status == "SUBMITTING" || ref.status == "UNKNOWN" || ref.id == "" {
			return nil, errInvoiceKeyRotation
		}
	}

	return references, nil
}

func (s *InvoiceSettingsService) verifyInvoiceRotation(ctx context.Context, next InvoiceConfig, references []invoiceRotationReference) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	group, requestCtx := errgroup.WithContext(ctx)
	group.SetLimit(3)
	for _, ref := range references {
		if requestCtx.Err() != nil {
			break
		}
		group.Go(func() error {
			snapshot, err := s.upstream.GetInvoice(requestCtx, next.BaseURL, next.APIKey, ref.number)
			if err != nil || snapshot == nil || snapshot.Request.OrderID != ref.number || snapshot.ID != ref.id {
				return errInvoiceKeyRotation
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return err
	}
	return ctx.Err()
}

func (s *InvoiceSettingsService) TestConnection(ctx context.Context) (*InvoiceProviderDiagnostics, error) {
	cfg, err := s.Load(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.BaseURL == "" || cfg.APIKey == "" {
		return nil, errInvoiceConfigMissing
	}
	cfg, err = s.InvalidateProviderOptions(ctx, cfg)
	if err != nil {
		return nil, err
	}
	options, err := s.ProviderOptions(ctx, cfg)
	if err != nil {
		return nil, errInvoiceProvider
	}
	balance, err := s.upstream.GetBalance(ctx, cfg.BaseURL, cfg.APIKey)
	if err != nil {
		return nil, errInvoiceProvider
	}
	result := &InvoiceProviderDiagnostics{Protocol: cfg.Protocol, Options: options, Balance: balance}
	if cfg.Protocol == "open_v2" {
		if webhook, err := s.upstream.GetWebhook(ctx, cfg.BaseURL, cfg.APIKey); err == nil {
			result.WebhookEnabled = &webhook.Enabled
		}
	}
	return result, nil
}

func (s *InvoiceSettingsService) SaveWebhook(ctx context.Context, req invoice.SaveWebhookRequest) (InvoiceConfig, error) {
	url, err := invoice.ValidateWebhookURL(strings.TrimSpace(req.URL))
	if err != nil || len(url) > 1024 {
		return InvoiceConfig{}, errInvoiceConfigInvalid
	}
	req.URL = url
	savedUpstream := false
	cfg, err := s.update(ctx, func(ctx context.Context, _ *sql.Tx, cfg InvoiceConfig) (InvoiceConfig, error) {
		if cfg.Protocol == "open_v1" {
			return InvoiceConfig{}, errInvoiceWebhookUnsupported
		}
		if cfg.BaseURL == "" || cfg.APIKey == "" {
			return InvoiceConfig{}, errInvoiceConfigMissing
		}
		hook, err := s.upstream.SaveWebhook(ctx, cfg.BaseURL, cfg.APIKey, req)
		if err != nil {
			return InvoiceConfig{}, errInvoiceProvider
		}
		savedUpstream = true
		if hook.URL != req.URL || hook.Enabled != req.Enabled || !validInvoiceSecret(hook.Secret) || (req.Enabled && hook.Secret == "" && cfg.WebhookSecret == "") {
			return InvoiceConfig{}, errInvoiceWebhookPersist
		}
		if hook.Secret != "" {
			cfg.WebhookSecret = hook.Secret
		}
		cfg.WebhookURL, cfg.WebhookEnabled = hook.URL, hook.Enabled
		return cfg, nil
	})
	if err != nil && savedUpstream {
		return InvoiceConfig{}, errInvoiceWebhookPersist
	}
	return cfg, err
}

func (s *InvoiceSettingsService) TestWebhook(ctx context.Context) (*invoice.WebhookTestResponse, error) {
	cfg, err := s.Load(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.Protocol == "open_v1" {
		return nil, errInvoiceWebhookUnsupported
	}
	if cfg.BaseURL == "" || cfg.APIKey == "" {
		return nil, errInvoiceConfigMissing
	}
	if cfg.WebhookSecret == "" {
		return nil, errInvoiceWebhookSecret
	}
	result, err := s.upstream.TestWebhook(ctx, cfg.BaseURL, cfg.APIKey)
	if err != nil {
		return nil, errInvoiceProvider
	}
	return result, nil
}
