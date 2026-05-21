# goratelimiter

[![CI](https://github.com/mjghr/goratelimiter/actions/workflows/ci.yml/badge.svg)](https://github.com/mjghr/goratelimiter/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/mjghr/goratelimiter.svg)](https://pkg.go.dev/github.com/mjghr/goratelimiter/pkg/ratelimiter)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

A distributed HTTP rate limiter written in Go, backed by Redis. Supports multiple rate-limiting strategies and is designed to be used as a library in any Go HTTP service.

## Response headers

All responses include:

| Header | Present on | Meaning |
| --- | --- | --- |
| `X-RateLimit-Remaining` | Every response | Requests remaining in this window / tokens left |
| `Retry-After` | 429 only | Seconds until the client may retry |
| `X-RateLimit-Reset` | 429 only | Same value as `Retry-After` |

## Configuration (standalone server)

| Variable | Default | Description |
| --- | --- | --- |
| `REDIS_URL` | `redis://localhost:6379` | Redis connection string |
| `RATE_CAPACITY` | `10` | Max tokens per bucket |
| `RATE_REFILL_RATE` | `1` | Tokens added per second |
| `RATE_TTL` | `24h` | Bucket expiry (Go duration string) |
| `PORT` | `8080` | HTTP listen port |

## Using as a library

### Install

```bash
go get github.com/mjghr/goratelimiter
```

### Quick start — token bucket (default)

```go
import "github.com/mjghr/goratelimiter/pkg/ratelimiter"

limiter, err := ratelimiter.New("redis://localhost:6379", ratelimiter.Options{
    Capacity:   10,           // burst size
    RefillRate: 2,            // sustained requests/sec
    TTL:        24 * time.Hour,
})
if err != nil {
    log.Fatal(err)
}

mux.Handle("/api/", ratelimiter.Middleware(limiter)(myHandler))
```

Already have a Redis client?

```go
limiter, err := ratelimiter.NewWithClient(redisClient, ratelimiter.Options{...})
```

### Strategies

goratelimiter ships two strategies. Pick based on your use case.

| Strategy | Redis ops | Best for | Weakness |
| --- | --- | --- | --- |
| **Token bucket** (default) | 1 Lua script (HMGET + HSET) | Smooth traffic, burst tolerance | Slightly more complex state |
| **Fixed window** | 1 Lua script (INCR) | Hard quotas (1000 req/hour) | Clients can double the rate at window boundaries |

#### Token bucket

Tokens refill continuously at `RefillRate` per second up to `Capacity`. A client that has been idle accumulates tokens and can burst up to `Capacity` before being throttled.

```go
// Created automatically by New / NewWithClient.
// Use NewTokenBucketStrategy directly for full control:
strategy := ratelimiter.NewTokenBucketStrategy(redisClient, 10, 2, 24*time.Hour)
limiter := ratelimiter.NewWithStrategy(strategy, opts)
```

#### Fixed window

Counts requests in discrete time buckets. Once the count exceeds `Limit` the client is denied until the window rolls over.

```go
strategy, err := ratelimiter.NewFixedWindowStrategy(redisClient, ratelimiter.FixedWindowOptions{
    Limit:  1000,          // max requests per window
    Window: time.Hour,     // window duration
})
if err != nil {
    log.Fatal(err)
}
limiter := ratelimiter.NewWithStrategy(strategy, ratelimiter.Options{
    FailOpen: true,
    Logger:   slog.Default(),
})

mux.Handle("/api/", ratelimiter.Middleware(limiter)(myHandler))
```

### Options

`Options` controls the Limiter's cross-cutting behaviour and applies to all strategies.

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `Capacity` | `float64` | `10` | *(Token bucket only)* Bucket size — burst limit for new clients. |
| `RefillRate` | `float64` | `1` | *(Token bucket only)* Tokens added per second; sustained request rate. |
| `TTL` | `time.Duration` | `24h` | *(Token bucket only)* How long Redis keeps an idle bucket. |
| `KeyFn` | `func(*http.Request) string` | client IP | How to identify a client. Override to rate-limit by API key, user ID, etc. |
| `FailOpen` | `bool` | `false` | Redis down: `true` = allow all (availability first), `false` = return 503 (safety first). |
| `Logger` | `*slog.Logger` | `nil` | Per-request structured log line with key, allowed, remaining, retry-after. |

Example — rate-limit by API key with fail-open and logging:

```go
ratelimiter.Options{
    FailOpen: true,
    Logger:   slog.Default(),
    KeyFn: func(r *http.Request) string {
        return "key:" + r.Header.Get("X-API-Key")
    },
}
```

### Custom strategy

Implement the `Strategy` interface to plug in your own algorithm:

```go
type Strategy interface {
    Allow(ctx context.Context, key string) (ratelimiter.Result, error)
}

limiter := ratelimiter.NewWithStrategy(myStrategy, opts)
```

## Running locally

```bash
./scripts/setup.sh        # starts docker-compose (app + Redis)
curl http://localhost:8080/health
curl http://localhost:8080/api/hello
```

## Running tests

```bash
go test ./...
```

Integration tests use [miniredis](https://github.com/alicebob/miniredis) — no real Redis needed.

## Benchmarks

```bash
go test ./pkg/ratelimiter/... -bench=. -benchmem -run=^$
```

## Load test

```bash
k6 run scripts/loadtest-k6.js
```

## Endpoints

| Path | Description |
| --- | --- |
| `GET /health` | Liveness/readiness probe — returns `{"status":"ok"}` |
| `GET /metrics` | Prometheus metrics |
| `GET /api/*` | Rate-limited echo endpoint |

## Architecture

```text
HTTP request
    └── Middleware (KeyFn extracts client key)
            └── Limiter.Allow
                    ├── Strategy.Allow (token bucket / fixed window / custom)
                    │       └── Redis Lua script (atomic)
                    ├── allow  → 200 + X-RateLimit-Remaining
                    ├── deny   → 429 + Retry-After + X-RateLimit-Reset
                    └── error  → 503 (fail-closed) or 200 (fail-open)
```

Horizontal scaling works out of the box — all instances share the same Redis state.
