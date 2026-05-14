package runtime_test

import (
	"context"
	"testing"

	"github.com/odyssey-ai/odyssey/examples/plugins/hello-world"
	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

func TestRuntimeCompletesHelloWorldTask(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem, mem, mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "hello"},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done, got %s", result.Task.Status)
	}
	if len(result.Events) == 0 {
		t.Fatal("expected events")
	}
	if len(result.Checkpoints) == 0 {
		t.Fatal("expected checkpoints")
	}
}

func TestRuntimeRoutesPluginFailureToDLQ(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem, mem, mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"fail_at": "running"},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusFailed {
		t.Fatalf("expected failed, got %s", result.Task.Status)
	}
	if len(result.DLQItems) != 1 {
		t.Fatalf("expected one DLQ item, got %d", len(result.DLQItems))
	}
}

func TestRuntimeRestoresTaskFromCheckpoint(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem, mem, mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "hello"},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	var targetCheckpointID string
	var targetLastEventID string
	for _, cp := range result.Checkpoints {
		if cp.State == "running" {
			targetCheckpointID = cp.ID
			targetLastEventID = cp.LastEventID
			break
		}
	}
	if targetCheckpointID == "" {
		t.Fatal("expected checkpoint at running state")
	}
	if targetLastEventID == "" {
		t.Fatal("expected checkpoint to reference last event")
	}

	restored, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: targetCheckpointID,
		Reason:       "test restore",
	})
	if err != nil {
		t.Fatal(err)
	}
	if restored.CurrentState != "running" {
		t.Fatalf("expected running, got %s", restored.CurrentState)
	}
	if restored.Status != runtime.TaskStatusPaused {
		t.Fatalf("expected paused, got %s", restored.Status)
	}

	events, err := mem.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if events[len(events)-1].Type != "task.restored" {
		t.Fatalf("expected restore event, got %s", events[len(events)-1].Type)
	}
	if events[len(events)-1].Payload["last_event_id"] != targetLastEventID {
		t.Fatalf("expected restore event to include last event %s, got %s", targetLastEventID, events[len(events)-1].Payload["last_event_id"])
	}
}

func TestRuntimeRestoreFailsClosedWhenCheckpointHasNoEventReference(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem, mem, mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "hello"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateCheckpoint(ctx, checkpointWithoutEvent("chk_no_event", task.ID, "created")); err != nil {
		t.Fatal(err)
	}

	_, err = rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: "chk_no_event",
		Reason:       "should fail",
	})
	if err == nil {
		t.Fatal("expected restore to fail closed")
	}
}

func checkpointWithoutEvent(id string, taskID string, state string) checkpoint.Checkpoint {
	return checkpoint.Checkpoint{
		ID:     id,
		TaskID: taskID,
		Type:   checkpoint.AfterTransition,
		State:  state,
	}
}
