package handler

import (
	"net/http"

	"github.com/gh/SystemD/RateLimiter/internal/limiter"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func NewRouter(l *limiter.Limiter) http.Handler {
	mux := http.NewServeMux()

	rateLimited := limiter.RateLimitMiddleware(l, func(r *http.Request) string {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return "ip:" + xff
		}
		return "ip:" + r.RemoteAddr
	})

	mux.HandleFunc("/health", HealthHandler)
	mux.Handle("/metrics", promhttp.Handler())
	mux.Handle("/api/", rateLimited(http.HandlerFunc(EchoHandler)))

	return mux
}
