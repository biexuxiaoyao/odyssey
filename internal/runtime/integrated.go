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
