package adapter

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// testWorldEngineProject reuses the same helper from we_adapter_test.go.
// (It's defined in we_adapter_test.go, same package — accessible here.)

// testTickLiteCompiledDir returns the path to a test world_seed directory.
func testTickLiteCompiledDir(t *testing.T, project string) string {
	t.Helper()
	// Try to find a compiled world_seed in the project fixtures.
	candidates := []string{
		filepath.Join(project, "fixtures", "world_seed_v2"),
		filepath.Join(project, "fixtures", "world_seed_test"),
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "manifest.json")); err == nil {
			return c
		}
	}
	// Create a minimal world_seed for testing
	dir := t.TempDir()
	manifest := `{"schema_version": "test", "world_id": "test_world", "files": ["entities.json", "seed_events.json"]}`
	entities := `[{"entity_id": "alice", "name": "Alice", "role": "protagonist", "known_facts": []}]`
	seedEvents := `[]`
	_ = os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0644)
	_ = os.WriteFile(filepath.Join(dir, "entities.json"), []byte(entities), 0644)
	_ = os.WriteFile(filepath.Join(dir, "seed_events.json"), []byte(seedEvents), 0644)
	return dir
}

func newTestTickLiteAdapter(t *testing.T, project, dbPath, compiledDir string) *TickLiteWorldEngineProvider {
	t.Helper()
	return &TickLiteWorldEngineProvider{
		DBPath:      dbPath,
		ProjectPath: project,
		CompiledDir: compiledDir,
		Timeout:     60 * time.Second,
		UVCacheDir:  filepath.Join(t.TempDir(), "uv-cache"),
	}
}

// ────────────────────────────────────────
// Initialize
// ────────────────────────────────────────

func TestTickLiteAdapter_Initialize(t *testing.T) {
	project := testWorldEngineProject(t)
	compiledDir := testTickLiteCompiledDir(t, project)
	dbPath := filepath.Join(t.TempDir(), "test.db")

	adapter := newTestTickLiteAdapter(t, project, dbPath, compiledDir)
	ctx := context.Background()

	result, err := adapter.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if !result.OK {
		t.Fatalf("expected OK=true, got missing=%v", result.Missing)
	}
	if result.WorldID == "" {
		t.Fatal("expected non-empty WorldID")
	}
	if result.EventCount <= 0 {
		t.Fatalf("expected EventCount > 0, got %d", result.EventCount)
	}
}

func TestTickLiteAdapter_Initialize_NoDB(t *testing.T) {
	project := testWorldEngineProject(t)
	adapter := newTestTickLiteAdapter(t, project, "", "")
	ctx := context.Background()

	result, err := adapter.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if result != nil {
		t.Fatal("expected nil result when no DB configured")
	}
}

// ────────────────────────────────────────
// QueryWorldSnapshot
// ────────────────────────────────────────

func TestTickLiteAdapter_QueryWorldSnapshot(t *testing.T) {
	project := testWorldEngineProject(t)
	compiledDir := testTickLiteCompiledDir(t, project)
	dbPath := filepath.Join(t.TempDir(), "test.db")

	adapter := newTestTickLiteAdapter(t, project, dbPath, compiledDir)
	ctx := context.Background()

	// Initialize first
	_, err := adapter.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	// Query snapshot for chapter 1
	snap, err := adapter.QueryWorldSnapshot(ctx, 1, []string{"alice"})
	if err != nil {
		t.Fatalf("QueryWorldSnapshot: %v", err)
	}
	if snap == nil {
		t.Fatal("expected non-nil snapshot")
	}
	if snap.WorldID == "" {
		t.Fatal("expected non-empty WorldID")
	}
	if snap.Chapter != 1 {
		t.Fatalf("expected Chapter=1, got %d", snap.Chapter)
	}
	if !snap.WorldInitialized {
		t.Fatal("expected WorldInitialized=true")
	}
	t.Logf("snapshot: ch=%d events=%d chars=%d",
		snap.Chapter, snap.EventCount, len(snap.CharacterStates))
}

func TestTickLiteAdapter_QueryWorldSnapshot_MultipleChapters(t *testing.T) {
	project := testWorldEngineProject(t)
	compiledDir := testTickLiteCompiledDir(t, project)
	dbPath := filepath.Join(t.TempDir(), "test.db")

	adapter := newTestTickLiteAdapter(t, project, dbPath, compiledDir)
	ctx := context.Background()

	// Initialize with tick budget
	_, err := adapter.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	// Query snapshots for multiple chapters
	for ch := 1; ch <= 5; ch++ {
		snap, err := adapter.QueryWorldSnapshot(ctx, ch, []string{"alice"})
		if err != nil {
			t.Fatalf("QueryWorldSnapshot ch%d: %v", ch, err)
		}
		if snap == nil {
			t.Fatalf("nil snapshot at ch%d", ch)
		}
		if !snap.WorldInitialized {
			t.Fatalf("WorldInitialized=false at ch%d", ch)
		}
		t.Logf("ch%d: events=%d chars=%d", ch, snap.EventCount, len(snap.CharacterStates))
	}
}

func TestTickLiteAdapter_QueryWorldSnapshot_NoDB(t *testing.T) {
	project := testWorldEngineProject(t)
	adapter := newTestTickLiteAdapter(t, project, "", "")
	ctx := context.Background()

	snap, err := adapter.QueryWorldSnapshot(ctx, 1, []string{"alice"})
	if err != nil {
		t.Fatalf("QueryWorldSnapshot: %v", err)
	}
	if snap != nil {
		t.Fatal("expected nil snapshot when no DB configured")
	}
}

// ────────────────────────────────────────
// Edge cases
// ────────────────────────────────────────

func TestTickLiteAdapter_EmptyWorldSeed(t *testing.T) {
	project := testWorldEngineProject(t)
	// Use a temp dir with no manifest to verify graceful failure
	emptyDir := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "test.db")

	adapter := newTestTickLiteAdapter(t, project, dbPath, emptyDir)
	ctx := context.Background()

	result, err := adapter.Initialize(ctx)
	if err == nil {
		t.Fatal("expected error from empty world seed, got nil")
	}
	if result != nil {
		t.Logf("result: OK=%v events=%d", result.OK, result.EventCount)
	}
}
