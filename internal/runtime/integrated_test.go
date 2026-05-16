package runtime_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/health"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/quality"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

// === Test Plugins ===

type simplePlugin struct {
	name string
	def  fsm.Definition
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
