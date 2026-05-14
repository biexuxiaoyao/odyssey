package checkpoint

import "time"

type Type string

const (
	BeforeTransition Type = "before_transition"
	AfterTransition  Type = "after_transition"
)

type Checkpoint struct {
	ID        string
	TaskID    string
	Type      Type
	State     string
	CreatedAt time.Time
}

func New(id string, taskID string, checkpointType Type, state string) Checkpoint {
	return Checkpoint{
		ID:        id,
		TaskID:    taskID,
		Type:      checkpointType,
		State:     state,
		CreatedAt: time.Now().UTC(),
	}
}
