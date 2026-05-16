package fsm_test

import (
	"context"
	"errors"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/fsm"
)

// TestGuard_AlwaysAllow verifies always-allow guard
func TestGuard_AlwaysAllow(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewGuardRegistry()
	registry.Register(fsm.GuardCondition{
		Name:     "always-allow",
		Evaluate: fsm.AlwaysAllow,
	})

	result := registry.Evaluate(ctx, []string{"always-allow"}, fsm.GuardInput{})
	if !result.Allowed {
		t.Fatal("expected allowed")
	}
}

// TestGuard_NeverAllow verifies never-allow guard
func TestGuard_NeverAllow(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewGuardRegistry()
	registry.Register(fsm.GuardCondition{
		Name:     "never-allow",
		Evaluate: fsm.NeverAllow,
	})

	result := registry.Evaluate(ctx, []string{"never-allow"}, fsm.GuardInput{})
	if result.Allowed {
		t.Fatal("expected denied")
	}
	if len(result.Failed) != 1 || result.Failed[0] != "never-allow" {
		t.Fatalf("expected failed guard never-allow, got %v", result.Failed)
	}
}

// TestGuard_ContextKeyExists verifies context key existence check
func TestGuard_ContextKeyExists(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewGuardRegistry()
	registry.Register(fsm.GuardCondition{
		Name:     "has-retry-count",
		Evaluate: fsm.ContextKeyExists("retry_count"),
	})

	// Without key
	result := registry.Evaluate(ctx, []string{"has-retry-count"}, fsm.GuardInput{
		TaskContext: map[string]interface{}{},
	})
	if result.Allowed {
		t.Fatal("expected denied when key missing")
	}

	// With key
	result = registry.Evaluate(ctx, []string{"has-retry-count"}, fsm.GuardInput{
		TaskContext: map[string]interface{}{"retry_count": 3},
	})
	if !result.Allowed {
		t.Fatal("expected allowed when key present")
	}
}

// TestGuard_ContextValueEquals verifies context value equality check
func TestGuard_ContextValueEquals(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewGuardRegistry()
	registry.Register(fsm.GuardCondition{
		Name:     "state-equals-running",
		Evaluate: fsm.ContextValueEquals("current_state", "running"),
	})

	result := registry.Evaluate(ctx, []string{"state-equals-running"}, fsm.GuardInput{
		TaskContext: map[string]interface{}{"current_state": "running"},
	})
	if !result.Allowed {
		t.Fatal("expected allowed when value matches")
	}

	result = registry.Evaluate(ctx, []string{"state-equals-running"}, fsm.GuardInput{
		TaskContext: map[string]interface{}{"current_state": "paused"},
	})
	if result.Allowed {
		t.Fatal("expected denied when value differs")
	}
}

// TestGuard_CompositeAnd verifies AND composition
func TestGuard_CompositeAnd(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewGuardRegistry()
	registry.Register(fsm.GuardCondition{
		Name:     "has-auth",
		Evaluate: fsm.ContextKeyExists("auth_token"),
	})
	registry.Register(fsm.GuardCondition{
		Name:     "has-retry",
		Evaluate: fsm.ContextKeyExists("retry_count"),
	})

	// Both present
	andGuard := fsm.CompositeAnd(
		fsm.ContextKeyExists("auth_token"),
		fsm.ContextKeyExists("retry_count"),
	)
	result, err := andGuard(ctx, fsm.GuardInput{
		TaskContext: map[string]interface{}{"auth_token": "tok", "retry_count": 1},
	})
	if err != nil || !result {
		t.Fatal("expected both conditions met")
	}

	// One missing
	result, err = andGuard(ctx, fsm.GuardInput{
		TaskContext: map[string]interface{}{"auth_token": "tok"},
	})
	if err != nil || result {
		t.Fatal("expected one condition failed")
	}
}

// TestGuard_CompositeOr verifies OR composition
func TestGuard_CompositeOr(t *testing.T) {
	ctx := context.Background()

	orGuard := fsm.CompositeOr(
		fsm.ContextKeyExists("auth_token"),
		fsm.ContextKeyExists("api_key"),
	)

	// First present
	result, err := orGuard(ctx, fsm.GuardInput{
		TaskContext: map[string]interface{}{"auth_token": "tok"},
	})
	if err != nil || !result {
		t.Fatal("expected one condition met")
	}

	// Second present
	result, err = orGuard(ctx, fsm.GuardInput{
		TaskContext: map[string]interface{}{"api_key": "key"},
	})
	if err != nil || !result {
		t.Fatal("expected second condition met")
	}

	// Neither present
	result, err = orGuard(ctx, fsm.GuardInput{
		TaskContext: map[string]interface{}{},
	})
	if err != nil || result {
		t.Fatal("expected no condition met")
	}
}

// TestGuard_UnknownGuard verifies unknown guard handling
func TestGuard_UnknownGuard(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewGuardRegistry()

	result := registry.Evaluate(ctx, []string{"unknown-guard"}, fsm.GuardInput{})
	if result.Allowed {
		t.Fatal("expected denied for unknown guard")
	}
	if len(result.Errors) != 1 {
		t.Fatalf("expected 1 error, got %d", len(result.Errors))
	}
}

// TestGuard_TransitionWithGuards verifies transition with guard conditions
func TestGuard_TransitionWithGuards(t *testing.T) {
	registry := fsm.NewGuardRegistry()
	registry.Register(fsm.GuardCondition{
		Name:     "has-resource",
		Evaluate: fsm.ContextKeyExists("resource_id"),
	})

	def := fsm.Definition{
		InitialState: "created",
		States:       []string{"created", "running"},
		Transitions: []fsm.Transition{
			{
				From:       "created",
				To:         "running",
				Trigger:    "start",
				GuardNames: []string{"has-resource"},
			},
		},
		Version: "1.0.0",
	}

	engine, err := fsm.NewEngine(def)
	if err != nil {
		t.Fatal(err)
	}

	trans, ok := engine.Next("created")
	if !ok {
		t.Fatal("expected transition")
	}
	if len(trans.GuardNames) != 1 {
		t.Fatalf("expected 1 guard, got %d", len(trans.GuardNames))
	}

	// Evaluate guard
	ctx := context.Background()
	result := registry.Evaluate(ctx, trans.GuardNames, fsm.GuardInput{
		TaskContext: map[string]interface{}{"resource_id": "res-123"},
	})
	if !result.Allowed {
		t.Fatal("expected guard passed")
	}
}

// TestGuard_EvaluationError verifies error handling in guard evaluation
func TestGuard_EvaluationError(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewGuardRegistry()
	registry.Register(fsm.GuardCondition{
		Name: "fails-with-error",
		Evaluate: func(ctx context.Context, input fsm.GuardInput) (bool, error) {
			return false, errors.New("guard evaluation failed")
		},
	})

	result := registry.Evaluate(ctx, []string{"fails-with-error"}, fsm.GuardInput{})
	if result.Allowed {
		t.Fatal("expected denied due to error")
	}
	if len(result.Errors) != 1 {
		t.Fatalf("expected 1 error, got %d", len(result.Errors))
	}
}
