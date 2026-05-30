package workflow

import (
	"context"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/runtime"
)

// ── Round 2 Convergence: UpdateWorkflowStatus respects review blocks ──
//
// collectTaskIDs includes edge endpoint IDs, so "rev-1" (from review_blocks)
// counts as a task in the workflow. All tests must provide a mock status for it.

func TestEngine_UpdateWorkflowStatus_ReviewBlocksBlocked(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{
		"task-2": "requested",
	}}
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusPending,
		"rev-1":  runtime.TaskStatusDone,
	}}
	engine := NewEngine(store, reader, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	updated, err := engine.UpdateWorkflowStatus(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != StatusBlocked {
		t.Fatalf("expected blocked (review requested), got %s", updated.Status)
	}
}

func TestEngine_UpdateWorkflowStatus_ReviewBlocksApproved(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{
		"task-2": "approved",
	}}
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusDone,
		"rev-1":  runtime.TaskStatusDone,
	}}
	engine := NewEngine(store, reader, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	updated, err := engine.UpdateWorkflowStatus(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != StatusCompleted {
		t.Fatalf("expected completed (review approved, all tasks done), got %s", updated.Status)
	}
}

func TestEngine_UpdateWorkflowStatus_ReviewBlocksRejected(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{
		"task-2": "rejected",
	}}
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusPending,
		"rev-1":  runtime.TaskStatusDone,
	}}
	engine := NewEngine(store, reader, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	updated, err := engine.UpdateWorkflowStatus(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != StatusBlocked {
		t.Fatalf("expected blocked (rejected), got %s", updated.Status)
	}
}

func TestEngine_UpdateWorkflowStatus_ReviewBlocksNeedsRevision(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{
		"task-2": "needs_revision",
	}}
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusPending,
		"rev-1":  runtime.TaskStatusDone,
	}}
	engine := NewEngine(store, reader, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	updated, err := engine.UpdateWorkflowStatus(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != StatusBlocked {
		t.Fatalf("expected blocked (needs_revision), got %s", updated.Status)
	}
}

func TestEngine_UpdateWorkflowStatus_ReviewBlocksNoReview(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{}} // no review
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusPending,
		"rev-1":  runtime.TaskStatusDone,
	}}
	engine := NewEngine(store, reader, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	updated, err := engine.UpdateWorkflowStatus(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != StatusBlocked {
		t.Fatalf("expected blocked (no review found), got %s", updated.Status)
	}
}

func TestEngine_UpdateWorkflowStatus_LegacyFallbackNoReader(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusDone,
		"rev-1":  runtime.TaskStatusDone,
	}}
	engine := NewEngine(store, reader) // no reviewSvc

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	updated, err := engine.UpdateWorkflowStatus(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Legacy: no review reader => review blocks not evaluated.
	// All tasks done => completed.
	if updated.Status != StatusCompleted {
		t.Fatalf("expected completed (legacy fallback, no review reader), got %s", updated.Status)
	}
}

// TestEngine_UpdateWorkflowStatus_ReviewDoesNotOverrideTerminal tests that
// review blocks do NOT un-set a terminal status like StatusFailed.
func TestEngine_UpdateWorkflowStatus_ReviewDoesNotOverrideTerminal(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	rr := &mockReviewReader{statuses: map[string]string{
		"task-2": "approved",
	}}
	reader := &mockTaskReader{statuses: map[string]runtime.TaskStatus{
		"task-1": runtime.TaskStatusDone,
		"task-2": runtime.TaskStatusFailed,
		"rev-1":  runtime.TaskStatusDone,
	}}
	engine := NewEngine(store, reader, rr)

	wf, _ := engine.CreateWorkflow(ctx, CreateWorkflowRequest{
		TemplateID:  "test",
		RootTaskIDs: []string{"task-1"},
	})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "task-1", ToTaskID: "task-2", Type: EdgeDependsOn})
	engine.AddEdge(ctx, wf.ID, AddEdgeRequest{FromTaskID: "rev-1", ToTaskID: "task-2", Type: EdgeReviewBlocks})

	updated, err := engine.UpdateWorkflowStatus(ctx, wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != StatusFailed {
		t.Fatalf("expected failed (terminal not overridden), got %s", updated.Status)
	}
}
