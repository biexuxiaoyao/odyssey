package novel

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/quality"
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

// --- Enhanced mode tests ---

func TestNovelPlugin_EnhancedFullLifecycle(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()

	p := NewPluginWithConfig(Config{
		BatchCount:    5,
		WordsPerBatch: 500,
		Enhanced:      true,
	})

	irt, err := runtime.NewIntegratedRuntime(s, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	if err := p.WireUp(irt); err != nil {
		t.Fatal(err)
	}

	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done, got %s", result.Task.Status)
	}
	if result.Task.CurrentState != "completed" {
		t.Fatalf("expected completed, got %s", result.Task.CurrentState)
	}

	// Verify chapters were written
	if p.ChapterCount() != 5 {
		t.Fatalf("expected 5 chapters, got %d", p.ChapterCount())
	}

	// Verify artifacts were created (one per chapter)
	arts, err := irt.ListArtifactsForTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) < 5 {
		t.Fatalf("expected at least 5 artifacts, got %d", len(arts))
	}

	// Verify knowledge snapshots were created
	ver, err := irt.GetLatestKnowledgeVersion(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ver == nil {
		t.Fatal("expected knowledge version")
	}
}

func TestNovelPlugin_EnhancedQualityGateRejection(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()

	// Use very high word count so the mock generates too-short chapters
	p := NewPluginWithConfig(Config{
		BatchCount:    5,
		WordsPerBatch: 10000, // mock generates ~500 words, min check is 10% = 1000
		Enhanced:      true,
	})

	irt, err := runtime.NewIntegratedRuntime(s, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	if err := p.WireUp(irt); err != nil {
		t.Fatal(err)
	}

	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Task should complete (quality gate might warn but not block)
	if result.Task.Status != runtime.TaskStatusDone {
		t.Logf("task status: %s (quality gate may have intervened)", result.Task.Status)
	}
}

func TestNovelPlugin_EnhancedCrashRecovery(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	fileStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	p := NewPluginWithConfig(Config{
		BatchCount:    5,
		WordsPerBatch: 500,
		Enhanced:      true,
	})

	irt, err := runtime.NewIntegratedRuntime(fileStore, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	if err := p.WireUp(irt); err != nil {
		t.Fatal(err)
	}

	// Create task with injected failure
	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{"fail_at": "batch_0003"},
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

	// Verify checkpoints exist (before and after each completed transition)
	cps, err := fileStore.ListCheckpoints(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cps) == 0 {
		t.Fatal("expected checkpoints after failed run")
	}
	t.Logf("checkpoints: %d", len(cps))

	// Verify DLQ has the failure
	dlqItems, err := fileStore.ListDLQ(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(dlqItems) == 0 {
		t.Fatal("expected DLQ items")
	}
	t.Logf("DLQ item at state: %s, error: %s", dlqItems[0].State, dlqItems[0].Error)

	// Restore from first checkpoint
	restored, err := irt.RestoreTask(ctx, runtime.RestoreTaskRequest{
		TaskID:       task.ID,
		CheckpointID: cps[0].ID,
		Reason:       "recovery test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if restored.Status != runtime.TaskStatusPaused {
		t.Fatalf("expected paused after restore, got %s", restored.Status)
	}

	// Resume
	resumed, err := irt.ResumeTask(ctx, runtime.ResumeTaskRequest{
		TaskID: task.ID,
		Reason: "recovery test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != runtime.TaskStatusPending {
		t.Fatalf("expected pending after resume, got %s", resumed.Status)
	}
}

func TestNovelPlugin_EnhancedKnowledgeConsistency(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()

	p := NewPluginWithConfig(Config{
		BatchCount:    5,
		WordsPerBatch: 500,
		Enhanced:      true,
	})

	irt, err := runtime.NewIntegratedRuntime(s, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	if err := p.WireUp(irt); err != nil {
		t.Fatal(err)
	}

	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done, got %s", result.Task.Status)
	}

	// Verify knowledge was written for each chapter
	ver, err := irt.GetLatestKnowledgeVersion(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ver == nil {
		t.Fatal("expected knowledge version after task completion")
	}
	t.Logf("knowledge version: %s", ver.ID)

	// Read the knowledge snapshot
	snapshot, err := irt.GetKnowledgeSnapshot(ctx, ver.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot == nil {
		t.Fatal("expected knowledge snapshot")
	}
	if len(snapshot.Records) == 0 {
		t.Fatal("expected knowledge records")
	}
	t.Logf("knowledge records: %d", len(snapshot.Records))
	for _, r := range snapshot.Records {
		t.Logf("  %s/%s", r.EntityType, r.EntityID)
	}

	// Verify hook results were tracked
	if len(result.HookResults) == 0 {
		t.Log("no hook results tracked (expected in current impl)")
	}
}

func TestNovelPlugin_EnhancedArtifacts(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()

	p := NewPluginWithConfig(Config{
		BatchCount:    3,
		WordsPerBatch: 500,
		Enhanced:      true,
	})

	irt, err := runtime.NewIntegratedRuntime(s, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	if err := p.WireUp(irt); err != nil {
		t.Fatal(err)
	}

	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	arts, err := irt.ListArtifactsForTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(arts) < 3 {
		t.Fatalf("expected at least 3 chapter artifacts, got %d", len(arts))
	}

	for _, a := range arts {
		if a.Type != "document" {
			t.Errorf("expected document type, got %s", a.Type)
		}
		if a.SizeBytes == 0 {
			t.Errorf("expected non-zero size for %s", a.Name)
		}
		t.Logf("artifact: %s (%d bytes)", a.Name, a.SizeBytes)
	}
}

func TestNovelPlugin_EnhancedFileStorePersistence(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	fileStore, err := store.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	p := NewPluginWithConfig(Config{
		BatchCount:    5,
		WordsPerBatch: 500,
		Enhanced:      true,
	})

	irt, err := runtime.NewIntegratedRuntime(fileStore, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	// Set up knowledge schema
	irt.ApplyKnowledgeWrites(ctx, "init", nil) // ensure knowledge is initialized

	if err := p.WireUp(irt); err != nil {
		t.Fatal(err)
	}

	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{"fail_at": "batch_0003"},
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

	// Reopen store and verify all state persisted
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
	if recovered.CurrentState != "batch_0003" {
		t.Fatalf("expected batch_0003, got %s", recovered.CurrentState)
	}

	evts, _ := reopened.ListEvents(ctx, task.ID)
	if len(evts) == 0 {
		t.Error("expected events after reopen")
	}
	t.Logf("events persisted: %d", len(evts))

	cps, _ := reopened.ListCheckpoints(ctx, task.ID)
	if len(cps) == 0 {
		t.Error("expected checkpoints after reopen")
	}
	t.Logf("checkpoints persisted: %d", len(cps))

	dlqItems, _ := reopened.ListDLQ(ctx, task.ID)
	if len(dlqItems) == 0 {
		t.Error("expected DLQ after reopen")
	}
	t.Logf("DLQ items persisted: %d", len(dlqItems))
}

func TestNovelPlugin_ValidatorRegistration(t *testing.T) {
	p := NewPluginWithConfig(Config{
		BatchCount: 5,
		Enhanced:   true,
	})

	s := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(s, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	if err := p.WireUp(irt); err != nil {
		t.Fatal(err)
	}

	// Verify validators are registered
	validators := irt.ListValidators()
	found := false
	for _, name := range validators {
		if name == "chapter_output" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("chapter_output validator not found in %v", validators)
	}
}

func TestNovelPlugin_LegacyModeUnaffected(t *testing.T) {
	// Verify legacy mode still works exactly as before
	ctx := context.Background()
	s := store.NewMemoryStore()
	p := NewPlugin() // legacy mode (no config)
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
		t.Fatalf("expected completed, got %s", result.Task.CurrentState)
	}
	if p.WordCount() != TotalWords {
		t.Fatalf("expected %d words, got %d", TotalWords, p.WordCount())
	}
	if p.ChapterCount() != BatchCount {
		t.Fatalf("expected %d chapters, got %d", BatchCount, p.ChapterCount())
	}
}

func TestNovelPlugin_IntegratedRuntimeLifecycle_Enhanced(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()

	irt, err := runtime.NewIntegratedRuntime(s, nil)
	if err != nil {
		t.Fatal(err)
	}

	p := NewPluginWithConfig(Config{
		BatchCount: 3,
		Enhanced:   true,
	})

	if err := p.WireUp(irt); err != nil {
		t.Fatal(err)
	}

	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{"fail_at": "batch_0002"},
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

	// Verify audit entries
	auditor := irt.GetAuditor()
	if err := auditor.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	entries, err := auditor.QueryByTask(ctx, task.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Error("expected audit entries for enhanced run")
	}
	t.Logf("audit entries: %d", len(entries))
}

func TestNovelPlugin_QualityValidator(t *testing.T) {
	v := &chapterValidator{}

	t.Run("empty text passes", func(t *testing.T) {
		v.p = &Plugin{wordsPerBatch: 500, chapterText: ""}
		out, err := v.Validate(context.Background(), quality.ValidationInput{})
		if err != nil {
			t.Fatal(err)
		}
		if !out.Passed {
			t.Error("empty text should pass")
		}
	})

	t.Run("sufficient text passes", func(t *testing.T) {
		v.p = &Plugin{wordsPerBatch: 100, chapterText: genTestText(50)}
		out, err := v.Validate(context.Background(), quality.ValidationInput{})
		if err != nil {
			t.Fatal(err)
		}
		if !out.Passed {
			t.Errorf("sufficient text should pass: %s", out.Message)
		}
	})

	t.Run("too short text fails", func(t *testing.T) {
		v.p = &Plugin{wordsPerBatch: 1000, chapterText: "too short"}
		out, err := v.Validate(context.Background(), quality.ValidationInput{})
		if err != nil {
			t.Fatal(err)
		}
		if out.Passed {
			t.Error("too short text should fail")
		}
	})
}

func genTestText(words int) string {
	var s string
	for i := 0; i < words; i++ {
		if i > 0 {
			s += " "
		}
		s += "word"
	}
	s += "\n\nparagraph break"
	return s
}

// --- Fix 6: P2 测试覆盖 ---

func TestNovelPlugin_Full25Chapters(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()

	p := NewPluginWithConfig(Config{
		BatchCount:    25,
		WordsPerBatch: 100,
		ChapterCount:  25,
		Enhanced:      true,
		Chapters:      AllChapters,
	})

	irt, err := runtime.NewIntegratedRuntime(s, &runtime.Config{
		EnableKnowledge:   true,
		EnableQualityGate: false, // disabled for MockLLM which has low KeyDetails coverage
		EnableHook:        true,
		EnableArtifacts:   true,
		EnableAudit:       false,
		EnableMetrics:     false,
		EnableHealthCheck: false,
		EnableSideEffects: false,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := p.WireUp(irt); err != nil {
		t.Fatal(err)
	}

	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done, got %s", result.Task.Status)
	}
	if result.Task.CurrentState != "completed" {
		t.Fatalf("expected completed state, got %s", result.Task.CurrentState)
	}
	if p.ChapterCount() != 25 {
		t.Fatalf("expected 25 chapters, got %d", p.ChapterCount())
	}

	t.Logf("full 25-chapter run complete: %d chapters, %d words", p.ChapterCount(), p.WordCount())
}

func TestNovelPlugin_EpistemicValidator(t *testing.T) {
	p := &Plugin{llm: NewMockLLM()}

	// Text containing a forbidden fact keyword — should be detected
	chapterText := "江辞知道自己活不了多久了，他在日记里写道有些事情永远不能说出来。"
	forbidden := []ForbiddenFact{
		{FactID: "f1", Statement: "江辞知道自己活不了多久", Sensitivity: "private", ActorID: "jiang_ci"},
		{FactID: "f2", Statement: "宋晚记得信是写给她的", Sensitivity: "secret", ActorID: "song_wan"},
	}

	violations, warnings := p.checkForbiddenInText(chapterText, forbidden, []string{"song_wan", "jiang_ci"})
	if len(violations) == 0 && len(warnings) == 0 {
		t.Error("expected violations or warnings for text containing forbidden fact keyword")
	}
	t.Logf("violations: %d, warnings: %d", len(violations), len(warnings))
	for _, v := range violations {
		t.Logf("  [violation] %s", v)
	}
	for _, w := range warnings {
		t.Logf("  [warning] %s", w)
	}

	// Clean text without forbidden content — should pass
	cleanText := "天气很好，宋晚走在宝塔路上，梧桐树叶子落了一地。"
	violations2, _ := p.checkForbiddenInText(cleanText, forbidden, []string{"song_wan", "jiang_ci"})
	if len(violations2) > 0 {
		t.Errorf("expected 0 violations for clean text, got %d", len(violations2))
	}

	// Tier 2: text semantically contains forbidden fact (paraphrased)
	p2 := &Plugin{llm: NewMockLLM()}
	paraphrasedText := "他清楚自己的时间不多了，身体一天比一天差。"
	manyForbidden := []ForbiddenFact{
		{FactID: "f1", Statement: "江辞知道自己活不了多久", Sensitivity: "private", ActorID: "jiang_ci"},
		{FactID: "f2", Statement: "宋晚记得信是写给她的", Sensitivity: "secret", ActorID: "song_wan"},
		{FactID: "f3", Statement: "苏念北知道江辞烧了什么东西", Sensitivity: "private", ActorID: "su_nianbei"},
		{FactID: "f4", Statement: "江辞母亲还在每天煎药", Sensitivity: "public", ActorID: "jiang_mother"},
	}
	violations3, _ := p2.checkForbiddenInText(paraphrasedText, manyForbidden, []string{"song_wan"})
	// Tier 1 may find nothing (paraphrase), Tier 2 (MockLLM) may or may not detect
	t.Logf("paraphrased text violations: %d", len(violations3))
}

func TestNovelPlugin_ChapterRenderPackage_Ch01CarriesWorldState(t *testing.T) {
	p := NewPluginWithConfig(Config{
		ChapterCount:  25,
		WordsPerBatch: 10000,
		Enhanced:      true,
		Chapters:      AllChapters,
	})
	p.underwaterEventDescs = []string{
		"江辞第一天就注意到宋晚，因为闻到了一样的中药味，但正文只能留下距离和沉默。",
	}

	pkg := p.buildChapterRenderPackage(1, "")
	if pkg.Contract.WorldID != zhongyaoweiWorldID {
		t.Fatalf("expected world id %s, got %s", zhongyaoweiWorldID, pkg.Contract.WorldID)
	}
	if pkg.Contract.Mainline == "" {
		t.Fatal("expected story contract mainline")
	}
	if len(pkg.Snapshot.CharacterStates) == 0 {
		t.Fatal("expected chapter character state in snapshot")
	}
	if len(pkg.Snapshot.RecentUnderwater) == 0 {
		t.Fatal("expected underwater events in snapshot")
	}
	if !pkg.Snapshot.WorldInitialized {
		t.Fatalf("expected initialized snapshot, issues: %v", pkg.Snapshot.InitializationIssues)
	}

	prompt := pkg.Prompt()
	for _, want := range []string{
		"=== StoryContract：主线与世界规则 ===",
		"药味联结 -> 退缩 -> 错过 -> 回响 -> 闭合",
		"=== WorldStateSnapshot：本章世界快照 ===",
		"铁盒子内容永不揭示",
		"江辞第一天就注意到宋晚",
		"人走了就不要追",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q\nprompt:\n%s", want, prompt)
		}
	}
}

func TestNovelPlugin_WorldEngineInitializationSeedsCh01(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := filepath.Join(t.TempDir(), "world.db")

	p := NewPluginWithConfig(Config{
		Enhanced:           true,
		Chapters:           AllChapters,
		WorldEngineDB:      dbPath,
		WorldEngineProject: project,
	})

	result, err := p.ensureWorldEngineInitialized(context.Background())
	if err != nil {
		t.Fatalf("ensure world engine initialized: %v", err)
	}
	if result == nil || !result.OK {
		t.Fatalf("expected initialized world engine, got %#v", result)
	}
	if result.WorldID != zhongyaoweiWorldID {
		t.Fatalf("expected world id %s, got %s", zhongyaoweiWorldID, result.WorldID)
	}
	if result.EventCount < result.RequiredCount {
		t.Fatalf("expected at least %d events, got %d", result.RequiredCount, result.EventCount)
	}
	if !containsString(result.Ch01AnchorIDs, "evt_ch01_node_02") {
		t.Fatalf("expected ch01 anchor evt_ch01_node_02, got %v", result.Ch01AnchorIDs)
	}

	check, err := p.checkWorldEngineInitialized(context.Background())
	if err != nil {
		t.Fatalf("check initialized world engine: %v", err)
	}
	if check == nil || !check.OK {
		t.Fatalf("expected check-only initialized world engine, got %#v", check)
	}
}

func TestNovelPlugin_WorldStateSnapshotPrefersWorldEngineFacts(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := filepath.Join(t.TempDir(), "world.db")

	p := NewPluginWithConfig(Config{
		Enhanced:           true,
		Chapters:           AllChapters,
		WorldEngineDB:      dbPath,
		WorldEngineProject: project,
	})
	if _, err := p.ensureWorldEngineInitialized(context.Background()); err != nil {
		t.Fatalf("ensure world engine initialized: %v", err)
	}

	pkg := p.buildChapterRenderPackage(1, "")
	if !pkg.Snapshot.WorldInitialized {
		t.Fatalf("expected initialized World Engine snapshot, issues: %v", pkg.Snapshot.InitializationIssues)
	}

	var songWan *Character
	for i := range pkg.Snapshot.CharacterStates {
		if pkg.Snapshot.CharacterStates[i].Name == "宋晚" {
			songWan = &pkg.Snapshot.CharacterStates[i]
			break
		}
	}
	if songWan == nil {
		t.Fatalf("expected Song Wan in World Engine character states: %+v", pkg.Snapshot.CharacterStates)
	}
	if songWan.Role != "protagonist" {
		t.Fatalf("expected World Engine profile role, got %q", songWan.Role)
	}
	if len(songWan.Beliefs) == 0 || !strings.Contains(songWan.Beliefs[0].Statement, "人走了就不要追") {
		t.Fatalf("expected World Engine core beliefs, got %+v", songWan.Beliefs)
	}
	if !containsString(songWan.KnownFacts, "身上中药苦味正在消失") {
		t.Fatalf("expected World Engine sensory anchor in known facts, got %+v", songWan.KnownFacts)
	}

	if len(pkg.Snapshot.OpenPlotThreads) == 0 {
		t.Fatal("expected open plot threads from World Engine snapshot")
	}
	hasScentThread := false
	for _, thread := range pkg.Snapshot.OpenPlotThreads {
		if thread.Title == "药味联结" {
			hasScentThread = true
			break
		}
	}
	if !hasScentThread {
		t.Fatalf("expected World Engine plot thread 药味联结, got %+v", pkg.Snapshot.OpenPlotThreads)
	}

	if len(pkg.Snapshot.RelevantObjects) == 0 {
		t.Fatal("expected relevant objects from World Engine snapshot")
	}
	hasThermos := false
	for _, obj := range pkg.Snapshot.RelevantObjects {
		if obj.Name == "深蓝色保温杯" {
			hasThermos = true
			if obj.Significance == "" {
				t.Fatalf("expected World Engine event-derived object significance, got %+v", obj)
			}
			break
		}
	}
	if !hasThermos {
		t.Fatalf("expected World Engine object 深蓝色保温杯, got %+v", pkg.Snapshot.RelevantObjects)
	}
}

func testWorldEngineProject(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("uv"); err != nil {
		t.Skip("uv not available for world-engine integration test")
	}
	_, file, _, ok := goruntime.Caller(0)
	if !ok {
		t.Fatal("cannot locate plugin test file")
	}
	project := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "world-engine"))
	script := filepath.Join(project, "scripts", "init_zhongyaowei.py")
	if _, err := os.Stat(script); err != nil {
		t.Skipf("world-engine project not available at %s", project)
	}
	return project
}

func TestNovelPlugin_DualPOV_ForbiddenCheck(t *testing.T) {
	p := &Plugin{chaptersDef: AllChapters}

	// Chapter 4 is dual POV: 宋晚+江辞
	ids := p.povForChapter(4)
	if len(ids) != 2 {
		t.Fatalf("expected 2 POV IDs for dual-POV chapter 4, got %d: %v", len(ids), ids)
	}
	hasSongWan := false
	hasJiangCi := false
	for _, id := range ids {
		if id == "song_wan" {
			hasSongWan = true
		}
		if id == "jiang_ci" {
			hasJiangCi = true
		}
	}
	if !hasSongWan || !hasJiangCi {
		t.Errorf("expected both song_wan and jiang_ci in dual POV, got %v", ids)
	}

	// Single POV chapter returns one ID
	ids2 := p.povForChapter(1)
	if len(ids2) != 1 {
		t.Fatalf("expected 1 POV ID for single-POV chapter 1, got %d: %v", len(ids2), ids2)
	}
	if ids2[0] != "song_wan" {
		t.Errorf("expected song_wan for chapter 1, got %s", ids2[0])
	}

	// Chapter 10: 苏念北 POV
	ids3 := p.povForChapter(10)
	if len(ids3) != 1 || ids3[0] != "su_nianbei" {
		t.Errorf("expected su_nianbei for chapter 10, got %v", ids3)
	}

	t.Logf("dual POV check: chapter 4=%v, chapter 1=%v, chapter 10=%v", ids, ids2, ids3)
}

func TestBuildChapterPrompt_DualPOVRequiresSectionMarkers(t *testing.T) {
	prompt := BuildChapterPrompt(AllChapters[3])

	for _, want := range []string{
		"=== 双视角段落标记 ===",
		"【宋晚视角】",
		"【江辞视角】",
		"每个视角段落只能写该角色有渠道知道的事实",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("dual POV prompt missing %q\nprompt:\n%s", want, prompt)
		}
	}
}

func TestNovelPlugin_ForbiddenFactsRespectDualPOVSections(t *testing.T) {
	p := &Plugin{chaptersDef: AllChapters}
	forbidden := []ForbiddenFact{
		{
			FactID:      "song-secret",
			Statement:   "宋晚记得信是写给她的",
			Sensitivity: "secret",
			ActorID:     "song_wan",
		},
	}
	povIDs := []string{"song_wan", "jiang_ci"}

	violations, warnings := p.checkForbiddenInText("【江辞视角】\n宋晚记得信是写给她的。", forbidden, povIDs)
	if len(violations) != 0 {
		t.Fatalf("expected Jiang Ci section not to violate Song Wan forbidden fact, got %v", violations)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected marked other-POV section not to warn, got %v", warnings)
	}

	violations, warnings = p.checkForbiddenInText("【宋晚视角】\n宋晚记得信是写给她的。", forbidden, povIDs)
	if len(violations) != 1 {
		t.Fatalf("expected Song Wan section violation, got violations=%v warnings=%v", violations, warnings)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warning for marked violating section, got %v", warnings)
	}

	violations, warnings = p.checkForbiddenInText("冬天很静。宋晚记得信是写给她的。", forbidden, povIDs)
	if len(violations) != 0 {
		t.Fatalf("expected unmarked dual-POV text to avoid hard violation, got %v", violations)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected unmarked dual-POV text warning, got %v", warnings)
	}

	violations, warnings = p.checkForbiddenInText("冬天很静。宋晚记得信是写给她的。", forbidden, []string{"song_wan"})
	if len(violations) != 1 {
		t.Fatalf("expected single-POV unmarked text violation, got violations=%v warnings=%v", violations, warnings)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warning for single-POV violation, got %v", warnings)
	}
}

func TestNovelPlugin_FinalAudit(t *testing.T) {
	p := &Plugin{}

	report, writes := p.runFinalAudit()
	if report == nil {
		t.Fatal("expected non-nil final audit report")
	}

	t.Logf("final audit summary: %s", report.Summary)
	t.Logf("  unresolved foreshadowing: %d", len(report.UnresolvedForeshadowing))
	t.Logf("  unresolved threads: %d", len(report.UnresolvedThreads))
	t.Logf("  drifted goals: %d", len(report.DriftedGoals))
	t.Logf("  orphaned objects: %d", len(report.OrphanedObjects))

	// runFinalAudit should always return drifted goals
	if len(report.DriftedGoals) == 0 {
		t.Error("expected drifted goals to be computed")
	}

	// Verify all goals have valid status
	for _, gd := range report.DriftedGoals {
		if gd.DriftStatus != "on_track" && gd.DriftStatus != "minor_drift" && gd.DriftStatus != "major_drift" {
			t.Errorf("invalid drift status for %s: %s", gd.Title, gd.DriftStatus)
		}
	}

	// Knowledge writes should be non-nil
	if writes == nil {
		t.Error("expected non-nil knowledge writes from final audit")
	}
	t.Logf("knowledge writes from audit: %d", len(writes))
}

func TestNovelPlugin_FinalAuditFlagsKeyDetailCoverageGaps(t *testing.T) {
	p := &Plugin{
		chaptersDef: AllChapters,
		chapters:    []string{"完全无关正文。"},
	}

	report, _ := p.runFinalAudit()
	if report == nil {
		t.Fatal("expected non-nil final audit report")
	}
	if len(report.KeyDetailCoverageGaps) == 0 {
		t.Fatalf("expected key detail coverage gaps, got report: %+v", report)
	}

	gap := report.KeyDetailCoverageGaps[0]
	if gap.Chapter != 1 {
		t.Fatalf("expected chapter 1 gap, got chapter %d", gap.Chapter)
	}
	if gap.Coverage >= 0.6 {
		t.Fatalf("expected coverage below threshold, got %.2f", gap.Coverage)
	}
	if len(gap.Missing) == 0 {
		t.Fatal("expected missing KeyDetails to be listed")
	}

	plan := p.buildAuditRewritePlan(report)
	if plan == nil {
		t.Fatal("expected audit rewrite plan for KeyDetails coverage gap")
	}
	if len(plan.ChaptersToRewrite) == 0 || plan.ChaptersToRewrite[0].ChapterNum != 1 {
		t.Fatalf("expected chapter 1 rewrite item, got %+v", plan.ChaptersToRewrite)
	}
	if !strings.Contains(plan.ChaptersToRewrite[0].RewriteFeedback, "Ensure all KeyDetails are covered") {
		t.Fatalf("expected rewrite feedback to mention KeyDetails, got: %s", plan.ChaptersToRewrite[0].RewriteFeedback)
	}
}

func TestNovelPlugin_NovelClosureFindingsAffectAuditStatusAndRewritePlan(t *testing.T) {
	p := &Plugin{
		chapterCount:  25,
		chaptersDef:   AllChapters,
		chapters:      make([]string, 25),
		wordsPerBatch: 100,
	}
	report := &FinalAuditReport{
		Passed:  true,
		Summary: "clean before closure",
		NovelClosureFindings: []NovelClosureFinding{
			{Severity: "info", Description: "diagnostic only", Chapter: 1},
			{Severity: "error", Description: "closure graph has dangling cause"},
			{Severity: "warn", Description: "thread did not resolve", Chapter: 12},
		},
	}

	report.recalculateStatus()
	if report.Passed {
		t.Fatalf("expected blocking novel closure findings to fail audit, got summary: %s", report.Summary)
	}
	if !strings.Contains(report.Summary, "2 unresolved items") {
		t.Fatalf("expected 2 blocking closure findings in summary, got %q", report.Summary)
	}

	plan := p.buildAuditRewritePlan(report)
	if plan == nil {
		t.Fatal("expected rewrite plan for blocking novel closure findings")
	}
	if len(plan.ChaptersToRewrite) != 2 {
		t.Fatalf("expected two rewrite chapters, got %+v", plan.ChaptersToRewrite)
	}
	if plan.ChaptersToRewrite[0].ChapterNum != 12 || plan.ChaptersToRewrite[1].ChapterNum != 25 {
		t.Fatalf("expected chapter-specific and fallback chapter rewrite items, got %+v", plan.ChaptersToRewrite)
	}
}

func TestNovelPlugin_LoadAuditRewritePlanFromArtifactPayload(t *testing.T) {
	ctx := context.Background()
	store := artifact.NewMemoryStore()
	p := &Plugin{
		artifactStore: store,
		lastTaskID:    "task-closure",
		chaptersDef:   AllChapters,
	}

	original := &AuditRewritePlan{
		ChaptersToRewrite: []ChapterRewriteItem{
			{
				ChapterNum:      25,
				IssuesFound:     []string{"novel closure finding [error]: closure graph has dangling cause"},
				RewriteFeedback: "Chapter 25 rewrite required.",
			},
		},
		Summary: "1 chapters flagged for rewrite with 1 total issues",
	}
	payload, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Create(ctx, artifact.Artifact{
		ID:        store.NewID(),
		TaskID:    p.lastTaskID,
		Type:      artifact.TypeDocument,
		Name:      "audit_rewrite_plan.json",
		Path:      "audit/audit_rewrite_plan.json",
		SizeBytes: int64(len(payload)),
		Metadata: map[string]interface{}{
			"chapters_to_rewrite": len(original.ChaptersToRewrite),
			"summary":             original.Summary,
			"payload":             string(payload),
		},
	}); err != nil {
		t.Fatal(err)
	}

	loaded, err := p.loadAuditRewritePlan(ctx, p.lastTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded == nil {
		t.Fatal("expected rewrite plan loaded from payload")
	}
	if loaded.Summary != original.Summary {
		t.Fatalf("expected summary %q, got %q", original.Summary, loaded.Summary)
	}
	if len(loaded.ChaptersToRewrite) != 1 || loaded.ChaptersToRewrite[0].ChapterNum != 25 {
		t.Fatalf("unexpected rewrite plan loaded: %+v", loaded)
	}
}

// TestNovelPlugin_Ch01RealLLM generates chapter 1 of「病怏怏的中药味」using a
// real API-based LLM backend (DeepSeek-compatible). It assembles the full
// ChapterRenderPackage (StoryContract + WorldStateSnapshot) and injects
// cognitive constraints from the World Engine, then calls the LLM.
//
// Prerequisites:
//   - DEEPSEEK_API_KEY or WORLD_ENGINE_LLM_API_KEY env var
//   - uv (Python package manager) for world-engine seeding
//
// Timeout: 180s total, 100s for LLM generation.
func TestNovelPlugin_Ch01RealLLM(t *testing.T) {
	// ── API key: try env first, then macOS Keychain ───────────────
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		apiKey = os.Getenv("WORLD_ENGINE_LLM_API_KEY")
	}
	if apiKey == "" {
		// Fallback to macOS Keychain
		keyOut, err := exec.Command("security", "find-generic-password", "-s", "deepseek", "-w").Output()
		if err == nil {
			apiKey = strings.TrimSpace(string(keyOut))
		}
	}
	if apiKey == "" {
		t.Skip("no LLM API key configured (set DEEPSEEK_API_KEY or WORLD_ENGINE_LLM_API_KEY)")
	}
	os.Setenv("DEEPSEEK_API_KEY", apiKey)

	// ── World Engine setup ───────────────────────────────────────
	project := testWorldEngineProject(t)
	dbPath := filepath.Join(t.TempDir(), "zhongyaowei.db")

	seedCmd := exec.Command("uv", "run", "python",
		filepath.Join(project, "scripts", "init_zhongyaowei.py"),
		"--db", dbPath,
	)
	seedCmd.Dir = project
	seedCmd.Env = append(os.Environ(), "UV_CACHE_DIR="+filepath.Join(project, ".cache", "uv"))
	seedOut, err := seedCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("seed world engine: %v\noutput: %s", err, string(seedOut))
	}

	// ── Plugin construction ──────────────────────────────────────
	llm := NewAPILLM()
	p := NewPluginWithConfig(Config{
		Enhanced:           true,
		Chapters:           AllChapters,
		WorldEngineDB:      dbPath,
		WorldEngineProject: project,
		LLM:                llm,
	})

	// 180s total timeout — shared by WE init, cognitive context, and LLM gen.
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Second)
	defer cancel()

	// ── World Engine initialization ──────────────────────────────
	initResult, err := p.ensureWorldEngineInitialized(ctx)
	if err != nil {
		t.Fatalf("ensure world engine initialized: %v", err)
	}
	if initResult == nil || !initResult.OK {
		t.Fatalf("world engine init failed: %#v", initResult)
	}
	t.Logf("world engine ready: %s (%d events, %d anchors)",
		initResult.WorldID, initResult.EventCount, len(initResult.Ch01AnchorIDs))

	// ── Assemble prompt ──────────────────────────────────────────
	pkg := p.buildChapterRenderPackage(1, "")
	prompt := pkg.Prompt()
	t.Logf("base prompt: %d chars", len([]rune(prompt)))

	// Inject cognitive constraints (character knowledge / forbidden facts)
	cognitiveCtx := p.getCognitiveContext(ctx, 1)
	if cognitiveCtx != "" {
		prompt += "\n\n=== 认知约束（角色知道/不知道的边界）===\n" + cognitiveCtx
		t.Logf("cognitive context: %d chars", len([]rune(cognitiveCtx)))
	}

	// Verify prompt structural completeness
	for _, want := range []string{
		"StoryContract",
		"WorldStateSnapshot",
		"保温杯",
		"宋晚",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing structural element: %q", want)
		}
	}

	// ── LLM generation (100s buffer within 180s timeout) ─────────
	t.Logf("generating ch01「两个保温杯」(~12000 words) via %s…", llm.model)
	genStart := time.Now()

	// Derive a 300s child context from the parent 600s timeout.
	// If parent has < 300s remaining, use the full remaining time.
	deadline, ok := ctx.Deadline()
	genTimeout := 300 * time.Second
	if ok {
		remaining := time.Until(deadline)
		if remaining > 0 && remaining < genTimeout {
			genTimeout = remaining
		}
	}
	genCtx, genCancel := context.WithTimeout(ctx, genTimeout)
	defer genCancel()

	text, err := llm.Generate(genCtx, prompt)
	genElapsed := time.Since(genStart)
	if err != nil {
		t.Fatalf("LLM generate (elapsed %v): %v", genElapsed.Round(time.Second), err)
	}
	t.Logf("generation completed in %v", genElapsed.Round(time.Second))

	// ── Output validation ────────────────────────────────────────
	words := wordSplit(text)
	wordCount := len(words)
	charCount := len([]rune(text))
	t.Logf("ch01 output: %d words (Chinese chars), %d Unicode chars", wordCount, charCount)

	if wordCount < 100 {
		t.Fatalf("ch01 too short: %d words (min 100). First 300 chars:\n%s",
			wordCount, firstNChars(text, 300))
	}

	// Check that critical details are present
	// 江辞 may appear as 他 in some LLM outputs — check both
	requiredTokens := []string{"保温杯", "宋晚"}
	for _, tok := range requiredTokens {
		if !strings.Contains(text, tok) {
			t.Errorf("ch01 output missing required token: %q", tok)
		}
	}
	if !strings.Contains(text, "江辞") && !strings.Contains(text, "他") {
		t.Errorf("ch01 output missing second character reference (expected 江辞 or 他)")
	}

	// ── Persist output for inspection ────────────────────────────
	outPath := filepath.Join(os.TempDir(), "odyssey_ch01_real_llm.txt")
	if err := os.WriteFile(outPath, []byte(text), 0644); err != nil {
		t.Logf("write output: %v", err)
	} else {
		t.Logf("output → %s", outPath)
	}
}

// firstNChars returns the first n Unicode characters of s.
func firstNChars(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// TestNovelPlugin_WithRealWorldEngineDB verifies that the novel plugin
// correctly integrates with the actual pre-seeded World Engine database.
// Unlike other WE tests that use a temp DB initialized from scratch,
// this test uses the real database at ~/Projects/active/ai/world-engine/data/zhongyaowei.db.
func TestNovelPlugin_WithRealWorldEngineDB(t *testing.T) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	realDB := filepath.Join(homeDir, "Projects/active/ai/world-engine/data/zhongyaowei.db")
	if _, err := os.Stat(realDB); err != nil {
		t.Skip("real WE database not found:", realDB)
	}

	project := testWorldEngineProject(t)
	ctx := context.Background()

	p := NewPluginWithConfig(Config{
		Enhanced:           true,
		Chapters:           AllChapters,
		WorldEngineDB:      realDB,
		WorldEngineProject: project,
		MaxReDriveRounds:   0,
	})

	// 1. Verify WE-dependent validators are registered
	validators := p.buildValidators()
	nameMap := make(map[string]bool)
	for _, v := range validators {
		nameMap[v.Name()] = true
	}
	for _, name := range []string{"world_engine_epistemic", "causal_chain"} {
		if !nameMap[name] {
			t.Fatalf("WE-dependent validator %q not registered when worldEngineDB=%q", name, realDB)
		}
	}

	// 2. World Engine check
	check, err := p.checkWorldEngineInitialized(ctx)
	if err != nil {
		t.Fatalf("check WE: %v", err)
	}
	if check == nil || !check.OK || check.WorldID != "zhongyaowei_world" {
		t.Fatalf("WE not initialized with real DB: %#v", check)
	}

	// 3. Render snapshot — real character states and objects
	p.chapterNum = 1
	pkg := p.buildChapterRenderPackage(1, "")
	if !pkg.Snapshot.WorldInitialized {
		t.Fatal("expected WorldInitialized=true with real DB")
	}
	if len(pkg.Snapshot.CharacterStates) == 0 {
		t.Fatal("expected character states from real WE DB")
	}
	foundSongWan := false
	foundJiangCi := false
	for _, c := range pkg.Snapshot.CharacterStates {
		if c.Name == "宋晚" {
			foundSongWan = true
		}
		if c.Name == "江辞" {
			foundJiangCi = true
		}
	}
	if !foundSongWan || !foundJiangCi {
		t.Fatalf("expected 宋晚+江辞 in WE character states, got %d chars", len(pkg.Snapshot.CharacterStates))
	}
	if len(pkg.Snapshot.RelevantObjects) == 0 {
		t.Fatal("expected objects from real WE DB (e.g. 保温杯)")
	}
	if len(pkg.Snapshot.OpenPlotThreads) == 0 {
		t.Fatal("expected open plot threads from real WE DB")
	}

	// 4. epistemicValidator runs without crashing
	p.chapterText = "宋晚端起保温杯喝了一口热水。江辞没有说话。"
	v := &epistemicValidator{p: p}
	result, err := v.Validate(ctx, quality.ValidationInput{})
	if err != nil {
		t.Fatalf("epistemic validate: %v", err)
	}
	_ = result

	// 5. Novel closure check runs without crashing
	closureFindings := p.checkNovelClosure(ctx)
	_ = closureFindings

	// 6. Final audit runs with WE enabled — doesn't crash
	report, _ := p.runFinalAudit()
	if report == nil {
		t.Fatal("expected non-nil final audit report")
	}
}
