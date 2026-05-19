package events

import "time"

type Type string

const (
	TaskCreated       Type = "task.created"
	TaskStarted       Type = "task.started"
	TaskCanceled      Type = "task.canceled"
	TaskCompleted     Type = "task.completed"
	TaskFailed        Type = "task.failed"
	TaskPaused        Type = "task.paused"
	TaskRestored      Type = "task.restored"
	TaskResumed       Type = "task.resumed"
	TaskRetried       Type = "task.retried"
	StateTransitioned Type = "state.transitioned"
	InvocationStarted Type = "invocation.started"
	InvocationDeduped Type = "invocation.deduped"
	InvocationDone    Type = "invocation.completed"
	InvocationFailed  Type = "invocation.failed"
	LeaseAcquired     Type = "lease.acquired"
	LeaseRenewed      Type = "lease.renewed"
	LeaseReleased     Type = "lease.released"
	LeaseRejected     Type = "lease.rejected"
	ArtifactCreated   Type = "artifact.created"
	ReviewRequested   Type = "review.requested"
	ReviewApproved    Type = "review.approved"
	ReviewRejected    Type = "review.rejected"
	WatcherTriggered  Type = "watcher.triggered"
)

type Event struct {
	ID        string
	TaskID    string
	Type      Type
	Payload   map[string]string
	CreatedAt time.Time
}

func New(taskID string, eventType Type, payload map[string]string) Event {
	return Event{
		TaskID:    taskID,
		Type:      eventType,
		Payload:   clonePayload(payload),
		CreatedAt: time.Now().UTC(),
	}
}

func clonePayload(payload map[string]string) map[string]string {
	if payload == nil {
		return map[string]string{}
	}
	next := make(map[string]string, len(payload))
	for key, value := range payload {
		next[key] = value
	}
	return next
}
