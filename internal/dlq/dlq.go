package dlq

import "time"

type Item struct {
	ID        string
	TaskID    string
	State     string
	Error     string
	CreatedAt time.Time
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
