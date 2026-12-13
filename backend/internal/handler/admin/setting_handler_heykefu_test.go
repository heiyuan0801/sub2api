//go:build unit

package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestHeyKefuSettingsPreserveAndRotateSecret(t *testing.T) {
	const secret = "wsec_test-only-do-not-use"
	cfg := &config.Config{Default: config.DefaultConfig{UserConcurrency: 5}, Totp: config.TotpConfig{
		EncryptionKeyConfigured: true, EncryptionKey: strings.Repeat("41", 32),
	}}
	repo := &settingHandlerRepoStub{values: map[string]string{}}
	svc := service.NewSettingService(repo, cfg)
	enc, err := repository.NewAESEncryptor(cfg)
	require.NoError(t, err)
	svc.SetSecretEncryptor(enc)
	h := NewSettingHandler(svc, service.NewEmailService(repo, nil), nil, nil, nil, nil, nil)
	update := func(body map[string]any, expected int) string {
		t.Helper()
		rec := doUpdateSettings(t, h, body, nil)
		require.NotContains(t, rec.Body.String(), secret)
		require.Equal(t, expected, rec.Code, rec.Body.String())
		return rec.Body.String()
	}

	update(map[string]any{"heykefu_enabled": true, "heykefu_widget_key": "<script>danger()</script>"}, http.StatusBadRequest)
	require.Empty(t, repo.values)
	update(map[string]any{"heykefu_enabled": true, "heykefu_widget_key": "wk_test12345"}, http.StatusOK)
	require.Empty(t, repo.values[service.SettingKeyHeyKefuSecret])
	update(map[string]any{"heykefu_identify_enabled": true}, http.StatusBadRequest)
	update(map[string]any{"heykefu_secret": "wk_test12345"}, http.StatusBadRequest)
	cfg.Totp.EncryptionKeyConfigured = false
	update(map[string]any{"heykefu_secret": secret}, http.StatusBadRequest)
	cfg.Totp.EncryptionKeyConfigured = true
	body := update(map[string]any{"heykefu_identify_enabled": true, "heykefu_secret": secret}, http.StatusOK)
	encrypted := repo.values[service.SettingKeyHeyKefuSecret]
	require.NotEmpty(t, encrypted)
	require.NotContains(t, encrypted, secret)
	plain, err := enc.Decrypt(encrypted)
	require.NoError(t, err)
	require.Equal(t, secret, plain)
	get := doAdminJSONRequest(t, http.MethodGet, "/api/v1/admin/settings", nil, h.GetSettings)
	require.Equal(t, http.StatusOK, get.Code)
	for _, raw := range []string{body, get.Body.String()} {
		require.NotContains(t, raw, secret)
		require.NotContains(t, raw, encrypted)
		require.NotContains(t, raw, `"heykefu_secret":`)
		require.Contains(t, raw, `"heykefu_secret_configured":true`)
	}
	injected, err := svc.GetPublicSettingsForInjection(t.Context())
	require.NoError(t, err)
	raw, err := json.Marshal(injected)
	require.NoError(t, err)
	require.NotContains(t, string(raw), secret)
	require.NotContains(t, string(raw), encrypted)
	require.NotContains(t, string(raw), "heykefu_secret")
	require.Contains(t, string(raw), `"heykefu_widget_key":"wk_test12345"`)

	update(map[string]any{"site_name": "custom"}, http.StatusOK)
	require.NotContains(t, repo.lastUpdates, service.SettingKeyHeyKefuSecret)
	update(map[string]any{"heykefu_enabled": false, "heykefu_secret": ""}, http.StatusOK)
	require.Equal(t, encrypted, repo.values[service.SettingKeyHeyKefuSecret])
	public, err := svc.GetPublicSettings(t.Context())
	require.NoError(t, err)
	require.Empty(t, public.HeyKefuWidgetKey)
	require.False(t, public.HeyKefuIdentifyEnabled)
	update(map[string]any{"heykefu_widget_key": "wk_changed123"}, http.StatusBadRequest)
	update(map[string]any{"heykefu_clear_secret": true}, http.StatusBadRequest)
	update(map[string]any{"heykefu_widget_key": "wk_changed123", "heykefu_secret": "wsec_rotated_test"}, http.StatusOK)
	require.NotEqual(t, encrypted, repo.values[service.SettingKeyHeyKefuSecret])
	update(map[string]any{"heykefu_identify_enabled": false, "heykefu_clear_secret": true}, http.StatusOK)
	require.Empty(t, repo.values[service.SettingKeyHeyKefuSecret])
}
