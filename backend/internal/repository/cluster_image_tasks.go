package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/clusterops"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

type durableImageTaskStore struct {
	db             *sql.DB
	node, instance string
	legacy         service.ImageTaskStore
}

func ProvideImageTaskStore(rdb *redis.Client, db *sql.DB, cfg *config.Config, m *clusterops.Manager) service.ImageTaskStore {
	legacy := NewImageTaskStore(rdb)
	if !cfg.Cluster.HAEnabled {
		return legacy
	}
	return &durableImageTaskStore{db: db, node: cfg.Cluster.NodeID, instance: m.InstanceID(), legacy: legacy}
}
func (s *durableImageTaskStore) Save(ctx context.Context, t *service.ImageTaskRecord, _ time.Duration) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	r, err := s.db.ExecContext(ctx, `INSERT INTO cluster_image_tasks(task_id,node_id,instance_id,status,payload,expires_at) VALUES($1,$2,$3,$4,$5::jsonb || jsonb_build_object('_cluster_attempt_id',$7::text),$6) ON CONFLICT(task_id) DO UPDATE SET status=EXCLUDED.status,payload=EXCLUDED.payload || jsonb_build_object('_cluster_attempt_id',cluster_image_tasks.payload->>'_cluster_attempt_id'),expires_at=EXCLUDED.expires_at,updated_at=NOW() WHERE cluster_image_tasks.instance_id=EXCLUDED.instance_id AND cluster_image_tasks.status='processing'`, t.ID, s.node, s.instance, t.Status, raw, time.Unix(t.ExpiresAt, 0), clusterops.AttemptID(ctx))
	if err != nil {
		return err
	}
	count, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return service.ErrImageTaskUnavailable
	}
	return nil
}
func (s *durableImageTaskStore) Get(ctx context.Context, id string) (*service.ImageTaskRecord, error) {
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT payload FROM cluster_image_tasks WHERE task_id=$1 AND expires_at>NOW()`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return s.legacy.Get(ctx, id)
	}
	if err != nil {
		return nil, err
	}
	var t service.ImageTaskRecord
	if err = json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// CompareAndSwap fences uploads to their original worker. A different worker
// may only time out an abandoned task, never publish a replacement result.
func (s *durableImageTaskStore) CompareAndSwap(ctx context.Context, before, after *service.ImageTaskRecord, ttl time.Duration) (bool, error) {
	if before.ID != after.ID || before.UserID != after.UserID || before.APIKeyID != after.APIKeyID {
		return false, service.ErrImageTaskUnavailable
	}
	old, err := json.Marshal(before)
	if err != nil {
		return false, err
	}
	next, err := json.Marshal(after)
	if err != nil {
		return false, err
	}
	deadline := before.ExecutionUntil
	if before.UploadClaim != "" {
		deadline = before.UploadUntil
	}
	timeout := after.Status == service.ImageTaskStatusFailed && after.HTTPStatus == http.StatusGatewayTimeout && deadline > 0 && time.Now().UnixMilli() >= deadline
	var changed, exists bool
	err = s.db.QueryRowContext(ctx, `WITH changed AS (
        UPDATE cluster_image_tasks
        SET status=$4, payload=$3::jsonb || jsonb_build_object('_cluster_attempt_id',payload->>'_cluster_attempt_id'),
            expires_at=CASE WHEN $5 THEN $6 ELSE expires_at END, updated_at=NOW()
        WHERE task_id=$1 AND (instance_id=$7 OR $8) AND status='processing' AND expires_at>NOW()
            AND payload - '_cluster_attempt_id' = $2::jsonb
        RETURNING task_id
    )
    SELECT EXISTS(SELECT FROM changed), EXISTS(SELECT FROM cluster_image_tasks WHERE task_id=$1)`,
		before.ID, old, next, after.Status, ttl > 0, time.Unix(after.ExpiresAt, 0), s.instance, timeout).Scan(&changed, &exists)
	if err != nil || exists {
		return changed, err
	}
	// Older tasks may still be in Redis during a switch to HA.
	return s.legacy.CompareAndSwap(ctx, before, after, ttl)
}
