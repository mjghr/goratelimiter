package storage

import (
	"context"

	"github.com/redis/go-redis/v9"
)

func NewRedisClient(url string) (*redis.Client, error) {
	options, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}

	redisClient := redis.NewClient(options)
	redisClient.Ping(context.Background())
	return redisClient, err
}
