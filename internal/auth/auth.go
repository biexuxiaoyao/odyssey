package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// APIKey represents a stored API key credential.
type APIKey struct {
	ID          string
	Name        string
	KeyHash     string
	Permissions []string
	CreatedAt   time.Time
	ExpiresAt   *time.Time
}

// AuthResult is the outcome of an authentication attempt.
type AuthResult struct {
	Authenticated bool
	APIKeyID      string
	Error         string
	RateLimited   bool
}

// Authenticator verifies API keys.
type Authenticator interface {
	Authenticate(ctx context.Context, key string) AuthResult
	Validate(ctx context.Context, keyID string) bool
}

// APIKeyStore persists API keys.
type APIKeyStore interface {
	CreateAPIKey(ctx context.Context, key APIKey) error
	GetAPIKey(ctx context.Context, id string) (APIKey, error)
	GetAPIKeyByHash(ctx context.Context, hash string) (APIKey, error)
	RevokeAPIKey(ctx context.Context, id string) error
	ListAPIKeys(ctx context.Context) ([]APIKey, error)
}

// HashAPIKey returns the SHA-256 hex digest of the given key.
func HashAPIKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// GenerateAPIKey generates a random API key with the "odk_" prefix.
func GenerateAPIKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate random bytes: %w", err)
	}
	return "odk_" + hex.EncodeToString(b), nil
}

// --- MemoryAPIKeyStore ---

// MemoryAPIKeyStore is an in-memory implementation of APIKeyStore.
type MemoryAPIKeyStore struct {
	mu      sync.RWMutex
	keys    map[string]APIKey // id -> APIKey
	hashIdx map[string]string // hash -> id
}

// NewMemoryAPIKeyStore creates a new MemoryAPIKeyStore.
func NewMemoryAPIKeyStore() *MemoryAPIKeyStore {
	return &MemoryAPIKeyStore{
		keys:    make(map[string]APIKey),
		hashIdx: make(map[string]string),
	}
}

func (s *MemoryAPIKeyStore) CreateAPIKey(_ context.Context, key APIKey) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.keys[key.ID]; exists {
		return fmt.Errorf("api key %q already exists", key.ID)
	}
	s.keys[key.ID] = key
	s.hashIdx[key.KeyHash] = key.ID
	return nil
}

func (s *MemoryAPIKeyStore) GetAPIKey(_ context.Context, id string) (APIKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key, ok := s.keys[id]
	if !ok {
		return APIKey{}, fmt.Errorf("api key %q not found", id)
	}
	return key, nil
}

func (s *MemoryAPIKeyStore) GetAPIKeyByHash(_ context.Context, hash string) (APIKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.hashIdx[hash]
	if !ok {
		return APIKey{}, fmt.Errorf("api key with hash %q not found", hash)
	}
	return s.keys[id], nil
}

func (s *MemoryAPIKeyStore) RevokeAPIKey(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, ok := s.keys[id]
	if !ok {
		return fmt.Errorf("api key %q not found", id)
	}
	delete(s.keys, id)
	delete(s.hashIdx, key.KeyHash)
	return nil
}

func (s *MemoryAPIKeyStore) ListAPIKeys(_ context.Context) ([]APIKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]APIKey, 0, len(s.keys))
	for _, key := range s.keys {
		result = append(result, key)
	}
	return result, nil
}

// --- MemoryAuthenticator ---

// MemoryAuthenticator is an in-memory implementation of Authenticator backed by an APIKeyStore.
type MemoryAuthenticator struct {
	store       APIKeyStore
	rateLimiter RateLimiter
}

// NewMemoryAuthenticator creates a new MemoryAuthenticator.
func NewMemoryAuthenticator(store APIKeyStore) *MemoryAuthenticator {
	return &MemoryAuthenticator{store: store}
}

// NewMemoryAuthenticatorWithRateLimiter creates an authenticator with request limiting.
func NewMemoryAuthenticatorWithRateLimiter(store APIKeyStore, limiter RateLimiter) *MemoryAuthenticator {
	return &MemoryAuthenticator{store: store, rateLimiter: limiter}
}

func (a *MemoryAuthenticator) Authenticate(ctx context.Context, key string) AuthResult {
	if a.rateLimiter != nil && !a.rateLimiter.Allow(key) {
		return AuthResult{
			Authenticated: false,
			Error:         "rate limit exceeded",
			RateLimited:   true,
		}
	}
	hash := HashAPIKey(key)
	apiKey, err := a.store.GetAPIKeyByHash(ctx, hash)
	if err != nil {
		return AuthResult{
			Authenticated: false,
			Error:         "invalid api key",
		}
	}
	if apiKey.ExpiresAt != nil && apiKey.ExpiresAt.Before(time.Now()) {
		return AuthResult{
			Authenticated: false,
			APIKeyID:      apiKey.ID,
			Error:         "api key expired",
		}
	}
	return AuthResult{
		Authenticated: true,
		APIKeyID:      apiKey.ID,
	}
}

func (a *MemoryAuthenticator) Validate(ctx context.Context, keyID string) bool {
	_, err := a.store.GetAPIKey(ctx, keyID)
	return err == nil
}
