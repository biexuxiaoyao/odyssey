package watcher

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// MemoryStore is an in-memory implementation of Store.
type MemoryStore struct {
	mu           sync.RWMutex
	rules        map[string]Rule
	triggers     map[string][]TriggerRecord
	triggeredSet map[string]bool // key: "ruleID|eventType|taskID"
	idCounter    int64
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		rules:        make(map[string]Rule),
		triggers:     make(map[string][]TriggerRecord),
		triggeredSet: make(map[string]bool),
	}
}

func (s *MemoryStore) NewID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idCounter++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), s.idCounter)
}

func (s *MemoryStore) CreateRule(_ context.Context, r Rule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.rules[r.ID]; exists {
		return fmt.Errorf("watcher rule %q already exists", r.ID)
	}
	s.rules[r.ID] = r
	s.triggers[r.ID] = []TriggerRecord{}
	return nil
}

func (s *MemoryStore) GetRule(_ context.Context, id string) (Rule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.rules[id]
	if !ok {
		return Rule{}, fmt.Errorf("watcher rule %q not found", id)
	}
	return r, nil
}

func (s *MemoryStore) ListRules(_ context.Context) ([]Rule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Rule, 0, len(s.rules))
	for _, r := range s.rules {
		result = append(result, r)
	}
	return result, nil
}

func (s *MemoryStore) UpdateRule(_ context.Context, r Rule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.rules[r.ID]; !exists {
		return fmt.Errorf("watcher rule %q not found", r.ID)
	}
	s.rules[r.ID] = r
	return nil
}

func (s *MemoryStore) DeleteRule(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.rules[id]; !exists {
		return fmt.Errorf("watcher rule %q not found", id)
	}
	delete(s.rules, id)
	delete(s.triggers, id)
	return nil
}

func (s *MemoryStore) RecordTrigger(_ context.Context, rec TriggerRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.triggers[rec.RuleID] = append(s.triggers[rec.RuleID], rec)
	if rec.Status == TriggerSuccess {
		s.triggeredSet[triggerKey(rec.RuleID, rec.EventType, rec.TaskID)] = true
	}
	return nil
}

func (s *MemoryStore) IsTriggered(_ context.Context, ruleID, eventType, taskID string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.triggeredSet[triggerKey(ruleID, eventType, taskID)], nil
}

func (s *MemoryStore) ListTriggersByRule(_ context.Context, ruleID string) ([]TriggerRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	recs := s.triggers[ruleID]
	result := make([]TriggerRecord, len(recs))
	copy(result, recs)
	return result, nil
}

func (s *MemoryStore) ListTriggers(_ context.Context) ([]TriggerRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]TriggerRecord, 0)
	for _, recs := range s.triggers {
		result = append(result, recs...)
	}
	return result, nil
}

func (s *MemoryStore) ListTriggersPage(_ context.Context, ruleID string, limit, offset int) ([]TriggerRecord, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []TriggerRecord
	if ruleID != "" {
		recs := s.triggers[ruleID]
		all = make([]TriggerRecord, len(recs))
		copy(all, recs)
	} else {
		for _, recs := range s.triggers {
			all = append(all, recs...)
		}
	}

	// Reverse chronological order (newest first)
	sortTriggerRecordsDesc(all)

	total := len(all)
	if offset >= total {
		return nil, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return all[offset:end], total, nil
}

// FileStore persists rules and trigger records to disk.
type FileStore struct {
	mu           sync.RWMutex
	basePath     string
	rules        map[string]Rule
	triggers     map[string][]TriggerRecord
	triggeredSet map[string]bool
	idCounter    int64
}

func NewFileStore(basePath string) (*FileStore, error) {
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("create watcher store dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(basePath, "rules"), 0755); err != nil {
		return nil, fmt.Errorf("create watcher rules dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(basePath, "triggers"), 0755); err != nil {
		return nil, fmt.Errorf("create watcher triggers dir: %w", err)
	}
	s := &FileStore{
		basePath:     basePath,
		rules:        make(map[string]Rule),
		triggers:     make(map[string][]TriggerRecord),
		triggeredSet: make(map[string]bool),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *FileStore) load() error {
	entries, err := os.ReadDir(filepath.Join(s.basePath, "rules"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.basePath, "rules", e.Name()))
		if err != nil {
			continue
		}
		var r Rule
		if err := json.Unmarshal(data, &r); err != nil {
			continue
		}
		s.rules[r.ID] = r
		s.triggers[r.ID] = []TriggerRecord{}
	}

	triggerDir := filepath.Join(s.basePath, "triggers")
	triggerEntries, err := os.ReadDir(triggerDir)
	if err == nil {
		for _, e := range triggerEntries {
			if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(triggerDir, e.Name()))
			if err != nil {
				continue
			}
			var rec TriggerRecord
			if err := json.Unmarshal(data, &rec); err != nil {
				continue
			}
			s.triggers[rec.RuleID] = append(s.triggers[rec.RuleID], rec)
			if rec.Status == TriggerSuccess {
				s.triggeredSet[triggerKey(rec.RuleID, rec.EventType, rec.TaskID)] = true
			}
		}
	}

	// Recover idCounter from loaded rules
	for _, r := range s.rules {
		var n int64
		fmt.Sscanf(r.ID, "rule-%d-", &n) // best-effort; NewID handles collisions
		if n > s.idCounter {
			s.idCounter = n
		}
	}
	return nil
}

func (s *FileStore) NewID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idCounter++
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), s.idCounter)
}

func (s *FileStore) CreateRule(_ context.Context, r Rule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.rules[r.ID]; exists {
		return fmt.Errorf("watcher rule %q already exists", r.ID)
	}
	s.rules[r.ID] = r
	s.triggers[r.ID] = []TriggerRecord{}
	return s.persistRule(r)
}

func (s *FileStore) GetRule(_ context.Context, id string) (Rule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.rules[id]
	if !ok {
		return Rule{}, fmt.Errorf("watcher rule %q not found", id)
	}
	return r, nil
}

func (s *FileStore) ListRules(_ context.Context) ([]Rule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Rule, 0, len(s.rules))
	for _, r := range s.rules {
		result = append(result, r)
	}
	return result, nil
}

func (s *FileStore) UpdateRule(_ context.Context, r Rule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.rules[r.ID]; !exists {
		return fmt.Errorf("watcher rule %q not found", r.ID)
	}
	s.rules[r.ID] = r
	return s.persistRule(r)
}

func (s *FileStore) DeleteRule(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.rules[id]; !exists {
		return fmt.Errorf("watcher rule %q not found", id)
	}
	delete(s.rules, id)
	delete(s.triggers, id)
	fp := filepath.Join(s.basePath, "rules", id+".json")
	os.Remove(fp)
	return nil
}

func (s *FileStore) RecordTrigger(_ context.Context, rec TriggerRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.triggers[rec.RuleID] = append(s.triggers[rec.RuleID], rec)
	if rec.Status == TriggerSuccess {
		s.triggeredSet[triggerKey(rec.RuleID, rec.EventType, rec.TaskID)] = true
	}
	return s.persistTrigger(rec)
}

func (s *FileStore) IsTriggered(_ context.Context, ruleID, eventType, taskID string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.triggeredSet[triggerKey(ruleID, eventType, taskID)], nil
}

func (s *FileStore) ListTriggersByRule(_ context.Context, ruleID string) ([]TriggerRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	recs := s.triggers[ruleID]
	result := make([]TriggerRecord, len(recs))
	copy(result, recs)
	return result, nil
}

func (s *FileStore) ListTriggers(_ context.Context) ([]TriggerRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]TriggerRecord, 0)
	for _, recs := range s.triggers {
		result = append(result, recs...)
	}
	return result, nil
}

func (s *FileStore) ListTriggersPage(_ context.Context, ruleID string, limit, offset int) ([]TriggerRecord, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var all []TriggerRecord
	if ruleID != "" {
		recs := s.triggers[ruleID]
		all = make([]TriggerRecord, len(recs))
		copy(all, recs)
	} else {
		for _, recs := range s.triggers {
			all = append(all, recs...)
		}
	}

	sortTriggerRecordsDesc(all)

	total := len(all)
	if offset >= total {
		return nil, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return all[offset:end], total, nil
}

func (s *FileStore) persistRule(r Rule) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.basePath, "rules", r.ID+".json"), data, 0644)
}

func (s *FileStore) persistTrigger(rec TriggerRecord) error {
	dir := filepath.Join(s.basePath, "triggers")
	_ = os.MkdirAll(dir, 0755)
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, rec.ID+".json"), data, 0644)
}

func triggerKey(ruleID, eventType, taskID string) string {
	return ruleID + "|" + eventType + "|" + taskID
}

func sortTriggerRecordsDesc(recs []TriggerRecord) {
	sort.Slice(recs, func(i, j int) bool {
		return recs[i].TriggeredAt.After(recs[j].TriggeredAt)
	})
}
