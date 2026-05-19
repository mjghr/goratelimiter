// Package ratelimiter provides a distributed token-bucket rate limiter
// backed by Redis. Import this package to add per-client rate limiting
// to any Go HTTP service.
package ratelimiter

import (
	"context"
	_ "embed"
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
	// deleted. The timer resets on every request. Set this high enough
	// that returning users don't lose their accumulated tokens too quickly.
	// Default: 24h.
	TTL time.Duration

	// KeyFn extracts the rate-limit key from a request. By default the
	// client's IP address is used. Override this to rate-limit by API key,
	// user ID, or any other dimension.
	// Default: first IP in X-Forwarded-For, or RemoteAddr.
	KeyFn func(r *http.Request) string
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

// Limiter is a Redis-backed rate limiter. Create one with New or NewWithClient.
type Limiter struct {
	client *redis.Client
	script *redis.Script
	opts   Options
}

// New creates a Limiter by connecting to Redis at the given URL.
// Returns an error if the URL is invalid or Redis is unreachable.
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
	return NewWithClient(client, opts), nil
}

// NewWithClient creates a Limiter using an existing Redis client.
// Use this when your application already manages a Redis connection pool.
func NewWithClient(client *redis.Client, opts Options) *Limiter {
	return &Limiter{
		client: client,
		script: redis.NewScript(luaScript),
		opts:   opts.withDefaults(),
	}
}

// Allow checks whether the request identified by key should be allowed.
// Returns (allowed, remainingTokens, error).
func (l *Limiter) Allow(ctx context.Context, key string) (bool, int, error) {
	now := time.Now().UnixMilli()
	res, err := l.script.Run(
		ctx, l.client, []string{key},
		l.opts.Capacity, l.opts.RefillRate, now, l.opts.TTL.Milliseconds(),
	).Slice()
	if err != nil {
		return false, 0, err
	}
	allowed := res[0].(int64) == 1
	remaining := int(res[1].(int64))
	return allowed, remaining, nil
}

// Middleware returns an HTTP middleware that enforces the rate limit.
// Denied requests receive a 429 response with a Retry-After header.
// All responses include X-RateLimit-Remaining.
func Middleware(l *Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := l.opts.KeyFn(r)
			allowed, remaining, err := l.Allow(r.Context(), key)
			if err != nil {
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			if !allowed {
				w.Header().Set("Retry-After", "1")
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
