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
		before := checkpoint.New(r.ids.NewID("chk"), task.ID, checkpoint.BeforeTransition, task.CurrentState)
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

		after := checkpoint.New(r.ids.NewID("chk"), task.ID, checkpoint.AfterTransition, task.CurrentState)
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
