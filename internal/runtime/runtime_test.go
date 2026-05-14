package runtime_test

import (
	"context"
	"testing"

	"github.com/odyssey-ai/odyssey/examples/plugins/hello-world"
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
