//go:build unit

package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func testRelayJob() videoRelayJob {
	return videoRelayJob{
		VideoRelayOwner: VideoRelayOwner{TaskID: "video:pix", APIKeyID: 99, UserID: 42, AccountID: 71, GroupID: 501},
		VideoRelaySnapshot: VideoRelaySnapshot{
			GrokVideoPendingBilling: GrokVideoPendingBilling{
				Model: "pixverse-v7", BillingModel: "pixverse-v7", UpstreamModel: "pixverse-v7", OriginalModel: "pixverse-v7",
				VideoDurationSeconds: 5, VideoResolution: "480p", VideoHasReferenceVideo: true, CreatedAt: GrokVideoPendingCreatedAtNow(),
			}, QuotaPlatform: PlatformVideo, InboundEndpoint: "/v1/videos", UpstreamEndpoint: "/v1/videos",
		},
	}
}

func testRelayFinal() *OpenAIForwardResult {
	return &OpenAIForwardResult{ResponseID: "video:pix", VideoCount: 1, VideoResolution: "2k",
		VideoDurationSeconds: 60, VideoReferenceSeconds: 10, VideoUsageState: "final"}
}

func TestVideoRelayRequiresFinalMeter(t *testing.T) {
	j := testRelayJob()
	// A pre-existing download-only result must never claim billing either.
	require.Nil(t, j.billableMeter(&OpenAIForwardResult{ResponseID: j.TaskID, VideoCount: 1}))
	for _, edit := range []func(*OpenAIForwardResult){
		func(r *OpenAIForwardResult) { r.VideoCount = 0 },
		func(r *OpenAIForwardResult) { r.VideoTaskFailed = true },
		func(r *OpenAIForwardResult) { r.ResponseID = "video:other" },
		func(r *OpenAIForwardResult) { r.VideoUsageState = "provisional" },
		func(r *OpenAIForwardResult) { r.VideoUsageState = "pending" },
		func(r *OpenAIForwardResult) { r.VideoUsageState = "" },
		func(r *OpenAIForwardResult) { r.VideoDurationSeconds = 0 },
		func(r *OpenAIForwardResult) { r.VideoReferenceSeconds = 0 },
	} {
		r := testRelayFinal()
		edit(r)
		require.Nil(t, j.billableMeter(r))
	}
	svc, key := newVideoRelayTestPricing(t)
	j.Meter = j.billableMeter(testRelayFinal())
	require.NotNil(t, j.Meter)
	out := j.result()
	require.Equal(t, "grok-video:video:pix", out.RequestID)
	require.Equal(t, 60, out.VideoDurationSeconds)
	require.Equal(t, 10, out.VideoReferenceSeconds)
	cost := svc.calculateOpenAIVideoCost(t.Context(), j.Model, key, out, 1)
	require.InDelta(t, 11.90, cost.TotalCost, 1e-9)
	alias := j
	alias.Model, alias.BillingModel = "custom-video", "custom-video"
	require.Equal(t, 70, effectiveVideoBillingDurationSeconds(alias.Model, alias.result()))
	// Clip price plus a reference-second surcharge also needs that measurement.
	j.Model, j.BillingModel, j.UpstreamModel = "seedance2.0-fixed", "seedance2.0-fixed", "seedance2.0-fixed"
	r := testRelayFinal()
	r.VideoDurationSeconds, r.VideoReferenceSeconds, r.VideoResolution = 0, 0, "1080p"
	require.Nil(t, j.billableMeter(r))
	r.VideoReferenceSeconds = 10
	j.Meter = j.billableMeter(r)
	require.NotNil(t, j.Meter)
	require.InDelta(t, 2.90, svc.calculateOpenAIVideoCost(t.Context(), j.Model, key, j.result(), 1).TotalCost, 1e-9)
	j.VideoHasReferenceVideo = false
	r.VideoReferenceSeconds = 0
	require.NotNil(t, j.billableMeter(r))
}

type videoKeyRepo struct {
	APIKeyRepository
	key *APIKey
	err error
}

func (r videoKeyRepo) GetByID(context.Context, int64) (*APIKey, error) { return r.key, r.err }

type videoUserRepo struct {
	UserRepository
	user *User
}

func (r videoUserRepo) GetByID(context.Context, int64) (*User, error) { return r.user, nil }

type videoGroupRepo struct {
	GroupRepository
	group *Group
}

func (r videoGroupRepo) GetByIDLite(context.Context, int64) (*Group, error) { return r.group, nil }

func TestVideoRelayBackgroundFinalStatusAndDebit(t *testing.T) {
	j := testRelayJob()
	priceSvc, key := newVideoRelayTestPricing(t)
	// An aggregate key may now point at a different group.
	key.UserID = j.UserID
	key.User = &User{ID: j.UserID}
	original := key.Group
	key.Group = &Group{ID: 888, Platform: PlatformOpenAI}
	key.GroupID = &key.Group.ID
	logs := &openAIRecordUsageLogRepoStub{inserted: true}
	debits := &openAIRecordUsageBillingRepoStub{}
	gw := newOpenAIRecordUsageServiceWithBillingRepoForTest(logs, debits, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	gw.channelService = priceSvc.channelService
	gw.resolver = priceSvc.resolver
	gw.accountRepo = &openAIRecordUsageAccountRepoStub{account: videoRelayTestAccount()}
	fake := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(`{"data":{"id":"pix","status":"completed","usage":{"state":"final","resolution":"2k","seconds":60,"reference_video_seconds":10}}}`)}
	gw.httpUpstream = fake
	keys := &APIKeyService{apiKeyRepo: videoKeyRepo{key: key}, groupRepo: videoGroupRepo{group: original}}
	w := newVideoRelaySettlementWorker(nil, gw, keys)
	result, err := w.poll(t.Context(), j)
	require.NoError(t, err)
	require.Equal(t, http.MethodGet, fake.request.Method)
	require.Equal(t, "/v1/videos/pix", fake.request.URL.Path)
	j.Meter = j.billableMeter(result)
	require.NotNil(t, j.Meter)
	debits.err = errors.New("temporary ledger failure")
	require.Error(t, w.charge(t.Context(), j))
	require.Zero(t, logs.calls)
	firstID := debits.lastCmd.RequestID
	debits.err = nil
	require.NoError(t, w.charge(t.Context(), j))
	require.Equal(t, firstID, debits.lastCmd.RequestID)
	require.Equal(t, StableGrokVideoBillingRequestID(j.TaskID), firstID)
	require.InDelta(t, 11.90, debits.lastCmd.BalanceCost, 1e-9)
	require.InDelta(t, 11.90, logs.lastLog.ActualCost, 1e-9)
	require.Equal(t, j.GroupID, *logs.lastLog.GroupID)
	require.EqualValues(t, 888, *key.GroupID)
	t.Logf("final video usage %ds + %ds, debit and usage log $%.2f", result.VideoDurationSeconds, result.VideoReferenceSeconds, logs.lastLog.ActualCost)

	// Never substitute another user, or turn a transient lookup error into a
	// deleted-key settlement. Deletion must not erase an accepted job's debit.
	j.TaskID = "video:deleted-key"
	lookupErr := errors.New("temporarily unavailable")
	keys.apiKeyRepo = videoKeyRepo{err: lookupErr}
	require.ErrorIs(t, w.charge(t.Context(), j), lookupErr)
	keys.apiKeyRepo = videoKeyRepo{err: ErrAPIKeyNotFound}
	keys.userRepo = videoUserRepo{user: &User{ID: j.UserID + 1}}
	require.ErrorContains(t, w.charge(t.Context(), j), "owner mismatch")
	require.Equal(t, firstID, debits.lastCmd.RequestID)
	keys.userRepo = videoUserRepo{user: key.User}
	require.NoError(t, w.charge(t.Context(), j))
	require.Equal(t, StableGrokVideoBillingRequestID(j.TaskID), debits.lastCmd.RequestID)
	require.Equal(t, j.UserID, debits.lastCmd.UserID)
	require.Equal(t, j.APIKeyID, debits.lastCmd.APIKeyID)
	require.InDelta(t, 11.90, debits.lastCmd.BalanceCost, 1e-9)
	require.Zero(t, debits.lastCmd.APIKeyQuotaCost)
}

// Isolate the queue in a new schema on an explicitly supplied disposable DB.
func TestVideoRelaySettlementPostgres(t *testing.T) {
	dsn := os.Getenv("SUB2API_VIDEO_TEST_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_VIDEO_TEST_DSN to a disposable PostgreSQL database (libpq key/value DSN)")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer admin.Close()
	schema := fmt.Sprintf("video_relay_test_%d", time.Now().UnixNano())
	_, err = admin.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	defer admin.Exec("DROP SCHEMA " + schema + " CASCADE")
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, err)
	defer db.Close()
	migration, err := migrations.FS.ReadFile("292_video_relay_settlements.sql")
	require.NoError(t, err)
	exec := func(stmt string, args ...any) { t.Helper(); _, err := db.Exec(stmt, args...); require.NoError(t, err) }
	exec(string(migration))
	exec(string(migration))
	ctx := t.Context()
	j := testRelayJob()
	owner := j.VideoRelayOwner
	w := &VideoRelaySettlementWorker{db: db}
	require.NoError(t, w.Track(ctx, owner, j.VideoRelaySnapshot))
	other := owner
	other.UserID++
	require.Error(t, w.Track(ctx, other, j.VideoRelaySnapshot))
	_, err = w.OwnerAccount(ctx, other.UserID, other.APIKeyID, other.GroupID, other.TaskID)
	require.ErrorIs(t, err, sql.ErrNoRows)
	id, err := w.OwnerAccount(ctx, owner.UserID, owner.APIKeyID, owner.GroupID, owner.TaskID)
	require.NoError(t, err)
	require.Equal(t, owner.AccountID, id)
	state := func() string {
		t.Helper()
		var s string
		require.NoError(t, db.QueryRow("SELECT state FROM video_relay_settlements WHERE task_id=$1", owner.TaskID).Scan(&s))
		return s
	}
	due := func() {
		exec("UPDATE video_relay_settlements SET next_attempt_at=NOW() WHERE task_id=$1", owner.TaskID)
	}
	one := func() { t.Helper(); worked, err := w.runOne(ctx); require.NoError(t, err); require.True(t, worked) }
	// Simulate dropping the creating process, then reconcile without a single client poll.
	w = &VideoRelaySettlementWorker{db: db}
	var polls, charges atomic.Int32
	w.poll = func(_ context.Context, job videoRelayJob) (*OpenAIForwardResult, error) {
		require.Equal(t, owner, job.VideoRelayOwner)
		out := testRelayFinal()
		switch polls.Add(1) {
		case 1:
			out.VideoUsageState = "provisional"
		case 2:
			out.VideoReferenceSeconds = 0
		}
		return out, nil
	}
	w.charge = func(_ context.Context, job videoRelayJob) error {
		if job.Meter.ReferenceSeconds != 10 || job.Meter.Seconds != 60 {
			return errors.New("bad measurement")
		}
		if charges.Add(1) == 1 {
			return errors.New("retry me")
		}
		return nil
	}
	for _, expected := range []string{"pending", "pending", "ready", "ready"} {
		due()
		one()
		require.Equal(t, expected, state())
	}
	require.NoError(t, w.Track(ctx, owner, j.VideoRelaySnapshot))
	due()
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := w.Observe(ctx, owner, testRelayFinal()); err != nil {
				t.Error(err)
			}
			if _, err := w.runOne(ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, "billed", state())
	require.EqualValues(t, 2, charges.Load(), "one failure and exactly one success")
	require.EqualValues(t, 3, polls.Load(), "a billing retry must reuse stored final measurements")
	// A late result may arrive after a crashed worker's lease or manual review.
	owner.TaskID = "video:late"
	require.NoError(t, w.Track(ctx, owner, j.VideoRelaySnapshot))
	exec("UPDATE video_relay_settlements SET created_at=NOW()-INTERVAL '25 hours' WHERE task_id=$1", owner.TaskID)
	w.poll = func(ctx context.Context, job videoRelayJob) (*OpenAIForwardResult, error) {
		return nil, errors.New("not ready")
	}
	due()
	one()
	require.Equal(t, "review", state())
	_, err = w.OwnerAccount(ctx, owner.UserID, owner.APIKeyID, owner.GroupID, owner.TaskID)
	require.ErrorIs(t, err, sql.ErrNoRows, "reconciliation should not extend the public binding")
	worked, err := w.runOne(ctx)
	require.NoError(t, err)
	require.False(t, worked, "review should not poll continuously")
	w.poll = func(_ context.Context, job videoRelayJob) (*OpenAIForwardResult, error) {
		final := testRelayFinal()
		final.ResponseID = job.TaskID
		return final, nil
	}
	due()
	one()
	require.Equal(t, "ready", state())
	one()
	require.Equal(t, "billed", state())
	owner.TaskID = "video:cancelled"
	require.NoError(t, w.Track(ctx, owner, j.VideoRelaySnapshot))
	require.NoError(t, w.Observe(ctx, owner, &OpenAIForwardResult{ResponseID: owner.TaskID, VideoTaskFailed: true}))
	require.Equal(t, "failed", state())
	due()
	worked, err = w.runOne(ctx)
	require.NoError(t, err)
	require.False(t, worked)
	require.EqualValues(t, 3, charges.Load())
	owner.TaskID = "video:unresolved"
	require.NoError(t, w.Track(ctx, owner, j.VideoRelaySnapshot))
	exec("UPDATE video_relay_settlements SET created_at=NOW()-INTERVAL '8 days' WHERE task_id=$1", owner.TaskID)
	w.poll = func(context.Context, videoRelayJob) (*OpenAIForwardResult, error) {
		return nil, errors.New("still missing")
	}
	due()
	one()
	var stopped bool
	require.NoError(t, db.QueryRow("SELECT NOT isfinite(next_attempt_at) FROM video_relay_settlements WHERE task_id=$1", owner.TaskID).Scan(&stopped))
	require.True(t, stopped)
	exec("UPDATE video_relay_settlements SET updated_at=NOW()-INTERVAL '31 days'")
	w.prune(ctx)
	var left int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM video_relay_settlements").Scan(&left))
	require.Equal(t, 1, left)
	require.Equal(t, "review", state())
}
