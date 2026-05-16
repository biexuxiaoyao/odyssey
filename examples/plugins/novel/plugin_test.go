package novel

import (
	"context"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

func TestNovelPlugin_FullLifecycle(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()
	p := NewPlugin()
	rt := runtime.New(s)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{},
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
	if result.Task.CurrentState != "completed" {
		t.Fatalf("expected completed state, got %s", result.Task.CurrentState)
	}
	if p.WordCount() != TotalWords {
		t.Fatalf("expected %d words, got %d", TotalWords, p.WordCount())
	}
	if p.ChapterCount() != BatchCount {
		t.Fatalf("expected %d chapters, got %d", BatchCount, p.ChapterCount())
	}

	evts, _ := s.ListEvents(ctx, task.ID)
	if len(evts) < BatchCount {
		t.Fatalf("expected at least %d events, got %d", BatchCount, len(evts))
	}
}

func TestNovelPlugin_FailureAndDLQ(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()
	p := NewPlugin()
	rt := runtime.New(s)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{"fail_at": "batch_0003"},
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
	if len(result.DLQItems) == 0 {
		t.Fatal("expected DLQ item after failure")
	}

	dlqItem := result.DLQItems[0]
	if dlqItem.State != "batch_0003" {
		t.Fatalf("expected DLQ at batch_0003, got %s", dlqItem.State)
	}
}

func TestNovelPlugin_RestoreAndResume(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()
	p := NewPlugin()
	rt := runtime.New(s)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{"fail_at": "batch_0005"},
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

	cps, err := s.ListCheckpoints(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cps) == 0 {
		t.Fatal("expected checkpoints")
	}

	restored, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: cps[0].ID,
		Reason:       "restore from checkpoint",
	})
	if err != nil {
		t.Fatal(err)
	}
	if restored.Status != runtime.TaskStatusPaused {
		t.Fatalf("expected paused after restore, got %s", restored.Status)
	}

	resumed, err := rt.ResumeTask(ctx, runtime.ResumeTaskRequest{
		TaskID: task.ID,
		Reason: "testing resume",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != runtime.TaskStatusPending {
		t.Fatalf("expected pending after resume, got %s", resumed.Status)
	}
}

func TestNovelPlugin_CheckpointRestore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	fileStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPlugin()
	rt := runtime.New(fileStore)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{"fail_at": "batch_0002"},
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

	checkpoints, err := fileStore.ListCheckpoints(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(checkpoints) == 0 {
		t.Fatal("expected at least one checkpoint")
	}

	restored, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: checkpoints[0].ID,
		Reason:       "restore from checkpoint",
	})
	if err != nil {
		t.Fatal(err)
	}
	if restored.Status != runtime.TaskStatusPaused {
		t.Fatalf("expected paused after restore, got %s", restored.Status)
	}
}

func TestNovelPlugin_EventConsistency(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()
	p := NewPlugin()
	rt := runtime.New(s)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = rt.RunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	evts, _ := s.ListEvents(ctx, task.ID)

	seen := make(map[events.Type]int)
	for _, e := range evts {
		seen[e.Type]++
	}

	if seen[events.TaskCreated] != 1 {
		t.Errorf("expected 1 task.created, got %d", seen[events.TaskCreated])
	}
	if seen[events.TaskStarted] != 1 {
		t.Errorf("expected 1 task.started, got %d", seen[events.TaskStarted])
	}
	if seen[events.TaskCompleted] != 1 {
		t.Errorf("expected 1 task.completed, got %d", seen[events.TaskCompleted])
	}
	if seen[events.StateTransitioned] < BatchCount {
		t.Errorf("expected at least %d state.transitioned, got %d", BatchCount, seen[events.StateTransitioned])
	}
}

func TestNovelPlugin_IntegratedRuntimeLifecycle(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()

	irt, err := runtime.NewIntegratedRuntime(s, nil)
	if err != nil {
		t.Fatal(err)
	}

	p := NewPlugin()
	plugins.Register(p)

	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{"fail_at": "batch_0005"},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if result.Task.Status != runtime.TaskStatusFailed {
		t.Fatalf("expected failed, got %s", result.Task.Status)
	}

	auditor := irt.GetAuditor()
	if err := auditor.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	entries, err := auditor.QueryByTask(ctx, task.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Error("expected audit entries for integrated run")
	}

	hasTaskStart := false
	for _, e := range entries {
		if e.Action == audit.ActionTaskStart {
			hasTaskStart = true
			break
		}
	}
	if !hasTaskStart {
		t.Error("expected audit entry with action task.start")
	}
}

func TestNovelPlugin_FileStorePersistence(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	fileStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPlugin()
	rt := runtime.New(fileStore)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{"fail_at": "batch_0010"},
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

	reopened, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	recovered, err := reopened.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if recovered.Status != runtime.TaskStatusFailed {
		t.Fatalf("expected failed after reopen, got %s", recovered.Status)
	}
	if recovered.CurrentState != "batch_0010" {
		t.Fatalf("expected batch_0010 state, got %s", recovered.CurrentState)
	}

	evts, err := reopened.ListEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(evts) == 0 {
		t.Error("expected events after store reopen")
	}

	cps, err := reopened.ListCheckpoints(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cps) == 0 {
		t.Error("expected checkpoints after store reopen")
	}

	dlqItems, err := reopened.ListDLQ(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(dlqItems) == 0 {
		t.Error("expected DLQ items after store reopen")
	}
}

func TestNovelPlugin_ConcurrentRunsBlocked(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()
	p := NewPlugin()
	rt := runtime.New(s)

	task, err := rt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = rt.RunTask(ctx, task.ID)
	}()

	time.Sleep(10 * time.Millisecond)

	_, err = rt.RunTask(ctx, task.ID)
	if err == nil {
		t.Error("expected error for concurrent run")
	}

	<-done
}
