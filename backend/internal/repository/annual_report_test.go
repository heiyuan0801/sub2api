//go:build unit

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAnnualArchiveAndGrants(t *testing.T) {
	dsn := os.Getenv("SUB2API_ANNUAL_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable annual_test database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	var name string
	require.NoError(t, db.QueryRow("select current_database()").Scan(&name))
	require.Equal(t, "annual_test", name)
	ctx := context.Background()
	require.NoError(t, ApplyMigrations(ctx, db))
	exec := func(q string, args ...any) { t.Helper(); _, e := db.Exec(q, args...); require.NoError(t, e) }
	exec("TRUNCATE annual_report_settings,annual_report_dates,annual_report_daily,annual_report_queue,annual_report_claims,annual_report_visits,annual_report_notices,annual_report_ranks")
	repo := NewRewardActivityRepository(db)
	var u, key, account int64
	require.NoError(t, db.QueryRow("INSERT INTO users(email,password_hash,balance) VALUES ($1,'fixture',0) RETURNING id", uuid.NewString()+"@example.test").Scan(&u))
	defer db.Exec("DELETE FROM users WHERE id=$1", u)
	require.NoError(t, db.QueryRow("INSERT INTO accounts(name,platform,type) VALUES('test','openai','apikey') RETURNING id").Scan(&account))
	require.NoError(t, db.QueryRow("INSERT INTO api_keys(user_id,key,name) VALUES ($1,$2,'test') RETURNING id", u, uuid.NewString()).Scan(&key))
	now := time.Now().In(service.FestivalZone)
	day := now.Add(-2 * time.Hour)
	c := service.DefaultAnnualConfig()
	c.Year = day.Year()
	c.Enabled = true
	c.Archive = true
	c.Notify = true
	c.Opens = day
	c.Closes = now.Add(time.Hour)
	c.Budget = 10
	c.ViewCents = 10
	c.PosterCents = 10
	_, err = repo.AnnualRead(ctx, u, false)
	require.ErrorIs(t, err, service.ErrAnnualOffline)
	exec(`INSERT INTO usage_logs(user_id,api_key_id,account_id,created_at,model,requested_model,input_tokens,output_tokens,cache_creation_tokens,cache_read_tokens,first_token_ms,duration_ms,request_type)
 SELECT $1,$2,$3,$4,'private-route','public-model',15,80,5,80,400,1400,n FROM (VALUES (1),(4)) x(n)`, u, key, account, day)
	exec(`INSERT INTO usage_logs(user_id,api_key_id,account_id,created_at,model,video_count,video_duration_seconds,video_metadata)
 VALUES($1,$2,$3,$4,'muse-video',1,10,'{"duration_ms":4800,"width":1280,"height":720}')`, u, key, account, day)
	exec(`INSERT INTO usage_dashboard_daily_users(user_id,bucket_date) VALUES ($1,$2) ON CONFLICT DO NOTHING`, u, day.Format(time.DateOnly))
	require.NoError(t, repo.AnnualSave(ctx, c, u, false))
	require.ErrorIs(t, repo.AnnualSave(ctx, c, u, false), service.ErrAnnualConflict)
	drain := func() {
		t.Helper()
		for i := 0; i < 5; i++ {
			ok, e := repo.AnnualTick(ctx)
			require.NoError(t, e)
			if !ok {
				return
			}
		}
		t.Fatal("queue did not drain")
	}
	drain()
	v, err := repo.AnnualRead(ctx, u, false)
	require.NoError(t, err)
	require.EqualValues(t, 2, v.Requests)
	require.EqualValues(t, 180, v.Tokens)
	require.EqualValues(t, 80, v.Cache)
	require.Equal(t, 1, v.Days)
	require.EqualValues(t, 80, v.TPS)
	require.EqualValues(t, 400, v.TTFT)
	require.EqualValues(t, 4800, v.Playback)
	require.Equal(t, "1280×720", v.Resolution)
	_, err = repo.AnnualAction(ctx, u, c.Year, "view")
	require.ErrorIs(t, err, service.ErrAnnualReward)
	_, err = repo.AnnualAction(ctx, u, c.Year, "finish")
	require.NoError(t, err)
	token, err := repo.AnnualAction(ctx, u, c.Year, "share")
	require.NoError(t, err)
	poster, err := repo.AnnualPublic(ctx, token)
	require.NoError(t, err)
	raw, _ := json.Marshal(poster)
	for _, s := range []string{"public-model", "private-route", "wallet", "joined", "user_id", "share_id"} {
		require.NotContains(t, string(raw), s)
	}
	results := make(chan error, 6)
	for i := 0; i < 6; i++ {
		go func() { _, e := repo.AnnualAction(ctx, u, c.Year, "view"); results <- e }()
	}
	n := 0
	for i := 0; i < 6; i++ {
		if e := <-results; e == nil {
			n++
		} else {
			require.ErrorIs(t, e, service.ErrAnnualReward)
		}
	}
	require.Equal(t, 1, n)
	_, err = repo.AnnualAction(ctx, u, c.Year, "poster")
	require.ErrorIs(t, err, service.ErrAnnualReward)
	var balance float64
	require.NoError(t, db.QueryRow("SELECT balance FROM users WHERE id=$1", u).Scan(&balance))
	require.Equal(t, 0.1, balance)
	_, err = repo.AnnualAction(ctx, u, c.Year, "revoke")
	require.NoError(t, err)
	_, err = repo.AnnualPublic(ctx, token)
	require.ErrorIs(t, err, service.ErrAnnualOffline)
	admin, err := repo.AnnualManage(ctx)
	require.NoError(t, err)
	require.True(t, admin.Notified)
	require.Equal(t, 1, admin.Shares)
	exec("DELETE FROM usage_logs WHERE user_id=$1 AND video_count>0", u)
	c = admin.Config
	c.Costs = false
	require.NoError(t, repo.AnnualSave(ctx, c, u, true))
	drain()
	v, err = repo.AnnualRead(ctx, u, true)
	require.NoError(t, err)
	require.Nil(t, v.Wallet)
	require.EqualValues(t, 2, v.Requests)
}
