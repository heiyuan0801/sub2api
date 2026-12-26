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
	for _, file := range []string{"rollback/283_operations.sql", "283_operations.sql"} {
		contents, e := os.ReadFile("../../migrations/" + file)
		require.NoError(t, e)
		exec(string(contents))
	}
	_, err = db.ExecContext(ctx, "INSERT INTO bepusdt_receipts(order_id,tx_id) VALUES(8248,'proof')")
	require.Error(t, err)
}
