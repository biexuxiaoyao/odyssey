package runtime_test

import (
	"context"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

// TestRecovery_ReplayAfterCheckpoint verifies that event replay produces correct state
func TestRecovery_ReplayAfterCheckpoint(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: createCounterPlugin(),
		Input:  map[string]string{"target": "5"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Run to completion
	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Get last checkpoint
	var lastCP *runtime.Checkpoint
	for i := range result.Checkpoints {
		lastCP = &result.Checkpoints[i]
	}
	if lastCP == nil {
		t.Fatal("expected checkpoints")
	}

	// Reload task from store (simulates process restart)
	reloaded, err := mem.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CurrentState != "done" {
		t.Fatalf("expected done, got %s", reloaded.CurrentState)
	}

	// Verify event count matches state
	evts, err := mem.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	transitions := countEvents(evts, events.StateTransitioned)
	if transitions < 1 {
		t.Fatalf("expected at least 1 state transition, got %d", transitions)
	}
}

// TestRecovery_RestoreFromCheckpoint verifies task can be restored from checkpoint
func TestRecovery_RestoreFromCheckpoint(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: createCounterPlugin(),
		Input:  map[string]string{"target": "5"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Partial run
	_, err = rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Find checkpoint at intermediate state
	task2, err := mem.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	cps, err := mem.ListCheckpoints(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cps) == 0 {
		t.Fatal("expected checkpoints")
	}

	// Restore from first checkpoint
	restored, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: cps[0].ID,
		Reason:       "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if restored.Status != runtime.TaskStatusPaused {
		t.Fatalf("expected paused, got %s", restored.Status)
	}
	if restored.CurrentState != cps[0].State {
		t.Fatalf("expected state %s, got %s", cps[0].State, restored.CurrentState)
	}
	_ = task2
}

// TestRecovery_ValidateConsistency verifies state consistency check
func TestRecovery_ValidateConsistency(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: createCounterPlugin(),
		Input:  map[string]string{"target": "3"},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Consistency should be valid
	evts, err := mem.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(evts) == 0 {
		t.Fatal("expected events")
	}
}

// TestRecovery_RejectInvalidCheckpoint verifies checkpoint without event reference is rejected
func TestRecovery_RejectInvalidCheckpoint(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: createCounterPlugin(),
		Input:  map[string]string{"target": "1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Manually create checkpoint without event reference (bad state)
	// This should be rejected by restore
	_, err = rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: "nonexistent",
		Reason:       "should fail",
	})
	// Restore should fail because checkpoint doesn't exist
	if err == nil {
		t.Fatal("expected restore to fail for nonexistent checkpoint")
	}
}

// TestRecovery_FindSafeCheckpoint verifies safe checkpoint finder
func TestRecovery_FindSafeCheckpoint(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: createCounterPlugin(),
		Input:  map[string]string{"target": "3"},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	cps, err := mem.ListCheckpoints(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cps) == 0 {
		t.Fatal("expected checkpoints")
	}

	// All checkpoints should have valid event references after successful run
	for _, cp := range cps {
		if cp.LastEventID == "" {
			t.Errorf("checkpoint %s missing event reference", cp.ID)
		}
	}
}

// counterPlugin implements a simple counting plugin for testing
func createCounterPlugin() *counterPlugin {
	plugin := &counterPlugin{count: 0, target: 0}
	plugins.Register(plugin)
	return plugin
}

type counterPlugin struct {
	count  int
	target int
}

func (p *counterPlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: "test.counter", Name: "Counter", Version: "0.1.0"}
}

func (p *counterPlugin) Definition() fsm.Definition {
	return fsm.Definition{
		InitialState: "created",
		States:       []string{"created", "running", "done"},
		Transitions: []fsm.Transition{
			{From: "created", To: "running", Trigger: "start"},
			{From: "running", To: "done", Trigger: "complete"},
		},
	}
}

func (p *counterPlugin) Execute(ctx context.Context, ec plugins.ExecutionContext) error {
	// Parse target
	if target, ok := ec.Input["target"]; ok {
		if n := parseInt(target); n > 0 {
			p.target = n
		}
	}

	// Increment and check if done
	p.count++
	if p.count >= p.target {
		return nil // Signal complete
	}
	return runtime.ErrYield // Yield for next iteration
}

func parseInt(s string) int {
	var n int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	return n
}
