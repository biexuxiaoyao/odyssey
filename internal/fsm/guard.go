package fsm

import (
	"context"
	"errors"
	"fmt"
)

// GuardCondition defines a condition that must be satisfied for a transition
type GuardCondition struct {
	Name        string
	Description string
	// Evaluate is called to check if the condition is met
	// Returns true if the transition is allowed
	Evaluate GuardEvaluator
}

// GuardEvaluator is a function that evaluates a guard condition
type GuardEvaluator func(ctx context.Context, input GuardInput) (bool, error)

// GuardInput provides context for guard evaluation
type GuardInput struct {
	TaskID       string
	FromState    string
	ToState      string
	Trigger      string
	TaskContext  map[string]interface{}
	PluginContext map[string]interface{}
}

// GuardResult is the result of evaluating guard conditions
type GuardResult struct {
	Allowed    bool
	Failed     []string // Names of failed guard conditions
	Errors     []error  // Any errors during evaluation
}

// GuardRegistry manages guard conditions
type GuardRegistry struct {
	guards map[string]GuardCondition
}

// NewGuardRegistry creates a new guard registry
func NewGuardRegistry() *GuardRegistry {
	return &GuardRegistry{
		guards: make(map[string]GuardCondition),
	}
}

// Register registers a guard condition
func (r *GuardRegistry) Register(guard GuardCondition) error {
	if guard.Name == "" {
		return errors.New("guard name is required")
	}
	if guard.Evaluate == nil {
		return fmt.Errorf("guard %q must have an evaluator", guard.Name)
	}
	r.guards[guard.Name] = guard
	return nil
}

// Get retrieves a guard condition by name
func (r *GuardRegistry) Get(name string) (GuardCondition, bool) {
	guard, ok := r.guards[name]
	return guard, ok
}

// Evaluate evaluates a list of guard conditions
func (r *GuardRegistry) Evaluate(ctx context.Context, guardNames []string, input GuardInput) GuardResult {
	result := GuardResult{
		Allowed: true,
		Failed:  []string{},
		Errors:  []error{},
	}

	for _, name := range guardNames {
		guard, ok := r.guards[name]
		if !ok {
			result.Allowed = false
			result.Failed = append(result.Failed, name)
			result.Errors = append(result.Errors, fmt.Errorf("guard %q not found", name))
			continue
		}

		allowed, err := guard.Evaluate(ctx, input)
		if err != nil {
			result.Allowed = false
			result.Failed = append(result.Failed, name)
			result.Errors = append(result.Errors, fmt.Errorf("guard %q evaluation error: %w", name, err))
			continue
		}

		if !allowed {
			result.Allowed = false
			result.Failed = append(result.Failed, name)
		}
	}

	return result
}

// Common guard evaluators

// AlwaysAllow is a guard that always returns true
func AlwaysAllow(ctx context.Context, input GuardInput) (bool, error) {
	return true, nil
}

// NeverAllow is a guard that always returns false
func NeverAllow(ctx context.Context, input GuardInput) (bool, error) {
	return false, nil
}

// ContextKeyExists checks if a key exists in the task context
func ContextKeyExists(key string) GuardEvaluator {
	return func(ctx context.Context, input GuardInput) (bool, error) {
		_, exists := input.TaskContext[key]
		return exists, nil
	}
}

// ContextValueEquals checks if a context value equals the expected value
func ContextValueEquals(key string, expected interface{}) GuardEvaluator {
	return func(ctx context.Context, input GuardInput) (bool, error) {
		value, exists := input.TaskContext[key]
		if !exists {
			return false, nil
		}
		return value == expected, nil
	}
}

// PluginContextKeyExists checks if a key exists in the plugin context
func PluginContextKeyExists(key string) GuardEvaluator {
	return func(ctx context.Context, input GuardInput) (bool, error) {
		_, exists := input.PluginContext[key]
		return exists, nil
	}
}

// CompositeAnd returns true if all guards pass
func CompositeAnd(guards ...GuardEvaluator) GuardEvaluator {
	return func(ctx context.Context, input GuardInput) (bool, error) {
		for _, guard := range guards {
			allowed, err := guard(ctx, input)
			if err != nil {
				return false, err
			}
			if !allowed {
				return false, nil
			}
		}
		return true, nil
	}
}

// CompositeOr returns true if any guard passes
func CompositeOr(guards ...GuardEvaluator) GuardEvaluator {
	return func(ctx context.Context, input GuardInput) (bool, error) {
		for _, guard := range guards {
			allowed, err := guard(ctx, input)
			if err != nil {
				return false, err
			}
			if allowed {
				return true, nil
			}
		}
		return false, nil
	}
}
