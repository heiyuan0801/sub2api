//go:build integration

package service_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOperationsPostgres(t *testing.T) {
	dsn := os.Getenv("SUB2API_OPERATIONS_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a disposable sub2api_operations_test database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var name string
	require.NoError(t, db.QueryRow("select current_database()").Scan(&name))
	require.Equal(t, "sub2api_operations_test", name)
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	exec := func(query string) { _, e := db.ExecContext(ctx, query); require.NoError(t, e) }
	exec(`INSERT INTO accounts(id,name,platform,type,credentials) VALUES (8247,'test','openai','apikey','{"base_url":"https://example.test/private"}');
 INSERT INTO users(id,email,password_hash,balance) VALUES(8247,'test@test.example','x',15);
 INSERT INTO groups(id,name,platform) VALUES (8247,'ops','openai');
 INSERT INTO api_keys(id,user_id,key,name) VALUES(8247,8247,'test','test');
 INSERT INTO usage_logs(user_id,account_id,group_id,api_key_id,model,request_id,input_tokens,output_tokens,cache_read_tokens,actual_cost,total_cost,duration_ms,first_token_ms)
 SELECT 8247,8247,8247,8247,'test',i::text,20,100,80,1,0.5,2000,case when i=3 then null else 1000 end from generate_series(1,3) i;
 INSERT INTO upstream_asset_samples(account_id,bucket,amount,unit) VALUES (8247,now(),15,'USD');
 INSERT INTO payment_orders(id,user_id,amount,pay_amount,out_trade_no,expires_at) values (8247,8247,5,5,'tx-1',now()),(8248,8247,5,5,'tx-2',now());
 INSERT INTO bepusdt_receipts(order_id,tx_id) VALUES(8247,'proof')`)
	svc := service.NewOperationsService(db, nil, nil)
	snap, err := svc.Snapshot(ctx)
	require.NoError(t, err)
	for _, rows := range [][]*service.OperationsRow{snap.Accounts, snap.Groups} {
		found := false
		for _, r := range rows {
			if r.ID != 8247 {
				continue
			}
			found = true
			if r.Site != "" {
				require.Equal(t, "example.test", r.Site)
				require.Len(t, r.History, 1)
			}
			for _, w := range []int{5, 15, 60} {
				m := r.Metrics[w]
				require.EqualValues(t, 3, m.Requests)
				require.Equal(t, 80., *m.Cache)
				require.Equal(t, 50., *m.TPS)
				require.Equal(t, 100., *m.Generation)
				require.Equal(t, 1000., *m.TTFT)
			}
		}
		require.True(t, found)
	}
	runway, err := svc.Runway(ctx, 8247)
	require.NoError(t, err)
	require.Equal(t, 300., *runway.Minutes)
	for _, file := range []string{"rollback/285_operations_control.sql", "285_operations_control.sql", "rollback/283_operations.sql", "283_operations.sql"} {
		contents, e := os.ReadFile("../../migrations/" + file)
		require.NoError(t, e)
		exec(string(contents))
	}
	_, err = db.ExecContext(ctx, "INSERT INTO bepusdt_receipts(order_id,tx_id) VALUES(8248,'proof')")
	require.Error(t, err)
	exec("UPDATE api_keys SET quota=100 WHERE id=8247")
	repo := repository.NewUsageBillingRepository(nil, db)
	id := int64(8247)
	charge := func(request string) *service.UsageBillingCommand {
		log := &service.UsageLog{RequestID: request, UserID: id, GroupID: &id, APIKeyID: id, AccountID: id, Model: "text", RateMultiplier: 1, ActualCost: 1, TotalCost: 1, CreatedAt: time.Now()}
		return &service.UsageBillingCommand{RequestID: request, APIKeyID: id, UserID: id, AccountID: id, Model: "text", BalanceCost: 1, APIKeyQuotaCost: 1, Log: log}
	}
	// An older usage row already exists. Neither it nor its balance may be changed.
	_, err = repo.Apply(ctx, charge("1"))
	require.ErrorIs(t, err, service.ErrUsageBillingRequestConflict)
	result, err := repo.Apply(ctx, charge("single"))
	require.NoError(t, err)
	require.True(t, result.Logged)
	_, err = repo.ApplyBatch(ctx, []*service.UsageBillingCommand{charge("batch1"), charge("batch2")})
	require.NoError(t, err)
	_, err = repo.Apply(ctx, charge("single"))
	require.NoError(t, err)
	req := service.CorrectionRequest{GroupID: id, Model: "text", Rate: "0.5", From: time.Now().Add(-time.Hour), To: time.Now().Add(time.Minute), Reason: "fix test"}
	plan, err := svc.CorrectPrices(ctx, 4, req, false)
	require.NoError(t, err)
	require.Len(t, plan.Lines, 3)
	require.Equal(t, "1.50000000", plan.Total)
	req.Preview = plan.Preview
	_, err = svc.CorrectPrices(ctx, 5, req, true)
	require.Error(t, err)
	_, err = svc.CorrectPrices(ctx, 4, req, true)
	require.NoError(t, err)
	_, err = svc.CorrectPrices(ctx, 4, req, true)
	require.Error(t, err)
	var paid, used float64
	require.NoError(t, db.QueryRow("select balance,quota_used from users u join api_keys k on u.id=k.user_id where u.id=8247").Scan(&paid, &used))
	require.Equal(t, 13.5, paid)
	require.Equal(t, 1.5, used)
	user, err := svc.Corrections(ctx, id)
	require.NoError(t, err)
	require.Len(t, user, 3)
	require.Empty(t, user[0].Details)
	other, err := svc.Corrections(ctx, id+1)
	require.NoError(t, err)
	require.Empty(t, other)
	_, err = svc.OutputReviews(ctx)
	require.NoError(t, err)
	require.NoError(t, svc.SetControl(ctx, "alert", service.ControlRequest{Account: id, Threshold: 10, Email: "ops@site.test"}, nil))
	_, err = svc.Controls(ctx)
	require.NoError(t, err)
	exec(`INSERT INTO ops_quality(account_id,model,interval_minutes,fail_limit,pass_limit,isolate,blocked) VALUES (8247,'m',30,3,2,true,true);UPDATE accounts SET extra='{"ops_quality_blocked":{"m":true}}' WHERE id=8247`)
	require.NoError(t, svc.SetControl(ctx, "quality", service.ControlRequest{Account: id, Model: "m", Remove: true}, nil))
	var unblocked bool
	require.NoError(t, db.QueryRow(`select extra->'ops_quality_blocked'='{}'::jsonb from accounts where id=8247`).Scan(&unblocked))
	require.True(t, unblocked)
}
