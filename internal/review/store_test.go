package review

import (
	"context"
	"testing"
	"time"
)

func TestMemoryStore_CreateAndGet(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	r := Review{
		ID:          s.NewID(),
		TaskID:      "task-1",
		Status:      StatusRequested,
		RequestedBy: "operator",
		Reason:      "content review needed",
		RequestedAt: time.Now().UTC(),
	}

	if err := s.Create(ctx, r); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetByID(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusRequested {
		t.Fatalf("expected requested, got %s", got.Status)
	}
	if got.RequestedBy != "operator" {
		t.Fatalf("expected operator, got %s", got.RequestedBy)
	}
}

func TestMemoryStore_ListByTask(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	s.Create(ctx, Review{ID: s.NewID(), TaskID: "task-1", Status: StatusRequested, RequestedBy: "op1", RequestedAt: time.Now().UTC()})
	s.Create(ctx, Review{ID: s.NewID(), TaskID: "task-1", Status: StatusApproved, RequestedBy: "op2", RequestedAt: time.Now().UTC()})
	s.Create(ctx, Review{ID: s.NewID(), TaskID: "task-2", Status: StatusRequested, RequestedBy: "op3", RequestedAt: time.Now().UTC()})

	revs, err := s.ListByTask(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != 2 {
		t.Fatalf("expected 2 reviews, got %d", len(revs))
	}
}

func TestMemoryStore_ListPending(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	s.Create(ctx, Review{ID: s.NewID(), TaskID: "task-1", Status: StatusRequested, RequestedBy: "op1", RequestedAt: time.Now().UTC()})
	s.Create(ctx, Review{ID: s.NewID(), TaskID: "task-2", Status: StatusApproved, RequestedBy: "op2", RequestedAt: time.Now().UTC()})
	s.Create(ctx, Review{ID: s.NewID(), TaskID: "task-3", Status: StatusRequested, RequestedBy: "op3", RequestedAt: time.Now().UTC()})

	revs, err := s.ListPending(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != 2 {
		t.Fatalf("expected 2 pending, got %d", len(revs))
	}
}

func TestMemoryStore_Update_Approve(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	r := Review{ID: s.NewID(), TaskID: "task-1", Status: StatusRequested, RequestedBy: "op1", RequestedAt: time.Now().UTC()}
	s.Create(ctx, r)

	now := time.Now().UTC()
	r.Status = StatusApproved
	r.ResolvedAt = &now
	r.ResolvedBy = "reviewer-1"
	r.Resolution = "looks good"

	if err := s.Update(ctx, r); err != nil {
		t.Fatal(err)
	}

	got, _ := s.GetByID(ctx, r.ID)
	if got.Status != StatusApproved {
		t.Fatalf("expected approved, got %s", got.Status)
	}
	if got.ResolvedBy != "reviewer-1" {
		t.Fatalf("expected reviewer-1, got %s", got.ResolvedBy)
	}

	revs, _ := s.ListPending(ctx)
	if len(revs) != 0 {
		t.Fatalf("expected 0 pending after approval, got %d", len(revs))
	}
}

func TestMemoryStore_Update_Reject(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	r := Review{ID: s.NewID(), TaskID: "task-1", Status: StatusRequested, RequestedBy: "op1", RequestedAt: time.Now().UTC()}
	s.Create(ctx, r)

	now := time.Now().UTC()
	r.Status = StatusRejected
	r.ResolvedAt = &now
	r.ResolvedBy = "reviewer-1"
	r.Resolution = "needs rework"

	if err := s.Update(ctx, r); err != nil {
		t.Fatal(err)
	}

	got, _ := s.GetByID(ctx, r.ID)
	if got.Status != StatusRejected {
		t.Fatalf("expected rejected, got %s", got.Status)
	}
}

func TestFileStore_PersistenceAfterReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	s1, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	r := Review{
		ID:          "rev-persist-1",
		TaskID:      "task-1",
		WorkflowID:  "wf-1",
		Status:      StatusRequested,
		RequestedBy: "operator",
		Reason:      "content review",
		RequestedAt: time.Now().UTC(),
		Metadata:    map[string]string{"priority": "high"},
	}
	if err := s1.Create(ctx, r); err != nil {
		t.Fatal(err)
	}

	s2, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := s2.GetByID(ctx, "rev-persist-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusRequested {
		t.Fatalf("expected requested, got %s", got.Status)
	}
	if got.RequestedBy != "operator" {
		t.Fatalf("expected operator, got %s", got.RequestedBy)
	}

	revs, err := s2.ListPending(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != 1 {
		t.Fatalf("expected 1 pending, got %d", len(revs))
	}

	revs, err = s2.ListByTask(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != 1 {
		t.Fatalf("expected 1 review for task, got %d", len(revs))
	}
}

func TestFileStore_UpdatePersists(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	s1, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	r := Review{
		ID:          "rev-update-1",
		TaskID:      "task-1",
		Status:      StatusRequested,
		RequestedBy: "operator",
		RequestedAt: time.Now().UTC(),
	}
	s1.Create(ctx, r)

	now := time.Now().UTC()
	r.Status = StatusApproved
	r.ResolvedAt = &now
	r.ResolvedBy = "reviewer-1"
	s1.Update(ctx, r)

	s2, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, _ := s2.GetByID(ctx, "rev-update-1")
	if got.Status != StatusApproved {
		t.Fatalf("expected approved after reopen, got %s", got.Status)
	}

	revs, _ := s2.ListPending(ctx)
	if len(revs) != 0 {
		t.Fatalf("expected 0 pending after approval, got %d", len(revs))
	}
}
