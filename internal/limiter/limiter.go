package limiter

import (
	_ "embed"
	"context"
	"time"

	"github.com/gh/SystemD/RateLimiter/internal/storage"
	"github.com/redis/go-redis/v9"
)

//go:embed redis.lua
var luaScript string

type Limiter struct {
	store      *storage.RedisStore
	script     *redis.Script
	capacity   float64
	refillRate float64
	ttl        time.Duration
}

func NewLimiter(store *storage.RedisStore, capacity, refillRate float64, ttl time.Duration) *Limiter {
	return &Limiter{
		store:      store,
		script:     redis.NewScript(luaScript),
		capacity:   capacity,
		refillRate: refillRate,
		ttl:        ttl,
	}
}

func (l *Limiter) Allow(ctx context.Context, key string) (bool, error) {
	now := time.Now().UnixMilli()
	result, err := l.script.Run(ctx, l.store.Client, []string{key}, l.capacity, l.refillRate, now, l.ttl.Milliseconds()).Int()
	if err != nil {
		return false, err
	}
	return result == 1, nil
}
