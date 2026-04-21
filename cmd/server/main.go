package main

import (
	"log"
	"net/http"

	"github.com/gh/SystemD/RateLimiter/internal/config"
	handler "github.com/gh/SystemD/RateLimiter/internal/http"
	"github.com/gh/SystemD/RateLimiter/internal/limiter"
	"github.com/gh/SystemD/RateLimiter/internal/storage"
)

func main() {
	cfg := config.Load()

	redisClient, err := storage.NewRedisClient(cfg.RedisURL)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}

	store := storage.NewRedisStore(redisClient)
	l := limiter.NewLimiter(store, cfg.Capacity, cfg.RefillRate, cfg.TTL)
	router := handler.NewRouter(l)

	log.Printf("listening on :%s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, router); err != nil {
		log.Fatalf("server: %v", err)
	}
}
