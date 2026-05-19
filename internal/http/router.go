package handler

import (
	"net/http"

	"github.com/mjghr/goratelimiter/pkg/ratelimiter"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func NewRouter(l *ratelimiter.Limiter) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/health", HealthHandler)
	mux.Handle("/metrics", promhttp.Handler())
	mux.Handle("/api/", ratelimiter.Middleware(l)(http.HandlerFunc(EchoHandler)))

	return mux
}
