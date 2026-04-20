package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	RequestsAllowed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ratelimiter_requests_allowed_total",
		Help: "Total number of allowed requests",
	}, []string{"key"})

	RequestsDenied = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ratelimiter_requests_denied_total",
		Help: "Total number of denied requests",
	}, []string{"key"})
)
