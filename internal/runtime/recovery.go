package runtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/fsm"
)

// RecoveryManager handles task recovery operations
type RecoveryManager struct {
	tasks       TaskStore
	events      EventStore
	checkpoints CheckpointStore
}

// NewRecoveryManager creates a new recovery manager
func NewRecoveryManager(tasks TaskStore, events EventStore, checkpoints CheckpointStore) *RecoveryManager {
	return &RecoveryManager{
		tasks:       tasks,
		events:      events,
		checkpoints: checkpoints,
	}
}

// RecoveryResult is the result of a recovery operation
type RecoveryResult struct {
	Success           bool
	RecoveredState    string
	RecoveredStatus   TaskStatus
	ReplayedEvents    int
	ConsistencyErrors []string
	Error             error
}

// RecoverTask recovers a task from a checkpoint and replays events
func (rm *RecoveryManager) RecoverTask(ctx context.Context, taskID string, checkpointID string) (RecoveryResult, error) {
	// 1. Load task
	task, err := rm.tasks.GetTask(ctx, taskID)
	if err != nil {
		return RecoveryResult{}, fmt.Errorf("failed to get task: %w", err)
	}

	// 2. Load checkpoint
	cp, err := rm.checkpoints.GetCheckpoint(ctx, taskID, checkpointID)
	if err != nil {
		return RecoveryResult{}, fmt.Errorf("failed to get checkpoint: %w", err)
	}

	// 3. Validate checkpoint
	if err := rm.validateCheckpoint(ctx, task, cp); err != nil {
		return RecoveryResult{}, fmt.Errorf("checkpoint validation failed: %w", err)
	}

	// 4. Replay events after checkpoint
	result, err := rm.replayEvents(ctx, task, cp)
	if err != nil {
		return result, fmt.Errorf("event replay failed: %w", err)
	}

	return result, nil
}

// validateCheckpoint validates a checkpoint against the task and event store
func (rm *RecoveryManager) validateCheckpoint(ctx context.Context, task Task, cp checkpoint.Checkpoint) error {
	// Check checkpoint belongs to task
	if cp.TaskID != task.ID {
		return fmt.Errorf("checkpoint %q does not belong to task %q", cp.ID, task.ID)
	}

	// Check checkpoint has event reference
	if cp.LastEventID == "" {
		return fmt.Errorf("checkpoint %q has no event reference", cp.ID)
	}

	// Verify checkpoint event exists
	eventsList, err := rm.events.ListEvents(ctx, task.ID)
	if err != nil {
		return fmt.Errorf("failed to list events: %w", err)
	}

	found := false
	for _, event := range eventsList {
		if event.ID == cp.LastEventID {
			found = true
			break
		}
	}

	if !found {
		return fmt.Errorf("checkpoint %q references missing event %q", cp.ID, cp.LastEventID)
	}

	// Verify checkpoint state is compatible with task FSM
	// (This would require loading the plugin and validating the state)

	return nil
}

// replayEvents replays events after the checkpoint to reconstruct state
func (rm *RecoveryManager) replayEvents(ctx context.Context, task Task, cp checkpoint.Checkpoint) (RecoveryResult, error) {
	result := RecoveryResult{
		Success:           true,
		RecoveredState:    cp.State,
		RecoveredStatus:   TaskStatusPaused, // Default to paused for safety
		ReplayedEvents:    0,
		ConsistencyErrors: []string{},
	}

	// Load all events for the task
	eventsList, err := rm.events.ListEvents(ctx, task.ID)
	if err != nil {
		return result, fmt.Errorf("failed to list events: %w", err)
	}

	// Find the checkpoint event index
	checkpointIndex := -1
	for i, event := range eventsList {
		if event.ID == cp.LastEventID {
			checkpointIndex = i
			break
		}
	}

	if checkpointIndex == -1 {
		return result, fmt.Errorf("checkpoint event %q not found in event list", cp.LastEventID)
	}

	// Replay events after checkpoint
	currentState := cp.State
	currentStatus := TaskStatusPaused

	for i := checkpointIndex + 1; i < len(eventsList); i++ {
		event := eventsList[i]

		// Apply event to reconstruct state
		if err := rm.applyEvent(&currentState, &currentStatus, event); err != nil {
			result.ConsistencyErrors = append(result.ConsistencyErrors,
				fmt.Sprintf("event %s (%s): %v", event.ID, event.Type, err))
			// Continue replaying to detect all inconsistencies
		}

		result.ReplayedEvents++
	}

	result.RecoveredState = currentState
	result.RecoveredStatus = currentStatus

	// Check for consistency with current task state
	if task.CurrentState != currentState {
		result.ConsistencyErrors = append(result.ConsistencyErrors,
			fmt.Sprintf("state mismatch: task=%s, replayed=%s", task.CurrentState, currentState))
	}

	if len(result.ConsistencyErrors) > 0 {
		result.Success = false
		result.Error = errors.New("consistency errors detected during replay")
	}

	return result, nil
}

// applyEvent applies a single event to update state
func (rm *RecoveryManager) applyEvent(state *string, status *TaskStatus, event events.Event) error {
	switch event.Type {
	case events.TaskCreated:
		*status = TaskStatusPending
		if newState, ok := event.Payload["state"]; ok {
			*state = newState
		}

	case events.TaskStarted:
		*status = TaskStatusRunning
		if newState, ok := event.Payload["state"]; ok {
			*state = newState
		}

	case events.TaskCanceled:
		*status = TaskStatusCanceled
		if newState, ok := event.Payload["state"]; ok {
			*state = newState
		}

	case events.StateTransitioned:
		if newState, ok := event.Payload["to"]; ok {
			*state = newState
		}

	case events.TaskCompleted:
		*status = TaskStatusDone
		if newState, ok := event.Payload["state"]; ok {
			*state = newState
		}

	case events.TaskFailed:
		*status = TaskStatusFailed

	case events.TaskRestored:
		*status = TaskStatusPaused
		if newState, ok := event.Payload["to_state"]; ok {
			*state = newState
		}

	case events.TaskResumed:
		*status = TaskStatusPending

	case events.TaskRetried:
		*status = TaskStatusPending

	case events.InvocationStarted, events.InvocationDone, events.InvocationFailed, events.InvocationDeduped:
		// These don't change state or status

	case events.LeaseAcquired, events.LeaseRenewed, events.LeaseReleased, events.LeaseRejected:
		// These don't change state or status

	default:
		return fmt.Errorf("unknown event type: %s", event.Type)
	}

	return nil
}

// ValidateConsistency checks if task state is consistent with event history
func (rm *RecoveryManager) ValidateConsistency(ctx context.Context, taskID string) error {
	// Load task
	task, err := rm.tasks.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("failed to get task: %w", err)
	}

	// Load all events
	eventsList, err := rm.events.ListEvents(ctx, taskID)
	if err != nil {
		return fmt.Errorf("failed to list events: %w", err)
	}

	// Replay all events from the beginning
	var currentState string
	var currentStatus TaskStatus

	for _, event := range eventsList {
		if err := rm.applyEvent(&currentState, &currentStatus, event); err != nil {
			return fmt.Errorf("event replay failed at %s: %w", event.ID, err)
		}
	}

	// Check consistency
	if task.CurrentState != currentState {
		return fmt.Errorf("state inconsistency: task=%s, replayed=%s", task.CurrentState, currentState)
	}

	// Note: Status may differ if task is currently running

	return nil
}

// FindSafeCheckpoint finds the latest checkpoint that can be safely restored
func (rm *RecoveryManager) FindSafeCheckpoint(ctx context.Context, taskID string) (checkpoint.Checkpoint, error) {
	// Load all checkpoints
	checkpoints, err := rm.checkpoints.ListCheckpoints(ctx, taskID)
	if err != nil {
		return checkpoint.Checkpoint{}, fmt.Errorf("failed to list checkpoints: %w", err)
	}

	if len(checkpoints) == 0 {
		return checkpoint.Checkpoint{}, errors.New("no checkpoints found for task")
	}

	// Load all events
	eventsList, err := rm.events.ListEvents(ctx, taskID)
	if err != nil {
		return checkpoint.Checkpoint{}, fmt.Errorf("failed to list events: %w", err)
	}

	// Build event ID set for quick lookup
	eventSet := make(map[string]bool)
	for _, event := range eventsList {
		eventSet[event.ID] = true
	}

	// Find the latest valid checkpoint
	for i := len(checkpoints) - 1; i >= 0; i-- {
		cp := checkpoints[i]
		if eventSet[cp.LastEventID] {
			return cp, nil
		}
	}

	return checkpoint.Checkpoint{}, errors.New("no valid checkpoint found (all reference missing events)")
}

// RecoveryPlanner plans recovery actions for a failed task
type RecoveryPlanner struct {
	recoveryManager *RecoveryManager
}

// NewRecoveryPlanner creates a new recovery planner
func NewRecoveryPlanner(rm *RecoveryManager) *RecoveryPlanner {
	return &RecoveryPlanner{recoveryManager: rm}
}

// RecoveryAction is a recommended recovery action
type RecoveryAction string

const (
	// RecoveryActionResume resumes from current state
	RecoveryActionResume RecoveryAction = "resume"
	// RecoveryActionRestore restores from a checkpoint
	RecoveryActionRestore RecoveryAction = "restore"
	// RecoveryActionRetry retries the failed operation
	RecoveryActionRetry RecoveryAction = "retry"
	// RecoveryActionManual requires manual intervention
	RecoveryActionManual RecoveryAction = "manual"
)

// RecoveryPlan is a plan for recovering a task
type RecoveryPlan struct {
	TaskID            string
	CurrentState      string
	RecommendedAction RecoveryAction
	SafeCheckpoint    *checkpoint.Checkpoint
	Reason            string
	Risks             []string
}

// PlanRecovery creates a recovery plan for a task
func (rp *RecoveryPlanner) PlanRecovery(ctx context.Context, taskID string) (RecoveryPlan, error) {
	plan := RecoveryPlan{
		TaskID: taskID,
		Risks:  []string{},
	}

	// Load task
	task, err := rp.recoveryManager.tasks.GetTask(ctx, taskID)
	if err != nil {
		return plan, fmt.Errorf("failed to get task: %w", err)
	}

	plan.CurrentState = task.CurrentState

	// Check task status
	switch task.Status {
	case TaskStatusFailed:
		// Find safe checkpoint
		safeCP, err := rp.recoveryManager.FindSafeCheckpoint(ctx, taskID)
		if err != nil {
			plan.RecommendedAction = RecoveryActionManual
			plan.Reason = "No valid checkpoint found"
			plan.Risks = append(plan.Risks, "Cannot auto-recover without checkpoint")
			return plan, nil
		}

		plan.SafeCheckpoint = &safeCP
		plan.RecommendedAction = RecoveryActionRestore
		plan.Reason = fmt.Sprintf("Restore from checkpoint %s (state: %s)", safeCP.ID, safeCP.State)

		// Check if checkpoint state matches current state
		if safeCP.State != task.CurrentState {
			plan.Risks = append(plan.Risks, fmt.Sprintf("Checkpoint state (%s) differs from current state (%s)", safeCP.State, task.CurrentState))
		}

	case TaskStatusPaused:
		plan.RecommendedAction = RecoveryActionResume
		plan.Reason = "Task is paused, can be resumed"

	case TaskStatusRunning:
		// Check if lease is expired (would need lease store access)
		plan.RecommendedAction = RecoveryActionManual
		plan.Reason = "Task appears to be running, verify worker status"
		plan.Risks = append(plan.Risks, "Potential duplicate execution if worker is still active")

	case TaskStatusDone:
		plan.RecommendedAction = RecoveryActionManual
		plan.Reason = "Task is already completed"

	case TaskStatusCanceled:
		plan.RecommendedAction = RecoveryActionManual
		plan.Reason = "Task is canceled"

	case TaskStatusPending:
		plan.RecommendedAction = RecoveryActionResume
		plan.Reason = "Task is pending, can be started"

	default:
		plan.RecommendedAction = RecoveryActionManual
		plan.Reason = fmt.Sprintf("Unknown task status: %s", task.Status)
	}

	// Validate consistency
	if err := rp.recoveryManager.ValidateConsistency(ctx, taskID); err != nil {
		plan.Risks = append(plan.Risks, fmt.Sprintf("Consistency check failed: %v", err))
	}

	return plan, nil
}

// ReconcileState reconciles task state with FSM definition
func (rm *RecoveryManager) ReconcileState(ctx context.Context, taskID string, def fsm.Definition) error {
	// Load task
	task, err := rm.tasks.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("failed to get task: %w", err)
	}

	// Check if current state is valid in FSM
	if !fsm.HasState(def, task.CurrentState) {
		return fmt.Errorf("task state %q is not declared in FSM", task.CurrentState)
	}

	// Additional reconciliation logic can be added here
	// - Check if transitions are valid
	// - Verify plugin version compatibility
	// - etc.

	return nil
}
