package ratelimiter_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/mjghr/goratelimiter/pkg/ratelimiter"
	"github.com/redis/go-redis/v9"
)

func BenchmarkAllow(b *testing.B) {
	mr := miniredis.RunT(b)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	l, err := ratelimiter.NewWithClient(client, ratelimiter.Options{
		Capacity:   float64(b.N) + 1,
		RefillRate: float64(b.N) + 1,
	})
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := l.Allow(b.Context(), "bench-key"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMiddleware(b *testing.B) {
	mr := miniredis.RunT(b)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	l, err := ratelimiter.NewWithClient(client, ratelimiter.Options{
		Capacity:   float64(b.N) + 1,
		RefillRate: float64(b.N) + 1,
	})
	if err != nil {
		b.Fatal(err)
	}

	mw := ratelimiter.Middleware(l)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/bench", nil)
	req.RemoteAddr = "10.0.0.1:1234"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
}
