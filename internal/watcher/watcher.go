package watcher

import (
	"context"
	"fmt"
	"regexp"
	"time"
)

type RuleStatus string

const (
	RuleEnabled  RuleStatus = "enabled"
	RuleDisabled RuleStatus = "disabled"
)

type ConditionOperator string

const (
	OpEquals    ConditionOperator = "equals"
	OpNotEquals ConditionOperator = "not_equals"
	OpContains  ConditionOperator = "contains"
	OpRegex     ConditionOperator = "regex"
)

type ActionType string

const (
	ActionCreateTask       ActionType = "create_task"
	ActionRunTask          ActionType = "run_task"
	ActionRequestReview    ActionType = "request_review"
	ActionEmitNotification ActionType = "emit_notification"
)

type TriggerStatus string

const (
	TriggerSuccess TriggerStatus = "success"
	TriggerFailed  TriggerStatus = "failed"
	TriggerError   TriggerStatus = "error"
)

type RuleCondition struct {
	Field    string            `json:"field"`
	Operator ConditionOperator `json:"operator"`
	Value    string            `json:"value"`
}

type RuleAction struct {
	Type   ActionType         `json:"type"`
	Config map[string]string  `json:"config,omitempty"`
}

type Rule struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	EventTypes  []string        `json:"eventTypes"`
	Conditions  []RuleCondition `json:"conditions,omitempty"`
	Actions     []RuleAction    `json:"actions"`
	Status      RuleStatus      `json:"status"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

type TriggerRecord struct {
	ID           string        `json:"id"`
	RuleID       string        `json:"ruleId"`
	RuleName     string        `json:"ruleName"`
	EventID      string        `json:"eventId"`
	TaskID       string        `json:"taskId"`
	EventType    string        `json:"eventType"`
	ActionsTaken []string      `json:"actionsTaken"`
	Status       TriggerStatus `json:"status"`
	Error        string        `json:"error,omitempty"`
	TriggeredAt  time.Time     `json:"triggeredAt"`
}

type CreateRuleRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	EventTypes  []string        `json:"eventTypes"`
	Conditions  []RuleCondition `json:"conditions,omitempty"`
	Actions     []RuleAction    `json:"actions"`
}

type UpdateRuleRequest struct {
	Name        *string          `json:"name,omitempty"`
	Description *string          `json:"description,omitempty"`
	EventTypes  *[]string        `json:"eventTypes,omitempty"`
	Conditions  *[]RuleCondition `json:"conditions,omitempty"`
	Actions     *[]RuleAction    `json:"actions,omitempty"`
	Status      *RuleStatus      `json:"status,omitempty"`
}

// ValidateCreateRuleRequest checks a create request for semantic errors.
func ValidateCreateRuleRequest(req CreateRuleRequest) error {
	if req.Name == "" {
		return fmt.Errorf("rule name is required")
	}
	if len(req.EventTypes) == 0 {
		return fmt.Errorf("at least one event type is required")
	}
	if len(req.Actions) == 0 {
		return fmt.Errorf("at least one action is required")
	}
	for i, cond := range req.Conditions {
		if cond.Field == "" {
			return fmt.Errorf("condition %d: field is required", i)
		}
		switch cond.Operator {
		case OpEquals, OpNotEquals, OpContains, OpRegex:
		default:
			return fmt.Errorf("condition %d: unknown operator %q", i, cond.Operator)
		}
		if cond.Operator == OpRegex {
			if _, err := regexp.Compile(cond.Value); err != nil {
				return fmt.Errorf("condition %d: invalid regex %q: %w", i, cond.Value, err)
			}
		}
	}
	for i, action := range req.Actions {
		switch action.Type {
		case ActionCreateTask, ActionRunTask, ActionRequestReview, ActionEmitNotification:
		default:
			return fmt.Errorf("action %d: unknown type %q", i, action.Type)
		}
	}
	return nil
}

type DryRunRequest struct {
	EventType string            `json:"eventType"`
	Payload   map[string]string `json:"payload"`
}

type DryRunResult struct {
	RuleID      string   `json:"ruleId"`
	RuleName    string   `json:"ruleName"`
	Matched     bool     `json:"matched"`
	Actions     []RuleAction `json:"actions,omitempty"`
	UnmatchedReasons []string `json:"unmatchedReasons,omitempty"`
}

type Store interface {
	NewID(prefix string) string

	// Rules
	CreateRule(ctx context.Context, rule Rule) error
	GetRule(ctx context.Context, id string) (Rule, error)
	ListRules(ctx context.Context) ([]Rule, error)
	UpdateRule(ctx context.Context, rule Rule) error
	DeleteRule(ctx context.Context, id string) error

	// Trigger records
	RecordTrigger(ctx context.Context, record TriggerRecord) error
	IsTriggered(ctx context.Context, ruleID, eventType, taskID string) (bool, error)
	ListTriggersByRule(ctx context.Context, ruleID string) ([]TriggerRecord, error)
	ListTriggers(ctx context.Context) ([]TriggerRecord, error)
	ListTriggersPage(ctx context.Context, ruleID string, limit, offset int) ([]TriggerRecord, int, error)
}
