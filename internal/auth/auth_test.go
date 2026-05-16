package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/auth"
)

func TestMemoryAuthenticatorRateLimitsBeforeLookup(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryAPIKeyStore()
	limiter := auth.NewTokenBucketRateLimiter(100, 1)
	authenticator := auth.NewMemoryAuthenticatorWithRateLimiter(store, limiter)

	key := "odk_test"
	if err := store.CreateAPIKey(ctx, auth.APIKey{
		ID:        "key-1",
		Name:      "test",
		KeyHash:   auth.HashAPIKey(key),
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	first := authenticator.Authenticate(ctx, key)
	if !first.Authenticated {
		t.Fatalf("expected first auth to succeed: %#v", first)
	}

	second := authenticator.Authenticate(ctx, key)
	if !second.RateLimited {
		t.Fatalf("expected second auth to be rate limited: %#v", second)
	}
	if second.Authenticated {
		t.Fatal("rate-limited auth should not be authenticated")
	}
}
