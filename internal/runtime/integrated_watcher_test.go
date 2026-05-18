package runtime_test

import (
	"context"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
	"github.com/odyssey-ai/odyssey/internal/watcher"
)

// pollWatcherTriggers waits until the expected number of trigger records exist
// for a given rule, or until the timeout expires.
func pollWatcherTriggers(t *testing.T, rt *runtime.IntegratedRuntime, ruleID string, expected int) []watcher.TriggerRecord {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		records, err := rt.ListWatcherTriggers(ctx, ruleID)
		if err != nil {
			t.Fatalf("list triggers: %v", err)
		}
		if len(records) == expected {
			return records
		}
		time.Sleep(50 * time.Millisecond)
	}
	records, _ := rt.ListWatcherTriggers(ctx, ruleID)
	t.Fatalf("expected %d trigger records for rule %q, got %d after timeout", expected, ruleID, len(records))
	return nil
}

// TestWatcherE2E_CreateTaskOnCompletion verifies the full watcher flow:
// rule watches task.completed → creates a follow-up task → trigger recorded.
func TestWatcherE2E_CreateTaskOnCompletion(t *testing.T) {
	plugins.Register(newSimplePlugin()) // ensure simple plugin is available
	mem := store.NewMemoryStore()
	rt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer rt.ShutdownWatcher()

	ctx := context.Background()

	// Step 1: Create a watcher rule
	rule, err := rt.CreateWatcherRule(ctx, watcher.CreateRuleRequest{
		Name:        "auto-follow-up",
		Description: "Create a follow-up task when any task completes",
		EventTypes:  []string{"task.completed"},
		Conditions:  nil,
		Actions: []watcher.RuleAction{
			{Type: watcher.ActionCreateTask, Config: map[string]string{"pluginId": "test.simple", "name": "follow-up"}},
			{Type: watcher.ActionEmitNotification, Config: map[string]string{"message": "Follow-up task created"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rule.ID == "" {
		t.Fatal("expected non-empty rule ID")
	}

	// Step 2: Create a task
	plugin := plugins.Lookup("test.simple")
	if plugin == nil {
		t.Fatal("test.simple plugin not registered")
	}
	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: plugin,
		Input:  map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Step 3: Run the task to completion
	result, err := rt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("run task: %v", err)
	}
	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected task done, got %s", result.Task.Status)
	}

	// Step 4: Wait for async watcher to process and verify trigger
	records := pollWatcherTriggers(t, rt, rule.ID, 1)
	rec := records[0]
	if rec.Status != watcher.TriggerSuccess {
		t.Fatalf("expected trigger success, got %s (error: %s)", rec.Status, rec.Error)
	}
	if rec.EventType != "task.completed" {
		t.Fatalf("expected event type task.completed, got %s", rec.EventType)
	}
	if rec.TaskID != task.ID {
		t.Fatalf("expected task ID %s, got %s", task.ID, rec.TaskID)
	}
	if len(rec.ActionsTaken) != 2 {
		t.Fatalf("expected 2 actions taken, got %d: %v", len(rec.ActionsTaken), rec.ActionsTaken)
	}

	// Step 5: Verify a follow-up task was created by the watcher
	tasks, err := mem.ListTasks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) < 2 {
		t.Fatalf("expected at least 2 tasks (original + follow-up), got %d", len(tasks))
	}
}

// TestWatcherE2E_Idempotency verifies that duplicate events don't re-trigger rules.
func TestWatcherE2E_Idempotency(t *testing.T) {
	plugins.Register(newSimplePlugin())
	mem := store.NewMemoryStore()
	rt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer rt.ShutdownWatcher()

	ctx := context.Background()

	rule, err := rt.CreateWatcherRule(ctx, watcher.CreateRuleRequest{
		Name:       "idempotent-rule",
		EventTypes: []string{"task.completed"},
		Actions: []watcher.RuleAction{
			{Type: watcher.ActionCreateTask, Config: map[string]string{"pluginId": "test.simple"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	plugin := plugins.Lookup("test.simple")
	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{Plugin: plugin, Input: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}

	// Run the task — watcher should trigger once
	_, err = rt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	records := pollWatcherTriggers(t, rt, rule.ID, 1)
	if records[0].Status != watcher.TriggerSuccess {
		t.Fatalf("expected success, got %s", records[0].Status)
	}

	// Manually enqueue the same event again — should NOT re-trigger
	rt.ProcessWatcherEvent(ctx, "task.completed", task.ID, map[string]string{})

	// Wait briefly to ensure async worker has time to process
	time.Sleep(200 * time.Millisecond)

	// Still only 1 trigger record
	records, err = rt.ListWatcherTriggers(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 trigger record (idempotent), got %d", len(records))
	}

	// Only 2 tasks total: original + one follow-up (not duplicated)
	tasks, _ := mem.ListTasks(ctx)
	if len(tasks) != 2 {
		t.Fatalf("expected 2 tasks (original + 1 follow-up), got %d", len(tasks))
	}
}

// TestWatcherE2E_DisabledRuleSkips verifies disabled rules do not fire.
func TestWatcherE2E_DisabledRuleSkips(t *testing.T) {
	plugins.Register(newSimplePlugin())
	mem := store.NewMemoryStore()
	rt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer rt.ShutdownWatcher()

	ctx := context.Background()

	rule, err := rt.CreateWatcherRule(ctx, watcher.CreateRuleRequest{
		Name:       "disabled-rule",
		EventTypes: []string{"task.completed"},
		Actions: []watcher.RuleAction{
			{Type: watcher.ActionCreateTask, Config: map[string]string{"pluginId": "test.simple"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Disable the rule
	status := watcher.RuleDisabled
	_, err = rt.UpdateWatcherRule(ctx, rule.ID, watcher.UpdateRuleRequest{Status: &status})
	if err != nil {
		t.Fatal(err)
	}

	plugin := plugins.Lookup("test.simple")
	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{Plugin: plugin, Input: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}

	_, err = rt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Wait and verify NO triggers fired
	time.Sleep(300 * time.Millisecond)
	records, err := rt.ListWatcherTriggers(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Fatalf("expected 0 triggers for disabled rule, got %d", len(records))
	}

	// Only 1 task (no follow-up created)
	tasks, _ := mem.ListTasks(ctx)
	if len(tasks) != 1 {
		t.Fatalf("expected 1 task (no follow-up), got %d", len(tasks))
	}
}

// TestWatcherE2E_ConditionFiltering verifies rules only fire when conditions match.
func TestWatcherE2E_ConditionFiltering(t *testing.T) {
	plugins.Register(newSimplePlugin())
	mem := store.NewMemoryStore()
	rt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer rt.ShutdownWatcher()

	ctx := context.Background()

	// Rule only matches when pluginId == "target-plugin"
	rule, err := rt.CreateWatcherRule(ctx, watcher.CreateRuleRequest{
		Name:       "target-only",
		EventTypes: []string{"task.completed"},
		Conditions: []watcher.RuleCondition{
			{Field: "pluginId", Operator: watcher.OpEquals, Value: "target-plugin"},
		},
		Actions: []watcher.RuleAction{
			{Type: watcher.ActionEmitNotification, Config: map[string]string{"message": "matched"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Create a task with a different pluginId — rule should NOT fire
	plugin := plugins.Lookup("test.simple")
	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: plugin,
		Input:  map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Manually process a task.completed event with matching pluginId via direct engine API
	// (the simplePlugin doesn't set pluginId in its payloads)
	_ = rt.GetWatcherStore()
	engine := rt.GetWatcherEngine()
	engine.ProcessEvent(ctx, "task.completed", task.ID, map[string]string{"pluginId": "target-plugin"})

	// Should trigger
	records := pollWatcherTriggers(t, rt, rule.ID, 1)
	if records[0].Status != watcher.TriggerSuccess {
		t.Fatalf("expected success for matching condition, got %s", records[0].Status)
	}

	// Now test with non-matching condition — should NOT trigger (idempotent anyway)
	engine.ProcessEvent(ctx, "task.completed", task.ID, map[string]string{"pluginId": "wrong-plugin"})
	time.Sleep(200 * time.Millisecond)

	// Still only 1 trigger (idempotent on same task+event)
	records, err = rt.ListWatcherTriggers(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 trigger, got %d", len(records))
	}
}

// TestWatcherE2E_DryRun verifies the dry-run evaluation.
func TestWatcherE2E_DryRun(t *testing.T) {
	plugins.Register(newSimplePlugin())
	mem := store.NewMemoryStore()
	rt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer rt.ShutdownWatcher()

	ctx := context.Background()

	rule, err := rt.CreateWatcherRule(ctx, watcher.CreateRuleRequest{
		Name:       "dry-run-rule",
		EventTypes: []string{"task.failed"},
		Conditions: []watcher.RuleCondition{
			{Field: "error", Operator: watcher.OpContains, Value: "timeout"},
		},
		Actions: []watcher.RuleAction{
			{Type: watcher.ActionCreateTask, Config: map[string]string{"pluginId": "test.simple", "name": "retry"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Dry-run with matching condition
	result, err := rt.DryRunRule(ctx, rule.ID, watcher.DryRunRequest{
		EventType: "task.failed",
		Payload:   map[string]string{"error": "connection timeout after 30s"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Matched {
		t.Fatalf("expected dry-run match, got unmatched: %v", result.UnmatchedReasons)
	}

	// Dry-run with non-matching event type
	result, err = rt.DryRunRule(ctx, rule.ID, watcher.DryRunRequest{
		EventType: "task.completed",
		Payload:   map[string]string{"error": "connection timeout after 30s"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Matched {
		t.Fatal("expected no match for wrong event type")
	}

	// Dry-run with non-matching condition
	result, err = rt.DryRunRule(ctx, rule.ID, watcher.DryRunRequest{
		EventType: "task.failed",
		Payload:   map[string]string{"error": "out of memory"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Matched {
		t.Fatal("expected no match for wrong condition")
	}
}

// TestWatcherE2E_TriggerPagination verifies paginated trigger listing.
func TestWatcherE2E_TriggerPagination(t *testing.T) {
	plugins.Register(newSimplePlugin())
	mem := store.NewMemoryStore()
	rt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer rt.ShutdownWatcher()

	ctx := context.Background()

	rule, err := rt.CreateWatcherRule(ctx, watcher.CreateRuleRequest{
		Name:       "pagination-rule",
		EventTypes: []string{"task.completed"},
		Actions: []watcher.RuleAction{
			{Type: watcher.ActionEmitNotification, Config: map[string]string{"message": "test"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Create and run 3 tasks to generate 3 trigger records
	plugin := plugins.Lookup("test.simple")
	for i := 0; i < 3; i++ {
		task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{Plugin: plugin, Input: map[string]string{}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = rt.IntegratedRunTask(ctx, task.ID)
		if err != nil {
			t.Fatal(err)
		}
	}

	// Wait for async watcher to process all 3
	pollWatcherTriggers(t, rt, rule.ID, 3)

	// Test pagination: limit 2
	page, total, err := rt.ListWatcherTriggersPage(ctx, rule.ID, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Fatalf("expected total 3, got %d", total)
	}
	if len(page) != 2 {
		t.Fatalf("expected 2 records on first page, got %d", len(page))
	}

	// Test offset
	page2, total2, err := rt.ListWatcherTriggersPage(ctx, rule.ID, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if total2 != 3 {
		t.Fatalf("expected total 3, got %d", total2)
	}
	if len(page2) != 1 {
		t.Fatalf("expected 1 record on second page, got %d", len(page2))
	}

	// Test without rule filter
	allPage, allTotal, err := rt.ListWatcherTriggersPage(ctx, "", 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if allTotal != 3 {
		t.Fatalf("expected total 3 across all rules, got %d", allTotal)
	}
	if len(allPage) != 3 {
		t.Fatalf("expected 3 records, got %d", len(allPage))
	}
}

// TestWatcherE2E_RuleCRUD verifies create, read, update, delete, and list through the runtime.
func TestWatcherE2E_RuleCRUD(t *testing.T) {
	mem := store.NewMemoryStore()
	config := runtime.DefaultConfig()
	config.EnableWatcher = true
	rt, err := runtime.NewIntegratedRuntime(mem, config)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.ShutdownWatcher()

	ctx := context.Background()

	// Create
	rule, err := rt.CreateWatcherRule(ctx, watcher.CreateRuleRequest{
		Name:        "crud-rule",
		Description: "test CRUD",
		EventTypes:  []string{"task.completed", "task.failed"},
		Actions: []watcher.RuleAction{
			{Type: watcher.ActionEmitNotification, Config: map[string]string{"message": "test"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Read via store
	store := rt.GetWatcherStore()
	got, err := store.GetRule(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "crud-rule" {
		t.Fatalf("expected crud-rule, got %s", got.Name)
	}

	// List
	rules, err := rt.ListWatcherRules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(rules))
	}

	// Update
	newName := "updated-crud-rule"
	disabled := watcher.RuleDisabled
	updated, err := rt.UpdateWatcherRule(ctx, rule.ID, watcher.UpdateRuleRequest{
		Name:   &newName,
		Status: &disabled,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != newName {
		t.Fatalf("expected %s, got %s", newName, updated.Name)
	}
	if updated.Status != watcher.RuleDisabled {
		t.Fatalf("expected disabled, got %s", updated.Status)
	}

	// Delete
	if err := rt.DeleteWatcherRule(ctx, rule.ID); err != nil {
		t.Fatal(err)
	}
	rules, _ = rt.ListWatcherRules(ctx)
	if len(rules) != 0 {
		t.Fatalf("expected 0 rules after delete, got %d", len(rules))
	}
}

// TestWatcherE2E_WatcherTriggeredEventsNotProcessed verifies that watcher.triggered
// events are persisted but never fed back into the watcher engine (no infinite loop).
func TestWatcherE2E_WatcherTriggeredEventsNotProcessed(t *testing.T) {
	plugins.Register(newSimplePlugin())
	mem := store.NewMemoryStore()
	rt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer rt.ShutdownWatcher()

	ctx := context.Background()

	// Create a rule that would match ANY event — if watcher.triggered
	// events were processed, this would cause infinite cascading.
	rule, err := rt.CreateWatcherRule(ctx, watcher.CreateRuleRequest{
		Name:       "catch-all",
		EventTypes: []string{"task.*", "watcher.*"},
		Actions: []watcher.RuleAction{
			{Type: watcher.ActionEmitNotification, Config: map[string]string{"message": "triggered"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	plugin := plugins.Lookup("test.simple")
	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{Plugin: plugin, Input: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}

	_, err = rt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Wait for async processing to settle
	time.Sleep(500 * time.Millisecond)

	// We should have trigger records for task.completed (from the run)
	// but NOT from watcher.triggered events (as they are filtered out)
	records, err := rt.ListWatcherTriggers(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Count triggers by event type
	completedCount := 0
	watcherTriggeredCount := 0
	for _, rec := range records {
		switch rec.EventType {
		case "task.completed":
			completedCount++
		case "watcher.triggered":
			watcherTriggeredCount++
		}
	}

	if completedCount == 0 {
		t.Fatal("expected at least 1 task.completed trigger")
	}
	if watcherTriggeredCount > 0 {
		t.Fatalf("expected 0 watcher.triggered triggers (events are filtered), got %d", watcherTriggeredCount)
	}
}
