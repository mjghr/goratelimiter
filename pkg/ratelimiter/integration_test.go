package ratelimiter_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/mjghr/goratelimiter/pkg/ratelimiter"
	"github.com/redis/go-redis/v9"
)

// newTestLimiter spins up a miniredis instance and returns a Limiter wired to it.
func newTestLimiter(t *testing.T, opts ratelimiter.Options) (*ratelimiter.Limiter, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	l, err := ratelimiter.NewWithClient(client, opts)
	if err != nil {
		t.Fatalf("NewWithClient: %v", err)
	}
	return l, mr
}

func TestIntegration_AllowDeny(t *testing.T) {
	l, _ := newTestLimiter(t, ratelimiter.Options{Capacity: 3, RefillRate: 1})
	mw := ratelimiter.Middleware(l)
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		mw(ok).ServeHTTP(rec, newReq())
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, rec.Code)
		}
	}

	// 4th request must be denied.
	rec := httptest.NewRecorder()
	mw(ok).ServeHTTP(rec, newReq())
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after burst, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429")
	}
	if rec.Header().Get("X-RateLimit-Reset") == "" {
		t.Fatal("expected X-RateLimit-Reset header on 429")
	}
	if rec.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("expected X-RateLimit-Remaining=0, got %q", rec.Header().Get("X-RateLimit-Remaining"))
	}
}

func TestIntegration_Refill(t *testing.T) {
	l, _ := newTestLimiter(t, ratelimiter.Options{Capacity: 2, RefillRate: 2})
	mw := ratelimiter.Middleware(l)
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	// Drain the bucket.
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		mw(ok).ServeHTTP(rec, newReq())
		if rec.Code != http.StatusOK {
			t.Fatalf("drain request %d failed: %d", i+1, rec.Code)
		}
	}

	// Wait for tokens to refill. RefillRate=2 means 1 token every 500ms.
	time.Sleep(600 * time.Millisecond)

	rec := httptest.NewRecorder()
	mw(ok).ServeHTTP(rec, newReq())
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 after refill, got %d", rec.Code)
	}
}

func TestIntegration_TTLReset(t *testing.T) {
	l, mr := newTestLimiter(t, ratelimiter.Options{
		Capacity:   2,
		RefillRate: 1,
		TTL:        5 * time.Second,
	})
	mw := ratelimiter.Middleware(l)
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	// Drain and deny.
	for i := 0; i < 3; i++ {
		mw(ok).ServeHTTP(httptest.NewRecorder(), newReq())
	}

	// Expire the bucket — TTL has elapsed with no requests.
	mr.FastForward(6 * time.Second)

	// Bucket should be fresh again with full capacity.
	rec := httptest.NewRecorder()
	mw(ok).ServeHTTP(rec, newReq())
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 after TTL expiry, got %d", rec.Code)
	}
}

func TestIntegration_FailOpen(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	l, err := ratelimiter.NewWithClient(client, ratelimiter.Options{
		Capacity:   5,
		RefillRate: 1,
		FailOpen:   true,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Kill Redis.
	mr.Close()

	mw := ratelimiter.Middleware(l)
	rec := httptest.NewRecorder()
	mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, newReq())

	if rec.Code != http.StatusOK {
		t.Fatalf("fail-open: expected 200 on Redis error, got %d", rec.Code)
	}
}

func TestIntegration_FailClosed(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	l, err := ratelimiter.NewWithClient(client, ratelimiter.Options{
		Capacity:   5,
		RefillRate: 1,
		FailOpen:   false,
	})
	if err != nil {
		t.Fatal(err)
	}

	mr.Close()

	mw := ratelimiter.Middleware(l)
	rec := httptest.NewRecorder()
	mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, newReq())

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("fail-closed: expected 503 on Redis error, got %d", rec.Code)
	}
}

func TestIntegration_CustomKeyFn(t *testing.T) {
	l, _ := newTestLimiter(t, ratelimiter.Options{
		Capacity:   2,
		RefillRate: 1,
		KeyFn:      func(r *http.Request) string { return "user:" + r.Header.Get("X-User-ID") },
	})
	mw := ratelimiter.Middleware(l)
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	makeReq := func(userID string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/api/x", nil)
		req.Header.Set("X-User-ID", userID)
		return req
	}

	// user1 drains their bucket.
	for i := 0; i < 2; i++ {
		mw(ok).ServeHTTP(httptest.NewRecorder(), makeReq("user1"))
	}

	// user1 is now denied.
	rec := httptest.NewRecorder()
	mw(ok).ServeHTTP(rec, makeReq("user1"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("user1: expected 429, got %d", rec.Code)
	}

	// user2 should still be allowed — separate bucket.
	rec = httptest.NewRecorder()
	mw(ok).ServeHTTP(rec, makeReq("user2"))
	if rec.Code != http.StatusOK {
		t.Fatalf("user2: expected 200, got %d", rec.Code)
	}
}

func TestIntegration_OptionsValidation(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	_, err := ratelimiter.NewWithClient(client, ratelimiter.Options{Capacity: -5, RefillRate: 1})
	if err == nil {
		t.Fatal("expected error for negative Capacity")
	}

	_, err = ratelimiter.NewWithClient(client, ratelimiter.Options{Capacity: 10, RefillRate: -1})
	if err == nil {
		t.Fatal("expected error for negative RefillRate")
	}
}
