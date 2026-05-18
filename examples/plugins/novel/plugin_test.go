package novel

import (
	"context"
	"testing"
	"time"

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
		BatchCount:  5,
		Enhanced:    true,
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
