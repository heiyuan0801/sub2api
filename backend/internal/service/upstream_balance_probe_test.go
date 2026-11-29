package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/stretchr/testify/require"
)

func TestParseUpstreamBalance(t *testing.T) {
	for _, tt := range []struct {
		body, kind string
		amount     float64
	}{
		{`{"mode":"unrestricted","isValid":true,"unit":"USD","balance":123.95}`, "wallet", 123.95},
		{`{"mode":"unrestricted","isValid":true,"unit":"USD","balance":0}`, "wallet", 0},
		{`{"mode":"unrestricted","isValid":true,"unit":"USD","balance":-1}`, "wallet", -1},
		{`{"mode":"quota_limited","isValid":true,"quota":{"remaining":9.95,"unit":"USD"}}`, "quota", 9.95},
		{`{"mode":"unrestricted","isValid":true,"unit":"USD","remaining":20,"subscription":{}}`, "subscription", 20},
	} {
		got, err := parseUpstreamBalance([]byte(tt.body))
		require.NoError(t, err)
		require.Equal(t, tt.kind, got.Kind)
		require.Equal(t, tt.amount, *got.Amount)
	}
	for _, body := range []string{`{}`, `{"balance":12}`, `{"mode":"unrestricted","isValid":false,"unit":"USD","balance":0}`, `{"mode":"unrestricted","isValid":true,"unit":"CNY","balance":12}`, `{"mode":"quota_limited","isValid":true,"rate_limits":[]}`, `{"mode":"unrestricted","isValid":true,"unit":"USD","remaining":50}`, `{"mode":"unrestricted","isValid":true,"unit":"USD","balance":"12"}`} {
		_, err := parseUpstreamBalance([]byte(body))
		require.Error(t, err, body)
	}
}

func TestProbeAccountBalancePersistsSanitizedSnapshot(t *testing.T) {
	account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://upstream.example/v1", "api_key": "test-key"}}
	repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{1: account}}
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"mode":"unrestricted","isValid":true,"unit":"USD","balance":123.95,"secret":"not-persisted"}`))}}
	svc := newUpstreamBillingProbeTestService(repo, upstream, &upstreamBillingProbeSettingRepo{})
	snapshot, err := svc.ProbeAccountBalance(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, "https://upstream.example/v1/usage?days=1", upstream.lastReq.URL.String())
	require.Equal(t, "Bearer test-key", upstream.lastReq.Header.Get("Authorization"))
	require.True(t, HTTPUpstreamRedirectsDisabled(upstream.lastReq.Context()))
	require.Equal(t, "ok", snapshot.Balance.Status)
	require.Equal(t, 123.95, *snapshot.Balance.Amount)
	require.NotNil(t, decodeUpstreamBillingProbeSnapshot(account.Extra))
	require.Nil(t, account.RateMultiplier)
	// A failed query must not claim zero funds or retain an apparently fresh balance.
	upstream.resp = &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader(`{"error":"secret"}`))}
	snapshot, err = svc.ProbeAccountBalance(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, "failed", snapshot.Balance.Status)
	require.Nil(t, snapshot.Balance.Amount)
}

func TestProbeAccountBalanceSkipsOfficialAndPreservesRate(t *testing.T) {
	account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://api.openai.com", "api_key": "test-key"}, Extra: map[string]any{UpstreamBillingProbeExtraKey: map[string]any{"status": "unsupported"}}}
	repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{1: account}}
	upstream := &httpUpstreamRecorder{}
	svc := newUpstreamBillingProbeTestService(repo, upstream, &upstreamBillingProbeSettingRepo{})
	snapshot, err := svc.ProbeAccountBalance(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, "unsupported", snapshot.Balance.Status)
	require.Nil(t, upstream.lastReq)
	// Later rate refreshes keep the separately queried balance.
	freshAccount, err := repo.GetByID(context.Background(), 1)
	require.NoError(t, err)
	rateSnapshot := &UpstreamBillingProbeSnapshot{Status: UpstreamBillingProbeStatusFailed}
	require.NoError(t, svc.updateSnapshot(context.Background(), freshAccount, rateSnapshot, nil, BillingGroupInfo{}))
	require.NotNil(t, rateSnapshot.Balance)
}

func TestWindowStatsRetainsCallMetrics(t *testing.T) {
	latency := 1234.0
	stats := windowStatsFromAccountStats(&usagestats.AccountStats{Requests: 2, CacheReadTokens: 900, CacheInputTokens: 1000, AverageFirstTokenMs: &latency})
	require.EqualValues(t, 900, stats.CacheReadTokens)
	require.EqualValues(t, 1000, stats.CacheInputTokens)
	require.Equal(t, 1234.0, *stats.AverageFirstTokenMs)
	require.Nil(t, windowStatsFromAccountStats(nil).AverageFirstTokenMs)
}

func TestOpenKodoBalanceProbe(t *testing.T) {
	const response = `{"plan":"Pro","credits_remaining_micros":259482529,"credits_included_micros":250000000,
		"cost_5h_micros":1896,"credits_per_5h_micros":50000000,"cost_7d_micros":1896,"credits_per_week_micros":100000000,
		"period_end":"2026-12-28T00:00:00Z","oldest_5h":"2026-11-29T10:00:00+08:00","oldest_7d":"2026-11-25T00:00:00Z",
		"requests_5h":3,"requests_limit_5h":140000,"model_window":{"model":"deepseek-v4.1-flash-1017","used":710,"limit":112800},
		"email":"private@example.com","api_key":"test-key"}`
	for _, platform := range []string{PlatformDeepseek, PlatformOpenAI, PlatformAnthropic, PlatformZhipu, PlatformGemini, PlatformOpenCodeGo} {
		t.Run(platform, func(t *testing.T) {
			account := &Account{ID: 3, Platform: platform, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key", "base_url": "https://api.openkodo.dev/v1/"}}
			require.True(t, IsOpenKodoUsageAccount(account))
			require.False(t, IsOpenCodeGoUsageAccount(account))
			repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{3: account}}
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}}
			svc := newUpstreamBillingProbeTestService(repo, upstream, &upstreamBillingProbeSettingRepo{})
			got, err := svc.ProbeAccountBalance(context.Background(), account.ID)
			require.NoError(t, err)
			req := upstream.lastReq
			require.Equal(t, http.MethodGet, req.Method)
			require.Equal(t, openKodoUsageEndpoint, req.URL.String())
			require.True(t, HTTPUpstreamRedirectsDisabled(req.Context()))
			require.Equal(t, "Bearer test-key", req.Header.Get("Authorization"))
			require.Equal(t, "application/json", req.Header.Get("Accept"))
			require.Equal(t, "ok", got.Balance.Status)
			require.Equal(t, 259.482529, *got.Balance.Amount)
			data := decodeUpstreamBillingProbeSnapshot(account.Extra).Balance.OpenKodo
			require.Equal(t, "Pro", data.Plan)
			require.Equal(t, 250.0, *data.IncludedUSD)
			require.Equal(t, 0.001896, *data.FiveHour.UsedUSD)
			require.Equal(t, 0.001896, *data.SevenDay.UsedUSD)
			require.Equal(t, 50.0, *data.FiveHour.LimitUSD)
			require.Equal(t, 100.0, *data.SevenDay.LimitUSD)
			require.Equal(t, "2026-11-29T07:00:00Z", data.FiveHour.ReleasesAt.Format(time.RFC3339))
			require.Equal(t, "2026-12-02T00:00:00Z", data.SevenDay.ReleasesAt.Format(time.RFC3339))
			require.Equal(t, "2026-12-28T00:00:00Z", data.PeriodEnd.Format(time.RFC3339))
			require.EqualValues(t, 3, *data.Requests.Used)
			require.EqualValues(t, 140000, *data.Requests.Limit)
			require.EqualValues(t, 710, *data.ModelWindow.Used)
			require.EqualValues(t, 112800, *data.ModelWindow.Limit)
			raw, err := json.Marshal(account.Extra)
			require.NoError(t, err)
			require.NotContains(t, string(raw), "test-key")
			require.NotContains(t, string(raw), "private@example.com")

			upstream.resp = &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader("{}"))}
			got, err = svc.ProbeAccountBalance(context.Background(), account.ID)
			require.NoError(t, err)
			require.Equal(t, "unauthorized", got.Balance.Status)
			require.Nil(t, got.Balance.OpenKodo)
			require.Nil(t, got.Balance.Amount)
		})
	}
}

func TestOpenKodoBaseEligibility(t *testing.T) {
	for _, raw := range []string{"https://api.openkodo.dev", "https://API.OPENKODO.DEV:443/v1/"} {
		require.True(t, isOpenKodoBaseURL(raw), raw)
	}
	for _, raw := range []string{"http://api.openkodo.dev", "https://api.openkodo.dev:8443/v1", "https://api.openkodo.dev.example/v1", "https://user@api.openkodo.dev/v1", "https://api.openkodo.dev/v1?", "https://api.openkodo.dev/#", "https://api.openkodo.dev/other", "https://api.deepseek.com"} {
		require.False(t, isOpenKodoBaseURL(raw), raw)
	}
	account := &Account{Platform: PlatformDeepseek, Type: AccountTypeAPIKey, Credentials: map[string]any{
		"api_protocol": APIProtocolAdaptive, "api_base_urls": map[string]any{APIProtocolAnthropic: "https://api.openkodo.dev"},
	}}
	require.True(t, IsOpenKodoUsageAccount(account))
	require.Error(t, validatePayGAccount(account))
	require.Error(t, validateCodingPlanAccount(account))
	account.Type = AccountTypeOAuth
	require.False(t, IsOpenKodoUsageAccount(account))
}

func TestOpenKodoOptionalFields(t *testing.T) {
	got, err := parseOpenKodoBalance([]byte(`{"plan":"Pro","cost_5h_micros":0,"oldest_5h":"","oldest_7d":null,
		"requests_5h":3,"requests_limit_5h":140000,"model_window":{"used":0}}`))
	require.NoError(t, err)
	require.Nil(t, got.Amount)
	require.Nil(t, got.OpenKodo.IncludedUSD)
	require.Nil(t, got.OpenKodo.FiveHour.ReleasesAt)
	require.Nil(t, got.OpenKodo.SevenDay.ReleasesAt)
	require.Zero(t, *got.OpenKodo.FiveHour.UsedUSD)
	require.Zero(t, *got.OpenKodo.ModelWindow.Used)
	require.EqualValues(t, 140000, *got.OpenKodo.ModelWindow.Limit)
	got, err = parseOpenKodoBalance([]byte(`{"credits_remaining_micros":"0","requests_5h":"3","model_window":{"limit":"0"}}`))
	require.NoError(t, err)
	require.Zero(t, *got.Amount)
	require.EqualValues(t, 3, *got.OpenKodo.ModelWindow.Used)
	require.Zero(t, *got.OpenKodo.ModelWindow.Limit)
	for _, raw := range []string{"{}", `{"error":{"message":"rejected"}}`, `{"credits_remaining_micros":"wrong"}`} {
		_, err := parseOpenKodoBalance([]byte(raw))
		require.Error(t, err)
	}
}
