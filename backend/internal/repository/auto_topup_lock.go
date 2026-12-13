package repository

import (
	"context"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

type autoTopUpLock struct {
	rdb *redis.Client
}

func NewAutoTopUpLock(rdb *redis.Client) service.AutoTopUpLock {
	return &autoTopUpLock{rdb: rdb}
}

func autoTopUpLockKey(userID int64) string {
	// Keep the unprefixed key shared with older gateways during rolling upgrades.
	return "autotopup:lock:user:" + strconv.FormatInt(userID, 10)
}

func (l *autoTopUpLock) TryAcquire(ctx context.Context, userID int64, owner string, ttl time.Duration) (bool, error) {
	return l.rdb.SetNX(ctx, autoTopUpLockKey(userID), owner, ttl).Result()
}

func (l *autoTopUpLock) Release(ctx context.Context, userID int64, owner string) error {
	return leaderLockReleaseScript.Run(ctx, l.rdb, []string{autoTopUpLockKey(userID)}, owner).Err()
}
