package runtime

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/dlq"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/plugins"
)

type TaskStore interface {
	CreateTask(context.Context, Task) error
	GetTask(context.Context, string) (Task, error)
	UpdateTask(context.Context, Task) error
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

type Runtime struct {
	tasks       TaskStore
	events      EventStore
	checkpoints CheckpointStore
	ids         IDGenerator
	clock       Clock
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

func New(tasks TaskStore, events EventStore, checkpoints CheckpointStore) *Runtime {
	return &Runtime{
		tasks:       tasks,
		events:      events,
		checkpoints: checkpoints,
		ids:         RandomIDGenerator{},
		clock:       SystemClock{},
	}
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
	if err := r.tasks.UpdateTask(ctx, task); err != nil {
		return RunResult{}, err
	}
	if err := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskStarted, map[string]string{
		"state": task.CurrentState,
	})); err != nil {
		return RunResult{}, err
	}

	for task.Status == TaskStatusRunning {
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
			if err := r.tasks.UpdateTask(ctx, task); err != nil {
				return RunResult{}, err
			}
			if err := r.events.AppendEvent(ctx, events.New(task.ID, events.TaskCompleted, map[string]string{
				"state": task.CurrentState,
			})); err != nil {
				return RunResult{}, err
			}
			break
		}

		if err := plugin.Execute(ctx, plugins.ExecutionContext{
			TaskID: task.ID,
			State:  task.CurrentState,
			Input:  cloneInput(task.Input),
		}); err != nil {
			item := dlq.New(r.ids.NewID("dlq"), task.ID, task.CurrentState, err)
			if dlqErr := r.checkpoints.EnqueueDLQ(ctx, item); dlqErr != nil {
				return RunResult{}, dlqErr
			}
			task.Status = TaskStatusFailed
			task.UpdatedAt = r.clock.Now()
			if updateErr := r.tasks.UpdateTask(ctx, task); updateErr != nil {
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

		previous := task.CurrentState
		task.CurrentState = next.To
		task.CurrentAttempt++
		task.UpdatedAt = r.clock.Now()
		if err := r.tasks.UpdateTask(ctx, task); err != nil {
			return RunResult{}, err
		}
		if err := r.events.AppendEvent(ctx, events.New(task.ID, events.StateTransitioned, map[string]string{
			"from": previous,
			"to":   task.CurrentState,
		})); err != nil {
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
