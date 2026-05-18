// Package ratelimiter provides a distributed token-bucket rate limiter
// backed by Redis. Import this package to add per-client rate limiting
// to any Go HTTP service.
package ratelimiter

import (
	"context"
	_ "embed"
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

//go:embed redis.lua
var luaScript string

// Options configure the token bucket behaviour.
type Options struct {
	// Capacity is the maximum number of tokens a bucket can hold.
	// This is also the number of requests a brand-new client can make
	// before being throttled.
	// Default: 10.
	Capacity float64

	// RefillRate is how many tokens are added to the bucket every second.
	// A rate of 1 means one request per second is sustained indefinitely.
	// A rate of 5 means five requests per second in steady state.
	// Default: 1.
	RefillRate float64

	// TTL controls how long an idle bucket stays in Redis before being
	// deleted. The timer resets on every request.
	// Default: 24h.
	TTL time.Duration

	// KeyFn extracts the rate-limit key from a request. By default the
	// client's IP address is used. Override this to rate-limit by API key,
	// user ID, or any other dimension.
	// Default: first IP in X-Forwarded-For, or RemoteAddr.
	KeyFn func(r *http.Request) string

	// FailOpen controls behaviour when Redis is unavailable.
	// true  → allow the request and serve normally (availability over safety).
	// false → deny with 503 Service Unavailable (safety over availability).
	// Default: false.
	FailOpen bool

	// Logger receives one structured log line per request with key, decision,
	// remaining tokens, and retry-after. Nil disables per-request logging.
	// Default: nil.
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

func (o *Options) validate() error {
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

	// Remaining is the number of whole tokens left in the bucket after
	// this request. Zero when denied.
	Remaining int

	// RetryAfter is how long the client must wait before the bucket will
	// have at least one token. Zero when the request was allowed.
	RetryAfter time.Duration
}

// Limiter is a Redis-backed rate limiter. Create one with New or NewWithClient.
type Limiter struct {
	client *redis.Client
	script *redis.Script
	opts   Options
}

// New creates a Limiter by connecting to Redis at the given URL.
// Returns an error if the URL is invalid, the options are invalid,
// or Redis is unreachable.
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

// NewWithClient creates a Limiter using an existing Redis client.
// Use this when your application already manages a Redis connection pool.
func NewWithClient(client *redis.Client, opts Options) (*Limiter, error) {
	filled := opts.withDefaults()
	if err := filled.validate(); err != nil {
		return nil, err
	}
	return &Limiter{
		client: client,
		script: redis.NewScript(luaScript),
		opts:   filled,
	}, nil
}

// Allow checks whether the client identified by key should be allowed.
// On Redis error the behaviour is controlled by Options.FailOpen.
func (l *Limiter) Allow(ctx context.Context, key string) (Result, error) {
	now := time.Now().UnixMilli()
	res, err := l.script.Run(
		ctx, l.client, []string{key},
		l.opts.Capacity, l.opts.RefillRate, now, l.opts.TTL.Milliseconds(),
	).Slice()
	if err != nil {
		if l.opts.FailOpen {
			if l.opts.Logger != nil {
				l.opts.Logger.Error("redis error, failing open", "key", key, "err", err)
			}
			return Result{Allowed: true, Remaining: int(l.opts.Capacity)}, nil
		}
		return Result{}, err
	}

	allowed := res[0].(int64) == 1
	remaining := int(res[1].(int64))
	retryAfterMs := res[2].(int64)

	result := Result{
		Allowed:    allowed,
		Remaining:  remaining,
		RetryAfter: time.Duration(retryAfterMs) * time.Millisecond,
	}

	if l.opts.Logger != nil {
		l.opts.Logger.Info("rate limit",
			"key", key,
			"allowed", allowed,
			"remaining", remaining,
			"retry_after_ms", retryAfterMs,
		)
	}

	return result, nil
}

// Middleware returns an HTTP middleware that enforces the rate limit.
//
// Allowed requests pass through unchanged with X-RateLimit-Remaining set.
// Denied requests receive 429 Too Many Requests with:
//   - Retry-After: seconds until the next token is available
//   - X-RateLimit-Reset: same value, in seconds
//   - X-RateLimit-Remaining: 0
//
// On Redis error the response is 503 Service Unavailable unless FailOpen is true.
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
