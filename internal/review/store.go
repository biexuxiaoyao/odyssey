package review

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type MemoryStore struct {
	mu        sync.RWMutex
	reviews   map[string]Review
	byTask    map[string][]string
	byWf      map[string][]string
	pending   map[string]bool
	idCounter int64
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		reviews: make(map[string]Review),
		byTask:  make(map[string][]string),
		byWf:    make(map[string][]string),
		pending: make(map[string]bool),
	}
}

func (s *MemoryStore) NewID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idCounter++
	return fmt.Sprintf("rev-%d-%d", time.Now().UnixNano(), s.idCounter)
}

func (s *MemoryStore) Create(_ context.Context, r Review) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.reviews[r.ID]; exists {
		return fmt.Errorf("review %q already exists", r.ID)
	}
	s.reviews[r.ID] = r
	s.byTask[r.TaskID] = append(s.byTask[r.TaskID], r.ID)
	if r.WorkflowID != "" {
		s.byWf[r.WorkflowID] = append(s.byWf[r.WorkflowID], r.ID)
	}
	if r.Status == StatusRequested {
		s.pending[r.ID] = true
	}
	return nil
}

func (s *MemoryStore) GetByID(_ context.Context, id string) (Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.reviews[id]
	if !ok {
		return Review{}, fmt.Errorf("review %q not found", id)
	}
	return r, nil
}

func (s *MemoryStore) ListByTask(_ context.Context, taskID string) ([]Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byTask[taskID]
	result := make([]Review, 0, len(ids))
	for _, id := range ids {
		if r, ok := s.reviews[id]; ok {
			result = append(result, r)
		}
	}
	return result, nil
}

func (s *MemoryStore) ListByWorkflow(_ context.Context, workflowID string) ([]Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byWf[workflowID]
	result := make([]Review, 0, len(ids))
	for _, id := range ids {
		if r, ok := s.reviews[id]; ok {
			result = append(result, r)
		}
	}
	return result, nil
}

func (s *MemoryStore) ListPending(_ context.Context) ([]Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Review, 0, len(s.pending))
	for id := range s.pending {
		if r, ok := s.reviews[id]; ok {
			result = append(result, r)
		}
	}
	return result, nil
}

func (s *MemoryStore) Update(_ context.Context, r Review) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.reviews[r.ID]; !exists {
		return fmt.Errorf("review %q not found", r.ID)
	}
	s.reviews[r.ID] = r
	if r.Status != StatusRequested {
		delete(s.pending, r.ID)
	} else {
		s.pending[r.ID] = true
	}
	return nil
}

type FileStore struct {
	mu        sync.RWMutex
	basePath  string
	reviews   map[string]Review
	byTask    map[string][]string
	byWf      map[string][]string
	pending   map[string]bool
	idCounter int64
}

func NewFileStore(basePath string) (*FileStore, error) {
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("create review store dir: %w", err)
	}
	s := &FileStore{
		basePath: basePath,
		reviews:  make(map[string]Review),
		byTask:   make(map[string][]string),
		byWf:     make(map[string][]string),
		pending:  make(map[string]bool),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *FileStore) load() error {
	entries, err := os.ReadDir(s.basePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.basePath, e.Name()))
		if err != nil {
			continue
		}
		var r Review
		if err := json.Unmarshal(data, &r); err != nil {
			continue
		}
		s.reviews[r.ID] = r
		s.byTask[r.TaskID] = append(s.byTask[r.TaskID], r.ID)
		if r.WorkflowID != "" {
			s.byWf[r.WorkflowID] = append(s.byWf[r.WorkflowID], r.ID)
		}
		if r.Status == StatusRequested {
			s.pending[r.ID] = true
		}
	}
	return nil
}

func (s *FileStore) NewID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idCounter++
	return fmt.Sprintf("rev-%d-%d", time.Now().UnixNano(), s.idCounter)
}

func (s *FileStore) Create(_ context.Context, r Review) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.reviews[r.ID]; exists {
		return fmt.Errorf("review %q already exists", r.ID)
	}
	s.reviews[r.ID] = r
	s.byTask[r.TaskID] = append(s.byTask[r.TaskID], r.ID)
	if r.WorkflowID != "" {
		s.byWf[r.WorkflowID] = append(s.byWf[r.WorkflowID], r.ID)
	}
	if r.Status == StatusRequested {
		s.pending[r.ID] = true
	}
	return s.persist(r)
}

func (s *FileStore) GetByID(_ context.Context, id string) (Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.reviews[id]
	if !ok {
		return Review{}, fmt.Errorf("review %q not found", id)
	}
	return r, nil
}

func (s *FileStore) ListByTask(_ context.Context, taskID string) ([]Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byTask[taskID]
	result := make([]Review, 0, len(ids))
	for _, id := range ids {
		if r, ok := s.reviews[id]; ok {
			result = append(result, r)
		}
	}
	return result, nil
}

func (s *FileStore) ListByWorkflow(_ context.Context, workflowID string) ([]Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byWf[workflowID]
	result := make([]Review, 0, len(ids))
	for _, id := range ids {
		if r, ok := s.reviews[id]; ok {
			result = append(result, r)
		}
	}
	return result, nil
}

func (s *FileStore) ListPending(_ context.Context) ([]Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Review, 0, len(s.pending))
	for id := range s.pending {
		if r, ok := s.reviews[id]; ok {
			result = append(result, r)
		}
	}
	return result, nil
}

func (s *FileStore) Update(_ context.Context, r Review) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.reviews[r.ID]; !exists {
		return fmt.Errorf("review %q not found", r.ID)
	}
	s.reviews[r.ID] = r
	if r.Status != StatusRequested {
		delete(s.pending, r.ID)
	} else {
		s.pending[r.ID] = true
	}
	return s.persist(r)
}

func (s *FileStore) persist(r Review) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.basePath, r.ID+".json"), data, 0644)
}
