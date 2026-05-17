package artifact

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
	artifacts map[string]Artifact
	byTask    map[string][]string
	byWf      map[string][]string
	idCounter int64
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		artifacts: make(map[string]Artifact),
		byTask:    make(map[string][]string),
		byWf:      make(map[string][]string),
	}
}

func (s *MemoryStore) NewID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idCounter++
	return fmt.Sprintf("art-%d-%d", time.Now().UnixNano(), s.idCounter)
}

func (s *MemoryStore) Create(_ context.Context, a Artifact) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.artifacts[a.ID]; exists {
		return fmt.Errorf("artifact %q already exists", a.ID)
	}
	s.artifacts[a.ID] = a
	s.byTask[a.TaskID] = append(s.byTask[a.TaskID], a.ID)
	if a.WorkflowID != "" {
		s.byWf[a.WorkflowID] = append(s.byWf[a.WorkflowID], a.ID)
	}
	return nil
}

func (s *MemoryStore) GetByID(_ context.Context, id string) (Artifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.artifacts[id]
	if !ok {
		return Artifact{}, fmt.Errorf("artifact %q not found", id)
	}
	return a, nil
}

func (s *MemoryStore) ListByTask(_ context.Context, taskID string) ([]Artifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byTask[taskID]
	result := make([]Artifact, 0, len(ids))
	for _, id := range ids {
		if a, ok := s.artifacts[id]; ok {
			result = append(result, a)
		}
	}
	return result, nil
}

func (s *MemoryStore) ListByWorkflow(_ context.Context, workflowID string) ([]Artifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byWf[workflowID]
	result := make([]Artifact, 0, len(ids))
	for _, id := range ids {
		if a, ok := s.artifacts[id]; ok {
			result = append(result, a)
		}
	}
	return result, nil
}

func (s *MemoryStore) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.artifacts[id]
	if !ok {
		return fmt.Errorf("artifact %q not found", id)
	}
	delete(s.artifacts, id)
	ids := s.byTask[a.TaskID]
	for i, aid := range ids {
		if aid == id {
			s.byTask[a.TaskID] = append(ids[:i], ids[i+1:]...)
			break
		}
	}
	if a.WorkflowID != "" {
		wfIDs := s.byWf[a.WorkflowID]
		for i, aid := range wfIDs {
			if aid == id {
				s.byWf[a.WorkflowID] = append(wfIDs[:i], wfIDs[i+1:]...)
				break
			}
		}
	}
	return nil
}

type FileStore struct {
	mu        sync.RWMutex
	basePath  string
	artifacts map[string]Artifact
	byTask    map[string][]string
	byWf      map[string][]string
	idCounter int64
}

func NewFileStore(basePath string) (*FileStore, error) {
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("create artifact store dir: %w", err)
	}
	s := &FileStore{
		basePath:  basePath,
		artifacts: make(map[string]Artifact),
		byTask:    make(map[string][]string),
		byWf:      make(map[string][]string),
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
		var a Artifact
		if err := json.Unmarshal(data, &a); err != nil {
			continue
		}
		s.artifacts[a.ID] = a
		s.byTask[a.TaskID] = append(s.byTask[a.TaskID], a.ID)
		if a.WorkflowID != "" {
			s.byWf[a.WorkflowID] = append(s.byWf[a.WorkflowID], a.ID)
		}
	}
	return nil
}

func (s *FileStore) NewID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idCounter++
	return fmt.Sprintf("art-%d-%d", time.Now().UnixNano(), s.idCounter)
}

func (s *FileStore) Create(_ context.Context, a Artifact) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.artifacts[a.ID]; exists {
		return fmt.Errorf("artifact %q already exists", a.ID)
	}
	s.artifacts[a.ID] = a
	s.byTask[a.TaskID] = append(s.byTask[a.TaskID], a.ID)
	if a.WorkflowID != "" {
		s.byWf[a.WorkflowID] = append(s.byWf[a.WorkflowID], a.ID)
	}
	return s.persist(a)
}

func (s *FileStore) GetByID(_ context.Context, id string) (Artifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.artifacts[id]
	if !ok {
		return Artifact{}, fmt.Errorf("artifact %q not found", id)
	}
	return a, nil
}

func (s *FileStore) ListByTask(_ context.Context, taskID string) ([]Artifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byTask[taskID]
	result := make([]Artifact, 0, len(ids))
	for _, id := range ids {
		if a, ok := s.artifacts[id]; ok {
			result = append(result, a)
		}
	}
	return result, nil
}

func (s *FileStore) ListByWorkflow(_ context.Context, workflowID string) ([]Artifact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.byWf[workflowID]
	result := make([]Artifact, 0, len(ids))
	for _, id := range ids {
		if a, ok := s.artifacts[id]; ok {
			result = append(result, a)
		}
	}
	return result, nil
}

func (s *FileStore) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.artifacts[id]
	if !ok {
		return fmt.Errorf("artifact %q not found", id)
	}
	delete(s.artifacts, id)
	ids := s.byTask[a.TaskID]
	for i, aid := range ids {
		if aid == id {
			s.byTask[a.TaskID] = append(ids[:i], ids[i+1:]...)
			break
		}
	}
	if a.WorkflowID != "" {
		wfIDs := s.byWf[a.WorkflowID]
		for i, aid := range wfIDs {
			if aid == id {
				s.byWf[a.WorkflowID] = append(wfIDs[:i], wfIDs[i+1:]...)
				break
			}
		}
	}
	path := filepath.Join(s.basePath, id+".json")
	_ = os.Remove(path)
	return nil
}

func (s *FileStore) persist(a Artifact) error {
	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.basePath, a.ID+".json"), data, 0644)
}
