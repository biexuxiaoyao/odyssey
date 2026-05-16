package auth

import (
	"testing"
	"time"
)

func TestTokenBucketRateLimiterAllowsBurstThenRejects(t *testing.T) {
	now := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	limiter := newTokenBucketRateLimiter(60, 2, func() time.Time { return now })

	if !limiter.Allow("key-1") {
		t.Fatal("first request should be allowed")
	}
	if !limiter.Allow("key-1") {
		t.Fatal("second request should be allowed")
	}
	if limiter.Allow("key-1") {
		t.Fatal("third request should be rejected")
	}
}

func TestTokenBucketRateLimiterRefillsPerIdentity(t *testing.T) {
	now := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	limiter := newTokenBucketRateLimiter(60, 1, func() time.Time { return now })

	if !limiter.Allow("key-1") {
		t.Fatal("initial key-1 request should be allowed")
	}
	if limiter.Allow("key-1") {
		t.Fatal("second key-1 request should be rejected")
	}
	if !limiter.Allow("key-2") {
		t.Fatal("separate identity should have separate bucket")
	}

	now = now.Add(time.Second)
	if !limiter.Allow("key-1") {
		t.Fatal("key-1 should refill after one second")
	}
}

func TestTokenBucketRateLimiterReset(t *testing.T) {
	now := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	limiter := newTokenBucketRateLimiter(60, 1, func() time.Time { return now })

	if !limiter.Allow("key-1") {
		t.Fatal("initial request should be allowed")
	}
	if limiter.Allow("key-1") {
		t.Fatal("bucket should be empty")
	}
	limiter.Reset("key-1")
	if !limiter.Allow("key-1") {
		t.Fatal("reset should restore burst capacity")
	}
}
