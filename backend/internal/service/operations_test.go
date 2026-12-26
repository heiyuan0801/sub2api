//go:build unit

package service

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"

	"github.com/stretchr/testify/require"
)

func TestOperationsEasyPayCheckout(t *testing.T) {
	sel := &payment.InstanceSelection{ProviderKey: payment.TypeEasyPay, PaymentMode: "popup"}
	p := &payment.CreatePaymentResponse{PayURL: "https://pay.example.test/order/123"}
	checkout := func(mobile bool) *CreateOrderResponse {
		return buildCreateOrderResponse(&dbent.PaymentOrder{}, CreateOrderRequest{IsMobile: mobile, PaymentType: "custom"}, 1, sel, p, "")
	}
	require.Equal(t, p.PayURL, checkout(false).QRCode)
	require.Equal(t, "qrcode", checkout(false).PaymentMode)
	require.Equal(t, "popup", checkout(true).PaymentMode)
	require.Empty(t, checkout(true).QRCode)
	p.QRCode = "weixin://native/42"
	require.Equal(t, p.QRCode, checkout(false).QRCode)
	p.QRCode = ""
	p.PayURL = "javascript:void(0)"
	require.Empty(t, checkout(false).QRCode)
}

func TestOperationsCryptoProof(t *testing.T) {
	ctx := t.Context()
	client := newPaymentOrderLifecycleTestClient(t)
	tx := strings.Repeat("ab", 32)
	require.Empty(t, normalizeChainTx("made-up"))
	require.Equal(t, tx, normalizeChainTx("0x"+strings.ToUpper(tx)))
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Exec(`CREATE TABLE bepusdt_receipts(order_id INTEGER PRIMARY KEY,tx_id TEXT NOT NULL UNIQUE)`)
	require.NoError(t, err)
	op := NewOperationsService(db, nil, nil)
	svc := &PaymentService{entClient: client, operations: op}
	const trade = "sub2_proof_123"
	user, err := client.User.Create().SetEmail("demo@test.invalid").SetPasswordHash("hash").SetUsername("demo").Save(ctx)
	require.NoError(t, err)
	o, err := client.PaymentOrder.Create().SetUserID(user.ID).SetUserEmail("demo@test.invalid").SetUserName("demo").SetAmount(2).SetPayAmount(2).SetRechargeCode("tx_check").SetOutTradeNo(trade).SetPaymentType(payment.TypeBEpusdt).SetPaymentTradeNo("test").SetOrderType(payment.OrderTypeBalance).SetStatus(OrderStatusCompleted).SetExpiresAt(time.Now().Add(time.Hour)).SetClientIP("127.0.0.1").SetSrcHost("example.test").Save(ctx)
	require.NoError(t, err)
	_, err = svc.CheckCryptoReceipt(ctx, user.ID+1, trade, tx)
	require.Error(t, err)
	check := func(hash, state string) {
		result, e := svc.CheckCryptoReceipt(ctx, user.ID, trade, hash)
		require.NoError(t, e)
		require.Equal(t, state, result)
	}
	check(tx, "credited")
	require.NoError(t, op.recordReceipt(ctx, o.ID, tx))
	require.NoError(t, op.recordReceipt(ctx, o.ID, tx))
	require.Error(t, op.recordReceipt(ctx, o.ID+1, tx))
	require.Error(t, op.recordReceipt(ctx, o.ID, strings.Repeat("f", 64)))
	check(tx, "matched")
	check(strings.Repeat("f", 64), "mismatch")
}

func TestOperationsEmptyTurn(t *testing.T) {
	for _, body := range []string{
		`{"status":"completed","output":[],"usage":{"input_tokens":41}}`,
		`{"object":"chat.completion","choices":[{"message":{"role":"assistant","content":"  "},"finish_reason":"stop"}]}`,
	} {
		require.True(t, emptyBufferedTurn([]byte(body)), body)
	}
	for _, body := range []string{
		`{"status":"completed","output":[],"usage":{"output_tokens":1}}`,
		`{"object":"chat.completion","choices":[],"usage":{"completion_tokens":1}}`,
		`{"status":"completed","output":[{"type":"function_call"}]}`,
		`{"status":"completed","output":[{"type":"reasoning"}]}`,
		`{"status":"incomplete","output":[]}`,
		`{"status":"completed","output":[],"output_text":"ok"}`,
		`{"object":"chat.completion","choices":[{"message":{"content":null,"tool_calls":[{}]},"finish_reason":"stop"}]}`,
		`{"object":"chat.completion","choices":[{"message":{"refusal":"declined"},"finish_reason":"stop"}]}`,
		`{"object":"chat.completion","choices":[{"message":{"content":null},"finish_reason":"length"}]}`,
	} {
		require.False(t, emptyBufferedTurn([]byte(body)), body)
	}
}

type operationsAccounts struct {
	AccountRepository
	trip int
}

func (r *operationsAccounts) SetOverloaded(_ context.Context, _ int64, _ time.Time) error {
	r.trip++
	return nil
}

type operationsSettings struct{ SettingRepository }

func (operationsSettings) GetValue(context.Context, string) (string, error) {
	return `{"pricing":"warn","groups":{"3":"block"},"breakers":{"1":true}}`, nil
}

type operationsTestCache map[string]int

func (c operationsTestCache) CountFailure(_ context.Context, id string) (int, error) {
	c[id]++
	return c[id], nil
}
func (c operationsTestCache) Claim(_ context.Context, key string, _ time.Duration) (bool, error) {
	c[key]++
	return c[key] == 1, nil
}
func (c operationsTestCache) Exists(_ context.Context, key string) (bool, error) {
	return c[key] > 0, nil
}

func TestOperationsScopedFailures(t *testing.T) {
	rc := operationsTestCache{}
	ctx := t.Context()
	op := NewOperationsService(nil, rc, operationsSettings{})
	billing := &BillingCacheService{operations: op}
	id := int64(3)
	require.Equal(t, "block", billing.PricingGuard(ctx, &id))
	require.Equal(t, "warn", billing.PricingGuard(ctx, nil))
	repo := &operationsAccounts{}
	rl := RateLimitService{operations: op, accountRepo: repo}
	a := &Account{ID: 1, Platform: PlatformOpenAI}
	require.False(t, rl.tripTransientBreaker(ctx, a, 429))
	for i := 1; i <= 4; i++ {
		require.Equal(t, i == 3, rl.tripTransientBreaker(ctx, a, 503))
		require.False(t, rl.tripTransientBreaker(ctx, &Account{ID: 2}, 503))
	}
	require.Equal(t, 1, repo.trip)
	gw := OpenAIGatewayService{billingCacheService: billing}
	body := []byte(`{"model":"alpha","messages":[{"content":[{"type":"image_url","image_url":"example"}]}]}`)
	p := gw.modalityProbe(a, body)
	require.False(t, p.skip(ctx))
	require.False(t, p.rejected(ctx, 400, "unsupported image size"))
	require.False(t, p.rejected(ctx, 400, "model does not support audio input"))
	require.True(t, p.rejected(ctx, 400, "Model does not support image input"))
	require.True(t, p.skip(ctx))
	require.False(t, gw.modalityProbe(a, []byte(`{"model":"alpha","messages":[{"content":"image_url"}]}`)).skip(ctx))
	require.False(t, gw.modalityProbe(&Account{ID: 3, Platform: PlatformOpenAI}, body).skip(ctx))
	clear(rc)
	require.False(t, p.skip(ctx))
}
