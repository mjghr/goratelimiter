package ratelimiter

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed fixed_window.lua
var fixedWindowScript string

// FixedWindowStrategy implements Strategy using a Redis counter per time window.
//
// Time is divided into fixed buckets of size Window. Each bucket tracks how
// many requests a client has made. Once the count exceeds Limit the request
// is denied until the window rolls over.
//
// Trade-off: simple and cheap (one INCR per request), but a client can
// double their effective rate by sending Limit requests at the end of one
// window and Limit more at the start of the next. Use SlidingWindowStrategy
// if that boundary burst is a concern.
type FixedWindowStrategy struct {
	client *redis.Client
	script *redis.Script
	limit  int
	window time.Duration
	nowFn  func() time.Time // injectable for testing
}

// FixedWindowOptions configures a FixedWindowStrategy.
type FixedWindowOptions struct {
	// Limit is the maximum number of requests allowed per Window.
	Limit int

	// Window is the duration of each time bucket.
	// Example: Window: time.Minute allows Limit requests per minute.
	Window time.Duration
}

func (o FixedWindowOptions) validate() error {
	if o.Limit <= 0 {
		return fmt.Errorf("ratelimiter: FixedWindowOptions.Limit must be > 0, got %d", o.Limit)
	}
	if o.Window <= 0 {
		return fmt.Errorf("ratelimiter: FixedWindowOptions.Window must be > 0, got %v", o.Window)
	}
	return nil
}

// NewFixedWindowStrategy creates a FixedWindowStrategy.
// Use it with NewWithStrategy to attach it to a Limiter:
//
//	strategy, err := ratelimiter.NewFixedWindowStrategy(client, ratelimiter.FixedWindowOptions{
//	    Limit:  100,
//	    Window: time.Minute,
//	})
//	limiter := ratelimiter.NewWithStrategy(strategy, opts)
func NewFixedWindowStrategy(client *redis.Client, opts FixedWindowOptions) (*FixedWindowStrategy, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	return &FixedWindowStrategy{
		client: client,
		script: redis.NewScript(fixedWindowScript),
		limit:  opts.Limit,
		window: opts.Window,
		nowFn:  time.Now,
	}, nil
}

// Allow increments the request counter for the current window and returns
// whether the request is within the limit.
func (s *FixedWindowStrategy) Allow(ctx context.Context, key string) (Result, error) {
	now := s.nowFn().UnixMilli()
	res, err := s.script.Run(
		ctx, s.client, []string{key},
		s.limit, s.window.Milliseconds(), now,
	).Slice()
	if err != nil {
		return Result{}, err
	}
	return Result{
		Allowed:    res[0].(int64) == 1,
		Remaining:  int(res[1].(int64)),
		RetryAfter: time.Duration(res[2].(int64)) * time.Millisecond,
	}, nil
}
