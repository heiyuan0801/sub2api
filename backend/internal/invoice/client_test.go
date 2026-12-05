package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

const (
	testBaseURL = "https://invoice.example.com/api/v1/"
	testAPIKey  = "fake-invoice-key"
	testOrderID = "SUB2API_INV_20261205_ABC123"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func testResponse(code int, contentType, body string) *http.Response {
	return &http.Response{
		StatusCode:    code,
		Header:        http.Header{"Content-Type": []string{contentType}},
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}

func TestOpenAPIv2Client(t *testing.T) {
	ctx := context.Background()
	snapshot := `{"id":"upstream-1","request":{"order_id":"` + testOrderID + `","buyer":{"tax_id":"tax-number"}},` +
		`"status":"PENDING","current":{"amount":9007199254740993,"api_key":"credential","files":[{"download_url":"https://cdn.example.com/?token=secret"}]}}`
	client := newClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "invoice.example.com" || req.Header.Get("Authorization") != "Bearer "+testAPIKey ||
			req.Header.Get("Accept") != "application/json" || req.Header.Get("X-API-KEY") != "" {
			t.Fatalf("unexpected invoice request: %s %s", req.Method, req.URL)
		}
		switch req.Method + " " + req.URL.Path {
		case "GET /api/v1/options":
			return testResponse(200, "application/json", `{"rates":{"EXEMPT":6.01},"tax_rates":{"default_normal":["EXEMPT"]},"processing_days":"1–3","ai_enabled":true}`), nil
		case "GET /api/v1/balance":
			return testResponse(200, "application/json", `{"balance":"12.34","currency":"CNY"}`), nil
		case "POST /api/v1/invoices":
			var created CreateInvoiceRequest
			if req.Header.Get("Content-Type") != "application/json" || json.NewDecoder(req.Body).Decode(&created) != nil ||
				created.OrderID != testOrderID || created.Amount != "500.00" || created.Buyer.TaxID != "tax-number" {
				t.Fatalf("unexpected create request payload: %+v", created)
			}
			return testResponse(202, "application/json", snapshot), nil
		case "GET /api/v1/invoices/" + testOrderID, "POST /api/v1/invoices/" + testOrderID + "/cancel":
			if req.Body != nil || req.Header.Get("Content-Type") != "" {
				t.Fatal("invoice status operations must have no body")
			}
			return testResponse(200, "application/json", snapshot), nil
		case "GET /api/v1/webhook":
			return testResponse(200, "application/json", `{"url":"https://pay.example.com/api/v1/payment/webhook/invoice","enabled":true,"secret":"unexpected"}`), nil
		case "PUT /api/v1/webhook":
			var input SaveWebhookRequest
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil || !input.Enabled || input.URL != "https://pay.example.com/api/v1/payment/webhook/invoice" {
				t.Fatalf("unexpected webhook registration: %+v", input)
			}
			return testResponse(200, "application/json", `{"url":"https://pay.example.com/api/v1/payment/webhook/invoice","enabled":true,"secret":"new-secret"}`), nil
		case "POST /api/v1/webhook/test":
			return testResponse(200, "application/json", `{"queued":true}`), nil
		default:
			t.Fatalf("unexpected invoice operation: %s %s", req.Method, req.URL.Path)
			return nil, nil
		}
	}))
	options, err := client.GetOptions(ctx, testBaseURL, testAPIKey)
	if err != nil || !options.Rates["EXEMPT"].Equal(decimal.RequireFromString("6.01")) || options.TaxRates["default_normal"][0] != "EXEMPT" || !options.AIEnabled {
		t.Fatalf("unexpected invoice options: %+v %v", options, err)
	}
	balance, err := client.GetBalance(ctx, testBaseURL, testAPIKey)
	if err != nil || balance.Balance != "12.34" || balance.Currency != "CNY" {
		t.Fatalf("unexpected provider balance: %+v %v", balance, err)
	}
	created, err := client.CreateInvoice(ctx, testBaseURL, testAPIKey, CreateInvoiceRequest{
		OrderID: testOrderID, Amount: "500.00", Buyer: Buyer{Name: "test buyer", TaxID: "tax-number"},
	})
	if err != nil || created.ID != "upstream-1" || created.Status != StatusPending {
		t.Fatalf("unexpected provider snapshot: %+v %v", created, err)
	}
	for _, payload := range []string{string(created.RawJSON), string(created.Current)} {
		if strings.Contains(payload, "credential") || strings.Contains(payload, "tax-number") || strings.Contains(payload, "token=") ||
			!strings.Contains(payload, "9007199254740993") {
			t.Fatalf("invoice snapshot has incorrect redaction or decimal precision: %s", payload)
		}
	}
	if _, err := client.GetInvoice(ctx, testBaseURL, testAPIKey, testOrderID); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CancelInvoice(ctx, testBaseURL, testAPIKey, testOrderID); err != nil {
		t.Fatal(err)
	}
	webhook, err := client.GetWebhook(ctx, testBaseURL, testAPIKey)
	if err != nil || !webhook.Enabled || webhook.Secret != "" {
		t.Fatalf("unexpected webhook config: %+v %v", webhook, err)
	}
	webhook, err = client.SaveWebhook(ctx, testBaseURL, testAPIKey, SaveWebhookRequest{URL: webhook.URL, Enabled: true})
	if err != nil || webhook.Secret != "new-secret" {
		t.Fatalf("unexpected saved webhook: %+v %v", webhook, err)
	}
	if encoded, err := json.Marshal(webhook); err != nil || strings.Contains(string(encoded), "secret") {
		t.Fatalf("webhook secret may be serialized: %s, %v", encoded, err)
	}
	test, err := client.TestWebhook(ctx, testBaseURL, testAPIKey)
	if err != nil || !test.Queued {
		t.Fatalf("expected queued test webhook: %+v %v", test, err)
	}
}

func TestSyncConflictReadsCurrentInvoice(t *testing.T) {
	for _, status := range []int{http.StatusConflict, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var operations []string
			client := newClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
				operations = append(operations, req.Method+" "+req.URL.Path)
				if req.Method == http.MethodPost {
					if req.Body != nil || req.Header.Get("Content-Type") != "" {
						t.Fatal("sync must not have a JSON body")
					}
					return testResponse(status, "application/json", `{"error":{"code":"BUSY"}}`), nil
				}
				return testResponse(200, "application/json", `{"request":{"order_id":"`+testOrderID+`"},"status":"QUEUED"}`), nil
			}))
			result, err := client.SyncInvoice(context.Background(), testBaseURL, testAPIKey, testOrderID)
			if status == http.StatusConflict {
				want := "POST /api/v1/invoices/" + testOrderID + "/sync,GET /api/v1/invoices/" + testOrderID
				if err != nil || result.Status != StatusQueued || strings.Join(operations, ",") != want {
					t.Fatalf("unexpected conflict recovery: %+v %v %v", result, err, operations)
				}
			} else {
				var upstreamError *UpstreamError
				if !errors.As(err, &upstreamError) || upstreamError.StatusCode != status || len(operations) != 1 {
					t.Fatalf("unexpected error recovery: %v %v", err, operations)
				}
			}
		})
	}
}

func TestAPIRejectsRedirectAndInvalidResponses(t *testing.T) {
	ctx := context.Background()
	client := newClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "invoice.example.com" || req.URL.Path != "/api/v1/options" {
			t.Fatalf("followed an API redirect to %s", req.URL)
		}
		response := testResponse(http.StatusFound, "application/json", `{"error":{"message":"`+testAPIKey+`"}}`)
		response.Header.Set("Location", "https://other.example.com/new")
		return response, nil
	}))
	if _, err := client.GetOptions(ctx, testBaseURL, testAPIKey); err == nil || strings.Contains(err.Error(), testAPIKey) {
		t.Fatalf("unsafe or missing redirect error: %v", err)
	}

	for _, test := range []struct{ name, body string }{
		{"oversized", strings.Repeat("a", maxJSONResponseBytes+1)},
		{"wrong order", `{"request":{"order_id":"WRONG"},"status":"COMPLETED"}`},
		{"empty snapshot", `null`},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := newClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
				response := testResponse(200, "application/json", test.body)
				response.ContentLength = -1
				return response, nil
			}))
			if _, err := client.GetInvoice(ctx, testBaseURL, testAPIKey, testOrderID); err == nil {
				t.Fatal("accepted invalid invoice response")
			}
		})
	}
}

func TestDownloadRedirectStripsCredentials(t *testing.T) {
	ctx := context.Background()
	var calls int
	client := newClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			if req.URL.Query().Get("format") != "pdf" || req.Header.Get("Authorization") != "Bearer "+testAPIKey {
				t.Fatal("invalid authenticated download request")
			}
			response := testResponse(http.StatusFound, "text/plain", "")
			response.Header.Set("Location", "/attachment?token=temporary")
			return response, nil
		case 2:
			if len(req.Header.Values("Authorization")) != 0 {
				t.Fatal("same-origin download redirect received credentials")
			}
			response := testResponse(http.StatusFound, "text/plain", "")
			response.Header.Set("Location", "https://cdn.example.com/attachment?token=temporary")
			return response, nil
		case 3:
			if req.URL.Host != "cdn.example.com" || req.Header.Get("Authorization") != "" || req.Header.Get("Referer") != "" {
				t.Fatal("cross-origin download redirect received credentials or a referring URL")
			}
			response := testResponse(200, "application/octet-stream", "%PDF-1.4\n%%EOF")
			response.Header.Set("Content-Disposition", `inline; filename="danger.html"`)
			return response, nil
		default:
			t.Fatal("unexpected further redirect")
			return nil, nil
		}
	}))
	result, err := client.DownloadInvoice(ctx, testBaseURL, testAPIKey, testOrderID, "pdf")
	if err != nil || result.ContentType != "application/pdf" || result.ContentDisposition != "attachment; filename="+testOrderID+".pdf" {
		t.Fatalf("unexpected file response: %+v %v", result, err)
	}
}

func TestDownloadRejectsUnsafeContent(t *testing.T) {
	for _, test := range []struct {
		name, format, contentType, body string
		wantFailure                     bool
	}{
		{"pdf", "pdf", "application/pdf", "%PDF-1.4\n%%EOF", false},
		{"xml", "original", "application/xml", `<?xml version="1.0"?><invoice>valid</invoice>`, false},
		{"OFD", "original", "application/ofd", "PK\x03\x04test", false},
		{"HTML declared", "original", "text/html", "<html>error</html>", true},
		{"HTML disguised as PDF", "pdf", "application/pdf", "<html>error</html>", true},
		{"SVG disguised as XML", "original", "application/xml", `<svg xmlns="http://www.w3.org/2000/svg" />`, true},
		{"XSL processing instruction", "original", "application/xml", `<?xml-stylesheet type="text/xsl" href="remote"?><invoice />`, true},
		{"PDF error with JSON", "pdf", "application/json", `{"error":"unavailable"}`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := makeDownload(testOrderID, test.format, test.contentType, []byte(test.body))
			if (err != nil) != test.wantFailure {
				t.Fatalf("unexpected attachment validation error: %v", err)
			}
		})
	}
	client := newClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		response := testResponse(200, "application/pdf", "%PDF-1.4")
		response.ContentLength = maxDownloadBytes + 1
		return response, nil
	}))
	if _, err := client.DownloadInvoice(context.Background(), testBaseURL, testAPIKey, testOrderID, "pdf"); err == nil {
		t.Fatal("accepted attachment over the 32 MiB limit")
	}
}
