package handler

import (
	"context"
	"errors"
	"time"

	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// VideoRelayGeneration handles standard OpenAI-compatible async video creation
// (`POST /v1/videos`, `POST /v1/videos/generations`) for aggregated AI Video groups.
func (h *OpenAIGatewayHandler) VideoRelayGeneration(c *gin.Context) {
	setActualUpstreamEndpoint(c, EndpointVideos)
	h.handleGrokMedia(c, service.VideoRelayEndpointCreate, "")
}

// VideoRelayStatus handles standard OpenAI-compatible async video task polling
// (`GET /v1/videos/:request_id`) for aggregated AI Video groups.
func (h *OpenAIGatewayHandler) VideoRelayStatus(c *gin.Context) {
	setActualUpstreamEndpoint(c, EndpointVideos)
	taskID := service.VideoRelayTaskKey(c.Param("request_id"))
	h.handleGrokMedia(c, service.VideoRelayEndpointStatus, taskID)
}

// VideoRelayContent streams completed video artifacts (`GET /v1/videos/:request_id/content`)
// directly from the task's bound upstream account for aggregated AI Video groups.
func (h *OpenAIGatewayHandler) VideoRelayContent(c *gin.Context) {
	setActualUpstreamEndpoint(c, EndpointVideos)
	taskID := service.VideoRelayTaskKey(c.Param("request_id"))
	h.handleGrokMedia(c, service.VideoRelayEndpointContent, taskID)
}

// HasVideoRelayTaskBinding reports whether requestID belongs to a task created through
// the aggregated AI Video relay (used to disambiguate composite-group lookups between
// Grok video tasks and AI Video relay tasks).
func (h *OpenAIGatewayHandler) HasVideoRelayTaskBinding(c *gin.Context, requestID string) bool {
	if h == nil || h.gatewayService == nil || c == nil {
		return false
	}
	taskKey := service.VideoRelayTaskKey(requestID)
	if taskKey == "" {
		return false
	}
	apiKey, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil {
		return false
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		return false
	}
	accountID, err := h.resolveMediaOwner(c.Request.Context(), apiKey, taskKey, subject.UserID, true)
	return err == nil && accountID > 0
}

type videoRelayLedger interface {
	Track(context.Context, service.VideoRelayOwner, service.VideoRelaySnapshot) error
	Observe(context.Context, service.VideoRelayOwner, *service.OpenAIForwardResult) error
	OwnerAccount(context.Context, int64, int64, int64, string) (int64, error)
}

func (h *OpenAIGatewayHandler) resolveMediaOwner(ctx context.Context, key *service.APIKey, task string, userID int64, relay bool) (int64, error) {
	id, err := h.gatewayService.ResolveGrokMediaVideoRequestAccount(ctx, key.GroupID, task, userID, key.ID)
	if relay && (err != nil || id <= 0) && h.videoSettlements != nil && key.GroupID != nil {
		// Restart, cache eviction or a slow upstream must not lose the task owner.
		return h.videoSettlements.OwnerAccount(ctx, userID, key.ID, *key.GroupID, task)
	}
	return id, err
}

func videoOwner(key *service.APIKey, userID, accountID int64, taskID string) service.VideoRelayOwner {
	owner := service.VideoRelayOwner{UserID: userID, APIKeyID: key.ID, AccountID: accountID, TaskID: taskID}
	if key.GroupID != nil {
		owner.GroupID = *key.GroupID
	}
	return owner
}

func (h *OpenAIGatewayHandler) forwardTrackedVideo(
	ctx context.Context, c *gin.Context, log *zap.Logger, key *service.APIKey, userID int64, sub *service.UserSubscription,
	account *service.Account, endpoint service.GrokMediaEndpoint, id string, body []byte, contentType, model, platform, startedAt string,
) (*service.OpenAIForwardResult, error) {
	if h.videoSettlements == nil {
		return nil, errors.New("video settlement ledger unavailable")
	}
	onCreate := func(r *service.OpenAIForwardResult) error {
		owner := videoOwner(key, userID, account.ID, r.ResponseID)
		snapshot := service.VideoRelaySnapshot{
			GrokVideoPendingBilling: service.GrokVideoPendingBilling{
				Model: model, BillingModel: firstNonEmptyString(r.BillingModel, model), UpstreamModel: r.UpstreamModel,
				OriginalModel: clientRequestedModel(c, model), CreatedAt: startedAt,
				VideoResolution: r.VideoResolution, VideoDurationSeconds: r.VideoDurationSeconds,
				VideoHasReferenceVideo: r.VideoHasReferenceVideo,
			},
			QuotaPlatform: platform, InboundEndpoint: GetInboundEndpoint(c), UpstreamEndpoint: GetUpstreamEndpoint(c, account.Platform),
		}
		if sub != nil {
			snapshot.SubscriptionID = sub.ID
		}
		// The provider has already accepted the job. Disconnects must not
		// cancel persistence, and a retry only repeats the idempotent INSERT.
		storeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := h.videoSettlements.Track(storeCtx, owner, snapshot); err != nil {
			if retryErr := h.videoSettlements.Track(storeCtx, owner, snapshot); retryErr != nil {
				log.Error("video_relay.track_failed", zap.Int64("account_id", account.ID), zap.String("task", owner.TaskID), zap.Error(retryErr))
				return retryErr
			}
		}
		if err := h.gatewayService.BindGrokMediaVideoRequestAccount(storeCtx, key.GroupID, r.ResponseID, userID, key.ID, account.ID); err != nil {
			log.Warn("video_relay.cache_binding_failed", zap.Error(err))
		}
		return nil
	}
	result, err := h.gatewayService.ForwardVideoRelay(ctx, c, account, endpoint, id, body, contentType, onCreate)
	if err == nil && endpoint == service.VideoRelayEndpointStatus && (result.VideoTaskFailed || result.VideoCount > 0) {
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := h.videoSettlements.Observe(saveCtx, videoOwner(key, userID, account.ID, id), result); err != nil {
			log.Warn("video_relay.observation_failed", zap.Error(err))
		}
	}
	return result, err
}
