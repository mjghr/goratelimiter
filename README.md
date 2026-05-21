# RateLimiter

A distributed HTTP rate limiter written in Go, using the token bucket algorithm backed by Redis.

## How it works

Each client is identified by their IP address. A Redis hash stores `tokens` and `last_refill` for each client. An atomic Lua script computes token refill and consumption on every request, ensuring no race conditions across multiple service instances.

Responses include standard rate-limit headers:

| Header | Meaning |
| --- | --- |
| `X-RateLimit-Remaining` | Tokens left after this request |
| `Retry-After` | Seconds to wait (only on 429) |

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `REDIS_URL` | `redis://localhost:6379` | Redis connection string |
| `RATE_CAPACITY` | `10` | Max tokens per bucket |
| `RATE_REFILL_RATE` | `1` | Tokens added per second |
| `RATE_TTL` | `24h` | Bucket expiry (Go duration string) |
| `PORT` | `8080` | HTTP listen port |

## Using as a library in another Go project

### 1. Install

```bash
go get github.com/gh/SystemD/RateLimiter
```

### 2. Wire it up

```go
import (
    "net/http"
    "time"

    "github.com/gh/SystemD/RateLimiter/pkg/ratelimiter"
)

func main() {
    // New connects to Redis and returns a ready limiter.
    limiter, err := ratelimiter.New("redis://localhost:6379", ratelimiter.Options{
        Capacity:   10,
        RefillRate: 2,
        TTL:        24 * time.Hour,
    })
    if err != nil {
        log.Fatal(err)
    }

    mux := http.NewServeMux()
    mux.Handle("/api/", ratelimiter.Middleware(limiter)(myHandler))
    http.ListenAndServe(":8080", mux)
}
```

Already have a Redis client? Use `NewWithClient` instead:

```go
limiter := ratelimiter.NewWithClient(existingRedisClient, ratelimiter.Options{...})
```

### 3. Options explained

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `Capacity` | `float64` | `10` | The size of the bucket — how many requests a brand-new client can fire in a burst before being throttled. |
| `RefillRate` | `float64` | `1` | Tokens added to the bucket every second. This is the sustained request rate a client is allowed. A value of `2` means two requests per second in steady state. |
| `TTL` | `time.Duration` | `24h` | How long Redis keeps an idle bucket before deleting it. The timer resets on every request. Set this short to reclaim memory from one-off clients, or long to preserve tokens for returning users. |
| `KeyFn` | `func(*http.Request) string` | client IP | How to identify a client. By default the leftmost IP in `X-Forwarded-For` is used, falling back to `RemoteAddr`. Override to rate-limit by API key, user ID, or any other value. |

Example — rate-limit by API key instead of IP:

```go
ratelimiter.Options{
    Capacity:   100,
    RefillRate: 10,
    KeyFn: func(r *http.Request) string {
        return "key:" + r.Header.Get("X-API-Key")
    },
}
```

### 4. Response headers set automatically

| Header | Meaning |
| --- | --- |
| `X-RateLimit-Remaining` | Tokens left after this request |
| `Retry-After` | Seconds to wait (only present on 429) |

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
    └── RateLimitMiddleware (extracts client IP)
            └── Redis Lua script (atomic token bucket)
                    ├── allow → 200 + X-RateLimit-Remaining header
                    └── deny  → 429 + Retry-After header
```

Horizontal scaling works out of the box — all instances share the same Redis state.
