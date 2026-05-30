package runtime

import (
	"context"
	"fmt"
	"log"

	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/events"
)

// initRecovery initializes the recovery manager and planner.
func (r *IntegratedRuntime) initRecovery() {
	r.recoveryManager = NewRecoveryManager(r.tasks, r.events, r.checkpoints)
	r.recoveryPlanner = NewRecoveryPlanner(r.recoveryManager)
}

// GetRecoveryManager returns the recovery manager for operator-facing tools.
func (r *IntegratedRuntime) GetRecoveryManager() *RecoveryManager {
	return r.recoveryManager
}

// GetRecoveryPlanner returns the recovery planner for operator-facing tools.
func (r *IntegratedRuntime) GetRecoveryPlanner() *RecoveryPlanner {
	return r.recoveryPlanner
}

// RecoverTaskFromCheckpoint attempts to recover a failed task by restoring
// from the last safe checkpoint and resuming execution. Returns the restored
// task and whether recovery was successful.
func (r *IntegratedRuntime) RecoverTaskFromCheckpoint(ctx context.Context, taskID string) (Task, error) {
	if r.recoveryManager == nil {
		return Task{}, fmt.Errorf("recovery manager not initialized")
	}

	// Find the safes checkpoint.
	cp, err := r.recoveryManager.FindSafeCheckpoint(ctx, taskID)
	if err != nil {
		return Task{}, fmt.Errorf("find checkpoint: %w", err)
	}

	// Validate checkpoint integrity.
	if err := ValidateCheckpointIntegrity(cp); err != nil {
		return Task{}, fmt.Errorf("integrity: %w", err)
	}

	// Restore from checkpoint.
	restored, err := r.RestoreTask(ctx, RestoreTaskRequest{
		TaskID:       taskID,
		CheckpointID: cp.ID,
		Reason:       "auto-recovery: plan restore from checkpoint",
	})
	if err != nil {
		return Task{}, fmt.Errorf("restore: %w", err)
	}

	// Log recovery.
	r.LogTaskAction(ctx, audit.ActionTaskStart, "system", taskID, nil, map[string]interface{}{
		"recovery":      "checkpoint",
		"checkpoint_id": cp.ID,
		"state":         cp.State,
	})

	return restored, nil
}

// RecoverTaskIfNeeded checks whether a task needs recovery and if so,
// attempts to restore from the last valid checkpoint. It is safe to call
// on any task — it no-ops for tasks that don't need recovery.
// Returns true if recovery was attempted (successful or not).
func (r *IntegratedRuntime) RecoverTaskIfNeeded(ctx context.Context, taskID string) (bool, error) {
	if r.recoveryManager == nil {
		return false, nil
	}

	task, err := r.tasks.GetTask(ctx, taskID)
	if err != nil {
		return false, err
	}

	// Only recover failed tasks with an active checkpoint.
	if task.Status != TaskStatusFailed {
		return false, nil
	}

	_, err = r.RecoverTaskFromCheckpoint(ctx, taskID)
	if err != nil {
		return true, fmt.Errorf("recover: %w", err)
	}

	return true, nil
}

// AutoRecoverFailedTasks scans all failed tasks and attempts to recover
// each one from its latest valid checkpoint. Returns the count of
// successfully recovered tasks.
func (r *IntegratedRuntime) AutoRecoverFailedTasks(ctx context.Context) (int, int, error) {
	if r.recoveryManager == nil {
		return 0, 0, fmt.Errorf("recovery manager not initialized")
	}

	// List all tasks.
	tasks, err := r.tasks.ListTasks(ctx)
	if err != nil {
		return 0, 0, err
	}

	recovered := 0
	failed := 0
	for _, t := range tasks {
		if t.Status != TaskStatusFailed {
			continue
		}
		ok, err := r.RecoverTaskIfNeeded(ctx, t.ID)
		if ok && err == nil {
			recovered++
		} else if err != nil {
			failed++
			log.Printf("recovery: failed for task %q: %v", t.ID, err)
		}
	}

	return recovered, failed, nil
}

// emitRecoveryEvent records a recovery-related event.
func (r *IntegratedRuntime) emitRecoveryEvent(ctx context.Context, taskID string, cp checkpoint.Checkpoint) {
	payload := map[string]string{
		"checkpoint_id":   cp.ID,
		"checkpoint_type": string(cp.Type),
		"state":           cp.State,
	}
	if cp.Checksum != "" {
		payload["checksum"] = cp.Checksum
	}

	evt := events.New(taskID, events.TaskRestored, payload)
	r.GetStore().AppendEvent(context.Background(), evt)
}
