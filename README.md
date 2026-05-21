# goratelimiter

A distributed HTTP rate limiter written in Go, using the token bucket algorithm backed by Redis.

## How it works

Each client is identified by a key (IP address by default, or any dimension you choose). A Redis hash stores `tokens` and `last_refill` for each client. An atomic Lua script computes token refill and consumption on every request, ensuring no race conditions across multiple service instances.

Responses include standard rate-limit headers:

| Header | Meaning |
| --- | --- |
| `X-RateLimit-Remaining` | Tokens left after this request |
| `Retry-After` | Seconds until the next token is available (only on 429) |
| `X-RateLimit-Reset` | Same as `Retry-After` (seconds until reset) |

## Configuration (standalone server)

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
go get github.com/mjghr/goratelimiter
```

### 2. Wire it up

```go
import (
    "net/http"
    "time"

    "github.com/mjghr/goratelimiter/pkg/ratelimiter"
)

func main() {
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
limiter, err := ratelimiter.NewWithClient(existingRedisClient, ratelimiter.Options{...})
```

### 3. Options explained

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `Capacity` | `float64` | `10` | Bucket size — how many requests a new client can fire in a burst before being throttled. |
| `RefillRate` | `float64` | `1` | Tokens added per second. A value of `2` means two requests per second in steady state. |
| `TTL` | `time.Duration` | `24h` | How long Redis keeps an idle bucket. Resets on every request. |
| `KeyFn` | `func(*http.Request) string` | client IP | How to identify a client. Override to rate-limit by API key, user ID, etc. |
| `FailOpen` | `bool` | `false` | What to do when Redis is down. `true` = allow all requests (availability over safety). `false` = return 503 (safety over availability). |
| `Logger` | `*slog.Logger` | `nil` | Structured log line per request with key, decision, remaining tokens, and retry-after. `nil` disables per-request logging. |

Example — rate-limit by API key with fail-open and logging:

```go
ratelimiter.Options{
    Capacity:   100,
    RefillRate: 10,
    FailOpen:   true,
    Logger:     slog.Default(),
    KeyFn: func(r *http.Request) string {
        return "key:" + r.Header.Get("X-API-Key")
    },
}
```

### 4. Response headers set automatically

| Header | Present on | Meaning |
| --- | --- | --- |
| `X-RateLimit-Remaining` | Every response | Tokens left after this request |
| `Retry-After` | 429 only | Seconds until the bucket refills enough for 1 request |
| `X-RateLimit-Reset` | 429 only | Same value as `Retry-After` |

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

Integration tests use [miniredis](https://github.com/alicebob/miniredis) and run without a real Redis instance.

## Benchmarks

```bash
go test ./pkg/ratelimiter/... -bench=. -benchmem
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
    └── Middleware (extracts client key via KeyFn)
            └── Redis Lua script (atomic token bucket)
                    ├── allow  → 200 + X-RateLimit-Remaining
                    ├── deny   → 429 + Retry-After + X-RateLimit-Reset
                    └── error  → 503 (fail-closed) or 200 (fail-open)
```

Horizontal scaling works out of the box — all instances share the same Redis state.
