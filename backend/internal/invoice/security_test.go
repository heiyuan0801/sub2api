package invoice

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNormalizeInvoiceBaseURL(t *testing.T) {
	for _, test := range []struct{ raw, origin string }{
		{"https://Invoice.Example.com:443/api/v1/", "https://invoice.example.com"},
		{" https://Invoice.Example.com.:8443/ ", "https://invoice.example.com:8443"},
		{"https://[2606:4700:4700::1111]/api/v1", "https://[2606:4700:4700::1111]"},
		{"http://invoice.example.com", ""},
		{"https://invoice.example.com/api/v1/open/v1", "https://invoice.example.com/api/v1/open/v1"},
		{"https://Invoice.Example.com:443/api/v1/open/v1/", "https://invoice.example.com/api/v1/open/v1"},
		{"https://invoice.example.com/api/v1/open/v1//", ""},
		{"https://invoice.example.com/api/v1/open/%76%31", ""},
		{"https://invoice.example.com/api/v1/open/v1/invoices", ""},
		{"https://invoice.example.com/api/v1/open/v1?other=host", ""},
		{"https://invoice.example.com/api/v1?", ""},
		{"https://invoice.example.com#", ""},
		{"https://login:password@invoice.example.com", ""},
		{"https://invoice.example.com:0", ""},
		{"https://invoice.example.com:", ""},
		{"https://local.localhost.", ""},
		{"https://metadata.google.internal", ""},
		{"https://10.0.0.1", ""},
		{"https://100.100.100.200", ""},
		{"https://169.254.169.254", ""},
		{"https://[::ffff:127.0.0.1]", ""},
		{"https://[64:ff9b::a00:1]", ""},
	} {
		origin, err := NormalizeBaseURL(test.raw)
		if origin != test.origin || (err != nil) != (test.origin == "") {
			t.Errorf("NormalizeBaseURL(%q) = %q, %v, want %q", test.raw, origin, err, test.origin)
		}
	}
}

func TestPublicDialPinsNumericAddresses(t *testing.T) {
	publicIPv4 := netip.MustParseAddr("93.184.216.34")
	publicIPv6 := netip.MustParseAddr("2606:4700:4700::1111")
	blocked := netip.MustParseAddr("10.10.0.1")
	for _, test := range []struct {
		name string
		ips  []netip.Addr
		want string
	}{
		{name: "pin public lookup", ips: []netip.Addr{publicIPv6, publicIPv4}, want: "[2606:4700:4700::1111]:443,93.184.216.34:443"},
		{name: "refuse mixed lookup", ips: []netip.Addr{publicIPv4, blocked}},
		{name: "refuse nonpublic lookup", ips: []netip.Addr{blocked}},
		{name: "refuse empty lookup"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var dialAddresses []string
			var lookups int
			dial := publicDialContext(func(ctx context.Context, network, host string) ([]netip.Addr, error) {
				lookups++
				if network != "ip" || host != "invoice.example.com" {
					t.Fatalf("unexpected resolution for %q %q", network, host)
				}
				return test.ips, nil
			}, func(ctx context.Context, network, addr string) (net.Conn, error) {
				dialAddresses = append(dialAddresses, addr)
				return nil, errors.New("no network expected in test")
			})
			_, err := dial(context.Background(), "tcp", "invoice.example.com:443")
			if err == nil || lookups != 1 || strings.Join(dialAddresses, ",") != test.want {
				t.Fatalf("dials %v, lookups %d, error %v", dialAddresses, lookups, err)
			}
		})
	}
}

func TestDownloadRedirectBlocksUnsafeTargets(t *testing.T) {
	for _, target := range []string{"http://cdn.example.com/file", "https://127.0.0.1/file", "https://cdn.example.com:443@invoice.example.com/file"} {
		calls := 0
		client := newClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			response := testResponse(http.StatusFound, "", "")
			response.Header.Set("Location", target)
			return response, nil
		}))
		_, err := client.DownloadInvoice(context.Background(), testBaseURL, testAPIKey, testOrderID, "original")
		if err == nil || calls != 1 {
			t.Errorf("download followed unsafe redirect %q, calls %d, err %v", target, calls, err)
		}
	}
}

func signedWebhookHeaders(stamp time.Time, secret string, body []byte) http.Header {
	stampValue := strconv.FormatInt(stamp.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(stampValue + "."))
	_, _ = mac.Write(body)
	headers := make(http.Header)
	headers.Set(HeaderWebhookID, "event-1")
	headers.Set(HeaderWebhookEvent, EventInvoiceUpdated)
	headers.Set(HeaderWebhookTimestamp, stampValue)
	headers.Set(HeaderWebhookSignature, "sha256="+hex.EncodeToString(mac.Sum(nil)))
	return headers
}

func TestVerifyInvoiceWebhook(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	const secret = "test-webhook-secret"
	body := []byte("{\n  \"id\": \"event-1\", \"type\": \"invoice.updated\", \"sequence\": 10, \"data\": {}\n}")
	for _, delay := range []time.Duration{-webhookWindow, 0, webhookWindow} {
		event, err := VerifyWebhook(signedWebhookHeaders(now.Add(delay), secret, body), body, secret, now)
		if err != nil || event.Sequence != 10 || event.Type != EventInvoiceUpdated {
			t.Fatalf("valid signed webhook at offset %s rejected: %+v %v", delay, event, err)
		}
	}
	for _, test := range []struct {
		name   string
		change func(http.Header) []byte
	}{
		{"changed signed JSON whitespace", func(h http.Header) []byte { return append(append([]byte{}, body...), ' ') }},
		{"ID mismatch", func(h http.Header) []byte { h.Set(HeaderWebhookID, "a-different-event"); return body }},
		{"event mismatch", func(h http.Header) []byte { h.Set(HeaderWebhookEvent, EventWebhookTest); return body }},
		{"duplicate signature", func(h http.Header) []byte { h.Add(HeaderWebhookSignature, "duplicate"); return body }},
		{"missing timestamp", func(h http.Header) []byte { h.Del(HeaderWebhookTimestamp); return body }},
		{"body limit", func(h http.Header) []byte { return make([]byte, MaxWebhookBodyBytes+1) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			headers := signedWebhookHeaders(now, secret, body)
			if _, err := VerifyWebhook(headers, test.change(headers), secret, now); err == nil {
				t.Fatal("accepted invalid webhook")
			}
		})
	}
	for _, delay := range []time.Duration{-webhookWindow - time.Second, webhookWindow + time.Second} {
		if _, err := VerifyWebhook(signedWebhookHeaders(now.Add(delay), secret, body), body, secret, now); err == nil {
			t.Fatalf("accepted timestamp outside the replay window: %s", delay)
		}
	}
	testEvent := []byte(`{"id":"event-1","type":"webhook.test","sequence":0,"data":{}}`)
	headers := signedWebhookHeaders(now, secret, testEvent)
	headers.Set(HeaderWebhookEvent, EventWebhookTest)
	if event, err := VerifyWebhook(headers, testEvent, secret, now); err != nil || event.Type != EventWebhookTest {
		t.Fatalf("test webhook rejected: %+v %v", event, err)
	}
}
