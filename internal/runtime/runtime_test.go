package runtime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/odyssey-ai/odyssey/examples/plugins/hello-world"
	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

func TestRuntimeCompletesHelloWorldTask(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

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
	if countEvents(result.Events, events.InvocationDone) == 0 {
		t.Fatal("expected invocation completed events")
	}
	if countEvents(result.Events, events.LeaseAcquired) != 1 {
		t.Fatal("expected lease acquired event")
	}
	if countEvents(result.Events, events.LeaseReleased) != 1 {
		t.Fatal("expected lease released event")
	}
	if countEvents(result.Events, events.LeaseRenewed) == 0 {
		t.Fatal("expected lease renewed events")
	}
}

func TestRuntimeRoutesPluginFailureToDLQ(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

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
	rt := runtime.New(mem)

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

func TestRuntimeResumesPausedTask(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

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
	for _, cp := range result.Checkpoints {
		if cp.State == "running" {
			targetCheckpointID = cp.ID
			break
		}
	}
	if targetCheckpointID == "" {
		t.Fatal("expected checkpoint at running state")
	}

	if _, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: targetCheckpointID,
		Reason:       "test restore",
	}); err != nil {
		t.Fatal(err)
	}

	resumed, err := rt.ResumeTask(ctx, runtime.ResumeTaskRequest{
		TaskID: task.ID,
		Reason: "operator approved",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != runtime.TaskStatusPending {
		t.Fatalf("expected pending, got %s", resumed.Status)
	}
	if resumed.CurrentState != "running" {
		t.Fatalf("expected running, got %s", resumed.CurrentState)
	}

	taskEvents, err := mem.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if taskEvents[len(taskEvents)-1].Type != events.TaskResumed {
		t.Fatalf("expected resume event, got %s", taskEvents[len(taskEvents)-1].Type)
	}

	finalResult, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if finalResult.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done after resume, got %s", finalResult.Task.Status)
	}
}

func TestRuntimeResumeRejectsNonPausedTask(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "hello"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := rt.ResumeTask(ctx, runtime.ResumeTaskRequest{TaskID: task.ID}); err == nil {
		t.Fatal("expected resume to reject non-paused task")
	}
}

func TestRuntimeRunRejectsPausedTask(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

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
	for _, cp := range result.Checkpoints {
		if cp.State == "running" {
			targetCheckpointID = cp.ID
			break
		}
	}
	if targetCheckpointID == "" {
		t.Fatal("expected checkpoint at running state")
	}

	if _, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: targetCheckpointID,
		Reason:       "test restore",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.RunTask(ctx, task.ID); err == nil {
		t.Fatal("expected paused task to require resume before execution")
	}
}

func TestRuntimeRestoreFailsClosedWhenCheckpointHasNoEventReference(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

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

func TestRuntimeDeduplicatesCompletedPluginInvocation(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)
	plugin := &countingPlugin{}

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: plugin,
		Input:  map[string]string{"message": "hello"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := rt.ExecutePluginForTest(ctx, task, plugin, plugins.ExecutionContext{
		TaskID: task.ID,
		State:  task.CurrentState,
		Input:  task.Input,
	}); err != nil {
		t.Fatal(err)
	}
	if err := rt.ExecutePluginForTest(ctx, task, plugin, plugins.ExecutionContext{
		TaskID: task.ID,
		State:  task.CurrentState,
		Input:  task.Input,
	}); err != nil {
		t.Fatal(err)
	}

	if plugin.calls != 1 {
		t.Fatalf("expected plugin to execute once, got %d", plugin.calls)
	}
	taskEvents, err := mem.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if countEvents(taskEvents, events.InvocationDeduped) != 1 {
		t.Fatalf("expected one dedup event, got events %#v", taskEvents)
	}
}

func TestRuntimeRecordsFailedInvocation(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)
	plugin := &countingPlugin{err: errors.New("boom")}

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: plugin,
		Input:  map[string]string{"message": "hello"},
	})
	if err != nil {
		t.Fatal(err)
	}

	err = rt.ExecutePluginForTest(ctx, task, plugin, plugins.ExecutionContext{
		TaskID: task.ID,
		State:  task.CurrentState,
		Input:  task.Input,
	})
	if err == nil {
		t.Fatal("expected plugin error")
	}
	taskEvents, err := mem.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if countEvents(taskEvents, events.InvocationFailed) != 1 {
		t.Fatalf("expected failed invocation event, got events %#v", taskEvents)
	}
}

type countingPlugin struct {
	calls int
	err   error
}

func (p *countingPlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: "test.counting", Name: "Counting", Version: "0.1.0"}
}

func (p *countingPlugin) Definition() fsm.Definition {
	return fsm.Definition{
		InitialState: "created",
		States:       []string{"created", "done"},
		Transitions:  []fsm.Transition{{From: "created", To: "done", Trigger: "complete"}},
	}
}

func (p *countingPlugin) Execute(context.Context, plugins.ExecutionContext) error {
	p.calls++
	return p.err
}

func countEvents(eventList []events.Event, eventType events.Type) int {
	count := 0
	for _, event := range eventList {
		if event.Type == eventType {
			count++
		}
	}
	return count
}
