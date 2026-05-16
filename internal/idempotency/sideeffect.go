package idempotency

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"sync"
	"time"
)

// SideEffect represents an external side effect that has been committed
type SideEffect struct {
	ID                     string
	InvocationKey          string
	TaskID                 string
	Provider               string // e.g., "openai", "slack", "github"
	OperationType          string // e.g., "llm.completion", "slack.post", "github.pr"
	OperationName          string
	RequestHash            string
	ResponseHash           string
	ExternalRef            string // External reference ID (e.g., message ID, PR number)
	Status                 SideEffectStatus
	ReconciliationStrategy string // e.g., "idempotent", "compensate", "manual"
	Metadata               map[string]string
	CreatedAt              time.Time
	CompletedAt            *time.Time
}

// SideEffectStatus represents the status of a side effect
type SideEffectStatus string

const (
	// SideEffectPending means the side effect is in progress
	SideEffectPending SideEffectStatus = "pending"
	// SideEffectCommitted means the side effect has been successfully committed
	SideEffectCommitted SideEffectStatus = "committed"
	// SideEffectFailed means the side effect failed
	SideEffectFailed SideEffectStatus = "failed"
	// SideEffectReconciled means the side effect has been reconciled
	SideEffectReconciled SideEffectStatus = "reconciled"
)

// SideEffectStore defines the persistence interface for side effects
type SideEffectStore interface {
	CreateSideEffect(ctx context.Context, sideEffect SideEffect) error
	GetSideEffect(ctx context.Context, id string) (SideEffect, error)
	GetSideEffectByInvocationKey(ctx context.Context, invocationKey string) (SideEffect, error)
	UpdateSideEffect(ctx context.Context, sideEffect SideEffect) error
	ListSideEffectsByTask(ctx context.Context, taskID string) ([]SideEffect, error)
	ListPendingSideEffects(ctx context.Context) ([]SideEffect, error)
	ListSideEffectsByStatus(ctx context.Context, status SideEffectStatus) ([]SideEffect, error)
	DeleteSideEffect(ctx context.Context, id string) error
}

type MemorySideEffectStore struct {
	mu      sync.RWMutex
	effects map[string]SideEffect
	byKey   map[string]string
}

func NewMemorySideEffectStore() *MemorySideEffectStore {
	return &MemorySideEffectStore{
		effects: make(map[string]SideEffect),
		byKey:   make(map[string]string),
	}
}

func (s *MemorySideEffectStore) CreateSideEffect(_ context.Context, sideEffect SideEffect) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.effects[sideEffect.ID]; exists {
		sideEffect.ID = generateSideEffectID()
	}
	if _, exists := s.effects[sideEffect.ID]; exists {
		return fmt.Errorf("side effect %q already exists", sideEffect.ID)
	}
	key := sideEffectKey(sideEffect.InvocationKey, sideEffect.RequestHash)
	if existingID, exists := s.byKey[key]; exists {
		return fmt.Errorf("side effect invocation %q already exists as %q", sideEffect.InvocationKey, existingID)
	}
	s.effects[sideEffect.ID] = cloneSideEffect(sideEffect)
	s.byKey[key] = sideEffect.ID
	return nil
}

func (s *MemorySideEffectStore) GetSideEffect(_ context.Context, id string) (SideEffect, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sideEffect, ok := s.effects[id]
	if !ok {
		return SideEffect{}, fmt.Errorf("side effect %q not found", id)
	}
	return cloneSideEffect(sideEffect), nil
}

func (s *MemorySideEffectStore) GetSideEffectByInvocationKey(_ context.Context, invocationKey string) (SideEffect, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for key, id := range s.byKey {
		if sideEffectInvocationKey(key) == invocationKey {
			sideEffect := s.effects[id]
			if sideEffect.Status == SideEffectCommitted {
				return cloneSideEffect(sideEffect), nil
			}
		}
	}
	return SideEffect{}, fmt.Errorf("side effect for invocation %q not found", invocationKey)
}

func (s *MemorySideEffectStore) UpdateSideEffect(_ context.Context, sideEffect SideEffect) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.effects[sideEffect.ID]; !ok {
		return fmt.Errorf("side effect %q not found", sideEffect.ID)
	}
	s.effects[sideEffect.ID] = cloneSideEffect(sideEffect)
	s.byKey[sideEffectKey(sideEffect.InvocationKey, sideEffect.RequestHash)] = sideEffect.ID
	return nil
}

func (s *MemorySideEffectStore) ListSideEffectsByTask(_ context.Context, taskID string) ([]SideEffect, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var effects []SideEffect
	for _, sideEffect := range s.effects {
		if sideEffect.TaskID == taskID {
			effects = append(effects, cloneSideEffect(sideEffect))
		}
	}
	return effects, nil
}

func (s *MemorySideEffectStore) ListPendingSideEffects(_ context.Context) ([]SideEffect, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var effects []SideEffect
	for _, sideEffect := range s.effects {
		if sideEffect.Status == SideEffectPending {
			effects = append(effects, cloneSideEffect(sideEffect))
		}
	}
	return effects, nil
}

func (s *MemorySideEffectStore) ListSideEffectsByStatus(_ context.Context, status SideEffectStatus) ([]SideEffect, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var effects []SideEffect
	for _, sideEffect := range s.effects {
		if sideEffect.Status == status {
			effects = append(effects, cloneSideEffect(sideEffect))
		}
	}
	return effects, nil
}

func (s *MemorySideEffectStore) DeleteSideEffect(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	se, ok := s.effects[id]
	if !ok {
		return fmt.Errorf("side effect %q not found", id)
	}
	key := sideEffectKey(se.InvocationKey, se.RequestHash)
	delete(s.byKey, key)
	delete(s.effects, id)
	return nil
}

func cloneSideEffect(sideEffect SideEffect) SideEffect {
	next := sideEffect
	next.Metadata = make(map[string]string, len(sideEffect.Metadata))
	for key, value := range sideEffect.Metadata {
		next.Metadata[key] = value
	}
	return next
}

func sideEffectKey(invocationKey, requestHash string) string {
	return invocationKey + "\x00" + requestHash
}

func sideEffectInvocationKey(key string) string {
	for i := 0; i < len(key); i++ {
		if key[i] == 0 {
			return key[:i]
		}
	}
	return key
}

// SideEffectManager manages external side effects
type SideEffectManager struct {
	store SideEffectStore
}

// NewSideEffectManager creates a new side effect manager
func NewSideEffectManager(store SideEffectStore) *SideEffectManager {
	return &SideEffectManager{store: store}
}

// RecordSideEffect records a new side effect
func (m *SideEffectManager) RecordSideEffect(ctx context.Context, invocationKey string, taskID string, req SideEffectRequest) (*SideEffect, error) {
	// Check if side effect already exists for this invocation
	existing, err := m.store.GetSideEffectByInvocationKey(ctx, invocationKey)
	if err == nil && existing.ID != "" {
		// Side effect already recorded, return existing
		return &existing, nil
	}

	// Compute hashes
	requestHash := computeRequestHash(req.RequestPayload)
	responseHash := computeResponseHash(req.ResponsePayload)

	sideEffect := SideEffect{
		ID:                     generateSideEffectID(),
		InvocationKey:          invocationKey,
		TaskID:                 taskID,
		Provider:               req.Provider,
		OperationType:          req.OperationType,
		OperationName:          req.OperationName,
		RequestHash:            requestHash,
		ResponseHash:           responseHash,
		ExternalRef:            req.ExternalRef,
		Status:                 SideEffectCommitted,
		ReconciliationStrategy: req.ReconciliationStrategy,
		Metadata:               req.Metadata,
		CreatedAt:              time.Now().UTC(),
	}

	now := time.Now().UTC()
	sideEffect.CompletedAt = &now

	if err := m.store.CreateSideEffect(ctx, sideEffect); err != nil {
		return nil, fmt.Errorf("failed to create side effect: %w", err)
	}

	return &sideEffect, nil
}

// RecordPendingSideEffect records a side effect that is in progress
func (m *SideEffectManager) RecordPendingSideEffect(ctx context.Context, invocationKey string, taskID string, req SideEffectRequest) (*SideEffect, error) {
	requestHash := computeRequestHash(req.RequestPayload)

	sideEffect := SideEffect{
		ID:                     generateSideEffectID(),
		InvocationKey:          invocationKey,
		TaskID:                 taskID,
		Provider:               req.Provider,
		OperationType:          req.OperationType,
		OperationName:          req.OperationName,
		RequestHash:            requestHash,
		Status:                 SideEffectPending,
		ReconciliationStrategy: req.ReconciliationStrategy,
		Metadata:               req.Metadata,
		CreatedAt:              time.Now().UTC(),
	}

	if err := m.store.CreateSideEffect(ctx, sideEffect); err != nil {
		return nil, fmt.Errorf("failed to create pending side effect: %w", err)
	}

	return &sideEffect, nil
}

// CompleteSideEffect marks a pending side effect as completed
func (m *SideEffectManager) CompleteSideEffect(ctx context.Context, sideEffectID string, responsePayload []byte, externalRef string) error {
	sideEffect, err := m.store.GetSideEffect(ctx, sideEffectID)
	if err != nil {
		return fmt.Errorf("side effect not found: %w", err)
	}

	if sideEffect.Status != SideEffectPending {
		return fmt.Errorf("side effect is not pending: %s", sideEffect.Status)
	}

	sideEffect.ResponseHash = computeResponseHash(responsePayload)
	sideEffect.ExternalRef = externalRef
	sideEffect.Status = SideEffectCommitted
	now := time.Now().UTC()
	sideEffect.CompletedAt = &now

	if err := m.store.UpdateSideEffect(ctx, sideEffect); err != nil {
		return fmt.Errorf("failed to update side effect: %w", err)
	}

	return nil
}

// FailSideEffect marks a side effect as failed
func (m *SideEffectManager) FailSideEffect(ctx context.Context, sideEffectID string, errorMsg string) error {
	sideEffect, err := m.store.GetSideEffect(ctx, sideEffectID)
	if err != nil {
		return fmt.Errorf("side effect not found: %w", err)
	}

	sideEffect.Status = SideEffectFailed
	if sideEffect.Metadata == nil {
		sideEffect.Metadata = map[string]string{}
	}
	sideEffect.Metadata["error"] = errorMsg
	now := time.Now().UTC()
	sideEffect.CompletedAt = &now

	if err := m.store.UpdateSideEffect(ctx, sideEffect); err != nil {
		return fmt.Errorf("failed to update side effect: %w", err)
	}

	return nil
}

// ReconcileSideEffect reconciles a side effect with external system
func (m *SideEffectManager) ReconcileSideEffect(ctx context.Context, sideEffectID string, reconciler SideEffectReconciler) error {
	sideEffect, err := m.store.GetSideEffect(ctx, sideEffectID)
	if err != nil {
		return fmt.Errorf("side effect not found: %w", err)
	}

	if sideEffect.Status != SideEffectPending && sideEffect.Status != SideEffectFailed {
		return nil // Already reconciled or committed
	}

	// Call the reconciler
	result, err := reconciler.Reconcile(ctx, sideEffect)
	if err != nil {
		return fmt.Errorf("reconciliation failed: %w", err)
	}

	// Update side effect based on reconciliation result
	sideEffect.Status = result.Status
	sideEffect.ExternalRef = result.ExternalRef
	if result.ResponseHash != "" {
		sideEffect.ResponseHash = result.ResponseHash
	}
	now := time.Now().UTC()
	sideEffect.CompletedAt = &now

	if err := m.store.UpdateSideEffect(ctx, sideEffect); err != nil {
		return fmt.Errorf("failed to update side effect: %w", err)
	}

	return nil
}

// SideEffectRequest is a request to record a side effect
type SideEffectRequest struct {
	Provider               string
	OperationType          string
	OperationName          string
	RequestPayload         []byte
	ResponsePayload        []byte
	ExternalRef            string
	ReconciliationStrategy string
	Metadata               map[string]string
}

// SideEffectReconciler reconciles side effects with external systems
type SideEffectReconciler interface {
	Reconcile(ctx context.Context, sideEffect SideEffect) (ReconciliationResult, error)
}

// ReconciliationResult is the result of reconciling a side effect
type ReconciliationResult struct {
	Status       SideEffectStatus
	ExternalRef  string
	ResponseHash string
}

// GetSideEffectsForRecovery retrieves side effects needed for recovery
func (m *SideEffectManager) GetSideEffectsForRecovery(ctx context.Context, taskID string) ([]SideEffect, error) {
	return m.store.ListSideEffectsByTask(ctx, taskID)
}

// CheckForDuplicate checks if a side effect with the same request already exists
func (m *SideEffectManager) CheckForDuplicate(ctx context.Context, invocationKey string, requestPayload []byte) (*SideEffect, bool, error) {
	existing, err := m.store.GetSideEffectByInvocationKey(ctx, invocationKey)
	if err != nil {
		return nil, false, nil // Not found
	}

	// Verify request hash matches
	requestHash := computeRequestHash(requestPayload)
	if existing.RequestHash != requestHash {
		// Same invocation key but different request - this shouldn't happen
		return nil, false, fmt.Errorf("invocation key collision detected")
	}

	return &existing, true, nil
}

// computeRequestHash computes a hash of the request payload
func computeRequestHash(payload []byte) string {
	if len(payload) == 0 {
		return ""
	}
	h := sha256.Sum256(payload)
	return hex.EncodeToString(h[:])
}

// computeResponseHash computes a hash of the response payload
func computeResponseHash(payload []byte) string {
	if len(payload) == 0 {
		return ""
	}
	h := sha256.Sum256(payload)
	return hex.EncodeToString(h[:])
}

// generateSideEffectID generates a unique side effect ID
func generateSideEffectID() string {
	return fmt.Sprintf("se_%d_%d", time.Now().UnixNano(), rand.Int63())
}

// SideEffectEnvelope wraps an operation with side effect tracking
type SideEffectEnvelope struct {
	manager *SideEffectManager
}

// NewSideEffectEnvelope creates a new side effect envelope
func NewSideEffectEnvelope(manager *SideEffectManager) *SideEffectEnvelope {
	return &SideEffectEnvelope{manager: manager}
}

// Execute executes an operation with side effect tracking
func (e *SideEffectEnvelope) Execute(ctx context.Context, invocationKey string, taskID string, req SideEffectRequest, operation func() ([]byte, string, error)) ([]byte, string, error) {
	// Check for duplicate
	existing, isDuplicate, err := e.manager.CheckForDuplicate(ctx, invocationKey, req.RequestPayload)
	if err != nil {
		return nil, "", err
	}
	if isDuplicate && existing.Status == SideEffectCommitted {
		// Return cached result
		return []byte(existing.ResponseHash), existing.ExternalRef, nil
	}

	// Record pending side effect
	sideEffect, err := e.manager.RecordPendingSideEffect(ctx, invocationKey, taskID, req)
	if err != nil {
		return nil, "", err
	}

	// Execute the operation
	responsePayload, externalRef, err := operation()
	if err != nil {
		// Mark as failed
		_ = e.manager.FailSideEffect(ctx, sideEffect.ID, err.Error())
		return nil, "", err
	}

	// Complete the side effect
	if err := e.manager.CompleteSideEffect(ctx, sideEffect.ID, responsePayload, externalRef); err != nil {
		return nil, "", err
	}

	return responsePayload, externalRef, nil
}

// SideEffectReport is a report of side effects for a task
type SideEffectReport struct {
	TaskID            string
	TotalEffects      int
	CommittedEffects  int
	PendingEffects    int
	FailedEffects     int
	ReconciledEffects int
	Effects           []SideEffect
}

// GenerateReport generates a side effect report for a task
func (m *SideEffectManager) GenerateReport(ctx context.Context, taskID string) (*SideEffectReport, error) {
	effects, err := m.store.ListSideEffectsByTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to list side effects: %w", err)
	}

	report := &SideEffectReport{
		TaskID:  taskID,
		Effects: effects,
	}

	for _, effect := range effects {
		report.TotalEffects++
		switch effect.Status {
		case SideEffectCommitted:
			report.CommittedEffects++
		case SideEffectPending:
			report.PendingEffects++
		case SideEffectFailed:
			report.FailedEffects++
		case SideEffectReconciled:
			report.ReconciledEffects++
		}
	}

	return report, nil
}

// MarshalJSON implements json.Marshaler for SideEffect
func (se SideEffect) MarshalJSON() ([]byte, error) {
	type Alias SideEffect
	return json.Marshal(&struct {
		CreatedAt   string  `json:"created_at"`
		CompletedAt *string `json:"completed_at,omitempty"`
		*Alias
	}{
		CreatedAt:   se.CreatedAt.Format(time.RFC3339Nano),
		CompletedAt: formatTimePtr(se.CompletedAt),
		Alias:       (*Alias)(&se),
	})
}

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.RFC3339Nano)
	return &s
}

type TTLCleanerConfig struct {
	CommittedTTL time.Duration
	ReconciledTTL time.Duration
	PendingTTL   time.Duration
}

type TTLCleaner struct {
	store  SideEffectStore
	config TTLCleanerConfig
}

func NewTTLCleaner(store SideEffectStore, config TTLCleanerConfig) *TTLCleaner {
	return &TTLCleaner{store: store, config: config}
}

type TTLCleanerResult struct {
	CommittedRemoved  int
	ReconciledRemoved int
	PendingExpired    int
	FailedRetained    int
}

func (c *TTLCleaner) Run(ctx context.Context) (*TTLCleanerResult, error) {
	result := &TTLCleanerResult{}
	now := time.Now()

	if c.config.CommittedTTL > 0 {
		effects, err := c.store.ListSideEffectsByStatus(ctx, SideEffectCommitted)
		if err != nil {
			return nil, fmt.Errorf("list committed: %w", err)
		}
		for _, se := range effects {
			if se.CompletedAt != nil && now.Sub(*se.CompletedAt) > c.config.CommittedTTL {
				if err := c.store.DeleteSideEffect(ctx, se.ID); err != nil {
					return nil, fmt.Errorf("delete committed %s: %w", se.ID, err)
				}
				result.CommittedRemoved++
			}
		}
	}

	if c.config.ReconciledTTL > 0 {
		effects, err := c.store.ListSideEffectsByStatus(ctx, SideEffectReconciled)
		if err != nil {
			return nil, fmt.Errorf("list reconciled: %w", err)
		}
		for _, se := range effects {
			if se.CompletedAt != nil && now.Sub(*se.CompletedAt) > c.config.ReconciledTTL {
				if err := c.store.DeleteSideEffect(ctx, se.ID); err != nil {
					return nil, fmt.Errorf("delete reconciled %s: %w", se.ID, err)
				}
				result.ReconciledRemoved++
			}
		}
	}

	if c.config.PendingTTL > 0 {
		effects, err := c.store.ListSideEffectsByStatus(ctx, SideEffectPending)
		if err != nil {
			return nil, fmt.Errorf("list pending: %w", err)
		}
		for _, se := range effects {
			if now.Sub(se.CreatedAt) > c.config.PendingTTL {
				if err := c.store.DeleteSideEffect(ctx, se.ID); err != nil {
					return nil, fmt.Errorf("delete expired pending %s: %w", se.ID, err)
				}
				result.PendingExpired++
			}
		}
	}

	failed, err := c.store.ListSideEffectsByStatus(ctx, SideEffectFailed)
	if err != nil {
		return nil, fmt.Errorf("list failed: %w", err)
	}
	result.FailedRetained = len(failed)

	return result, nil
}
