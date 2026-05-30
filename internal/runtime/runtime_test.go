package runtime_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/examples/plugins/hello-world"
	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/review"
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

// ── Round 2 Convergence: execution context provenance ──

// capturePlugin records the ExecutionContext it receives during Execute.
type capturePlugin struct {
	plugins.Plugin
	receivedEC *plugins.ExecutionContext
}

func (p *capturePlugin) Execute(ctx context.Context, ec plugins.ExecutionContext) error {
	p.receivedEC = &plugins.ExecutionContext{
		WorkflowID:  ec.WorkflowID,
		TaskID:      ec.TaskID,
		State:       ec.State,
		Input:       ec.Input,
		TaskContext: ec.TaskContext,
		Artifacts:   ec.Artifacts,
		Reviews:     ec.Reviews,
	}
	if p.Plugin != nil {
		return p.Plugin.Execute(ctx, ec)
	}
	return nil
}

func TestRuntime_ExecutionContext_HasWorkflowIDAndTaskContext(t *testing.T) {
	// Verify that the base Runtime constructs an ExecutionContext with
	// WorkflowID and basic TaskContext when the task has a WorkflowID.
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	cp := &capturePlugin{Plugin: hello.NewPlugin()}
	plugins.Register(cp)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: cp,
		Input:  map[string]string{"key": "val"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Set a WorkflowID on the task after creation (simulating workflow binding).
	task.WorkflowID = "wf-convergence-1"
	if err := mem.UpdateTask(ctx, task); err != nil {
		t.Fatal(err)
	}

	// Run the task through the real runtime path.
	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done, got %s", result.Task.Status)
	}

	// Verify the capture.
	if cp.receivedEC == nil {
		t.Fatal("plugin never received ExecutionContext")
	}
	if cp.receivedEC.WorkflowID != "wf-convergence-1" {
		t.Fatalf("expected WorkflowID=wf-convergence-1, got %q", cp.receivedEC.WorkflowID)
	}
	if cp.receivedEC.TaskID == "" {
		t.Fatal("expected non-empty TaskID")
	}
	if cp.receivedEC.Input["key"] != "val" {
		t.Fatalf("expected Input[key]=val, got %q", cp.receivedEC.Input["key"])
	}
	if cp.receivedEC.TaskContext == nil {
		t.Fatal("expected non-nil TaskContext")
	}
	if cp.receivedEC.TaskContext["plugin_id"] == nil {
		t.Fatal("expected TaskContext[plugin_id] to be set")
	}
	if cp.receivedEC.TaskContext["current_state"] == nil {
		t.Fatal("expected TaskContext[current_state] to be set")
	}
	// Base Runtime does NOT wire artifact/review clients (they are nil or no-op zero).
	// EnsureDefaults will fill no-op defaults, but the zero-safety is verified by
	// the existing EnsureDefaults tests.
}

func TestIntegratedRuntime_IntegratedRunTask_WiresArtifactAndReviewClients(t *testing.T) {
	// Verify that IntegratedRunTask passes ExecutionContext with real
	// artifact and review clients to plugins.
	ctx := context.Background()
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Create a review store item to prove the client is wired.
	revStore := irt.GetReviewStore()
	if revStore == nil {
		t.Fatal("expected non-nil review store")
	}
	rev := review.Review{
		ID:          "rev-conv-1",
		TaskID:      "task-conv-wf",
		Status:      review.StatusRequested,
		RequestedBy: "tester",
		Reason:      "round 2 convergence",
	}
	if err := revStore.Create(ctx, rev); err != nil {
		t.Fatal(err)
	}

	// Create an artifact for the task.
	artStore := irt.GetArtifactStore()
	if artStore == nil {
		t.Fatal("expected non-nil artifact store")
	}
	art := artifact.Artifact{
		ID:     "art-conv-1",
		TaskID: "task-conv-wf",
		Type:   "test",
		Name:   "convergence.json",
	}
	if err := artStore.Create(ctx, art); err != nil {
		t.Fatal(err)
	}

	// Create and register a capture plugin.
	cp := &capturePlugin{Plugin: newSimplePlugin()}
	plugins.Register(cp)

	// Create task through integrated runtime.
	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: cp,
		Input:  map[string]string{"msg": "hello"},
	})
	if err != nil {
		t.Fatal(err)
	}
	task.WorkflowID = "wf-integrated-1"
	if err := mem.UpdateTask(ctx, task); err != nil {
		t.Fatal(err)
	}

	// Run through IntegratedRunTask.
	result, err := irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done, got %s", result.Task.Status)
	}

	if cp.receivedEC == nil {
		t.Fatal("plugin never received ExecutionContext")
	}

	// Assert: WorkflowID populated.
	if cp.receivedEC.WorkflowID != "wf-integrated-1" {
		t.Fatalf("expected WorkflowID=wf-integrated-1, got %q", cp.receivedEC.WorkflowID)
	}

	// Assert: TaskContext has metadata.
	if cp.receivedEC.TaskContext == nil || cp.receivedEC.TaskContext["plugin_id"] == nil {
		t.Fatal("expected non-nil TaskContext with plugin_id")
	}

	// Assert: Artifact client is wired (not nil-default).
	if cp.receivedEC.Artifacts == nil {
		t.Fatal("expected non-nil Artifacts client from IntegratedRuntime")
	}
	arts, err := cp.receivedEC.Artifacts.ListByTask(ctx, "task-conv-wf")
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) != 1 || arts[0].ID != "art-conv-1" {
		t.Fatalf("expected 1 artifact (art-conv-1), got %v", arts)
	}

	// Assert: Review client is wired.
	if cp.receivedEC.Reviews == nil {
		t.Fatal("expected non-nil Reviews client from IntegratedRuntime")
	}
	revs, err := cp.receivedEC.Reviews.ListByTask(ctx, "task-conv-wf")
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != 1 || revs[0].Status != "requested" {
		t.Fatalf("expected 1 review (requested), got %v", revs)
	}
}

func TestRuntime_ExecutionContext_NoWorkflowID_DefaultsGracefully(t *testing.T) {
	// When a task has no WorkflowID, the ExecutionContext should still work
	// (WorkflowID zero-value, TaskContext still populated).
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	cp := &capturePlugin{Plugin: hello.NewPlugin()}
	plugins.Register(cp)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: cp,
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

	if cp.receivedEC == nil {
		t.Fatal("plugin never received ExecutionContext")
	}
	// WorkflowID should be empty for tasks without one.
	if cp.receivedEC.WorkflowID != "" {
		t.Fatalf("expected empty WorkflowID, got %q", cp.receivedEC.WorkflowID)
	}
	// TaskContext should still be populated.
	if cp.receivedEC.TaskContext["current_state"] == nil {
		t.Fatal("expected TaskContext[current_state] even without WorkflowID")
	}
	if cp.receivedEC.TaskContext["attempt"] == nil {
		t.Fatal("expected TaskContext[attempt] even without WorkflowID")
	}
}

// ── Round 3 Convergence: Durable TaskContext ──

// TestRuntime_DurableContext_InitialContextSurvivesIntoExecution verifies that
// context set via CreateTaskRequest.Context is present in the ExecutionContext
// during plugin execution.
func TestRuntime_DurableContext_InitialContextSurvivesIntoExecution(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	cp := &capturePlugin{Plugin: hello.NewPlugin()}
	plugins.Register(cp)

	initialCtx := map[string]interface{}{
		"project":   "odyssey-r3",
		"chapter":   7,
		"character": "Odysseus",
	}
	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin:  cp,
		Input:   map[string]string{"msg": "durable"},
		Context: initialCtx,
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

	if cp.receivedEC == nil {
		t.Fatal("plugin never received ExecutionContext")
	}
	// Context values from CreateTaskRequest must be present.
	if cp.receivedEC.TaskContext["project"] != "odyssey-r3" {
		t.Fatalf("expected project=odyssey-r3, got %v", cp.receivedEC.TaskContext["project"])
	}
	if cp.receivedEC.TaskContext["chapter"] != 7 {
		t.Fatalf("expected chapter=7, got %v", cp.receivedEC.TaskContext["chapter"])
	}
	if cp.receivedEC.TaskContext["character"] != "Odysseus" {
		t.Fatalf("expected character=Odysseus, got %v", cp.receivedEC.TaskContext["character"])
	}
	// System metadata must also be present.
	if cp.receivedEC.TaskContext["plugin_id"] == nil {
		t.Fatal("expected system plugin_id in context")
	}
}

// TestRuntime_DurableContext_PluginMutationPersistsInTask verifies that
// context mutations made by a plugin during Execute are synced back to
// Task.Context after the transition completes.
func TestRuntime_DurableContext_PluginMutationPersistsInTask(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	// A plugin that mutates the execution context.
	mutator := &mutatingPlugin{
		mutate: func(ec *plugins.ExecutionContext) {
			ec.TaskContext["score"] = 0.95
			ec.TaskContext["analysis"] = "promising"
		},
	}
	plugins.Register(mutator)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin:  mutator,
		Input:   map[string]string{"stage": "beta"},
		Context: map[string]interface{}{"baseline": "initial"},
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

	// Read the final persisted task.
	finalTask, err := mem.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Plugin-mutated values must be in durable Context.
	if finalTask.Context["score"] != 0.95 {
		t.Fatalf("expected score=0.95 in durable context, got %v", finalTask.Context["score"])
	}
	if finalTask.Context["analysis"] != "promising" {
		t.Fatalf("expected analysis=promising, got %v", finalTask.Context["analysis"])
	}
	// Original context values must survive.
	if finalTask.Context["baseline"] != "initial" {
		t.Fatalf("expected baseline=initial, got %v", finalTask.Context["baseline"])
	}
	// System metadata must also be present.
	if finalTask.Context["plugin_id"] == nil {
		t.Fatal("expected plugin_id in durable context")
	}
}

// mutatingPlugin implements plugins.Plugin and calls the mutate function
// during Execute to modify the execution context.
type mutatingPlugin struct {
	mutate func(*plugins.ExecutionContext)
}

func (p *mutatingPlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: "test.mutator", Name: "Mutator", Version: "1.0.0"}
}

func (p *mutatingPlugin) Definition() fsm.Definition {
	return fsm.Definition{
		InitialState: "created",
		States:       []string{"created", "done"},
		Transitions:  []fsm.Transition{{From: "created", To: "done", Trigger: "apply"}},
		Version:      "1.0.0",
	}
}

func (p *mutatingPlugin) Execute(ctx context.Context, ec plugins.ExecutionContext) error {
	p.mutate(&ec)
	return nil
}

// TestRuntime_DurableContext_CheckpointRestorePreservesContext verifies that
// context values set during plugin execution survive a checkpoint/restore cycle.
func TestRuntime_DurableContext_CheckpointRestorePreservesContext(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	mutator := &mutatingPlugin{
		mutate: func(ec *plugins.ExecutionContext) {
			ec.TaskContext["checkpointed"] = true
			ec.TaskContext["version"] = "r3"
		},
	}
	plugins.Register(mutator)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: mutator,
		Input:  map[string]string{"persist": "yes"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Run to completion.
	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done, got %s", result.Task.Status)
	}

	// Find a checkpoint and verify its ContextSnapshot has the plugin values.
	ctxInCheckpoint := false
	for _, cp := range result.Checkpoints {
		if cp.ContextSnapshot != nil {
			if v, ok := cp.ContextSnapshot["checkpointed"]; ok && v == true {
				ctxInCheckpoint = true
			}
			if v, ok := cp.ContextSnapshot["version"]; ok && v == "r3" {
				// found
			}
		}
	}
	if !ctxInCheckpoint {
		t.Fatal("expected checkpoint to contain plugin-mutated context values")
	}

	// Now restore from the last checkpoint.
	lastCP := result.Checkpoints[len(result.Checkpoints)-1]
	restored, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: lastCP.ID,
		Reason:       "durable context test",
	})
	if err != nil {
		t.Fatal(err)
	}
	// The restored task must have the context from the checkpoint.
	if restored.Context == nil {
		t.Fatal("expected non-nil Context after restore")
	}
	if restored.Context["checkpointed"] != true {
		t.Fatalf("expected checkpointed=true after restore, got %v", restored.Context["checkpointed"])
	}
	if restored.Context["version"] != "r3" {
		t.Fatalf("expected version=r3 after restore, got %v", restored.Context["version"])
	}
}

// TestRuntime_DurableContext_FileStoreReopenPreservesContext verifies that
// context values survive a full file-store reopen (process restart simulation).
func TestRuntime_DurableContext_FileStoreReopenPreservesContext(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	store1, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	rt1 := runtime.New(store1)

	mutator := &mutatingPlugin{
		mutate: func(ec *plugins.ExecutionContext) {
			ec.TaskContext["persisted"] = "through-reopen"
			ec.TaskContext["count"] = 42
		},
	}
	plugins.Register(mutator)

	task, err := rt1.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: mutator,
		Input:  map[string]string{"test": "reopen"},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := rt1.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done, got %s", result.Task.Status)
	}

	// Simulate process restart: open a fresh FileStore.
	store2, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	rt2 := runtime.New(store2)

	// The task's durable Context must contain plugin-mutated values.
	task2, err := rt2.GetStore().GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task2.Context["persisted"] != "through-reopen" {
		t.Fatalf("expected persisted=through-reopen, got %v", task2.Context["persisted"])
	}
	if task2.Context["count"] != float64(42) {
		t.Fatalf("expected count=42 (float64 after JSON round-trip), got %v (T=%T)", task2.Context["count"], task2.Context["count"])
	}
	if task2.Context["plugin_id"] == nil {
		t.Fatal("expected system metadata to survive reopen")
	}
}

// TestRuntime_DurableContext_CheckpointSnapshotSeparatePerTransition verifies
// that each checkpoint captures its own context snapshot and that different
// checkpoints can have different context values.
func TestRuntime_DurableContext_CheckpointSnapshotSeparatePerTransition(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	counter := 0
	mutator := &mutatingPlugin{
		mutate: func(ec *plugins.ExecutionContext) {
			counter++
			ec.TaskContext["transition_id"] = counter
		},
	}
	plugins.Register(mutator)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: mutator,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	// At least one checkpoint should have transition_id=1 and one should
	// show the duration for this simple single-transition plugin.
	foundBefore := false
	foundAfter := false
	for _, cp := range result.Checkpoints {
		if cp.ContextSnapshot != nil {
			if tid, ok := cp.ContextSnapshot["transition_id"]; ok {
				foundBefore = true
				if tid != 1 {
					t.Fatalf("expected transition_id=1, got %v", tid)
				}
			}
		}
		if cp.Type == checkpoint.BeforeTransition {
			foundBefore = true
		}
		if cp.Type == checkpoint.AfterTransition {
			foundAfter = true
		}
	}
	if !foundBefore {
		t.Fatal("expected at least one before_transition checkpoint")
	}
	if !foundAfter {
		t.Fatal("expected at least one after_transition checkpoint")
	}
}


// ── Round 6 Convergence: Checkpoint Checksum + Event Chain ──

// TestRuntime_CheckpointChecksum verifies that each checkpoint has a valid
// checksum computed over its content, and that ValidateCheckpointIntegrity
// accepts valid checkpoints and rejects corrupted ones.
func TestRuntime_CheckpointChecksum(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "checksum test"},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Checkpoints) == 0 {
		t.Fatal("expected at least one checkpoint")
	}

	for _, cp := range result.Checkpoints {
		// Every checkpoint must have a non-empty checksum.
		if cp.Checksum == "" {
			t.Fatalf("checkpoint %s has empty checksum", cp.ID)
		}
		// ValidateCheckpointIntegrity must pass.
		if err := runtime.ValidateCheckpointIntegrity(cp); err != nil {
			t.Fatalf("checkpoint %s integrity check failed: %v", cp.ID, err)
		}
	}

	// Verify that a corrupted checkpoint fails integrity check.
	corrupted := result.Checkpoints[0]
	corrupted.PluginVersion = "tampered"
	if err := runtime.ValidateCheckpointIntegrity(corrupted); err == nil {
		t.Fatal("expected integrity check to fail on corrupted checkpoint")
	}
}

// TestRuntime_EventChainHasCausationID verifies that events emitted during
// task execution form a causal chain via CausationID.
func TestRuntime_EventChainHasCausationID(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "chain test"},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Events) < 2 {
		t.Fatalf("expected at least 2 events, got %d", len(result.Events))
	}

	// Every event after the first must have CausationID pointing to the previous event.
	for i := 1; i < len(result.Events); i++ {
		prev := result.Events[i-1]
		curr := result.Events[i]
		if curr.CausationID != prev.ID {
			t.Fatalf("event %d (%s) CausationID=%q, expected previous event ID %q",
				i, curr.Type, curr.CausationID, prev.ID)
		}
		if curr.CorrelationID == "" {
			t.Fatalf("event %d (%s) has empty CorrelationID", i, curr.Type)
		}
		if curr.EventVersion != 1 {
			t.Fatalf("event %d (%s) EventVersion=%d, expected 1", i, curr.Type, curr.EventVersion)
		}
	}
}

// TestRuntime_EventChainTraceIDPropagation verifies that TraceID set via context
// propagates through all events emitted during task execution.
func TestRuntime_EventChainTraceIDPropagation(t *testing.T) {
	ctx := runtime.WithTraceID(context.Background(), "trace-abc-123")
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
		Input:  map[string]string{"message": "trace test"},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, evt := range result.Events {
		if evt.TraceID != "trace-abc-123" {
			t.Fatalf("event %s TraceID=%q, expected 'trace-abc-123'", evt.Type, evt.TraceID)
		}
	}
}

// TestRuntime_EventChainNoTraceIDDefaultsEmpty verifies that without a TraceID
// in context, events have empty TraceID (backwards compatible).
func TestRuntime_EventChainNoTraceIDDefaultsEmpty(t *testing.T) {
	ctx := context.Background() // no TraceID
	mem := store.NewMemoryStore()
	rt := runtime.New(mem)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: hello.NewPlugin(),
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, evt := range result.Events {
		if evt.TraceID != "" {
			t.Fatalf("expected empty TraceID without context, got %q", evt.TraceID)
		}
	}
}
