package dlq

import "time"

// ActionType enumerates the available operator actions for a DLQ item.
type ActionType string

const (
	ActionRetry   ActionType = "retry"
	ActionPause   ActionType = "pause"
	ActionCancel  ActionType = "cancel"
	ActionRestore ActionType = "restore" // restore from checkpoint
	ActionResolve ActionType = "resolve" // mark as resolved without further action
)

// SuggestedAction describes an action available to the operator for a DLQ item.
type SuggestedAction struct {
	Action      ActionType `json:"action"`
	Label       string     `json:"label,omitempty"`
	Description string     `json:"description,omitempty"`
}

type Item struct {
	ID              string            `json:"id"`
	TaskID          string            `json:"taskId"`
	State           string            `json:"state"`
	Error           string            `json:"error"`
	RetryCount      int               `json:"retryCount"`
	Owner           string            `json:"owner,omitempty"`
	CheckpointID    string            `json:"checkpointId,omitempty"`
	SuggestedActions []SuggestedAction `json:"suggestedActions,omitempty"`
	CreatedAt       time.Time         `json:"createdAt"`
}

func New(id string, taskID string, state string, err error) Item {
	return Item{
		ID:        id,
		TaskID:    taskID,
		State:     state,
		Error:     err.Error(),
		CreatedAt: time.Now().UTC(),
	}
}

func (i Item) WithRetryCount(n int) Item {
	i.RetryCount = n
	return i
}

func (i Item) WithOwner(owner string) Item {
	i.Owner = owner
	return i
}

func (i Item) WithCheckpointID(cpID string) Item {
	i.CheckpointID = cpID
	return i
}

func (i Item) WithSuggestedActions(actions []SuggestedAction) Item {
	i.SuggestedActions = actions
	return i
}
