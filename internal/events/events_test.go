package events

import (
	"testing"
	"time"
)

func TestNewEvent(t *testing.T) {
	e := New("task-1", TaskCreated, map[string]string{"state": "created"})
	if e.TaskID != "task-1" {
		t.Fatalf("expected task-1, got %s", e.TaskID)
	}
	if e.Type != TaskCreated {
		t.Fatalf("expected %s, got %s", TaskCreated, e.Type)
	}
	if e.EventVersion != 1 {
		t.Fatalf("expected EventVersion=1, got %d", e.EventVersion)
	}
	if e.CreatedAt.IsZero() {
		t.Fatal("expected non-zero CreatedAt")
	}
}

func TestEventChainMethods(t *testing.T) {
	now := time.Now().UTC()
	e := New("task-2", TaskStarted, map[string]string{"state": "running"}).
		WithCausationID("evt_1").
		WithCorrelationID("run_abc").
		WithTraceID("trace_xyz").
		WithActor("operator", "admin")

	if e.CausationID != "evt_1" {
		t.Fatalf("expected evt_1, got %s", e.CausationID)
	}
	if e.CorrelationID != "run_abc" {
		t.Fatalf("expected run_abc, got %s", e.CorrelationID)
	}
	if e.TraceID != "trace_xyz" {
		t.Fatalf("expected trace_xyz, got %s", e.TraceID)
	}
	if e.ActorType != "operator" {
		t.Fatalf("expected operator, got %s", e.ActorType)
	}
	if e.ActorID != "admin" {
		t.Fatalf("expected admin, got %s", e.ActorID)
	}
	_ = now
}

func TestEventTypeConstants(t *testing.T) {
	types := []Type{
		TaskCreated, TaskStarted, TaskCanceled, TaskCompleted, TaskFailed,
		TaskPaused, TaskRestored, TaskResumed, TaskRetried, TaskArchived,
		StateTransitioned,
		InvocationStarted, InvocationDeduped, InvocationDone, InvocationFailed,
		LeaseAcquired, LeaseRenewed, LeaseReleased, LeaseRejected,
		ArtifactCreated,
		ReviewRequested, ReviewApproved, ReviewRejected,
		WatcherTriggered,
	}
	if len(types) != 24 {
		t.Fatalf("expected 24 event types, got %d", len(types))
	}
}

func TestEventPayloadClone(t *testing.T) {
	original := map[string]string{"key": "value"}
	e := New("task-3", TaskCompleted, original)
	original["key"] = "mutated"
	if e.Payload["key"] != "value" {
		t.Fatal("payload should be cloned, not reference the original map")
	}
}
