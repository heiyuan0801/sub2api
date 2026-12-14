package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Muse2API accepts JSON image references on /images/generations. It has no
// separate multipart /images/edits or /videos/.../content API.
func (h *OpenAIGatewayHandler) MuseMedia(c *gin.Context, endpoint service.GrokMediaEndpoint) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key.Group == nil || key.Group.Platform != service.PlatformMuse || !endpoint.IsMuse() {
		h.errorResponse(c, http.StatusForbidden, "permission_error", "Muse media requires a Muse group")
		return
	}
	task := ""
	if endpoint == service.MuseImageCreate {
		if !strings.HasSuffix(c.FullPath(), "/images/generations") {
			h.errorResponse(c, http.StatusNotFound, "not_found_error", "Use /v1/images/generations with an image reference")
			return
		}
		setActualUpstreamEndpoint(c, EndpointImagesGenerations)
	} else {
		setActualUpstreamEndpoint(c, EndpointVideos)
		if endpoint == service.MuseVideoStatus {
			task = service.MuseTaskKey(c.Param("request_id"))
			if task == "" || !strings.HasSuffix(c.FullPath(), "/videos/:request_id") {
				h.errorResponse(c, http.StatusNotFound, "not_found_error", "Video request not found")
				return
			}
		}
	}
	h.handleGrokMedia(c, endpoint, task)
}

func (h *OpenAIGatewayHandler) finishMuseMedia(c *gin.Context, log *zap.Logger, key *service.APIKey, subject middleware.AuthSubject, sub *service.UserSubscription, account *service.Account, endpoint service.GrokMediaEndpoint, reply *service.MuseMediaResponse, body []byte, started string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 30*time.Second)
	defer cancel()
	result := reply.Result
	id := result.ResponseID
	var err error
	switch endpoint {
	case service.MuseVideoCreate:
		pending := service.GrokVideoPendingBilling{
			Model: service.MuseVideoModel, BillingModel: service.MuseVideoModel, UpstreamModel: result.UpstreamModel,
			VideoDurationSeconds: result.VideoDurationSeconds, CreatedAt: started,
			MusePricePerSecond: service.LookupVideoModelPrice(key.Group.VideoModelPrices, service.MuseVideoModel, ""),
		}
		err = h.gatewayService.StoreGrokVideoPendingBilling(ctx, id, subject.UserID, key.ID, pending)
		if err == nil {
			err = h.gatewayService.BindGrokMediaVideoRequestAccount(ctx, key.GroupID, id, subject.UserID, key.ID, account.ID)
		}
	case service.MuseVideoStatus:
		if result.VideoCount > 0 {
			input, _ := h.mediaUsageInput(c, key, sub, account, result, service.MuseVideoModel, nil, id)
			err = settleMuseVideo(ctx, h.gatewayService, input, subject.UserID)
		}
	case service.MuseImageCreate:
		recordGrokMediaUsage(c, h, log, key, subject, sub, account, result, service.MuseImageModel, body, "")
	}
	if err != nil {
		log.Warn("muse.video_accounting_failed", zap.String("task", id), zap.Error(err))
		c.Header("Retry-After", "5")
		h.errorResponse(c, http.StatusServiceUnavailable, "api_error", "Unable to confirm video task or billing")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Data(reply.Status, "application/json", reply.Body)
}

type museLedger interface {
	LoadGrokVideoPendingBilling(context.Context, string, int64, int64) (*service.GrokVideoPendingBilling, error)
	StoreGrokVideoPendingBilling(context.Context, string, int64, int64, service.GrokVideoPendingBilling) error
	ClaimGrokVideoBilling(context.Context, string, int64, int64) (bool, error)
	ReleaseGrokVideoBilling(context.Context, string, int64, int64) error
	RecordUsage(context.Context, *service.OpenAIRecordUsageInput) error
}

// The create-time snapshot is mandatory. A failed charge must not reveal a
// public URL, and a concurrent poll must not mistake an in-flight claim for a
// committed charge. The durable request ID remains the same across retries.
func settleMuseVideo(ctx context.Context, ledger museLedger, input *service.OpenAIRecordUsageInput, userID int64) error {
	result, key := input.Result, input.APIKey
	id := result.ResponseID
	pending, err := ledger.LoadGrokVideoPendingBilling(ctx, id, userID, key.ID)
	if err != nil {
		return err
	}
	if pending == nil || pending.BillingModel != service.MuseVideoModel || pending.MusePricePerSecond == nil || pending.VideoDurationSeconds <= 0 {
		return errors.New("missing Muse task billing snapshot")
	}
	if pending.MuseBilled {
		return nil
	}
	claimed, err := ledger.ClaimGrokVideoBilling(ctx, id, userID, key.ID)
	if err != nil {
		return err
	}
	if !claimed {
		// A concurrent poll may have completed between our read and claim.
		latest, readErr := ledger.LoadGrokVideoPendingBilling(ctx, id, userID, key.ID)
		if readErr != nil {
			return readErr
		}
		if latest != nil && latest.MuseBilled {
			return nil
		}
		return errors.New("another Muse settlement is in progress")
	}
	result.Model = service.MuseVideoModel
	result.BillingModel = pending.BillingModel
	result.UpstreamModel = pending.UpstreamModel
	result.RequestID = service.StableGrokVideoBillingRequestID(id)
	if result.VideoDurationSeconds <= 0 {
		result.VideoDurationSeconds = pending.VideoDurationSeconds
	}
	if d := service.GrokVideoE2EDuration(pending.CreatedAt, time.Now()); d > 0 {
		result.Duration = d
	}
	// Do not mutate the shared API key / group snapshot.
	group := *key.Group
	group.VideoModelPrices = map[string]map[string]float64{service.MuseVideoModel: {service.MuseVideoPriceTier: *pending.MusePricePerSecond}}
	billingKey := *key
	billingKey.Group = &group
	input.APIKey = &billingKey
	if err = ledger.RecordUsage(ctx, input); err == nil {
		pending.MuseBilled = true
		err = ledger.StoreGrokVideoPendingBilling(ctx, id, userID, key.ID, *pending)
	}
	if err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		return errors.Join(err, ledger.ReleaseGrokVideoBilling(cleanup, id, userID, key.ID))
	}
	return nil
}
