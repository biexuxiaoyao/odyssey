package fsm_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/fsm"
)

// TestHook_EnterHook verifies enter hook execution
func TestHook_EnterHook(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	var executed bool
	registry.RegisterEnterHook("running", fsm.Hook{
		Name: "enter-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			executed = true
			return fsm.HookOutput{Success: true}, nil
		},
	})

	result := registry.ExecuteEnterHooks(ctx, "running", fsm.HookInput{
		TaskID:    "task-1",
		FromState: "created",
		ToState:   "running",
	})

	if !result.Success {
		t.Fatal("expected success")
	}
	if !executed {
		t.Fatal("expected hook to execute")
	}
	if len(result.ExecutedHooks) != 1 {
		t.Fatalf("expected 1 executed hook, got %d", len(result.ExecutedHooks))
	}
}

// TestHook_ExitHook verifies exit hook execution
func TestHook_ExitHook(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	var executed bool
	registry.RegisterExitHook("created", fsm.Hook{
		Name: "exit-created",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			executed = true
			return fsm.HookOutput{Success: true}, nil
		},
	})

	result := registry.ExecuteExitHooks(ctx, "created", fsm.HookInput{
		TaskID:    "task-1",
		FromState: "created",
		ToState:   "running",
	})

	if !result.Success {
		t.Fatal("expected success")
	}
	if !executed {
		t.Fatal("expected hook to execute")
	}
}

// TestHook_TransitionHook verifies transition hook execution
func TestHook_TransitionHook(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	var executed bool
	registry.RegisterTransitionHook("created", "running", fsm.Hook{
		Name: "transition-created-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			executed = true
			return fsm.HookOutput{Success: true}, nil
		},
	})

	result := registry.ExecuteTransitionHooks(ctx, "created", "running", fsm.HookInput{
		TaskID: "task-1",
	})

	if !result.Success {
		t.Fatal("expected success")
	}
	if !executed {
		t.Fatal("expected hook to execute")
	}
}

// TestHook_FullTransitionChain verifies complete transition hook chain
func TestHook_FullTransitionChain(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	var executionOrder []string
	var mu sync.Mutex

	registry.RegisterExitHook("created", fsm.Hook{
		Name: "exit-created",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			mu.Lock()
			executionOrder = append(executionOrder, "exit-created")
			mu.Unlock()
			return fsm.HookOutput{Success: true}, nil
		},
	})

	registry.RegisterTransitionHook("created", "running", fsm.Hook{
		Name: "transition-created-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			mu.Lock()
			executionOrder = append(executionOrder, "transition")
			mu.Unlock()
			return fsm.HookOutput{Success: true}, nil
		},
	})

	registry.RegisterEnterHook("running", fsm.Hook{
		Name: "enter-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			mu.Lock()
			executionOrder = append(executionOrder, "enter-running")
			mu.Unlock()
			return fsm.HookOutput{Success: true}, nil
		},
	})

	result := registry.ExecuteFullTransition(ctx, "created", "running", fsm.HookInput{
		TaskID: "task-1",
	})

	if !result.Success {
		t.Fatal("expected success")
	}
	if len(executionOrder) != 3 {
		t.Fatalf("expected 3 hooks, got %d: %v", len(executionOrder), executionOrder)
	}
	if executionOrder[0] != "exit-created" {
		t.Fatalf("expected exit first, got %s", executionOrder[0])
	}
	if executionOrder[1] != "transition" {
		t.Fatalf("expected transition second, got %s", executionOrder[1])
	}
	if executionOrder[2] != "enter-running" {
		t.Fatalf("expected enter last, got %s", executionOrder[2])
	}
}

// TestHook_HookFailure verifies hook failure handling
func TestHook_HookFailure(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	registry.RegisterEnterHook("running", fsm.Hook{
		Name: "fails-enter",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{Success: false}, errors.New("hook failed")
		},
	})

	result := registry.ExecuteEnterHooks(ctx, "running", fsm.HookInput{
		TaskID: "task-1",
	})

	if result.Success {
		t.Fatal("expected failure")
	}
	if result.FailedHook != "fails-enter" {
		t.Fatalf("expected failed hook fails-enter, got %s", result.FailedHook)
	}
}

// TestHook_HookContextMutation verifies hook can modify context
func TestHook_HookContextMutation(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	registry.RegisterEnterHook("running", fsm.Hook{
		Name: "add-metadata",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{
				Success: true,
				NewTaskContext: map[string]interface{}{
					"initialized_at": "2024-01-01",
				},
			}, nil
		},
	})

	input := fsm.HookInput{
		TaskContext: map[string]interface{}{},
	}
	result := registry.ExecuteEnterHooks(ctx, "running", input)

	if !result.Success {
		t.Fatal("expected success")
	}
	if result.FinalTaskContext["initialized_at"] != "2024-01-01" {
		t.Fatal("expected context updated")
	}
}

// TestHook_KnowledgeWrites verifies hook can produce knowledge writes
func TestHook_KnowledgeWrites(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	registry.RegisterEnterHook("running", fsm.Hook{
		Name: "write-knowledge",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{
				Success: true,
				KnowledgeWrites: []fsm.KnowledgeWrite{
					{EntityType: "checkpoint", EntityID: "cp-1", Payload: []byte(`{"state":"running"}`)},
				},
			}, nil
		},
	})

	result := registry.ExecuteEnterHooks(ctx, "running", fsm.HookInput{
		TaskID: "task-1",
	})

	if !result.Success {
		t.Fatal("expected success")
	}
	if len(result.KnowledgeWrites) != 1 {
		t.Fatalf("expected 1 knowledge write, got %d", len(result.KnowledgeWrites))
	}
	if result.KnowledgeWrites[0].EntityType != "checkpoint" {
		t.Fatalf("expected checkpoint, got %s", result.KnowledgeWrites[0].EntityType)
	}
}

// TestHook_NoHookRegistered verifies no-op when no hook registered
func TestHook_NoHookRegistered(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	result := registry.ExecuteEnterHooks(ctx, "unregistered", fsm.HookInput{
		TaskID: "task-1",
	})

	if !result.Success {
		t.Fatal("expected success (no-op)")
	}
	if len(result.ExecutedHooks) != 0 {
		t.Fatalf("expected no hooks executed, got %d", len(result.ExecutedHooks))
	}
}

// TestHook_Timeout verifies timeout wrapper
func TestHook_Timeout(t *testing.T) {
	ctx := context.Background()

	slowHook := func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
		time.Sleep(100 * time.Millisecond)
		return fsm.HookOutput{Success: true}, nil
	}

	timeoutHook := fsm.TimeoutHook(slowHook, 50*time.Millisecond)

	_, err := timeoutHook(ctx, fsm.HookInput{TaskID: "task-1"})
	if err == nil {
		t.Fatal("expected timeout error")
	}
}
