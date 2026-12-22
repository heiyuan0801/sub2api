package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type ticketTransport func(req *http.Request) (*http.Response, error)

func (f ticketTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// Test-only hook for exercising the real queue with the repository package.
func (s *SupportTicketAI) ProcessTestJob(ctx context.Context, transport func(*http.Request) (*http.Response, error)) (bool, error) {
	s.client.Transport = ticketTransport(transport)
	return s.processNext(ctx)
}

type ticketTestCipher struct{}

func (ticketTestCipher) Encrypt(key string) (string, error) {
	return base64.StdEncoding.EncodeToString([]byte(key)), nil
}
func (ticketTestCipher) Decrypt(raw string) (string, error) {
	b, e := base64.StdEncoding.DecodeString(raw)
	return string(b), e
}

func TestSupportTicketAISettingsAndProvider(t *testing.T) {
	ctx := context.Background()
	repo := &panelRateLimitSettingRepo{}
	ai := NewSupportTicketAI(nil, repo, ticketTestCipher{}, nil)
	require.False(t, ai.Available(ctx))
	key := "test-example-credential"
	input := TicketAISettingsInput{Enabled: true, BaseURL: "https://chat.example.test/v1/chat/completions/", Model: "example-model", APIKey: &key}
	cfg, err := ai.Save(ctx, input)
	require.NoError(t, err)
	require.True(t, cfg.HasAPIKey)
	require.True(t, ai.Available(ctx))
	require.Equal(t, "https://chat.example.test/v1", cfg.BaseURL)
	require.NotContains(t, repo.values[ticketAISetting], key)
	public, err := json.Marshal(cfg)
	require.NoError(t, err)
	require.NotContains(t, string(public), key)
	require.NotContains(t, string(public), "ciphertext")
	input.APIKey = nil
	input.Model = "other-model"
	status := 200
	output := `{"choices":[{"finish_reason":"stop","message":{"content":"{\"reply\":\"Wait and retry.\",\"handoff\":false}"}}]}`
	ai.client.Transport = ticketTransport(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "POST", req.Method)
		require.Equal(t, cfg.BaseURL+"/chat/completions", req.URL.String())
		require.Equal(t, "Bearer "+key, req.Header.Get("Authorization"))
		require.Equal(t, "application/json", req.Header.Get("Content-Type"))
		var data struct {
			Messages []map[string]string `json:"messages"`
			Model    string              `json:"model"`
		}
		require.NoError(t, json.NewDecoder(req.Body).Decode(&data))
		require.Equal(t, "other-model", data.Model)
		require.Len(t, data.Messages, 2)
		require.Equal(t, "system", data.Messages[0]["role"])
		require.Equal(t, "user", data.Messages[1]["role"])
		require.Contains(t, data.Messages[1]["content"], "429")
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(output))}, nil
	})
	require.NoError(t, ai.Test(ctx, input))
	saved, err := ai.Settings(ctx)
	require.NoError(t, err)
	require.Equal(t, cfg, saved, "test must not save settings")
	status = 401
	output = key
	require.ErrorIs(t, ai.Test(ctx, input), errTicketAIProvider)
	status = 200
	for _, bad := range []string{`{}`, `{"choices":[{"message":{"content":"<think>secret"}}]}`, `{"choices":[{"finish_reason":"length","message":{"content":"cut off"}}]}`, strings.Repeat("x", 257<<10)} {
		output = bad
		require.ErrorIs(t, ai.Test(ctx, input), errTicketAIProvider)
	}
	for _, base := range []string{"https://other.example.test/v1", "http://chat.example.test", "https://127.0.0.1/v1", "https://[::1]", "https://user@chat.example.test/v1", "https://chat.example.test/v1?key=foo", "https://chat.example.test/v1#token"} {
		in := input
		in.BaseURL = base
		_, err = ai.Save(ctx, in)
		require.ErrorIs(t, err, errTicketAIConfig)
	}
	cfg, err = ai.Save(ctx, input)
	require.NoError(t, err)
	require.True(t, cfg.HasAPIKey)
	empty := ""
	input.Enabled = false
	input.APIKey = &empty
	cfg, err = ai.Save(ctx, input)
	require.NoError(t, err)
	require.False(t, cfg.HasAPIKey)
	require.False(t, ai.Available(ctx))
}

func TestSupportTicketAITextAndAnswers(t *testing.T) {
	clean := ticketAIText("429\nAuthorization: Bearer secretValue\nsk-secretxy\nuser@test.invalid\nhttps://test.invalid/path?a=1\n10.0.0.22\n{\"api_key\":\"notSafe\"}", 500)
	for _, secret := range []string{"secretValue", "sk-secretxy", "test.invalid", "10.0.0.22", "notSafe"} {
		require.NotContains(t, clean, secret)
	}
	require.Contains(t, clean, "429")
	require.Equal(t, "地址[redacted]，错误 429", ticketAIText("地址HTTPS://internal.example/tenant/42?ref=private，错误 429", 500))
	for _, bad := range []string{"", "model error", `{"reply":""}`, `{"reply":"open https://bad.test"}`, `{"reply":"sk-verysecretkey"}`, `{"reply":"a\u0000b"}`} {
		_, err := parseTicketAIAnswer(bad)
		require.ErrorIs(t, err, errTicketAIProvider)
	}
	answer, err := parseTicketAIAnswer("```json\n{\"reply\":\"需要人工核对。\",\"handoff\":true}\n```")
	require.NoError(t, err)
	require.True(t, answer.Handoff)
	require.Equal(t, "需要人工核对。", answer.Reply)
	require.Equal(t, "context_too_long", ticketErrorHint("maximum context length exceeded"))
	require.Empty(t, ticketErrorHint("internal provider id = sensitive"))
	subject, body := supportTicketEmailContent(supportTicketEmailJob{ticketID: 123, event: SupportTicketEmailAIReply}, notificationEmailLocaleChinese, "https://test.invalid")
	require.Contains(t, subject, "AI")
	require.Contains(t, body, "https://test.invalid/tickets")
	require.NotContains(t, body, "admin")
}
