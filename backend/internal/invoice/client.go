package invoice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	maxJSONResponseBytes = 2 << 20
	maxDownloadBytes     = 32 << 20
)

// Client talks to Banknote Hub. It can be shared by concurrent callers.
type Client struct {
	apiHTTP      *http.Client
	downloadHTTP *http.Client
	openV1Limits openV1Limiter
}

func NewClient() *Client {
	return newClient(newTransport())
}

func newClient(transport http.RoundTripper) *Client {
	return &Client{
		apiHTTP: &http.Client{
			Transport: transport,
			Timeout:   20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		downloadHTTP: &http.Client{
			Transport:     transport,
			Timeout:       60 * time.Second,
			CheckRedirect: checkDownloadRedirect,
		},
	}
}

func newRequest(ctx context.Context, method, baseURL, apiKey, path, accept string, body any) (*http.Request, error) {
	origin, err := NormalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" || strings.ContainsAny(apiKey, "\r\n\t") {
		return nil, errors.New("invoice API key is missing or invalid")
	}
	openV1 := strings.HasSuffix(origin, openV1Path)
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, errors.New("could not encode invoice upstream request")
		}
		if openV1 && len(data) > maxOpenV1RequestBytes {
			return nil, &UpstreamError{StatusCode: http.StatusRequestEntityTooLarge, Code: "LOCAL_REQUEST_TOO_LARGE", notSent: true}
		}
		reader = bytes.NewReader(data)
	}
	if !openV1 {
		origin += "/api/v1"
	}
	request, err := http.NewRequestWithContext(ctx, method, origin+path, reader)
	if err != nil {
		return nil, errors.New("could not build invoice upstream request")
	}
	if openV1 {
		request.Header.Set("X-API-KEY", apiKey)
	} else {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}
	request.Header.Set("Accept", accept)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	return request, nil
}

func sendRequest(client *http.Client, request *http.Request) (*http.Response, error) {
	response, err := client.Do(request)
	if err == nil {
		return response, nil
	}
	// The transport error may include a credential-bearing URL received in a redirect.
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return nil, context.DeadlineExceeded
	case errors.Is(err, context.Canceled):
		return nil, context.Canceled
	default:
		return nil, errors.New("invoice upstream request failed")
	}
}

func readResponse(response *http.Response, limit int64) ([]byte, error) {
	if response.ContentLength > limit {
		return nil, errors.New("invoice upstream response exceeded the maximum size")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, errors.New("could not read invoice upstream response")
	}
	if int64(len(data)) > limit {
		return nil, errors.New("invoice upstream response exceeded the maximum size")
	}
	return data, nil
}

func (c *Client) readUpstreamError(response *http.Response, apiKey string, openV1 bool) *UpstreamError {
	upstreamError := &UpstreamError{StatusCode: response.StatusCode, openV1: openV1}
	if value := response.Header.Get("Retry-After"); len(value) <= 64 {
		_, numberErr := strconv.ParseUint(value, 10, 32)
		_, timeErr := http.ParseTime(value)
		if numberErr == nil || timeErr == nil {
			upstreamError.RetryAfter = value
		}
	}
	if openV1 {
		c.openV1Limits.observeProviderError(upstreamError, time.Now())
	}
	if data, err := readResponse(response, maxJSONResponseBytes); err == nil {
		if openV1 {
			var envelope struct {
				Code    string `json:"code"`
				TraceID string `json:"traceId"`
			}
			if json.Unmarshal(data, &envelope) == nil {
				upstreamError.Code = safeErrorMetadata(envelope.Code, apiKey)
				upstreamError.RequestID = safeErrorMetadata(envelope.TraceID, apiKey)
			}
		} else {
			var envelope struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
				RequestID string `json:"request_id"`
			}
			if json.Unmarshal(data, &envelope) == nil {
				upstreamError.Code = safeErrorMetadata(envelope.Error.Code, apiKey)
				upstreamError.RequestID = safeErrorMetadata(envelope.RequestID, apiKey)
			}
		}
	}
	return upstreamError
}

func safeErrorMetadata(value, apiKey string) string {
	value = strings.TrimSpace(value)
	if len(value) > 128 || strings.Contains(value, strings.TrimSpace(apiKey)) || strings.IndexFunc(value, func(r rune) bool {
		return !isOrderIDChar(r) && r != '.'
	}) >= 0 {
		return ""
	}
	return value
}

func (c *Client) doJSON(ctx context.Context, method, baseURL, apiKey, path string, body, destination any) ([]byte, error) {
	request, err := newRequest(ctx, method, baseURL, apiKey, path, "application/json", body)
	if err != nil {
		return nil, err
	}
	return c.doJSONRequest(request, apiKey, destination)
}

func (c *Client) doJSONRequest(request *http.Request, apiKey string, destination any) ([]byte, error) {
	openV1 := request.Header.Get("X-API-KEY") != ""
	if openV1 {
		operation := openV1Read
		if request.Method != http.MethodGet {
			operation = openV1Mutation
		} else if request.URL.Path == openV1Path+"/invoice-options" {
			operation = openV1Products
		}
		release, err := c.openV1Limits.acquire(operation)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	response, err := sendRequest(c.apiHTTP, request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, c.readUpstreamError(response, apiKey, openV1)
	}
	data, err := readResponse(response, maxJSONResponseBytes)
	if err != nil {
		return nil, err
	}
	if destination != nil {
		trimmed := bytes.TrimSpace(data)
		if len(trimmed) == 0 || trimmed[0] != '{' || json.Unmarshal(trimmed, destination) != nil {
			return nil, errors.New("invalid invoice upstream response")
		}
	}
	return data, nil
}

func (c *Client) GetOptions(ctx context.Context, baseURL, apiKey string) (*OptionsResponse, error) {
	if IsOpenV1(baseURL) {
		return c.getOpenV1Options(ctx, baseURL, apiKey)
	}
	var result OptionsResponse
	if _, err := c.doJSON(ctx, http.MethodGet, baseURL, apiKey, "/options", nil, &result); err != nil {
		return nil, err
	}
	if result.Rates == nil || result.TaxRates == nil {
		return nil, errors.New("invoice upstream options omitted rates or tax rates")
	}
	return &result, nil
}

func (c *Client) GetBalance(ctx context.Context, baseURL, apiKey string) (*BalanceResponse, error) {
	if IsOpenV1(baseURL) {
		return c.getOpenV1Balance(ctx, baseURL, apiKey)
	}
	var result BalanceResponse
	if _, err := c.doJSON(ctx, http.MethodGet, baseURL, apiKey, "/balance", nil, &result); err != nil {
		return nil, err
	}
	if result.Balance == "" || result.Currency == "" {
		return nil, errors.New("invoice upstream response omitted balance or currency")
	}
	return &result, nil
}

func isOrderIDChar(r rune) bool {
	return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-'
}

func validOrderID(orderID string) bool {
	return len(orderID) > 0 && len(orderID) <= 128 && strings.IndexFunc(orderID, func(r rune) bool { return !isOrderIDChar(r) }) < 0
}

func (c *Client) requestSnapshot(ctx context.Context, method, baseURL, apiKey, path, orderID string, body any) (*InvoiceSnapshot, error) {
	if !validOrderID(orderID) {
		return nil, errors.New("invalid invoice order ID")
	}
	data, err := c.doJSON(ctx, method, baseURL, apiKey, path, body, nil)
	if err != nil {
		return nil, err
	}
	snapshot, err := DecodeInvoiceSnapshot(data)
	if err != nil {
		return nil, err
	}
	if snapshot.Request.OrderID != orderID {
		return nil, errors.New("invoice upstream response returned a different order ID")
	}
	return snapshot, nil
}

func (c *Client) CreateInvoice(ctx context.Context, baseURL, apiKey string, request CreateInvoiceRequest) (*InvoiceSnapshot, error) {
	if IsOpenV1(baseURL) {
		return c.createOpenV1Invoice(ctx, baseURL, apiKey, request)
	}
	return c.requestSnapshot(ctx, http.MethodPost, baseURL, apiKey, "/invoices", request.OrderID, request)
}

func (c *Client) GetInvoice(ctx context.Context, baseURL, apiKey, orderID string) (*InvoiceSnapshot, error) {
	if IsOpenV1(baseURL) {
		return c.getOpenV1Invoice(ctx, baseURL, apiKey, orderID)
	}
	return c.requestSnapshot(ctx, http.MethodGet, baseURL, apiKey, "/invoices/"+orderID, orderID, nil)
}

func (c *Client) SyncInvoice(ctx context.Context, baseURL, apiKey, orderID string) (*InvoiceSnapshot, error) {
	if IsOpenV1(baseURL) {
		return c.getOpenV1Invoice(ctx, baseURL, apiKey, orderID)
	}
	snapshot, err := c.requestSnapshot(ctx, http.MethodPost, baseURL, apiKey, "/invoices/"+orderID+"/sync", orderID, nil)
	var upstreamError *UpstreamError
	if errors.As(err, &upstreamError) && upstreamError.StatusCode == http.StatusConflict {
		return c.GetInvoice(ctx, baseURL, apiKey, orderID)
	}
	return snapshot, err
}

func (c *Client) CancelInvoice(ctx context.Context, baseURL, apiKey, orderID string) (*InvoiceSnapshot, error) {
	return c.CancelInvoiceWithReason(ctx, baseURL, apiKey, orderID, "")
}

func (c *Client) CancelInvoiceWithReason(ctx context.Context, baseURL, apiKey, orderID, reason string) (*InvoiceSnapshot, error) {
	if IsOpenV1(baseURL) {
		return c.cancelOpenV1Invoice(ctx, baseURL, apiKey, orderID, reason)
	}
	return c.requestSnapshot(ctx, http.MethodPost, baseURL, apiKey, "/invoices/"+orderID+"/cancel", orderID, nil)
}

var ErrWebhookUnsupported = errors.New("webhook configuration is unsupported by Banknote OpenAPI v1")

func (c *Client) GetWebhook(ctx context.Context, baseURL, apiKey string) (*WebhookConfigResponse, error) {
	if IsOpenV1(baseURL) {
		return nil, ErrWebhookUnsupported
	}
	var result WebhookConfigResponse
	if _, err := c.doJSON(ctx, http.MethodGet, baseURL, apiKey, "/webhook", nil, &result); err != nil {
		return nil, err
	}
	result.URL, _ = ValidateWebhookURL(result.URL)
	return &result, nil
}

func (c *Client) SaveWebhook(ctx context.Context, baseURL, apiKey string, request SaveWebhookRequest) (*WebhookConfigResponse, error) {
	if IsOpenV1(baseURL) {
		return nil, ErrWebhookUnsupported
	}
	if request.Enabled || request.URL != "" {
		validated, err := ValidateWebhookURL(request.URL)
		if err != nil {
			return nil, err
		}
		request.URL = validated
	}
	var result struct {
		WebhookConfigResponse
		Secret string `json:"secret"`
	}
	if _, err := c.doJSON(ctx, http.MethodPut, baseURL, apiKey, "/webhook", request, &result); err != nil {
		return nil, err
	}
	result.URL, _ = ValidateWebhookURL(result.URL)
	result.WebhookConfigResponse.Secret = result.Secret
	return &result.WebhookConfigResponse, nil
}

func (c *Client) TestWebhook(ctx context.Context, baseURL, apiKey string) (*WebhookTestResponse, error) {
	if IsOpenV1(baseURL) {
		return nil, ErrWebhookUnsupported
	}
	var result WebhookTestResponse
	if _, err := c.doJSON(ctx, http.MethodPost, baseURL, apiKey, "/webhook/test", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DownloadInvoice(ctx context.Context, baseURL, apiKey, orderID, format string) (*DownloadResult, error) {
	if !validOrderID(orderID) || (format != "pdf" && format != "original") {
		return nil, errors.New("invalid invoice download order ID or format")
	}
	path := "/invoices/" + orderID + "/download?format=" + url.QueryEscape(format)
	limit := int64(maxDownloadBytes)
	openV1 := IsOpenV1(baseURL)
	if openV1 {
		path = openV1InvoicePath(orderID) + "/download"
		limit = maxOpenV1DownloadBytes
	}
	request, err := newRequest(ctx, http.MethodGet, baseURL, apiKey, path, "*/*", nil)
	if err != nil {
		return nil, err
	}
	if openV1 {
		release, err := c.openV1Limits.acquire(openV1Download)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	response, err := sendRequest(c.downloadHTTP, request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, c.readUpstreamError(response, apiKey, openV1)
	}
	data, err := readResponse(response, limit)
	if err != nil {
		return nil, err
	}
	return makeDownload(orderID, format, response.Header.Get("Content-Type"), data)
}
