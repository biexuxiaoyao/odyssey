package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

const fileStoreVersion = 1

type FileStore struct {
	mu   sync.Mutex
	path string
	data fileStoreData
}

type fileStoreData struct {
	Version     int                                `json:"version"`
	Tasks       map[string]runtime.Task            `json:"tasks"`
	Events      map[string][]events.Event          `json:"events"`
	Checkpoints map[string][]checkpoint.Checkpoint `json:"checkpoints"`
	DLQ         map[string][]dlq.Item              `json:"dlq"`
	Invocations map[string]idempotency.Invocation  `json:"invocations"`
	Leases      map[string]scheduler.Lease         `json:"leases"`
	NextEventID int                                `json:"next_event_id"`
}

func NewFileStore(dir string) (*FileStore, error) {
	if dir == "" {
		return nil, errors.New("store dir is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	store := &FileStore{
		path: filepath.Join(dir, "odyssey-store.json"),
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *FileStore) CreateTask(_ context.Context, task runtime.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.data.Tasks[task.ID]; exists {
		return fmt.Errorf("task %q already exists", task.ID)
	}
	s.data.Tasks[task.ID] = task.Clone()
	return s.flush()
}

func (s *FileStore) GetTask(_ context.Context, taskID string) (runtime.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	task, ok := s.data.Tasks[taskID]
	if !ok {
		return runtime.Task{}, fmt.Errorf("task %q not found", taskID)
	}
	return task.Clone(), nil
}

func (s *FileStore) ListTasks(_ context.Context) ([]runtime.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tasks := make([]runtime.Task, 0, len(s.data.Tasks))
	for _, task := range s.data.Tasks {
		tasks = append(tasks, task.Clone())
	}
	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].CreatedAt.Before(tasks[j].CreatedAt)
	})
	return tasks, nil
}

func (s *FileStore) UpdateTask(_ context.Context, task runtime.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data.Tasks[task.ID]; !ok {
		return fmt.Errorf("task %q not found", task.ID)
	}
	s.data.Tasks[task.ID] = task.Clone()
	return s.flush()
}

func (s *FileStore) UpdateTaskWithLease(_ context.Context, task runtime.Task, leaseToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data.Tasks[task.ID]; !ok {
		return fmt.Errorf("task %q not found", task.ID)
	}
	lease, ok := s.data.Leases[task.ID]
	if !ok {
		return fmt.Errorf("task %q has no active lease", task.ID)
	}
	if lease.LeaseToken != leaseToken {
		return fmt.Errorf("stale lease token for task %q", task.ID)
	}
	s.data.Tasks[task.ID] = task.Clone()
	return s.flush()
}

func (s *FileStore) AppendEvent(_ context.Context, event events.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.NextEventID++
	event.ID = fmt.Sprintf("evt_%d", s.data.NextEventID)
	s.data.Events[event.TaskID] = append(s.data.Events[event.TaskID], event)
	return s.flush()
}

func (s *FileStore) ListEvents(_ context.Context, taskID string) ([]events.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]events.Event(nil), s.data.Events[taskID]...), nil
}

func (s *FileStore) CreateCheckpoint(_ context.Context, cp checkpoint.Checkpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Checkpoints[cp.TaskID] = append(s.data.Checkpoints[cp.TaskID], cp)
	return s.flush()
}

func (s *FileStore) GetCheckpoint(_ context.Context, taskID string, checkpointID string) (checkpoint.Checkpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, cp := range s.data.Checkpoints[taskID] {
		if cp.ID == checkpointID {
			return cp, nil
		}
	}
	return checkpoint.Checkpoint{}, fmt.Errorf("checkpoint %q not found for task %q", checkpointID, taskID)
}

func (s *FileStore) ListCheckpoints(_ context.Context, taskID string) ([]checkpoint.Checkpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]checkpoint.Checkpoint(nil), s.data.Checkpoints[taskID]...), nil
}

func (s *FileStore) EnqueueDLQ(_ context.Context, item dlq.Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.DLQ[item.TaskID] = append(s.data.DLQ[item.TaskID], item)
	return s.flush()
}

func (s *FileStore) ListDLQ(_ context.Context, taskID string) ([]dlq.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]dlq.Item(nil), s.data.DLQ[taskID]...), nil
}

func (s *FileStore) GetInvocation(_ context.Context, key string) (idempotency.Invocation, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	invocation, ok := s.data.Invocations[key]
	return invocation, ok, nil
}

func (s *FileStore) SaveInvocation(_ context.Context, invocation idempotency.Invocation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Invocations[invocation.Key] = invocation
	return s.flush()
}

func (s *FileStore) ListInvocations(_ context.Context, taskID string) ([]idempotency.Invocation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	invocations := make([]idempotency.Invocation, 0)
	for _, invocation := range s.data.Invocations {
		if invocation.TaskID == taskID {
			invocations = append(invocations, invocation)
		}
	}
	sort.Slice(invocations, func(i, j int) bool {
		return invocations[i].CreatedAt.Before(invocations[j].CreatedAt)
	})
	return invocations, nil
}

func (s *FileStore) AcquireLease(_ context.Context, lease scheduler.Lease, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.data.Leases[lease.TaskID]; ok && !existing.IsExpired(now) && existing.LeaseToken != lease.LeaseToken {
		return fmt.Errorf("task %q already leased by %s", lease.TaskID, existing.WorkerID)
	}
	s.data.Leases[lease.TaskID] = lease
	return s.flush()
}

func (s *FileStore) RenewLease(_ context.Context, taskID string, leaseToken string, now time.Time, ttl time.Duration) (scheduler.Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.data.Leases[taskID]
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
	s.data.Leases[taskID] = renewed
	return renewed, s.flush()
}

func (s *FileStore) ReleaseLease(_ context.Context, taskID string, leaseToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.data.Leases[taskID]
	if !ok {
		return nil
	}
	if existing.LeaseToken != leaseToken {
		return fmt.Errorf("stale lease token for task %q", taskID)
	}
	delete(s.data.Leases, taskID)
	return s.flush()
}

func (s *FileStore) load() error {
	s.data = newFileStoreData()
	bytes, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s.flush()
	}
	if err != nil {
		return err
	}
	if len(bytes) == 0 {
		return s.flush()
	}
	if err := json.Unmarshal(bytes, &s.data); err != nil {
		return fmt.Errorf("decode file store: %w", err)
	}
	s.data.ensure()
	return nil
}

func (s *FileStore) flush() error {
	s.data.Version = fileStoreVersion
	s.data.ensure()
	bytes, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, bytes, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func newFileStoreData() fileStoreData {
	data := fileStoreData{Version: fileStoreVersion}
	data.ensure()
	return data
}

func (d *fileStoreData) ensure() {
	if d.Tasks == nil {
		d.Tasks = map[string]runtime.Task{}
	}
	if d.Events == nil {
		d.Events = map[string][]events.Event{}
	}
	if d.Checkpoints == nil {
		d.Checkpoints = map[string][]checkpoint.Checkpoint{}
	}
	if d.DLQ == nil {
		d.DLQ = map[string][]dlq.Item{}
	}
	if d.Invocations == nil {
		d.Invocations = map[string]idempotency.Invocation{}
	}
	if d.Leases == nil {
		d.Leases = map[string]scheduler.Lease{}
	}
}
