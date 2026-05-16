package runtime_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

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

func TestRuntimeRetriesFailedTask(t *testing.T) {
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

	retried, err := rt.RetryTask(ctx, runtime.RetryTaskRequest{
		TaskID: task.ID,
		Reason: "operator retry",
	})
	if err != nil {
		t.Fatal(err)
	}
	if retried.Status != runtime.TaskStatusPending {
		t.Fatalf("expected pending, got %s", retried.Status)
	}
	if retried.CurrentState != "running" {
		t.Fatalf("expected retry from running, got %s", retried.CurrentState)
	}

	taskEvents, err := mem.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if taskEvents[len(taskEvents)-1].Type != events.TaskRetried {
		t.Fatalf("expected retry event, got %s", taskEvents[len(taskEvents)-1].Type)
	}
}

func TestRuntimeRetryRejectsNonFailedTask(t *testing.T) {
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

	if _, err := rt.RetryTask(ctx, runtime.RetryTaskRequest{TaskID: task.ID}); err == nil {
		t.Fatal("expected retry to reject non-failed task")
	}
}

func TestRuntimeCancelsPendingPausedAndFailedTasks(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	pending, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "pending"},
	})
	if err != nil {
		t.Fatal(err)
	}
	canceled, err := rt.CancelTask(ctx, runtime.CancelTaskRequest{
		TaskID: pending.ID,
		Reason: "operator cancel pending",
	})
	if err != nil {
		t.Fatal(err)
	}
	if canceled.Status != runtime.TaskStatusCanceled {
		t.Fatalf("expected canceled pending task, got %s", canceled.Status)
	}

	paused, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "paused"},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := rt.RunTask(ctx, paused.ID)
	if err != nil {
		t.Fatal(err)
	}
	var checkpointID string
	for _, cp := range result.Checkpoints {
		if cp.State == "running" {
			checkpointID = cp.ID
			break
		}
	}
	if checkpointID == "" {
		t.Fatal("expected running checkpoint")
	}
	if _, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       paused.ID,
		CheckpointID: checkpointID,
		Reason:       "pause for cancel",
	}); err != nil {
		t.Fatal(err)
	}
	canceled, err = rt.CancelTask(ctx, runtime.CancelTaskRequest{TaskID: paused.ID})
	if err != nil {
		t.Fatal(err)
	}
	if canceled.Status != runtime.TaskStatusCanceled {
		t.Fatalf("expected canceled paused task, got %s", canceled.Status)
	}

	failed, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"fail_at": "running"},
	})
	if err != nil {
		t.Fatal(err)
	}
	failedResult, err := rt.RunTask(ctx, failed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if failedResult.Task.Status != runtime.TaskStatusFailed {
		t.Fatalf("expected failed task, got %s", failedResult.Task.Status)
	}
	canceled, err = rt.CancelTask(ctx, runtime.CancelTaskRequest{TaskID: failed.ID})
	if err != nil {
		t.Fatal(err)
	}
	if canceled.Status != runtime.TaskStatusCanceled {
		t.Fatalf("expected canceled failed task, got %s", canceled.Status)
	}

	taskEvents, err := mem.ListEvents(ctx, failed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if taskEvents[len(taskEvents)-1].Type != events.TaskCanceled {
		t.Fatalf("expected cancel event, got %s", taskEvents[len(taskEvents)-1].Type)
	}
}

func TestRuntimeCancelRejectsDoneTask(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "done"},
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
	if _, err := rt.CancelTask(ctx, runtime.CancelTaskRequest{TaskID: task.ID}); err == nil {
		t.Fatal("expected cancel to reject done task")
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

func TestRuntimeRestoreResumeSurvivesFileStoreReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	firstStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	firstRuntime := runtime.New(firstStore)
	task, err := firstRuntime.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "hello"},
	})
	if err != nil {
		t.Fatal(err)
	}
	firstResult, err := firstRuntime.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if firstResult.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done before reopen, got %s", firstResult.Task.Status)
	}

	var checkpointID string
	for _, cp := range firstResult.Checkpoints {
		if cp.State == "running" {
			checkpointID = cp.ID
			break
		}
	}
	if checkpointID == "" {
		t.Fatal("expected running checkpoint")
	}

	reopenedStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	reopenedRuntime := runtime.New(reopenedStore)
	restored, err := reopenedRuntime.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: checkpointID,
		Reason:       "restart recovery test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if restored.Status != runtime.TaskStatusPaused {
		t.Fatalf("expected paused after restore, got %s", restored.Status)
	}
	if restored.CurrentState != "running" {
		t.Fatalf("expected running after restore, got %s", restored.CurrentState)
	}

	reopenedAgain, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	reopenedAgainRuntime := runtime.New(reopenedAgain)
	if _, err := reopenedAgainRuntime.ResumeTask(ctx, runtime.ResumeTaskRequest{
		TaskID: task.ID,
		Reason: "restart recovery resume",
	}); err != nil {
		t.Fatal(err)
	}
	finalResult, err := reopenedAgainRuntime.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if finalResult.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done after reopened resume, got %s", finalResult.Task.Status)
	}

	finalStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	recovery := runtime.NewRecoveryManager(finalStore, finalStore, finalStore)
	if err := recovery.ValidateConsistency(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	eventsList, err := finalStore.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if countEvents(eventsList, events.TaskRestored) != 1 {
		t.Fatalf("expected one restore event, got %#v", eventsList)
	}
	if countEvents(eventsList, events.TaskResumed) != 1 {
		t.Fatalf("expected one resume event, got %#v", eventsList)
	}
	checkpoints, err := finalStore.ListCheckpoints(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, cp := range checkpoints {
		if cp.LastEventID == "" {
			t.Fatalf("checkpoint %s missing event reference", cp.ID)
		}
	}
}

func TestRuntimeCrashRecoveryWithRecoveryPlanner(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	firstStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	firstRuntime := runtime.New(firstStore)

	task, err := firstRuntime.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"fail_at": "running"},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := firstRuntime.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusFailed {
		t.Fatalf("expected failed, got %s", result.Task.Status)
	}
	if len(result.DLQItems) == 0 {
		t.Fatal("expected DLQ item after failure")
	}

	reopenedStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	recovery := runtime.NewRecoveryManager(reopenedStore, reopenedStore, reopenedStore)
	planner := runtime.NewRecoveryPlanner(recovery)

	plan, err := planner.PlanRecovery(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if plan.RecommendedAction != runtime.RecoveryActionRestore {
		t.Fatalf("expected restore action, got %s", plan.RecommendedAction)
	}
	if plan.SafeCheckpoint == nil {
		t.Fatal("expected safe checkpoint")
	}

	reopenedRuntime := runtime.New(reopenedStore)
	restored, err := reopenedRuntime.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: plan.SafeCheckpoint.ID,
		Reason:       "crash recovery via planner",
	})
	if err != nil {
		t.Fatal(err)
	}
	if restored.Status != runtime.TaskStatusPaused {
		t.Fatalf("expected paused after restore, got %s", restored.Status)
	}

	if err := recovery.ValidateConsistency(ctx, task.ID); err != nil {
		t.Fatalf("consistency check failed: %v", err)
	}

	eventsList, err := reopenedStore.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if countEvents(eventsList, events.TaskFailed) != 1 {
		t.Fatalf("expected one failure event, got %d", countEvents(eventsList, events.TaskFailed))
	}
	if countEvents(eventsList, events.TaskRestored) != 1 {
		t.Fatalf("expected one restore event, got %d", countEvents(eventsList, events.TaskRestored))
	}

	checkpoints, err := reopenedStore.ListCheckpoints(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, cp := range checkpoints {
		if cp.LastEventID == "" {
			t.Fatalf("checkpoint %s missing event reference", cp.ID)
		}
	}
}

func TestRuntimeConcurrentRunAllowsSingleActiveWorker(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)
	plugin := &blockingPlugin{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	plugins.Register(plugin)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: plugin,
		Input:  map[string]string{"message": "hello"},
	})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	var firstErr error
	go func() {
		defer wg.Done()
		_, firstErr = rt.RunTask(ctx, task.ID)
	}()

	select {
	case <-plugin.started:
	case <-time.After(time.Second):
		t.Fatal("first run did not start")
	}

	if _, err := rt.RunTask(ctx, task.ID); err == nil {
		close(plugin.release)
		wg.Wait()
		t.Fatal("expected concurrent run to be rejected by active lease")
	}
	close(plugin.release)
	wg.Wait()
	if firstErr != nil {
		t.Fatal(firstErr)
	}
}

func TestRuntimeRejectsRestoreWhileTaskRunning(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)
	plugin := &blockingPlugin{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	plugins.Register(plugin)
	running, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: plugin,
		Input:  map[string]string{"message": "running"},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, _ = rt.RunTask(ctx, running.ID)
	}()
	select {
	case <-plugin.started:
	case <-time.After(time.Second):
		t.Fatal("running task did not start")
	}

	checkpoints, err := mem.ListCheckpoints(ctx, running.ID)
	if err != nil {
		close(plugin.release)
		t.Fatal(err)
	}
	if len(checkpoints) == 0 {
		close(plugin.release)
		t.Fatal("expected checkpoint before blocked plugin")
	}
	if _, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       running.ID,
		CheckpointID: checkpoints[0].ID,
		Reason:       "should reject while running",
	}); err == nil {
		close(plugin.release)
		t.Fatal("expected restore to reject running task")
	}
	close(plugin.release)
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

type blockingPlugin struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *blockingPlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: "test.blocking", Name: "Blocking", Version: "0.1.0"}
}

func (p *blockingPlugin) Definition() fsm.Definition {
	return fsm.Definition{
		InitialState: "created",
		States:       []string{"created", "done"},
		Transitions:  []fsm.Transition{{From: "created", To: "done", Trigger: "complete"}},
	}
}

func (p *blockingPlugin) Execute(context.Context, plugins.ExecutionContext) error {
	p.once.Do(func() { close(p.started) })
	<-p.release
	return nil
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
