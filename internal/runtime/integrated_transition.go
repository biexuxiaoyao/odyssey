package runtime

import (
	"context"
	"fmt"

	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/knowledge"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/quality"
)

// TransitionResult holds the result of a guarded transition.
type TransitionResult struct {
	Success       bool
	NewState      string
	FailedHook    string
	HookResult    fsm.HookResult
	GuardResult   fsm.GuardResult
	QualityResult quality.GateResult
	Error         error
}

// ExecuteGuardedTransition executes a state transition with guards and hooks.
func (r *IntegratedRuntime) ExecuteGuardedTransition(
	ctx context.Context,
	task Task,
	plugin plugins.Plugin,
	transition fsm.Transition,
	taskContext map[string]interface{},
) TransitionResult {
	result := TransitionResult{Success: true, NewState: transition.To}

	if r.config.EnableQualityGate {
		gateResult, err := r.EvaluatePreTransition(ctx, task.ID, transition.From)
		if err != nil {
			result.Success = false
			result.Error = fmt.Errorf("pre-transition gate error: %w", err)
			return result
		}
		result.QualityResult = gateResult
		if !gateResult.Passed {
			if gateResult.FailureAction != nil {
				switch gateResult.FailureAction.Action {
				case quality.Retry:
					result.Error = fmt.Errorf("quality gate failed: retry recommended")
				case quality.Halt:
					result.Error = fmt.Errorf("quality gate failed: halting")
				case quality.ManualReview:
					result.Error = fmt.Errorf("quality gate failed: manual review required")
				}
			} else {
				result.Error = fmt.Errorf("quality gate failed: score %.2f < threshold", gateResult.WeightedScore)
			}
			result.Success = false
			return result
		}
	}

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

	if r.config.EnableHook {
		// Resolve current knowledge version for hook context
		knowledgeVer := ""
		if r.config.EnableKnowledge {
			if ver, err := r.GetLatestKnowledgeVersion(ctx, task.ID); err == nil && ver != nil {
				knowledgeVer = ver.ID
			}
		}

		hookInput := fsm.HookInput{
			TaskID:            task.ID,
			FromState:         transition.From,
			ToState:           transition.To,
			Trigger:           transition.Trigger,
			TaskContext:       taskContext,
			KnowledgeVersion:  knowledgeVer,
		}

		hookResult, tx := r.hooks.ExecuteFullTransitionWithTx(ctx, transition.From, transition.To, hookInput)
		result.HookResult = hookResult

		if !hookResult.Success {
			if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
				result.Error = fmt.Errorf("hook %s failed (rollback: %v): %v", hookResult.FailedHook, rollbackErr, hookResult.Error)
			} else {
				result.Error = fmt.Errorf("hook %s failed: %v", hookResult.FailedHook, hookResult.Error)
			}
			result.Success = false
			result.FailedHook = hookResult.FailedHook
			r.RecordStateTransitionError(transition.From, transition.To, "hook_failed")
			return result
		}

		if hookResult.FinalTaskContext != nil {
			for k, v := range hookResult.FinalTaskContext {
				taskContext[k] = v
			}
		}

		// Create knowledge snapshot from hook writes
		if r.config.EnableKnowledge && len(hookResult.KnowledgeWrites) > 0 {
			writes := make([]knowledge.Write, len(hookResult.KnowledgeWrites))
			for i, w := range hookResult.KnowledgeWrites {
				writes[i] = knowledge.Write{EntityType: w.EntityType, EntityID: w.EntityID, Payload: w.Payload}
			}
			if _, err := r.CreateKnowledgeSnapshot(ctx, task.ID, writes); err != nil {
				result.Success = false
				result.Error = fmt.Errorf("knowledge snapshot creation failed: %w", err)
				return result
			}
		}
	}

	if r.config.EnableQualityGate {
		gateResult, err := r.EvaluatePostTransition(ctx, task.ID, transition.To)
		if err != nil {
			result.Success = false
			result.Error = fmt.Errorf("post-transition gate error: %w", err)
			return result
		}
		result.QualityResult = gateResult
	}

	return result
}
