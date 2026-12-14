//go:build unit

package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type testMuseLedger struct {
	mu       sync.Mutex
	pending  service.GrokVideoPendingBilling
	claimed  bool
	calls    int
	failure  error
	recorded *service.OpenAIRecordUsageInput
}

func newMuseLedger() *testMuseLedger {
	price := 0.02
	return &testMuseLedger{pending: service.GrokVideoPendingBilling{
		BillingModel: service.MuseVideoModel, UpstreamModel: service.MuseVideoModel,
		VideoDurationSeconds: 5, MusePricePerSecond: &price,
	}}
}

func (l *testMuseLedger) LoadGrokVideoPendingBilling(_ context.Context, id string, userID, keyID int64) (*service.GrokVideoPendingBilling, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if id != "muse:task_1" || userID != 77 || keyID != 21 {
		return nil, nil
	}
	p := l.pending
	return &p, nil
}

func (l *testMuseLedger) StoreGrokVideoPendingBilling(_ context.Context, _ string, _, _ int64, p service.GrokVideoPendingBilling) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pending = p
	return nil
}

func (l *testMuseLedger) ClaimGrokVideoBilling(context.Context, string, int64, int64) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.claimed {
		return false, nil
	}
	l.claimed = true
	return true, nil
}

func (l *testMuseLedger) ReleaseGrokVideoBilling(context.Context, string, int64, int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.claimed = false
	return nil
}

func (l *testMuseLedger) RecordUsage(_ context.Context, input *service.OpenAIRecordUsageInput) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	l.recorded = input
	return l.failure
}

func museVideoUsage(key *service.APIKey, duration int) *service.OpenAIRecordUsageInput {
	return &service.OpenAIRecordUsageInput{APIKey: key, Result: &service.OpenAIForwardResult{
		ResponseID: "muse:task_1", VideoCount: 1, VideoDurationSeconds: duration,
	}}
}

func TestMuseSettlementConcurrentPolls(t *testing.T) {
	l := newMuseLedger()
	group := &service.Group{Platform: service.PlatformMuse, VideoModelPrices: map[string]map[string]float64{"muse-video": {"default": 1.0}}}
	key := &service.APIKey{ID: 21, Group: group}
	var wg sync.WaitGroup
	ctx := t.Context()
	for range 32 {
		wg.Go(func() { _ = settleMuseVideo(ctx, l, museVideoUsage(key, 0), 77) })
	}
	wg.Wait()
	require.NoError(t, settleMuseVideo(ctx, l, museVideoUsage(key, 0), 77))
	require.Equal(t, 1, l.calls)
	require.True(t, l.pending.MuseBilled)
	require.Equal(t, "grok-video:muse:task_1", l.recorded.Result.RequestID)
	require.Equal(t, 5, l.recorded.Result.VideoDurationSeconds)
	require.Equal(t, 0.02, l.recorded.APIKey.Group.VideoModelPrices["muse-video"]["default"])
	require.Equal(t, 1.0, key.Group.VideoModelPrices["muse-video"]["default"])
}

func TestMuseSettlementFailureAndRetry(t *testing.T) {
	l := newMuseLedger()
	key := &service.APIKey{ID: 21, Group: &service.Group{Platform: service.PlatformMuse}}
	l.failure = errors.New("billing unavailable")
	require.ErrorIs(t, settleMuseVideo(t.Context(), l, museVideoUsage(key, 8), 77), l.failure)
	require.False(t, l.claimed)
	require.False(t, l.pending.MuseBilled)
	first := l.recorded.Result.RequestID
	l.failure = nil
	require.NoError(t, settleMuseVideo(t.Context(), l, museVideoUsage(key, 8), 77))
	require.Equal(t, first, l.recorded.Result.RequestID)
	require.Equal(t, 8, l.recorded.Result.VideoDurationSeconds)
	require.True(t, l.pending.MuseBilled)
	require.NoError(t, settleMuseVideo(t.Context(), l, museVideoUsage(key, 8), 77))
	require.Equal(t, 2, l.calls)
}

func TestMuseSettlementRequiresOwnerAndPrice(t *testing.T) {
	l := newMuseLedger()
	key := &service.APIKey{ID: 21, Group: &service.Group{Platform: service.PlatformMuse}}
	require.Error(t, settleMuseVideo(t.Context(), l, museVideoUsage(key, 5), 78))
	key.ID = 22
	require.Error(t, settleMuseVideo(t.Context(), l, museVideoUsage(key, 5), 77))
	key.ID = 21
	l.pending.MusePricePerSecond = nil
	require.Error(t, settleMuseVideo(t.Context(), l, museVideoUsage(key, 5), 77))
	require.Zero(t, l.calls)
	require.False(t, l.claimed)
}

func TestMuseHTTPVideoLifecycle(t *testing.T) {
	h, slots, bindings, up := newGrokMediaSlotHandler(t, false, false, service.PlatformMuse)
	gid := int64(24)
	group := &service.Group{ID: gid, Platform: service.PlatformMuse, RateMultiplier: 1, AllowImageGeneration: true}
	key := &service.APIKey{ID: 20, UserID: 10, GroupID: &gid, Group: group, User: &service.User{ID: 10}}
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), key)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID, Concurrency: 5})
	})
	engine.POST("/v1/videos", func(c *gin.Context) { h.MuseMedia(c, service.MuseVideoCreate) })
	engine.GET("/v1/videos/:request_id", func(c *gin.Context) { h.MuseMedia(c, service.MuseVideoStatus) })
	state := "queued"
	var mediaReads int
	var owner int64
	up.call = func(req *http.Request, accountID int64) (*http.Response, error) {
		var data string
		if req.URL.Path == "/v1/media/clip.mp4" {
			mediaReads++
			require.Equal(t, owner, accountID)
			require.Equal(t, http.MethodGet, req.Method)
			require.Equal(t, "bytes=0-65535", req.Header.Get("Range"))
			require.Empty(t, req.Header.Get("Authorization"))
			require.True(t, service.HTTPUpstreamRedirectsDisabled(req.Context()))
			require.True(t, service.HTTPUpstreamPublicHostsOnly(req.Context()))
			// Missing headers must not prevent billing or successful delivery.
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
		}
		if req.Method == http.MethodPost {
			require.Equal(t, "https://muse.example/v1/videos", req.URL.String())
			owner = accountID
			data = `{"id":"task_42","status":"queued"}`
		} else {
			require.Equal(t, owner, accountID)
			require.Equal(t, "https://muse.example/v1/videos/task_42", req.URL.String())
			data = `{"status":"` + state + `","url":"/v1/media/clip.mp4","video":{"url":"/v1/media/clip.mp4"}}`
			if state == "succeeded" {
				data = `{"status":"succeeded","result":{"url":"/v1/media/clip.mp4"}}`
			}
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(data))}, nil
	}
	do := func(method, path string, want int) string {
		t.Helper()
		var r io.Reader
		if method == http.MethodPost {
			r = strings.NewReader(`{"prompt":"kitten","size":"16:9","duration":7}`)
		}
		req := httptest.NewRequest(method, path, r)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		require.Equal(t, want, w.Code, w.Body.String())
		slots.assertReleased(t)
		return w.Body.String()
	}
	do("POST", "/v1/videos", 400)
	require.Zero(t, up.calls)
	group.VideoModelPrices = map[string]map[string]float64{"muse-video": {"default": 0.02}}
	group.AllowImageGeneration = false
	do("POST", "/v1/videos", 403)
	require.Zero(t, up.calls)
	group.AllowImageGeneration = true
	require.Contains(t, do("POST", "/v1/videos", 200), "task_42")
	require.Len(t, bindings.pending, 1)
	require.Empty(t, bindings.billed)
	key.ID = 30
	do("GET", "/v1/videos/task_42", 404)
	key.ID = 20
	do("GET", "/v1/videos/task_wrong", 404)
	require.Equal(t, 1, up.calls)
	require.NotContains(t, do("GET", "/v1/videos/task_42", 200), "clip.mp4")
	require.Empty(t, bindings.billed)
	group.VideoModelPrices = nil
	for _, success := range []string{"completed", "succeeded"} {
		state = success
		require.Contains(t, do("GET", "/v1/videos/task_42", 200), "https://muse.example/v1/media/clip.mp4")
		require.Len(t, bindings.billed, 1)
		require.Equal(t, 1, mediaReads, "duplicate polls cannot trigger more media reads")
	}
}
