package ratelimiter

import (
	"context"
	_ "embed"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed redis.lua
var luaScript string

// Strategy performs the rate-limit check for a given client key.
// Implementors are responsible for their own storage and configuration.
// Use NewTokenBucketStrategy for the built-in Redis token bucket, or
// supply your own implementation to NewWithStrategy.
type Strategy interface {
	Allow(ctx context.Context, key string) (Result, error)
}

// TokenBucketStrategy implements Strategy using a Redis-backed token bucket.
// Tokens refill continuously at RefillRate per second up to Capacity.
// All state is stored in Redis so the strategy is safe to share across
// multiple service instances.
type TokenBucketStrategy struct {
	client     *redis.Client
	script     *redis.Script
	capacity   float64
	refillRate float64
	ttl        time.Duration
}

// NewTokenBucketStrategy creates a TokenBucketStrategy.
// Use this directly with NewWithStrategy when you want fine-grained control,
// or use New / NewWithClient which create one for you automatically.
func NewTokenBucketStrategy(client *redis.Client, capacity, refillRate float64, ttl time.Duration) *TokenBucketStrategy {
	return &TokenBucketStrategy{
		client:     client,
		script:     redis.NewScript(luaScript),
		capacity:   capacity,
		refillRate: refillRate,
		ttl:        ttl,
	}
}

// Allow executes the token bucket Lua script atomically in Redis.
func (s *TokenBucketStrategy) Allow(ctx context.Context, key string) (Result, error) {
	now := time.Now().UnixMilli()
	res, err := s.script.Run(
		ctx, s.client, []string{key},
		s.capacity, s.refillRate, now, s.ttl.Milliseconds(),
	).Slice()
	if err != nil {
		return Result{}, err
	}
	return Result{
		Allowed:    res[0].(int64) == 1,
		Remaining:  int(res[1].(int64)),
		RetryAfter: time.Duration(res[2].(int64)) * time.Millisecond,
	}, nil
}
