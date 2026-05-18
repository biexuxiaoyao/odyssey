package watcher

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"
)

// ActionHandler executes watcher actions against the runtime.
// Each method returns an error if the action cannot be completed.
type ActionHandler interface {
	CreateTask(ctx context.Context, config map[string]string) (taskID string, err error)
	RunTask(ctx context.Context, taskID string) error
	RequestReview(ctx context.Context, config map[string]string) (reviewID string, err error)
	EmitNotification(ctx context.Context, config map[string]string) error
}

// Engine evaluates rules against events and executes matching actions.
type Engine struct {
	store   Store
	handler ActionHandler
	clock   func() time.Time
}

func NewEngine(store Store, handler ActionHandler) *Engine {
	return &Engine{
		store:   store,
		handler: handler,
		clock:   time.Now,
	}
}

// ProcessEvent evaluates all enabled rules against the given event and executes
// actions for matching rules. Each event+rule combination is tracked for idempotency.
func (e *Engine) ProcessEvent(ctx context.Context, eventType string, taskID string, payload map[string]string) ([]TriggerRecord, error) {
	rules, err := e.store.ListRules(ctx)
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}

	var records []TriggerRecord
	for _, rule := range rules {
		if rule.Status != RuleEnabled {
			continue
		}
		if !matchesEventType(rule.EventTypes, eventType) {
			continue
		}

		match, reasons := evaluateConditions(rule.Conditions, payload)
		if !match {
			log.Printf("watcher: rule %q (%s) matched event type but conditions failed: %v", rule.Name, rule.ID, reasons)
			continue
		}

		// Idempotency: check if this rule was already triggered for this event
		if triggered, _ := e.store.IsTriggered(ctx, rule.ID, eventType, taskID); triggered {
			log.Printf("watcher: rule %q (%s) already triggered for event %q task %q, skipping", rule.Name, rule.ID, eventType, taskID)
			continue
		}

		record := e.executeActions(ctx, rule, eventType, taskID, payload)
		if err := e.store.RecordTrigger(ctx, record); err != nil {
			log.Printf("watcher: failed to record trigger for rule %q: %v", rule.ID, err)
		}
		records = append(records, record)
	}

	return records, nil
}

// DryRun evaluates a rule against a simulated event without executing actions.
func (e *Engine) DryRun(ctx context.Context, ruleID string, req DryRunRequest) (DryRunResult, error) {
	rule, err := e.store.GetRule(ctx, ruleID)
	if err != nil {
		return DryRunResult{}, err
	}

	result := DryRunResult{
		RuleID:   rule.ID,
		RuleName: rule.Name,
	}

	if !matchesEventType(rule.EventTypes, req.EventType) {
		result.Matched = false
		result.UnmatchedReasons = append(result.UnmatchedReasons, fmt.Sprintf("event type %q does not match rule event types %v", req.EventType, rule.EventTypes))
		return result, nil
	}

	matched, reasons := evaluateConditions(rule.Conditions, req.Payload)
	result.Matched = matched
	if matched {
		result.Actions = rule.Actions
	} else {
		result.UnmatchedReasons = reasons
	}
	return result, nil
}

func (e *Engine) executeActions(ctx context.Context, rule Rule, eventType string, taskID string, payload map[string]string) TriggerRecord {
	record := TriggerRecord{
		ID:        e.store.NewID("trg"),
		RuleID:    rule.ID,
		RuleName:  rule.Name,
		TaskID:    taskID,
		EventType: eventType,
		Status:    TriggerSuccess,
		TriggeredAt: e.clock(),
	}

	if e.handler == nil {
		record.Status = TriggerError
		record.Error = "no action handler configured"
		return record
	}

	for _, action := range rule.Actions {
		actionDesc := actionDescription(action)
		record.ActionsTaken = append(record.ActionsTaken, actionDesc)

		if err := e.executeAction(ctx, action, taskID, payload); err != nil {
			log.Printf("watcher: rule %q action %q failed: %v", rule.Name, action.Type, err)
			record.Status = TriggerFailed
			if record.Error == "" {
				record.Error = err.Error()
			}
		}
	}

	return record
}

func (e *Engine) executeAction(ctx context.Context, action RuleAction, taskID string, payload map[string]string) error {
	config := mergeConfig(action.Config, payload)

	switch action.Type {
	case ActionCreateTask:
		taskID, err := e.handler.CreateTask(ctx, config)
		if err != nil {
			return fmt.Errorf("create_task: %w", err)
		}
		log.Printf("watcher: created task %q via rule action", taskID)
		return nil

	case ActionRunTask:
		targetTaskID := config["taskId"]
		if targetTaskID == "" {
			targetTaskID = taskID
		}
		return e.handler.RunTask(ctx, targetTaskID)

	case ActionRequestReview:
		_, err := e.handler.RequestReview(ctx, config)
		if err != nil {
			return fmt.Errorf("request_review: %w", err)
		}
		return nil

	case ActionEmitNotification:
		return e.handler.EmitNotification(ctx, config)

	default:
		return fmt.Errorf("unknown action type: %q", action.Type)
	}
}

// mergeConfig returns a new map with payload values merged under config precedence.
// Config values take priority; payload values fill in missing keys.
func mergeConfig(config map[string]string, payload map[string]string) map[string]string {
	merged := make(map[string]string)
	for k, v := range payload {
		merged[k] = v
	}
	for k, v := range config {
		merged[k] = v
	}
	return merged
}

func matchesEventType(ruleTypes []string, eventType string) bool {
	for _, t := range ruleTypes {
		if t == eventType {
			return true
		}
		// Support wildcard suffix: "task.*" matches "task.completed", "task.failed", etc.
		if strings.HasSuffix(t, ".*") {
			prefix := strings.TrimSuffix(t, ".*")
			if strings.HasPrefix(eventType, prefix+".") || eventType == prefix {
				return true
			}
		}
	}
	return false
}

func evaluateConditions(conditions []RuleCondition, payload map[string]string) (bool, []string) {
	if len(conditions) == 0 {
		return true, nil
	}

	var reasons []string
	for _, cond := range conditions {
		fieldValue := payload[cond.Field]
		if !evaluateCondition(cond, fieldValue) {
			reasons = append(reasons, fmt.Sprintf("field %q %s %q but got %q", cond.Field, cond.Operator, cond.Value, fieldValue))
		}
	}

	return len(reasons) == 0, reasons
}

func evaluateCondition(cond RuleCondition, fieldValue string) bool {
	switch cond.Operator {
	case OpEquals:
		return fieldValue == cond.Value
	case OpNotEquals:
		return fieldValue != cond.Value
	case OpContains:
		return strings.Contains(fieldValue, cond.Value)
	case OpRegex:
		matched, err := regexp.MatchString(cond.Value, fieldValue)
		if err != nil {
			return false
		}
		return matched
	default:
		return false
	}
}

func actionDescription(action RuleAction) string {
	desc := string(action.Type)
	if name, ok := action.Config["name"]; ok && name != "" {
		desc += ":" + name
	} else if pluginID, ok := action.Config["pluginId"]; ok && pluginID != "" {
		desc += ":" + pluginID
	}
	return desc
}
