package store

import (
	"context"
	"fmt"
	"sync"

	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/dlq"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/runtime"
)

type MemoryStore struct {
	mu          sync.RWMutex
	tasks       map[string]runtime.Task
	events      map[string][]events.Event
	checkpoints map[string][]checkpoint.Checkpoint
	dlq         map[string][]dlq.Item
	invocations map[string]idempotency.Invocation
	nextEventID int
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		tasks:       map[string]runtime.Task{},
		events:      map[string][]events.Event{},
		checkpoints: map[string][]checkpoint.Checkpoint{},
		dlq:         map[string][]dlq.Item{},
		invocations: map[string]idempotency.Invocation{},
	}
}

func (s *MemoryStore) CreateTask(_ context.Context, task runtime.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.tasks[task.ID]; exists {
		return fmt.Errorf("task %q already exists", task.ID)
	}
	s.tasks[task.ID] = task.Clone()
	return nil
}

func (s *MemoryStore) GetTask(_ context.Context, taskID string) (runtime.Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, ok := s.tasks[taskID]
	if !ok {
		return runtime.Task{}, fmt.Errorf("task %q not found", taskID)
	}
	return task.Clone(), nil
}

func (s *MemoryStore) UpdateTask(_ context.Context, task runtime.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tasks[task.ID]; !ok {
		return fmt.Errorf("task %q not found", task.ID)
	}
	s.tasks[task.ID] = task.Clone()
	return nil
}

func (s *MemoryStore) AppendEvent(_ context.Context, event events.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextEventID++
	event.ID = fmt.Sprintf("evt_%d", s.nextEventID)
	s.events[event.TaskID] = append(s.events[event.TaskID], event)
	return nil
}

func (s *MemoryStore) ListEvents(_ context.Context, taskID string) ([]events.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]events.Event(nil), s.events[taskID]...), nil
}

func (s *MemoryStore) CreateCheckpoint(_ context.Context, cp checkpoint.Checkpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checkpoints[cp.TaskID] = append(s.checkpoints[cp.TaskID], cp)
	return nil
}

func (s *MemoryStore) GetCheckpoint(_ context.Context, taskID string, checkpointID string) (checkpoint.Checkpoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, cp := range s.checkpoints[taskID] {
		if cp.ID == checkpointID {
			return cp, nil
		}
	}
	return checkpoint.Checkpoint{}, fmt.Errorf("checkpoint %q not found for task %q", checkpointID, taskID)
}

func (s *MemoryStore) ListCheckpoints(_ context.Context, taskID string) ([]checkpoint.Checkpoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]checkpoint.Checkpoint(nil), s.checkpoints[taskID]...), nil
}

func (s *MemoryStore) EnqueueDLQ(_ context.Context, item dlq.Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dlq[item.TaskID] = append(s.dlq[item.TaskID], item)
	return nil
}

func (s *MemoryStore) ListDLQ(_ context.Context, taskID string) ([]dlq.Item, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]dlq.Item(nil), s.dlq[taskID]...), nil
}

func (s *MemoryStore) GetInvocation(_ context.Context, key string) (idempotency.Invocation, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	invocation, ok := s.invocations[key]
	return invocation, ok, nil
}

func (s *MemoryStore) SaveInvocation(_ context.Context, invocation idempotency.Invocation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invocations[invocation.Key] = invocation
	return nil
}
