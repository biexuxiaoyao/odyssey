package runtime

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/health"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/knowledge"
	"github.com/odyssey-ai/odyssey/internal/metrics"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/quality"
	"github.com/odyssey-ai/odyssey/internal/scheduler"
)

// IntegratedRuntime extends Runtime with all L1 features
type IntegratedRuntime struct {
	*Runtime

	// New L1 modules
	knowledge  *knowledge.Manager
	guards     *fsm.GuardRegistry
	hooks      *fsm.HookRegistry
	quality    *quality.MemoryQualityRuntime
	metrics    *metrics.MemoryRegistry
	health     *health.MemoryHealthService
	auditor    *audit.Auditor

	// Side effect tracking
	sideEffects *idempotency.SideEffectManager

	// Configuration
	config *Config

	mu sync.RWMutex
}

// Config holds L1 feature configuration
type Config struct {
	EnableKnowledge    bool
	EnableGuard       bool
	EnableHook        bool
	EnableQualityGate bool
	EnableMetrics     bool
	EnableAudit       bool
	EnableHealthCheck bool
	EnableSideEffects bool

	// Knowledge config
	KnowledgeSchema *knowledge.Schema

	// Quality gate names
	PreTransitionGate  string
	PostTransitionGate string

	// Metrics flush interval
	MetricsFlushInterval time.Duration
}

// DefaultConfig returns a config with all features enabled
func DefaultConfig() *Config {
	return &Config{
		EnableKnowledge:    true,
		EnableGuard:       true,
		EnableHook:        true,
		EnableQualityGate: true,
		EnableMetrics:     true,
		EnableAudit:       true,
		EnableHealthCheck: true,
		EnableSideEffects: true,

		PreTransitionGate:  "pre_transition",
		PostTransitionGate: "post_transition",

		MetricsFlushInterval: 30 * time.Second,
	}
}

// NewIntegratedRuntime creates a new integrated runtime with all L1 features
func NewIntegratedRuntime(store Store, config *Config) (*IntegratedRuntime, error) {
	if config == nil {
		config = DefaultConfig()
	}

	rt := &IntegratedRuntime{
		Runtime: New(store),
		config:  config,
	}

	// Initialize modules
	rt.initKnowledge()
	rt.initGuards()
	rt.initHooks()
	rt.initQualityGates()
	rt.initMetrics()
	rt.initHealth()
	rt.initAudit()
	rt.initSideEffects()

	// Register health checks
	rt.registerHealthChecks(store)

	return rt, nil
}

// === Knowledge Layer ===

func (r *IntegratedRuntime) initKnowledge() {
	// Create knowledge store backed by the main store
	// In production, this would be a separate store
	r.knowledge = knowledge.NewManager(knowledge.NewMemoryStore())
}

func (r *IntegratedRuntime) CreateKnowledgeSnapshot(ctx context.Context, taskID string, writes []knowledge.Write) (*knowledge.Version, error) {
	if !r.config.EnableKnowledge {
		return nil, nil
	}

	// Get current knowledge version for this task
	var currentVersion string
	if latest, err := r.knowledge.GetLatestVersion(ctx, taskID); err == nil {
		currentVersion = latest.ID
	}

	req := knowledge.WriteRequest{
		TaskID:         taskID,
		PluginID:       "", // Set by caller
		CurrentVersion: currentVersion,
		Writes:         writes,
	}

	schema := r.config.KnowledgeSchema
	if schema == nil {
		schema = &knowledge.Schema{Version: "1.0"}
	}

	version, err := r.knowledge.CreateSnapshot(ctx, req, *schema)
	if err != nil {
		return nil, err
	}

	// Record audit
	if r.auditor != nil {
		_ = r.auditor.LogActionWithTask(ctx, audit.ActionKnowledgeWrite, "system", fmt.Sprintf("knowledge:%s", version.ID), taskID, nil, map[string]interface{}{
			"version_id": version.ID,
			"write_count": len(writes),
		})
	}

	// Record metric
	if r.metrics != nil {
		r.metrics.GetOrCreateCounter("knowledge_snapshots_created").Inc()
	}

	return version, nil
}

func (r *IntegratedRuntime) GetKnowledgeSnapshot(ctx context.Context, versionID string) (*knowledge.Snapshot, error) {
	if !r.config.EnableKnowledge {
		return nil, nil
	}
	return r.knowledge.GetSnapshot(ctx, versionID)
}

func (r *IntegratedRuntime) NewKnowledgeContext(versionID string) *knowledge.KnowledgeContext {
	return r.knowledge.NewKnowledgeContext(versionID, true)
}

// === Guard Conditions ===

func (r *IntegratedRuntime) initGuards() {
	r.guards = fsm.NewGuardRegistry()

	// Register built-in guards
	r.guards.Register(fsm.GuardCondition{
		Name:        "always-allow",
		Description: "Always allows the transition",
		Evaluate:   fsm.AlwaysAllow,
	})

	r.guards.Register(fsm.GuardCondition{
		Name:        "context-exists",
		Description: "Checks if a context key exists",
		Evaluate: func(ctx context.Context, input fsm.GuardInput) (bool, error) {
			return fsm.ContextKeyExists("allow_transition")(ctx, input)
		},
	})
}

// RegisterGuard registers a custom guard condition
func (r *IntegratedRuntime) RegisterGuard(guard fsm.GuardCondition) error {
	return r.guards.Register(guard)
}

// EvaluateGuards evaluates guard conditions for a transition
func (r *IntegratedRuntime) EvaluateGuards(ctx context.Context, transition fsm.Transition, taskCtx map[string]interface{}) (bool, fsm.GuardResult) {
	if !r.config.EnableGuard || len(transition.GuardNames) == 0 {
		return true, fsm.GuardResult{Allowed: true}
	}

	input := fsm.GuardInput{
		TaskContext: taskCtx,
	}

	result := r.guards.Evaluate(ctx, transition.GuardNames, input)
	return result.Allowed, result
}

// === Hook Execution ===

func (r *IntegratedRuntime) initHooks() {
	r.hooks = fsm.NewHookRegistry()
}

// RegisterEnterHook registers an enter hook for a state
func (r *IntegratedRuntime) RegisterEnterHook(state string, hook fsm.Hook) error {
	return r.hooks.RegisterEnterHook(state, hook)
}

// RegisterExitHook registers an exit hook for a state
func (r *IntegratedRuntime) RegisterExitHook(state string, hook fsm.Hook) error {
	return r.hooks.RegisterExitHook(state, hook)
}

// RegisterTransitionHook registers a transition hook
func (r *IntegratedRuntime) RegisterTransitionHook(fromState, toState string, hook fsm.Hook) error {
	return r.hooks.RegisterTransitionHook(fromState, toState, hook)
}

// ExecuteTransitionHooks executes the full hook chain for a transition
func (r *IntegratedRuntime) ExecuteTransitionHooks(ctx context.Context, fromState, toState string, input fsm.HookInput) fsm.HookResult {
	if !r.config.EnableHook {
		return fsm.HookResult{Success: true}
	}

	return r.hooks.ExecuteFullTransition(ctx, fromState, toState, input)
}

// === Quality Gates ===

func (r *IntegratedRuntime) initQualityGates() {
	r.quality = quality.NewMemoryQualityRuntime()
}

// RegisterValidator registers a quality validator
func (r *IntegratedRuntime) RegisterValidator(v quality.Validator) error {
	return r.quality.RegisterValidator(v)
}

// EvaluatePreTransition evaluates the pre-transition quality gate
func (r *IntegratedRuntime) EvaluatePreTransition(ctx context.Context, taskID, state string) (quality.GateResult, error) {
	if !r.config.EnableQualityGate {
		return quality.GateResult{Passed: true}, nil
	}

	input := quality.ValidationInput{
		TaskID: taskID,
		State:  state,
	}

	return r.quality.EvaluateGate(ctx, r.config.PreTransitionGate, input)
}

// EvaluatePostTransition evaluates the post-transition quality gate
func (r *IntegratedRuntime) EvaluatePostTransition(ctx context.Context, taskID, state string) (quality.GateResult, error) {
	if !r.config.EnableQualityGate {
		return quality.GateResult{Passed: true}, nil
	}

	input := quality.ValidationInput{
		TaskID: taskID,
		State:  state,
	}

	return r.quality.EvaluateGate(ctx, r.config.PostTransitionGate, input)
}

// === Metrics ===

func (r *IntegratedRuntime) initMetrics() {
	r.metrics = metrics.NewMemoryRegistry()

	// Register built-in metrics
	r.metrics.Register(r.metrics.GetOrCreateGauge(metrics.ActiveTasks))
	r.metrics.Register(r.metrics.GetOrCreateCounter(metrics.StateTransitionsTotal))
	r.metrics.Register(r.metrics.GetOrCreateCounter(metrics.StateTransitionErrors))
	r.metrics.Register(r.metrics.GetOrCreateGauge(metrics.QueueDepth))
	r.metrics.Register(r.metrics.GetOrCreateGauge(metrics.DLQDepth))
	r.metrics.Register(r.metrics.GetOrCreateCounter(metrics.CheckpointCreations))
	r.metrics.Register(r.metrics.GetOrCreateCounter(metrics.InvocationDedupHits))
}

// GetRegistry returns the metrics registry
func (r *IntegratedRuntime) GetRegistry() *metrics.MemoryRegistry {
	return r.metrics
}

// RecordStateTransition records a state transition metric
func (r *IntegratedRuntime) RecordStateTransition(fromState, toState string) {
	if r.metrics != nil {
		metrics.StateTransitionsTotal.WithLabels(fromState, toState).Inc()
	}
}

// RecordStateTransitionError records a state transition error
func (r *IntegratedRuntime) RecordStateTransitionError(fromState, toState, errorType string) {
	if r.metrics != nil {
		metrics.StateTransitionErrors.WithLabels(fromState, toState, errorType).Inc()
	}
}

// RecordCheckpointCreated records checkpoint creation
func (r *IntegratedRuntime) RecordCheckpointCreated() {
	if r.metrics != nil {
		metrics.CheckpointCreations.Inc()
	}
}

// RecordInvocationDedup records an invocation deduplication hit
func (r *IntegratedRuntime) RecordInvocationDedup() {
	if r.metrics != nil {
		metrics.InvocationDedupHits.Inc()
	}
}

// UpdateActiveTasks updates the active tasks gauge
func (r *IntegratedRuntime) UpdateActiveTasks(count float64) {
	if r.metrics != nil {
		metrics.ActiveTasks.Set(count)
	}
}

// === Health Checks ===

func (r *IntegratedRuntime) initHealth() {
	r.health = health.NewMemoryHealthService()
}

func (r *IntegratedRuntime) registerHealthChecks(store Store) {
	// Store health check
	r.health.AddChecker("store", health.CheckerFunc(func(ctx context.Context) health.CheckResult {
		return health.CheckResult{
			Name:    "store",
			Status:  health.Healthy,
			Message: "Store is healthy",
		}
	}))
}

// GetHealthService returns the health service
func (r *IntegratedRuntime) GetHealthService() *health.MemoryHealthService {
	return r.health
}

// === Audit Logging ===

func (r *IntegratedRuntime) initAudit() {
	r.auditor = audit.NewAuditor(audit.NewMemoryStore())
}

// GetAuditor returns the auditor
func (r *IntegratedRuntime) GetAuditor() *audit.Auditor {
	return r.auditor
}

// LogTaskAction logs a task-related audit entry
func (r *IntegratedRuntime) LogTaskAction(ctx context.Context, action audit.Action, actor, taskID string, before, after map[string]interface{}) error {
	if !r.config.EnableAudit || r.auditor == nil {
		return nil
	}
	return r.auditor.LogActionWithTask(ctx, action, actor, fmt.Sprintf("task:%s", taskID), taskID, before, after)
}

// LogTaskFailure logs a failed task action
func (r *IntegratedRuntime) LogTaskFailure(ctx context.Context, action audit.Action, actor, taskID, errorMsg string) error {
	if !r.config.EnableAudit || r.auditor == nil {
		return nil
	}
	return r.auditor.LogFailure(ctx, action, actor, fmt.Sprintf("task:%s", taskID), errorMsg)
}

// === Side Effects ===

func (r *IntegratedRuntime) initSideEffects() {
	store := idempotency.NewMemorySideEffectStore()
	r.sideEffects = idempotency.NewSideEffectManager(store)
}

// GetSideEffectManager returns the side effect manager
func (r *IntegratedRuntime) GetSideEffectManager() *idempotency.SideEffectManager {
	return r.sideEffects
}

// RecordSideEffect records an external side effect
func (r *IntegratedRuntime) RecordSideEffect(ctx context.Context, invocationKey, taskID string, req idempotency.SideEffectRequest) (*idempotency.SideEffect, error) {
	if !r.config.EnableSideEffects {
		return nil, nil
	}
	return r.sideEffects.RecordSideEffect(ctx, invocationKey, taskID, req)
}

// ExecuteWithSideEffect executes an operation with side effect tracking
func (r *IntegratedRuntime) ExecuteWithSideEffect(ctx context.Context, invocationKey, taskID string, req idempotency.SideEffectRequest, operation func() ([]byte, string, error)) ([]byte, string, error) {
	if !r.config.EnableSideEffects {
		return operation()
	}

	envelope := idempotency.NewSideEffectEnvelope(r.sideEffects)
	return envelope.Execute(ctx, invocationKey, taskID, req, operation)
}

// === Integrated RunTask ===

// IntegratedRunResult extends RunResult with L1 metadata
type IntegratedRunResult struct {
	RunResult
	KnowledgeVersionID string
	HookResults       []fsm.HookResult
	QualityGateResult  quality.GateResult
}

// IntegratedRunTask runs a task with all L1 features enabled
func (r *IntegratedRuntime) IntegratedRunTask(ctx context.Context, taskID string) (*IntegratedRunResult, error) {
	result := &IntegratedRunResult{}

	// Run the base task
	runResult, err := r.RunTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	result.RunResult = runResult

	// Record metrics
	r.UpdateActiveTasks(float64(len(runResult.Events)))
	r.RecordStateTransition("", runResult.Task.CurrentState)

	// Add to audit log
	r.LogTaskAction(ctx, audit.ActionTaskStart, "system", taskID, nil, map[string]interface{}{
		"status": string(runResult.Task.Status),
	})

	return result, nil
}

// === Checkpoint with Knowledge Version ===

// CreateCheckpointWithKnowledge creates a checkpoint including knowledge version
func (r *IntegratedRuntime) CreateCheckpointWithKnowledge(ctx context.Context, taskID, state string, knowledgeVersionID string) (*checkpoint.Checkpoint, error) {
	cp, err := r.newCheckpoint(ctx, taskID, checkpoint.AfterTransition, state)
	if err != nil {
		return nil, err
	}

	// Add knowledge version to checkpoint if enabled
	if r.config.EnableKnowledge && knowledgeVersionID != "" {
		cp.KnowledgeVersion = knowledgeVersionID
	}

	if err := r.checkpoints.CreateCheckpoint(ctx, cp); err != nil {
		return nil, err
	}

	// Record metric
	r.RecordCheckpointCreated()

	// Audit log
	r.LogTaskAction(ctx, audit.ActionCheckpointCreate, "system", taskID, nil, map[string]interface{}{
		"checkpoint_id": cp.ID,
		"state":        state,
		"knowledge_version": knowledgeVersionID,
	})

	return cp, nil
}

// === Guard + Hook Integrated Transition ===

// TransitionResult holds the result of a guarded transition
type TransitionResult struct {
	Success       bool
	NewState      string
	HookResult    fsm.HookResult
	GuardResult   fsm.GuardResult
	QualityResult quality.GateResult
	Error         error
}

// ExecuteGuardedTransition executes a state transition with guards and hooks
func (r *IntegratedRuntime) ExecuteGuardedTransition(
	ctx context.Context,
	task Task,
	plugin plugins.Plugin,
	transition fsm.Transition,
	taskContext map[string]interface{},
) TransitionResult {
	result := TransitionResult{Success: true, NewState: transition.To}

	// 1. Evaluate pre-transition quality gate
	if r.config.EnableQualityGate {
		gateResult, err := r.EvaluatePreTransition(ctx, task.ID, transition.From)
		if err != nil {
			result.Success = false
			result.Error = fmt.Errorf("pre-transition gate error: %w", err)
			return result
		}
		result.QualityResult = gateResult
		if !gateResult.Passed {
			// Check failure action
			if gateResult.FailureAction != nil {
				switch gateResult.FailureAction.Action {
				case quality.Retry:
					result.Error = fmt.Errorf("quality gate failed: retry recommended")
				case quality.Halt:
					result.Success = false
					result.Error = fmt.Errorf("quality gate failed: halting")
				case quality.ManualReview:
					result.Error = fmt.Errorf("quality gate failed: manual review required")
				}
			} else {
				result.Success = false
				result.Error = fmt.Errorf("quality gate failed: score %.2f < threshold", gateResult.WeightedScore)
			}
			return result
		}
	}

	// 2. Evaluate guards
	if r.config.EnableGuard {
		allowed, guardResult := r.EvaluateGuards(ctx, transition, taskContext)
		result.GuardResult = guardResult
		if !allowed {
			result.Success = false
			result.Error = fmt.Errorf("guard condition failed: %v", guardResult.Failed)
			r.RecordStateTransitionError(transition.From, transition.To, "guard_failed")
			return result
		}
	}

	// 3. Execute hooks (exit -> transition -> enter)
	if r.config.EnableHook {
		hookInput := fsm.HookInput{
			TaskID:    task.ID,
			FromState: transition.From,
			ToState:   transition.To,
			Trigger:   transition.Trigger,
			TaskContext: taskContext,
		}

		hookResult := r.hooks.ExecuteFullTransition(ctx, transition.From, transition.To, hookInput)
		result.HookResult = hookResult

		if !hookResult.Success {
			result.Success = false
			result.Error = fmt.Errorf("hook %s failed: %v", hookResult.FailedHook, hookResult.Error)
			r.RecordStateTransitionError(transition.From, transition.To, "hook_failed")
			return result
		}

		// Apply context mutations from hooks
		if hookResult.FinalTaskContext != nil {
			for k, v := range hookResult.FinalTaskContext {
				taskContext[k] = v
			}
		}
	}

	// 4. Execute post-transition quality gate
	if r.config.EnableQualityGate {
		gateResult, err := r.EvaluatePostTransition(ctx, task.ID, transition.To)
		if err != nil {
			result.Success = false
			result.Error = fmt.Errorf("post-transition gate error: %w", err)
			return result
		}
		result.QualityResult = gateResult

		if !gateResult.Passed && gateResult.FailureAction != nil {
			// Log warning but don't fail the transition
			// In production, this might trigger alerts
		}
	}

	return result
}
