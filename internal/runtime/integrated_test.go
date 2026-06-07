package runtime_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/health"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/quality"
	"github.com/odyssey-ai/odyssey/internal/review"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
	"github.com/odyssey-ai/odyssey/internal/workflow"
)

// === Test Plugins ===

type simplePlugin struct {
	name string
	def  fsm.Definition
}

type failingContextPlugin struct {
	simplePlugin
}

func newSimplePlugin() *simplePlugin {
	return &simplePlugin{
		name: "test.simple",
		def: fsm.Definition{
			InitialState: "created",
			States:       []string{"created", "running", "done"},
			Transitions: []fsm.Transition{
				{From: "created", To: "running", Trigger: "start"},
				{From: "running", To: "done", Trigger: "complete"},
			},
			Version: "1.0.0",
		},
	}
}

func (p *simplePlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: p.name, Name: p.name, Version: "1.0.0"}
}

func (p *simplePlugin) Definition() fsm.Definition {
	return p.def
}

func (p *simplePlugin) Execute(ctx context.Context, ec plugins.ExecutionContext) error {
	return nil // Immediate completion
}

func newFailingContextPlugin() *failingContextPlugin {
	return &failingContextPlugin{
		simplePlugin: simplePlugin{
			name: "test.failing-context",
			def: fsm.Definition{
				InitialState: "created",
				States:       []string{"created", "running"},
				Transitions: []fsm.Transition{
					{From: "created", To: "running", Trigger: "start"},
				},
				Version: "1.0.0",
			},
		},
	}
}

func (p *failingContextPlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: p.name, Name: p.name, Version: "1.0.0"}
}

func (p *failingContextPlugin) Definition() fsm.Definition {
	return p.def
}

func (p *failingContextPlugin) Execute(ctx context.Context, ec plugins.ExecutionContext) error {
	ec.TaskContext["failed_after_write"] = true
	ec.TaskContext["failure_note"] = "plugin exploded after writing context"
	return fmt.Errorf("plugin exploded")
}

// === BLOCK-3: IntegratedRuntime Tests ===

// TestIntegratedRuntime_Creation verifies runtime creation with default config
func TestIntegratedRuntime_Creation(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, nil)
	if err != nil {
		t.Fatal(err)
	}
	if irt == nil {
		t.Fatal("expected non-nil runtime")
	}
}

// TestIntegratedRuntime_DisableAllFeatures verifies runtime with all features disabled
func TestIntegratedRuntime_DisableAllFeatures(t *testing.T) {
	mem := store.NewMemoryStore()
	config := &runtime.Config{
		EnableKnowledge:   false,
		EnableGuard:       false,
		EnableHook:        false,
		EnableQualityGate: false,
		EnableMetrics:     false,
		EnableAudit:       false,
		EnableHealthCheck: false,
		EnableSideEffects: false,
	}
	irt, err := runtime.NewIntegratedRuntime(mem, config)
	if err != nil {
		t.Fatal(err)
	}
	if irt == nil {
		t.Fatal("expected non-nil runtime")
	}
}

// TestIntegratedRuntime_GuardBlocksTransition verifies guard blocks invalid transition
func TestIntegratedRuntime_GuardBlocksTransition(t *testing.T) {
	mem := store.NewMemoryStore()
	config := runtime.DefaultConfig()
	irt, err := runtime.NewIntegratedRuntime(mem, config)
	if err != nil {
		t.Fatal(err)
	}

	// Register a guard that blocks transition
	err = irt.RegisterGuard(fsm.GuardCondition{
		Name: "block-all",
		Evaluate: func(ctx context.Context, input fsm.GuardInput) (bool, error) {
			return false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	transition := fsm.Transition{
		From:       "created",
		To:         "running",
		Trigger:    "start",
		GuardNames: []string{"block-all"},
	}

	task := runtime.Task{ID: "task-1", CurrentState: "created"}
	result := irt.ExecuteGuardedTransition(context.Background(), task, newSimplePlugin(), transition, map[string]interface{}{})

	if result.Success {
		t.Fatal("expected guard to block transition")
	}
	if result.GuardResult.Allowed {
		t.Fatal("expected guard result not allowed")
	}
}

// TestIntegratedRuntime_GuardAllowsTransition verifies guard allows valid transition
func TestIntegratedRuntime_GuardAllowsTransition(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	err = irt.RegisterGuard(fsm.GuardCondition{
		Name:     "allow-all",
		Evaluate: fsm.AlwaysAllow,
	})
	if err != nil {
		t.Fatal(err)
	}

	transition := fsm.Transition{
		From:       "created",
		To:         "running",
		Trigger:    "start",
		GuardNames: []string{"allow-all"},
	}

	task := runtime.Task{ID: "task-1", CurrentState: "created"}
	result := irt.ExecuteGuardedTransition(context.Background(), task, newSimplePlugin(), transition, map[string]interface{}{})

	if !result.Success {
		t.Fatalf("expected success, got error: %v", result.Error)
	}
}

// TestIntegratedRuntime_HookChainExecution verifies hook chain execution
func TestIntegratedRuntime_HookChainExecution(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	var executionOrder []string

	irt.RegisterExitHook("created", fsm.Hook{
		Name: "exit-created",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			executionOrder = append(executionOrder, "exit-created")
			return fsm.HookOutput{Success: true}, nil
		},
	})

	irt.RegisterEnterHook("running", fsm.Hook{
		Name: "enter-running",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			executionOrder = append(executionOrder, "enter-running")
			return fsm.HookOutput{Success: true}, nil
		},
	})

	transition := fsm.Transition{From: "created", To: "running", Trigger: "start"}
	task := runtime.Task{ID: "task-1", CurrentState: "created"}
	result := irt.ExecuteGuardedTransition(context.Background(), task, newSimplePlugin(), transition, map[string]interface{}{})

	if !result.Success {
		t.Fatalf("expected success, got error: %v", result.Error)
	}
	if len(executionOrder) != 2 {
		t.Fatalf("expected 2 hooks, got %d: %v", len(executionOrder), executionOrder)
	}
	if executionOrder[0] != "exit-created" {
		t.Fatalf("expected exit first, got %s", executionOrder[0])
	}
	if executionOrder[1] != "enter-running" {
		t.Fatalf("expected enter second, got %s", executionOrder[1])
	}
}

// TestIntegratedRuntime_HookFailureBlocksTransition verifies hook failure blocks transition
func TestIntegratedRuntime_HookFailureBlocksTransition(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	irt.RegisterEnterHook("running", fsm.Hook{
		Name: "fail-hook",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{Success: false}, fmt.Errorf("hook failed")
		},
	})

	transition := fsm.Transition{From: "created", To: "running", Trigger: "start"}
	task := runtime.Task{ID: "task-1", CurrentState: "created"}
	result := irt.ExecuteGuardedTransition(context.Background(), task, newSimplePlugin(), transition, map[string]interface{}{})

	if result.Success {
		t.Fatal("expected failure")
	}
	if result.FailedHook != "fail-hook" {
		t.Fatalf("expected failed hook fail-hook, got %s", result.FailedHook)
	}
}

// TestIntegratedRuntime_HookContextMutation verifies hooks can modify context
func TestIntegratedRuntime_HookContextMutation(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	irt.RegisterEnterHook("running", fsm.Hook{
		Name: "add-context",
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{
				Success: true,
				NewTaskContext: map[string]interface{}{
					"worker_id":  "worker-1",
					"started_at": time.Now().UTC().String(),
				},
			}, nil
		},
	})

	transition := fsm.Transition{From: "created", To: "running", Trigger: "start"}
	taskCtx := map[string]interface{}{}
	task := runtime.Task{ID: "task-1", CurrentState: "created"}
	result := irt.ExecuteGuardedTransition(context.Background(), task, newSimplePlugin(), transition, taskCtx)

	if !result.Success {
		t.Fatalf("expected success, got error: %v", result.Error)
	}
	if taskCtx["worker_id"] != "worker-1" {
		t.Fatal("expected context mutation")
	}
}

// TestIntegratedRuntime_QualityGateBlocks verifies quality gate blocks transition
func TestIntegratedRuntime_QualityGateBlocks(t *testing.T) {
	mem := store.NewMemoryStore()
	config := runtime.DefaultConfig()
	irt, err := runtime.NewIntegratedRuntime(mem, config)
	if err != nil {
		t.Fatal(err)
	}

	// Register a validator that always fails
	err = irt.RegisterValidator(&failValidator{})
	if err != nil {
		t.Fatal(err)
	}

	transition := fsm.Transition{From: "created", To: "running", Trigger: "start"}
	task := runtime.Task{ID: "task-1", CurrentState: "created"}
	result := irt.ExecuteGuardedTransition(context.Background(), task, newSimplePlugin(), transition, map[string]interface{}{})

	if result.Success {
		t.Fatal("expected quality gate to block transition")
	}
}

// TestIntegratedRuntime_AuditLogCreated verifies audit log is created
func TestIntegratedRuntime_AuditLogCreated(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	err = irt.LogTaskAction(ctx, audit.ActionTaskCreate, "system", "task-1", nil, map[string]interface{}{"status": "pending"})
	if err != nil {
		t.Fatal(err)
	}

	auditor := irt.GetAuditor()
	if err := auditor.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	entries, err := auditor.QueryByTask(ctx, "task-1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 audit entry, got %d", len(entries))
	}
	if entries[0].Action != audit.ActionTaskCreate {
		t.Fatalf("expected task.create, got %s", entries[0].Action)
	}
}

// TestIntegratedRuntime_MetricsRecorded verifies metrics are recorded
func TestIntegratedRuntime_MetricsRecorded(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	irt.RecordStateTransition("created", "running")
	irt.RecordStateTransition("running", "done")
	irt.RecordCheckpointCreated()
	irt.UpdateActiveTasks(5)

	registry := irt.GetRegistry()
	points := registry.Collect()
	if len(points) == 0 {
		t.Fatal("expected metric points")
	}
}

// TestIntegratedRuntime_HealthCheck verifies health check
func TestIntegratedRuntime_HealthCheck(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	healthSvc := irt.GetHealthService()
	report := healthSvc.Check(context.Background())

	if report.Status != health.Healthy {
		t.Fatalf("expected healthy, got %s", report.Status)
	}
}

// TestIntegratedRuntime_SideEffectTracking verifies side effect tracking
func TestIntegratedRuntime_SideEffectTracking(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	req := idempotency.SideEffectRequest{
		Provider:       "test",
		OperationType:  "test.op",
		RequestPayload: []byte(`{"data":"test"}`),
	}

	se, err := irt.RecordSideEffect(ctx, "inv-1", "task-1", req)
	if err != nil {
		t.Fatal(err)
	}
	if se == nil {
		t.Fatal("expected side effect")
	}

	// Duplicate should return same
	se2, err := irt.RecordSideEffect(ctx, "inv-1", "task-1", req)
	if err != nil {
		t.Fatal(err)
	}
	if se2.ID != se.ID {
		t.Fatal("expected same side effect (dedup)")
	}
}

// TestIntegratedRuntime_SideEffectEnvelope verifies envelope dedup
func TestIntegratedRuntime_SideEffectEnvelope(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	req := idempotency.SideEffectRequest{
		Provider:       "test",
		OperationType:  "test.op",
		RequestPayload: []byte(`{"data":"test"}`),
	}

	callCount := 0
	operation := func() ([]byte, string, error) {
		callCount++
		return []byte(`{"result":"ok"}`), "ref-1", nil
	}

	// First call
	_, ref1, err := irt.ExecuteWithSideEffect(ctx, "inv-2", "task-1", req, operation)
	if err != nil {
		t.Fatal(err)
	}
	if callCount != 1 {
		t.Fatalf("expected 1 call, got %d", callCount)
	}
	if ref1 != "ref-1" {
		t.Fatalf("expected ref-1, got %s", ref1)
	}

	// Second call should be deduped
	_, ref2, err := irt.ExecuteWithSideEffect(ctx, "inv-2", "task-1", req, operation)
	if err != nil {
		t.Fatal(err)
	}
	if callCount != 1 {
		t.Fatalf("expected still 1 call (deduped), got %d", callCount)
	}
	if ref2 != ref1 {
		t.Fatalf("expected same ref, got %s vs %s", ref2, ref1)
	}
}

// TestIntegratedRuntime_FullGuardedTransition verifies full transition pipeline
func TestIntegratedRuntime_FullGuardedTransition(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	// Register guard
	irt.RegisterGuard(fsm.GuardCondition{
		Name: "allow", Evaluate: fsm.AlwaysAllow,
	})

	// Register hooks
	irt.RegisterExitHook("created", fsm.Hook{
		Name: "exit", Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{Success: true}, nil
		},
	})
	irt.RegisterEnterHook("running", fsm.Hook{
		Name: "enter", Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return fsm.HookOutput{Success: true}, nil
		},
	})

	// Register validator
	irt.RegisterValidator(&passValidator{})

	// Execute
	transition := fsm.Transition{
		From:       "created",
		To:         "running",
		Trigger:    "start",
		GuardNames: []string{"allow"},
	}
	task := runtime.Task{ID: "task-1", CurrentState: "created"}
	result := irt.ExecuteGuardedTransition(context.Background(), task, newSimplePlugin(), transition, map[string]interface{}{})

	if !result.Success {
		t.Fatalf("expected success, got error: %v", result.Error)
	}
	if result.NewState != "running" {
		t.Fatalf("expected running, got %s", result.NewState)
	}
	if len(result.HookResult.ExecutedHooks) != 2 {
		t.Fatalf("expected 2 hooks, got %d", len(result.HookResult.ExecutedHooks))
	}
}

// TestIntegratedRuntime_FeaturesDisabled verifies disabled features are no-ops
func TestIntegratedRuntime_FeaturesDisabled(t *testing.T) {
	mem := store.NewMemoryStore()
	config := &runtime.Config{
		EnableKnowledge:   false,
		EnableGuard:       false,
		EnableHook:        false,
		EnableQualityGate: false,
		EnableMetrics:     false,
		EnableAudit:       false,
		EnableHealthCheck: false,
		EnableSideEffects: false,
	}
	irt, err := runtime.NewIntegratedRuntime(mem, config)
	if err != nil {
		t.Fatal(err)
	}

	// All these should be no-ops without errors
	ctx := context.Background()
	irt.RecordStateTransition("a", "b")
	irt.RecordCheckpointCreated()
	irt.UpdateActiveTasks(1)
	irt.LogTaskAction(ctx, audit.ActionTaskCreate, "system", "task-1", nil, nil)
	irt.LogTaskFailure(ctx, audit.ActionTaskStart, "system", "task-1", "error")

	// Knowledge should return nil
	snapshot, err := irt.CreateKnowledgeSnapshot(ctx, "task-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot != nil {
		t.Fatal("expected nil when knowledge disabled")
	}

	// Side effects should passthrough
	req := idempotency.SideEffectRequest{
		Provider:       "test",
		OperationType:  "test.op",
		RequestPayload: []byte(`{}`),
	}
	callCount := 0
	_, _, err = irt.ExecuteWithSideEffect(ctx, "inv-1", "task-1", req, func() ([]byte, string, error) {
		callCount++
		return []byte(`ok`), "ref", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if callCount != 1 {
		t.Fatal("expected 1 call")
	}
}

// === Helper Validators ===

type passValidator struct{}

func (v *passValidator) Name() string { return "pass" }
func (v *passValidator) Validate(ctx context.Context, input quality.ValidationInput) (quality.ValidationOutput, error) {
	return quality.ValidationOutput{Passed: true, Score: 100, Weight: 1.0, Severity: quality.Info}, nil
}

type failValidator struct{}

func (v *failValidator) Name() string { return "fail" }
func (v *failValidator) Validate(ctx context.Context, input quality.ValidationInput) (quality.ValidationOutput, error) {
	return quality.ValidationOutput{Passed: false, Score: 0, Weight: 1.0, Severity: quality.Critical}, nil
}

// ── Round 3 Convergence: Full-Link Integration ──

// workflowPlugin is a test plugin that:
// - mutates durable context
// - lists and creates artifacts
// - requests a review
// demonstrating the full Round 2+3 convergence.
type workflowPlugin struct {
	t *testing.T
}

func (p *workflowPlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: "test.workflow-integration", Name: "WorkflowIntegration", Version: "1.0.0"}
}

func (p *workflowPlugin) Definition() fsm.Definition {
	return fsm.Definition{
		InitialState: "created",
		States:       []string{"created", "running", "done"},
		Transitions: []fsm.Transition{
			{From: "created", To: "running", Trigger: "start"},
			{From: "running", To: "done", Trigger: "complete"},
		},
		Version: "1.0.0",
	}
}

func (p *workflowPlugin) Execute(ctx context.Context, ec plugins.ExecutionContext) error {
	// 1. Mutate context — these must survive checkpoint/restore.
	ec.TaskContext["chapter_title"] = "The Cyclops"
	ec.TaskContext["chapter_number"] = 9

	// 2. When in running state, create an artifact and request a review.
	if ec.State == "running" {
		// List existing artifacts (proves ArtifactClient is wired).
		existing, err := ec.Artifacts.ListByTask(ctx, ec.TaskID)
		if err != nil {
			return err
		}

		// List existing reviews (proves ReviewClient is wired).
		_, err = ec.Reviews.ListByTask(ctx, ec.TaskID)
		if err != nil {
			return err
		}

		ec.TaskContext["artifact_count"] = len(existing)
		ec.TaskContext["review_available"] = true
	}

	// 3. Record completion in the last transition.
	// Note: "done" is a terminal state (no outgoing transitions),
	// so executePlugin never fires with ec.State="done".
	// Set completion marker here instead.
	ec.TaskContext["completed"] = true

	return nil
}

// cliStyleTaskReader implements the workflow.TaskStatusReader interface
// using a runtime.Store. This mirrors what cmd/odysseyctl does.
type cliStyleTaskReader struct {
	store runtime.Store
}

func (r *cliStyleTaskReader) GetTaskStatus(_ context.Context, taskID string) (runtime.TaskStatus, error) {
	task, err := r.store.GetTask(context.Background(), taskID)
	if err != nil {
		return "", err
	}
	return task.Status, nil
}

func (r *cliStyleTaskReader) GetTaskInfo(_ context.Context, taskID string) (workflow.TaskInfo, error) {
	task, err := r.store.GetTask(context.Background(), taskID)
	if err != nil {
		return workflow.TaskInfo{}, err
	}
	return workflow.TaskInfo{
		Status:    task.Status,
		UpdatedAt: task.UpdatedAt,
	}, nil
}

// cliStyleReviewReader implements the workflow.ReviewStatusReader interface.
type cliStyleReviewReader struct {
	store review.Store
}

func (r *cliStyleReviewReader) LatestReviewStatus(_ context.Context, taskID string) (string, *time.Time, string, string, error) {
	revs, err := r.store.ListByTask(context.Background(), taskID)
	if err != nil {
		return "", nil, "", "", err
	}
	if len(revs) == 0 {
		return "", nil, "", "", nil
	}
	latest := revs[len(revs)-1]
	return string(latest.Status), latest.ResolvedAt, latest.Scope.ArtifactHash, latest.Scope.KnowledgeVersionID, nil
}

// TestFullLinkIntegration_EndToEnd exercises the complete integration:
//   - IntegratedRuntime creates and runs a task through IntegratedRunTask
//   - Plugin mutates durable context (Round 3)
//   - Plugin reads artifact/review clients (Round 2)
//   - Checkpoints capture context snapshots (Round 3)
//   - Workflow engine reads task/review status to determine progress (Round 2)
//   - Review gate blocks/unblocks workflow (Round 2)
func TestFullLinkIntegration_EndToEnd(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()

	// Create IntegratedRuntime with all features enabled.
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	_ = irt.GetArtifactStore()

	// Register the integration test plugin.
	wfPlugin := &workflowPlugin{t: t}
	plugins.Register(wfPlugin)

	// Create a task with initial durable context.
	initialCtx := map[string]interface{}{
		"project": "Odyssey",
		"author":  "Homer",
		"version": 1,
	}
	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin:     wfPlugin,
		Input:      map[string]string{"style": "epic"},
		Context:    initialCtx,
		WorkflowID: "wf-full-link-test",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Create an artifact for this task to prove the ArtifactClient is wired.
	artStore := irt.GetArtifactStore()
	if artStore == nil {
		t.Fatal("expected non-nil artifact store")
	}
	preArt := artifact.Artifact{
		ID:     "art-pre-existing",
		TaskID: task.ID,
		Type:   "source",
		Name:   "prelude.txt",
	}
	if err := artStore.Create(ctx, preArt); err != nil {
		t.Fatal(err)
	}
	// Run through IntegratedRunTask (full L1 pipeline).
	result, err := irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected done, got %s", result.Task.Status)
	}

	// === Verify: Durable TaskContext ===

	// 1. Initial context values survive.
	persisted := result.Task.Context
	if persisted["project"] != "Odyssey" {
		t.Fatalf("expected project=Odyssey, got %v", persisted["project"])
	}
	if persisted["author"] != "Homer" {
		t.Fatalf("expected author=Homer, got %v", persisted["author"])
	}
	if persisted["version"] != 1 {
		t.Fatalf("expected version=1, got %v", persisted["version"])
	}

	// 2. Plugin-mutated context values survive.
	if persisted["chapter_title"] != "The Cyclops" {
		t.Fatalf("expected chapter_title=The Cyclops, got %v", persisted["chapter_title"])
	}
	if persisted["chapter_number"] != 9 {
		t.Fatalf("expected chapter_number=9, got %v", persisted["chapter_number"])
	}
	if persisted["completed"] != true {
		t.Fatalf("expected completed=true, got %v", persisted["completed"])
	}

	// 3. System metadata present.
	if persisted["plugin_id"] == nil {
		t.Fatal("expected plugin_id in durable context")
	}

	// 4. Context from running state transition must show artifact/review wiring.
	if persisted["review_available"] != true {
		t.Fatal("expected review_available=true (ReviewClient was wired)")
	}
	artCount, ok := persisted["artifact_count"]
	if !ok {
		t.Fatal("expected artifact_count in context")
	}
	if artCount != 1 {
		t.Fatalf("expected artifact_count=1 (pre-existing), got %v", artCount)
	}

	// === Verify: Checkpoints contain ContextSnapshot ===
	checkpoints := result.Checkpoints
	if len(checkpoints) == 0 {
		t.Fatal("expected at least one checkpoint")
	}
	foundCtxInCheckpoint := false
	for _, cp := range checkpoints {
		if cp.ContextSnapshot != nil {
			if v, ok := cp.ContextSnapshot["chapter_title"]; ok && v == "The Cyclops" {
				foundCtxInCheckpoint = true
				break
			}
		}
	}
	if !foundCtxInCheckpoint {
		t.Fatal("expected at least one checkpoint to contain plugin-mutated context")
	}

	// === Verify: Workflow Engine Integration ===
	// Set up a fresh workflow to test the review gate integration.
	wfStore := workflow.NewMemoryStore()
	rr := &cliStyleReviewReader{store: irt.GetReviewStore()}
	tr := &cliStyleTaskReader{store: mem}
	wfEngine := workflow.NewEngine(wfStore, tr, rr)

	// Create workflow with our completed task as root.
	wf, err := wfEngine.CreateWorkflow(ctx, workflow.CreateWorkflowRequest{
		TemplateID:  "full-link-test",
		RootTaskIDs: []string{task.ID},
		CreatedBy:   "test",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Create a second task that remains pending, with a review_blocks edge.
	secondTask, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin:  wfPlugin,
		Input:   map[string]string{"stage": "review-me"},
		Context: map[string]interface{}{},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Add edges: task -> secondTask (depends_on), review-node -> secondTask (review_blocks)
	_, err = wfEngine.AddEdge(ctx, wf.ID, workflow.AddEdgeRequest{
		FromTaskID: task.ID,
		ToTaskID:   secondTask.ID,
		Type:       workflow.EdgeDependsOn,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = wfEngine.AddEdge(ctx, wf.ID, workflow.AddEdgeRequest{
		FromTaskID: "review-node",
		ToTaskID:   secondTask.ID,
		Type:       workflow.EdgeReviewBlocks,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Update workflow status — secondTask is pending and review is missing.
	updated, err := wfEngine.UpdateWorkflowStatus(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	// secondTask has a review_blocks edge but no review exists → blocked.
	if updated.Status != workflow.StatusBlocked {
		t.Fatalf("expected workflow blocked (no review for secondTask), got %s", updated.Status)
	}

	// Create and approve a review for secondTask.
	now := time.Now().UTC()
	rev2 := review.Review{
		ID:          "rev-second-task",
		TaskID:      secondTask.ID,
		WorkflowID:  wf.ID,
		Status:      review.StatusApproved,
		RequestedBy: "test",
		Reason:      "approve for full-link",
		ResolvedAt:  &now,
		ResolvedBy:  "reviewer",
	}
	if err := irt.GetReviewStore().Create(ctx, rev2); err != nil {
		t.Fatal(err)
	}

	// After approving, the review gate should unblock, but secondTask is still
	// pending (not done), so the workflow should be pending, not completed.
	updated, err = wfEngine.UpdateWorkflowStatus(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != workflow.StatusPending {
		t.Fatalf("expected workflow pending (review approved, secondTask pending), got %s", updated.Status)
	}

	t.Log("Full-link integration test passed: durable context, checkpoints, artifacts, reviews, workflow gate all verified.")
}

/* ------------------------------------------------------------------ */
// ── Post-gate nil-action severity regression tests ──
//
// When postGateResult.Passed == false and FailureAction == nil:
//   Warn/Info      → advisory continue (haltTask = false)
//   Error/Critical → halt/fail        (haltTask = true)

// warnFailValidator fails with Warn severity and no error.
type warnFailValidator struct{}

func (v *warnFailValidator) Name() string { return "warn-fail" }
func (v *warnFailValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	return quality.ValidationOutput{Passed: false, Score: 0, Weight: 1.0, Severity: quality.Warn}, nil
}

// errorFailValidator fails with Error severity and no error.
type errorFailValidator struct{}

func (v *errorFailValidator) Name() string { return "error-fail" }
func (v *errorFailValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	return quality.ValidationOutput{Passed: false, Score: 0, Weight: 1.0, Severity: quality.Error}, nil
}

// criticalFailValidator fails with Critical severity and no error.
type criticalFailValidator struct{}

func (v *criticalFailValidator) Name() string { return "critical-fail" }
func (v *criticalFailValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	return quality.ValidationOutput{Passed: false, Score: 0, Weight: 1.0, Severity: quality.Critical}, nil
}

// injectPostGateValidator replaces the post_transition gate's validators
// and clears all FailureActions so that the nil-action path is exercised.
func injectPostGateValidator(irt *runtime.IntegratedRuntime, v quality.Validator) error {
	qrt := irt.QualityRuntimeForTest()

	// Clear failure actions from post gate so FailureAction == nil.
	postGate, ok := qrt.GetGate("post_transition")
	if !ok {
		return fmt.Errorf("post_transition gate not found")
	}
	postGate.FailureActions = nil
	postGate.Validators = nil
	if err := qrt.UpsertGate(postGate); err != nil {
		return err
	}

	// Register the validator via quality runtime (no auto-add to gates).
	if err := qrt.RegisterValidator(v); err != nil {
		return err
	}

	// Add validator to post gate only.
	postGate, _ = qrt.GetGate("post_transition")
	postGate.Validators = []string{v.Name()}
	return qrt.UpsertGate(postGate)
}

func TestIntegratedRuntime_QualityRuntime_CanRemoveWarnManualReview(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	qrt := irt.QualityRuntime()
	if qrt == nil {
		t.Fatal("expected quality runtime")
	}
	postGate, ok := qrt.GetGate("post_transition")
	if !ok {
		t.Fatal("expected post_transition gate")
	}

	foundWarnManualReview := false
	filtered := make([]quality.FailureAction, 0, len(postGate.FailureActions))
	for _, action := range postGate.FailureActions {
		if action.OnSeverity == quality.SeverityWarn && action.Action == quality.ActionManualReview {
			foundWarnManualReview = true
			continue
		}
		filtered = append(filtered, action)
	}
	if !foundWarnManualReview {
		t.Fatal("expected default warn->manual_review action")
	}
	postGate.FailureActions = filtered
	if err := qrt.UpsertGate(postGate); err != nil {
		t.Fatalf("upsert gate: %v", err)
	}

	updated, ok := qrt.GetGate("post_transition")
	if !ok {
		t.Fatal("expected updated post_transition gate")
	}
	for _, action := range updated.FailureActions {
		if action.OnSeverity == quality.SeverityWarn && action.Action == quality.ActionManualReview {
			t.Fatal("warn->manual_review should have been removed")
		}
	}
}

func TestIntegratedRuntime_QualityRuntime_CanCustomizeNovelGeneratePostGate(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	qrt := irt.QualityRuntime()
	if qrt == nil {
		t.Fatal("expected quality runtime")
	}

	postGate, ok := qrt.GetGate("post_transition")
	if !ok {
		t.Fatal("expected post_transition gate")
	}

	postGate.Thresholds.MinPassRate = 0
	filtered := make([]quality.FailureAction, 0, len(postGate.FailureActions))
	for _, action := range postGate.FailureActions {
		if action.OnSeverity == quality.SeverityWarn && action.Action == quality.ActionManualReview {
			continue
		}
		if action.OnSeverity == quality.SeverityError && action.Action == quality.ActionRetry {
			continue
		}
		filtered = append(filtered, action)
	}
	postGate.FailureActions = filtered
	if err := qrt.UpsertGate(postGate); err != nil {
		t.Fatalf("upsert post gate: %v", err)
	}

	updated, ok := qrt.GetGate("post_transition")
	if !ok {
		t.Fatal("expected updated post_transition gate")
	}
	if updated.Thresholds.MinPassRate != 0 {
		t.Fatalf("expected MinPassRate=0, got %v", updated.Thresholds.MinPassRate)
	}
	for _, action := range updated.FailureActions {
		if action.OnSeverity == quality.SeverityWarn && action.Action == quality.ActionManualReview {
			t.Fatal("warn->manual_review should have been removed")
		}
		if action.OnSeverity == quality.SeverityError && action.Action == quality.ActionRetry {
			t.Fatal("error->retry should have been removed")
		}
	}
}

func TestIntegratedRuntime_QualityRuntime_CanDisableNovelGeneratePreGate(t *testing.T) {
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	qrt := irt.QualityRuntime()
	if qrt == nil {
		t.Fatal("expected quality runtime")
	}

	preGate, ok := qrt.GetGate("pre_transition")
	if !ok {
		t.Fatal("expected pre_transition gate")
	}

	preGate.Validators = nil
	preGate.Thresholds.MinScore = 0
	preGate.Thresholds.MinPassRate = 0
	preGate.Thresholds.CriticalFailureAllowed = true
	if err := qrt.UpsertGate(preGate); err != nil {
		t.Fatalf("upsert pre gate: %v", err)
	}

	updated, ok := qrt.GetGate("pre_transition")
	if !ok {
		t.Fatal("expected updated pre_transition gate")
	}
	if len(updated.Validators) != 0 {
		t.Fatalf("expected no validators on pre gate, got %d", len(updated.Validators))
	}
	if updated.Thresholds.MinScore != 0 {
		t.Fatalf("expected MinScore=0, got %v", updated.Thresholds.MinScore)
	}
	if updated.Thresholds.MinPassRate != 0 {
		t.Fatalf("expected MinPassRate=0, got %v", updated.Thresholds.MinPassRate)
	}
	if !updated.Thresholds.CriticalFailureAllowed {
		t.Fatal("expected CriticalFailureAllowed=true")
	}
}

// TestHighestFailedSeverity validates the helper directly.
func TestHighestFailedSeverity(t *testing.T) {
	tests := []struct {
		name    string
		results []quality.ValidatorResult
		want    quality.ValidationSeverity
	}{
		{
			name: "no failures",
			results: []quality.ValidatorResult{
				{Passed: true, Severity: quality.Info},
				{Passed: true, Severity: quality.Warn},
			},
			want: quality.SeverityInfo,
		},
		{
			name: "single warn failure",
			results: []quality.ValidatorResult{
				{Passed: true, Severity: quality.Info},
				{Passed: false, Severity: quality.Warn},
			},
			want: quality.SeverityWarn,
		},
		{
			name: "single error failure",
			results: []quality.ValidatorResult{
				{Passed: false, Severity: quality.Error},
			},
			want: quality.SeverityError,
		},
		{
			name: "critical overrides warn",
			results: []quality.ValidatorResult{
				{Passed: false, Severity: quality.Warn},
				{Passed: false, Severity: quality.Critical},
			},
			want: quality.SeverityCritical,
		},
		{
			name: "error overrides info",
			results: []quality.ValidatorResult{
				{Passed: false, Severity: quality.Info},
				{Passed: false, Severity: quality.Error},
			},
			want: quality.SeverityError,
		},
		{
			name:    "empty results",
			results: []quality.ValidatorResult{},
			want:    quality.SeverityInfo,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runtime.HighestFailedSeverity(tc.results)
			if got != tc.want {
				t.Errorf("highestFailedSeverity = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestIntegratedRunTask_PostGateNilActionWarnContinue verifies that a
// Warn-severity gate failure with no FailureAction does NOT halt the task.
func TestIntegratedRunTask_PostGateNilActionWarnContinue(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	if err := injectPostGateValidator(irt, &warnFailValidator{}); err != nil {
		t.Fatal(err)
	}

	sp := newSimplePlugin()
	plugins.Register(sp)
	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{Plugin: sp})
	if err != nil {
		t.Fatal(err)
	}

	result, err := irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusDone {
		t.Fatalf("expected TaskStatusDone (Warn advisory continue), got %s", result.Task.Status)
	}
}

// TestIntegratedRunTask_PostGateNilActionErrorFails verifies that an
// Error-severity gate failure with no FailureAction DOES halt the task.
func TestIntegratedRunTask_PostGateNilActionErrorFails(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	if err := injectPostGateValidator(irt, &errorFailValidator{}); err != nil {
		t.Fatal(err)
	}

	sp := newSimplePlugin()
	plugins.Register(sp)
	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{Plugin: sp})
	if err != nil {
		t.Fatal(err)
	}

	result, err := irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusFailed {
		t.Fatalf("expected TaskStatusFailed (Error must halt), got %s", result.Task.Status)
	}
}

// TestIntegratedRunTask_PostGateNilActionCriticalFails verifies that a
// Critical-severity gate failure with no FailureAction DOES halt the task.
func TestIntegratedRunTask_PostGateNilActionCriticalFails(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	irt, err := runtime.NewIntegratedRuntime(mem, runtime.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	if err := injectPostGateValidator(irt, &criticalFailValidator{}); err != nil {
		t.Fatal(err)
	}

	sp := newSimplePlugin()
	plugins.Register(sp)
	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{Plugin: sp})
	if err != nil {
		t.Fatal(err)
	}

	result, err := irt.IntegratedRunTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.Status != runtime.TaskStatusFailed {
		t.Fatalf("expected TaskStatusFailed (Critical must halt), got %s", result.Task.Status)
	}
}

func TestIntegratedRunTask_PersistsContextOnPluginFailure(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	cfg := runtime.DefaultConfig()
	cfg.EnableQualityGate = false

	irt, err := runtime.NewIntegratedRuntime(mem, cfg)
	if err != nil {
		t.Fatal(err)
	}

	p := newFailingContextPlugin()
	plugins.Register(p)
	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{Plugin: p})
	if err != nil {
		t.Fatal(err)
	}

	result, runErr := irt.IntegratedRunTask(ctx, task.ID)
	if runErr != nil {
		t.Fatalf("IntegratedRunTask returned unexpected error: %v", runErr)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.Task.Status != runtime.TaskStatusFailed {
		t.Fatalf("expected failed task, got %s", result.Task.Status)
	}
	if len(result.DLQItems) == 0 {
		t.Fatal("expected DLQ item for plugin failure")
	}

	storedTask, err := mem.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := storedTask.Context["failed_after_write"].(bool); !ok || !got {
		t.Fatalf("expected failed_after_write=true in durable context, got %#v", storedTask.Context["failed_after_write"])
	}
	if got := storedTask.Context["failure_note"]; got != "plugin exploded after writing context" {
		t.Fatalf("unexpected failure_note in durable context: %#v", got)
	}
}
