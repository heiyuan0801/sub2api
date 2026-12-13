//go:build unit

package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestHeyKefuIdentityUsesSessionOnly(t *testing.T) {
	const secret = "wsec_test-only-do-not-use"
	cfg := &config.Config{Totp: config.TotpConfig{EncryptionKeyConfigured: true, EncryptionKey: strings.Repeat("ab", 32)}}
	enc, err := repository.NewAESEncryptor(cfg)
	require.NoError(t, err)
	ciphertext, err := enc.Encrypt(secret)
	require.NoError(t, err)
	values := map[string]string{
		service.SettingKeyHeyKefuEnabled:         "true",
		service.SettingKeyHeyKefuWidgetKey:       "wk_test12345",
		service.SettingKeyHeyKefuIdentifyEnabled: "true",
		service.SettingKeyHeyKefuSecret:          ciphertext,
	}
	svc := service.NewSettingService(&settingHandlerPublicRepoStub{values: values}, cfg)
	svc.SetSecretEncryptor(enc)
	user := &service.User{ID: 42, Email: "ada@example.invalid", Username: "Ada", Status: service.StatusActive}
	h := &AuthHandler{settingSvc: svc, userService: service.NewUserService(&userHandlerRepoStub{user: user}, nil, nil, nil)}
	get := func(subject int64, status int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/user/heykefu/identity?user_id=123&email=other@example.invalid", nil)
		if subject != 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: subject})
		}
		h.GetHeyKefuIdentity(c)
		require.Equal(t, status, rec.Code)
		require.Contains(t, rec.Header().Get("Cache-Control"), "no-store")
		require.NotContains(t, rec.Body.String(), secret)
		require.NotContains(t, rec.Body.String(), ciphertext)
		require.NotContains(t, rec.Body.String(), "other@example.invalid")
		if status != http.StatusOK {
			require.NotContains(t, rec.Body.String(), "user_hash")
		}
		return rec.Body.String()
	}
	get(0, http.StatusUnauthorized)
	body := get(42, http.StatusOK)
	// Known HMAC-SHA256 vector for the decimal string "42", including the wsec_ prefix.
	require.Contains(t, body, `"user_hash":"da91e2cf7a108b4cd7f129ec9d001364265dfd31fbef67c9834db44fb487b0e3"`)
	require.Contains(t, body, `"user_id":"42"`)
	require.Contains(t, body, `"widget_key":"wk_test12345"`)
	require.Contains(t, body, `"email":"ada@example.invalid"`)
	require.Contains(t, body, `"name":"Ada"`)
	user.Email = "123" + service.LinuxDoConnectSyntheticEmailDomain
	require.NotContains(t, get(42, http.StatusOK), `"email"`)
	user.Status = "disabled"
	get(42, http.StatusForbidden)
	user.Status = service.StatusActive
	values[service.SettingKeyHeyKefuEnabled] = "false"
	get(42, http.StatusNotFound)
	values[service.SettingKeyHeyKefuEnabled] = "true"
	values[service.SettingKeyHeyKefuIdentifyEnabled] = "false"
	get(42, http.StatusNotFound)
	values[service.SettingKeyHeyKefuIdentifyEnabled] = "true"
	values[service.SettingKeyHeyKefuSecret] = "invalid"
	get(42, http.StatusServiceUnavailable)
}
