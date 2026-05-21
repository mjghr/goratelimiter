package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	handler "github.com/mjghr/goratelimiter/internal/http"
	"github.com/mjghr/goratelimiter/pkg/ratelimiter"
)

type stubStrategy struct {
	result ratelimiter.Result
	err    error
}

func (s stubStrategy) Allow(context.Context, string) (ratelimiter.Result, error) {
	return s.result, s.err
}

func TestHealthHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	handler.HealthHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestEchoHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/echo", nil)
	handler.EchoHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected application/json content-type, got %q", got)
	}
}

func TestNewRouter_HealthAndMetricsRoutes(t *testing.T) {
	l := ratelimiter.NewWithStrategy(stubStrategy{
		result: ratelimiter.Result{Allowed: true, Remaining: 10},
	}, ratelimiter.Options{})
	r := handler.NewRouter(l)

	health := httptest.NewRecorder()
	r.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/health", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("expected /health 200, got %d", health.Code)
	}

	metrics := httptest.NewRecorder()
	r.ServeHTTP(metrics, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if metrics.Code != http.StatusOK {
		t.Fatalf("expected /metrics 200, got %d", metrics.Code)
	}
}

func TestNewRouter_APIRouteRateLimited(t *testing.T) {
	l := ratelimiter.NewWithStrategy(stubStrategy{
		result: ratelimiter.Result{Allowed: false, Remaining: 0, RetryAfter: 1500 * time.Millisecond},
	}, ratelimiter.Options{
		KeyFn: func(*http.Request) string { return "k" },
	})
	r := handler.NewRouter(l)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected /api/ 429, got %d", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "2" {
		t.Fatalf("expected Retry-After=2, got %q", got)
	}
}
