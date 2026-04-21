package storage

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisStore struct {
	Client *redis.Client
}

func NewRedisStore(client *redis.Client) *RedisStore {
	return &RedisStore{Client: client}
}

func (re *RedisStore) GetBucket(ctx context.Context, key string) (float64, int64, error) {
	vals, err := re.Client.HMGet(ctx, key, "tokens", "last_refill").Result()
	if err != nil {
		return 0, 0, err
	}
	if vals[0] == nil {
		return 0, 0, nil
	}
	tokens, err := strconv.ParseFloat(vals[0].(string), 64)
	if err != nil {
		return 0, 0, err
	}
	lastRefill, err := strconv.ParseInt(vals[1].(string), 10, 64)
	if err != nil {
		return 0, 0, err
	}
	return tokens, lastRefill, nil
}

func (re *RedisStore) SetBucket(ctx context.Context, key string, tokens float64, lastRefill int64, ttl time.Duration) error {
	if err := re.Client.HSet(ctx, key, "tokens", tokens, "last_refill", lastRefill).Err(); err != nil {
		return err
	}
	return re.Client.Expire(ctx, key, ttl).Err()
}
