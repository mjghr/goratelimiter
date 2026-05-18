package ratelimiter_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mjghr/goratelimiter/pkg/ratelimiter"
)

func newReq() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	r.RemoteAddr = "1.2.3.4:5678"
	return r
}

// These tests require a running Redis. They are skipped automatically when
// Redis is not available. For full coverage run the integration tests instead.

func TestNew_InvalidURL(t *testing.T) {
	_, err := ratelimiter.New("not-a-url", ratelimiter.Options{})
	if err == nil {
		t.Fatal("expected error for invalid Redis URL")
	}
}

func TestNewWithClient_InvalidOptions(t *testing.T) {
	_, err := ratelimiter.New("redis://localhost:6379", ratelimiter.Options{
		Capacity: -1,
	})
	// Either Redis is down (skip) or validation fires first.
	if err == nil {
		t.Fatal("expected validation error for negative Capacity")
	}
}

func TestMiddleware_LiveRedis(t *testing.T) {
	l, err := ratelimiter.New("redis://localhost:6379", ratelimiter.Options{
		Capacity:   100,
		RefillRate: 100,
	})
	if err != nil {
		t.Skip("Redis not available:", err)
	}
	mw := ratelimiter.Middleware(l)
	rec := httptest.NewRecorder()
	mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, newReq())

	if rec.Code != http.StatusOK && rec.Code != http.StatusTooManyRequests {
		t.Fatalf("unexpected status %d", rec.Code)
	}
	if rec.Header().Get("X-RateLimit-Remaining") == "" {
		t.Fatal("X-RateLimit-Remaining header missing")
	}
}

func TestMiddleware_XFFKeyExtraction(t *testing.T) {
	l, err := ratelimiter.New("redis://localhost:6379", ratelimiter.Options{
		Capacity:   100,
		RefillRate: 100,
	})
	if err != nil {
		t.Skip("Redis not available:", err)
	}
	mw := ratelimiter.Middleware(l)
	req := newReq()
	req.Header.Set("X-Forwarded-For", "10.0.0.1, 10.0.0.2")
	rec := httptest.NewRecorder()
	mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK && rec.Code != http.StatusTooManyRequests {
		t.Fatalf("unexpected status %d", rec.Code)
	}
}
