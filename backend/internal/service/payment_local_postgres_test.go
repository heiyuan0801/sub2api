//go:build integration

package service_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	cp "github.com/Wei-Shaw/sub2api/internal/cryptopay"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestLocalUSDTPostgres(t *testing.T) {
	dsn := os.Getenv("SUB2API_LOCAL_USDT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable sub2api_local_usdt_test database")
	}
	ctx := t.Context()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var dbname string
	require.NoError(t, db.QueryRow("select current_database()").Scan(&dbname))
	require.Equal(t, "sub2api_local_usdt_test", dbname)
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	settings := repository.NewSettingRepository(client)
	for k, v := range map[string]string{service.SettingPaymentEnabled: "true", service.SettingMaxPendingOrders: "20", service.SettingBalanceRechargeMult: "1"} {
		require.NoError(t, settings.Set(ctx, k, v))
	}
	var uid int64
	require.NoError(t, db.QueryRow(`INSERT INTO users(email,password_hash,balance) VALUES('local-usdt@example.test','x',0) RETURNING id`).Scan(&uid))
	cfg := new(config.Config)
	cfg.Totp.EncryptionKey = strings.Repeat("ab", 32)
	secrets, err := repository.NewAESEncryptor(cfg)
	require.NoError(t, err)
	repo := repository.NewUserRepository(client, db)
	redeem := service.NewRedeemService(repository.NewRedeemCodeRepository(client), repo, nil, nil, nil, client, nil, nil)
	configSvc := service.NewPaymentConfigService(client, settings, make([]byte, 32))
	groups := repository.NewGroupRepository(client, db)
	subs := service.NewSubscriptionService(groups, repository.NewUserSubscriptionRepository(client), nil, client, cfg)
	defer subs.Stop()
	newSvc := func() *service.PaymentService {
		return service.NewPaymentService(client, payment.NewRegistry(), nil, redeem, subs, configSvc, repo, groups, nil)
	}
	svc := newSvc()
	batch := cp.CheckoutBatch{Head: 100, Through: 95}
	var rpcErr error
	reader := func(_ context.Context, _ int64, _ time.Time, _ map[int64]bool) (cp.CheckoutBatch, error) {
		return batch, rpcErr
	}
	poll := svc.TestLocalListener(db, secrets, reader)
	chain := service.LocalUSDTSettings{Chain: "polygon", Address: "0x1111111111111111111111111111111111111111", Endpoint: "https://rpc.example.com/v2/mocksecret", Enabled: true}
	rpcErr = fmt.Errorf("node unavailable")
	require.Error(t, svc.SaveLocalUSDT(ctx, uid, chain))
	limits := &service.MethodLimitsResponse{Methods: make(map[string]service.MethodLimits)}
	svc.AddLocalUSDTMethod(ctx, limits)
	require.Empty(t, limits.Methods)
	rpcErr = nil
	require.NoError(t, svc.SaveLocalUSDT(ctx, uid, chain))
	require.Error(t, svc.SaveLocalUSDT(ctx, uid, chain))
	r, err := svc.LocalUSDTReport(ctx)
	require.NoError(t, err)
	data, _ := json.Marshal(r)
	require.NotContains(t, string(data), "mocksecret")
	var stored string
	require.NoError(t, db.QueryRow(`SELECT node_secret FROM bepusdt_local_networks WHERE chain='polygon'`).Scan(&stored))
	require.NotContains(t, stored, "mocksecret")
	svc.AddLocalUSDTMethod(ctx, limits)
	require.Equal(t, []string{"polygon"}, limits.Methods[payment.TypeBEpusdtLocal].Networks)
	req := service.CreateOrderRequest{UserID: uid, PaymentType: payment.TypeBEpusdtLocal, Amount: 2.25, USDTChain: "ethereum"}
	_, err = svc.CreateOrder(ctx, req)
	require.Error(t, err)
	req.USDTChain = "polygon"
	var wg sync.WaitGroup
	orders := make([]*service.CreateOrderResponse, 8)
	errs := make([]error, len(orders))
	for i := range orders {
		wg.Add(1)
		go func() { defer wg.Done(); orders[i], errs[i] = svc.CreateOrder(ctx, req) }()
	}
	wg.Wait()
	seen := map[string]bool{}
	amounts := make([]int64, len(orders))
	for i, o := range orders {
		require.NoError(t, errs[i])
		require.NotNil(t, o.USDTInvoice)
		require.Equal(t, "USD", o.Currency)
		require.Equal(t, chain.Address, o.QRCode)
		require.Empty(t, o.PayURL)
		require.False(t, seen[o.USDTInvoice.Amount])
		seen[o.USDTInvoice.Amount] = true
		amounts[i], err = strconv.ParseInt(strings.ReplaceAll(o.USDTInvoice.Amount, ".", ""), 10, 64)
		require.NoError(t, err)
		require.Greater(t, amounts[i], int64(2250000))
		require.Less(t, amounts[i], int64(2260000))
	}
	// The local provider never accepts external callbacks or another user's lookup.
	o := orders[0]
	_, err = svc.GetOrder(ctx, o.OrderID, uid+1)
	require.Error(t, err)
	require.Error(t, svc.HandlePaymentNotification(ctx, &payment.PaymentNotification{OrderID: o.OutTradeNo, Amount: o.PayAmount, Status: payment.NotificationStatusSuccess}, payment.TypeBEpusdtLocal))
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM payment_orders WHERE status='PENDING'`).Scan(&count))
	require.Equal(t, len(orders), count)
	chain.Endpoint = ""
	chain.Revision = 1
	chain.Enabled = false
	replacement := chain
	replacement.Address = "0x2222222222222222222222222222222222222222"
	require.Error(t, svc.SaveLocalUSDT(ctx, uid, replacement))
	rpcErr = fmt.Errorf("unavailable")
	require.NoError(t, svc.SaveLocalUSDT(ctx, uid, chain))
	_, err = svc.CreateOrder(ctx, req)
	require.Error(t, err)
	poll(ctx)
	var cursor int64
	require.NoError(t, db.QueryRow(`SELECT min(next_block) FROM bepusdt_local_invoices`).Scan(&cursor))
	require.Equal(t, int64(101), cursor)
	rpcErr = nil
	at := time.Now()
	// Confirmation may arrive after the UI expires. The mined time still
	// needs to be inside the original payment window.
	_, err = db.Exec(`UPDATE payment_orders SET status='EXPIRED' WHERE id=$1`, o.OrderID)
	require.NoError(t, err)
	_, err = svc.CancelOrder(ctx, orders[3].OrderID, uid)
	require.NoError(t, err)
	hash := strings.Repeat("1", 64)
	batch = cp.CheckoutBatch{Head: 110, Through: 105, ThroughTime: at, Transfers: []cp.CheckoutTransfer{
		{TxID: hash, Micros: amounts[0], Block: 101, Time: at},
		{TxID: hash, Micros: amounts[1], Block: 102, Time: at},
		{TxID: strings.Repeat("2", 64), Micros: amounts[2], Block: 103, Time: at.Add(-time.Hour)},
		{TxID: strings.Repeat("3", 64), Micros: amounts[3], Block: 104, Time: at.Add(time.Second)},
		{TxID: strings.Repeat("4", 64), Micros: 2250000, Block: 105, Time: at},
	}}
	// Recreate the service to prove there is no in-memory dependency.
	svc = newSvc()
	poll = svc.TestLocalListener(db, secrets, reader)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); poll(ctx) }()
	}
	wg.Wait()
	poll(ctx)
	paid, err := svc.GetOrder(ctx, o.OrderID, uid)
	require.NoError(t, err)
	require.Equal(t, payment.OrderStatusCompleted, paid.Status)
	require.Equal(t, hash, paid.PaymentTradeNo)
	var amount float64
	require.NoError(t, db.QueryRow(`SELECT balance FROM users WHERE id=$1`, uid).Scan(&amount))
	require.Equal(t, 2.25, amount)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM bepusdt_receipts`).Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM payment_orders WHERE status='COMPLETED'`).Scan(&count))
	require.Equal(t, 1, count)

	// Reactivate with the saved node and fulfill a subscription, exactly once.
	chain.Revision = 2
	chain.Enabled = true
	batch = cp.CheckoutBatch{Head: 114, Through: 109, ThroughTime: time.Now()}
	require.NoError(t, svc.SaveLocalUSDT(ctx, uid, chain))
	g, err := client.Group.Create().SetName("Local checkout").SetSubscriptionType(service.SubscriptionTypeSubscription).Save(ctx)
	require.NoError(t, err)
	plan, err := client.SubscriptionPlan.Create().SetName("One week").SetGroupID(g.ID).SetPrice(7.35).SetValidityDays(7).SetCurrency("USD").Save(ctx)
	require.NoError(t, err)
	req.OrderType, req.PlanID = payment.OrderTypeSubscription, plan.ID
	subOrder, err := svc.CreateOrder(ctx, req)
	require.NoError(t, err)
	require.Equal(t, 7.35, subOrder.PayAmount)
	var micros int64
	require.NoError(t, db.QueryRow(`SELECT micros FROM bepusdt_local_invoices WHERE order_id=$1`, subOrder.OrderID).Scan(&micros))
	require.Equal(t, subOrder.USDTInvoice.Amount, fmt.Sprintf("%d.%06d", micros/1000000, micros%1000000))
	batch = cp.CheckoutBatch{Head: 120, Through: 115, ThroughTime: time.Now(), Transfers: []cp.CheckoutTransfer{
		{TxID: strings.Repeat("5", 64), Micros: micros, Block: 115, Time: time.Now()},
	}}
	poll(ctx)
	poll(ctx)
	issued, err := svc.GetOrder(ctx, subOrder.OrderID, uid)
	require.NoError(t, err)
	require.Equal(t, payment.OrderStatusCompleted, issued.Status)
	sub, err := subs.GetActiveSubscription(ctx, uid, g.ID)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().AddDate(0, 0, 7), sub.ExpiresAt, time.Minute)
	require.NoError(t, db.QueryRow(`SELECT balance FROM users WHERE id=$1`, uid).Scan(&amount))
	require.Equal(t, 2.25, amount)
}
