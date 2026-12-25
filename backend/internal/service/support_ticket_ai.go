package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
)

const ticketAISetting = "support_ticket_ai"

var (
	errTicketAIConfig   = infraerrors.BadRequest("TICKET_AI_CONFIG", "Check the model, public HTTPS base URL and API key. Changing providers requires a new key.")
	errTicketAIProvider = infraerrors.New(http.StatusBadGateway, "TICKET_AI_PROVIDER", "The AI provider did not return a usable reply. Check the URL, model and key.")
)

type SupportTicketAI struct {
	db        *sql.DB
	settings  SettingRepository
	encryptor SecretEncryptor
	cfg       *config.Config
	client    *http.Client
	cancel    context.CancelFunc
	done      chan struct{}
}

func NewSupportTicketAI(db *sql.DB, settings SettingRepository, encryptor SecretEncryptor, cfg *config.Config) *SupportTicketAI {
	return &SupportTicketAI{db: db, settings: settings, encryptor: encryptor, cfg: cfg, client: newPublicChatHTTPClient()}
}

type TicketAISettings struct {
	Enabled   bool   `json:"enabled"`
	BaseURL   string `json:"base_url"`
	Model     string `json:"model"`
	HasAPIKey bool   `json:"has_api_key"`
}

type TicketAISettingsInput struct {
	Enabled bool    `json:"enabled"`
	BaseURL string  `json:"base_url"`
	Model   string  `json:"model"`
	APIKey  *string `json:"api_key"`
}

// Store the endpoint and encrypted key atomically. Neither key material nor
// provider errors are returned to the browser or written to ticket history.
type ticketAIConfig struct {
	Enabled    bool   `json:"enabled"`
	BaseURL    string `json:"base_url"`
	Model      string `json:"model"`
	Ciphertext string `json:"ciphertext"`
}

func (c ticketAIConfig) public() TicketAISettings {
	return TicketAISettings{Enabled: c.Enabled, BaseURL: c.BaseURL, Model: c.Model, HasAPIKey: c.Ciphertext != ""}
}

func (s *SupportTicketAI) config(ctx context.Context) (ticketAIConfig, error) {
	return s.readConfig(ctx, ticketAISetting, ticketAIConfig{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini"})
}

func (s *SupportTicketAI) readConfig(ctx context.Context, setting string, defaults ticketAIConfig) (ticketAIConfig, error) {
	raw, err := s.settings.GetValue(ctx, setting)
	if errors.Is(err, ErrSettingNotFound) || (err == nil && raw == "") {
		return defaults, nil
	}
	if err != nil {
		return ticketAIConfig{}, err
	}
	var c ticketAIConfig
	if json.Unmarshal([]byte(raw), &c) != nil {
		return ticketAIConfig{}, errTicketAIConfig
	}
	return c, nil
}

func (s *SupportTicketAI) Settings(ctx context.Context) (TicketAISettings, error) {
	c, err := s.config(ctx)
	return c.public(), err
}

func (s *SupportTicketAI) Available(ctx context.Context) bool {
	if s == nil {
		return false
	}
	c, err := s.config(ctx)
	return err == nil && c.Enabled && c.Ciphertext != ""
}

func (s *SupportTicketAI) baseURL(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	raw = strings.TrimSuffix(raw, "/chat/completions")
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.User != nil || strings.ContainsAny(raw, "?#") || isBlockedHostname(u.Hostname()) {
		return "", errTicketAIConfig
	}
	opts := urlvalidator.ValidationOptions{}
	if s.cfg != nil && s.cfg.Security.URLAllowlist.Enabled {
		opts.RequireAllowlist = true
		opts.AllowedHosts = s.cfg.Security.URLAllowlist.UpstreamHosts
	}
	base, err := urlvalidator.ValidateHTTPSURL(raw, opts)
	if err != nil {
		return "", errTicketAIConfig
	}
	if u.Path == "" {
		base += "/v1"
	}
	return base, nil
}

func (s *SupportTicketAI) prepare(ctx context.Context, in TicketAISettingsInput) (ticketAIConfig, error) {
	prev, err := s.config(ctx)
	if err != nil {
		return ticketAIConfig{}, err
	}
	return s.prepareConfig(in, prev)
}

func (s *SupportTicketAI) prepareConfig(in TicketAISettingsInput, prev ticketAIConfig) (ticketAIConfig, error) {
	var err error
	c := ticketAIConfig{Enabled: in.Enabled, Model: strings.TrimSpace(in.Model)}
	c.BaseURL, err = s.baseURL(in.BaseURL)
	if err != nil || c.Model == "" || len(c.Model) > 150 || strings.IndexFunc(c.Model, unicode.IsControl) >= 0 {
		return c, errTicketAIConfig
	}
	if in.APIKey == nil {
		if prev.BaseURL == c.BaseURL {
			c.Ciphertext = prev.Ciphertext
		}
	} else if key := strings.TrimSpace(*in.APIKey); key != "" {
		if len(key) > 2048 || strings.IndexFunc(key, unicode.IsSpace) >= 0 || strings.IndexFunc(key, unicode.IsControl) >= 0 {
			return c, errTicketAIConfig
		}
		c.Ciphertext, err = s.encryptor.Encrypt(key)
		if err != nil {
			return c, errTicketAIConfig
		}
	}
	if c.Enabled && c.Ciphertext == "" {
		return c, errTicketAIConfig
	}
	return c, nil
}

func (s *SupportTicketAI) Save(ctx context.Context, in TicketAISettingsInput) (TicketAISettings, error) {
	c, err := s.prepare(ctx, in)
	if err != nil {
		return TicketAISettings{}, err
	}
	return s.saveConfig(ctx, ticketAISetting, c)
}

func (s *SupportTicketAI) saveConfig(ctx context.Context, setting string, c ticketAIConfig) (TicketAISettings, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return TicketAISettings{}, err
	}
	if err = s.settings.Set(ctx, setting, string(raw)); err != nil {
		return TicketAISettings{}, err
	}
	return c.public(), nil
}

// Test accepts unsaved settings but never loads customer data or changes configuration.
func (s *SupportTicketAI) Test(ctx context.Context, in TicketAISettingsInput) error {
	in.Enabled = true
	c, err := s.prepare(ctx, in)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	reply, err := s.complete(ctx, c, ticketAIInstructions, `{"subject":"Test","conversation":[{"role":"user","text":"What should I do about HTTP 429?"}],"scope":"exact_id","usage":[],"errors":[{"http_status":429,"category":"rate_limit"}]}`)
	if err == nil {
		_, err = parseTicketAIAnswer(reply)
	}
	return err
}

func (s *SupportTicketAI) complete(ctx context.Context, c ticketAIConfig, system, question string) (string, error) {
	body, err := json.Marshal(map[string]any{
		"model": c.Model, "stream": false, "max_completion_tokens": 1400,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": question},
		},
	})
	if err != nil {
		return "", errTicketAIProvider
	}
	raw, key, err := s.post(ctx, c, "/chat/completions", body)
	if err != nil {
		return "", err
	}
	var response struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &response) != nil || len(response.Choices) == 0 {
		return "", errTicketAIProvider
	}
	choice := response.Choices[0]
	answer := strings.TrimSpace(thinkBlockPattern.ReplaceAllString(choice.Message.Content, ""))
	if (choice.Finish != "" && choice.Finish != "stop") || answer == "" || !utf8.ValidString(answer) ||
		utf8.RuneCountInString(answer) > 6000 || strings.ContainsRune(answer, 0) || strings.Contains(answer, key) ||
		strings.Contains(strings.ToLower(answer), "<think") || strings.Contains(strings.ToLower(answer), "</think") {
		return "", errTicketAIProvider
	}
	return answer, nil
}

func (s *SupportTicketAI) post(ctx context.Context, c ticketAIConfig, path string, body []byte) ([]byte, string, error) {
	base, err := s.baseURL(c.BaseURL)
	if err != nil || base != c.BaseURL || !c.Enabled || c.Ciphertext == "" {
		return nil, "", errTicketAIConfig
	}
	key, err := s.encryptor.Decrypt(c.Ciphertext)
	if err != nil || key == "" {
		return nil, "", errTicketAIConfig
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return nil, "", errTicketAIProvider
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return nil, "", errTicketAIProvider
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, "", errTicketAIProvider
	}
	const maxResponse = 256 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(raw) > maxResponse {
		return nil, "", errTicketAIProvider
	}
	return raw, key, nil
}
