package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	testOpenV1Base      = "https://bill.aitokengw.com/api/v1/open/v1/"
	testOpenV1Path      = openV1Path + "/invoices/by-out-trade-no/" + testOrderID
	testOpenV1ProductID = "00000000-0000-4000-8000-000000000002:normal"
	testOpenV1Accepted  = `{"id":"record_1","applicationNo":"application_1","status":"SUBMITTING","amountCent":12345,"feeAmountCent":555,"acceptedAt":"2026-12-05T01:00:00Z","replayed":true}`
	testOpenV1Header    = `{"id":"record_1","applicationNo":"application_1","outTradeNo":"` + testOrderID + `","amountCent":"12345",`
	testOpenV1Pending   = testOpenV1Header + `"status":"PENDING","localStatus":"ACCEPTED","reversal":null}`
	testOpenV1Cancelled = testOpenV1Header + `"status":"CANCELLED","localStatus":"CANCELLED","reversal":null}`
)

func requireOpenV1Auth(t *testing.T, request *http.Request) {
	t.Helper()
	if request.URL.Host != "bill.aitokengw.com" || request.Header.Get("X-API-KEY") != testAPIKey ||
		request.Header.Get("Authorization") != "" || request.URL.RawQuery != "" {
		t.Fatalf("unexpected OpenAPI v1 auth, host or query on %s %s", request.Method, request.URL.Path)
	}
}

func TestOpenV1OptionsQuotaAndSubmission(t *testing.T) {
	var idempotencyKey string
	client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
		requireOpenV1Auth(t, request)
		switch request.Method + " " + request.URL.Path {
		case "GET " + openV1Path + "/invoice-options":
			return testResponse(200, "application/json", `{"items":[{"id":"`+testOpenV1ProductID+`","label":"电子发票","companyNameRequired":true,"invoiceCategory":"NORMAL","categoryName":"增值税普通发票","taxRateBps":600,"customerFeeRateBps":450,"minAmountCent":"100","maxAmountCent":"9007199254740993","allowedInvoiceItems":["技术服务费"],"allowCustomInvoiceItem":true,"issuanceTiming":"IMMEDIATE"}]}`), nil
		case "GET " + openV1Path + "/quota":
			return testResponse(200, "application/json", `{"availableAmountCent":"9007199254740993","reservedAmountCent":"55","consumedAmountCent":"999","totalReceivedAmountCent":"9007199254742047","updatedAt":"2026-12-05T01:00:00Z"}`), nil
		case "POST " + openV1Path + "/invoices":
			key := request.Header.Get("Idempotency-Key")
			if len(key) < 16 || len(key) > 128 || (idempotencyKey != "" && key != idempotencyKey) || request.Header.Get("Content-Type") != "application/json" {
				t.Fatal("create did not provide stable idempotency and JSON headers")
			}
			idempotencyKey = key
			var actual map[string]any
			decoder := json.NewDecoder(request.Body)
			decoder.UseNumber()
			want := map[string]any{
				"outTradeNo": testOrderID, "invoiceOptionId": testOpenV1ProductID, "companyName": "申请人",
				"taxNumber": "buyer_tax_number", "amountCent": json.Number("12345"), "invoiceType": "技术服务费",
				"remark": "备注", "specification": "型号", "unit": "件",
			}
			if err := decoder.Decode(&actual); err != nil || !reflect.DeepEqual(actual, want) {
				t.Fatalf("unexpected OpenAPI v1 create request: %v, %v", actual, err)
			}
			return testResponse(202, "application/json", testOpenV1Accepted), nil
		default:
			t.Fatalf("unexpected OpenAPI v1 operation: %s %s", request.Method, request.URL.Path)
			return nil, nil
		}
	}))
	ctx := context.Background()
	if !IsOpenV1(testOpenV1Base) || IsOpenV1(testBaseURL) || BaseURLOrigin(testOpenV1Base) == BaseURLOrigin("https://bill.aitokengw.com/api/v1") {
		t.Fatal("provider protocol did not produce a distinct canonical endpoint")
	}
	options, err := client.GetOptions(ctx, testOpenV1Base, testAPIKey)
	wantOption := ProductOption{
		ID: testOpenV1ProductID, Label: "电子发票", CompanyNameRequired: true, InvoiceCategory: "NORMAL", CategoryName: "增值税普通发票",
		TaxRateBps: 600, CustomerFeeRateBps: 450, MinAmountCent: "100", MaxAmountCent: "9007199254740993",
		AllowedInvoiceItems: []string{"技术服务费"}, AllowCustomInvoiceItem: true, IssuanceTiming: "IMMEDIATE",
	}
	if err != nil || !reflect.DeepEqual(options.Products, []ProductOption{wantOption}) {
		t.Fatalf("unexpected product options: %+v, %v", options, err)
	}
	balance, err := client.GetBalance(ctx, testOpenV1Base, testAPIKey)
	if err != nil || balance.Balance != "90071992547409.93" || balance.Reserved != "0.55" || balance.Consumed != "9.99" ||
		balance.TotalReceived != "90071992547420.47" || balance.Currency != "CNY" || balance.UpdatedAt != "2026-12-05T01:00:00Z" {
		t.Fatalf("unexpected quota: %+v, %v", balance, err)
	}
	input := CreateInvoiceRequest{
		OrderID: testOrderID, InvoiceOptionID: testOpenV1ProductID, Buyer: Buyer{Name: "申请人", TaxID: "buyer_tax_number"},
		Amount: "123.4500", Item: "技术服务费", Category: "special", Seller: "legacy", TaxRate: "legacy",
		Remark: "备注", Specification: "型号", Unit: "件",
	}
	for range 2 {
		snapshot, err := client.CreateInvoice(ctx, testOpenV1Base, testAPIKey, input)
		if err != nil || snapshot.Status != StatusSubmitting || snapshot.Downloadable || snapshot.UpdatedAt != 0 ||
			snapshot.Charge != "5.55" || snapshot.Request.OrderID != testOrderID || snapshot.Request.Amount != "123.45" ||
			snapshot.ApplicationNo != "application_1" || !snapshot.Replayed {
			t.Fatalf("unexpected acceptance: %+v, %v", snapshot, err)
		}
		if strings.Contains(string(snapshot.RawJSON), input.Buyer.TaxID) {
			t.Fatal("saved acceptance contained tax number")
		}
	}
}

func TestOpenV1NormalizesVATSpecialProduct(t *testing.T) {
	client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
		requireOpenV1Auth(t, request)
		return testResponse(200, "application/json", `{"items":[
			{"id":"fixture:normal","invoiceCategory":"NORMAL","customerFeeRateBps":600,"taxRateBps":0},
			{"id":"fixture:vat-special","invoiceCategory":"VAT_SPECIAL","customerFeeRateBps":1300,"taxRateBps":300}
		]}`), nil
	}))
	options, err := client.GetOptions(context.Background(), testOpenV1Base, testAPIKey)
	if err != nil {
		t.Fatal(err)
	}
	if len(options.Products) != 2 || options.Products[1].InvoiceCategory != "SPECIAL" ||
		options.Products[1].ID != "fixture:vat-special" || options.Products[1].CustomerFeeRateBps != 1300 {
		t.Fatalf("unexpected normalized products: %+v", options.Products)
	}
}

func TestOpenV1ReplayAcknowledgement(t *testing.T) {
	for _, tc := range []struct {
		name, status, amount, fee, acceptedAt string
		replayed, valid                       bool
		createdAt                             int64
	}{
		{name: "quoted cents", status: StatusSubmitting, amount: `"9007199254740991"`, fee: `"0"`,
			acceptedAt: `"2026-12-05T09:00:00+08:00"`, valid: true, createdAt: time.Date(2026, 12, 5, 1, 0, 0, 0, time.UTC).Unix()},
		{name: "pending replay", status: StatusPending, amount: "9007199254740991", fee: "0", acceptedAt: `""`, replayed: true, valid: true},
		{name: "completed replay", status: StatusCompleted, amount: "9007199254740991", fee: "0", acceptedAt: "null", replayed: true, valid: true},
		{name: "cancelled replay", status: StatusCancelled, amount: "9007199254740991", fee: "0", acceptedAt: "null", replayed: true, valid: true},
		{name: "confirmed failure replay", status: openV1StatusFailedConfirmed, amount: "9007199254740991", fee: "0", acceptedAt: "null", replayed: true, valid: true},
		{name: "ambiguous replay", status: openV1StatusUnknown, amount: "9007199254740991", fee: "0", acceptedAt: "null", replayed: true},
		{name: "progress without replay", status: StatusCompleted, amount: "9007199254740991", fee: "0", acceptedAt: "null"},
		{name: "different amount", status: StatusPending, amount: "9007199254740990", fee: "0", acceptedAt: "null", replayed: true},
		{name: "invalid timestamp", status: StatusSubmitting, amount: "9007199254740991", fee: "0", acceptedAt: `"2026-12-05"`},
		{name: "negative fee", status: StatusSubmitting, amount: "9007199254740991", fee: `"-1"`, acceptedAt: "null"},
		{name: "missing fee", status: StatusSubmitting, amount: "9007199254740991", fee: "null", acceptedAt: "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
				replayed := "false"
				if tc.replayed {
					replayed = "true"
				}
				return testResponse(202, "application/json", `{"id":"record_1","status":"`+tc.status+
					`","amountCent":`+tc.amount+`,"feeAmountCent":`+tc.fee+`,"acceptedAt":`+tc.acceptedAt+`,"replayed":`+replayed+
					`,"downloadable":true,"localStatus":"FAILED_CONFIRMED","refunded":true}`), nil
			}))
			snapshot, err := client.CreateInvoice(context.Background(), testOpenV1Base, testAPIKey, CreateInvoiceRequest{
				OrderID: testOrderID, InvoiceOptionID: testOpenV1ProductID, Amount: "90071992547409.91", Item: "技术服务费",
			})
			if !tc.valid {
				if err == nil || snapshot != nil {
					t.Fatalf("invalid acceptance was used: %+v", snapshot)
				}
				return
			}
			if err != nil || snapshot.Status != StatusSubmitting || snapshot.SourceStatus != tc.status || snapshot.Replayed != tc.replayed ||
				snapshot.Downloadable || snapshot.Refunded || snapshot.RedFlushStatus != "" || snapshot.CreatedAt != tc.createdAt ||
				snapshot.Request.Amount != "90071992547409.91" || snapshot.Charge != "0.00" {
				t.Fatalf("unexpected acceptance: %+v, %v", snapshot, err)
			}
		})
	}
}

func TestOpenV1LookupDecodesCentsAndNullableTime(t *testing.T) {
	for _, tc := range []struct {
		amount, want string
	}{
		{amount: `"9223372036854775807"`, want: "92233720368547758.07"},
		{amount: "9223372036854775807", want: "92233720368547758.07"},
		{amount: `"9007199254740993"`, want: "90071992547409.93"},
		{amount: "9007199254740993", want: "90071992547409.93"},
		{amount: `"1\u0032"`, want: "0.12"},
		{amount: "1.0"},
		{amount: "1e2"},
		{amount: `"1.0"`},
		{amount: `"1e2"`},
		{amount: `"+1"`},
		{amount: `" 1"`},
		{amount: `"9223372036854775808"`},
		{amount: "9223372036854775808"},
		{amount: "null"},
		{amount: "true"},
		{amount: `""`},
		{amount: "-1"},
		{amount: "0"},
	} {
		t.Run(tc.amount, func(t *testing.T) {
			client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
				return testResponse(200, "application/json", `{"id":"record_1","outTradeNo":"`+testOrderID+
					`","amountCent":`+tc.amount+`,"status":"PENDING","createdAt":null,"completedAt":""}`), nil
			}))
			snapshot, err := client.GetInvoice(context.Background(), testOpenV1Base, testAPIKey, testOrderID)
			if tc.want == "" {
				if err == nil || snapshot != nil {
					t.Fatalf("invalid cents accepted: %+v", snapshot)
				}
				return
			}
			if err != nil || snapshot.Request.Amount != tc.want || snapshot.CreatedAt != 0 || snapshot.CompletedAt != 0 {
				t.Fatalf("amount or time did not decode: %+v, %v", snapshot, err)
			}
		})
	}
}

func TestOpenV1StatusAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name, response, wantStatus, source   string
		downloadable, redFlushed, cancelling bool
	}{
		{name: "pending", response: `"status":"PENDING","localStatus":"SUBMITTING"}`, wantStatus: StatusPending, source: "SUBMITTING"},
		{name: "unknown", response: `"status":"PENDING","localStatus":"STATUS_UNKNOWN"}`, wantStatus: StatusUnknown, source: "STATUS_UNKNOWN"},
		{name: "unconfirmed cancellation", response: `"status":"CANCELLED","localStatus":"STATUS_UNKNOWN"}`, wantStatus: StatusUnknown, source: "STATUS_UNKNOWN"},
		{name: "unconfirmed failure", response: `"status":"FAILED","localStatus":"STATUS_UNKNOWN"}`, wantStatus: StatusUnknown, source: "STATUS_UNKNOWN"},
		{name: "public unknown", response: `"status":"STATUS_UNKNOWN","localStatus":"FAILED_CONFIRMED"}`, wantStatus: StatusUnknown, source: "FAILED_CONFIRMED"},
		{name: "failed pending projection", response: `"status":"PENDING","localStatus":"FAILED_CONFIRMED"}`, wantStatus: StatusRejected, source: "FAILED_CONFIRMED"},
		{name: "failed cancellation projection", response: `"status":"CANCELLED","localStatus":"FAILED_CONFIRMED"}`, wantStatus: StatusRejected, source: "FAILED_CONFIRMED"},
		{name: "failed local confirmation", response: `"status":"FAILED","localStatus":"FAILED_CONFIRMED"}`, wantStatus: StatusRejected, source: "FAILED_CONFIRMED"},
		{name: "failed public confirmation", response: `"status":"FAILED_CONFIRMED"}`, wantStatus: StatusRejected, source: "FAILED_CONFIRMED"},
		{name: "failed without confirmation", response: `"status":"FAILED"}`, wantStatus: StatusUnknown, source: "FAILED"},
		{name: "failed conflicting completion", response: `"status":"COMPLETED","localStatus":"FAILED_CONFIRMED","downloadable":true}`, wantStatus: StatusUnknown, source: "FAILED_CONFIRMED"},
		{name: "cancelled", response: `"status":"PENDING","localStatus":"CANCELLED"}`, wantStatus: StatusCancelled, source: "CANCELLED"},
		{name: "cancelled after approval", response: `"status":"CANCELLED","localStatus":"CANCELLED","cancelReviewStatus":"APPROVED"}`, wantStatus: StatusCancelled, source: "CANCELLED"},
		{name: "cancelled pending review", response: `"status":"CANCELLED","localStatus":"CANCELLED","cancelReviewStatus":"PENDING"}`, wantStatus: StatusUnknown, source: "CANCELLED", cancelling: true},
		{name: "cancelled pending local status", response: `"status":"CANCELLED","localStatus":"CANCEL_PENDING"}`, wantStatus: StatusUnknown, source: "CANCEL_PENDING", cancelling: true},
		{name: "cancelled pending review projection", response: `"status":"PENDING","localStatus":"CANCELLED","cancelReviewStatus":"PENDING_REVIEW"}`, wantStatus: StatusPending, source: "CANCELLED", cancelling: true},
		{name: "cancelled review denied", response: `"status":"CANCELLED","localStatus":"CANCELLED","cancelReviewStatus":"REJECTED"}`, wantStatus: StatusUnknown, source: "CANCELLED"},
		{name: "cancel pending", response: `"status":"PENDING","localStatus":"CANCEL_PENDING","cancelReviewStatus":"PENDING"}`, wantStatus: StatusPending, source: "CANCEL_PENDING", cancelling: true},
		{name: "completed", response: `"status":"COMPLETED","localStatus":"COMPLETED","downloadable":true}`, wantStatus: StatusCompleted, source: "COMPLETED", downloadable: true},
		{name: "reversal pending", response: `"status":"COMPLETED","localStatus":"COMPLETED","downloadable":true,"reversal":{"status":"PENDING"}}`, wantStatus: StatusCompleted, source: "COMPLETED", downloadable: true},
		{name: "red flushed", response: `"status":"RED_FLUSHED","downloadable":true}`, wantStatus: StatusCompleted, source: "RED_FLUSHED", redFlushed: true},
		{name: "confirmed reversal", response: `"status":"COMPLETED","localStatus":"COMPLETED","downloadable":true,"reversal":{"status":"COMPLETED"}}`, wantStatus: StatusCompleted, source: "COMPLETED", redFlushed: true},
		{name: "unknown provider state", response: `"status":"NEW_STATE","downloadable":true}`, wantStatus: StatusUnknown, source: "NEW_STATE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
				requireOpenV1Auth(t, request)
				if request.Method != http.MethodGet || request.URL.Path != testOpenV1Path || request.Body != nil {
					t.Fatal("OpenAPI v1 sync must use a GET by trade number")
				}
				return testResponse(200, "application/json", testOpenV1Header+tc.response), nil
			}))
			snapshot, err := client.SyncInvoice(context.Background(), testOpenV1Base, testAPIKey, testOrderID)
			if err != nil || snapshot.Status != tc.wantStatus || snapshot.SourceStatus != tc.source || snapshot.UpdatedAt != 0 ||
				snapshot.Downloadable != tc.downloadable || snapshot.CancelPending != tc.cancelling ||
				(snapshot.RedFlushStatus == RedFlushStatusCompleted) != tc.redFlushed {
				t.Fatalf("unexpected status mapping: %+v, %v", snapshot, err)
			}
		})
	}
	for _, tc := range []struct {
		name, getResponse, status, reviewStatus string
		getStatus                               int
		pending                                 bool
	}{
		{name: "pending", getResponse: testOpenV1Pending, getStatus: 200, status: StatusPending, reviewStatus: "PENDING", pending: true},
		{name: "cancelled", getResponse: testOpenV1Cancelled, getStatus: 200, status: StatusCancelled},
		{name: "GET failed", getResponse: `{"code":"SERVICE_BUSY"}`, getStatus: 503, status: StatusPending, reviewStatus: "PENDING", pending: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
				requireOpenV1Auth(t, request)
				calls = append(calls, request.Method+" "+request.URL.Path)
				if request.Method == http.MethodPost {
					encoded, err := io.ReadAll(request.Body)
					if err != nil || string(encoded) != `{"reason":"重复申请"}` {
						t.Fatalf("unexpected cancellation reason: %s, %v", encoded, err)
					}
					return testResponse(200, "application/json", `{"id":"record_1","queued":true,"localStatus":"CANCELLED","reviewStatus":"PENDING","reviewNote":"`+testAPIKey+`"}`), nil
				}
				return testResponse(tc.getStatus, "application/json", tc.getResponse), nil
			}))
			snapshot, err := client.CancelInvoiceWithReason(context.Background(), testOpenV1Base, testAPIKey, testOrderID, "重复申请")
			if err != nil || snapshot.Status != tc.status || snapshot.CancelPending != tc.pending ||
				snapshot.CancelReviewStatus != tc.reviewStatus || strings.Contains(string(snapshot.RawJSON), testAPIKey) ||
				!reflect.DeepEqual(calls, []string{"POST " + testOpenV1Path + "/cancel", "GET " + testOpenV1Path}) {
				t.Fatalf("unexpected cancellation: %+v, %v, %v", snapshot, err, calls)
			}
		})
	}
}

func TestOpenV1CancellationAcknowledgementDuringBackoff(t *testing.T) {
	for _, tc := range []struct {
		name, review string
		getStatus    int
		wantPending  bool
	}{
		{name: "pending but not queued", review: "PENDING", getStatus: http.StatusTooManyRequests, wantPending: true},
		{name: "rejected but not queued", review: "REJECTED", getStatus: http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
				requireOpenV1Auth(t, request)
				calls++
				if request.Method == http.MethodPost {
					return testResponse(200, "application/json", `{"id":"record_1","queued":false,"localStatus":"CANCELLED","reviewStatus":"`+
						tc.review+`","reviewNote":"confirmed review note"}`), nil
				}
				response := testResponse(tc.getStatus, "application/json", `{"code":"SERVICE_BUSY"}`)
				response.Header.Set("Retry-After", "65")
				return response, nil
			}))
			ctx := context.Background()
			snapshot, err := client.CancelInvoice(ctx, testOpenV1Base, testAPIKey, testOrderID)
			if err != nil || snapshot.Status != StatusPending || snapshot.CancelPending != tc.wantPending ||
				snapshot.CancelReviewStatus != tc.review || snapshot.CancelReviewNote != "confirmed review note" ||
				snapshot.Refunded || snapshot.Request.Amount != "" {
				t.Fatalf("known acknowledgement was lost or affected funds: %+v, %v", snapshot, err)
			}
			_, err = client.GetOptions(ctx, testOpenV1Base, testAPIKey)
			var retry *UpstreamError
			if calls != 2 || !errors.As(err, &retry) || retry.StatusCode != http.StatusTooManyRequests ||
				retry.Code != "LOCAL_RATE_LIMITED" || !retryAfterWithin(retry, 65) {
				t.Fatalf("GET backoff did not survive cancellation acknowledgement: %d calls, %+v", calls, retry)
			}
		})
	}
}

func TestOpenV1InvoiceNotFoundRequiresTypedLookup(t *testing.T) {
	for _, tc := range []struct {
		name, baseURL, body string
		status              int
		create, wantAbsent  bool
	}{
		{name: "authenticated lookup", baseURL: testOpenV1Base, status: 404, body: `{"code":"NOT_FOUND"}`, wantAbsent: true},
		{name: "untyped lookup", baseURL: testOpenV1Base, status: 404, body: `<html>not found</html>`},
		{name: "different error code", baseURL: testOpenV1Base, status: 404, body: `{"code":"PRODUCT_NOT_FOUND"}`},
		{name: "different HTTP status", baseURL: testOpenV1Base, status: 403, body: `{"code":"NOT_FOUND"}`},
		{name: "create response", baseURL: testOpenV1Base, status: 404, body: `{"code":"NOT_FOUND"}`, create: true},
		{name: "legacy lookup", baseURL: testBaseURL, status: 404, body: `{"error":{"code":"NOT_FOUND"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
				if tc.baseURL == testOpenV1Base {
					requireOpenV1Auth(t, request)
				}
				return testResponse(tc.status, "application/json", tc.body), nil
			}))
			ctx := context.Background()
			var err error
			if tc.create {
				_, err = client.CreateInvoice(ctx, tc.baseURL, testAPIKey, CreateInvoiceRequest{
					OrderID: testOrderID, InvoiceOptionID: testOpenV1ProductID, Amount: "1", Item: "技术服务费",
				})
			} else {
				_, err = client.GetInvoice(ctx, tc.baseURL, testAPIKey, testOrderID)
			}
			var upstream *UpstreamError
			if !errors.As(err, &upstream) || upstream.StatusCode != tc.status || upstream.IsOpenV1InvoiceNotFound() != tc.wantAbsent {
				t.Fatalf("wrong typed absence: %+v, %v", upstream, err)
			}
		})
	}
}

func TestOpenV1ErrorsAndRequestLimits(t *testing.T) {
	for _, tc := range []struct {
		status   int
		code     string
		definite bool
	}{
		{http.StatusConflict, "INSUFFICIENT_AVAILABLE_QUOTA", true},
		{http.StatusConflict, "IDEMPOTENCY_CONFLICT", false},
		{http.StatusConflict, testAPIKey, false},
		{http.StatusUnprocessableEntity, "CONFIG_VERSION_INACTIVE", true},
		{http.StatusTooManyRequests, "RATE_LIMITED", false},
		{http.StatusServiceUnavailable, "INSUFFICIENT_AVAILABLE_QUOTA", false},
	} {
		client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
			response := testResponse(tc.status, "application/json", `{"code":"`+tc.code+`","traceId":"trace-id_1","message":"`+testAPIKey+`"}`)
			response.Header.Set("Retry-After", "12")
			return response, nil
		}))
		_, err := client.CreateInvoice(context.Background(), testOpenV1Base, testAPIKey, CreateInvoiceRequest{
			OrderID: testOrderID, InvoiceOptionID: "product_1", Amount: "0.01", Item: "技术服务费",
		})
		var upstreamErr *UpstreamError
		wantCode := tc.code
		if wantCode == testAPIKey {
			wantCode = ""
		}
		if !errors.As(err, &upstreamErr) || upstreamErr.Code != wantCode || upstreamErr.IsDefiniteRejection() != tc.definite ||
			upstreamErr.RequestID != "trace-id_1" || upstreamErr.RetryAfter != "12" || strings.Contains(err.Error(), testAPIKey) {
			t.Fatalf("unexpected v1 error for %d: %+v", tc.status, upstreamErr)
		}
	}
	ctx := context.Background()
	client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected network request: %s %s", request.Method, request.URL.Path)
		return nil, nil
	}))
	for _, amount := range []string{"-0.01", "0.001", "0", "1e5", "90071992547409.92", "92233720368547758.08"} {
		if _, err := client.CreateInvoice(ctx, testOpenV1Base, testAPIKey, CreateInvoiceRequest{
			OrderID: testOrderID, InvoiceOptionID: "product_1", Amount: amount, Item: "技术服务费",
		}); err == nil {
			t.Fatalf("invalid amount accepted: %s", amount)
		}
	}
	if cents, valid := openV1AmountCent("90071992547409.91"); !valid || cents != MaxOpenV1AmountCent {
		t.Fatalf("maximum safe JSON integer amount did not round trip: %d, %v", cents, valid)
	}
	if _, err := newRequest(ctx, http.MethodPost, testOpenV1Base, testAPIKey, "/invoices", "application/json", strings.Repeat("a", maxOpenV1RequestBytes-2)); err != nil {
		t.Fatalf("request at the 16 KiB cap rejected: %v", err)
	}
	if _, err := client.CreateInvoice(ctx, testOpenV1Base, testAPIKey, CreateInvoiceRequest{
		OrderID: testOrderID, InvoiceOptionID: "product_1", Amount: "1", Item: "技术服务费", Remark: strings.Repeat("a", maxOpenV1RequestBytes),
	}); err == nil {
		t.Fatal("oversized request accepted")
	}
	get, getErr := client.GetWebhook(ctx, testOpenV1Base, testAPIKey)
	save, saveErr := client.SaveWebhook(ctx, testOpenV1Base, testAPIKey, SaveWebhookRequest{Enabled: true})
	test, testErr := client.TestWebhook(ctx, testOpenV1Base, testAPIKey)
	if get != nil || save != nil || test != nil || !errors.Is(getErr, ErrWebhookUnsupported) ||
		!errors.Is(saveErr, ErrWebhookUnsupported) || !errors.Is(testErr, ErrWebhookUnsupported) {
		t.Fatalf("unexpected v1 webhook behavior: %v, %v, %v", getErr, saveErr, testErr)
	}
}

func TestOpenV1Download(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, body string
		redirect                string
		tooLarge                bool
		wantError               bool
	}{
		{name: "pdf", contentType: "application/pdf", body: "%PDF-1.4\n%%EOF"},
		{name: "png", contentType: "image/png", body: "\x89PNG\r\n\x1a\n"},
		{name: "wrong MIME", contentType: "application/pdf", body: "<html>error</html>", wantError: true},
		{name: "large", contentType: "application/pdf", body: "%PDF-1.4\n%%EOF", tooLarge: true, wantError: true},
		{name: "same origin redirect", redirect: "/attachment", wantError: true},
		{name: "other origin redirect", redirect: "https://cdn.example.com/file", wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
				requireOpenV1Auth(t, request)
				if request.Method != http.MethodGet || request.URL.Path != testOpenV1Path+"/download" {
					t.Fatal("download followed a redirect or used the wrong endpoint")
				}
				if tc.redirect != "" {
					response := testResponse(302, "text/plain", "")
					response.Header.Set("Location", tc.redirect)
					return response, nil
				}
				response := testResponse(200, tc.contentType, tc.body)
				if tc.tooLarge {
					response.ContentLength = 20*1024*1024 + 1
				}
				return response, nil
			}))
			result, err := client.DownloadInvoice(context.Background(), testOpenV1Base, testAPIKey, testOrderID, "original")
			if (err != nil) != tc.wantError || err == nil && (result.ContentType != tc.contentType || string(result.Data) != tc.body) {
				t.Fatalf("unexpected download: %+v, %v", result, err)
			}
		})
	}
}

func TestOpenV1Limiter(t *testing.T) {
	for _, tc := range []struct {
		name      string
		count     int
		operation openV1Operation
	}{
		{name: "total", count: 120},
		{name: "write", count: 20, operation: openV1Mutation},
		{name: "download", count: 10, operation: openV1Download},
		{name: "products", count: 30, operation: openV1Products},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var limiter openV1Limiter
			now := time.Now()
			for range tc.count {
				release, err := limiter.acquireLocked(now, tc.operation)
				if err != nil {
					t.Fatal(err)
				}
				release()
			}
			_, err := limiter.acquireLocked(now.Add(2*time.Second), tc.operation)
			var rateErr *UpstreamError
			if !errors.As(err, &rateErr) || rateErr.StatusCode != http.StatusTooManyRequests || rateErr.RetryAfter != "58" || !rateErr.IsDefiniteRejection() {
				t.Fatalf("expected local rate limit: %+v", rateErr)
			}
			release, err := limiter.acquireLocked(now.Add(time.Minute), tc.operation)
			if err != nil {
				t.Fatalf("limit remained after request expired: %v", err)
			}
			release()
		})
	}
	var limiter openV1Limiter
	download, err := limiter.acquire(openV1Download)
	if err != nil {
		t.Fatal(err)
	}
	defer download()
	if _, err := limiter.acquire(openV1Download); err == nil {
		t.Fatal("accepted a second concurrent download")
	}
	for range 3 {
		release, err := limiter.acquire(openV1Read)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}
	if _, err := limiter.acquire(openV1Read); err == nil {
		t.Fatal("accepted a fifth concurrent request")
	}
}

func TestOpenV1LimiterHonorsRetryAfterOnDownloadAndOtherOperations(t *testing.T) {
	calls := 0
	client := newClient(roundTripFunc(func(request *http.Request) (*http.Response, error) {
		calls++
		if calls > 1 {
			t.Fatalf("backoff was bypassed by %s %s", request.Method, request.URL.Path)
		}
		response := testResponse(http.StatusServiceUnavailable, "application/json", `{"code":"SERVICE_BUSY"}`)
		response.Header.Set("Retry-After", "90")
		return response, nil
	}))
	ctx := context.Background()
	_, err := client.DownloadInvoice(ctx, testOpenV1Base, testAPIKey, testOrderID, "original")
	var upstream *UpstreamError
	if !errors.As(err, &upstream) || upstream.StatusCode != http.StatusServiceUnavailable || upstream.RetryAfter != "90" {
		t.Fatalf("download did not propagate the upstream Retry-After: %+v, %v", upstream, err)
	}
	for _, call := range []func() error{
		func() error {
			_, err := client.GetBalance(ctx, testOpenV1Base, testAPIKey)
			return err
		},
		func() error {
			_, err := client.GetOptions(ctx, testOpenV1Base, testAPIKey)
			return err
		},
		func() error {
			_, err := client.SyncInvoice(ctx, testOpenV1Base, testAPIKey, testOrderID)
			return err
		},
		func() error {
			_, err := client.CreateInvoice(ctx, testOpenV1Base, testAPIKey, CreateInvoiceRequest{
				OrderID: testOrderID, InvoiceOptionID: testOpenV1ProductID, Amount: "1", Item: "技术服务费",
			})
			return err
		},
		func() error {
			_, err := client.CancelInvoice(ctx, testOpenV1Base, testAPIKey, testOrderID)
			return err
		},
		func() error {
			_, err := client.DownloadInvoice(ctx, testOpenV1Base, testAPIKey, testOrderID, "original")
			return err
		},
	} {
		if err := call(); !errors.As(err, &upstream) || upstream.Code != "LOCAL_RATE_LIMITED" ||
			!retryAfterWithin(upstream, 90) || !upstream.IsDefiniteRejection() {
			t.Fatalf("backoff not enforced for operation: %+v, %v", upstream, err)
		}
	}
}

func retryAfterWithin(upstream *UpstreamError, limit int) bool {
	seconds, err := strconv.Atoi(upstream.RetryAfter)
	return err == nil && seconds > 0 && seconds <= limit
}

func TestOpenV1LimiterOverlappingProviderBackoff(t *testing.T) {
	now := time.Date(2026, 12, 5, 1, 0, 0, 0, time.UTC)
	var limiter openV1Limiter
	limiter.observeProviderError(&UpstreamError{
		StatusCode: http.StatusTooManyRequests, RetryAfter: now.Add(time.Minute).Format(http.TimeFormat),
	}, now)
	limiter.observeProviderError(&UpstreamError{StatusCode: http.StatusServiceUnavailable}, now.Add(time.Second))
	_, err := limiter.acquireLocked(now.Add(5*time.Second), openV1Read)
	var retry *UpstreamError
	if !errors.As(err, &retry) || retry.RetryAfter != "55" {
		t.Fatalf("current provider backoff was shortened: %+v, %v", retry, err)
	}
	release, err := limiter.acquireLocked(now.Add(time.Minute), openV1Read)
	if err != nil {
		t.Fatalf("backoff remained after retry time: %v", err)
	}
	release()
}
