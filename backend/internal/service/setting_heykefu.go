package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	SettingKeyHeyKefuEnabled         = "heykefu_enabled"
	SettingKeyHeyKefuWidgetKey       = "heykefu_widget_key"
	SettingKeyHeyKefuIdentifyEnabled = "heykefu_identify_enabled"
	SettingKeyHeyKefuSecret          = "heykefu_secret_encrypted"
)

var heyKefuWidgetKey = regexp.MustCompile("^wk_[a-zA-Z0-9_-]{8,96}$")

// The public widget ID and signing credential must always change together.
// The credential remains encrypted even in the admin settings snapshot.
type HeyKefuSettings struct {
	Enabled         bool
	WidgetKey       string
	IdentifyEnabled bool
	ciphertext      string
	modified        bool
}

func (h HeyKefuSettings) SecretConfigured() bool { return h.ciphertext != "" }

func parseHeyKefuSettings(values map[string]string) HeyKefuSettings {
	return HeyKefuSettings{
		Enabled:         values[SettingKeyHeyKefuEnabled] == "true",
		WidgetKey:       values[SettingKeyHeyKefuWidgetKey],
		IdentifyEnabled: values[SettingKeyHeyKefuIdentifyEnabled] == "true",
		ciphertext:      values[SettingKeyHeyKefuSecret],
	}
}

func (h HeyKefuSettings) writeTo(updates map[string]string) {
	if !h.modified {
		return
	}
	updates[SettingKeyHeyKefuEnabled] = strconv.FormatBool(h.Enabled)
	updates[SettingKeyHeyKefuWidgetKey] = h.WidgetKey
	updates[SettingKeyHeyKefuIdentifyEnabled] = strconv.FormatBool(h.IdentifyEnabled)
	updates[SettingKeyHeyKefuSecret] = h.ciphertext
}

type HeyKefuUpdate struct {
	Enabled         *bool
	WidgetKey       *string
	IdentifyEnabled *bool
	Secret          string
	ClearSecret     bool
}

func (s *SettingService) PrepareHeyKefu(previous HeyKefuSettings, patch HeyKefuUpdate) (HeyKefuSettings, error) {
	next := previous
	if patch.Enabled != nil {
		next.Enabled = *patch.Enabled
	}
	if patch.WidgetKey != nil {
		next.WidgetKey = strings.TrimSpace(*patch.WidgetKey)
	}
	if patch.IdentifyEnabled != nil {
		next.IdentifyEnabled = *patch.IdentifyEnabled
	}
	secret := strings.TrimSpace(patch.Secret)
	if secret == "" && !patch.ClearSecret && next == previous {
		return previous, nil
	}
	if (next.Enabled || next.WidgetKey != "" || next.IdentifyEnabled || secret != "") && !heyKefuWidgetKey.MatchString(next.WidgetKey) {
		return previous, infraerrors.BadRequest("HEYKEFU_INVALID_WIDGET_KEY", "Enter a valid HeyKefu widget key (wk_...).")
	}
	switch {
	case secret != "":
		if patch.ClearSecret || len(secret) < 8 || len(secret) > 512 || strings.HasPrefix(secret, "wk_") || strings.ContainsAny(secret, " \t\r\n<>") {
			return previous, infraerrors.BadRequest("HEYKEFU_INVALID_SECRET", "Enter the private HeyKefu signing secret separately from the public widget key.")
		}
		if s.secretEncryptor == nil || s.cfg == nil || !s.IsTotpEncryptionKeyConfigured() {
			return previous, infraerrors.BadRequest("HEYKEFU_ENCRYPTION_KEY_REQUIRED", "Configure a persistent TOTP encryption key before saving the HeyKefu signing secret.")
		}
		encrypted, err := s.secretEncryptor.Encrypt(secret)
		if err != nil || encrypted == "" {
			return previous, errHeyKefuSecret
		}
		next.ciphertext = encrypted
	case patch.ClearSecret:
		next.ciphertext = ""
	case previous.SecretConfigured() && next.WidgetKey != previous.WidgetKey:
		return previous, infraerrors.BadRequest("HEYKEFU_KEY_CHANGED", "Replace or explicitly clear the signing secret when changing the widget key.")
	}
	if next.IdentifyEnabled && !next.SecretConfigured() {
		return previous, infraerrors.BadRequest("HEYKEFU_SECRET_REQUIRED", "HeyKefu user identification requires a signing secret.")
	}
	next.modified = next != previous
	return next, nil
}

var errHeyKefuSecret = infraerrors.ServiceUnavailable("HEYKEFU_IDENTITY_UNAVAILABLE", "Chat identity verification is unavailable.")

type HeyKefuIdentity struct {
	WidgetKey string `json:"widget_key"`
	UserID    string `json:"user_id"`
	UserHash  string `json:"user_hash"`
	Email     string `json:"email,omitempty"`
	Name      string `json:"name,omitempty"`
}

// HeyKefuIdentity signs only the authenticated account. Never accept profile
// attributes or an external ID from a caller, nor reuse an HTML cache for this.
func (s *SettingService) HeyKefuIdentity(ctx context.Context, user *User) (*HeyKefuIdentity, error) {
	if user == nil || user.ID <= 0 || !user.IsActive() {
		return nil, infraerrors.Forbidden("HEYKEFU_ACCOUNT_INACTIVE", "An active account is required.")
	}
	values, err := s.settingRepo.GetMultiple(ctx, []string{
		SettingKeyHeyKefuEnabled, SettingKeyHeyKefuWidgetKey, SettingKeyHeyKefuIdentifyEnabled, SettingKeyHeyKefuSecret,
	})
	if err != nil {
		return nil, errHeyKefuSecret
	}
	cfg := parseHeyKefuSettings(values)
	if !cfg.Enabled || !cfg.IdentifyEnabled || !heyKefuWidgetKey.MatchString(cfg.WidgetKey) {
		return nil, infraerrors.NotFound("HEYKEFU_IDENTIFICATION_DISABLED", "Chat identity verification is disabled.")
	}
	if !cfg.SecretConfigured() || s.secretEncryptor == nil {
		return nil, errHeyKefuSecret
	}
	secret, err := s.secretEncryptor.Decrypt(cfg.ciphertext)
	if err != nil || secret == "" {
		return nil, errHeyKefuSecret
	}
	id := strconv.FormatInt(user.ID, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(id))
	out := &HeyKefuIdentity{
		WidgetKey: cfg.WidgetKey, UserID: id, UserHash: hex.EncodeToString(mac.Sum(nil)),
		Name: strings.TrimSpace(user.Username),
	}
	if !isReservedEmail(user.Email) {
		out.Email = strings.TrimSpace(user.Email)
	}
	return out, nil
}

// SetSecretEncryptor supplies the same persistent encryption as the other credentials.
func (s *SettingService) SetSecretEncryptor(encryptor SecretEncryptor) {
	s.secretEncryptor = encryptor
}
