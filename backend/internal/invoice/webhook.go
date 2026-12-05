package invoice

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	MaxWebhookBodyBytes = 1 << 20
	webhookWindow       = 300 * time.Second

	HeaderWebhookID        = "X-Webhook-Id"
	HeaderWebhookEvent     = "X-Webhook-Event"
	HeaderWebhookTimestamp = "X-Webhook-Timestamp"
	HeaderWebhookSignature = "X-Webhook-Signature"

	EventWebhookTest     = "webhook.test"
	EventInvoiceAccepted = "invoice.accepted"
	EventInvoiceUpdated  = "invoice.updated"
)

type WebhookEvent struct {
	ID        string          `json:"id"`
	Sequence  int64           `json:"sequence"`
	Type      string          `json:"type"`
	CreatedAt int64           `json:"created_at"`
	Data      json.RawMessage `json:"data"`
}

// VerifyWebhook checks the raw payload signature before decoding the Banknote Hub event.
func VerifyWebhook(headers http.Header, rawBody []byte, secret string, now time.Time) (*WebhookEvent, error) {
	if len(rawBody) == 0 || len(rawBody) > MaxWebhookBodyBytes {
		return nil, errors.New("invalid invoice webhook body length")
	}
	if secret == "" {
		return nil, errors.New("invoice webhook secret is required")
	}
	for _, name := range []string{HeaderWebhookID, HeaderWebhookEvent, HeaderWebhookTimestamp, HeaderWebhookSignature} {
		if values := headers.Values(name); len(values) != 1 || values[0] == "" {
			return nil, errors.New("missing or duplicate invoice webhook header")
		}
	}
	stamp := headers.Get(HeaderWebhookTimestamp)
	if strings.IndexFunc(stamp, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return nil, errors.New("invalid invoice webhook timestamp")
	}
	timestamp, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || timestamp < now.Add(-webhookWindow).Unix() || timestamp > now.Add(webhookWindow).Unix() {
		return nil, errors.New("invoice webhook timestamp outside allowed window")
	}

	const prefix = "sha256="
	rawSignature, ok := strings.CutPrefix(headers.Get(HeaderWebhookSignature), prefix)
	if !ok || len(rawSignature) != sha256.Size*2 {
		return nil, errors.New("invalid invoice webhook signature")
	}
	signature, err := hex.DecodeString(rawSignature)
	if err != nil {
		return nil, errors.New("invalid invoice webhook signature")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(stamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(rawBody)
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return nil, errors.New("invalid invoice webhook signature")
	}

	var event WebhookEvent
	if json.Unmarshal(rawBody, &event) != nil {
		return nil, errors.New("invalid invoice webhook payload")
	}
	if event.ID != headers.Get(HeaderWebhookID) || event.Type != headers.Get(HeaderWebhookEvent) {
		return nil, errors.New("invoice webhook header and payload do not match")
	}
	switch event.Type {
	case EventInvoiceAccepted, EventInvoiceUpdated:
		if event.Sequence < 1 {
			return nil, errors.New("invalid invoice webhook sequence")
		}
	}
	return &event, nil
}
