package config

import (
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("REDIS_URL", "")
	t.Setenv("RATE_CAPACITY", "")
	t.Setenv("RATE_REFILL_RATE", "")
	t.Setenv("RATE_TTL", "")
	t.Setenv("PORT", "")

	cfg := Load()

	if cfg.RedisURL != "redis://localhost:6379" {
		t.Fatalf("unexpected RedisURL: %q", cfg.RedisURL)
	}
	if cfg.Capacity != 10 {
		t.Fatalf("unexpected Capacity: %v", cfg.Capacity)
	}
	if cfg.RefillRate != 1 {
		t.Fatalf("unexpected RefillRate: %v", cfg.RefillRate)
	}
	if cfg.TTL != 24*time.Hour {
		t.Fatalf("unexpected TTL: %v", cfg.TTL)
	}
	if cfg.Port != "8080" {
		t.Fatalf("unexpected Port: %q", cfg.Port)
	}
}

func TestLoad_FromEnv(t *testing.T) {
	t.Setenv("REDIS_URL", "redis://example:6379/1")
	t.Setenv("RATE_CAPACITY", "42.5")
	t.Setenv("RATE_REFILL_RATE", "2.5")
	t.Setenv("RATE_TTL", "90s")
	t.Setenv("PORT", "9090")

	cfg := Load()

	if cfg.RedisURL != "redis://example:6379/1" {
		t.Fatalf("unexpected RedisURL: %q", cfg.RedisURL)
	}
	if cfg.Capacity != 42.5 {
		t.Fatalf("unexpected Capacity: %v", cfg.Capacity)
	}
	if cfg.RefillRate != 2.5 {
		t.Fatalf("unexpected RefillRate: %v", cfg.RefillRate)
	}
	if cfg.TTL != 90*time.Second {
		t.Fatalf("unexpected TTL: %v", cfg.TTL)
	}
	if cfg.Port != "9090" {
		t.Fatalf("unexpected Port: %q", cfg.Port)
	}
}

func TestLoad_InvalidNumericEnvFallsBack(t *testing.T) {
	t.Setenv("RATE_CAPACITY", "bad-float")
	t.Setenv("RATE_REFILL_RATE", "also-bad")
	t.Setenv("RATE_TTL", "bad-duration")

	cfg := Load()

	if cfg.Capacity != 10 {
		t.Fatalf("expected default Capacity, got %v", cfg.Capacity)
	}
	if cfg.RefillRate != 1 {
		t.Fatalf("expected default RefillRate, got %v", cfg.RefillRate)
	}
	if cfg.TTL != 24*time.Hour {
		t.Fatalf("expected default TTL, got %v", cfg.TTL)
	}
}
