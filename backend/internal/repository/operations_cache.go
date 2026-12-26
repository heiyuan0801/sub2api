package repository

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

type operationsCache struct{ client *redis.Client }

func NewOperationsCache(client *redis.Client) service.OperationsCache {
	return &operationsCache{client: client}
}

var countTransientFailures = redis.NewScript(`
local n=redis.call('INCR',KEYS[1])
if n==1 then redis.call('EXPIRE',KEYS[1],60) end
return n`)

func (c *operationsCache) CountFailure(ctx context.Context, id string) (int, error) {
	return countTransientFailures.Run(ctx, c.client, []string{"ops:5xx:" + id}).Int()
}

func (c *operationsCache) Claim(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	return c.client.SetNX(ctx, key, 1, ttl).Result()
}

func (c *operationsCache) Exists(ctx context.Context, key string) (bool, error) {
	n, err := c.client.Exists(ctx, key).Result()
	return n > 0, err
}
