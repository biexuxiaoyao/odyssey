package runtime

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/dlq"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/scheduler"
)

type Checkpoint = checkpoint.Checkpoint

type TaskStore interface {
	CreateTask(context.Context, Task) error
	GetTask(context.Context, string) (Task, error)
	UpdateTask(context.Context, Task) error
	UpdateTaskWithLease(context.Context, Task, string) error
}

type EventStore interface {
	AppendEvent(context.Context, events.Event) error
	ListEvents(context.Context, string) ([]events.Event, error)
}

type CheckpointStore interface {
	CreateCheckpoint(context.Context, checkpoint.Checkpoint) error
	GetCheckpoint(context.Context, string, string) (checkpoint.Checkpoint, error)
	ListCheckpoints(context.Context, string) ([]checkpoint.Checkpoint, error)
	EnqueueDLQ(context.Context, dlq.Item) error
	ListDLQ(context.Context, string) ([]dlq.Item, error)
}

type InvocationStore interface {
	GetInvocation(context.Context, string) (idempotency.Invocation, bool, error)
	SaveInvocation(context.Context, idempotency.Invocation) error
}

type LeaseStore interface {
	AcquireLease(context.Context, scheduler.Lease, time.Time) error
	RenewLease(context.Context, string, string, time.Time, time.Duration) (scheduler.Lease, error)
	ReleaseLease(context.Context, string, string) error
}

type Store interface {
	TaskStore
	EventStore
	CheckpointStore
	InvocationStore
	LeaseStore
}

const DefaultMaxTransitions = 10000

type Runtime struct {
	store           Store
	tasks           TaskStore
	events          EventStore
	checkpoints     CheckpointStore
	invocations     InvocationStore
	leases          LeaseStore
	ids             IDGenerator
	clock           Clock
	leaseTTL        time.Duration
	maxTransitions  int
}

type IDGenerator interface {
	NewID(prefix string) string
}

type Clock interface {
	Now() time.Time
}

type SystemClock struct{}

func (SystemClock) Now() time.Time {
	return time.Now().UTC()
}

type CreateTaskRequest struct {
	Plugin plugins.Plugin
	Input  map[string]string
}

type RunResult struct {
	Task        Task
	Events      []events.Event
	Checkpoints []checkpoint.Checkpoint
	DLQItems    []dlq.Item
}

type RestoreTaskRequest struct {
	TaskID       string
	CheckpointID string
	Reason       string
}

type ResumeTaskRequest struct {
	TaskID string
	Reason string
}

type RetryTaskRequest struct {
	TaskID string
	Reason string
}

type CancelTaskRequest struct {
	TaskID string
	Reason string
}

func New(store Store) *Runtime {
	return &Runtime{
		store:          store,
		tasks:          store,
		events:         store,
		checkpoints:    store,
		invocations:    store,
		leases:         store,
		ids:            RandomIDGenerator{},
		clock:          SystemClock{},
		leaseTTL:       30 * time.Second,
		maxTransitions: DefaultMaxTransitions,
	}
}

func (r *Runtime) GetStore() Store {
	return r.store
}

func (r *Runtime) CreateTask(ctx context.Context, req CreateTaskRequest) (Task, error) {
	if req.Plugin == nil {
		return Task{}, errors.New("plugin is required")
	}
	def := req.Plugin.Definition()
	if err := fsm.ValidateDefinition(def); err != nil {
		return Task{}, fmt.Errorf("invalid plugin FSM: %w", err)
	}

	now := r.clock.Now()
	task := Task{
		ID:            r.ids.NewID("task"),
		PluginID:      req.Plugin.Manifest().ID,
		PluginVersion: req.Plugin.Manifest().Version,
		Status:        TaskStatusPending,
		CurrentState:  def.InitialState,
		Input:         cloneInput(req.Input),
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := r.tasks.CreateTask(ctx, task); err != nil {
		return Task{}, err
	}
	if err := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskCreated, map[string]string{
		"state":  task.CurrentState,
		"plugin": task.PluginID,
	})); err != nil {
		return Task{}, err
	}
	return task, nil
}

func (r *Runtime) RunTask(ctx context.Context, taskID string) (RunResult, error) {
	task, err := r.tasks.GetTask(ctx, taskID)
	if err != nil {
		return RunResult{}, err
	}
	if task.Status == TaskStatusPaused {
		return RunResult{}, fmt.Errorf("task %q is paused and requires resume before execution", task.ID)
	}
	if task.Status == TaskStatusCanceled {
		return RunResult{}, fmt.Errorf("task %q is canceled", task.ID)
	}
	if task.Status == TaskStatusDone {
		return RunResult{}, fmt.Errorf("task %q is already done", task.ID)
	}
	lease := scheduler.NewLease(task.ID, r.ids.NewID("lease"), "odyssey-worker", r.clock.Now(), r.leaseTTL)
	if err := r.leases.AcquireLease(ctx, lease, r.clock.Now()); err != nil {
		_ = r.events.AppendEvent(ctx, events.New(task.ID, events.LeaseRejected, map[string]string{
			"worker_id": "odyssey-worker",
			"error":     err.Error(),
		}))
		return RunResult{}, err
	}
	defer func() {
		_ = r.leases.ReleaseLease(ctx, task.ID, lease.LeaseToken)
	}()
	if err := r.events.AppendEvent(ctx, events.New(task.ID, events.LeaseAcquired, map[string]string{
		"lease_token": lease.LeaseToken,
		"worker_id":   lease.WorkerID,
	})); err != nil {
		return RunResult{}, err
	}

	plugin := plugins.Lookup(task.PluginID)
	if plugin == nil {
		return RunResult{}, fmt.Errorf("plugin %q is not registered", task.PluginID)
	}
	def := plugin.Definition()
	engine, err := fsm.NewEngine(def)
	if err != nil {
		return RunResult{}, err
	}

	task.Status = TaskStatusRunning
	task.UpdatedAt = r.clock.Now()
	if err := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
		return RunResult{}, err
	}
	if err := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskStarted, map[string]string{
		"state": task.CurrentState,
	})); err != nil {
		return RunResult{}, err
	}

	for task.Status == TaskStatusRunning {
		if task.CurrentAttempt >= r.maxTransitions {
			task.Status = TaskStatusFailed
			task.UpdatedAt = r.clock.Now()
			if err := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
				return RunResult{}, err
			}
			if err := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskFailed, map[string]string{
				"state": task.CurrentState,
				"error": fmt.Sprintf("max transitions (%d) exceeded", r.maxTransitions),
			})); err != nil {
				return RunResult{}, err
			}
			break
		}
		if err := r.renewLease(ctx, task.ID, lease.LeaseToken); err != nil {
			return RunResult{}, err
		}
		before, err := r.newCheckpoint(ctx, task.ID, checkpoint.BeforeTransition, task.CurrentState)
		if err != nil {
			return RunResult{}, err
		}
		if err := r.checkpoints.CreateCheckpoint(ctx, before); err != nil {
			return RunResult{}, err
		}

		next, ok := engine.Next(task.CurrentState)
		if !ok {
			task.Status = TaskStatusDone
			task.UpdatedAt = r.clock.Now()
			if err := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
				return RunResult{}, err
			}
			if err := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskCompleted, map[string]string{
				"state": task.CurrentState,
			})); err != nil {
				return RunResult{}, err
			}
			break
		}

		if err := r.executePlugin(ctx, task, plugin, plugins.ExecutionContext{
			TaskID: task.ID,
			State:  task.CurrentState,
			Input:  cloneInput(task.Input),
		}); err != nil && !errors.Is(err, ErrYield) {
			item := dlq.New(r.ids.NewID("dlq"), task.ID, task.CurrentState, err)
			if dlqErr := r.checkpoints.EnqueueDLQ(ctx, item); dlqErr != nil {
				return RunResult{}, dlqErr
			}
			task.Status = TaskStatusFailed
			task.UpdatedAt = r.clock.Now()
			if updateErr := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); updateErr != nil {
				return RunResult{}, updateErr
			}
			if eventErr := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskFailed, map[string]string{
				"state": task.CurrentState,
				"error": err.Error(),
			})); eventErr != nil {
				return RunResult{}, eventErr
			}
			break
		}
		if err := r.renewLease(ctx, task.ID, lease.LeaseToken); err != nil {
			return RunResult{}, err
		}

		previous := task.CurrentState
		task.CurrentState = next.To
		task.CurrentAttempt++
		task.UpdatedAt = r.clock.Now()
		if err := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
			return RunResult{}, err
		}
		if err := r.events.AppendEvent(ctx, events.New(task.ID, events.StateTransitioned, map[string]string{
			"from": previous,
			"to":   task.CurrentState,
		})); err != nil {
			return RunResult{}, err
		}
		if err := r.renewLease(ctx, task.ID, lease.LeaseToken); err != nil {
			return RunResult{}, err
		}

		after, err := r.newCheckpoint(ctx, task.ID, checkpoint.AfterTransition, task.CurrentState)
		if err != nil {
			return RunResult{}, err
		}
		if err := r.checkpoints.CreateCheckpoint(ctx, after); err != nil {
			return RunResult{}, err
		}
	}

	if err := r.events.AppendEvent(ctx, events.New(task.ID, events.LeaseReleased, map[string]string{
		"lease_token": lease.LeaseToken,
		"worker_id":   lease.WorkerID,
	})); err != nil {
		return RunResult{}, err
	}
	eventsList, err := r.events.ListEvents(ctx, task.ID)
	if err != nil {
		return RunResult{}, err
	}
	checkpoints, err := r.checkpoints.ListCheckpoints(ctx, task.ID)
	if err != nil {
		return RunResult{}, err
	}
	dlqItems, err := r.checkpoints.ListDLQ(ctx, task.ID)
	if err != nil {
		return RunResult{}, err
	}
	return RunResult{
		Task:        task,
		Events:      eventsList,
		Checkpoints: checkpoints,
		DLQItems:    dlqItems,
	}, nil
}

func (r *Runtime) RestoreTask(ctx context.Context, req RestoreTaskRequest) (Task, error) {
	if req.TaskID == "" {
		return Task{}, errors.New("task ID is required")
	}
	if req.CheckpointID == "" {
		return Task{}, errors.New("checkpoint ID is required")
	}
	task, err := r.tasks.GetTask(ctx, req.TaskID)
	if err != nil {
		return Task{}, err
	}
	if task.Status == TaskStatusRunning {
		return Task{}, fmt.Errorf("task %q is running and cannot be restored until the active worker stops", task.ID)
	}
	cp, err := r.checkpoints.GetCheckpoint(ctx, req.TaskID, req.CheckpointID)
	if err != nil {
		return Task{}, err
	}
	if cp.TaskID != task.ID {
		return Task{}, fmt.Errorf("checkpoint %q does not belong to task %q", cp.ID, task.ID)
	}
	if err := r.validateCheckpointEvent(ctx, cp); err != nil {
		return Task{}, err
	}

	previousState := task.CurrentState
	previousStatus := task.Status
	task.CurrentState = cp.State
	task.Status = TaskStatusPaused
	task.UpdatedAt = r.clock.Now()
	if err := r.tasks.UpdateTask(ctx, task); err != nil {
		return Task{}, err
	}

	payload := map[string]string{
		"checkpoint_id":   cp.ID,
		"checkpoint_type": string(cp.Type),
		"last_event_id":   cp.LastEventID,
		"from_state":      previousState,
		"to_state":        task.CurrentState,
		"from_status":     string(previousStatus),
		"to_status":       string(task.Status),
	}
	if req.Reason != "" {
		payload["reason"] = req.Reason
	}
	if err := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskRestored, payload)); err != nil {
		return Task{}, err
	}
	return task, nil
}

func (r *Runtime) ResumeTask(ctx context.Context, req ResumeTaskRequest) (Task, error) {
	if req.TaskID == "" {
		return Task{}, errors.New("task ID is required")
	}
	task, err := r.tasks.GetTask(ctx, req.TaskID)
	if err != nil {
		return Task{}, err
	}
	if task.Status != TaskStatusPaused {
		return Task{}, fmt.Errorf("task %q is %s, only paused tasks can be resumed", task.ID, task.Status)
	}
	plugin := plugins.Lookup(task.PluginID)
	if plugin == nil {
		return Task{}, fmt.Errorf("plugin %q is not registered", task.PluginID)
	}
	manifest := plugin.Manifest()
	if task.PluginVersion != "" && manifest.Version != task.PluginVersion {
		return Task{}, fmt.Errorf("task %q requires plugin %s@%s, registered version is %s", task.ID, task.PluginID, task.PluginVersion, manifest.Version)
	}
	def := plugin.Definition()
	if err := fsm.ValidateDefinition(def); err != nil {
		return Task{}, fmt.Errorf("invalid plugin FSM: %w", err)
	}
	if !fsm.HasState(def, task.CurrentState) {
		return Task{}, fmt.Errorf("task %q cannot resume from undeclared state %q", task.ID, task.CurrentState)
	}

	previousStatus := task.Status
	task.Status = TaskStatusPending
	task.UpdatedAt = r.clock.Now()
	if err := r.tasks.UpdateTask(ctx, task); err != nil {
		return Task{}, err
	}

	payload := map[string]string{
		"state":       task.CurrentState,
		"from_status": string(previousStatus),
		"to_status":   string(task.Status),
		"plugin":      task.PluginID,
	}
	if req.Reason != "" {
		payload["reason"] = req.Reason
	}
	if err := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskResumed, payload)); err != nil {
		return Task{}, err
	}
	return task, nil
}

func (r *Runtime) RetryTask(ctx context.Context, req RetryTaskRequest) (Task, error) {
	if req.TaskID == "" {
		return Task{}, errors.New("task ID is required")
	}
	task, err := r.tasks.GetTask(ctx, req.TaskID)
	if err != nil {
		return Task{}, err
	}
	if task.Status != TaskStatusFailed {
		return Task{}, fmt.Errorf("task %q is %s, only failed tasks can be retried", task.ID, task.Status)
	}
	plugin := plugins.Lookup(task.PluginID)
	if plugin == nil {
		return Task{}, fmt.Errorf("plugin %q is not registered", task.PluginID)
	}
	manifest := plugin.Manifest()
	if task.PluginVersion != "" && manifest.Version != task.PluginVersion {
		return Task{}, fmt.Errorf("task %q requires plugin %s@%s, registered version is %s", task.ID, task.PluginID, task.PluginVersion, manifest.Version)
	}
	def := plugin.Definition()
	if err := fsm.ValidateDefinition(def); err != nil {
		return Task{}, fmt.Errorf("invalid plugin FSM: %w", err)
	}
	if !fsm.HasState(def, task.CurrentState) {
		return Task{}, fmt.Errorf("task %q cannot retry from undeclared state %q", task.ID, task.CurrentState)
	}

	previousStatus := task.Status
	task.Status = TaskStatusPending
	task.UpdatedAt = r.clock.Now()
	if err := r.tasks.UpdateTask(ctx, task); err != nil {
		return Task{}, err
	}

	payload := map[string]string{
		"state":       task.CurrentState,
		"from_status": string(previousStatus),
		"to_status":   string(task.Status),
		"plugin":      task.PluginID,
	}
	if req.Reason != "" {
		payload["reason"] = req.Reason
	}
	if err := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskRetried, payload)); err != nil {
		return Task{}, err
	}
	return task, nil
}

func (r *Runtime) CancelTask(ctx context.Context, req CancelTaskRequest) (Task, error) {
	if req.TaskID == "" {
		return Task{}, errors.New("task ID is required")
	}
	task, err := r.tasks.GetTask(ctx, req.TaskID)
	if err != nil {
		return Task{}, err
	}
	switch task.Status {
	case TaskStatusPending, TaskStatusPaused, TaskStatusFailed:
	case TaskStatusCanceled:
		return Task{}, fmt.Errorf("task %q is already canceled", task.ID)
	case TaskStatusRunning:
		return Task{}, fmt.Errorf("task %q is running and cannot be canceled without worker cancellation support", task.ID)
	case TaskStatusDone:
		return Task{}, fmt.Errorf("task %q is already done", task.ID)
	default:
		return Task{}, fmt.Errorf("task %q has unsupported status %s", task.ID, task.Status)
	}

	previousStatus := task.Status
	task.Status = TaskStatusCanceled
	task.UpdatedAt = r.clock.Now()
	if err := r.tasks.UpdateTask(ctx, task); err != nil {
		return Task{}, err
	}

	payload := map[string]string{
		"state":       task.CurrentState,
		"from_status": string(previousStatus),
		"to_status":   string(task.Status),
		"plugin":      task.PluginID,
	}
	if req.Reason != "" {
		payload["reason"] = req.Reason
	}
	if err := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskCanceled, payload)); err != nil {
		return Task{}, err
	}
	return task, nil
}

func (r *Runtime) executePlugin(ctx context.Context, task Task, plugin plugins.Plugin, execCtx plugins.ExecutionContext) error {
	inputHash := idempotency.Hash(task.ID, task.PluginID, task.PluginVersion, execCtx.State, stableInput(execCtx.Input))
	key := idempotency.Key("plugin.execute", task.ID, task.PluginID, task.PluginVersion, execCtx.State, inputHash)
	if existing, ok, err := r.invocations.GetInvocation(ctx, key); err != nil {
		return err
	} else if ok && existing.Status == idempotency.InvocationCompleted && existing.InputHash == inputHash {
		return r.events.AppendEvent(ctx, events.New(task.ID, events.InvocationDeduped, map[string]string{
			"invocation_key": key,
			"state":          execCtx.State,
			"operation":      "plugin.execute",
		}))
	}

	now := r.clock.Now()
	invocation := idempotency.Invocation{
		Key:       key,
		TaskID:    task.ID,
		State:     execCtx.State,
		Operation: "plugin.execute",
		InputHash: inputHash,
		Status:    idempotency.InvocationStarted,
		CreatedAt: now,
	}
	if err := r.invocations.SaveInvocation(ctx, invocation); err != nil {
		return err
	}
	if err := r.events.AppendEvent(ctx, events.New(task.ID, events.InvocationStarted, map[string]string{
		"invocation_key": key,
		"state":          execCtx.State,
		"operation":      invocation.Operation,
		"input_hash":     inputHash,
	})); err != nil {
		return err
	}

	if err := plugin.Execute(ctx, execCtx); err != nil {
		invocation.Status = idempotency.InvocationFailed
		invocation.Error = err.Error()
		invocation.CompletedAt = r.clock.Now()
		if saveErr := r.invocations.SaveInvocation(ctx, invocation); saveErr != nil {
			return saveErr
		}
		if eventErr := r.events.AppendEvent(ctx, events.New(task.ID, events.InvocationFailed, map[string]string{
			"invocation_key": key,
			"state":          execCtx.State,
			"operation":      invocation.Operation,
			"error":          err.Error(),
		})); eventErr != nil {
			return eventErr
		}
		return err
	}

	invocation.Status = idempotency.InvocationCompleted
	invocation.OutputHash = idempotency.Hash("ok")
	invocation.CompletedAt = r.clock.Now()
	if err := r.invocations.SaveInvocation(ctx, invocation); err != nil {
		return err
	}
	return r.events.AppendEvent(ctx, events.New(task.ID, events.InvocationDone, map[string]string{
		"invocation_key": key,
		"state":          execCtx.State,
		"operation":      invocation.Operation,
		"output_hash":    invocation.OutputHash,
	}))
}

func (r *Runtime) renewLease(ctx context.Context, taskID string, leaseToken string) error {
	lease, err := r.leases.RenewLease(ctx, taskID, leaseToken, r.clock.Now(), r.leaseTTL)
	if err != nil {
		return err
	}
	return r.events.AppendEvent(ctx, events.New(taskID, events.LeaseRenewed, map[string]string{
		"lease_token": lease.LeaseToken,
		"worker_id":   lease.WorkerID,
		"expires_at":  lease.ExpiresAt.Format(time.RFC3339Nano),
	}))
}

func (r *Runtime) newCheckpoint(ctx context.Context, taskID string, checkpointType checkpoint.Type, state string) (checkpoint.Checkpoint, error) {
	lastEventID, err := r.lastEventID(ctx, taskID)
	if err != nil {
		return checkpoint.Checkpoint{}, err
	}
	if lastEventID == "" {
		return checkpoint.Checkpoint{}, fmt.Errorf("cannot create checkpoint for task %q without event history", taskID)
	}
	return checkpoint.New(r.ids.NewID("chk"), taskID, checkpointType, state).WithLastEventID(lastEventID), nil
}

func (r *Runtime) validateCheckpointEvent(ctx context.Context, cp checkpoint.Checkpoint) error {
	if cp.LastEventID == "" {
		return fmt.Errorf("checkpoint %q has no event reference", cp.ID)
	}
	eventsList, err := r.events.ListEvents(ctx, cp.TaskID)
	if err != nil {
		return err
	}
	for _, event := range eventsList {
		if event.ID == cp.LastEventID {
			return nil
		}
	}
	return fmt.Errorf("checkpoint %q references missing event %q", cp.ID, cp.LastEventID)
}

func (r *Runtime) lastEventID(ctx context.Context, taskID string) (string, error) {
	eventsList, err := r.events.ListEvents(ctx, taskID)
	if err != nil {
		return "", err
	}
	if len(eventsList) == 0 {
		return "", nil
	}
	return eventsList[len(eventsList)-1].ID, nil
}

func stableInput(input map[string]string) string {
	if len(input) == 0 {
		return ""
	}
	keys := make([]string, 0, len(input))
	for key := range input {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var builder strings.Builder
	for _, key := range keys {
		builder.WriteString(key)
		builder.WriteByte('=')
		builder.WriteString(input[key])
		builder.WriteByte('\n')
	}
	return builder.String()
}

func cloneInput(input map[string]string) map[string]string {
	if input == nil {
		return map[string]string{}
	}
	next := make(map[string]string, len(input))
	for key, value := range input {
		next[key] = value
	}
	return next
}
