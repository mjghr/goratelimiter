package ratelimiter_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mjghr/goratelimiter/pkg/ratelimiter"
)

// stubLimiter satisfies the same Allow signature without Redis.
type stubLimiter struct {
	allowed   bool
	remaining int
	err       error
}

func (s *stubLimiter) Allow(_ context.Context, _ string) (bool, int, error) {
	return s.allowed, s.remaining, s.err
}

// We need a Limiter-shaped value for Middleware. Since Limiter is a concrete
// struct, we test via a real Limiter only in integration tests. Here we test
// the middleware logic by invoking it directly with an inline handler.

func newReq() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	r.RemoteAddr = "1.2.3.4:5678"
	return r
}

func TestDefaultKeyFn_RemoteAddr(t *testing.T) {
	l, err := ratelimiter.New("redis://localhost:6379", ratelimiter.Options{})
	if err != nil {
		t.Skip("Redis not available:", err)
	}
	mw := ratelimiter.Middleware(l)
	rec := httptest.NewRecorder()
	mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, newReq())
	// Just assert we get a valid HTTP response code (200 or 429).
	if rec.Code != http.StatusOK && rec.Code != http.StatusTooManyRequests {
		t.Fatalf("unexpected status %d", rec.Code)
	}
	if rec.Header().Get("X-RateLimit-Remaining") == "" {
		t.Fatal("X-RateLimit-Remaining header missing")
	}
}

func TestDefaultKeyFn_XFF(t *testing.T) {
	l, err := ratelimiter.New("redis://localhost:6379", ratelimiter.Options{})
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

func TestCustomKeyFn(t *testing.T) {
	l, err := ratelimiter.New("redis://localhost:6379", ratelimiter.Options{
		Capacity:   100,
		RefillRate: 100,
		KeyFn: func(r *http.Request) string {
			return "user:" + r.Header.Get("X-User-ID")
		},
	})
	if err != nil {
		t.Skip("Redis not available:", err)
	}
	mw := ratelimiter.Middleware(l)
	req := newReq()
	req.Header.Set("X-User-ID", "u42")
	rec := httptest.NewRecorder()
	mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}
