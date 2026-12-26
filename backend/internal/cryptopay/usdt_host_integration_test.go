//go:build integration

package cryptopay_test

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime"
	cp "github.com/Wei-Shaw/sub2api/internal/cryptopay"
	"github.com/Wei-Shaw/sub2api/internal/cryptopayhost"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"github.com/tyler-smith/go-bip39"
)

func TestUSDTDirectPostgres(t *testing.T) {
	dsn := os.Getenv("SUB2API_USDT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable sub2api_usdt_test")
	}
	ctx := t.Context()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	var name string
	require.NoError(t, db.QueryRow("select current_database()").Scan(&name))
	require.Equal(t, "sub2api_usdt_test", name)
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	users := repository.NewUserRepository(client, db)
	redeem := service.NewRedeemService(repository.NewRedeemCodeRepository(client), users, nil, nil, nil, client, nil, nil)
	settings := service.NewPaymentConfigService(client, repository.NewSettingRepository(client), nil)
	payments := service.NewPaymentService(client, nil, nil, redeem, nil, settings, users, nil, nil)
	_, err = db.Exec("INSERT INTO users(id,email,password_hash,balance) VALUES (8001,'deposit1@example.test','test',0),(8002,'deposit2@example.test','test',0)")
	require.NoError(t, err)
	create := func(data any) string {
		path := filepath.Join(t.TempDir(), "key.json")
		b, e := json.Marshal(data)
		require.NoError(t, e)
		require.NoError(t, os.WriteFile(path, b, 0600))
		return path
	}
	mnemonic := func() string {
		entropy, e := bip39.NewEntropy(256)
		require.NoError(t, e)
		m, e := bip39.NewMnemonic(entropy)
		require.NoError(t, e)
		return m
	}
	seeds := create(map[string]string{"deposit_mnemonic": mnemonic(), "gas_mnemonic": mnemonic()})
	key := make([]byte, 32)
	_, err = rand.Read(key)
	require.NoError(t, err)
	path := create(map[string]any{"master_key": hex.EncodeToString(key), "rpc": map[string]string{"polygon": "https://example.invalid/private-secret", "solana": "https://solana.invalid/"}, "bootstrap_file": seeds})
	rt, err := cryptopayhost.Open(db, client, payments, path)
	require.NoError(t, err)
	defer rt.Engine.Close()
	require.NoError(t, os.Remove(seeds))
	initial, err := rt.Report(ctx)
	require.NoError(t, err)
	require.False(t, initial.Running)
	require.True(t, initial.WalletReady)
	report, err := json.Marshal(initial)
	require.NoError(t, err)
	require.NotContains(t, string(report), "private-secret")
	policy := initial.Policy
	policy.Enabled = true
	policy.Chains = []string{"polygon", "solana"}
	policy.Sweep = true
	require.Error(t, rt.Save(ctx, policy))
	policy.Sweep = false
	// No background scanner, signer or outgoing RPC in this test.
	t.Setenv("SUB2API_DISABLE_BACKGROUND_JOBS", "true")
	require.NoError(t, rt.Save(ctx, policy))
	require.ErrorIs(t, rt.Save(ctx, policy), cp.ErrConfigConflict)
	require.False(t, rt.Engine.Config().InstantCreditOn())
	require.False(t, rt.Engine.Config().AutoGasOnDepositOn())
	one, err := rt.Engine.DepositInfo(ctx, 8001)
	require.NoError(t, err)
	require.Len(t, one.Chains, 2)
	require.Equal(t, []string{"USDT"}, one.Chains[0].Tokens)
	require.Equal(t, 1.0, *one.Chains[0].Assets[0].Rate)
	two, err := rt.Engine.DepositInfo(ctx, 8002)
	require.NoError(t, err)
	address := one.Chains[0].Address
	require.NotEmpty(t, address)
	require.NotEqual(t, address, two.Chains[0].Address)
	require.NotEqual(t, address, one.Chains[1].Address)
	again, err := rt.Engine.DepositInfo(ctx, 8001)
	require.NoError(t, err)
	require.Equal(t, address, again.Chains[0].Address)
	tx := "0x" + strings.Repeat("a", 64)
	credited, err := rt.Engine.TestObserve(ctx, address, tx, false)
	require.NoError(t, err)
	require.False(t, credited)
	n, err := client.PaymentOrder.Query().Count(ctx)
	require.NoError(t, err)
	require.Zero(t, n)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := rt.Engine.TestObserve(ctx, address, tx, true); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	_, err = rt.Engine.TestObserve(ctx, address, tx, true)
	require.NoError(t, err)
	o, err := client.PaymentOrder.Query().Only(ctx)
	require.NoError(t, err)
	require.Equal(t, "COMPLETED", o.Status)
	require.Equal(t, "crypto", o.PaymentType)
	require.Equal(t, 2.25, o.Amount)
	require.Equal(t, 2.25, o.PayAmount)
	require.Equal(t, "USD", service.PaymentOrderCurrency(o))
	require.Equal(t, "2259999", o.ProviderSnapshot["raw_amount"])
	publicCode, _ := cp.OrderIdentity("polygon", tx, 3)
	require.NotEqual(t, publicCode, o.RechargeCode)
	u, err := client.User.Get(ctx, 8001)
	require.NoError(t, err)
	require.Equal(t, 2.25, u.Balance)
	history, err := rt.Engine.UserDepositHistory(ctx, 8001, 20)
	require.NoError(t, err)
	require.Len(t, history, 1)
	require.Equal(t, 2.25, history[0].Credited)
	history, err = rt.Engine.UserDepositHistory(ctx, 8002, 20)
	require.NoError(t, err)
	require.Empty(t, history)

	_, err = payments.VerifyOrderPublic(ctx, o.OutTradeNo)
	require.Error(t, err)
	rt.Engine.TestReceipt(address)
	req := cp.UserDepositTxVerifyRequest{Chain: "polygon", TxHash: "0x" + strings.Repeat("f", 64)}
	foreign, err := rt.Engine.VerifyUserDepositTx(ctx, 8002, req)
	require.NoError(t, err)
	require.Equal(t, cp.UserTxVerifyStatusNotFoundYet, foreign.Status)
	require.Empty(t, foreign.Amount)
	result, err := rt.Engine.VerifyUserDepositTx(ctx, 8001, req)
	require.NoError(t, err)
	require.Equal(t, cp.UserTxVerifyStatusCredited, result.Status)
	require.Equal(t, 2.25, result.Credited)
	_, err = rt.Engine.TestObserve(ctx, address, req.TxHash, true)
	require.NoError(t, err)
	u, err = client.User.Get(ctx, 8001)
	require.NoError(t, err)
	require.Equal(t, 4.50, u.Balance)
	n, err = client.PaymentOrder.Query().Count(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, n)
}
