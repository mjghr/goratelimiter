package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	RedisURL   string
	Capacity   float64
	RefillRate float64
	TTL        time.Duration
	Port       string
}

func Load() Config {
	return Config{
		RedisURL:   getEnv("REDIS_URL", "redis://localhost:6379"),
		Capacity:   getFloat("RATE_CAPACITY", 10),
		RefillRate: getFloat("RATE_REFILL_RATE", 1),
		TTL:        getDuration("RATE_TTL", 24*time.Hour),
		Port:       getEnv("PORT", "8080"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getFloat(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}

func getDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
