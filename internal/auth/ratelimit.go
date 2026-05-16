package auth

import (
	"sync"
	"time"
)

// RateLimiter bounds request attempts by caller identity.
type RateLimiter interface {
	Allow(key string) bool
	Reset(key string)
}

// TokenBucketRateLimiter is an in-memory token-bucket limiter.
type TokenBucketRateLimiter struct {
	mu            sync.Mutex
	ratePerSecond float64
	burst         float64
	tokens        map[string]float64
	last          map[string]time.Time
	now           func() time.Time
}

// NewTokenBucketRateLimiter creates a limiter using a per-minute refill rate.
func NewTokenBucketRateLimiter(ratePerMinute int, burst int) *TokenBucketRateLimiter {
	return newTokenBucketRateLimiter(ratePerMinute, burst, time.Now)
}

func newTokenBucketRateLimiter(ratePerMinute int, burst int, now func() time.Time) *TokenBucketRateLimiter {
	if ratePerMinute <= 0 {
		ratePerMinute = 100
	}
	if burst <= 0 {
		burst = ratePerMinute
	}
	if now == nil {
		now = time.Now
	}
	return &TokenBucketRateLimiter{
		ratePerSecond: float64(ratePerMinute) / 60.0,
		burst:         float64(burst),
		tokens:        map[string]float64{},
		last:          map[string]time.Time{},
		now:           now,
	}
}

// Allow consumes one token for the given key when capacity is available.
func (l *TokenBucketRateLimiter) Allow(key string) bool {
	if key == "" {
		key = "anonymous"
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	tokens, ok := l.tokens[key]
	if !ok {
		tokens = l.burst
	}
	if previous, ok := l.last[key]; ok {
		tokens += now.Sub(previous).Seconds() * l.ratePerSecond
		if tokens > l.burst {
			tokens = l.burst
		}
	}
	l.last[key] = now

	if tokens < 1 {
		l.tokens[key] = tokens
		return false
	}

	l.tokens[key] = tokens - 1
	return true
}

// Reset clears the limiter state for a caller identity.
func (l *TokenBucketRateLimiter) Reset(key string) {
	if key == "" {
		key = "anonymous"
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.tokens, key)
	delete(l.last, key)
}
