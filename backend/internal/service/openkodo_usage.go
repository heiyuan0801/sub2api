package service

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
)

const openKodoUsageEndpoint = "https://api.openkodo.dev/api/plugin/usage"

// IsOpenKodoUsageAccount recognizes the official OpenAI and Anthropic API bases
// on any API-key platform. The configured protocol endpoint owns the key.
func IsOpenKodoUsageAccount(account *Account) bool {
	if !isUpstreamBillingProbeAccount(account) {
		return false
	}
	if isOpenKodoBaseURL(upstreamBalanceBaseURL(account)) {
		return true
	}
	if account.RoutesProtocolByInbound() && account.IsAdaptiveAPIProtocol() {
		return isOpenKodoBaseURL(account.GetCNProtocolBaseURL(APIProtocolAnthropic)) ||
			(account.SupportsNativeCNResponses() && isOpenKodoBaseURL(account.GetCNProtocolBaseURL(APIProtocolResponses)))
	}
	return false
}

func isOpenKodoBaseURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, "?#") {
		return false
	}
	if !strings.EqualFold(u.Host, "api.openkodo.dev") && !strings.EqualFold(u.Host, "api.openkodo.dev:443") {
		return false
	}
	path := strings.TrimSuffix(u.EscapedPath(), "/")
	return path == "" || path == "/v1"
}

type OpenKodoSpendWindow struct {
	UsedUSD    *float64   `json:"used_usd,omitempty"`
	LimitUSD   *float64   `json:"limit_usd,omitempty"`
	ReleasesAt *time.Time `json:"releases_at,omitempty"`
}

type OpenKodoRequestWindow struct {
	Model string `json:"model,omitempty"`
	Used  *int64 `json:"used,omitempty"`
	Limit *int64 `json:"limit,omitempty"`
}

type OpenKodoUsage struct {
	Plan        string                 `json:"plan,omitempty"`
	IncludedUSD *float64               `json:"included_usd,omitempty"`
	PeriodEnd   *time.Time             `json:"period_end,omitempty"`
	FiveHour    OpenKodoSpendWindow    `json:"five_hour"`
	SevenDay    OpenKodoSpendWindow    `json:"seven_day"`
	Requests    OpenKodoRequestWindow  `json:"requests"`
	ModelWindow *OpenKodoRequestWindow `json:"model_window,omitempty"`
}

// PostgreSQL-backed APIs may encode bigint counters either as JSON integers or strings.
type openKodoInteger int64

func (n *openKodoInteger) UnmarshalJSON(raw []byte) error {
	var value json.Number
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	i, err := value.Int64()
	if err == nil {
		*n = openKodoInteger(i)
	}
	return err
}

func parseOpenKodoBalance(body []byte) (*UpstreamBalanceSnapshot, error) {
	var data struct {
		Plan         string           `json:"plan"`
		Remaining    *openKodoInteger `json:"credits_remaining_micros"`
		Included     *openKodoInteger `json:"credits_included_micros"`
		Cost5h       *openKodoInteger `json:"cost_5h_micros"`
		Limit5h      *openKodoInteger `json:"credits_per_5h_micros"`
		Cost7d       *openKodoInteger `json:"cost_7d_micros"`
		Limit7d      *openKodoInteger `json:"credits_per_week_micros"`
		Oldest5h     json.RawMessage  `json:"oldest_5h"`
		Oldest7d     json.RawMessage  `json:"oldest_7d"`
		PeriodEnd    json.RawMessage  `json:"period_end"`
		Requests     *openKodoInteger `json:"requests_5h"`
		RequestLimit *openKodoInteger `json:"requests_limit_5h"`
		ModelWindow  *struct {
			Model string           `json:"model"`
			Used  *openKodoInteger `json:"used"`
			Limit *openKodoInteger `json:"limit"`
		} `json:"model_window"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	if data.Plan == "" && data.Remaining == nil && data.Included == nil {
		return nil, errors.New("unrecognized OpenKodo usage response")
	}
	var modelWindow *OpenKodoRequestWindow
	if w := data.ModelWindow; w != nil && (w.Model != "" || w.Used != nil || w.Limit != nil) {
		if w.Used == nil {
			w.Used = data.Requests
		}
		if w.Limit == nil {
			w.Limit = data.RequestLimit
		}
		modelWindow = &OpenKodoRequestWindow{Model: w.Model, Used: (*int64)(w.Used), Limit: (*int64)(w.Limit)}
	}
	return &UpstreamBalanceSnapshot{
		Status: "ok",
		Kind:   "wallet",
		Unit:   "USD",
		Amount: openKodoUSD(data.Remaining),
		OpenKodo: &OpenKodoUsage{
			Plan:        data.Plan,
			IncludedUSD: openKodoUSD(data.Included),
			PeriodEnd:   openKodoTime(data.PeriodEnd, 0),
			FiveHour: OpenKodoSpendWindow{
				UsedUSD: openKodoUSD(data.Cost5h), LimitUSD: openKodoUSD(data.Limit5h),
				ReleasesAt: openKodoTime(data.Oldest5h, 5*time.Hour),
			},
			SevenDay: OpenKodoSpendWindow{
				UsedUSD: openKodoUSD(data.Cost7d), LimitUSD: openKodoUSD(data.Limit7d),
				ReleasesAt: openKodoTime(data.Oldest7d, 7*24*time.Hour),
			},
			Requests:    OpenKodoRequestWindow{Used: (*int64)(data.Requests), Limit: (*int64)(data.RequestLimit)},
			ModelWindow: modelWindow,
		},
	}, nil
}

func openKodoUSD(micros *openKodoInteger) *float64 {
	if micros == nil {
		return nil
	}
	usd := float64(*micros) / 1_000_000
	return &usd
}

// The plugin interprets ISO timestamps and numeric Unix milliseconds using Date.
// A missing or invalid timestamp must not discard an otherwise usable balance.
func openKodoTime(raw json.RawMessage, offset time.Duration) *time.Time {
	var ts time.Time
	if err := json.Unmarshal(raw, &ts); err != nil || ts.IsZero() {
		var ms *int64
		if err := json.Unmarshal(raw, &ms); err != nil || ms == nil || *ms <= 0 {
			return nil
		}
		ts = time.UnixMilli(*ms)
	}
	at := ts.Add(offset).UTC()
	if at.Year() < 1 || at.Year() > 9999 {
		return nil
	}
	return &at
}
