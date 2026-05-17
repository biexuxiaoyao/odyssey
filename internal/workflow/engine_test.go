package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/runtime"
)

type mockTaskReader struct {
	statuses map[string]runtime.TaskStatus
}

func (m *mockTaskReader) GetTaskStatus(_ context.Context, taskID string) (runtime.TaskStatus, error) {
	if s, ok := m.statuses[taskID]; ok {
		return s, nil
	}
	return runtime.TaskStatusPending, nil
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
