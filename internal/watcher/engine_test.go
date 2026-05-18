package watcher

import (
	"context"
	"os"
	"testing"
	"time"
)

type mockActionHandler struct {
	createdTasks   []map[string]string
	runTasks       []string
	reviewRequests []map[string]string
	notifications  []map[string]string
}

func (m *mockActionHandler) CreateTask(ctx context.Context, config map[string]string) (string, error) {
	m.createdTasks = append(m.createdTasks, config)
	return "new-task-id", nil
}

func (m *mockActionHandler) RunTask(ctx context.Context, taskID string) error {
	m.runTasks = append(m.runTasks, taskID)
	return nil
}

func (m *mockActionHandler) RequestReview(ctx context.Context, config map[string]string) (string, error) {
	m.reviewRequests = append(m.reviewRequests, config)
	return "new-review-id", nil
}

func (m *mockActionHandler) EmitNotification(ctx context.Context, config map[string]string) error {
	m.notifications = append(m.notifications, config)
	return nil
}

func setupEngine() (*Engine, *MemoryStore, *mockActionHandler) {
	store := NewMemoryStore()
	handler := &mockActionHandler{}
	engine := NewEngine(store, handler)
	return engine, store, handler
}

func createTestRule(store *MemoryStore, name string, eventTypes []string, conditions []RuleCondition, actions []RuleAction) Rule {
	rule := Rule{
		ID:         store.NewID("rule"),
		Name:       name,
		EventTypes: eventTypes,
		Conditions: conditions,
		Actions:    actions,
		Status:     RuleEnabled,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	store.CreateRule(context.Background(), rule)
	return rule
}

func TestEngine_MatchesEventType(t *testing.T) {
	engine, store, handler := setupEngine()

	createTestRule(store, "completion-rule",
		[]string{"task.completed"},
		nil,
		[]RuleAction{{Type: ActionCreateTask, Config: map[string]string{"pluginId": "hello-world"}}})

	records, err := engine.ProcessEvent(context.Background(), "task.completed", "task-1", map[string]string{"pluginId": "novel"})
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 trigger record, got %d", len(records))
	}
	if len(handler.createdTasks) != 1 {
		t.Fatalf("expected 1 created task, got %d", len(handler.createdTasks))
	}

	// Non-matching event type should not trigger
	records, err = engine.ProcessEvent(context.Background(), "task.started", "task-2", map[string]string{"pluginId": "novel"})
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Fatalf("expected 0 trigger records for non-matching event, got %d", len(records))
	}
}

func TestEngine_WildcardEventType(t *testing.T) {
	engine, store, handler := setupEngine()

	createTestRule(store, "all-tasks",
		[]string{"task.*"},
		nil,
		[]RuleAction{{Type: ActionEmitNotification, Config: map[string]string{"message": "task event"}}})

	records, _ := engine.ProcessEvent(context.Background(), "task.completed", "task-1", nil)
	if len(records) != 1 {
		t.Fatalf("expected wildcard to match task.completed, got %d records", len(records))
	}
	if len(handler.notifications) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(handler.notifications))
	}

	// Should also match task.started, task.failed, etc.
	records, _ = engine.ProcessEvent(context.Background(), "task.failed", "task-2", nil)
	if len(records) != 1 {
		t.Fatalf("expected wildcard to match task.failed, got %d records", len(records))
	}
}

func TestEngine_ConditionEquals(t *testing.T) {
	engine, store, handler := setupEngine()

	createTestRule(store, "novel-only",
		[]string{"task.completed"},
		[]RuleCondition{{Field: "pluginId", Operator: OpEquals, Value: "novel"}},
		[]RuleAction{{Type: ActionCreateTask, Config: map[string]string{"pluginId": "review"}}})

	// Matching condition
	engine.ProcessEvent(context.Background(), "task.completed", "task-1", map[string]string{"pluginId": "novel"})
	if len(handler.createdTasks) != 1 {
		t.Fatalf("expected 1 task for matching condition, got %d", len(handler.createdTasks))
	}

	// Non-matching condition
	handler.createdTasks = nil
	engine.ProcessEvent(context.Background(), "task.completed", "task-2", map[string]string{"pluginId": "hello-world"})
	if len(handler.createdTasks) != 0 {
		t.Fatalf("expected 0 tasks for non-matching condition, got %d", len(handler.createdTasks))
	}
}

func TestEngine_ConditionContains(t *testing.T) {
	engine, store, handler := setupEngine()

	createTestRule(store, "contains-test",
		[]string{"task.completed"},
		[]RuleCondition{{Field: "output", Operator: OpContains, Value: "error"}},
		[]RuleAction{{Type: ActionRequestReview, Config: map[string]string{"taskId": "{{taskId}}", "requestedBy": "watcher"}}})

	engine.ProcessEvent(context.Background(), "task.completed", "task-1", map[string]string{"output": "an error occurred during processing"})
	if len(handler.reviewRequests) != 1 {
		t.Fatalf("expected 1 review request for contains match, got %d", len(handler.reviewRequests))
	}
}

func TestEngine_ConditionRegex(t *testing.T) {
	engine, store, handler := setupEngine()

	createTestRule(store, "regex-test",
		[]string{"task.failed"},
		[]RuleCondition{{Field: "error", Operator: OpRegex, Value: "^timeout.*"}},
		[]RuleAction{{Type: ActionCreateTask, Config: map[string]string{"name": "retry"}}})

	engine.ProcessEvent(context.Background(), "task.failed", "task-1", map[string]string{"error": "timeout exceeded after 30s"})
	if len(handler.createdTasks) != 1 {
		t.Fatalf("expected regex match, got %d tasks", len(handler.createdTasks))
	}
}

func TestEngine_MultipleConditions(t *testing.T) {
	engine, store, handler := setupEngine()

	createTestRule(store, "multi-cond",
		[]string{"task.completed"},
		[]RuleCondition{
			{Field: "pluginId", Operator: OpEquals, Value: "novel"},
			{Field: "words", Operator: OpNotEquals, Value: "0"},
		},
		[]RuleAction{{Type: ActionRequestReview, Config: map[string]string{"taskId": "{{taskId}}"}}})

	// Both conditions match
	engine.ProcessEvent(context.Background(), "task.completed", "task-1", map[string]string{"pluginId": "novel", "words": "50000"})
	if len(handler.reviewRequests) != 1 {
		t.Fatalf("expected 1 review when both conditions match, got %d", len(handler.reviewRequests))
	}

	// One condition fails
	handler.reviewRequests = nil
	engine.ProcessEvent(context.Background(), "task.completed", "task-2", map[string]string{"pluginId": "novel", "words": "0"})
	if len(handler.reviewRequests) != 0 {
		t.Fatalf("expected 0 reviews when one condition fails, got %d", len(handler.reviewRequests))
	}
}

func TestEngine_Idempotency(t *testing.T) {
	engine, store, handler := setupEngine()

	createTestRule(store, "idempotent-rule",
		[]string{"task.completed"},
		nil,
		[]RuleAction{{Type: ActionCreateTask, Config: map[string]string{"pluginId": "hello-world"}}})

	// First trigger
	engine.ProcessEvent(context.Background(), "task.completed", "task-1", map[string]string{})
	if len(handler.createdTasks) != 1 {
		t.Fatalf("expected 1 task on first trigger, got %d", len(handler.createdTasks))
	}

	// Second trigger of same event+task — should be skipped
	handler.createdTasks = nil
	records, _ := engine.ProcessEvent(context.Background(), "task.completed", "task-1", map[string]string{})
	if len(handler.createdTasks) != 0 {
		t.Fatalf("expected 0 tasks on duplicate trigger, got %d", len(handler.createdTasks))
	}
	// Should still return empty records (not re-triggered)
	if len(records) != 0 {
		t.Fatalf("expected 0 records on duplicate, got %d", len(records))
	}
}

func TestEngine_DisabledRule(t *testing.T) {
	engine, store, handler := setupEngine()

	rule := createTestRule(store, "disabled-rule",
		[]string{"task.completed"},
		nil,
		[]RuleAction{{Type: ActionCreateTask, Config: map[string]string{"pluginId": "hello-world"}}})

	rule.Status = RuleDisabled
	store.UpdateRule(context.Background(), rule)

	engine.ProcessEvent(context.Background(), "task.completed", "task-1", map[string]string{})
	if len(handler.createdTasks) != 0 {
		t.Fatalf("expected 0 tasks for disabled rule, got %d", len(handler.createdTasks))
	}
}

func TestEngine_DryRun(t *testing.T) {
	store := NewMemoryStore()
	rule := createTestRule(store, "test-rule",
		[]string{"task.completed"},
		[]RuleCondition{{Field: "pluginId", Operator: OpEquals, Value: "novel"}},
		[]RuleAction{{Type: ActionCreateTask, Config: map[string]string{"pluginId": "hello-world"}}})

	// No handler needed for dry-run
	engine := NewEngine(store, nil)

	// Matching dry-run
	result, err := engine.DryRun(context.Background(), rule.ID, DryRunRequest{
		EventType: "task.completed",
		Payload:   map[string]string{"pluginId": "novel"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Matched {
		t.Fatal("expected dry-run to match")
	}
	if len(result.Actions) != 1 {
		t.Fatalf("expected 1 action in result, got %d", len(result.Actions))
	}

	// Non-matching event type
	result, err = engine.DryRun(context.Background(), rule.ID, DryRunRequest{
		EventType: "task.started",
		Payload:   map[string]string{"pluginId": "novel"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Matched {
		t.Fatal("expected dry-run to not match wrong event type")
	}

	// Non-matching condition
	result, err = engine.DryRun(context.Background(), rule.ID, DryRunRequest{
		EventType: "task.completed",
		Payload:   map[string]string{"pluginId": "hello-world"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Matched {
		t.Fatal("expected dry-run to not match wrong condition")
	}
}

func TestEngine_NoHandlerNoOp(t *testing.T) {
	store := NewMemoryStore()
	createTestRule(store, "no-handler",
		[]string{"task.completed"},
		nil,
		[]RuleAction{{Type: ActionCreateTask, Config: map[string]string{"pluginId": "hello-world"}}})

	engine := NewEngine(store, nil)

	records, err := engine.ProcessEvent(context.Background(), "task.completed", "task-1", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].Status != TriggerError {
		t.Fatalf("expected error status without handler, got %s", records[0].Status)
	}
}

func TestMatchesEventType_Wildcard(t *testing.T) {
	tests := []struct {
		types     []string
		eventType string
		want      bool
	}{
		{[]string{"task.*"}, "task.completed", true},
		{[]string{"task.*"}, "task.failed", true},
		{[]string{"task.*"}, "review.requested", false},
		{[]string{"review.*"}, "review.requested", true},
		{[]string{"review.*"}, "review.approved", true},
		{[]string{"task.completed"}, "task.completed", true},
		{[]string{"task.completed"}, "task.failed", false},
		{[]string{"task.completed", "task.failed"}, "task.failed", true},
	}
	for _, tt := range tests {
		got := matchesEventType(tt.types, tt.eventType)
		if got != tt.want {
			t.Errorf("matchesEventType(%v, %q) = %v, want %v", tt.types, tt.eventType, got, tt.want)
		}
	}
}

func TestEvaluateCondition(t *testing.T) {
	tests := []struct {
		cond  RuleCondition
		value string
		want  bool
	}{
		{RuleCondition{Field: "x", Operator: OpEquals, Value: "hello"}, "hello", true},
		{RuleCondition{Field: "x", Operator: OpEquals, Value: "hello"}, "world", false},
		{RuleCondition{Field: "x", Operator: OpNotEquals, Value: "hello"}, "world", true},
		{RuleCondition{Field: "x", Operator: OpNotEquals, Value: "hello"}, "hello", false},
		{RuleCondition{Field: "x", Operator: OpContains, Value: "err"}, "an error occurred", true},
		{RuleCondition{Field: "x", Operator: OpContains, Value: "err"}, "all good", false},
		{RuleCondition{Field: "x", Operator: OpRegex, Value: "^err.*"}, "error found", true},
		{RuleCondition{Field: "x", Operator: OpRegex, Value: "^err.*"}, "an error", false},
	}
	for _, tt := range tests {
		got := evaluateCondition(tt.cond, tt.value)
		if got != tt.want {
			t.Errorf("evaluateCondition(%v, %q) = %v, want %v", tt.cond, tt.value, got, tt.want)
		}
	}
}

func TestParseRuleFile(t *testing.T) {
	// Test non-existent file
	_, err := ParseRuleFile("/nonexistent/path")
	if err == nil {
		t.Fatal("expected error for non-existent file")
	}

	// Test valid file
	yaml := `name: auto-review
description: Auto request review on novel completion
eventTypes:
  - task.completed
  - task.failed
conditions:
  - field: pluginId
    operator: equals
    value: novel
actions:
  - type: request_review
    config:
      requestedBy: watcher
      reason: Quality check
  - type: emit_notification
    config:
      message: Review requested`

	tmp := t.TempDir()
	path := tmp + "/rule.yaml"
	if err := os.WriteFile(path, []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}

	req, err := ParseRuleFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if req.Name != "auto-review" {
		t.Fatalf("expected auto-review, got %s", req.Name)
	}
	if req.Description != "Auto request review on novel completion" {
		t.Fatalf("unexpected description: %s", req.Description)
	}
	if len(req.EventTypes) != 2 {
		t.Fatalf("expected 2 event types, got %d", len(req.EventTypes))
	}
	if len(req.Conditions) != 1 {
		t.Fatalf("expected 1 condition, got %d", len(req.Conditions))
	}
	if req.Conditions[0].Field != "pluginId" || req.Conditions[0].Operator != OpEquals || req.Conditions[0].Value != "novel" {
		t.Fatalf("unexpected condition: %+v", req.Conditions[0])
	}
	if len(req.Actions) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(req.Actions))
	}
	if req.Actions[0].Type != ActionRequestReview {
		t.Fatalf("expected request_review, got %s", req.Actions[0].Type)
	}
	if req.Actions[0].Config["requestedBy"] != "watcher" {
		t.Fatalf("expected watcher as requestedBy, got %s", req.Actions[0].Config["requestedBy"])
	}
}
