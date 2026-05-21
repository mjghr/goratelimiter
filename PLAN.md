# goratelimiter — Improvement Plan

> Roadmap for evolving the project from a working rate limiter into a
> production-grade, widely-adoptable Go library and standalone service.
>
> Total estimated effort: **~19–27 days**

---

## Phase 1 — Production Hardening
**Goal:** Make the existing service safe to run in production without surprises.
**Estimated time: 3–4 days**

### 1.1 Redis fail-open / fail-closed config (0.5 days)
- Add a `FailOpen bool` field to `Options`
- When `FailOpen: true`, allow the request on Redis error instead of returning 500
- When `FailOpen: false` (default), deny with 503 and a `Retry-After` header
- Add unit tests for both paths using a mock that returns errors

### 1.2 Accurate `Retry-After` header (0.5 days)
- Currently hardcoded to `"1"` regardless of actual refill time
- Compute `ceil((1 - currentTokens) / refillRate)` seconds and use that
- Return it as both the `Retry-After` header and a new `X-RateLimit-Reset` header
  (seconds until the bucket has at least 1 token)
- Update tests to assert the computed value

### 1.3 Graceful server shutdown (0.5 days)
- Wrap `http.ListenAndServe` with `http.Server` and a shutdown timeout
- Catch `SIGINT` / `SIGTERM` via `signal.NotifyContext`
- Call `server.Shutdown(ctx)` with a configurable drain timeout (default 10s)
- Ensures in-flight requests complete before the process exits

### 1.4 Structured logging with `log/slog` (1 day)
- Replace `log.Printf` in `main.go` with `slog.Info` / `slog.Error`
- Log each rate-limit decision: key, allowed/denied, remaining tokens, latency
- Add a `Logger *slog.Logger` field to `Options` (nil = no per-request logging)
- Emit a warning log when Redis latency exceeds a configurable threshold

### 1.5 Integration tests with miniredis (1 day)
- Add `github.com/alicebob/miniredis/v2` as a test dependency
- Write `pkg/ratelimiter/integration_test.go` covering:
  - Full allow/deny cycle through the real Lua script
  - Refill behaviour over time (advance miniredis clock)
  - TTL expiry resets the bucket correctly
  - Concurrent requests don't over-consume tokens (race detector)

### 1.6 Benchmarks (0.5 days)
- Add `BenchmarkAllow` in `pkg/ratelimiter/` using miniredis
- Add `BenchmarkMiddleware` measuring full request round-trip overhead
- Run with `-race` to surface any data races under load

---

## Phase 2 — Richer Rate Limit Strategies
**Goal:** Support the three most common limiting shapes so the library fits more use cases.
**Estimated time: 4–5 days**

### 2.1 Strategy interface (0.5 days)
- Define a `Strategy` interface in `pkg/ratelimiter/`:
  ```go
  type Strategy interface {
      Allow(ctx context.Context, key string) (bool, int, error)
  }
  ```
- Refactor `Limiter` to hold a `Strategy` internally
- Existing token bucket becomes `TokenBucketStrategy`

### 2.2 Fixed window counter (1.5 days)
- Implement `FixedWindowStrategy` using a Redis `INCR` + `EXPIREAT` Lua script
- Config: `Limit int`, `Window time.Duration`
- Simple and low-overhead; good for coarse quotas (1000 req/hour)
- Write unit + integration tests

### 2.3 Sliding window log (2 days)
- Implement `SlidingWindowStrategy` using a Redis sorted set
  - `ZADD key nowMs member` on each request
  - `ZREMRANGEBYSCORE key 0 (nowMs - windowMs)` to trim old entries
  - `ZCARD key` to count active requests
  - All three ops in a single Lua script for atomicity
- More accurate than fixed window (no boundary spike)
- Config: `Limit int`, `Window time.Duration`
- Write unit + integration tests

### 2.4 Expose strategy selection in `Options` (0.5 days)
- Add `Strategy Strategy` field to `Options` — defaults to `TokenBucket`
- Update README with a comparison table of all three strategies

---

## Phase 3 — Dynamic & Per-Route Limits
**Goal:** Support multi-tenant APIs where different clients and routes need different limits.
**Estimated time: 4–5 days**

### 3.1 Per-route middleware (1 day)
- Add a `Route` helper that wraps a handler with its own `Options`:
  ```go
  mux.Handle("/auth/", ratelimiter.Route(limiter, ratelimiter.Options{
      Capacity: 5, RefillRate: 1,
  })(authHandler))
  ```
- Each route gets an isolated bucket namespace (key prefix = route pattern)

### 3.2 Dynamic limit resolver (2 days)
- Add `LimitFn func(ctx context.Context, key string) (Options, error)` to `Options`
- When set, called on every request to fetch per-client limits
  (e.g. look up user tier from Redis or an in-memory cache)
- Add a `LimitCache TTL` to avoid a Redis roundtrip on every request
- Example: free tier = 10 req/s, pro = 500 req/s, enterprise = unlimited

### 3.3 Allowlist and blocklist (1 day)
- Add `Allowlist []string` (CIDR ranges) and `Blocklist []string` to `Options`
- Allowlisted IPs skip rate limiting entirely (return allowed=true, remaining=max)
- Blocklisted IPs are always denied (return 403, not 429)
- Support both exact IPs and CIDR notation (`10.0.0.0/8`)

### 3.4 Namespace support (0.5 days)
- Add `Namespace string` to `Options` (default: `"rl"`)
- Prefix all Redis keys with the namespace so multiple services share one Redis
  without key collisions
- Useful in multi-service deployments

### 3.5 Tests and docs for Phase 3 (0.5 days)
- Integration tests covering dynamic limits and allowlist/blocklist
- Update README with examples

---

## Phase 4 — Framework Adapters
**Goal:** Make the library easy to drop into any popular Go web framework.
**Estimated time: 3–4 days**

### 4.1 `go-chi` adapter (1 day)
- Create `pkg/adapters/chi/middleware.go`
- Wrap `ratelimiter.Middleware` as a `func(http.Handler) http.Handler`
  (chi already uses standard middleware, so this is mostly a convenience package
  with chi-aware key extraction, e.g. from `chi.URLParam`)

### 4.2 `gin` adapter (1 day)
- Create `pkg/adapters/gin/middleware.go`
- Implement `ratelimiter.GinMiddleware(l *Limiter) gin.HandlerFunc`
- Extract client key from `c.ClientIP()` by default (respects gin's trusted proxy config)

### 4.3 `echo` adapter (1 day)
- Create `pkg/adapters/echo/middleware.go`
- Implement `ratelimiter.EchoMiddleware(l *Limiter) echo.MiddlewareFunc`

### 4.4 Adapter tests and example apps (1 day)
- Unit tests for each adapter (mock Limiter)
- `examples/` directory with a minimal working server for each framework

---

## Phase 5 — Observability
**Goal:** Give operators full visibility into rate limit behaviour in production.
**Estimated time: 2–3 days**

### 5.1 Richer Prometheus metrics (1 day)
- Add `ratelimiter_token_level` histogram (distribution of remaining tokens per request)
- Add `ratelimiter_redis_latency_seconds` histogram (per-script latency)
- Add `ratelimiter_errors_total` counter labelled by error type
- Make metrics registration optional (some apps register their own Prometheus registry)

### 5.2 Grafana dashboard (1 day)
- Create `deployments/grafana/dashboard.json`
- Panels:
  - Request rate (allowed vs denied) per client key
  - Token level distribution over time
  - Redis latency p50 / p95 / p99
  - Error rate
- Include a `deployments/grafana/datasource.yaml` for provisioning

### 5.3 OpenTelemetry tracing (1 day)
- Add optional `Tracer trace.Tracer` to `Options`
- Create a span around each `Allow` call with attributes:
  `rl.key`, `rl.allowed`, `rl.remaining`, `rl.strategy`
- No-op when `Tracer` is nil so there's zero overhead if unused

---

## Phase 6 — Developer Experience
**Goal:** Make the library pleasant to use, easy to discover, and well-documented.
**Estimated time: 3–4 days**

### 6.1 `LimitFunc` helper (0.5 days)
- Add `ratelimiter.LimitFunc(l *Limiter, fn http.HandlerFunc) http.Handler`
  so callers don't need to wrap a `HandlerFunc` themselves
- Add `ratelimiter.Must(l *Limiter, err error) *Limiter` panic-on-error constructor
  for use in `var` blocks where error handling is awkward

### 6.2 `Options` validation and helpful errors (0.5 days)
- Validate `Options` in `withDefaults()`: negative Capacity, zero RefillRate, etc.
- Return descriptive errors like `"Capacity must be > 0"` instead of silent defaults

### 6.3 `godoc` examples (1 day)
- Add `Example*` functions in `pkg/ratelimiter/example_test.go`
- One for `New`, one for `NewWithClient`, one for a custom `KeyFn`
- These appear on pkg.go.dev and act as living documentation

### 6.4 GitHub Actions CI pipeline (1 day)
- Create `.github/workflows/ci.yml`:
  - `go vet`, `staticcheck`, `golangci-lint`
  - Unit tests on Go 1.23 and latest
  - Integration tests with a Redis service container
  - `go test -race` on every PR
- Add a `codecov` step with badge in README

### 6.5 CHANGELOG and versioning (0.5 days)
- Add `CHANGELOG.md` tracking changes per release
- Tag `v0.1.0` once Phase 1 is complete
- Tag `v0.2.0` after Phase 2, and so on
- Follow [Keep a Changelog](https://keepachangelog.com) format

### 6.6 Expand README (0.5 days)
- Add strategy comparison table
- Add framework adapter examples
- Add a badge row (CI, coverage, Go version, license)
- Add a "Why this over X?" section comparing to `tollbooth`, `go-redis-rate`, etc.

---

## Summary

| Phase | Focus | Estimated Time |
| --- | --- | --- |
| 1 | Production hardening | 3–4 days |
| 2 | Multiple strategies | 4–5 days |
| 3 | Dynamic & per-route limits | 4–5 days |
| 4 | Framework adapters | 3–4 days |
| 5 | Observability | 2–3 days |
| 6 | Developer experience | 3–4 days |
| **Total** | | **19–25 days** |

### Suggested order

Start with **Phase 1** — the hardening work makes everything that follows more reliable.
Then **Phase 2** (strategies) because it's the core value-add for library users.
Then **Phase 3** (dynamic limits) since it unlocks real multi-tenant use cases.
**Phases 4–6** can run in parallel once the core is stable.
