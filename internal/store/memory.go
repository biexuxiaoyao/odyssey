package store

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/dlq"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/scheduler"
)

type MemoryStore struct {
	mu          sync.RWMutex
	tasks       map[string]runtime.Task
	events      map[string][]events.Event
	checkpoints map[string][]checkpoint.Checkpoint
	dlq         map[string][]dlq.Item
	invocations map[string]idempotency.Invocation
	leases      map[string]scheduler.Lease
	nextEventID int
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		tasks:       map[string]runtime.Task{},
		events:      map[string][]events.Event{},
		checkpoints: map[string][]checkpoint.Checkpoint{},
		dlq:         map[string][]dlq.Item{},
		invocations: map[string]idempotency.Invocation{},
		leases:      map[string]scheduler.Lease{},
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

func (s *MemoryStore) ListTasks(_ context.Context) ([]runtime.Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make([]runtime.Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		tasks = append(tasks, task.Clone())
	}
	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].CreatedAt.Before(tasks[j].CreatedAt)
	})
	return tasks, nil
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

func (s *MemoryStore) UpdateTaskWithLease(_ context.Context, task runtime.Task, leaseToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tasks[task.ID]; !ok {
		return fmt.Errorf("task %q not found", task.ID)
	}
	lease, ok := s.leases[task.ID]
	if !ok {
		return fmt.Errorf("task %q has no active lease", task.ID)
	}
	if lease.LeaseToken != leaseToken {
		return fmt.Errorf("stale lease token for task %q", task.ID)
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

func (s *MemoryStore) ListInvocations(_ context.Context, taskID string) ([]idempotency.Invocation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	invocations := make([]idempotency.Invocation, 0)
	for _, invocation := range s.invocations {
		if invocation.TaskID == taskID {
			invocations = append(invocations, invocation)
		}
	}
	sort.Slice(invocations, func(i, j int) bool {
		return invocations[i].CreatedAt.Before(invocations[j].CreatedAt)
	})
	return invocations, nil
}

func (s *MemoryStore) AcquireLease(_ context.Context, lease scheduler.Lease, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.leases[lease.TaskID]; ok && !existing.IsExpired(now) && existing.LeaseToken != lease.LeaseToken {
		return fmt.Errorf("task %q already leased by %s", lease.TaskID, existing.WorkerID)
	}
	s.leases[lease.TaskID] = lease
	return nil
}

func (s *MemoryStore) RenewLease(_ context.Context, taskID string, leaseToken string, now time.Time, ttl time.Duration) (scheduler.Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.leases[taskID]
	if !ok {
		return scheduler.Lease{}, fmt.Errorf("task %q has no active lease", taskID)
	}
	if existing.LeaseToken != leaseToken {
		return scheduler.Lease{}, fmt.Errorf("stale lease token for task %q", taskID)
	}
	if existing.IsExpired(now) {
		return scheduler.Lease{}, fmt.Errorf("lease for task %q expired", taskID)
	}
	renewed := existing.Renew(now, ttl)
	s.leases[taskID] = renewed
	return renewed, nil
}

func (s *MemoryStore) ReleaseLease(_ context.Context, taskID string, leaseToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.leases[taskID]
	if !ok {
		return nil
	}
	if existing.LeaseToken != leaseToken {
		return fmt.Errorf("stale lease token for task %q", taskID)
	}
	delete(s.leases, taskID)
	return nil
}
