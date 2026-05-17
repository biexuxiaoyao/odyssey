package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Store interface {
	NewID(prefix string) string

	CreateWorkflow(ctx context.Context, wf Workflow) error
	GetWorkflow(ctx context.Context, id string) (Workflow, error)
	ListWorkflows(ctx context.Context) ([]Workflow, error)
	UpdateWorkflow(ctx context.Context, wf Workflow) error
	DeleteWorkflow(ctx context.Context, id string) error

	AddEdge(ctx context.Context, edge Edge) error
	GetGraph(ctx context.Context, workflowID string) (TaskGraph, error)
	RemoveEdge(ctx context.Context, edgeID string) error
}

type MemoryStore struct {
	mu         sync.RWMutex
	workflows  map[string]Workflow
	edges      map[string][]Edge
	edgeIndex  map[string]Edge
	idCounter  int64
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		workflows: make(map[string]Workflow),
		edges:     make(map[string][]Edge),
		edgeIndex: make(map[string]Edge),
	}
}

func (s *MemoryStore) NewID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idCounter++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), s.idCounter)
}

func (s *MemoryStore) CreateWorkflow(_ context.Context, wf Workflow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.workflows[wf.ID]; exists {
		return fmt.Errorf("workflow %q already exists", wf.ID)
	}
	s.workflows[wf.ID] = wf
	return nil
}

func (s *MemoryStore) GetWorkflow(_ context.Context, id string) (Workflow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	wf, ok := s.workflows[id]
	if !ok {
		return Workflow{}, fmt.Errorf("workflow %q not found", id)
	}
	return wf, nil
}

func (s *MemoryStore) ListWorkflows(_ context.Context) ([]Workflow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Workflow, 0, len(s.workflows))
	for _, wf := range s.workflows {
		result = append(result, wf)
	}
	return result, nil
}

func (s *MemoryStore) UpdateWorkflow(_ context.Context, wf Workflow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.workflows[wf.ID]; !exists {
		return fmt.Errorf("workflow %q not found", wf.ID)
	}
	s.workflows[wf.ID] = wf
	return nil
}

func (s *MemoryStore) DeleteWorkflow(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.workflows, id)
	delete(s.edges, id)
	return nil
}

func (s *MemoryStore) AddEdge(_ context.Context, edge Edge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.workflows[edge.WorkflowID]; !exists {
		return fmt.Errorf("workflow %q not found", edge.WorkflowID)
	}
	for _, existing := range s.edges[edge.WorkflowID] {
		if existing.FromTaskID == edge.FromTaskID && existing.ToTaskID == edge.ToTaskID && existing.Type == edge.Type {
			return fmt.Errorf("duplicate edge from %q to %q with type %s", edge.FromTaskID, edge.ToTaskID, edge.Type)
		}
	}
	s.edges[edge.WorkflowID] = append(s.edges[edge.WorkflowID], edge)
	s.edgeIndex[edge.ID] = edge
	return nil
}

func (s *MemoryStore) GetGraph(_ context.Context, workflowID string) (TaskGraph, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	edges := s.edges[workflowID]
	if edges == nil {
		edges = []Edge{}
	}
	return TaskGraph{
		WorkflowID: workflowID,
		Edges:      append([]Edge{}, edges...),
	}, nil
}

func (s *MemoryStore) RemoveEdge(_ context.Context, edgeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	edge, ok := s.edgeIndex[edgeID]
	if !ok {
		return fmt.Errorf("edge %q not found", edgeID)
	}
	delete(s.edgeIndex, edgeID)
	edges := s.edges[edge.WorkflowID]
	for i, e := range edges {
		if e.ID == edgeID {
			s.edges[edge.WorkflowID] = append(edges[:i], edges[i+1:]...)
			break
		}
	}
	return nil
}

type FileStore struct {
	mu        sync.RWMutex
	basePath  string
	workflows map[string]Workflow
	edges     map[string][]Edge
	edgeIndex map[string]Edge
	idCounter int64
}

func NewFileStore(basePath string) (*FileStore, error) {
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("create workflow store dir: %w", err)
	}
	s := &FileStore{
		basePath:  basePath,
		workflows: make(map[string]Workflow),
		edges:     make(map[string][]Edge),
		edgeIndex: make(map[string]Edge),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *FileStore) load() error {
	wfDir := filepath.Join(s.basePath, "workflows")
	entries, err := os.ReadDir(wfDir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(wfDir, e.Name()))
		if err != nil {
			continue
		}
		var wf Workflow
		if err := json.Unmarshal(data, &wf); err != nil {
			continue
		}
		s.workflows[wf.ID] = wf
	}

	edgeDir := filepath.Join(s.basePath, "edges")
	entries, err = os.ReadDir(edgeDir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(edgeDir, e.Name()))
		if err != nil {
			continue
		}
		var edge Edge
		if err := json.Unmarshal(data, &edge); err != nil {
			continue
		}
		s.edges[edge.WorkflowID] = append(s.edges[edge.WorkflowID], edge)
		s.edgeIndex[edge.ID] = edge
	}
	return nil
}

func (s *FileStore) NewID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idCounter++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), s.idCounter)
}

func (s *FileStore) CreateWorkflow(ctx context.Context, wf Workflow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.workflows[wf.ID]; exists {
		return fmt.Errorf("workflow %q already exists", wf.ID)
	}
	s.workflows[wf.ID] = wf
	return s.persistWorkflow(wf)
}

func (s *FileStore) GetWorkflow(_ context.Context, id string) (Workflow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	wf, ok := s.workflows[id]
	if !ok {
		return Workflow{}, fmt.Errorf("workflow %q not found", id)
	}
	return wf, nil
}

func (s *FileStore) ListWorkflows(_ context.Context) ([]Workflow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Workflow, 0, len(s.workflows))
	for _, wf := range s.workflows {
		result = append(result, wf)
	}
	return result, nil
}

func (s *FileStore) UpdateWorkflow(_ context.Context, wf Workflow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.workflows[wf.ID]; !exists {
		return fmt.Errorf("workflow %q not found", wf.ID)
	}
	s.workflows[wf.ID] = wf
	return s.persistWorkflow(wf)
}

func (s *FileStore) DeleteWorkflow(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	edges := s.edges[id]
	for _, e := range edges {
		edgePath := filepath.Join(s.basePath, "edges", e.ID+".json")
		_ = os.Remove(edgePath)
		delete(s.edgeIndex, e.ID)
	}
	delete(s.workflows, id)
	delete(s.edges, id)
	wfPath := filepath.Join(s.basePath, "workflows", id+".json")
	_ = os.Remove(wfPath)
	return nil
}

func (s *FileStore) AddEdge(_ context.Context, edge Edge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.workflows[edge.WorkflowID]; !exists {
		return fmt.Errorf("workflow %q not found", edge.WorkflowID)
	}
	for _, existing := range s.edges[edge.WorkflowID] {
		if existing.FromTaskID == edge.FromTaskID && existing.ToTaskID == edge.ToTaskID && existing.Type == edge.Type {
			return fmt.Errorf("duplicate edge from %q to %q with type %s", edge.FromTaskID, edge.ToTaskID, edge.Type)
		}
	}
	s.edges[edge.WorkflowID] = append(s.edges[edge.WorkflowID], edge)
	s.edgeIndex[edge.ID] = edge
	return s.persistEdge(edge)
}

func (s *FileStore) GetGraph(_ context.Context, workflowID string) (TaskGraph, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	edges := s.edges[workflowID]
	if edges == nil {
		edges = []Edge{}
	}
	return TaskGraph{
		WorkflowID: workflowID,
		Edges:      append([]Edge{}, edges...),
	}, nil
}

func (s *FileStore) RemoveEdge(_ context.Context, edgeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	edge, ok := s.edgeIndex[edgeID]
	if !ok {
		return fmt.Errorf("edge %q not found", edgeID)
	}
	delete(s.edgeIndex, edgeID)
	edges := s.edges[edge.WorkflowID]
	for i, e := range edges {
		if e.ID == edgeID {
			s.edges[edge.WorkflowID] = append(edges[:i], edges[i+1:]...)
			break
		}
	}
	edgePath := filepath.Join(s.basePath, "edges", edgeID+".json")
	_ = os.Remove(edgePath)
	return nil
}

func (s *FileStore) persistWorkflow(wf Workflow) error {
	dir := filepath.Join(s.basePath, "workflows")
	_ = os.MkdirAll(dir, 0755)
	data, err := json.MarshalIndent(wf, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, wf.ID+".json"), data, 0644)
}

func (s *FileStore) persistEdge(edge Edge) error {
	dir := filepath.Join(s.basePath, "edges")
	_ = os.MkdirAll(dir, 0755)
	data, err := json.MarshalIndent(edge, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, edge.ID+".json"), data, 0644)
}
