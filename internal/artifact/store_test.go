package artifact

import (
	"context"
	"testing"
	"time"
)

func TestMemoryStore_CreateAndGet(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	a := Artifact{
		ID:        s.NewID(),
		TaskID:    "task-1",
		Type:      TypeJSON,
		Name:      "output.json",
		Path:      "/tmp/output.json",
		Checksum:  "sha256:abc123",
		SizeBytes: 1024,
		CreatedAt: time.Now().UTC(),
	}

	if err := s.Create(ctx, a); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetByID(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "output.json" {
		t.Fatalf("expected output.json, got %s", got.Name)
	}
	if got.Type != TypeJSON {
		t.Fatalf("expected json type, got %s", got.Type)
	}
}

func TestMemoryStore_ListByTask(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	s.Create(ctx, Artifact{ID: s.NewID(), TaskID: "task-1", Type: TypeJSON, Name: "a1", CreatedAt: time.Now().UTC()})
	s.Create(ctx, Artifact{ID: s.NewID(), TaskID: "task-1", Type: TypeDocument, Name: "a2", CreatedAt: time.Now().UTC()})
	s.Create(ctx, Artifact{ID: s.NewID(), TaskID: "task-2", Type: TypeImage, Name: "a3", CreatedAt: time.Now().UTC()})

	arts, err := s.ListByTask(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) != 2 {
		t.Fatalf("expected 2 artifacts, got %d", len(arts))
	}

	arts, err = s.ListByTask(ctx, "task-2")
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) != 1 {
		t.Fatalf("expected 1 artifact, got %d", len(arts))
	}
}

func TestMemoryStore_ListByWorkflow(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	s.Create(ctx, Artifact{ID: s.NewID(), TaskID: "task-1", WorkflowID: "wf-1", Type: TypeJSON, Name: "a1", CreatedAt: time.Now().UTC()})
	s.Create(ctx, Artifact{ID: s.NewID(), TaskID: "task-2", WorkflowID: "wf-1", Type: TypeDocument, Name: "a2", CreatedAt: time.Now().UTC()})
	s.Create(ctx, Artifact{ID: s.NewID(), TaskID: "task-3", WorkflowID: "wf-2", Type: TypeImage, Name: "a3", CreatedAt: time.Now().UTC()})

	arts, err := s.ListByWorkflow(ctx, "wf-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) != 2 {
		t.Fatalf("expected 2 artifacts, got %d", len(arts))
	}
}

func TestMemoryStore_Delete(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	a := Artifact{ID: s.NewID(), TaskID: "task-1", WorkflowID: "wf-1", Type: TypeJSON, Name: "a1", CreatedAt: time.Now().UTC()}
	s.Create(ctx, a)

	if err := s.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}

	_, err := s.GetByID(ctx, a.ID)
	if err == nil {
		t.Error("expected error after delete")
	}

	arts, _ := s.ListByTask(ctx, "task-1")
	if len(arts) != 0 {
		t.Fatalf("expected 0 artifacts after delete, got %d", len(arts))
	}

	arts, _ = s.ListByWorkflow(ctx, "wf-1")
	if len(arts) != 0 {
		t.Fatalf("expected 0 workflow artifacts after delete, got %d", len(arts))
	}
}

func TestFileStore_PersistenceAfterReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	s1, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	a := Artifact{
		ID:         "art-persist-1",
		TaskID:     "task-1",
		WorkflowID: "wf-1",
		Type:       TypeVideo,
		Name:       "final.mp4",
		Path:       "/output/final.mp4",
		Checksum:   "sha256:def456",
		SizeBytes:  1048576,
		Metadata:   map[string]interface{}{"duration": "120s", "resolution": "1920x1080"},
		CreatedAt:  time.Now().UTC(),
	}
	if err := s1.Create(ctx, a); err != nil {
		t.Fatal(err)
	}

	s2, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := s2.GetByID(ctx, "art-persist-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "final.mp4" {
		t.Fatalf("expected final.mp4, got %s", got.Name)
	}
	if got.Type != TypeVideo {
		t.Fatalf("expected video type, got %s", got.Type)
	}
	if got.Checksum != "sha256:def456" {
		t.Fatalf("expected checksum, got %s", got.Checksum)
	}

	arts, err := s2.ListByTask(ctx, "task-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) != 1 {
		t.Fatalf("expected 1 artifact, got %d", len(arts))
	}

	arts, err = s2.ListByWorkflow(ctx, "wf-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(arts) != 1 {
		t.Fatalf("expected 1 workflow artifact, got %d", len(arts))
	}
}

func TestFileStore_DeleteRemovesFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	s, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	a := Artifact{ID: "art-del-1", TaskID: "task-1", Type: TypeJSON, Name: "a1", CreatedAt: time.Now().UTC()}
	s.Create(ctx, a)

	if err := s.Delete(ctx, "art-del-1"); err != nil {
		t.Fatal(err)
	}

	s2, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	_, err = s2.GetByID(ctx, "art-del-1")
	if err == nil {
		t.Error("expected error after delete and reopen")
	}
}
