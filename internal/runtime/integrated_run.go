package runtime

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/dlq"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/quality"
	"github.com/odyssey-ai/odyssey/internal/scheduler"
)

// highestFailedSeverity returns the highest ValidationSeverity among
// validator results that did not pass. Returns SeverityInfo if none failed.
func highestFailedSeverity(results []quality.ValidatorResult) quality.ValidationSeverity {
	highest := quality.SeverityInfo
	for _, r := range results {
		if !r.Passed && r.Severity > highest {
			highest = r.Severity
		}
	}
	return highest
}

// IntegratedRunResult extends RunResult with L1 metadata.
type IntegratedRunResult struct {
	RunResult
	KnowledgeVersionID string
	HookResults        []fsm.HookResult
	QualityGateResult  quality.GateResult
}

// buildIntegratedExecutionContext constructs a workflow-aware ExecutionContext
// with real artifact and review clients wired from the IntegratedRuntime stores.
// This is the method that makes the Round 2 convergence real in runtime behavior.
func (r *IntegratedRuntime) buildIntegratedExecutionContext(task Task) plugins.ExecutionContext {
	ec := r.buildExecutionContext(task)
	if r.artifactStore != nil {
		ec.Artifacts = &pluginArtifactClient{store: r.artifactStore}
	}
	if r.reviewStore != nil {
		ec.Reviews = &pluginReviewClient{store: r.reviewStore}
	}
	return ec
}

// IntegratedRunTask runs a task with all L1 features enabled.
// It uses the guard/hook/quality pipeline instead of direct plugin execution.
func (r *IntegratedRuntime) IntegratedRunTask(ctx context.Context, taskID string) (*IntegratedRunResult, error) {
	result := &IntegratedRunResult{}

	task, err := r.tasks.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task.Status == TaskStatusPaused {
		return nil, fmt.Errorf("task %q is paused and requires resume before execution", task.ID)
	}
	if task.Status == TaskStatusCanceled {
		return nil, fmt.Errorf("task %q is canceled", task.ID)
	}
	if task.Status == TaskStatusDone {
		return nil, fmt.Errorf("task %q is already done", task.ID)
	}

	lease := scheduler.NewLease(task.ID, r.ids.NewID("lease"), "odyssey-worker", r.clock.Now(), r.leaseTTL)
	if err := r.leases.AcquireLease(ctx, lease, r.clock.Now()); err != nil {
		_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.LeaseRejected, map[string]string{
			"worker_id": "odyssey-worker",
			"error":     err.Error(),
		}))
		return nil, err
	}
	defer func() { _ = r.leases.ReleaseLease(ctx, task.ID, lease.LeaseToken) }()
	_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.LeaseAcquired, map[string]string{
		"lease_token": lease.LeaseToken,
		"worker_id":   lease.WorkerID,
	}))

	plugin := plugins.Lookup(task.PluginID)
	if plugin == nil {
		return nil, fmt.Errorf("plugin %q is not registered", task.PluginID)
	}
	def := plugin.Definition()
	engine, err := fsm.NewEngine(def)
	if err != nil {
		return nil, err
	}

	task.Status = TaskStatusRunning
	task.UpdatedAt = r.clock.Now()
	if err := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
		return nil, err
	}
	_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskStarted, map[string]string{
		"state": task.CurrentState,
	}))

	var transitionResults []fsm.HookResult
	var qualityGateResults []quality.GateResult

	for task.Status == TaskStatusRunning {
		if task.CurrentAttempt >= r.maxTransitions {
			task.Status = TaskStatusFailed
			task.UpdatedAt = r.clock.Now()
			_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
			_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskFailed, map[string]string{
				"state": task.CurrentState,
				"error": fmt.Sprintf("max transitions (%d) exceeded", r.maxTransitions),
			}))
			break
		}
		if err := r.renewLease(ctx, task.ID, lease.LeaseToken); err != nil {
			return nil, err
		}

		before, err := r.newCheckpoint(ctx, task, checkpoint.BeforeTransition, task.CurrentState)
		if err != nil {
			return nil, err
		}
		if err := r.checkpoints.CreateCheckpoint(ctx, before); err != nil {
			return nil, fmt.Errorf("checkpoint: %w", err)
		}
		task.CurrentCheckpointID = before.ID

		next, ok := engine.Next(task.CurrentState)
		if !ok {
			task.Status = TaskStatusDone
			task.UpdatedAt = r.clock.Now()
			_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
			_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskCompleted, map[string]string{
				"state": task.CurrentState,
			}))
			break
		}

		ec := r.buildIntegratedExecutionContext(task)

		transResult := r.ExecuteGuardedTransition(ctx, task, plugin, next, ec.TaskContext)
		if !transResult.Success {
			item := dlq.New(r.ids.NewID("dlq"), task.ID, task.CurrentState, transResult.Error).
				WithRetryCount(task.CurrentAttempt).
				WithOwner("operator").
				WithSuggestedActions([]dlq.SuggestedAction{
					{Action: dlq.ActionRetry, Label: "Retry", Description: "Retry the task from current state"},
					{Action: dlq.ActionRestore, Label: "Restore", Description: "Restore from last checkpoint"},
					{Action: dlq.ActionCancel, Label: "Cancel", Description: "Cancel the task"},
				})
			_ = r.checkpoints.EnqueueDLQ(ctx, item)
			task.Status = TaskStatusFailed
			task.UpdatedAt = r.clock.Now()
			_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
			_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskFailed, map[string]string{
				"state": task.CurrentState,
				"error": transResult.Error.Error(),
			}))
			break
		}

		if len(transResult.HookResult.ExecutedHooks) > 0 {
			transitionResults = append(transitionResults, transResult.HookResult)
		}
		qualityGateResults = append(qualityGateResults, transResult.QualityResult)

		if err := r.executePlugin(ctx, task, plugin, ec); err != nil && !errors.Is(err, ErrYield) {
			task.Context = cloneTaskContext(ec.TaskContext)
			task.UpdatedAt = r.clock.Now()
			_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
			item := dlq.New(r.ids.NewID("dlq"), task.ID, task.CurrentState, err).
				WithRetryCount(task.CurrentAttempt).
				WithOwner("operator").
				WithSuggestedActions([]dlq.SuggestedAction{
					{Action: dlq.ActionRetry, Label: "Retry", Description: "Retry the task from current state"},
					{Action: dlq.ActionRestore, Label: "Restore", Description: "Restore from last checkpoint"},
					{Action: dlq.ActionCancel, Label: "Cancel", Description: "Cancel the task"},
				})
			_ = r.checkpoints.EnqueueDLQ(ctx, item)
			task.Status = TaskStatusFailed
			task.UpdatedAt = r.clock.Now()
			_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
			_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskFailed, map[string]string{
				"state": task.CurrentState,
				"error": err.Error(),
			}))
			break
		}

		// Sync plugin/hook-mutated context back to the durable Task.Context.
		task.Context = cloneTaskContext(ec.TaskContext)
		if err := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
			return nil, err
		}

		// ── 后置门：在正文生成后重新评估（enterHook 清空文本后重跑）──
		if r.config.EnableQualityGate {
			postGateResult, postErr := r.EvaluatePostTransition(ctx, task.ID, task.CurrentState)
			if postErr != nil {
				item := dlq.New(r.ids.NewID("dlq"), task.ID, task.CurrentState, postErr).
					WithRetryCount(task.CurrentAttempt).
					WithOwner("operator").
					WithSuggestedActions([]dlq.SuggestedAction{
						{Action: dlq.ActionRetry, Label: "Retry", Description: "Retry the task from current state"},
						{Action: dlq.ActionRestore, Label: "Restore", Description: "Restore from last checkpoint"},
						{Action: dlq.ActionCancel, Label: "Cancel", Description: "Cancel the task"},
					})
				_ = r.checkpoints.EnqueueDLQ(ctx, item)
				task.Status = TaskStatusFailed
				task.UpdatedAt = r.clock.Now()
				_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
				_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskFailed, map[string]string{
					"state": task.CurrentState,
					"error": postErr.Error(),
				}))
				break
			}

			if !postGateResult.Passed {
				action := postGateResult.FailureAction
				haltTask := true

				// If no FailureAction was matched, determine behaviour from the
				// highest severity among failed validators:
				//   Warn/Info → advisory continue (don't block pipeline).
				//   Error/Critical → must halt/fail; do not treat as advisory.
				if action == nil {
					highest := highestFailedSeverity(postGateResult.ValidatorResults)
					if highest <= quality.SeverityWarn {
						haltTask = false
					}
				}

				// Retry: re-execute plugin and re-evaluate gate up to MaxRetries.
				// Priority: per-task RetryPolicy > global Config > action default.
				if action != nil && action.Action == quality.ActionRetry {
					maxRetries := action.MaxRetries
					retryDelay := action.RetryDelay
					if task.RetryPolicy.MaxRetries > 0 {
						maxRetries = task.RetryPolicy.MaxRetries
					} else if r.config.MaxRetries > 0 {
						maxRetries = r.config.MaxRetries
					}
					if task.RetryPolicy.RetryDelay > 0 {
						retryDelay = task.RetryPolicy.RetryDelay
					} else if r.config.RetryDelay > 0 {
						retryDelay = r.config.RetryDelay
					}
				retryLoop:
					for retry := 0; retry < maxRetries; retry++ {
						if retryDelay > 0 {
							select {
							case <-ctx.Done():
								break retryLoop
							case <-time.After(retryDelay):
							}
						}
						if err := r.renewLease(ctx, task.ID, lease.LeaseToken); err != nil {
							break
						}
						if err := r.executePlugin(ctx, task, plugin, ec); err != nil && !errors.Is(err, ErrYield) {
							break
						}
						postGateResult, postErr = r.EvaluatePostTransition(ctx, task.ID, task.CurrentState)
						if postErr != nil {
							break
						}
						if postGateResult.Passed {
							haltTask = false
							break
						}
						if retry == maxRetries-1 {
							// Exhausted all retries; record the final gate result for metrics
							qualityGateResults = append(qualityGateResults, postGateResult)
						}
					}
				}

				// ManualReview: pause and wait for human intervention.
				if haltTask && action != nil && action.Action == quality.ActionManualReview {
					task.Status = TaskStatusPaused
					task.UpdatedAt = r.clock.Now()
					_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
					_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskPaused, map[string]string{
						"state":  task.CurrentState,
						"gate":   postGateResult.GateName,
						"score":  fmt.Sprintf("%.2f", postGateResult.WeightedScore),
						"action": "manual_review",
					}))
					break
				}

				// Halt (default/explicit): DLQ + stop.
				if haltTask {
					errMsg := fmt.Sprintf("post-generation quality gate failed: score %.2f < threshold", postGateResult.WeightedScore)
					if postGateResult.Error != nil {
						errMsg = postGateResult.Error.Error()
					}
					item := dlq.New(r.ids.NewID("dlq"), task.ID, task.CurrentState,
						fmt.Errorf(errMsg)).
						WithRetryCount(task.CurrentAttempt).
						WithOwner("operator").
						WithSuggestedActions([]dlq.SuggestedAction{
							{Action: dlq.ActionRetry, Label: "Retry", Description: "Retry the task from current state"},
							{Action: dlq.ActionRestore, Label: "Restore", Description: "Restore from last checkpoint"},
							{Action: dlq.ActionCancel, Label: "Cancel", Description: "Cancel the task"},
						})
					_ = r.checkpoints.EnqueueDLQ(ctx, item)
					task.Status = TaskStatusFailed
					task.UpdatedAt = r.clock.Now()
					_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
					_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskFailed, map[string]string{
						"state":       task.CurrentState,
						"gate_result": errMsg,
					}))
					break
				}
			}

			qualityGateResults = append(qualityGateResults, postGateResult)
		}

		// Sync context after quality gate evaluation (hooks may have further mutated context).
		task.Context = cloneTaskContext(ec.TaskContext)
		if err := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
			return nil, err
		}

		if err := r.renewLease(ctx, task.ID, lease.LeaseToken); err != nil {
			return nil, err
		}

		previous := task.CurrentState
		task.CurrentState = next.To
		task.CurrentAttempt++
		task.UpdatedAt = r.clock.Now()
		if err := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
			return nil, err
		}
		_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.StateTransitioned, map[string]string{
			"from": previous,
			"to":   task.CurrentState,
		}))
		r.RecordStateTransition(previous, task.CurrentState)

		if err := r.renewLease(ctx, task.ID, lease.LeaseToken); err != nil {
			return nil, err
		}

		after, err := r.newCheckpoint(ctx, task, checkpoint.AfterTransition, task.CurrentState)
		if err != nil {
			return nil, err
		}

		// Wire PluginContext from hook execution, if any.
		if transResult.HookResult.FinalPluginContext != nil {
			after = after.WithPluginContext(transResult.HookResult.FinalPluginContext)
		}

		if err := r.checkpoints.CreateCheckpoint(ctx, after); err != nil {
			return nil, fmt.Errorf("checkpoint: %w", err)
		}
		task.CurrentCheckpointID = after.ID
	}

	_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.LeaseReleased, map[string]string{
		"lease_token": lease.LeaseToken,
		"worker_id":   lease.WorkerID,
	}))

	eventsList, _ := r.events.ListEvents(ctx, task.ID)
	checkpoints, _ := r.checkpoints.ListCheckpoints(ctx, task.ID)
	dlqItems, _ := r.checkpoints.ListDLQ(ctx, task.ID)

	result.RunResult = RunResult{
		Task:        task,
		Events:      eventsList,
		Checkpoints: checkpoints,
		DLQItems:    dlqItems,
	}
	result.HookResults = transitionResults

	r.UpdateActiveTasks(float64(len(eventsList)))
	r.LogTaskAction(ctx, audit.ActionTaskStart, "system", taskID, nil, map[string]interface{}{
		"status": string(task.Status),
	})

	return result, nil
}
