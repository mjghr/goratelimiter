package limiter

import (
	"testing"
	"time"
)

func TestTokenBucket_Allow(t *testing.T) {
	tb := NewTokenBucket(3, 1)

	for i := 0; i < 3; i++ {
		if !tb.Allow() {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}
	if tb.Allow() {
		t.Fatal("4th request should be denied")
	}
}

func TestTokenBucket_Refill(t *testing.T) {
	tb := NewTokenBucket(2, 10) // 10 tokens/sec
	tb.Allow()
	tb.Allow() // drain

	time.Sleep(150 * time.Millisecond) // ~1.5 tokens refilled
	if !tb.Allow() {
		t.Fatal("should be allowed after refill")
	}
}
