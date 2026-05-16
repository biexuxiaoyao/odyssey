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

// TestHook_TransactionSuccess verifies that a successful full transition
// produces a completed transaction.
func TestHook_TransactionSuccess(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	registry.RegisterExitHook("created", fsm.Hook{
		Name: "exit-created",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{Success: true}, nil
		},
	})

	registry.RegisterTransitionHook("created", "running", fsm.Hook{
		Name: "transition-created-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{Success: true}, nil
		},
	})

	registry.RegisterEnterHook("running", fsm.Hook{
		Name: "enter-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{Success: true}, nil
		},
	})

	result, tx := registry.ExecuteFullTransitionWithTx(ctx, "created", "running", fsm.HookInput{
		TaskID: "task-1",
		TaskContext: map[string]interface{}{
			"key": "value",
		},
	})

	if !result.Success {
		t.Fatalf("expected success, got error: %v", result.Error)
	}
	if tx == nil {
		t.Fatal("expected non-nil transaction")
	}
	if !tx.Completed {
		t.Fatal("expected transaction to be completed")
	}
	if len(tx.ExecutedHooks) != 3 {
		t.Fatalf("expected 3 executed hooks, got %d: %v", len(tx.ExecutedHooks), tx.ExecutedHooks)
	}
	if tx.ContextBefore["key"] != "value" {
		t.Fatalf("expected context before to contain key=value, got %v", tx.ContextBefore)
	}
}

// TestHook_TransactionRollback verifies that when a hook fails mid-chain,
// the transaction is not completed and rollback can be called.
func TestHook_TransactionRollback(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	var rollbackCalled bool

	registry.RegisterExitHook("created", fsm.Hook{
		Name: "exit-created",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{
				Success: true,
				NewTaskContext: map[string]interface{}{
					"exit_done": true,
				},
				RollbackFn: func(ctx context.Context) error {
					rollbackCalled = true
					return nil
				},
			}, nil
		},
	})

	registry.RegisterTransitionHook("created", "running", fsm.Hook{
		Name: "transition-fail",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{Success: false}, errors.New("transition failed")
		},
	})

	registry.RegisterEnterHook("running", fsm.Hook{
		Name: "enter-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{Success: true}, nil
		},
	})

	result, tx := registry.ExecuteFullTransitionWithTx(ctx, "created", "running", fsm.HookInput{
		TaskID: "task-1",
		TaskContext: map[string]interface{}{
			"key": "original",
		},
	})

	if result.Success {
		t.Fatal("expected failure")
	}
	if result.FailedHook != "transition-fail" {
		t.Fatalf("expected failed hook 'transition-fail', got %q", result.FailedHook)
	}
	if tx.Completed {
		t.Fatal("expected transaction to NOT be completed")
	}
	if len(tx.ExecutedHooks) != 1 || tx.ExecutedHooks[0] != "exit-created" {
		t.Fatalf("expected only exit-created executed, got %v", tx.ExecutedHooks)
	}

	// Perform rollback
	err := tx.Rollback(ctx)
	if err != nil {
		t.Fatalf("rollback failed: %v", err)
	}
	if !rollbackCalled {
		t.Fatal("expected exit-created rollback to be called")
	}
}

// TestHook_TransactionRollbackOrder verifies that rollback is called in
// reverse order of execution.
func TestHook_TransactionRollbackOrder(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	var rollbackOrder []string

	registry.RegisterExitHook("created", fsm.Hook{
		Name: "exit-created",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{
				Success: true,
				RollbackFn: func(ctx context.Context) error {
					rollbackOrder = append(rollbackOrder, "exit-created")
					return nil
				},
			}, nil
		},
	})

	registry.RegisterTransitionHook("created", "running", fsm.Hook{
		Name: "transition-created-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{
				Success: true,
				RollbackFn: func(ctx context.Context) error {
					rollbackOrder = append(rollbackOrder, "transition")
					return nil
				},
			}, nil
		},
	})

	registry.RegisterEnterHook("running", fsm.Hook{
		Name: "enter-fail",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{Success: false}, errors.New("enter failed")
		},
	})

	result, tx := registry.ExecuteFullTransitionWithTx(ctx, "created", "running", fsm.HookInput{
		TaskID: "task-1",
	})

	if result.Success {
		t.Fatal("expected failure")
	}

	err := tx.Rollback(ctx)
	if err != nil {
		t.Fatalf("rollback failed: %v", err)
	}

	if len(rollbackOrder) != 2 {
		t.Fatalf("expected 2 rollbacks, got %d: %v", len(rollbackOrder), rollbackOrder)
	}
	// Rollback should be in reverse order: transition first, then exit
	if rollbackOrder[0] != "transition" {
		t.Fatalf("expected first rollback to be 'transition', got %q", rollbackOrder[0])
	}
	if rollbackOrder[1] != "exit-created" {
		t.Fatalf("expected second rollback to be 'exit-created', got %q", rollbackOrder[1])
	}
}

// TestHook_TransactionContextRestore verifies that the transaction
// captures ContextBefore and ContextAfter correctly.
func TestHook_TransactionContextRestore(t *testing.T) {
	ctx := context.Background()
	registry := fsm.NewHookRegistry()

	registry.RegisterExitHook("created", fsm.Hook{
		Name: "exit-created",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{
				Success: true,
				NewTaskContext: map[string]interface{}{
					"phase":   "exited",
					"exit_ts": "2024-01-01T00:00:00Z",
				},
			}, nil
		},
	})

	registry.RegisterTransitionHook("created", "running", fsm.Hook{
		Name: "transition-created-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{
				Success: true,
				NewTaskContext: map[string]interface{}{
					"phase":    "transitioned",
					"trans_ts": "2024-01-01T00:01:00Z",
				},
			}, nil
		},
	})

	registry.RegisterEnterHook("running", fsm.Hook{
		Name: "enter-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{
				Success: true,
				NewTaskContext: map[string]interface{}{
					"phase":    "entered",
					"enter_ts": "2024-01-01T00:02:00Z",
				},
			}, nil
		},
	})

	originalContext := map[string]interface{}{
		"phase": "initial",
	}

	result, tx := registry.ExecuteFullTransitionWithTx(ctx, "created", "running", fsm.HookInput{
		TaskID:      "task-1",
		TaskContext: originalContext,
	})

	if !result.Success {
		t.Fatalf("expected success, got error: %v", result.Error)
	}
	if !tx.Completed {
		t.Fatal("expected transaction to be completed")
	}

	// Verify ContextBefore captures the original context
	if tx.ContextBefore["phase"] != "initial" {
		t.Fatalf("expected ContextBefore phase=initial, got %v", tx.ContextBefore["phase"])
	}

	// Verify ContextAfter captures the final context
	if tx.ContextAfter["phase"] != "entered" {
		t.Fatalf("expected ContextAfter phase=entered, got %v", tx.ContextAfter["phase"])
	}
	if tx.ContextAfter["enter_ts"] != "2024-01-01T00:02:00Z" {
		t.Fatalf("expected ContextAfter enter_ts, got %v", tx.ContextAfter["enter_ts"])
	}

	// Verify that the original context map was not mutated
	if originalContext["phase"] != "initial" {
		t.Fatal("expected original context to remain unchanged")
	}
}
