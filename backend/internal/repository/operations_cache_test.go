//go:build unit

package repository

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestOperationsCache(t *testing.T) {
	srv := miniredis.RunT(t)
	rc := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer func() { _ = rc.Close() }()
	c := NewOperationsCache(rc)
	ctx := t.Context()
	for i := 1; i <= 3; i++ {
		n, err := c.CountFailure(ctx, "42")
		require.NoError(t, err)
		require.Equal(t, i, n)
		ok, err := c.Claim(ctx, "ops:test", 10*time.Minute)
		require.NoError(t, err)
		require.Equal(t, i == 1, ok)
	}
	srv.FastForward(time.Minute)
	n, err := c.CountFailure(ctx, "42")
	require.NoError(t, err)
	require.Equal(t, 1, n)
	ok, err := c.Exists(ctx, "ops:test")
	require.NoError(t, err)
	require.True(t, ok)
	srv.FastForward(10 * time.Minute)
	ok, err = c.Exists(ctx, "ops:test")
	require.NoError(t, err)
	require.False(t, ok)
}
