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
)

type Task struct {
	ID             string
	PluginID       string
	PluginVersion  string
	Status         TaskStatus
	CurrentState   string
	CurrentAttempt int
	Input          map[string]string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (t Task) Clone() Task {
	next := t
	next.Input = make(map[string]string, len(t.Input))
	for key, value := range t.Input {
		next.Input[key] = value
	}
	return next
}
