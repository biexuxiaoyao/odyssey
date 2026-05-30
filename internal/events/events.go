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
	TaskArchived      Type = "task.archived"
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
	ID             string
	TaskID         string
	Type           Type
	Payload        map[string]string
	CausationID    string // ID of the event that caused this one; "" for root events
	CorrelationID  string // shared ID linking causally-related event chains; "" if not tracked
	EventVersion   int    // schema version of this event type; 0 = unversioned
	TraceID        string // distributed trace ID for observability correlation; "" if not tracked
	ActorType      string // "system", "operator", "plugin"; "" for backwards compat
	ActorID        string // identity of the actor; "" for system
	CreatedAt      time.Time
}

func New(taskID string, eventType Type, payload map[string]string) Event {
	return Event{
		TaskID:       taskID,
		Type:         eventType,
		Payload:      clonePayload(payload),
		EventVersion: 1,
		CreatedAt:    time.Now().UTC(),
	}
}

func (e Event) WithCausationID(id string) Event {
	e.CausationID = id
	return e
}

func (e Event) WithCorrelationID(id string) Event {
	e.CorrelationID = id
	return e
}

func (e Event) WithTraceID(id string) Event {
	e.TraceID = id
	return e
}

func (e Event) WithActor(typ, id string) Event {
	e.ActorType = typ
	e.ActorID = id
	return e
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
