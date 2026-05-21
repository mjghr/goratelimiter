package util

import (
	"testing"
	"time"
)

func TestNowMillis_WithinExpectedBounds(t *testing.T) {
	start := time.Now().UnixMilli()
	got := NowMillis()
	end := time.Now().UnixMilli()

	if got < start || got > end {
		t.Fatalf("NowMillis out of expected bounds: got=%d start=%d end=%d", got, start, end)
	}
}

func TestErrRateLimitedMessage(t *testing.T) {
	if ErrRateLimited.Error() != "rate limit exceeded" {
		t.Fatalf("unexpected ErrRateLimited message: %q", ErrRateLimited.Error())
	}
}
