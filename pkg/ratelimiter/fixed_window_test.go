package ratelimiter

// White-box tests for FixedWindowStrategy — in the same package so we can
// inject a fake clock via the unexported nowFn field.

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newFWStrategy(t *testing.T, opts FixedWindowOptions) (*FixedWindowStrategy, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	s, err := NewFixedWindowStrategy(client, opts)
	if err != nil {
		t.Fatalf("NewFixedWindowStrategy: %v", err)
	}
	return s, mr
}

func TestFixedWindow_AllowDeny(t *testing.T) {
	s, _ := newFWStrategy(t, FixedWindowOptions{Limit: 3, Window: time.Minute})

	for i := 0; i < 3; i++ {
		r, err := s.Allow(context.Background(), "client1")
		if err != nil {
			t.Fatal(err)
		}
		if !r.Allowed {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}

	r, err := s.Allow(context.Background(), "client1")
	if err != nil {
		t.Fatal(err)
	}
	if r.Allowed {
		t.Fatal("4th request should be denied")
	}
	if r.Remaining != 0 {
		t.Fatalf("expected Remaining=0, got %d", r.Remaining)
	}
	if r.RetryAfter == 0 {
		t.Fatal("expected non-zero RetryAfter on denial")
	}
}

func TestFixedWindow_Remaining(t *testing.T) {
	s, _ := newFWStrategy(t, FixedWindowOptions{Limit: 5, Window: time.Minute})

	r, _ := s.Allow(context.Background(), "client1")
	if r.Remaining != 4 {
		t.Fatalf("expected Remaining=4 after first request, got %d", r.Remaining)
	}

	r, _ = s.Allow(context.Background(), "client1")
	if r.Remaining != 3 {
		t.Fatalf("expected Remaining=3 after second request, got %d", r.Remaining)
	}
}

func TestFixedWindow_WindowReset(t *testing.T) {
	window := time.Second
	s, _ := newFWStrategy(t, FixedWindowOptions{Limit: 2, Window: window})

	// Freeze time at the start of a window.
	epoch := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.nowFn = func() time.Time { return epoch }

	// Drain the window.
	if _, err := s.Allow(context.Background(), "key"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Allow(context.Background(), "key"); err != nil {
		t.Fatal(err)
	}

	r, _ := s.Allow(context.Background(), "key")
	if r.Allowed {
		t.Fatal("3rd request in window should be denied")
	}

	// Advance the fake clock past the window boundary.
	s.nowFn = func() time.Time { return epoch.Add(window) }

	r, err := s.Allow(context.Background(), "key")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Allowed {
		t.Fatal("first request in new window should be allowed")
	}
}

func TestFixedWindow_IsolatedClients(t *testing.T) {
	s, _ := newFWStrategy(t, FixedWindowOptions{Limit: 2, Window: time.Minute})

	// Drain client A.
	if _, err := s.Allow(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Allow(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}

	// client A is denied.
	r, _ := s.Allow(context.Background(), "a")
	if r.Allowed {
		t.Fatal("client A should be denied")
	}

	// client B has its own bucket — should be allowed.
	r, _ = s.Allow(context.Background(), "b")
	if !r.Allowed {
		t.Fatal("client B should be allowed")
	}
}

func TestFixedWindow_RetryAfterBoundary(t *testing.T) {
	window := 10 * time.Second
	s, _ := newFWStrategy(t, FixedWindowOptions{Limit: 1, Window: window})

	// Place "now" 3 seconds into a 10-second window.
	base := time.Date(2026, 1, 1, 0, 0, 3, 0, time.UTC)
	s.nowFn = func() time.Time { return base }

	if _, err := s.Allow(context.Background(), "k"); err != nil {
		t.Fatal(err)
	}

	r, _ := s.Allow(context.Background(), "k")
	// Retry-after should be ~7 seconds (time until window end).
	if r.RetryAfter < 6*time.Second || r.RetryAfter > 8*time.Second {
		t.Fatalf("expected RetryAfter ~7s, got %v", r.RetryAfter)
	}
}

func TestFixedWindow_ValidationErrors(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	_, err := NewFixedWindowStrategy(client, FixedWindowOptions{Limit: 0, Window: time.Minute})
	if err == nil {
		t.Fatal("expected error for zero Limit")
	}

	_, err = NewFixedWindowStrategy(client, FixedWindowOptions{Limit: 10, Window: 0})
	if err == nil {
		t.Fatal("expected error for zero Window")
	}
}
