// Package ratelimiter provides a distributed token-bucket rate limiter
// backed by Redis. Import this package to add per-client rate limiting
// to any Go HTTP service.
package ratelimiter

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Options configure the Limiter's cross-cutting behaviour.
// Capacity, RefillRate, and TTL are only used by the default
// TokenBucketStrategy created by New and NewWithClient.
// When using NewWithStrategy, only KeyFn, FailOpen, and Logger apply.
type Options struct {
	// Capacity is the maximum number of tokens a bucket can hold.
	// Default: 10.
	Capacity float64

	// RefillRate is how many tokens are added to the bucket every second.
	// Default: 1.
	RefillRate float64

	// TTL controls how long an idle bucket stays in Redis before being deleted.
	// Default: 24h.
	TTL time.Duration

	// KeyFn extracts the rate-limit key from a request.
	// Default: first IP in X-Forwarded-For, or RemoteAddr.
	KeyFn func(r *http.Request) string

	// FailOpen controls behaviour when the Strategy returns an error.
	// true  → allow the request (availability over safety).
	// false → respond 503 Service Unavailable (safety over availability).
	// Default: false.
	FailOpen bool

	// Logger receives one structured log line per request.
	// Nil disables per-request logging.
	Logger *slog.Logger
}

func (o *Options) withDefaults() Options {
	out := *o
	if out.Capacity == 0 {
		out.Capacity = 10
	}
	if out.RefillRate == 0 {
		out.RefillRate = 1
	}
	if out.TTL == 0 {
		out.TTL = 24 * time.Hour
	}
	if out.KeyFn == nil {
		out.KeyFn = defaultKeyFn
	}
	return out
}

func (o *Options) validateTokenBucket() error {
	if o.Capacity <= 0 {
		return fmt.Errorf("ratelimiter: Capacity must be > 0, got %v", o.Capacity)
	}
	if o.RefillRate <= 0 {
		return fmt.Errorf("ratelimiter: RefillRate must be > 0, got %v", o.RefillRate)
	}
	if o.TTL < 0 {
		return fmt.Errorf("ratelimiter: TTL must be >= 0, got %v", o.TTL)
	}
	return nil
}

// Result is returned by Allow and carries the full rate-limit decision.
type Result struct {
	// Allowed is true when the request should proceed.
	Allowed bool

	// Remaining is the number of whole tokens left after this request.
	Remaining int

	// RetryAfter is how long the client must wait before the bucket will
	// have at least one token. Zero when the request was allowed.
	RetryAfter time.Duration
}

// Limiter wraps a Strategy with cross-cutting concerns:
// key extraction, fail-open/closed error handling, and structured logging.
// Create one with New, NewWithClient, or NewWithStrategy.
type Limiter struct {
	strategy Strategy
	opts     Options
}

// New creates a Limiter backed by a TokenBucketStrategy, connecting to
// Redis at the given URL.
//
// Example URL: "redis://localhost:6379" or "redis://:password@host:6379/0"
func New(redisURL string, opts Options) (*Limiter, error) {
	o, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(o)
	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, err
	}
	return NewWithClient(client, opts)
}

// NewWithClient creates a Limiter backed by a TokenBucketStrategy using
// an existing Redis client.
func NewWithClient(client *redis.Client, opts Options) (*Limiter, error) {
	filled := opts.withDefaults()
	if err := filled.validateTokenBucket(); err != nil {
		return nil, err
	}
	strategy := NewTokenBucketStrategy(client, filled.Capacity, filled.RefillRate, filled.TTL)
	return &Limiter{strategy: strategy, opts: filled}, nil
}

// NewWithStrategy creates a Limiter using a custom Strategy.
// Capacity, RefillRate, and TTL in opts are ignored; KeyFn, FailOpen,
// and Logger still apply.
func NewWithStrategy(strategy Strategy, opts Options) *Limiter {
	filled := opts.withDefaults()
	return &Limiter{strategy: strategy, opts: filled}
}

// Allow checks whether the client identified by key should be allowed.
// On Strategy error the behaviour is controlled by Options.FailOpen.
func (l *Limiter) Allow(ctx context.Context, key string) (Result, error) {
	result, err := l.strategy.Allow(ctx, key)
	if err != nil {
		if l.opts.FailOpen {
			if l.opts.Logger != nil {
				l.opts.Logger.Error("strategy error, failing open", "key", key, "err", err)
			}
			return Result{Allowed: true, Remaining: int(l.opts.Capacity)}, nil
		}
		return Result{}, err
	}

	if l.opts.Logger != nil {
		l.opts.Logger.Info("rate limit",
			"key", key,
			"allowed", result.Allowed,
			"remaining", result.Remaining,
			"retry_after_ms", result.RetryAfter.Milliseconds(),
		)
	}

	return result, nil
}

// Middleware returns an HTTP middleware that enforces the rate limit.
//
// Allowed requests pass through with X-RateLimit-Remaining set.
// Denied requests receive 429 with Retry-After and X-RateLimit-Reset.
// Strategy errors receive 503 unless FailOpen is true.
func Middleware(l *Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := l.opts.KeyFn(r)
			result, err := l.Allow(r.Context(), key)
			if err != nil {
				http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
				return
			}

			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(result.Remaining))

			if !result.Allowed {
				retryAfterSecs := strconv.Itoa(int(math.Ceil(result.RetryAfter.Seconds())))
				w.Header().Set("Retry-After", retryAfterSecs)
				w.Header().Set("X-RateLimit-Reset", retryAfterSecs)
				http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// defaultKeyFn extracts the client IP from X-Forwarded-For (leftmost entry)
// or falls back to RemoteAddr, stripping the port in both cases.
func defaultKeyFn(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ip := xff
		if i := strings.IndexByte(xff, ','); i != -1 {
			ip = strings.TrimSpace(xff[:i])
		}
		return "ip:" + ip
	}
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	return "ip:" + host
}
