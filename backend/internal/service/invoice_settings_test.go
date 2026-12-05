package service

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestInvoiceConfigPatchCanonicalizesEndpointAndIsolatesCredentials(t *testing.T) {
	origin := "https://billing.example.com"
	key := "test-invoice-key"
	secret := "test-webhook-secret"
	webhook := "https://gateway.example.com/api/v1/payment/webhook/invoice"
	enabled := true
	initial, err := applyInvoiceConfigPatch(defaultInvoiceConfig(), InvoiceConfigPatch{
		Enabled: &enabled, BaseURL: &origin, APIKey: &key, WebhookSecret: &secret, WebhookURL: &webhook,
	})
	require.NoError(t, err)
	require.NotEmpty(t, initial.AccountScope)

	equivalent := "https://BILLING.example.com:443/api/v1/"
	unchanged, err := applyInvoiceConfigPatch(initial, InvoiceConfigPatch{BaseURL: &equivalent})
	require.NoError(t, err)
	require.Equal(t, initial, unchanged)

	other := "https://other.example.com"
	_, err = applyInvoiceConfigPatch(initial, InvoiceConfigPatch{BaseURL: &other})
	require.ErrorIs(t, err, errInvoiceConfigMissing)

	rotatedKey := "another-test-invoice-key"
	changed, err := applyInvoiceConfigPatch(initial, InvoiceConfigPatch{BaseURL: &other, APIKey: &rotatedKey})
	require.NoError(t, err)
	require.NotEqual(t, initial.AccountScope, changed.AccountScope)
	require.Equal(t, rotatedKey, changed.APIKey)
	require.Empty(t, changed.WebhookSecret)
	require.Empty(t, changed.WebhookURL)

	cfgJSON, err := json.Marshal(changed)
	require.NoError(t, err)
	require.NotContains(t, string(cfgJSON), changed.APIKey)
	require.NotContains(t, string(cfgJSON), changed.AccountScope)
	require.NotContains(t, string(cfgJSON), secret)
}

func TestInvoiceConfigV1UsesSeparateCredentialsAndDisablesWebhook(t *testing.T) {
	key, secret, url := "fixture-legacy-key", "fixture-legacy-secret", "https://callback.example.com/invoice"
	legacyURL := "https://bill.aitokengw.com/api/v1"
	legacy, err := applyInvoiceConfigPatch(defaultInvoiceConfig(), InvoiceConfigPatch{
		BaseURL: &legacyURL, APIKey: &key, WebhookSecret: &secret, WebhookURL: &url,
	})
	require.NoError(t, err)
	require.Equal(t, "open_v2", legacy.Protocol)
	v1URL := "https://BILL.aitokengw.com:443/api/v1/open/v1/"
	migrated, err := applyInvoiceConfigPatch(legacy, InvoiceConfigPatch{BaseURL: &v1URL})
	require.NoError(t, err)
	require.Equal(t, defaultInvoiceBaseURL, migrated.BaseURL)
	require.Equal(t, "open_v1", migrated.Protocol)
	require.Empty(t, migrated.APIKey)
	require.Empty(t, migrated.WebhookSecret)
	require.Empty(t, migrated.WebhookURL)
	require.NotEqual(t, legacy.AccountScope, migrated.AccountScope)
	_, err = applyInvoiceConfigPatch(migrated, InvoiceConfigPatch{WebhookSecret: &secret})
	require.ErrorIs(t, err, errInvoiceWebhookUnsupported)
}

func TestInvoiceConfigRejectsUnsupportedEndpointAndInvalidFee(t *testing.T) {
	for _, invalid := range []string{
		"http://billing.example.com",
		"https://billing.example.com/api/v1/open/v0",
		"https://user:pass@billing.example.com",
		"https://billing.example.com?token=invalid",
		"https://127.0.0.1/api/v1",
	} {
		_, err := applyInvoiceConfigPatch(defaultInvoiceConfig(), InvoiceConfigPatch{BaseURL: &invalid})
		require.ErrorIs(t, err, errInvoiceConfigInvalid, invalid)
	}
	for _, invalid := range []string{"101", "-0.1", "1.012", "1e1000000"} {
		rate := decimal.RequireFromString(invalid)
		_, err := applyInvoiceConfigPatch(defaultInvoiceConfig(), InvoiceConfigPatch{SurchargePercent: &rate})
		require.ErrorIs(t, err, errInvoiceConfigInvalid, invalid)
	}
}
