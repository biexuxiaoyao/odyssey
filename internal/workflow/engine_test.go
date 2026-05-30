package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/runtime"
)

type mockTaskReader struct {
	statuses map[string]runtime.TaskStatus
	infos    map[string]TaskInfo // optional extended info
}

func (m *mockTaskReader) GetTaskStatus(_ context.Context, taskID string) (runtime.TaskStatus, error) {
	if s, ok := m.statuses[taskID]; ok {
		return s, nil
	}
	return runtime.TaskStatusPending, nil
}

func (m *mockTaskReader) GetTaskInfo(_ context.Context, taskID string) (TaskInfo, error) {
	if info, ok := m.infos[taskID]; ok {
		return info, nil
	}
	status := runtime.TaskStatusPending
	if s, ok := m.statuses[taskID]; ok {
		status = s
	}
	return TaskInfo{Status: status, UpdatedAt: time.Time{}}, nil
}

func TestEngine_CreateAndGetWorkflow(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{}}
	engine := NewEngine(store, reader)

	wf, err := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test-template",
		RootTaskIDs: []string{"task-1"},
		CreatedBy:   "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	if wf.ID == "" {
		t.Error("expected non-empty ID")
	}
	if wf.Status != StatusPending {
		t.Fatalf("expected pending, got %s", wf.Status)
	}

	got, err := engine.GetWorkflow(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.TemplateID != "test-template" {
		t.Fatalf("expected test-template, got %s", got.TemplateID)
	}
}

func TestEngine_AddEdgeAndGetGraph(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{}}
	engine := NewEngine(store, reader)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1", "task-2"},
	})

	edge, err := engine.AddEdge(ctx, wf.ID, AddEdgeRequest{
		FromTaskID: "task-1",
		ToTaskID:   "task-2",
		Type:       EdgeDependsOn,
	})
	if err != nil {
		t.Fatal(err)
	}
	if edge.Type != EdgeDependsOn {
		t.Fatalf("expected depends_on, got %s", edge.Type)
	}

	graph, err := engine.GetGraph(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Edges) != 1 {
		t.Fatalf("expected 1 edge, got %d", len(graph.Edges))
	}

	deps := graph.Dependencies("task-2")
	if len(deps) != 1 || deps[0] != "task-1" {
		t.Fatalf("expected [task-1] as dependency, got %v", deps)
	}
}

func TestEngine_ComputeProgress(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusRunning,
		"task-3": runtime.TaskStatusPending,
	}}
	engine := NewEngine(store, reader)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-2", ToTaskID: "task-3", Type: EdgeDependsOn})

	progress, err := engine.ComputeProgress(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if progress.TotalTasks != 3 {
		t.Fatalf("expected 3 total tasks, got %d", progress.TotalTasks)
	}
	if progress.CompletedTasks != 1 {
		t.Fatalf("expected 1 completed, got %d", progress.CompletedTasks)
	}
	if progress.RunningTasks != 1 {
		t.Fatalf("expected 1 running, got %d", progress.RunningTasks)
	}
	if progress.PercentDone < 33.0 || progress.PercentDone > 34.0 {
		t.Fatalf("expected ~33.3%%, got %.1f%%", progress.PercentDone)
	}
}

func TestEngine_IsUnblocked(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusPending,
	}}
	engine := NewEngine(store, reader)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})

	unblocked, err := engine.IsUnblocked(ctx, wf.ID, "task-2")
	if err != nil {
		t.Fatal(err)
	}
	if !unblocked {
		t.Error("task-2 should be unblocked since task-1 is done")
	}

	reader.statuses["task-1"] = runtime.TaskStatusRunning
	unblocked, err = engine.IsUnblocked(ctx, wf.ID, "task-2")
	if err != nil {
		t.Fatal(err)
	}
	if unblocked {
		t.Error("task-2 should be blocked since task-1 is still running")
	}
}

func TestEngine_UpdateWorkflowStatus(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusDone,
	}}
	engine := NewEngine(store, reader)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})

	updated, err := engine.UpdateWorkflowStatus(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != StatusCompleted {
		t.Fatalf("expected completed, got %s", updated.Status)
	}
}

func TestEngine_FallbackTargets(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{}}
	engine := NewEngine(store, reader)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-fallback", Type: EdgeFallbackTo})

	targets, err := engine.FallbackTargets(ctx, wf.ID, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets[0] != "task-fallback" {
		t.Fatalf("expected [task-fallback], got %v", targets)
	}
}

func TestEngine_ValidateGraph_NoCycle(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{}}
	engine := NewEngine(store, reader)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-2", ToTaskID: "task-3", Type: EdgeDependsOn})

	if err := engine.ValidateGraph(ctx, wf.ID); err != nil {
		t.Fatalf("expected no cycle, got %v", err)
	}
}

func TestEngine_ValidateGraph_CycleDetected(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{}}
	engine := NewEngine(store, reader)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-2", ToTaskID: "task-1", Type: EdgeDependsOn})

	err := engine.ValidateGraph(ctx, wf.ID)
	if err == nil {
		t.Fatal("expected cycle detection error")
	}
}

func TestEngine_AddEdge_DuplicateRejected(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{}}
	engine := NewEngine(store, reader)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	_, err := engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	if err != nil {
		t.Fatal(err)
	}
	_, err = engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	if err == nil {
		t.Fatal("expected duplicate edge error")
	}
}

func TestEngine_AddEdge_OrphanWorkflowRejected(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{}}
	engine := NewEngine(store, reader)

	_, err := engine.AddEdge(ctx, "nonexistent-wf", AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	if err == nil {
		t.Fatal("expected error for nonexistent workflow")
	}
}

func TestFileStore_DeleteWorkflowRemovesEdgeFiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	wf := Workflow{
		ID:          "wf-del-1",
		TemplateID:  "test",
		Status:      StatusPending,
		RootTaskIDs: []string{"task-1"},
		CreatedBy:   "tester",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	if err := store.CreateWorkflow(ctx, wf); err != nil {
		t.Fatal(err)
	}

	edge := Edge{
		ID:         "edge-del-1",
		WorkflowID: "wf-del-1",
		FromTaskID: "task-1",
		ToTaskID:   "task-2",
		Type:       EdgeDependsOn,
		CreatedAt:  time.Now(),
	}
	if err := store.AddEdge(ctx, edge); err != nil {
		t.Fatal(err)
	}

	if err := store.DeleteWorkflow(ctx, "wf-del-1"); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	_, err = reopened.GetWorkflow(ctx, "wf-del-1")
	if err == nil {
		t.Error("expected workflow to be deleted")
	}

	graph, err := reopened.GetGraph(ctx, "wf-del-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Edges) != 0 {
		t.Fatalf("expected 0 edges after delete, got %d", len(graph.Edges))
	}
}

func TestFileStore_CreateAndGetWorkflow(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	wf := Workflow{
		ID:          "wf-test-1",
		TemplateID:  "test-template",
		Status:      StatusPending,
		RootTaskIDs: []string{"task-1"},
		CreatedBy:   "tester",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
		Context:     map[string]interface{}{"key": "value"},
	}

	if err := store.CreateWorkflow(ctx, wf); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := reopened.GetWorkflow(ctx, "wf-test-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.TemplateID != "test-template" {
		t.Fatalf("expected test-template, got %s", got.TemplateID)
	}
	if got.Status != StatusPending {
		t.Fatalf("expected pending, got %s", got.Status)
	}
}

func TestFileStore_AddEdgeAndGetGraph(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	wf := Workflow{
		ID:          "wf-test",
		TemplateID:  "test",
		Status:      StatusPending,
		RootTaskIDs: []string{"task-1"},
		CreatedBy:   "tester",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	if err := store.CreateWorkflow(ctx, wf); err != nil {
		t.Fatal(err)
	}

	edge := Edge{
		ID:         "edge-1",
		WorkflowID: "wf-test",
		FromTaskID: "task-1",
		ToTaskID:   "task-2",
		Type:       EdgeDependsOn,
		CreatedAt:  time.Now(),
	}

	if err := store.AddEdge(ctx, edge); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	graph, err := reopened.GetGraph(ctx, "wf-test")
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Edges) != 1 {
		t.Fatalf("expected 1 edge, got %d", len(graph.Edges))
	}
	if graph.Edges[0].FromTaskID != "task-1" {
		t.Fatalf("expected task-1, got %s", graph.Edges[0].FromTaskID)
	}
}

func TestEngine_ResolveUnblockedTasks(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusPending,
		"task-3": runtime.TaskStatusPending,
	}}
	engine := NewEngine(store, reader)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-2", ToTaskID: "task-3", Type: EdgeDependsOn})

	result, err := engine.ResolveUnblockedTasks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.NewlyUnblocked) != 1 || result.NewlyUnblocked[0] != "task-2" {
		t.Fatalf("expected [task-2] newly unblocked, got %v", result.NewlyUnblocked)
	}
	if len(result.StillBlocked) != 1 || result.StillBlocked[0] != "task-3" {
		t.Fatalf("expected [task-3] still blocked, got %v", result.StillBlocked)
	}

	reader.statuses["task-2"] = runtime.TaskStatusDone
	result, err = engine.ResolveUnblockedTasks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.NewlyUnblocked) != 1 || result.NewlyUnblocked[0] != "task-3" {
		t.Fatalf("expected [task-3] newly unblocked after task-2 done, got %v", result.NewlyUnblocked)
	}
}

func TestEngine_ResolveReviewBlocks(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{}}
	engine := NewEngine(store, reader)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1", "task-2"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "review-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	result, err := engine.ResolveReviewBlocks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	hasBlocked := false
	for _, id := range result.BlockedTasks {
		if id == "task-2" {
			hasBlocked = true
			break
		}
	}
	if !hasBlocked {
		t.Fatalf("expected task-2 in blocked tasks, got %v", result.BlockedTasks)
	}
	hasFree := false
	for _, id := range result.FreeTasks {
		if id == "task-1" {
			hasFree = true
			break
		}
	}
	if !hasFree {
		t.Fatalf("expected task-1 in free tasks, got %v", result.FreeTasks)
	}
}

func TestFileStore_WorkflowPersistenceAfterReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	store1, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	wf := Workflow{
		ID:          "wf-persist-1",
		TemplateID:  "content-studio",
		Status:      StatusRunning,
		RootTaskIDs: []string{"task-1", "task-2"},
		CreatedBy:   "operator",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
		Context:     map[string]interface{}{"domain": "content"},
	}
	if err := store1.CreateWorkflow(ctx, wf); err != nil {
		t.Fatal(err)
	}

	edge1 := Edge{
		ID:         "edge-p1",
		WorkflowID: "wf-persist-1",
		FromTaskID: "task-1",
		ToTaskID:   "task-2",
		Type:       EdgeDependsOn,
		CreatedAt:  time.Now(),
	}
	if err := store1.AddEdge(ctx, edge1); err != nil {
		t.Fatal(err)
	}

	edge2 := Edge{
		ID:         "edge-p2",
		WorkflowID: "wf-persist-1",
		FromTaskID: "task-1",
		ToTaskID:   "task-fallback",
		Type:       EdgeFallbackTo,
		CreatedAt:  time.Now(),
	}
	if err := store1.AddEdge(ctx, edge2); err != nil {
		t.Fatal(err)
	}

	store2, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	recovered, err := store2.GetWorkflow(ctx, "wf-persist-1")
	if err != nil {
		t.Fatal(err)
	}
	if recovered.TemplateID != "content-studio" {
		t.Fatalf("expected content-studio, got %s", recovered.TemplateID)
	}
	if recovered.Status != StatusRunning {
		t.Fatalf("expected running, got %s", recovered.Status)
	}
	if len(recovered.RootTaskIDs) != 2 {
		t.Fatalf("expected 2 root tasks, got %d", len(recovered.RootTaskIDs))
	}

	graph, err := store2.GetGraph(ctx, "wf-persist-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Edges) != 2 {
		t.Fatalf("expected 2 edges, got %d", len(graph.Edges))
	}

	deps := graph.Dependencies("task-2")
	if len(deps) != 1 || deps[0] != "task-1" {
		t.Fatalf("expected [task-1] as dependency, got %v", deps)
	}

	fallbacks := graph.FallbackTargets("task-1")
	if len(fallbacks) != 1 || fallbacks[0] != "task-fallback" {
		t.Fatalf("expected [task-fallback] as fallback, got %v", fallbacks)
	}
}

func TestFileStore_UpdateWorkflowAfterReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	store1, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	wf := Workflow{
		ID:          "wf-update-1",
		TemplateID:  "test",
		Status:      StatusPending,
		RootTaskIDs: []string{"task-1"},
		CreatedBy:   "tester",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	if err := store1.CreateWorkflow(ctx, wf); err != nil {
		t.Fatal(err)
	}

	wf.Status = StatusRunning
	wf.UpdatedAt = time.Now()
	if err := store1.UpdateWorkflow(ctx, wf); err != nil {
		t.Fatal(err)
	}

	store2, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	recovered, err := store2.GetWorkflow(ctx, "wf-update-1")
	if err != nil {
		t.Fatal(err)
	}
	if recovered.Status != StatusRunning {
		t.Fatalf("expected running after update and reopen, got %s", recovered.Status)
	}
}

func TestEngine_FullWorkflowIntegration(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"ingest":    runtime.TaskStatusDone,
		"script":    runtime.TaskStatusPending,
		"storyboard": runtime.TaskStatusPending,
		"render":    runtime.TaskStatusPending,
	}}
	engine := NewEngine(store, reader)

	wf, err := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "content-studio",
		RootTaskIDs: []string{"ingest"},
		CreatedBy:   "producer",
		Context:     map[string]interface{}{"project": "demo-video"},
	})
	if err != nil {
		t.Fatal(err)
	}

	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "ingest", ToTaskID: "script", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "script", ToTaskID: "storyboard", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "storyboard", ToTaskID: "render", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "script", ToTaskID: "script-fallback", Type: EdgeFallbackTo})

	progress, err := engine.ComputeProgress(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if progress.TotalTasks != 5 {
		t.Fatalf("expected 5 tasks (including fallback), got %d", progress.TotalTasks)
	}
	if progress.CompletedTasks != 1 {
		t.Fatalf("expected 1 completed, got %d", progress.CompletedTasks)
	}

	unblocked, err := engine.ResolveUnblockedTasks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(unblocked.NewlyUnblocked) != 1 || unblocked.NewlyUnblocked[0] != "script" {
		t.Fatalf("expected [script] newly unblocked, got %v", unblocked.NewlyUnblocked)
	}

	isUnblocked, err := engine.IsUnblocked(ctx, wf.ID, "script")
	if err != nil {
		t.Fatal(err)
	}
	if !isUnblocked {
		t.Error("script should be unblocked since ingest is done")
	}

	isUnblocked, err = engine.IsUnblocked(ctx, wf.ID, "storyboard")
	if err != nil {
		t.Fatal(err)
	}
	if isUnblocked {
		t.Error("storyboard should be blocked since script is pending")
	}

	fallbacks, err := engine.FallbackTargets(ctx, wf.ID, "script")
	if err != nil {
		t.Fatal(err)
	}
	if len(fallbacks) != 1 || fallbacks[0] != "script-fallback" {
		t.Fatalf("expected [script-fallback], got %v", fallbacks)
	}

	if err := engine.ValidateGraph(ctx, wf.ID); err != nil {
		t.Fatalf("expected no cycle, got %v", err)
	}
}

// mockReviewReader implements ReviewStatusReader for tests.
type mockReviewReader struct {
	statuses    map[string]string // taskID -> review status
	resolvedAts map[string]*time.Time // taskID -> resolvedAt (optional)
}

func (m *mockReviewReader) LatestReviewStatus(_ context.Context, taskID string) (string, *time.Time, string, string, error) {
	if s, ok := m.statuses[taskID]; ok {
		if m.resolvedAts != nil {
			if ra, ok := m.resolvedAts[taskID]; ok {
				return s, ra, "", "", nil
			}
		}
		return s, nil, "", "", nil
	}
	return "", nil, "", "", nil
}

func TestEngine_ResolveReviewBlocks_WithReader_NoReview(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{}}
	engine := NewEngine(store, &mockTaskReader{}, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1", "task-2"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "review-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	result, err := engine.ResolveReviewBlocks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}

	// task-2 has a review edge but no review in the store -> blocked
	blocked := false
	for _, id := range result.BlockedTasks {
		if id == "task-2" {
			blocked = true
			break
		}
	}
	if !blocked {
		t.Fatalf("expected task-2 in blocked tasks (no review), got blocked=%v free=%v", result.BlockedTasks, result.FreeTasks)
	}
}

func TestEngine_ResolveReviewBlocks_WithReader_Approved(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{"task-2": "approved"}}
	engine := NewEngine(store, &mockTaskReader{}, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1", "task-2"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "review-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	result, err := engine.ResolveReviewBlocks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}

	// task-2 has approved review -> free
	free := false
	for _, id := range result.FreeTasks {
		if id == "task-2" {
			free = true
			break
		}
	}
	if !free {
		t.Fatalf("expected task-2 in free tasks (approved), got blocked=%v free=%v", result.BlockedTasks, result.FreeTasks)
	}
}

func TestEngine_ResolveReviewBlocks_WithReader_Requested(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{"task-2": "requested"}}
	engine := NewEngine(store, &mockTaskReader{}, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1", "task-2"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "review-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	result, err := engine.ResolveReviewBlocks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}

	blocked := false
	for _, id := range result.BlockedTasks {
		if id == "task-2" {
			blocked = true
			break
		}
	}
	if !blocked {
		t.Fatalf("expected task-2 in blocked tasks (requested), got blocked=%v free=%v", result.BlockedTasks, result.FreeTasks)
	}
}

func TestEngine_ResolveReviewBlocks_WithReader_Rejected(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{"task-2": "rejected"}}
	engine := NewEngine(store, &mockTaskReader{}, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1", "task-2"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "review-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	result, err := engine.ResolveReviewBlocks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}

	blocked := false
	for _, id := range result.BlockedTasks {
		if id == "task-2" {
			blocked = true
			break
		}
	}
	if !blocked {
		t.Fatalf("expected task-2 in blocked tasks (rejected), got blocked=%v free=%v", result.BlockedTasks, result.FreeTasks)
	}
}

func TestEngine_ResolveReviewBlocks_WithReader_NeedsRevision(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{"task-2": "needs_revision"}}
	engine := NewEngine(store, &mockTaskReader{}, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1", "task-2"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "review-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	result, err := engine.ResolveReviewBlocks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}

	blocked := false
	for _, id := range result.BlockedTasks {
		if id == "task-2" {
			blocked = true
			break
		}
	}
	if !blocked {
		t.Fatalf("expected task-2 in blocked tasks (needs_revision), got blocked=%v free=%v", result.BlockedTasks, result.FreeTasks)
	}
}

func TestEngine_GetReviewBlockInfo_WithReader(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{
		"task-1": "approved",
		"task-2": "requested",
	}}
	engine := NewEngine(store, &mockTaskReader{}, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1", "task-2", "task-3"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-1", ToTaskID: "task-1", Type: EdgeReviewBlocks})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-2", ToTaskID: "task-2", Type: EdgeReviewBlocks})
	// task-3 has no review edge

	info, err := engine.GetReviewBlockInfo(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(info) != 2 {
		t.Fatalf("expected 2 review block info entries (task-1 and task-2), got %d: %v", len(info), info)
	}

	for _, entry := range info {
		switch entry.TaskID {
		case "task-1":
			if entry.Blocked {
				t.Errorf("expected task-1 to be unblocked (approved), blocked=%v reason=%s", entry.Blocked, entry.BlockedReason)
			}
			if entry.ReviewStatus != "approved" {
				t.Errorf("expected task-1 reviewStatus=approved, got %s", entry.ReviewStatus)
			}
		case "task-2":
			if !entry.Blocked {
				t.Errorf("expected task-2 to be blocked (requested), blocked=%v reason=%s", entry.Blocked, entry.BlockedReason)
			}
			if entry.ReviewStatus != "requested" {
				t.Errorf("expected task-2 reviewStatus=requested, got %s", entry.ReviewStatus)
			}
		}
	}
}

func TestEngine_ComputeProgressReviewBlocks(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{
		"task-2": "requested",
		"task-3": "approved",
	}}
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusPending,
		"task-3": runtime.TaskStatusPending,
	}}
	engine := NewEngine(store, reader, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-2", ToTaskID: "task-3", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-2", ToTaskID: "task-2", Type: EdgeReviewBlocks})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-3", ToTaskID: "task-3", Type: EdgeReviewBlocks})

	progress, summary, err := engine.ComputeProgressReviewBlocks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	// review_blocks upstream placeholders are not executable tasks and should
	// not count toward workflow progress totals.
	if progress.TotalTasks != 3 {
		t.Fatalf("expected 3 executable tasks, got %d", progress.TotalTasks)
	}
	if summary.ReviewBlocked != 1 {
		t.Fatalf("expected 1 review-blocked task (task-2), got %d", summary.ReviewBlocked)
	}
	if summary.AwaitingReview != 1 {
		t.Fatalf("expected 1 awaiting review (task-2), got %d", summary.AwaitingReview)
	}
}

func TestEngine_ResolveReviewBlocks_LegacyFallback(t *testing.T) {
	// Without a ReviewStatusReader, edge existence alone should result in blocked.
	ctx := context.Background()
	store := NewMemoryStore()
	engine := NewEngine(store, &mockTaskReader{}) // no ReviewStatusReader

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1", "task-2"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "review-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	result, err := engine.ResolveReviewBlocks(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Legacy: edge existence alone = blocked
	blocked := false
	for _, id := range result.BlockedTasks {
		if id == "task-2" {
			blocked = true
			break
		}
	}
	if !blocked {
		t.Fatalf("expected task-2 in blocked tasks (legacy fallback), got blocked=%v free=%v", result.BlockedTasks, result.FreeTasks)
	}
}

func TestEngine_ReviewBlockInfo_LegacyFallback(t *testing.T) {
	// Without a ReviewStatusReader, GetReviewBlockInfo should still report tasks with review edges.
	ctx := context.Background()
	store := NewMemoryStore()
	engine := NewEngine(store, &mockTaskReader{}) // no ReviewStatusReader

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-1", ToTaskID: "task-1", Type: EdgeReviewBlocks})

	info, err := engine.GetReviewBlockInfo(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(info) != 1 {
		t.Fatalf("expected 1 info entry, got %d", len(info))
	}
	if !info[0].Blocked {
		t.Fatal("expected legacy mode to report blocked")
	}
	if info[0].BlockedReason != "review_blocks edge (no review reader)" {
		t.Fatalf("expected legacy blocked reason, got %s", info[0].BlockedReason)
	}
}


// ── Round 3 Convergence: Review Authority Scoping ──

func TestEngine_IsBlockedByReview_ScopeArtifactHashHonorsApproval(t *testing.T) {
	// When review scope has ArtifactHash matching the current task scope,
	// approval should be honored even if timestamps suggest staleness.
	now := time.Now().UTC()
	reviewResolved := now.Add(-30 * time.Minute)

	// Scenario: task updated after review (timestamp says stale)
	// BUT artifact hash matches (scope says content unchanged)
	blocked := IsBlockedByReview("approved", &reviewResolved, now,
		"abc123", "", // task artifact hash = abc123
		"abc123", "") // review artifact hash = abc123 (match!)
	if blocked {
		t.Fatal("expected not blocked: artifact hash matches, content unchanged")
	}
}

func TestEngine_IsBlockedByReview_ScopeArtifactHashMismatchBlocks(t *testing.T) {
	// When artifact hash differs, fall back to timestamp check.
	now := time.Now().UTC()
	reviewResolved := now.Add(-30 * time.Minute)

	// Different hash = content changed, and task was updated after review = stale.
	blocked := IsBlockedByReview("approved", &reviewResolved, now,
		"def456", "", // task hash changed
		"abc123", "") // review hash = old hash
	if !blocked {
		t.Fatal("expected blocked: artifact hash mismatch and task updated after review")
	}
}

func TestEngine_IsBlockedByReview_ScopeKnowledgeVersionHonorsApproval(t *testing.T) {
	// When knowledge version ID matches, honor approval regardless of timestamps.
	now := time.Now().UTC()
	reviewResolved := now.Add(-1 * time.Hour)

	blocked := IsBlockedByReview("approved", &reviewResolved, now,
		"", "kv-42", // task knowledge version
		"", "kv-42") // review knowledge version (match!)
	if blocked {
		t.Fatal("expected not blocked: knowledge version matches")
	}
}

func TestEngine_IsBlockedByReview_ScopeFallbackTimestampWhenNoScope(t *testing.T) {
	// Legacy fallback: no scope info provided, use timestamp.
	now := time.Now().UTC()
	reviewResolved := now.Add(-1 * time.Hour)

	// Task updated after review resolved with no scope → stale.
	blocked := IsBlockedByReview("approved", &reviewResolved, now,
		"", "", // no task scope
		"", "") // no review scope
	if !blocked {
		t.Fatal("expected blocked: no scope, task updated after review")
	}

	// Task not updated after review → not stale.
	blocked = IsBlockedByReview("approved", &reviewResolved, reviewResolved,
		"", "",
		"", "")
	if blocked {
		t.Fatal("expected not blocked: no scope, task NOT updated after review")
	}
}

func TestEngine_IsBlockedByReview_RejectedAlwaysBlocked(t *testing.T) {
	// Rejected reviews always block regardless of scope or timestamps.
	now := time.Now().UTC()
	blocked := IsBlockedByReview("rejected", &now, now,
		"abc", "",
		"abc", "")
	if !blocked {
		t.Fatal("expected blocked: rejected review always blocks")
	}
}

func TestEngine_IsBlockedByReview_NoReview(t *testing.T) {
	blocked := IsBlockedByReview("", nil, time.Time{},
		"", "",
		"", "")
	if !blocked {
		t.Fatal("expected blocked: no review always blocks")
	}
}
