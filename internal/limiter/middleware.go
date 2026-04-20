package limiter

import (
	"net/http"

	"github.com/gh/SystemD/RateLimiter/internal/metrics"
)

func RateLimitMiddleware(l *Limiter, keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFn(r)
			allowed, err := l.Allow(r.Context(), key)
			if err != nil {
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}
			if !allowed {
				metrics.RequestsDenied.WithLabelValues(key).Inc()
				w.Header().Set("Retry-After", "1")
				http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
				return
			}
			metrics.RequestsAllowed.WithLabelValues(key).Inc()
			next.ServeHTTP(w, r)
		})
	}
}
