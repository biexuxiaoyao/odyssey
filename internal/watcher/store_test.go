package watcher

import (
	"context"
	"testing"
	"time"
)

func TestMemoryStore_CreateAndGetRule(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	rule := Rule{
		ID:          s.NewID("rule"),
		Name:        "auto-create-task",
		Description: "Create task on completion",
		EventTypes:  []string{"task.completed"},
		Conditions: []RuleCondition{
			{Field: "pluginId", Operator: OpEquals, Value: "novel"},
		},
		Actions: []RuleAction{
			{Type: ActionCreateTask, Config: map[string]string{"pluginId": "hello-world"}},
		},
		Status:    RuleEnabled,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	if err := s.CreateRule(ctx, rule); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetRule(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "auto-create-task" {
		t.Fatalf("expected auto-create-task, got %s", got.Name)
	}
	if len(got.EventTypes) != 1 || got.EventTypes[0] != "task.completed" {
		t.Fatalf("expected [task.completed], got %v", got.EventTypes)
	}
	if len(got.Conditions) != 1 {
		t.Fatalf("expected 1 condition, got %d", len(got.Conditions))
	}
}

func TestMemoryStore_ListRules(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	s.CreateRule(ctx, Rule{ID: s.NewID("rule"), Name: "rule-1", EventTypes: []string{"task.completed"}, Actions: []RuleAction{{Type: ActionCreateTask}}, Status: RuleEnabled, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	s.CreateRule(ctx, Rule{ID: s.NewID("rule"), Name: "rule-2", EventTypes: []string{"task.failed"}, Actions: []RuleAction{{Type: ActionRequestReview}}, Status: RuleEnabled, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	rules, err := s.ListRules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 {
		t.Fatalf("expected 2 rules, got %d", len(rules))
	}
}

func TestMemoryStore_UpdateRule(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	rule := Rule{
		ID: s.NewID("rule"), Name: "rule-1",
		EventTypes: []string{"task.completed"},
		Actions:    []RuleAction{{Type: ActionCreateTask}},
		Status:     RuleEnabled,
		CreatedAt:  time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	s.CreateRule(ctx, rule)

	rule.Name = "updated-rule"
	rule.Status = RuleDisabled
	rule.UpdatedAt = time.Now().UTC()
	if err := s.UpdateRule(ctx, rule); err != nil {
		t.Fatal(err)
	}

	got, _ := s.GetRule(ctx, rule.ID)
	if got.Name != "updated-rule" {
		t.Fatalf("expected updated-rule, got %s", got.Name)
	}
	if got.Status != RuleDisabled {
		t.Fatalf("expected disabled, got %s", got.Status)
	}
}

func TestMemoryStore_DeleteRule(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	ruleID := s.NewID("rule")
	s.CreateRule(ctx, Rule{ID: ruleID, Name: "rule-1", EventTypes: []string{"task.completed"}, Actions: []RuleAction{{Type: ActionCreateTask}}, Status: RuleEnabled, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	if err := s.DeleteRule(ctx, ruleID); err != nil {
		t.Fatal(err)
	}

	_, err := s.GetRule(ctx, ruleID)
	if err == nil {
		t.Fatal("expected error after delete")
	}

	rules, _ := s.ListRules(ctx)
	if len(rules) != 0 {
		t.Fatalf("expected 0 rules after delete, got %d", len(rules))
	}
}

func TestMemoryStore_TriggerRecords(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	ruleID := "rule-1"
	s.triggers[ruleID] = nil

	rec := TriggerRecord{
		ID:           s.NewID("trg"),
		RuleID:       ruleID,
		RuleName:     "test-rule",
		TaskID:       "task-1",
		EventType:    "task.completed",
		ActionsTaken: []string{"create_task:hello-world"},
		Status:       TriggerSuccess,
		TriggeredAt:  time.Now().UTC(),
	}
	if err := s.RecordTrigger(ctx, rec); err != nil {
		t.Fatal(err)
	}

	recs, err := s.ListTriggersByRule(ctx, ruleID)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("expected 1 trigger record, got %d", len(recs))
	}
	if recs[0].Status != TriggerSuccess {
		t.Fatalf("expected success, got %s", recs[0].Status)
	}
}

func TestMemoryStore_ListAllTriggers(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	s.triggers["rule-1"] = nil
	s.triggers["rule-2"] = nil
	s.RecordTrigger(ctx, TriggerRecord{ID: s.NewID("trg"), RuleID: "rule-1", RuleName: "r1", TaskID: "task-1", EventType: "task.completed", Status: TriggerSuccess, TriggeredAt: time.Now().UTC()})
	s.RecordTrigger(ctx, TriggerRecord{ID: s.NewID("trg"), RuleID: "rule-2", RuleName: "r2", TaskID: "task-2", EventType: "task.failed", Status: TriggerFailed, TriggeredAt: time.Now().UTC()})

	all, err := s.ListTriggers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 triggers total, got %d", len(all))
	}
}

func TestFileStore_PersistenceAfterReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	s1, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	rule := Rule{
		ID:          "rule-persist-1",
		Name:        "persist-test",
		Description: "test persistence",
		EventTypes:  []string{"task.completed", "task.failed"},
		Conditions: []RuleCondition{
			{Field: "pluginId", Operator: OpEquals, Value: "novel"},
		},
		Actions: []RuleAction{
			{Type: ActionCreateTask, Config: map[string]string{"pluginId": "hello-world"}},
			{Type: ActionRequestReview, Config: map[string]string{"requestedBy": "watcher"}},
		},
		Status:    RuleEnabled,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	if err := s1.CreateRule(ctx, rule); err != nil {
		t.Fatal(err)
	}

	s1.RecordTrigger(ctx, TriggerRecord{
		ID: "trg-persist-1", RuleID: rule.ID, RuleName: rule.Name,
		TaskID: "task-1", EventType: "task.completed",
		ActionsTaken: []string{"create_task:hello-world"},
		Status:       TriggerSuccess, TriggeredAt: time.Now().UTC(),
	})

	s2, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := s2.GetRule(ctx, "rule-persist-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "persist-test" {
		t.Fatalf("expected persist-test, got %s", got.Name)
	}
	if len(got.EventTypes) != 2 {
		t.Fatalf("expected 2 event types, got %d", len(got.EventTypes))
	}
	if len(got.Actions) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(got.Actions))
	}

	rules, _ := s2.ListRules(ctx)
	if len(rules) != 1 {
		t.Fatalf("expected 1 rule after reopen, got %d", len(rules))
	}

	recs, err := s2.ListTriggersByRule(ctx, "rule-persist-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("expected 1 trigger record after reopen, got %d", len(recs))
	}
}

func TestFileStore_UpdateRulePersists(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	s1, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	rule := Rule{
		ID: "rule-update-1", Name: "original",
		EventTypes: []string{"task.completed"},
		Actions:    []RuleAction{{Type: ActionCreateTask}},
		Status:     RuleEnabled,
		CreatedAt:  time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	s1.CreateRule(ctx, rule)

	rule.Name = "updated"
	rule.Status = RuleDisabled
	rule.UpdatedAt = time.Now().UTC()
	s1.UpdateRule(ctx, rule)

	s2, _ := NewFileStore(dir)
	got, _ := s2.GetRule(ctx, "rule-update-1")
	if got.Name != "updated" {
		t.Fatalf("expected updated after reopen, got %s", got.Name)
	}
	if got.Status != RuleDisabled {
		t.Fatalf("expected disabled after reopen, got %s", got.Status)
	}
}

func TestMemoryStore_ListTriggersPage(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	// Create triggers for two different rules with distinct timestamps
	now := time.Now().UTC()
	s.triggers["rule-1"] = nil
	for i := 0; i < 5; i++ {
		s.RecordTrigger(ctx, TriggerRecord{
			ID: s.NewID("trg"), RuleID: "rule-1", RuleName: "r1",
			TaskID: "task-" + string(rune('a'+i)), EventType: "task.completed",
			Status: TriggerSuccess, TriggeredAt: now.Add(time.Duration(i) * time.Second),
		})
	}
	s.triggers["rule-2"] = nil
	for i := 0; i < 3; i++ {
		s.RecordTrigger(ctx, TriggerRecord{
			ID: s.NewID("trg"), RuleID: "rule-2", RuleName: "r2",
			TaskID: "task-" + string(rune('x'+i)), EventType: "task.failed",
			Status: TriggerFailed, TriggeredAt: now.Add(10 * time.Second).Add(time.Duration(i) * time.Second),
		})
	}

	// All triggers
	all, total, err := s.ListTriggersPage(ctx, "", 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 8 {
		t.Fatalf("expected 8 total, got %d", total)
	}
	if len(all) != 8 {
		t.Fatalf("expected 8 records, got %d", len(all))
	}

	// Pagination: limit 3
	page, total2, err := s.ListTriggersPage(ctx, "", 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total2 != 8 {
		t.Fatalf("expected 8 total, got %d", total2)
	}
	if len(page) != 3 {
		t.Fatalf("expected 3 records with limit, got %d", len(page))
	}

	// Filter by rule
	rule1, total3, err := s.ListTriggersPage(ctx, "rule-1", 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total3 != 5 {
		t.Fatalf("expected 5 rule-1 triggers, got %d", total3)
	}
	if len(rule1) != 5 {
		t.Fatalf("expected 5 records for rule-1, got %d", len(rule1))
	}

	// Offset beyond range
	beyond, total4, err := s.ListTriggersPage(ctx, "", 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	if total4 != 8 {
		t.Fatalf("expected 8 total, got %d", total4)
	}
	if len(beyond) != 0 {
		t.Fatalf("expected 0 records for offset beyond range, got %d", len(beyond))
	}

	// Reverse chronological: first item should be the most recent
	if len(all) > 1 && !all[0].TriggeredAt.After(all[1].TriggeredAt) {
		t.Fatal("expected results in reverse chronological order")
	}
}

func TestMemoryStore_ListTriggersPage_Empty(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	records, total, err := s.ListTriggersPage(ctx, "", 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 {
		t.Fatalf("expected 0 total, got %d", total)
	}
	if len(records) != 0 {
		t.Fatalf("expected 0 records, got %d", len(records))
	}
}

func TestFileStore_DeleteRuleRemovesFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	s1, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	rule := Rule{
		ID: "rule-delete-1", Name: "to-delete",
		EventTypes: []string{"task.completed"},
		Actions:    []RuleAction{{Type: ActionCreateTask}},
		Status:     RuleEnabled,
		CreatedAt:  time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	s1.CreateRule(ctx, rule)
	s1.DeleteRule(ctx, rule.ID)

	s2, _ := NewFileStore(dir)
	rules, _ := s2.ListRules(ctx)
	if len(rules) != 0 {
		t.Fatalf("expected 0 rules after delete and reopen, got %d", len(rules))
	}
}
