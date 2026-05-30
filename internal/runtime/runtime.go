package runtime

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/dlq"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/review"
	"github.com/odyssey-ai/odyssey/internal/scheduler"
)

// traceKey is the context key for carrying a TraceID across runtime calls.
type traceKey struct{}

// WithTraceID returns a context carrying the given trace ID.
func WithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceKey{}, traceID)
}

// TraceIDFromContext extracts a trace ID from context, or returns "" if none.
func TraceIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(traceKey{}).(string); ok {
		return v
	}
	return ""
}

// newRunID generates a unique identifier for a runtime instance.
func newRunID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

type Checkpoint = checkpoint.Checkpoint

type TaskStore interface {
	CreateTask(context.Context, Task) error
	GetTask(context.Context, string) (Task, error)
	ListTasks(context.Context) ([]Task, error)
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
	ListInvocations(context.Context, string) ([]idempotency.Invocation, error)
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
	runID           string // unique runtime instance identifier, used as CorrelationID base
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
	Plugin      plugins.Plugin
	Input       map[string]string
	WorkflowID  string                 // optional workflow context
	Context     map[string]interface{} // optional initial durable task context
	RetryPolicy RetryPolicy            // optional per-task retry policy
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

type ArchiveTaskRequest struct {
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
		runID:          newRunID(),
	}
}

func (r *Runtime) SetLeaseTTL(d time.Duration) {
	if d > 0 {
		r.leaseTTL = d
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
		WorkflowID:    req.WorkflowID,
		Context:       cloneTaskContext(req.Context),
		RetryPolicy:   req.RetryPolicy,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := r.tasks.CreateTask(ctx, task); err != nil {
		return Task{}, err
	}
	if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskCreated, map[string]string{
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
		_ = r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.LeaseRejected, map[string]string{
			"worker_id": "odyssey-worker",
			"error":     err.Error(),
		}))
		return RunResult{}, err
	}
	defer func() {
		_ = r.leases.ReleaseLease(ctx, task.ID, lease.LeaseToken)
	}()
	if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.LeaseAcquired, map[string]string{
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
	if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskStarted, map[string]string{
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
			if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskFailed, map[string]string{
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
		before, err := r.newCheckpoint(ctx, task, checkpoint.BeforeTransition, task.CurrentState)
		if err != nil {
			return RunResult{}, err
		}
		if err := r.checkpoints.CreateCheckpoint(ctx, before); err != nil {
			return RunResult{}, err
		}
		task.CurrentCheckpointID = before.ID

		next, ok := engine.Next(task.CurrentState)
		if !ok {
			task.Status = TaskStatusDone
			task.UpdatedAt = r.clock.Now()
			if err := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
				return RunResult{}, err
			}
			if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskCompleted, map[string]string{
				"state": task.CurrentState,
			})); err != nil {
				return RunResult{}, err
			}
			break
		}

		ec := r.buildExecutionContext(task)
		if err := r.executePlugin(ctx, task, plugin, ec); err != nil && !errors.Is(err, ErrYield) {
		item := dlq.New(r.ids.NewID("dlq"), task.ID, task.CurrentState, err).
			WithRetryCount(task.CurrentAttempt).
			WithOwner("operator").
			WithSuggestedActions([]dlq.SuggestedAction{
				{Action: dlq.ActionRetry, Label: "Retry", Description: "Retry the task from current state"},
				{Action: dlq.ActionRestore, Label: "Restore", Description: "Restore from last checkpoint"},
				{Action: dlq.ActionCancel, Label: "Cancel", Description: "Cancel the task"},
			})
			if dlqErr := r.checkpoints.EnqueueDLQ(ctx, item); dlqErr != nil {
				return RunResult{}, dlqErr
			}
			task.Status = TaskStatusFailed
			task.UpdatedAt = r.clock.Now()
			if updateErr := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); updateErr != nil {
				return RunResult{}, updateErr
			}
			if eventErr := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskFailed, map[string]string{
				"state": task.CurrentState,
				"error": err.Error(),
			})); eventErr != nil {
				return RunResult{}, eventErr
			}
			break
		}
// Sync	// Sync plugin-mutated context back to durable Task.Context.
		task.Context = cloneTaskContext(ec.TaskContext)
		if err := r.tasks.UpdateTaskWithLease(ctx, task, lease.LeaseToken); err != nil {
			return RunResult{}, err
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
		if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.StateTransitioned, map[string]string{
			"from": previous,
			"to":   task.CurrentState,
		})); err != nil {
			return RunResult{}, err
		}
		if err := r.renewLease(ctx, task.ID, lease.LeaseToken); err != nil {
			return RunResult{}, err
		}

		after, err := r.newCheckpoint(ctx, task, checkpoint.AfterTransition, task.CurrentState)
		if err != nil {
			return RunResult{}, err
		}
		if err := r.checkpoints.CreateCheckpoint(ctx, after); err != nil {
			return RunResult{}, err
		}
		task.CurrentCheckpointID = after.ID
	}

	if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.LeaseReleased, map[string]string{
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
	if err := r.ValidateCheckpointIntegrityAtRestore(ctx, cp); err != nil {
		return Task{}, err
	}

	previousState := task.CurrentState
	previousStatus := task.Status
	task.CurrentState = cp.State
	task.Status = TaskStatusPaused
	task.UpdatedAt = r.clock.Now()
	// Restore durable task context from checkpoint snapshot.
	task.Context = cloneTaskContext(cp.ContextSnapshot)
	task.CurrentCheckpointID = cp.ID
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
	if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskRestored, payload)); err != nil {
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
	if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskResumed, payload)); err != nil {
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
	if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskRetried, payload)); err != nil {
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
	if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskCanceled, payload)); err != nil {
		return Task{}, err
	}
	return task, nil
}

func (r *Runtime) ArchiveTask(ctx context.Context, req ArchiveTaskRequest) (Task, error) {
	if req.TaskID == "" {
		return Task{}, errors.New("task ID is required")
	}
	task, err := r.tasks.GetTask(ctx, req.TaskID)
	if err != nil {
		return Task{}, err
	}
	switch task.Status {
	case TaskStatusDone, TaskStatusFailed, TaskStatusCanceled:
	case TaskStatusArchived:
		return Task{}, fmt.Errorf("task %q is already archived", task.ID)
	case TaskStatusPending:
		return Task{}, fmt.Errorf("task %q is pending and must be canceled before archiving", task.ID)
	case TaskStatusRunning:
		return Task{}, fmt.Errorf("task %q is running and must be canceled before archiving", task.ID)
	case TaskStatusPaused:
		return Task{}, fmt.Errorf("task %q is paused and must be canceled before archiving", task.ID)
	default:
		return Task{}, fmt.Errorf("task %q has unsupported status %s", task.ID, task.Status)
	}

	previousStatus := task.Status
	task.Status = TaskStatusArchived
	task.UpdatedAt = r.clock.Now()
	if err := r.tasks.UpdateTask(ctx, task); err != nil {
		return Task{}, err
	}

	payload := map[string]string{
		"from_status": string(previousStatus),
		"to_status":   string(task.Status),
		"plugin":      task.PluginID,
	}
	if req.Reason != "" {
		payload["reason"] = req.Reason
	}
	if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.TaskArchived, payload)); err != nil {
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
		return r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.InvocationDeduped, map[string]string{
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
	if err := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.InvocationStarted, map[string]string{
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
		if eventErr := r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.InvocationFailed, map[string]string{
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
	return r.events.AppendEvent(ctx, r.newEvent(ctx, task.ID, events.InvocationDone, map[string]string{
		"invocation_key": key,
		"state":          execCtx.State,
		"operation":      invocation.Operation,
		"output_hash":    invocation.OutputHash,
	}))
}

// newEvent creates an events.Event with automatic CausationID, CorrelationID, TraceID.
func (r *Runtime) newEvent(ctx context.Context, taskID string, eventType events.Type, payload map[string]string) events.Event {
	e := events.New(taskID, eventType, payload).
		WithCorrelationID(r.runID).
		WithActor("system", "runtime")
	if traceID := TraceIDFromContext(ctx); traceID != "" {
		e = e.WithTraceID(traceID)
	}
	lastID, _ := r.lastEventID(ctx, taskID)
	if lastID != "" {
		e = e.WithCausationID(lastID)
	}
	return e
}

func (r *Runtime) renewLease(ctx context.Context, taskID string, leaseToken string) error {
	lease, err := r.leases.RenewLease(ctx, taskID, leaseToken, r.clock.Now(), r.leaseTTL)
	if err != nil {
		return err
	}
	return r.events.AppendEvent(ctx, r.newEvent(ctx, taskID, events.LeaseRenewed, map[string]string{
		"lease_token": lease.LeaseToken,
		"worker_id":   lease.WorkerID,
		"expires_at":  lease.ExpiresAt.Format(time.RFC3339Nano),
	}))
}

func (r *Runtime) newCheckpoint(ctx context.Context, task Task, checkpointType checkpoint.Type, state string) (checkpoint.Checkpoint, error) {
	lastEventID, err := r.lastEventID(ctx, task.ID)
	if err != nil {
		return checkpoint.Checkpoint{}, err
	}
	if lastEventID == "" {
		return checkpoint.Checkpoint{}, fmt.Errorf("cannot create checkpoint for task %q without event history", task.ID)
	}

	// Capture event sequence count for ordering verification.
	lastSeq := 0
	if evts, err := r.events.ListEvents(ctx, task.ID); err == nil && len(evts) > 0 {
		lastSeq = len(evts)
	}

	// Collect in-flight invocation keys for recovery traceability.
	var invRefs []string
	if invs, err := r.invocations.ListInvocations(ctx, task.ID); err == nil {
		for _, inv := range invs {
			if inv.Status == idempotency.InvocationStarted {
				invRefs = append(invRefs, inv.Key)
			}
		}
	}

	cp := checkpoint.New(r.ids.NewID("chk"), task.ID, checkpointType, state).
		WithLastEventID(lastEventID).
		WithLastSequenceNo(lastSeq).
		WithFSMVersion("").
		WithPlugin(task.PluginID, task.PluginVersion).
		WithInvocationRefs(invRefs).
		WithCreatedBy("system")

	if task.Context != nil {
		cp.ContextSnapshot = make(map[string]interface{}, len(task.Context))
		for k, v := range task.Context {
			cp.ContextSnapshot[k] = v
		}
	}

	// Compute payload checksum for integrity verification.
	if cs, err := checksumCheckpoint(cp); err == nil {
		cp = cp.WithChecksum(cs)
	}

	return cp, nil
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

// ValidateCheckpointIntegrityAtRestore validates checkpoint integrity during restore.
func (r *Runtime) ValidateCheckpointIntegrityAtRestore(ctx context.Context, cp checkpoint.Checkpoint) error {
	return ValidateCheckpointIntegrity(cp)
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


// pluginArtifactClient adapts runtime.artifact.Store to plugins.ArtifactClient.
type pluginArtifactClient struct {
	store artifact.Store
}

func (c *pluginArtifactClient) ListByTask(ctx context.Context, taskID string) ([]plugins.ArtifactRef, error) {
	arts, err := c.store.ListByTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	refs := make([]plugins.ArtifactRef, 0, len(arts))
	for _, a := range arts {
		refs = append(refs, plugins.ArtifactRef{
			ID:     a.ID,
			Name:   a.Name,
			Type:   string(a.Type),
			TaskID: a.TaskID,
		})
	}
	return refs, nil
}

func (c *pluginArtifactClient) CreateArtifact(ctx context.Context, name, mediaType string, data []byte) (plugins.ArtifactRef, error) {
	return plugins.ArtifactRef{}, errors.New("CreateArtifact not available from base Runtime; use IntegratedRuntime")
}

var _ plugins.ArtifactWriter = (*pluginArtifactClient)(nil)

// pluginReviewClient adapts runtime.review.Store to plugins.ReviewClient.
type pluginReviewClient struct {
	store review.Store
}

func (c *pluginReviewClient) ListByTask(ctx context.Context, taskID string) ([]plugins.ReviewRef, error) {
	revs, err := c.store.ListByTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	refs := make([]plugins.ReviewRef, 0, len(revs))
	for _, r := range revs {
		refs = append(refs, plugins.ReviewRef{
			ID:     r.ID,
			TaskID: r.TaskID,
			Status: string(r.Status),
		})
	}
	return refs, nil
}

var _ plugins.ArtifactClient = (*pluginArtifactClient)(nil)
var _ plugins.ReviewClient = (*pluginReviewClient)(nil)

// buildExecutionContext constructs a plugins.ExecutionContext from a task.
func (r *Runtime) buildExecutionContext(task Task) plugins.ExecutionContext {
	taskCtx := cloneTaskContext(task.Context)
	if taskCtx == nil {
		taskCtx = make(map[string]interface{})
	}
	taskCtx["plugin_id"] = task.PluginID
	taskCtx["plugin_version"] = task.PluginVersion
	taskCtx["current_state"] = task.CurrentState
	taskCtx["attempt"] = task.CurrentAttempt

	return plugins.ExecutionContext{
		WorkflowID:  task.WorkflowID,
		TaskID:      task.ID,
		State:       task.CurrentState,
		Input:       cloneInput(task.Input),
		TaskContext: taskCtx,
	}
}

// checksumCheckpoint computes a SHA-256 checksum of the checkpoint's content-relevant fields.
func checksumCheckpoint(cp checkpoint.Checkpoint) (string, error) {
	sig := struct {
		ID              string           `json:"id"`
		TaskID          string           `json:"taskId"`
		Type            checkpoint.Type  `json:"type"`
		State           string           `json:"state"`
		LastEventID     string           `json:"lastEventId"`
		LastSequenceNo  int              `json:"lastSequenceNo"`
		PluginID        string           `json:"pluginId"`
		PluginVersion   string           `json:"pluginVersion"`
		KnowledgeVersion string          `json:"knowledgeVersion"`
	}{
		ID:              cp.ID,
		TaskID:          cp.TaskID,
		Type:            cp.Type,
		State:           cp.State,
		LastEventID:     cp.LastEventID,
		LastSequenceNo:  cp.LastSequenceNo,
		PluginID:        cp.PluginID,
		PluginVersion:   cp.PluginVersion,
		KnowledgeVersion: cp.KnowledgeVersion,
	}
	b, err := json.Marshal(sig)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

// ValidateCheckpointIntegrity verifies the checkpoint's payload checksum.
func ValidateCheckpointIntegrity(cp checkpoint.Checkpoint) error {
	if cp.Checksum == "" {
		return nil
	}
	got, err := checksumCheckpoint(cp)
	if err != nil {
		return fmt.Errorf("checksum computation failed: %w", err)
	}
	if got != cp.Checksum {
		return fmt.Errorf("checkpoint %q checksum mismatch: got %q, want %q", cp.ID, got, cp.Checksum)
	}
	return nil
}

// newCheckpointWithTaskID is a convenience wrapper for callers without a Task object.
func (r *Runtime) newCheckpointWithTaskID(ctx context.Context, tid string, checkpointType checkpoint.Type, state string) (checkpoint.Checkpoint, error) {
	return r.newCheckpoint(ctx, Task{ID: tid, PluginID: "", PluginVersion: ""}, checkpointType, state)
}
