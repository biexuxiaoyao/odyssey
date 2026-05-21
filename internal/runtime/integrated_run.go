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

// IntegratedRunResult extends RunResult with L1 metadata.
type IntegratedRunResult struct {
	RunResult
	KnowledgeVersionID string
	HookResults        []fsm.HookResult
	QualityGateResult  quality.GateResult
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
		_ = r.events.AppendEvent(ctx, events.New(task.ID, events.LeaseRejected, map[string]string{
			"worker_id": "odyssey-worker",
			"error":     err.Error(),
		}))
		return nil, err
	}
	defer func() { _ = r.leases.ReleaseLease(ctx, task.ID, lease.LeaseToken) }()
	_ = r.events.AppendEvent(ctx, events.New(task.ID, events.LeaseAcquired, map[string]string{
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
	_ = r.events.AppendEvent(ctx, events.New(task.ID, events.TaskStarted, map[string]string{
		"state": task.CurrentState,
	}))

	var transitionResults []fsm.HookResult
	var qualityGateResults []quality.GateResult

	for task.Status == TaskStatusRunning {
		if task.CurrentAttempt >= r.maxTransitions {
			task.Status = TaskStatusFailed
			task.UpdatedAt = r.clock.Now()
			_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
			_ = r.events.AppendEvent(ctx, events.New(task.ID, events.TaskFailed, map[string]string{
				"state": task.CurrentState,
				"error": fmt.Sprintf("max transitions (%d) exceeded", r.maxTransitions),
			}))
			break
		}
		if err := r.renewLease(ctx, task.ID, lease.LeaseToken); err != nil {
			return nil, err
		}

		before, err := r.newCheckpoint(ctx, task.ID, checkpoint.BeforeTransition, task.CurrentState)
		if err != nil {
			return nil, err
		}
		_ = r.checkpoints.CreateCheckpoint(ctx, before)

		next, ok := engine.Next(task.CurrentState)
		if !ok {
			task.Status = TaskStatusDone
			task.UpdatedAt = r.clock.Now()
			_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
			_ = r.events.AppendEvent(ctx, events.New(task.ID, events.TaskCompleted, map[string]string{
				"state": task.CurrentState,
			}))
			break
		}

		taskCtx := map[string]interface{}{
			"plugin_id":     task.PluginID,
			"current_state": task.CurrentState,
			"attempt":       task.CurrentAttempt,
		}

		transResult := r.ExecuteGuardedTransition(ctx, task, plugin, next, taskCtx)
		if !transResult.Success {
			item := dlq.New(r.ids.NewID("dlq"), task.ID, task.CurrentState, transResult.Error)
			_ = r.checkpoints.EnqueueDLQ(ctx, item)
			task.Status = TaskStatusFailed
			task.UpdatedAt = r.clock.Now()
			_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
			_ = r.events.AppendEvent(ctx, events.New(task.ID, events.TaskFailed, map[string]string{
				"state": task.CurrentState,
				"error": transResult.Error.Error(),
			}))
			break
		}

		if len(transResult.HookResult.ExecutedHooks) > 0 {
			transitionResults = append(transitionResults, transResult.HookResult)
		}
		qualityGateResults = append(qualityGateResults, transResult.QualityResult)

		if err := r.executePlugin(ctx, task, plugin, plugins.ExecutionContext{
			TaskID: task.ID,
			State:  task.CurrentState,
			Input:  cloneInput(task.Input),
		}); err != nil && !errors.Is(err, ErrYield) {
			item := dlq.New(r.ids.NewID("dlq"), task.ID, task.CurrentState, err)
			_ = r.checkpoints.EnqueueDLQ(ctx, item)
			task.Status = TaskStatusFailed
			task.UpdatedAt = r.clock.Now()
			_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
			_ = r.events.AppendEvent(ctx, events.New(task.ID, events.TaskFailed, map[string]string{
				"state": task.CurrentState,
				"error": err.Error(),
			}))
			break
		}

		// ── 后置门：在正文生成后重新评估（enterHook 清空文本后重跑）──
		if r.config.EnableQualityGate {
			postGateResult, postErr := r.EvaluatePostTransition(ctx, task.ID, task.CurrentState)
			if postErr != nil {
				item := dlq.New(r.ids.NewID("dlq"), task.ID, task.CurrentState, postErr)
				_ = r.checkpoints.EnqueueDLQ(ctx, item)
				task.Status = TaskStatusFailed
				task.UpdatedAt = r.clock.Now()
				_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
				_ = r.events.AppendEvent(ctx, events.New(task.ID, events.TaskFailed, map[string]string{
					"state": task.CurrentState,
					"error": postErr.Error(),
				}))
				break
			}

			if !postGateResult.Passed {
				action := postGateResult.FailureAction
				haltTask := true

				// Retry: re-execute plugin and re-evaluate gate up to MaxRetries.
				if action != nil && action.Action == quality.ActionRetry {
					maxRetries := action.MaxRetries
					retryDelay := action.RetryDelay
					if r.config.MaxRetries > 0 {
						maxRetries = r.config.MaxRetries
					}
					if r.config.RetryDelay > 0 {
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
						if err := r.executePlugin(ctx, task, plugin, plugins.ExecutionContext{
							TaskID: task.ID,
							State:  task.CurrentState,
							Input:  cloneInput(task.Input),
						}); err != nil && !errors.Is(err, ErrYield) {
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
					_ = r.events.AppendEvent(ctx, events.New(task.ID, events.TaskPaused, map[string]string{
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
						fmt.Errorf(errMsg))
					_ = r.checkpoints.EnqueueDLQ(ctx, item)
					task.Status = TaskStatusFailed
					task.UpdatedAt = r.clock.Now()
					_ = r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken)
					_ = r.events.AppendEvent(ctx, events.New(task.ID, events.TaskFailed, map[string]string{
						"state":       task.CurrentState,
						"gate_result": errMsg,
					}))
					break
				}
			}

			qualityGateResults = append(qualityGateResults, postGateResult)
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
		_ = r.events.AppendEvent(ctx, events.New(task.ID, events.StateTransitioned, map[string]string{
			"from": previous,
			"to":   task.CurrentState,
		}))
		r.RecordStateTransition(previous, task.CurrentState)

		if err := r.renewLease(ctx, task.ID, lease.LeaseToken); err != nil {
			return nil, err
		}

		after, err := r.newCheckpoint(ctx, task.ID, checkpoint.AfterTransition, task.CurrentState)
		if err != nil {
			return nil, err
		}
		_ = r.checkpoints.CreateCheckpoint(ctx, after)
	}

	_ = r.events.AppendEvent(ctx, events.New(task.ID, events.LeaseReleased, map[string]string{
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
