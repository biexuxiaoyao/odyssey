package dlq

import (
	"errors"
	"testing"
)

func TestDLQItemHasSuggestedActions(t *testing.T) {
	item := New("dlq-1", "task-1", "failed", errors.New("test error")).
		WithRetryCount(3).
		WithOwner("operator").
		WithSuggestedActions([]SuggestedAction{
			{Action: ActionRetry, Label: "Retry"},
			{Action: ActionCancel, Label: "Cancel"},
		})

	if item.ID != "dlq-1" {
		t.Fatalf("expected dlq-1, got %s", item.ID)
	}
	if item.TaskID != "task-1" {
		t.Fatalf("expected task-1, got %s", item.TaskID)
	}
	if item.RetryCount != 3 {
		t.Fatalf("expected 3, got %d", item.RetryCount)
	}
	if item.Owner != "operator" {
		t.Fatalf("expected operator, got %s", item.Owner)
	}
	if len(item.SuggestedActions) != 2 {
		t.Fatalf("expected 2 suggested actions, got %d", len(item.SuggestedActions))
	}
	if item.SuggestedActions[0].Action != ActionRetry {
		t.Fatalf("expected first action retry, got %s", item.SuggestedActions[0].Action)
	}
	if item.SuggestedActions[1].Action != ActionCancel {
		t.Fatalf("expected second action cancel, got %s", item.SuggestedActions[1].Action)
	}
}

func TestDLQItemDefaultHasNoActions(t *testing.T) {
	item := New("dlq-2", "task-2", "running", errors.New("simple error"))
	if item.RetryCount != 0 {
		t.Fatalf("expected 0 retry count, got %d", item.RetryCount)
	}
	if item.Owner != "" {
		t.Fatalf("expected empty owner, got %s", item.Owner)
	}
	if item.SuggestedActions != nil {
		t.Fatalf("expected nil suggested actions, got %v", item.SuggestedActions)
	}
}
