package storage

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestNewRedisClient_InvalidURL(t *testing.T) {
	_, err := NewRedisClient("not-a-url")
	if err == nil {
		t.Fatal("expected parse error for invalid URL")
	}
}

func TestNewRedisClient_Success(t *testing.T) {
	mr := miniredis.RunT(t)

	client, err := NewRedisClient("redis://" + mr.Addr())
	if err != nil {
		t.Fatalf("expected successful client creation, got %v", err)
	}
	defer client.Close()

	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("expected ping to succeed, got %v", err)
	}
}

func TestRedisStore_GetSetBucket(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	store := NewRedisStore(client)

	gotTokens, gotLastRefill, err := store.GetBucket(context.Background(), "missing")
	if err != nil {
		t.Fatalf("GetBucket missing returned error: %v", err)
	}
	if gotTokens != 0 || gotLastRefill != 0 {
		t.Fatalf("expected missing bucket to be zeros, got tokens=%v lastRefill=%d", gotTokens, gotLastRefill)
	}

	err = store.SetBucket(context.Background(), "bucket:1", 3.5, 12345, 30)
	if err != nil {
		t.Fatalf("SetBucket returned error: %v", err)
	}

	gotTokens, gotLastRefill, err = store.GetBucket(context.Background(), "bucket:1")
	if err != nil {
		t.Fatalf("GetBucket returned error: %v", err)
	}
	if gotTokens != 3.5 || gotLastRefill != 12345 {
		t.Fatalf("unexpected bucket values: tokens=%v lastRefill=%d", gotTokens, gotLastRefill)
	}
}

func TestRedisStore_GetBucket_ParseErrors(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	store := NewRedisStore(client)

	if err := client.HSet(context.Background(), "bucket:invalid_tokens", "tokens", "x", "last_refill", "10").Err(); err != nil {
		t.Fatalf("seed failed: %v", err)
	}
	if _, _, err := store.GetBucket(context.Background(), "bucket:invalid_tokens"); err == nil {
		t.Fatal("expected parse error for tokens")
	}

	if err := client.HSet(context.Background(), "bucket:invalid_refill", "tokens", "1", "last_refill", "x").Err(); err != nil {
		t.Fatalf("seed failed: %v", err)
	}
	if _, _, err := store.GetBucket(context.Background(), "bucket:invalid_refill"); err == nil {
		t.Fatal("expected parse error for last_refill")
	}
}

func TestRedisStore_SetBucket_ErrorWhenRedisDown(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	store := NewRedisStore(client)
	mr.Close()

	if err := store.SetBucket(context.Background(), "bucket:down", 1, 1, 30); err == nil {
		t.Fatal("expected SetBucket to fail when Redis is down")
	}
}
