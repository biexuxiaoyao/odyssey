package runtime

import (
	"errors"
	"time"
)

var ErrYield = errors.New("yield")

type TaskStatus string

const (
	TaskStatusPending  TaskStatus = "pending"
	TaskStatusRunning  TaskStatus = "running"
	TaskStatusPaused   TaskStatus = "paused"
	TaskStatusFailed   TaskStatus = "failed"
	TaskStatusCanceled TaskStatus = "canceled"
	TaskStatusDone     TaskStatus = "done"
	TaskStatusArchived TaskStatus = "archived"
)

// RetryPolicy controls automatic retry behavior for a task.
// Zero value means "use runtime defaults" (global Config.MaxRetries/RetryDelay).
type RetryPolicy struct {
	MaxRetries int           // maximum number of automatic retries; 0 = use default
	RetryDelay time.Duration // delay between retries; 0 = use default
}

type Task struct {
	ID                  string
	PluginID            string
	PluginVersion       string
	Status              TaskStatus
	CurrentState        string
	CurrentAttempt      int
	Input               map[string]string
	WorkflowID          string                 // optional; set when task belongs to a workflow
	Context             map[string]interface{} // durable task context, persisted with checkpoint snapshots
	CurrentCheckpointID string                 // ID of the most recent checkpoint created for this task
	RetryPolicy         RetryPolicy            // per-task retry policy; zero value = use runtime defaults
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

func (t Task) Clone() Task {
	next := t
	next.Input = make(map[string]string, len(t.Input))
	for key, value := range t.Input {
		next.Input[key] = value
	}
	next.Context = cloneTaskContext(t.Context)
	return next
}

func cloneTaskContext(ctx map[string]interface{}) map[string]interface{} {
	if ctx == nil {
		return nil
	}
	next := make(map[string]interface{}, len(ctx))
	for k, v := range ctx {
		next[k] = v
	}
	return next
}
