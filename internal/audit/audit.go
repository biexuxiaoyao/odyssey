package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// Action represents the type of audited operation
type Action string

const (
	// Task lifecycle actions
	ActionTaskCreate  Action = "task.create"
	ActionTaskStart   Action = "task.start"
	ActionTaskPause   Action = "task.pause"
	ActionTaskResume  Action = "task.resume"
	ActionTaskCancel  Action = "task.cancel"
	ActionTaskFail    Action = "task.fail"
	ActionTaskArchive Action = "task.archive"
	ActionTaskRestore Action = "task.restore"

	// State actions
	ActionStateTransition Action = "state.transition"

	// Checkpoint actions
	ActionCheckpointCreate  Action = "checkpoint.create"
	ActionCheckpointRestore Action = "checkpoint.restore"

	// DLQ actions
	ActionDLQEnqueue Action = "dlq.enqueue"
	ActionDLQReplay  Action = "dlq.replay"
	ActionDLQDiscard Action = "dlq.discard"

	// Plugin actions
	ActionPluginRegister Action = "plugin.register"
	ActionPluginExecute  Action = "plugin.execute"
	ActionPluginRevoke   Action = "plugin.revoke"

	// Auth actions
	ActionAuthLogin    Action = "auth.login"
	ActionAuthLogout   Action = "auth.logout"
	ActionAPIKeyCreate Action = "apikey.create"
	ActionAPIKeyRevoke Action = "apikey.revoke"

	// Knowledge actions
	ActionKnowledgeWrite    Action = "knowledge.write"
	ActionKnowledgeFreeze   Action = "knowledge.freeze"
	ActionKnowledgeRollback Action = "knowledge.rollback"

	// Admin actions
	ActionConfigChange Action = "config.change"
	ActionRoleAssign   Action = "role.assign"
	ActionRoleRevoke   Action = "role.revoke"
)

// Entry represents a single audit log entry
type Entry struct {
	ID        string                 `json:"id"`
	Action    Action                 `json:"action"`
	Actor     string                 `json:"actor"`    // user_id, api_key_id, or "system"
	Resource  string                 `json:"resource"` // e.g. "task:abc123"
	TaskID    string                 `json:"task_id,omitempty"`
	Before    map[string]interface{} `json:"before,omitempty"`
	After     map[string]interface{} `json:"after,omitempty"`
	Metadata  map[string]string      `json:"metadata,omitempty"`
	Status    string                 `json:"status"` // "success", "failure"
	Error     string                 `json:"error,omitempty"`
	CreatedAt time.Time              `json:"created_at"`
}

// Store defines the persistence interface for audit logs
type Store interface {
	Append(ctx context.Context, entry Entry) error
	Query(ctx context.Context, filter QueryFilter) ([]Entry, error)
	GetEntry(ctx context.Context, id string) (Entry, error)
}

// QueryFilter defines filter criteria for audit log queries
type QueryFilter struct {
	Actions  []Action
	Actor    string
	Resource string
	TaskID   string
	Status   string
	FromTime *time.Time
	ToTime   *time.Time
	Limit    int
	Offset   int
}

// Auditor provides audit logging capabilities
type Auditor struct {
	store Store
	async *asyncAuditWriter
}

// NewAuditor creates a new auditor
func NewAuditor(store Store) *Auditor {
	return &Auditor{store: store}
}

// NewAsyncAuditor creates an auditor that writes through a bounded queue.
func NewAsyncAuditor(store Store, queueSize int) *Auditor {
	if queueSize <= 0 {
		queueSize = 100
	}
	return &Auditor{
		store: store,
		async: newAsyncAuditWriter(store, queueSize),
	}
}

// Log records an audit entry
func (a *Auditor) Log(ctx context.Context, entry Entry) error {
	if entry.ID == "" {
		entry.ID = generateID()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	if a.async != nil && a.async.enqueue(entry) {
		return nil
	}
	return a.store.Append(ctx, entry)
}

// LogAction is a convenience method for logging a simple action
func (a *Auditor) LogAction(ctx context.Context, action Action, actor, resource string, before, after map[string]interface{}) error {
	return a.Log(ctx, Entry{
		Action:   action,
		Actor:    actor,
		Resource: resource,
		Before:   before,
		After:    after,
		Status:   "success",
	})
}

// LogActionWithTask is a convenience method for task-related audit entries
func (a *Auditor) LogActionWithTask(ctx context.Context, action Action, actor, resource, taskID string, before, after map[string]interface{}) error {
	return a.Log(ctx, Entry{
		Action:   action,
		Actor:    actor,
		Resource: resource,
		TaskID:   taskID,
		Before:   before,
		After:    after,
		Status:   "success",
	})
}

// LogFailure records a failed action
func (a *Auditor) LogFailure(ctx context.Context, action Action, actor, resource string, errMsg string) error {
	return a.Log(ctx, Entry{
		Action:   action,
		Actor:    actor,
		Resource: resource,
		Status:   "failure",
		Error:    errMsg,
	})
}

// Query retrieves audit entries matching the filter
func (a *Auditor) Query(ctx context.Context, filter QueryFilter) ([]Entry, error) {
	if filter.Limit <= 0 {
		filter.Limit = 100
	}
	return a.store.Query(ctx, filter)
}

// QueryByTask retrieves all audit entries for a task
func (a *Auditor) QueryByTask(ctx context.Context, taskID string, limit int) ([]Entry, error) {
	return a.store.Query(ctx, QueryFilter{
		TaskID: taskID,
		Limit:  limit,
	})
}

// QueryByActor retrieves all audit entries for an actor
func (a *Auditor) QueryByActor(ctx context.Context, actor string, limit int) ([]Entry, error) {
	return a.store.Query(ctx, QueryFilter{
		Actor: actor,
		Limit: limit,
	})
}

// QueryByResource retrieves all audit entries for a resource
func (a *Auditor) QueryByResource(ctx context.Context, resource string, limit int) ([]Entry, error) {
	return a.store.Query(ctx, QueryFilter{
		Resource: resource,
		Limit:    limit,
	})
}

// Flush waits until all queued async audit entries have been written.
func (a *Auditor) Flush(ctx context.Context) error {
	if a.async == nil {
		return nil
	}
	return a.async.flush(ctx)
}

// Close drains queued audit entries and stops the async writer.
func (a *Auditor) Close() error {
	if a.async == nil {
		return nil
	}
	return a.async.close()
}

// Diff computes a before/after diff for state changes
func Diff(before, after map[string]interface{}) (map[string]interface{}, map[string]interface{}) {
	if before == nil {
		before = map[string]interface{}{}
	}
	if after == nil {
		after = map[string]interface{}{}
	}

	changedBefore := make(map[string]interface{})
	changedAfter := make(map[string]interface{})

	// Find changed and removed keys
	for key, oldVal := range before {
		newVal, exists := after[key]
		if !exists {
			changedBefore[key] = oldVal
			changedAfter[key] = nil // removed
		} else if fmt.Sprint(oldVal) != fmt.Sprint(newVal) {
			changedBefore[key] = oldVal
			changedAfter[key] = newVal
		}
	}

	// Find new keys
	for key, newVal := range after {
		if _, exists := before[key]; !exists {
			changedBefore[key] = nil // new
			changedAfter[key] = newVal
		}
	}

	return changedBefore, changedAfter
}

// EntryJSON returns a JSON representation of an audit entry
func EntryJSON(entry Entry) string {
	data, _ := json.Marshal(entry)
	return string(data)
}

// --- Memory Store ---

// MemoryStore is an in-memory implementation of the audit Store
type MemoryStore struct {
	mu      sync.RWMutex
	entries []Entry
	index   map[string]int // id -> index
}

// NewMemoryStore creates a new in-memory audit store
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		entries: []Entry{},
		index:   make(map[string]int),
	}
}

// Append adds an audit entry
func (s *MemoryStore) Append(_ context.Context, entry Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := len(s.entries)
	s.entries = append(s.entries, entry)
	s.index[entry.ID] = idx
	return nil
}

// Query retrieves audit entries matching the filter
func (s *MemoryStore) Query(_ context.Context, filter QueryFilter) ([]Entry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var results []Entry

	for i := len(s.entries) - 1; i >= 0; i-- {
		entry := s.entries[i]

		if !matchFilter(entry, filter) {
			continue
		}

		results = append(results, entry)

		if len(results) >= filter.Limit {
			break
		}
	}

	// Apply offset
	if filter.Offset > 0 && filter.Offset < len(results) {
		results = results[filter.Offset:]
	} else if filter.Offset >= len(results) {
		results = []Entry{}
	}

	return results, nil
}

// GetEntry retrieves an audit entry by ID
func (s *MemoryStore) GetEntry(_ context.Context, id string) (Entry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	idx, ok := s.index[id]
	if !ok {
		return Entry{}, fmt.Errorf("audit entry %q not found", id)
	}
	return s.entries[idx], nil
}

// Len returns the number of stored entries
func (s *MemoryStore) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.entries)
}

func matchFilter(entry Entry, filter QueryFilter) bool {
	if len(filter.Actions) > 0 {
		found := false
		for _, action := range filter.Actions {
			if entry.Action == action {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if filter.Actor != "" && entry.Actor != filter.Actor {
		return false
	}
	if filter.Resource != "" && entry.Resource != filter.Resource {
		return false
	}
	if filter.TaskID != "" && entry.TaskID != filter.TaskID {
		return false
	}
	if filter.Status != "" && entry.Status != filter.Status {
		return false
	}
	if filter.FromTime != nil && entry.CreatedAt.Before(*filter.FromTime) {
		return false
	}
	if filter.ToTime != nil && entry.CreatedAt.After(*filter.ToTime) {
		return false
	}

	return true
}

func generateID() string {
	return fmt.Sprintf("aud_%d", time.Now().UnixNano())
}

type asyncAuditJob struct {
	entry Entry
	flush chan struct{}
}

type asyncAuditWriter struct {
	store Store
	queue chan asyncAuditJob
	done  chan struct{}
	wg    sync.WaitGroup

	mu     sync.Mutex
	closed bool
	err    error
}

func newAsyncAuditWriter(store Store, queueSize int) *asyncAuditWriter {
	w := &asyncAuditWriter{
		store: store,
		queue: make(chan asyncAuditJob, queueSize),
		done:  make(chan struct{}),
	}
	w.wg.Add(1)
	go w.run()
	return w
}

func (w *asyncAuditWriter) run() {
	defer w.wg.Done()
	defer close(w.done)
	for job := range w.queue {
		if job.flush != nil {
			close(job.flush)
			continue
		}
		if err := w.store.Append(context.Background(), job.entry); err != nil {
			w.recordError(err)
		}
	}
}

func (w *asyncAuditWriter) enqueue(entry Entry) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	select {
	case w.queue <- asyncAuditJob{entry: entry}:
		return true
	default:
		return false
	}
}

func (w *asyncAuditWriter) flush(ctx context.Context) error {
	ack := make(chan struct{})
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return w.lastError()
	}
	select {
	case w.queue <- asyncAuditJob{flush: ack}:
		w.mu.Unlock()
	case <-ctx.Done():
		w.mu.Unlock()
		return ctx.Err()
	}

	select {
	case <-ack:
		return w.lastError()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *asyncAuditWriter) close() error {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.queue)
	}
	w.mu.Unlock()
	w.wg.Wait()
	return w.lastError()
}

func (w *asyncAuditWriter) recordError(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err == nil {
		w.err = err
	}
}

func (w *asyncAuditWriter) lastError() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}
