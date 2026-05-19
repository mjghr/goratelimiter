package main

import (
	"log"
	"net/http"

	"github.com/mjghr/goratelimiter/internal/config"
	handler "github.com/mjghr/goratelimiter/internal/http"
	"github.com/mjghr/goratelimiter/pkg/ratelimiter"
)

func main() {
	cfg := config.Load()

	l, err := ratelimiter.New(cfg.RedisURL, ratelimiter.Options{
		Capacity:   cfg.Capacity,
		RefillRate: cfg.RefillRate,
		TTL:        cfg.TTL,
	})
	if err != nil {
		log.Fatalf("redis: %v", err)
	}

	router := handler.NewRouter(l)

	log.Printf("listening on :%s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, router); err != nil {
		log.Fatalf("server: %v", err)
	}
}
