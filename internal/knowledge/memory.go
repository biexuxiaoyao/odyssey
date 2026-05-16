package knowledge

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// MemoryStore is an in-memory implementation of the knowledge Store interface
type MemoryStore struct {
	mu       sync.RWMutex
	versions map[string]Version
	records  map[string][]Record // versionID -> records
}

// NewMemoryStore creates a new in-memory knowledge store
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		versions: make(map[string]Version),
		records:  make(map[string][]Record),
	}
}

// CreateVersion stores a new knowledge version
func (s *MemoryStore) CreateVersion(_ context.Context, version Version) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.versions[version.ID]; exists {
		return fmt.Errorf("version %q already exists", version.ID)
	}

	s.versions[version.ID] = version
	s.records[version.ID] = []Record{}
	return nil
}

// GetVersion retrieves a knowledge version by ID
func (s *MemoryStore) GetVersion(_ context.Context, versionID string) (Version, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	version, ok := s.versions[versionID]
	if !ok {
		return Version{}, fmt.Errorf("version %q not found", versionID)
	}
	return version, nil
}

// GetLatestVersion retrieves the latest version for a task
func (s *MemoryStore) GetLatestVersion(_ context.Context, taskID string) (Version, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var latest Version
	var latestTime time.Time

	for _, version := range s.versions {
		if version.TaskID == taskID {
			if version.CreatedAt.After(latestTime) {
				latest = version
				latestTime = version.CreatedAt
			}
		}
	}

	if latest.ID == "" {
		return Version{}, fmt.Errorf("no versions found for task %q", taskID)
	}

	return latest, nil
}

// UpdateVersion replaces an existing knowledge version.
func (s *MemoryStore) UpdateVersion(_ context.Context, version Version) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.versions[version.ID]; !ok {
		return fmt.Errorf("version %q not found", version.ID)
	}

	s.versions[version.ID] = version
	return nil
}

// FreezeVersion marks a version as immutable
func (s *MemoryStore) FreezeVersion(_ context.Context, versionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	version, ok := s.versions[versionID]
	if !ok {
		return fmt.Errorf("version %q not found", versionID)
	}

	version.Frozen = true
	s.versions[versionID] = version
	return nil
}

// CreateRecord stores a new knowledge record
func (s *MemoryStore) CreateRecord(_ context.Context, record Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check if version exists
	if _, ok := s.versions[record.KnowledgeVersionID]; !ok {
		return fmt.Errorf("version %q not found", record.KnowledgeVersionID)
	}

	s.records[record.KnowledgeVersionID] = append(s.records[record.KnowledgeVersionID], record)
	return nil
}

// GetRecordsByVersion retrieves all records for a version
func (s *MemoryStore) GetRecordsByVersion(_ context.Context, versionID string) ([]Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	records, ok := s.records[versionID]
	if !ok {
		return nil, fmt.Errorf("version %q not found", versionID)
	}

	// Return a copy
	result := make([]Record, len(records))
	copy(result, records)
	return result, nil
}

// GetRecord retrieves a specific record by entity type and ID
func (s *MemoryStore) GetRecord(_ context.Context, versionID string, entityType string, entityID string) (Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	records, ok := s.records[versionID]
	if !ok {
		return Record{}, fmt.Errorf("version %q not found", versionID)
	}

	for _, record := range records {
		if record.EntityType == entityType && record.EntityID == entityID {
			return record, nil
		}
	}

	return Record{}, fmt.Errorf("record not found: %s/%s", entityType, entityID)
}
