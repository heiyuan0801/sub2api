package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// The immutable scope is the one selected at submission, including aggregate keys.
// Never use a polling client's current route, subscription or model for billing.
type VideoRelayOwner struct {
	TaskID                               string
	UserID, APIKeyID, GroupID, AccountID int64
}

type VideoRelaySnapshot struct {
	GrokVideoPendingBilling
	SubscriptionID   int64  `json:"subscription_id,omitempty"`
	QuotaPlatform    string `json:"quota_platform"`
	InboundEndpoint  string `json:"inbound_endpoint"`
	UpstreamEndpoint string `json:"upstream_endpoint"`
}

// Persist only normalized metering fields, never arbitrary upstream JSON or URLs.
type videoRelayMeter struct {
	Seconds          int       `json:"seconds"`
	ReferenceSeconds int       `json:"reference_seconds"`
	Resolution       string    `json:"resolution"`
	CompletedAt      time.Time `json:"completed_at"`
}

type videoRelayJob struct {
	VideoRelayOwner
	VideoRelaySnapshot
	Meter     *videoRelayMeter
	Attempts  int
	CreatedAt time.Time
}

func (j videoRelayJob) billableMeter(result *OpenAIForwardResult) *videoRelayMeter {
	if result == nil || result.VideoTaskFailed || result.VideoCount != 1 || result.ResponseID != j.TaskID ||
		(result.VideoUsageState != "" && result.VideoUsageState != "final") {
		return nil
	}
	model := firstNonEmpty(j.BillingModel, j.Model)
	spec, known := LookupVideoModelSpec(videoMeteringModel(model, j.UpstreamModel))
	if spec.AddsReferenceVideoSeconds() &&
		(j.VideoHasReferenceVideo || result.VideoReferenceSeconds > 0) &&
		(result.VideoUsageState != "final" || result.VideoReferenceSeconds <= 0) {
		return nil
	}
	seconds := result.VideoDurationSeconds
	if seconds <= 0 {
		// A requested duration is not metered output. Only clip-priced models
		// may omit the measurement when the length has no effect on the price.
		if !known || !spec.IsPerRequest() {
			return nil
		}
		seconds = j.VideoDurationSeconds
	}
	return &videoRelayMeter{
		Seconds:          seconds,
		ReferenceSeconds: result.VideoReferenceSeconds,
		Resolution:       firstNonEmpty(result.VideoResolution, j.VideoResolution),
		CompletedAt:      time.Now().UTC(),
	}
}

func (j videoRelayJob) result() *OpenAIForwardResult {
	model := firstNonEmpty(j.BillingModel, j.Model)
	meterModel := videoMeteringModel(model, j.UpstreamModel)
	return &OpenAIForwardResult{
		RequestID: StableGrokVideoBillingRequestID(j.TaskID), ResponseID: j.TaskID,
		Model: j.Model, BillingModel: model, UpstreamModel: j.UpstreamModel,
		VideoCount: 1, VideoHasReferenceVideo: j.VideoHasReferenceVideo || j.Meter.ReferenceSeconds > 0,
		VideoResolution:       NormalizeVideoBillingResolutionForModel(meterModel, j.Meter.Resolution),
		VideoDurationSeconds:  NormalizeVideoBillingDurationSecondsForModel(meterModel, j.Meter.Seconds),
		VideoReferenceSeconds: j.Meter.ReferenceSeconds,
		Duration:              GrokVideoE2EDuration(j.GrokVideoPendingBilling.CreatedAt, j.Meter.CompletedAt),
	}
}

// The database is the queue. A pending task can be observed by either a customer
// or a background poll. Only a ready task can enter RecordUsage.
type VideoRelaySettlementWorker struct {
	db     *sql.DB
	poll   func(context.Context, videoRelayJob) (*OpenAIForwardResult, error)
	charge func(context.Context, videoRelayJob) error
	wake   chan struct{}
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func newVideoRelaySettlementWorker(db *sql.DB, gateway *OpenAIGatewayService, keys *APIKeyService) *VideoRelaySettlementWorker {
	w := &VideoRelaySettlementWorker{db: db, wake: make(chan struct{}, 1)}
	w.poll = func(ctx context.Context, j videoRelayJob) (*OpenAIForwardResult, error) {
		account, err := gateway.accountRepo.GetByID(ctx, j.AccountID)
		if err != nil {
			return nil, err
		}
		// Only a GET to the original account. Never resubmit or fail over.
		return gateway.ForwardVideoRelay(ctx, nil, account, VideoRelayEndpointStatus, j.TaskID, nil, "", nil)
	}
	w.charge = func(ctx context.Context, j videoRelayJob) error {
		key, err := keys.apiKeyRepo.GetByID(ctx, j.APIKeyID)
		if errors.Is(err, ErrAPIKeyNotFound) {
			// A key can be soft-deleted after submission. The accepted job still
			// belongs to its original user. Only carry the IDs into RecordUsage:
			// no credential, auth-cache entry or quota to revive for a deleted key.
			user, userErr := keys.userRepo.GetByID(ctx, j.UserID)
			if userErr != nil {
				return userErr
			}
			key = &APIKey{ID: j.APIKeyID, UserID: j.UserID, User: user}
		} else if err != nil {
			return err
		}
		if key == nil || key.ID != j.APIKeyID || key.UserID != j.UserID || key.User == nil || key.User.ID != j.UserID {
			return errors.New("video settlement owner mismatch")
		}
		group, err := keys.groupRepo.GetByIDLite(ctx, j.GroupID)
		if err != nil {
			return err
		}
		if group == nil || group.ID != j.GroupID {
			return errors.New("video settlement original group missing")
		}
		bound := *key
		bound.GroupID, bound.Group = &j.GroupID, group
		account, err := gateway.accountRepo.GetByID(ctx, j.AccountID)
		if err != nil {
			return err
		}
		if account == nil || account.ID != j.AccountID {
			return errors.New("video settlement original account missing")
		}
		var sub *UserSubscription
		if j.SubscriptionID != 0 {
			sub, err = gateway.userSubRepo.GetByID(ctx, j.SubscriptionID)
			if err != nil {
				return err
			}
			if sub == nil || sub.UserID != j.UserID || sub.GroupID != j.GroupID || !group.IsSubscriptionType() {
				return errors.New("video settlement subscription mismatch")
			}
		}
		return gateway.RecordUsage(ctx, &OpenAIRecordUsageInput{
			Result: j.result(), APIKey: &bound, User: key.User, Account: account, Subscription: sub,
			InboundEndpoint: j.InboundEndpoint, UpstreamEndpoint: j.UpstreamEndpoint,
			APIKeyService: keys, QuotaPlatform: j.QuotaPlatform, PricingAt: j.CreatedAt,
			RequestPayloadHash: HashUsageRequestPayload([]byte(j.TaskID)),
			ChannelUsageFields: ChannelUsageFields{OriginalModel: j.OriginalModel, ChannelMappedModel: j.Model},
		})
	}
	return w
}

func (w *VideoRelaySettlementWorker) Track(ctx context.Context, owner VideoRelayOwner, snapshot VideoRelaySnapshot) error {
	if owner.APIKeyID <= 0 || owner.UserID <= 0 || owner.AccountID <= 0 || owner.GroupID <= 0 ||
		!strings.HasPrefix(owner.TaskID, videoRelayTaskPrefix) || strings.TrimSpace(snapshot.Model) == "" {
		return errors.New("invalid video settlement binding")
	}
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	// A retry using the same idempotency key must never reset the original
	// meter, change a binding or resurrect a settled job.
	res, err := w.db.ExecContext(ctx, `INSERT INTO video_relay_settlements
		(api_key_id,task_id,user_id,group_id,account_id,snapshot) VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (api_key_id,task_id) DO NOTHING`,
		owner.APIKeyID, owner.TaskID, owner.UserID, owner.GroupID, owner.AccountID, string(payload))
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 0 {
		return err
	}
	var exists bool
	return w.db.QueryRowContext(ctx, `SELECT true FROM video_relay_settlements
		WHERE api_key_id=$1 AND task_id=$2 AND user_id=$3 AND group_id=$4 AND account_id=$5`,
		owner.APIKeyID, owner.TaskID, owner.UserID, owner.GroupID, owner.AccountID).Scan(&exists)
}

func (w *VideoRelaySettlementWorker) Observe(ctx context.Context, owner VideoRelayOwner, result *OpenAIForwardResult) error {
	if result == nil || result.ResponseID != owner.TaskID || (!result.VideoTaskFailed && result.VideoCount == 0) {
		return nil
	}
	var payload []byte
	err := w.db.QueryRowContext(ctx, `SELECT snapshot FROM video_relay_settlements
		WHERE api_key_id=$1 AND task_id=$2 AND user_id=$3 AND group_id=$4 AND account_id=$5
		AND state IN ('pending','review')`,
		owner.APIKeyID, owner.TaskID, owner.UserID, owner.GroupID, owner.AccountID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	j := videoRelayJob{VideoRelayOwner: owner}
	if err := json.Unmarshal(payload, &j.VideoRelaySnapshot); err != nil {
		return err
	}
	_, err = w.confirm(ctx, j, result)
	return err
}

func (w *VideoRelaySettlementWorker) confirm(ctx context.Context, j videoRelayJob, result *OpenAIForwardResult) (bool, error) {
	if result == nil || result.ResponseID != j.TaskID {
		return false, nil
	}
	state := "failed"
	var measured any
	if !result.VideoTaskFailed {
		meter := j.billableMeter(result)
		if meter == nil {
			return false, nil
		}
		data, err := json.Marshal(meter)
		if err != nil {
			return false, err
		}
		measured, state = string(data), "ready"
	}
	// First terminal observation wins, including across application nodes.
	res, err := w.db.ExecContext(ctx, `UPDATE video_relay_settlements SET
		state=$3, measured=$4, attempts=0, next_attempt_at=NOW(), updated_at=NOW()
		WHERE api_key_id=$1 AND task_id=$2 AND state IN ('pending','review')`,
		j.APIKeyID, j.TaskID, state, measured)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n > 0 && state == "ready" {
		select {
		case w.wake <- struct{}{}:
		default:
		}
	}
	return true, nil
}

func (w *VideoRelaySettlementWorker) start() {
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	for worker := range 2 {
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			nextPrune := time.Now().Add(time.Hour)
			for ctx.Err() == nil {
				if worker == 0 && time.Now().After(nextPrune) {
					w.prune(ctx)
					nextPrune = time.Now().Add(time.Hour)
				}
				didWork, err := w.runOne(ctx)
				if err != nil && ctx.Err() == nil {
					slog.Error("video settlement queue unavailable", "error", err)
				}
				if didWork && err == nil {
					continue
				}
				select {
				case <-ctx.Done():
					return
				case <-w.wake:
				case <-ticker.C:
				}
			}
		}()
	}
}

// Retain unresolved jobs. Usage and billing records have their own retention policy.
func (w *VideoRelaySettlementWorker) prune(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := w.db.ExecContext(ctx, `DELETE FROM video_relay_settlements WHERE (api_key_id, task_id) IN (
		SELECT api_key_id,task_id FROM video_relay_settlements
		WHERE state IN ('billed','failed') AND updated_at < NOW()-INTERVAL '30 days'
		ORDER BY updated_at LIMIT 2000 FOR UPDATE SKIP LOCKED
	)`)
	if err != nil {
		slog.Warn("video settlement pruning failed", "error", err)
	}
}

func (w *VideoRelaySettlementWorker) Stop() {
	if w != nil && w.cancel != nil {
		w.cancel()
		w.wg.Wait()
	}
}

// Claim with a short renewable-by-retry lease. No transaction or connection
// remains open during upstream I/O or the existing atomic usage debit.
func (w *VideoRelaySettlementWorker) runOne(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var j videoRelayJob
	var snapshot, measured []byte
	var state string
	err := w.db.QueryRowContext(ctx, `WITH candidate AS (
		SELECT api_key_id,task_id FROM video_relay_settlements
		WHERE state IN ('pending','ready','review') AND next_attempt_at<=NOW()
		ORDER BY next_attempt_at LIMIT 1 FOR UPDATE SKIP LOCKED
	) UPDATE video_relay_settlements t SET attempts=attempts+1,
		next_attempt_at=NOW()+INTERVAL '2 minutes', updated_at=NOW()
	FROM candidate c WHERE t.api_key_id=c.api_key_id AND t.task_id=c.task_id
	RETURNING t.api_key_id,t.task_id,user_id,group_id,account_id,snapshot,measured,state,attempts,created_at`).
		Scan(&j.APIKeyID, &j.TaskID, &j.UserID, &j.GroupID, &j.AccountID, &snapshot, &measured, &state, &j.Attempts, &j.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(snapshot, &j.VideoRelaySnapshot); err != nil {
		return true, err
	}
	var workErr error
	next := state
	if state != "ready" {
		var result *OpenAIForwardResult
		result, workErr = w.poll(ctx, j)
		if workErr == nil {
			confirmed, err := w.confirm(ctx, j, result)
			if confirmed || err != nil {
				return true, err
			}
		}
	} else {
		if err := json.Unmarshal(measured, &j.Meter); err != nil || j.Meter == nil {
			return true, errors.New("invalid stored video measurement")
		}
		// A crash between RecordUsage and the UPDATE below retries the same
		// (stable request ID, API key ID) in usage_billing_dedup.
		workErr = w.charge(ctx, j)
		if workErr == nil {
			next = "billed"
		}
	}
	if workErr != nil {
		slog.Warn("video settlement retry", "task_id", j.TaskID, "account_id", j.AccountID, "attempt", j.Attempts, "state", state, "error", workErr)
	}
	if next == "pending" && time.Since(j.CreatedAt) >= 24*time.Hour {
		// The client binding expires after 24h. Keep checking for late usage
		// at low frequency without extending access to the original media.
		next = "review"
		slog.Error("video settlement needs review: final usage unavailable", "task_id", j.TaskID, "account_id", j.AccountID)
	}
	backoff := min(300, 15<<min(j.Attempts-1, 5))
	if next == "review" {
		backoff = int((6 * time.Hour).Seconds())
	}
	_, err = w.db.ExecContext(ctx, `UPDATE video_relay_settlements SET
		state=$5, next_attempt_at=CASE
			WHEN $5='review' AND created_at<=NOW()-INTERVAL '7 days' THEN 'infinity'::timestamptz
			ELSE NOW()+$6*INTERVAL '1 second' END, updated_at=NOW()
		WHERE api_key_id=$1 AND task_id=$2 AND state=$3 AND attempts=$4`,
		j.APIKeyID, j.TaskID, state, j.Attempts, next, backoff)
	return true, err
}

// OwnerAccount is a bounded fallback for cache misses, scoped identically to
// the authenticated Redis binding. Do not grant access based on the task ID alone.
func (w *VideoRelaySettlementWorker) OwnerAccount(ctx context.Context, userID, keyID, groupID int64, task string) (int64, error) {
	var id int64
	err := w.db.QueryRowContext(ctx, `SELECT account_id FROM video_relay_settlements
		WHERE api_key_id=$1 AND task_id=$2 AND user_id=$3 AND group_id=$4
		AND created_at > NOW()-INTERVAL '24 hours'`, keyID, task, userID, groupID).Scan(&id)
	return id, err
}
