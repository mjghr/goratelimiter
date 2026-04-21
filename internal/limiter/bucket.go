package limiter

import (
	"sync"
	"time"
)

type TokenBucket struct {
	capacity   float64
	tokens     float64
	lastRefill time.Time
	refillRate float64 // tokens per seconds
	mu         sync.Mutex
}

func NewTokenBucket(capacity float64, lastRefill float64) *TokenBucket {
	return &TokenBucket{
		capacity:   capacity,
		tokens:     capacity,
		lastRefill: time.Now(),
		refillRate: 0.01,
		mu:         sync.Mutex{},
	}
}

func (tb *TokenBucket) Allow() bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	elapsed := time.Since(tb.lastRefill)
	tb.tokens = min(tb.capacity, tb.tokens+elapsed.Seconds()*tb.refillRate)
	tb.lastRefill = time.Now()
	if tb.tokens >= 1 {
		tb.tokens -= 1
		return true
	}
	return false
}
