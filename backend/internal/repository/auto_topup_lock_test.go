//go:build unit

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestAutoTopUpLockRespectsExistingOwnerAndExpiry(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	lock := NewAutoTopUpLock(rdb)
	ctx := context.Background()
	const key = "autotopup:lock:user:9"

	require.NoError(t, rdb.Set(ctx, key, "legacy", time.Minute).Err())
	acquired, err := lock.TryAcquire(ctx, 9, "next", time.Minute)
	require.NoError(t, err)
	require.False(t, acquired)
	acquired, err = lock.TryAcquire(ctx, 10, "other", time.Minute)
	require.NoError(t, err)
	require.True(t, acquired)

	mr.FastForward(time.Minute)
	acquired, err = lock.TryAcquire(ctx, 9, "next", time.Minute)
	require.NoError(t, err)
	require.True(t, acquired)
	require.Equal(t, time.Minute, mr.TTL(key))
	require.NoError(t, lock.Release(ctx, 9, "legacy"))
	owner, err := mr.Get(key)
	require.NoError(t, err)
	require.Equal(t, "next", owner)
	require.NoError(t, lock.Release(ctx, 9, "next"))
	require.False(t, mr.Exists(key))
}
