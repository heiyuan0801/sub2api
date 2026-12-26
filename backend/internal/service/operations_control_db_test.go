//go:build integration

package service

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type controlAccountStub struct{ AccountRepository }

func (controlAccountStub) GetByID(context.Context, int64) (*Account, error) {
	return &Account{Platform: PlatformOpenAI, Type: "apikey", Status: "active", Schedulable: true}, nil
}
func TestOperationsControlDB(t *testing.T) {
	dsn := os.Getenv("SUB2API_OPERATIONS_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	var name string
	require.NoError(t, db.QueryRow("select current_database()").Scan(&name))
	require.Equal(t, "sub2api_operations_test", name)
	exec := func(q string) { _, e := db.Exec(q); require.NoError(t, e) }
	exec(`CREATE TEMP TABLE accounts (id bigint primary key,status text,schedulable boolean,deleted_at timestamptz,extra jsonb,updated_at timestamptz);
 CREATE TEMP TABLE scheduler_outbox (event_type text, account_id bigint);
 CREATE TEMP TABLE ops_quality (LIKE public.ops_quality INCLUDING ALL);
 CREATE TEMP TABLE ops_quality_events (LIKE public.ops_quality_events INCLUDING ALL);
 CREATE TEMP TABLE ops_balance_alerts (LIKE public.ops_balance_alerts INCLUDING ALL);
 INSERT INTO accounts VALUES (1,'active',true,NULL,'{}',now())`)
	s := &UpstreamBillingProbeService{db: db}
	ops := NewOperationsService(db, nil, nil)
	ctx := t.Context()
	r := ControlRequest{Account: 1, Model: "gpt-4o", Minutes: 20, Fail: 2, Pass: 2, Isolate: true}
	save := func() { require.NoError(t, ops.SetControl(ctx, "quality", r, controlAccountStub{})) }
	save()
	old, err := s.claimQuality(ctx)
	require.NoError(t, err)
	_, err = s.claimQuality(ctx)
	require.ErrorIs(t, err, sql.ErrNoRows)
	save()
	require.NoError(t, s.recordQuality(ctx, old, "wrong", 8))
	for i, v := range []string{"wrong", "wrong", "unknown", "pass", "pass"} {
		exec("UPDATE ops_quality SET due=now()")
		j, e := s.claimQuality(ctx)
		require.NoError(t, e)
		require.NoError(t, s.recordQuality(ctx, j, v, 8))
		var blocked bool
		require.NoError(t, db.QueryRow(`SELECT coalesce(extra->'ops_quality_blocked'->>'gpt-4o','false')::boolean FROM accounts`).Scan(&blocked))
		require.Equal(t, i >= 1 && i < 4, blocked)
	}
	var n int
	require.NoError(t, db.QueryRow("select count(*) from scheduler_outbox").Scan(&n))
	require.Equal(t, 2, n)
	require.NoError(t, ops.SetControl(ctx, "alert", ControlRequest{Account: 1, Email: "test@site.test", Threshold: 10}, nil))
	sample := func(amount int, age string, low, pending bool) {
		_, err := db.Exec(`UPDATE accounts SET extra=jsonb_build_object('upstream_billing_probe',jsonb_build_object('balance',jsonb_build_object('status','ok','kind','wallet','amount',$1::int,'unit','USD','queried_at',now()-$2::interval)))`, amount, age)
		require.NoError(t, err)
		require.NoError(t, s.sampleAlerts(ctx))
		var l, p bool
		require.NoError(t, db.QueryRow("select low,pending from ops_balance_alerts").Scan(&l, &p))
		require.Equal(t, low, l)
		require.Equal(t, pending, p)
	}
	sample(1, "2 hours", false, false)
	sample(5, "3 minutes", true, true)
	exec("UPDATE ops_balance_alerts SET pending=false")
	sample(7, "2 minutes", true, false)
	sample(10, "1 minute", false, true)
}
