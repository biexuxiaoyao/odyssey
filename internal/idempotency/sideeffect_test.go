package idempotency_test

import (
	"context"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/idempotency"
)

// TestSideEffect_Deduplication verifies duplicate side effects are detected
func TestSideEffect_Deduplication(t *testing.T) {
	ctx := context.Background()
	store := idempotency.NewMemorySideEffectStore()
	manager := idempotency.NewSideEffectManager(store)

	invocationKey := "test/invoke/123"
	taskID := "task-abc"

	req := idempotency.SideEffectRequest{
		Provider:               "openai",
		OperationType:          "chat.completion",
		OperationName:          "gpt-4",
		RequestPayload:         []byte(`{"model":"gpt-4","messages":[{"role":"user","content":"hello"}]}`),
		ReconciliationStrategy: "idempotent",
	}

	// First call - creates side effect
	se1, err := manager.RecordSideEffect(ctx, invocationKey, taskID, req)
	if err != nil {
		t.Fatal(err)
	}
	if se1 == nil {
		t.Fatal("expected side effect")
	}

	// Second call with same invocation key - should return existing
	se2, err := manager.RecordSideEffect(ctx, invocationKey, taskID, req)
	if err != nil {
		t.Fatal(err)
	}
	if se2.ID != se1.ID {
		t.Fatalf("expected same side effect ID, got %s vs %s", se2.ID, se1.ID)
	}
}

// TestSideEffect_DifferentPayloadSameKey verifies collision detection
func TestSideEffect_DifferentPayloadSameKey(t *testing.T) {
	ctx := context.Background()
	store := idempotency.NewMemorySideEffectStore()
	manager := idempotency.NewSideEffectManager(store)

	invocationKey := "test/invoke/456"
	taskID := "task-def"

	req1 := idempotency.SideEffectRequest{
		Provider:       "openai",
		OperationType:  "chat.completion",
		RequestPayload: []byte(`{"model":"gpt-4","messages":[{"role":"user","content":"hello"}]}`),
	}

	req2 := idempotency.SideEffectRequest{
		Provider:       "openai",
		OperationType:  "chat.completion",
		RequestPayload: []byte(`{"model":"gpt-4","messages":[{"role":"user","content":"different"}]}`),
	}

	// First call
	_, err := manager.RecordSideEffect(ctx, invocationKey, taskID, req1)
	if err != nil {
		t.Fatal(err)
	}

	// Second call with different payload - should detect collision
	_, _, err = manager.CheckForDuplicate(ctx, invocationKey, req2.RequestPayload)
	if err == nil {
		t.Fatal("expected collision error")
	}
}

// TestSideEffect_PendingToCommitted verifies side effect lifecycle
func TestSideEffect_PendingToCommitted(t *testing.T) {
	ctx := context.Background()
	store := idempotency.NewMemorySideEffectStore()
	manager := idempotency.NewSideEffectManager(store)

	invocationKey := "test/invoke/789"
	taskID := "task-ghi"

	req := idempotency.SideEffectRequest{
		Provider:       "github",
		OperationType:  "pr.create",
		RequestPayload: []byte(`{"title":"PR","body":"description"}`),
	}

	// Record as pending
	se, err := manager.RecordPendingSideEffect(ctx, invocationKey, taskID, req)
	if err != nil {
		t.Fatal(err)
	}
	if se.Status != idempotency.SideEffectPending {
		t.Fatalf("expected pending, got %s", se.Status)
	}

	// Complete the side effect
	responsePayload := []byte(`{"number":123,"url":"https://github.com/pr/123"}`)
	err = manager.CompleteSideEffect(ctx, se.ID, responsePayload, "123")
	if err != nil {
		t.Fatal(err)
	}

	// Verify completion
	se2, err := store.GetSideEffect(ctx, se.ID)
	if err != nil {
		t.Fatal(err)
	}
	if se2.Status != idempotency.SideEffectCommitted {
		t.Fatalf("expected committed, got %s", se2.Status)
	}
	if se2.ExternalRef != "123" {
		t.Fatalf("expected external ref 123, got %s", se2.ExternalRef)
	}
}

// TestSideEffect_FailedSideEffect verifies failure handling
func TestSideEffect_FailedSideEffect(t *testing.T) {
	ctx := context.Background()
	store := idempotency.NewMemorySideEffectStore()
	manager := idempotency.NewSideEffectManager(store)

	invocationKey := "test/invoke/fail"
	taskID := "task-fail"

	req := idempotency.SideEffectRequest{
		Provider:       "slack",
		OperationType:  "chat.postMessage",
		RequestPayload: []byte(`{"channel":"#general","text":"hello"}`),
	}

	se, err := manager.RecordPendingSideEffect(ctx, invocationKey, taskID, req)
	if err != nil {
		t.Fatal(err)
	}

	// Mark as failed
	err = manager.FailSideEffect(ctx, se.ID, "rate limit exceeded")
	if err != nil {
		t.Fatal(err)
	}

	se2, err := store.GetSideEffect(ctx, se.ID)
	if err != nil {
		t.Fatal(err)
	}
	if se2.Status != idempotency.SideEffectFailed {
		t.Fatalf("expected failed, got %s", se2.Status)
	}
	if se2.Metadata["error"] != "rate limit exceeded" {
		t.Fatalf("expected error message, got %v", se2.Metadata["error"])
	}
}

// TestSideEffect_Report verifies report generation
func TestSideEffect_Report(t *testing.T) {
	ctx := context.Background()
	store := idempotency.NewMemorySideEffectStore()
	manager := idempotency.NewSideEffectManager(store)

	taskID := "task-report"

	// Create various side effects
	req := idempotency.SideEffectRequest{
		Provider:       "test",
		OperationType:  "test.op",
		RequestPayload: []byte(`{}`),
	}

	// Committed
	se1, _ := manager.RecordSideEffect(ctx, "key1", taskID, req)
	_ = se1

	// Pending
	se2, _ := manager.RecordPendingSideEffect(ctx, "key2", taskID, req)
	_ = se2

	report, err := manager.GenerateReport(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if report.TotalEffects < 2 {
		t.Fatalf("expected at least 2 effects, got %d", report.TotalEffects)
	}
	if report.CommittedEffects < 1 {
		t.Fatalf("expected at least 1 committed, got %d", report.CommittedEffects)
	}
	if report.PendingEffects < 1 {
		t.Fatalf("expected at least 1 pending, got %d", report.PendingEffects)
	}
}

// TestIdempotencyEnvelope_Execute verifies envelope execution
func TestIdempotencyEnvelope_Execute(t *testing.T) {
	ctx := context.Background()
	store := idempotency.NewMemorySideEffectStore()
	manager := idempotency.NewSideEffectManager(store)
	envelope := idempotency.NewSideEffectEnvelope(manager)

	invocationKey := "envelope/test/1"
	taskID := "task-envelope"

	req := idempotency.SideEffectRequest{
		Provider:       "test",
		OperationType:  "test.op",
		RequestPayload: []byte(`{"data":"test"}`),
	}

	callCount := 0
	operation := func() ([]byte, string, error) {
		callCount++
		return []byte(`{"result":"ok"}`), "ext-ref-1", nil
	}

	// First call
	resp1, ref1, err := envelope.Execute(ctx, invocationKey, taskID, req, operation)
	if err != nil {
		t.Fatal(err)
	}
	if callCount != 1 {
		t.Fatalf("expected 1 call, got %d", callCount)
	}
	if string(resp1) == "" {
		t.Fatal("expected response")
	}
	if ref1 != "ext-ref-1" {
		t.Fatalf("expected ref1, got %s", ref1)
	}

	// Second call - should use cached result
	resp2, ref2, err := envelope.Execute(ctx, invocationKey, taskID, req, operation)
	if err != nil {
		t.Fatal(err)
	}
	if callCount != 1 {
		t.Fatalf("expected still 1 call (deduped), got %d", callCount)
	}
	if string(resp2) == "" {
		t.Fatal("expected cached response")
	}
	if ref2 != ref1 {
		t.Fatalf("expected same ref, got %s vs %s", ref2, ref1)
	}
}

func TestTTLCleaner_RemovesExpiredCommitted(t *testing.T) {
	ctx := context.Background()
	store := idempotency.NewMemorySideEffectStore()

	old := time.Now().Add(-2 * time.Hour)
	recent := time.Now().Add(-10 * time.Minute)

	store.CreateSideEffect(ctx, idempotency.SideEffect{
		ID: "se-old", InvocationKey: "key-old", RequestHash: "h1",
		Status: idempotency.SideEffectCommitted, CompletedAt: &old, CreatedAt: old,
	})
	store.CreateSideEffect(ctx, idempotency.SideEffect{
		ID: "se-recent", InvocationKey: "key-recent", RequestHash: "h2",
		Status: idempotency.SideEffectCommitted, CompletedAt: &recent, CreatedAt: recent,
	})

	cleaner := idempotency.NewTTLCleaner(store, idempotency.TTLCleanerConfig{
		CommittedTTL: time.Hour,
	})
	result, err := cleaner.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result.CommittedRemoved != 1 {
		t.Fatalf("expected 1 committed removed, got %d", result.CommittedRemoved)
	}

	_, err = store.GetSideEffect(ctx, "se-old")
	if err == nil {
		t.Error("expected old side effect to be deleted")
	}
	_, err = store.GetSideEffect(ctx, "se-recent")
	if err != nil {
		t.Error("expected recent side effect to remain")
	}
}

func TestTTLCleaner_RetainsFailed(t *testing.T) {
	ctx := context.Background()
	store := idempotency.NewMemorySideEffectStore()

	old := time.Now().Add(-48 * time.Hour)
	store.CreateSideEffect(ctx, idempotency.SideEffect{
		ID: "se-failed", InvocationKey: "key-failed", RequestHash: "h1",
		Status: idempotency.SideEffectFailed, CompletedAt: &old, CreatedAt: old,
	})

	cleaner := idempotency.NewTTLCleaner(store, idempotency.TTLCleanerConfig{
		CommittedTTL:   time.Hour,
		ReconciledTTL:  time.Hour,
		PendingTTL:     time.Hour,
	})
	result, err := cleaner.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result.FailedRetained != 1 {
		t.Fatalf("expected 1 failed retained, got %d", result.FailedRetained)
	}

	_, err = store.GetSideEffect(ctx, "se-failed")
	if err != nil {
		t.Error("expected failed side effect to be retained")
	}
}

func TestTTLCleaner_ExpiresPending(t *testing.T) {
	ctx := context.Background()
	store := idempotency.NewMemorySideEffectStore()

	old := time.Now().Add(-2 * time.Hour)
	recent := time.Now().Add(-5 * time.Minute)

	store.CreateSideEffect(ctx, idempotency.SideEffect{
		ID: "se-pending-old", InvocationKey: "key-pold", RequestHash: "h1",
		Status: idempotency.SideEffectPending, CreatedAt: old,
	})
	store.CreateSideEffect(ctx, idempotency.SideEffect{
		ID: "se-pending-recent", InvocationKey: "key-precent", RequestHash: "h2",
		Status: idempotency.SideEffectPending, CreatedAt: recent,
	})

	cleaner := idempotency.NewTTLCleaner(store, idempotency.TTLCleanerConfig{
		PendingTTL: time.Hour,
	})
	result, err := cleaner.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result.PendingExpired != 1 {
		t.Fatalf("expected 1 pending expired, got %d", result.PendingExpired)
	}

	_, err = store.GetSideEffect(ctx, "se-pending-old")
	if err == nil {
		t.Error("expected old pending to be expired")
	}
	_, err = store.GetSideEffect(ctx, "se-pending-recent")
	if err != nil {
		t.Error("expected recent pending to remain")
	}
}
