package audit_test

import (
	"bytes"
	"context"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/audit"
)

func curGID() int64 {
	b := make([]byte, 64)
	n := runtime.Stack(b, false)
	prefix := []byte("goroutine ")
	b = b[:n]
	if !bytes.HasPrefix(b, prefix) {
		return -1
	}
	b = b[len(prefix):]
	for i, c := range b {
		if c < '0' || c > '9' {
			b = b[:i]
			break
		}
	}
	id, _ := strconv.ParseInt(string(b), 10, 64)
	return id
}

// TestAudit_LogAction verifies basic audit logging
func TestAudit_LogAction(t *testing.T) {
	ctx := context.Background()
	store := audit.NewMemoryStore()
	auditor := audit.NewAuditor(store)

	err := auditor.LogAction(ctx, audit.ActionTaskCreate, "user-1", "task:task-123",
		map[string]interface{}{"plugin": "hello"},
		map[string]interface{}{"status": "pending"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if store.Len() != 1 {
		t.Fatalf("expected 1 entry, got %d", store.Len())
	}
}

// TestAudit_LogFailure verifies failure logging
func TestAudit_LogFailure(t *testing.T) {
	ctx := context.Background()
	store := audit.NewMemoryStore()
	auditor := audit.NewAuditor(store)

	err := auditor.LogFailure(ctx, audit.ActionTaskStart, "user-1", "task:task-456", "invalid state")
	if err != nil {
		t.Fatal(err)
	}

	entries, _ := store.Query(ctx, audit.QueryFilter{Limit: 10})
	if len(entries) != 1 {
		t.Fatal("expected 1 entry")
	}
	if entries[0].Status != "failure" {
		t.Fatalf("expected failure status, got %s", entries[0].Status)
	}
	if entries[0].Error != "invalid state" {
		t.Fatalf("expected error message, got %s", entries[0].Error)
	}
}

// TestAudit_QueryByActor verifies actor-based filtering
func TestAudit_QueryByActor(t *testing.T) {
	ctx := context.Background()
	store := audit.NewMemoryStore()
	auditor := audit.NewAuditor(store)

	auditor.LogAction(ctx, audit.ActionTaskCreate, "user-admin", "task:t1", nil, nil)
	auditor.LogAction(ctx, audit.ActionTaskCreate, "user-admin", "task:t2", nil, nil)
	auditor.LogAction(ctx, audit.ActionTaskCreate, "user-viewer", "task:t3", nil, nil)

	entries, err := auditor.QueryByActor(ctx, "user-admin", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries for user-admin, got %d", len(entries))
	}
}

// TestAudit_QueryByResource verifies resource-based filtering
func TestAudit_QueryByResource(t *testing.T) {
	ctx := context.Background()
	store := audit.NewMemoryStore()
	auditor := audit.NewAuditor(store)

	auditor.LogAction(ctx, audit.ActionTaskCreate, "user-1", "task:t1", nil, nil)
	auditor.LogAction(ctx, audit.ActionTaskCreate, "user-1", "task:t2", nil, nil)
	auditor.LogAction(ctx, audit.ActionTaskCreate, "user-1", "apikey:key1", nil, nil)

	entries, err := auditor.QueryByResource(ctx, "task:t1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
}

// TestAudit_QueryByTimeRange verifies time-based filtering
func TestAudit_QueryByTimeRange(t *testing.T) {
	ctx := context.Background()
	store := audit.NewMemoryStore()

	// Create entries with different times
	now := time.Now()
	entry1 := audit.Entry{
		ID:        "aud_1",
		Action:    audit.ActionTaskCreate,
		Actor:     "user-1",
		Resource:  "task:t1",
		Status:    "success",
		CreatedAt: now.Add(-2 * time.Hour),
	}
	entry2 := audit.Entry{
		ID:        "aud_2",
		Action:    audit.ActionTaskCreate,
		Actor:     "user-1",
		Resource:  "task:t2",
		Status:    "success",
		CreatedAt: now.Add(-1 * time.Hour),
	}
	store.Append(ctx, entry1)
	store.Append(ctx, entry2)

	// Query last hour
	fromTime := now.Add(-90 * time.Minute)
	entries, err := store.Query(ctx, audit.QueryFilter{
		FromTime: &fromTime,
		Limit:    10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 recent entry, got %d", len(entries))
	}
}

// TestAudit_QueryByAction verifies action-based filtering
func TestAudit_QueryByAction(t *testing.T) {
	ctx := context.Background()
	store := audit.NewMemoryStore()
	auditor := audit.NewAuditor(store)

	auditor.LogAction(ctx, audit.ActionTaskCreate, "user-1", "task:t1", nil, nil)
	auditor.LogAction(ctx, audit.ActionTaskStart, "user-1", "task:t1", nil, nil)
	auditor.LogAction(ctx, audit.ActionTaskCreate, "user-1", "task:t2", nil, nil)

	entries, err := store.Query(ctx, audit.QueryFilter{
		Actions: []audit.Action{audit.ActionTaskCreate},
		Limit:   10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 create actions, got %d", len(entries))
	}
}

// TestAudit_Diff verifies before/after diff computation
func TestAudit_Diff(t *testing.T) {
	before := map[string]interface{}{
		"status":  "pending",
		"retries": 0,
	}
	after := map[string]interface{}{
		"status":  "running",
		"retries": 1,
		"worker":  "worker-1",
	}

	changedBefore, changedAfter := audit.Diff(before, after)

	if changedBefore["status"] != "pending" {
		t.Fatal("expected status in changed before")
	}
	if changedAfter["status"] != "running" {
		t.Fatal("expected status in changed after")
	}
	if changedBefore["retries"] != 0 {
		t.Fatal("expected retries in changed before")
	}
	if changedAfter["retries"] != 1 {
		t.Fatal("expected retries in changed after")
	}
	// New field
	if changedAfter["worker"] == nil {
		t.Fatal("expected worker in changed after")
	}
	// Removed field
	if changedBefore["worker"] != nil {
		t.Fatal("worker should not be in changed before")
	}
}

// TestAudit_QueryByTask verifies task-based filtering
func TestAudit_QueryByTask(t *testing.T) {
	ctx := context.Background()
	store := audit.NewMemoryStore()
	auditor := audit.NewAuditor(store)

	auditor.LogActionWithTask(ctx, audit.ActionTaskCreate, "user-1", "task:t1", "t1", nil, nil)
	auditor.LogActionWithTask(ctx, audit.ActionTaskStart, "user-1", "task:t1", "t1", nil, nil)
	auditor.LogActionWithTask(ctx, audit.ActionTaskCreate, "user-1", "task:t2", "t2", nil, nil)

	entries, err := auditor.QueryByTask(ctx, "t1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries for task t1, got %d", len(entries))
	}
}

// TestAudit_EntryJSON verifies JSON serialization
func TestAudit_EntryJSON(t *testing.T) {
	entry := audit.Entry{
		ID:       "aud_test",
		Action:   audit.ActionTaskCreate,
		Actor:    "user-1",
		Resource: "task:t1",
		Status:   "success",
	}

	json := audit.EntryJSON(entry)
	if json == "" {
		t.Fatal("expected non-empty JSON")
	}
	// Should contain key fields
	if !contains(json, "aud_test") {
		t.Fatal("expected ID in JSON")
	}
	if !contains(json, "task.create") {
		t.Fatal("expected action in JSON")
	}
}

func TestAudit_AsyncFlush(t *testing.T) {
	ctx := context.Background()
	store := audit.NewMemoryStore()
	auditor := audit.NewAsyncAuditor(store, 10)
	defer auditor.Close()

	if err := auditor.LogAction(ctx, audit.ActionTaskCreate, "user-1", "task:t1", nil, nil); err != nil {
		t.Fatal(err)
	}
	if store.Len() != 0 {
		t.Fatal("expected async write not to require immediate append")
	}
	if err := auditor.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if store.Len() != 1 {
		t.Fatalf("expected 1 flushed entry, got %d", store.Len())
	}
}

func TestAudit_AsyncQueueFullFallsBackToSync(t *testing.T) {
	ctx := context.Background()
	store := newBlockingAuditStore()
	auditor := audit.NewAsyncAuditor(store, 1)

	if err := auditor.LogAction(ctx, audit.ActionTaskCreate, "user-1", "task:async", nil, nil); err != nil {
		t.Fatal(err)
	}
	store.waitStarted(t)

	if err := auditor.LogAction(ctx, audit.ActionTaskCreate, "user-1", "task:queued", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := auditor.LogAction(ctx, audit.ActionTaskCreate, "user-1", "task:sync", nil, nil); err != nil {
		t.Fatal(err)
	}

	if store.len() != 1 {
		t.Fatalf("expected synchronous fallback to write one entry while worker is blocked, got %d", store.len())
	}

	store.release()
	if err := auditor.Close(); err != nil {
		t.Fatal(err)
	}
	if store.len() != 3 {
		t.Fatalf("expected all audit entries to be retained, got %d", store.len())
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

type blockingAuditStore struct {
	mu          sync.Mutex
	entries     []audit.Entry
	started     chan struct{}
	released    chan struct{}
	workerID    int64
	workerReady chan struct{}
	firstDone   atomic.Bool
}

func newBlockingAuditStore() *blockingAuditStore {
	return &blockingAuditStore{
		started:     make(chan struct{}),
		released:    make(chan struct{}),
		workerReady: make(chan struct{}),
	}
}

func (s *blockingAuditStore) Append(_ context.Context, entry audit.Entry) error {
	if !s.firstDone.Load() {
		s.firstDone.Store(true)
		s.workerID = curGID()
		close(s.workerReady)
		close(s.started)
		<-s.released
	}
	if curGID() == s.workerID {
		select {
		case <-s.released:
		default:
			<-s.released
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, entry)
	return nil
}

func (s *blockingAuditStore) AppendOld(_ context.Context, entry audit.Entry) error {
	if !s.firstDone.Load() {
		s.firstDone.Store(true)
		close(s.started)
		<-s.released
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, entry)
	return nil
}

func (s *blockingAuditStore) Query(context.Context, audit.QueryFilter) ([]audit.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]audit.Entry, len(s.entries))
	copy(items, s.entries)
	return items, nil
}

func (s *blockingAuditStore) GetEntry(_ context.Context, id string) (audit.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, entry := range s.entries {
		if entry.ID == id {
			return entry, nil
		}
	}
	return audit.Entry{}, nil
}

func (s *blockingAuditStore) waitStarted(t *testing.T) {
	t.Helper()
	select {
	case <-s.started:
	case <-time.After(time.Second):
		t.Fatal("async audit worker did not start")
	}
}

func (s *blockingAuditStore) release() {
	close(s.released)
}

func (s *blockingAuditStore) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}
