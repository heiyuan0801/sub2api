//go:build unit

package service

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func museTestAccount() *Account {
	return &Account{
		ID: 37, Platform: PlatformMuse, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "m2a_test", "base_url": "https://muse.example/v1"},
	}
}

func TestMuseAccount(t *testing.T) {
	a := museTestAccount()
	require.NoError(t, validateMuseCredentials(a.Type, a.Credentials))
	require.Equal(t, APIProtocolAdaptive, a.GetAPIProtocol())
	require.True(t, a.UsesNativeCNResponses())
	for _, protocol := range []string{APIProtocolChatCompletions, APIProtocolResponses} {
		require.Equal(t, "https://muse.example/v1", a.GetCNProtocolBaseURL(protocol))
	}
	require.True(t, a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityMuseMedia))
	require.Equal(t, []string{"muse-spark", "muse-image", "muse-video"}, defaultModelsListCandidateIDs(PlatformMuse))
	require.Error(t, validateMuseCredentials(AccountTypeOAuth, a.Credentials))
	delete(a.Credentials, "api_key")
	require.Error(t, validateMuseCredentials(a.Type, a.Credentials))
	require.False(t, a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityMuseMedia))
	a.Credentials = map[string]any{"api_key": "k"}
	require.Empty(t, a.GetOpenAIBaseURL())
	for _, address := range []string{"https://user:pass@muse.example/v1", "https://muse.example/v1?key=abc", "file:///v1"} {
		a.Credentials["base_url"] = address
		require.Error(t, validateMuseCredentials(a.Type, a.Credentials))
	}
	delete(a.Credentials, "base_url")
	require.Error(t, validateMuseCredentials(a.Type, a.Credentials))
}

func TestMuseMediaForward(t *testing.T) {
	a := museTestAccount()
	up := &grokMediaContentUpstreamStub{}
	s := &OpenAIGatewayService{httpUpstream: up, cfg: &config.Config{}}
	forward := func(endpoint GrokMediaEndpoint, path, input, task, upstreamBody string) *MuseMediaResponse {
		t.Helper()
		info, body, err := ParseMuseRequest(endpoint, "application/json; charset=utf-8", []byte(input))
		require.NoError(t, err)
		up.response = grokMediaContentStatusResponse(upstreamBody)
		c, w := grokMediaContentTestContext(endpoint.httpMethod(), path, nil)
		reply, err := s.ForwardMuseMedia(t.Context(), c, a, endpoint, task, info, body)
		require.NoError(t, err)
		require.Empty(t, w.Body.String(), "must wait for task binding or settlement")
		require.Equal(t, "https://muse.example"+path, up.request.URL.String())
		require.Equal(t, "Bearer m2a_test", up.request.Header.Get("Authorization"))
		return reply
	}

	created := forward(MuseVideoCreate, "/v1/videos", `{"prompt":"kitten","image":"https://media.example/cat.jpg","size":"16:9"}`, "", `{"id":"task_123","status":"queued","url":"/v1/media/hidden.mp4","video":{"url":"/v1/media/hidden.mp4"},"result":{"url":"/v1/media/hidden.mp4"}}`)
	require.Equal(t, "POST", up.request.Method)
	data, err := io.ReadAll(up.request.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"prompt":"kitten","model":"muse-video","image":"https://media.example/cat.jpg","duration":5,"size":"16:9"}`, string(data))
	require.JSONEq(t, `{"id":"task_123","status":"queued"}`, string(created.Body))
	require.Equal(t, 5, created.Result.VideoDurationSeconds)
	require.Equal(t, 0, created.Result.VideoCount)
	require.Equal(t, "muse:task_123", created.Result.ResponseID)
	poll := func(response string) *MuseMediaResponse {
		return forward(MuseVideoStatus, "/v1/videos/task_123", "", created.Result.ResponseID, response)
	}
	for _, state := range []string{"queued", "processing", "running", "failed", "canceled"} {
		reply := poll(`{"status":"` + state + `","url":"/v1/media/hidden.mp4","video":{"url":"/v1/media/hidden.mp4"},"result":{"url":"/v1/media/hidden.mp4"}}`)
		require.Equal(t, "GET", up.request.Method)
		require.Zero(t, reply.Result.VideoCount)
		require.NotContains(t, string(reply.Body), "hidden.mp4")
	}
	done := poll(`{"status":"succeeded","result":{"url":"/v1/media/cat.mp4","duration":23}}`)
	require.Equal(t, 1, done.Result.VideoCount)
	require.Equal(t, 23, done.Result.VideoDurationSeconds)
	require.Equal(t, "https://muse.example/v1/media/cat.mp4", gjson.GetBytes(done.Body, "result.url").String())
	done = poll(`{"status":"succeeded","result":{"url":"https://cdn.example/cat.mp4"}}`)
	require.Zero(t, done.Result.VideoDurationSeconds, "use snapshot, not a fabricated duration")
	require.Equal(t, "https://cdn.example/cat.mp4", gjson.GetBytes(done.Body, "result.url").String())
	done = poll(`{"id":"task_123","status":"completed","progress":100,"elapsed":80.1,"account":"private","api_prompt":"private","url":"/v1/media/clip.mp4","video":{"url":"/v1/media/clip.mp4"}}`)
	require.Equal(t, 1, done.Result.VideoCount)
	require.Zero(t, done.Result.VideoDurationSeconds)
	require.Equal(t, 80100, done.Result.VideoMetadata.GenerationMs)
	require.Zero(t, done.Result.VideoMetadata.DurationMs)
	require.Equal(t, "succeeded", gjson.GetBytes(done.Body, "status").String())
	require.Equal(t, int64(100), gjson.GetBytes(done.Body, "progress").Int())
	require.NotContains(t, string(done.Body), "private")
	for _, path := range []string{"result.url", "video.url", "url"} {
		require.Equal(t, "https://muse.example/v1/media/clip.mp4", gjson.GetBytes(done.Body, path).String())
	}
	for _, response := range []string{
		`{"status":"completed","video":{"url":"/v1/media/clip.mp4","duration":6}}`,
		`{"status":"completed","url":"/v1/media/clip.mp4","duration":6}`,
	} {
		done = poll(response)
		require.Equal(t, 1, done.Result.VideoCount)
		require.Equal(t, 6, done.Result.VideoDurationSeconds)
		require.Equal(t, "https://muse.example/v1/media/clip.mp4", gjson.GetBytes(done.Body, "result.url").String())
	}
	images := forward(MuseImageCreate, "/v1/images/generations", `{"prompt":"sky","model":"dall-e-3","size":"1:1","n":2}`, "", `{"data":[{"url":"/v1/media/sky.webp"},{"b64_json":"MTIz"}]}`)
	require.Equal(t, 2, images.Result.ImageCount)
	require.Equal(t, MuseImageModel, images.Result.BillingModel)
	require.Equal(t, "https://muse.example/v1/media/sky.webp", gjson.GetBytes(images.Body, "data.0.url").String())
	require.Equal(t, "MTIz", gjson.GetBytes(images.Body, "data.1.b64_json").String())
}

func TestMuseMediaValidation(t *testing.T) {
	for _, body := range []string{`{}`, `{"prompt":" "}`, `{"prompt":"a","duration":-1}`, `{"prompt":"a","duration":0}`, `{"prompt":"a","duration":1.6}`, `{"prompt":"a","n":2}`, `{"prompt":"a","duration":2147483648}`} {
		_, _, err := ParseMuseRequest(MuseVideoCreate, "application/json", []byte(body))
		require.Error(t, err, body)
	}
	info, body, err := ParseMuseRequest(MuseVideoCreate, "application/json", []byte(`{"model":"gpt-4o","duration":1,"duration":25,"prompt":"hi","image_url":"https://media.example/a.jpg"}`))
	require.NoError(t, err)
	require.Equal(t, MuseVideoModel, info.Model)
	require.Equal(t, 25, info.DurationSeconds)
	require.Equal(t, 25, int(gjson.GetBytes(body, "duration").Int()))
	require.Contains(t, string(info.ModerationBody()), "https://media.example/a.jpg")
	for _, id := range []string{"", "/foo", "..", "abc?abc", "%2F", "muse:another"} {
		require.Empty(t, MuseTaskKey(id))
	}
	for _, response := range []string{`{"id":"task_2","status":"running"}`, `{"status":"succeeded"}`, `{"status":"completed"}`, `{"status":"completed","video":{"url":"/admin/accounts"}}`, `{"status":"completed","url":"file:///v1/media/clip.mp4"}`, `{"status":"succeeded","result":{"url":"/admin/accounts"}}`, `{"status":"succeeded","result":{"url":"file:///v1/media/a.mp4"}}`} {
		_, err := parseMuseResponse("https://muse.example/v1", MuseVideoStatus, "muse:task_1", []byte(response), &OpenAIForwardResult{})
		require.Error(t, err, response)
	}
}

func TestMuseVideoPricePerSecond(t *testing.T) {
	s := &OpenAIGatewayService{billingService: &BillingService{}}
	group := &Group{Platform: PlatformMuse}
	key := &APIKey{Group: group}
	require.Nil(t, LookupVideoModelPrice(group.VideoModelPrices, MuseVideoModel, ""))
	for _, unit := range []float64{0.02, 0} {
		group.VideoModelPrices = NormalizeVideoModelPrices(map[string]map[string]float64{MuseVideoModel: {MuseVideoPriceTier: unit}})
		p := LookupVideoModelPrice(group.VideoModelPrices, MuseVideoModel, "16:9")
		require.NotNil(t, p)
		require.Equal(t, unit, *p)
		for _, seconds := range []int{5, 23} {
			result := &OpenAIForwardResult{VideoCount: 1, VideoDurationSeconds: seconds, VideoResolution: "16:9"}
			cost := s.calculateOpenAIVideoCost(t.Context(), MuseVideoModel, key, result, 0.5)
			require.InDelta(t, unit*float64(seconds), cost.TotalCost, 1e-9)
			require.InDelta(t, unit*float64(seconds)*0.5, cost.ActualCost, 1e-9)
		}
	}
	require.Equal(t, 5, NormalizeVideoBillingDurationSecondsForModel(MuseVideoModel, 0))
	require.Empty(t, NormalizeVideoBillingResolutionForModel(MuseVideoModel, "16:9"))
}

func TestMuseTaskBinding(t *testing.T) {
	s := &OpenAIGatewayService{cache: &stubGatewayCache{}}
	gid := int64(3)
	task := MuseTaskKey("task_123")
	require.NoError(t, s.BindGrokMediaVideoRequestAccount(t.Context(), &gid, task, 45, 71, 9))
	got, err := s.ResolveGrokMediaVideoRequestAccount(t.Context(), &gid, task, 45, 71)
	require.NoError(t, err)
	require.Equal(t, int64(9), got)
	for _, ids := range [][2]int64{{46, 71}, {45, 72}} {
		got, err = s.ResolveGrokMediaVideoRequestAccount(t.Context(), &gid, task, ids[0], ids[1])
		require.Error(t, err)
		require.Zero(t, got)
	}
}

func TestMuseUsageLogAndReservationAgree(t *testing.T) {
	for _, tc := range []struct {
		name                                  string
		price, groupRate, videoRate, expected float64
		independent                           bool
	}{
		{"group rate", 0.02, 0.5, 1, 0.05, false},
		{"independent rate", 0.02, 0, 2, 0.20, true},
		{"explicit free tier", 0, 1, 1, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := int64(312)
			key := &APIKey{ID: 21, GroupID: &id, User: &User{ID: 77}, Group: &Group{
				ID: id, Platform: PlatformMuse, RateMultiplier: tc.groupRate,
				VideoRateIndependent: tc.independent, VideoRateMultiplier: tc.videoRate,
				ImageRateIndependent: true, ImageRateMultiplier: 10,
				VideoModelPrices: map[string]map[string]float64{MuseVideoModel: {MuseVideoPriceTier: tc.price}},
			}}
			deps := inflightEstimateDeps{billing: &BillingService{}}
			estimate, ok := deps.estimate(t.Context(), key, InflightEstimateRequest{Model: MuseVideoModel, Kind: InflightEstimateVideo, VideoDurationSeconds: 5})
			require.True(t, ok)
			require.InDelta(t, tc.expected, estimate, 1e-10)
			repo := &openAIRecordUsageLogRepoStub{inserted: true}
			s := newOpenAIRecordUsageServiceForTest(repo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			s.resolver = newOpenAIImageChannelPricingResolverForTest(t, id, MuseVideoModel, 0.9)
			err := s.RecordUsage(t.Context(), &OpenAIRecordUsageInput{
				APIKey: key, User: key.User, Account: museTestAccount(),
				Result: &OpenAIForwardResult{Model: MuseVideoModel, BillingModel: MuseVideoModel, ResponseID: MuseTaskKey("task_123"),
					RequestID: StableGrokVideoBillingRequestID(MuseTaskKey("task_123")), VideoCount: 1, VideoDurationSeconds: 5,
					VideoMetadata: museStatusMetadata([]byte(`{"elapsed":80.1,"video":{"width":1280,"height":720}}`), 6)},
			})
			require.NoError(t, err)
			log := repo.lastLog
			require.NotNil(t, log)
			require.Equal(t, "grok-video:muse:task_123", log.RequestID)
			require.InDelta(t, tc.expected, log.ActualCost, 1e-10)
			require.InDelta(t, tc.price*5, log.TotalCost, 1e-10)
			require.Nil(t, log.VideoResolution)
			require.Equal(t, 1280, log.VideoMetadata.Width)
			require.Equal(t, 720, log.VideoMetadata.Height)
			require.Equal(t, 80100, log.VideoMetadata.GenerationMs)
			require.Equal(t, 6000, log.VideoMetadata.DurationMs)
			require.Equal(t, 5, *log.VideoDurationSeconds)
			require.Equal(t, string(BillingModeVideo), *log.BillingMode)
		})
	}
}

func TestMuseNativeTextEndpoints(t *testing.T) {
	for _, tt := range []struct{ path, body, contentType, reply string }{
		{
			"/v1/responses", `{"model":"muse-spark","input":"hello","stream":false}`,
			"application/json", `{"id":"resp_muse","model":"muse-spark","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":9,"output_tokens":4}}`,
		},
		{
			"/v1/chat/completions", `{"model":"muse-spark","messages":[{"role":"user","content":"hello"}],"stream":true}`,
			"text/event-stream", `data: {"id":"chatcmpl_1","object":"chat.completion.chunk","model":"muse-spark","choices":[{"index":0,"delta":{"content":"ok"}}]}

data: {"id":"chatcmpl_1","object":"chat.completion.chunk","model":"muse-spark","choices":[],"usage":{"prompt_tokens":9,"completion_tokens":4,"total_tokens":13}}

data: [DONE]

`,
		},
	} {
		t.Run(tt.path, func(t *testing.T) {
			c, w := grokMediaContentTestContext(http.MethodPost, tt.path, nil)
			c.Request.Header.Set("Content-Type", "application/json")
			up := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: 200, Header: http.Header{"Content-Type": {tt.contentType}},
				Body: io.NopCloser(strings.NewReader(tt.reply)),
			}}
			s := openAIClientToolsTestService(up)
			var result *OpenAIForwardResult
			var err error
			if tt.path == "/v1/responses" {
				result, err = s.Forward(t.Context(), c, museTestAccount(), []byte(tt.body))
			} else {
				result, err = s.ForwardAsChatCompletions(t.Context(), c, museTestAccount(), []byte(tt.body), "", "")
			}
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, "https://muse.example"+tt.path, up.lastReq.URL.String())
			require.Equal(t, "Bearer m2a_test", up.lastReq.Header.Get("Authorization"))
			require.Equal(t, "muse-spark", gjson.GetBytes(up.lastBody, "model").String())
			require.Contains(t, w.Body.String(), "ok")
			require.Equal(t, 4, result.Usage.OutputTokens)
			if tt.contentType == "text/event-stream" {
				require.Contains(t, w.Body.String(), "[DONE]")
			}
		})
	}
}

func TestMuseImageUsageChargesForDeliveredImages(t *testing.T) {
	id := int64(321)
	rate := 0.01
	repo := &openAIRecordUsageLogRepoStub{inserted: true}
	s := newOpenAIRecordUsageServiceForTest(repo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	err := s.RecordUsage(t.Context(), &OpenAIRecordUsageInput{
		APIKey: &APIKey{ID: 535, GroupID: &id, Group: &Group{
			ID: id, Platform: PlatformMuse, RateMultiplier: 0.5, ImagePrice1K: &rate, ImagePrice2K: &rate, ImagePrice4K: &rate,
		}},
		Account: museTestAccount(), User: &User{ID: 45},
		Result: &OpenAIForwardResult{Model: MuseImageModel, BillingModel: MuseImageModel, RequestID: "muse_image_req", ImageCount: 2, ImageEndpoint: true},
	})
	require.NoError(t, err)
	require.NotNil(t, repo.lastLog)
	require.InDelta(t, 0.02, repo.lastLog.TotalCost, 1e-10)
	require.InDelta(t, 0.01, repo.lastLog.ActualCost, 1e-10)
}
