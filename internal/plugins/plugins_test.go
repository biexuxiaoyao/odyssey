package plugins

import (
	"context"
	"testing"
)

func TestExecutionContext_EnsureDefaults_SetsNilArtifacts(t *testing.T) {
	ec := ExecutionContext{
		TaskID: "task-1",
		State:  "running",
		Input:  map[string]string{},
	}
	ec.EnsureDefaults()
	if ec.Artifacts == nil {
		t.Fatal("expected Artifacts client to be non-nil after EnsureDefaults")
	}
	if ec.Reviews == nil {
		t.Fatal("expected Reviews client to be non-nil after EnsureDefaults")
	}
}

func TestExecutionContext_EnsureDefaults_DoesNotOverrideExistingClients(t *testing.T) {
	myArtifact := &mockArtifactClient{}
	myReview := &mockReviewClient{}
	ec := ExecutionContext{
		TaskID:    "task-1",
		Artifacts: myArtifact,
		Reviews:   myReview,
	}
	ec.EnsureDefaults()
	if ec.Artifacts != myArtifact {
		t.Fatal("EnsureDefaults should not replace existing Artifacts client")
	}
	if ec.Reviews != myReview {
		t.Fatal("EnsureDefaults should not replace existing Reviews client")
	}
}

func TestNilArtifactClient_ReturnsEmptyList(t *testing.T) {
	client := nilArtifactClient{}
	refs, err := client.ListByTask(context.Background(), "task-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(refs) != 0 {
		t.Fatalf("expected empty list, got %d items", len(refs))
	}
}

func TestNilReviewClient_ReturnsEmptyList(t *testing.T) {
	client := nilReviewClient{}
	refs, err := client.ListByTask(context.Background(), "task-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(refs) != 0 {
		t.Fatalf("expected empty list, got %d items", len(refs))
	}
}

func TestArtifactRef_Fields(t *testing.T) {
	ref := ArtifactRef{
		ID:     "art-1",
		Name:   "test.json",
		Type:   "json",
		TaskID: "task-1",
	}
	if ref.ID != "art-1" || ref.Name != "test.json" || ref.Type != "json" || ref.TaskID != "task-1" {
		t.Fatal("ArtifactRef field mismatch")
	}
}

func TestReviewRef_Fields(t *testing.T) {
	ref := ReviewRef{
		ID:     "rev-1",
		TaskID: "task-1",
		Status: "approved",
	}
	if ref.ID != "rev-1" || ref.TaskID != "task-1" || ref.Status != "approved" {
		t.Fatal("ReviewRef field mismatch")
	}
}

// mock clients for testing
type mockArtifactClient struct {
	refs []ArtifactRef
	err  error
}

func (m *mockArtifactClient) ListByTask(_ context.Context, taskID string) ([]ArtifactRef, error) {
	return m.refs, m.err
}

type mockReviewClient struct {
	refs []ReviewRef
	err  error
}

func (m *mockReviewClient) ListByTask(_ context.Context, taskID string) ([]ReviewRef, error) {
	return m.refs, m.err
}

func TestExecutionContext_CarryWorkflowID(t *testing.T) {
	ec := ExecutionContext{
		WorkflowID: "wf-1",
		TaskID:     "task-1",
		State:      "running",
		Input:      map[string]string{"key": "val"},
	}
	if ec.WorkflowID != "wf-1" {
		t.Fatalf("expected WorkflowID wf-1, got %s", ec.WorkflowID)
	}
	if ec.TaskID != "task-1" {
		t.Fatalf("expected TaskID task-1, got %s", ec.TaskID)
	}
	if ec.Input["key"] != "val" {
		t.Fatalf("expected Input[key]=val, got %s", ec.Input["key"])
	}
}

func TestExecutionContext_CarryTaskContext(t *testing.T) {
	ec := ExecutionContext{
		TaskContext: map[string]interface{}{"domain": "test"},
	}
	ec.EnsureDefaults()
	if ec.TaskContext["domain"] != "test" {
		t.Fatalf("expected TaskContext[domain]=test, got %v", ec.TaskContext["domain"])
	}
}
