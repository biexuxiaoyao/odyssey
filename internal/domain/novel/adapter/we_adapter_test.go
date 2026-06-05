package adapter

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// testWorldEngineProject skips if uv or the world-engine project is unavailable.
func testWorldEngineProject(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("uv"); err != nil {
		t.Skip("uv not available for world-engine integration test")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate adapter test file")
	}
	project := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "..", "world-engine"))
	script := filepath.Join(project, "scripts", "init_setting.py")
	if _, err := os.Stat(script); err != nil {
		t.Skipf("world-engine project not available at %s", project)
	}
	return project
}

// testUVCacheDir returns a temp directory for uv cache, avoiding writes to
// the world-engine project tree which may not be writable.
func testUVCacheDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "uv-cache")
}

// seedTempDB creates a temporary SQLite database with seed events via init_setting.py.
func seedTempDB(t *testing.T, project string) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "zhongyaowei.db")
	compiledDir := filepath.Clean(filepath.Join(project, "..", "novel-framework", "instances", "zhongyaowei", "compiled"))

	cmd := exec.Command("uv", "run", "python",
		filepath.Join(project, "scripts", "init_setting.py"),
		"--compiled-dir", compiledDir,
		"--db", dbPath,
	)
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "UV_CACHE_DIR="+testUVCacheDir(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("seed temp DB: %v\noutput: %s", err, string(out))
	}
	return dbPath
}

func newTestAdapter(t *testing.T, project, dbPath string) *WorldEngineAdapter {
	t.Helper()
	return &WorldEngineAdapter{
		DBPath:      dbPath,
		ProjectPath: project,
		Timeout:     60 * time.Second,
	}
}

// ────────────────────────────────────────
// Initialize
// ────────────────────────────────────────

func TestWorldEngineAdapter_Initialize(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := seedTempDB(t, project)
	adapter := newTestAdapter(t, project, dbPath)
	ctx := context.Background()

	result, err := adapter.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if !result.OK {
		t.Fatalf("expected OK, got missing=%v", result.Missing)
	}
	if result.WorldID != "zhongyaowei_world" {
		t.Fatalf("expected world_id=zhongyaowei_world, got %q", result.WorldID)
	}
	if result.EventCount == 0 {
		t.Log("Initialize: EventCount is 0 — may be expected with seed DB")
	}
	t.Logf("Initialize OK: world=%s events=%d", result.WorldID, result.EventCount)
}

func TestWorldEngineAdapter_Initialize_EmptyConfig(t *testing.T) {
	ctx := context.Background()

	t.Run("both empty", func(t *testing.T) {
		a := &WorldEngineAdapter{DBPath: "", ProjectPath: "", Timeout: 5 * time.Second}
		result, err := a.Initialize(ctx)
		if err != nil {
			t.Fatalf("expected nil error for empty config, got: %v", err)
		}
		if result != nil {
			t.Fatalf("expected nil result for empty config, got %#v", result)
		}
	})

	t.Run("partial config", func(t *testing.T) {
		a := &WorldEngineAdapter{DBPath: "/tmp/nonexistent.db", ProjectPath: "", Timeout: 5 * time.Second}
		result, err := a.Initialize(ctx)
		if err == nil {
			t.Fatal("expected error for partial config")
		}
		if result != nil {
			t.Fatalf("expected nil result for partial config, got %#v", result)
		}
	})
}

func TestWorldEngineAdapter_Initialize_TimeoutConfig(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := seedTempDB(t, project)

	t.Run("zero timeout defaults to 120s", func(t *testing.T) {
		a := &WorldEngineAdapter{DBPath: dbPath, ProjectPath: project, Timeout: 0}
		if a.Timeout != 0 {
			t.Fatal("expected zero timeout")
		}
		ctx, cancel := a.withTimeout(context.Background())
		defer cancel()
		// ctx should have a deadline (120s default from withTimeout)
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("expected deadline even with zero timeout default")
		}
	})

	t.Run("custom timeout", func(t *testing.T) {
		a := &WorldEngineAdapter{DBPath: dbPath, ProjectPath: project, Timeout: 30 * time.Second}
		ctx, cancel := a.withTimeout(context.Background())
		defer cancel()
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("expected deadline with custom timeout")
		}
		if time.Until(deadline) > 35*time.Second || time.Until(deadline) < 25*time.Second {
			t.Fatalf("expected deadline ~30s from now, got %v", time.Until(deadline))
		}
	})
}

// ────────────────────────────────────────
// QueryForbiddenFacts
// ────────────────────────────────────────

func TestWorldEngineAdapter_QueryForbiddenFacts(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := seedTempDB(t, project)
	adapter := newTestAdapter(t, project, dbPath)
	ctx := context.Background()

	// Query with known character IDs from zhongyaowei fixtures
	forbidden, err := adapter.QueryForbiddenFacts(ctx, []string{"song_wan", "jiang_ci"})
	if err != nil {
		t.Fatalf("QueryForbiddenFacts: %v", err)
	}
	t.Logf("ForbiddenFacts: %d facts", len(forbidden))
	for _, f := range forbidden {
		t.Logf("  forbidden: %s [%s] for %s", f.Statement, f.Sensitivity, f.ActorID)
		if f.FactID == "" {
			t.Error("expected non-empty FactID")
		}
		if f.ActorID == "" {
			t.Error("expected non-empty ActorID")
		}
	}
}

func TestWorldEngineAdapter_QueryForbiddenFacts_EmptyConfig(t *testing.T) {
	ctx := context.Background()
	a := &WorldEngineAdapter{DBPath: "", ProjectPath: "", Timeout: 5 * time.Second}
	result, err := a.QueryForbiddenFacts(ctx, []string{"song_wan"})
	if err != nil {
		t.Fatalf("expected nil error for empty config, got: %v", err)
	}
	if len(result) != 0 {
		t.Fatalf("expected empty result for empty config, got %d", len(result))
	}
}

func TestWorldEngineAdapter_QueryForbiddenFacts_EmptyIDs(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := seedTempDB(t, project)
	adapter := newTestAdapter(t, project, dbPath)
	ctx := context.Background()

	// Empty character IDs should return empty results gracefully
	forbidden, err := adapter.QueryForbiddenFacts(ctx, []string{})
	if err != nil {
		t.Fatalf("QueryForbiddenFacts with empty IDs: %v", err)
	}
	if len(forbidden) != 0 {
		t.Fatalf("expected 0 forbidden facts for empty IDs, got %d", len(forbidden))
	}
}

// ────────────────────────────────────────
// QueryWorldSnapshot
// ────────────────────────────────────────

func TestWorldEngineAdapter_QueryWorldSnapshot(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := seedTempDB(t, project)
	adapter := newTestAdapter(t, project, dbPath)
	ctx := context.Background()

	snapshot, err := adapter.QueryWorldSnapshot(ctx, 1, []string{"song_wan", "jiang_ci"})
	if err != nil {
		t.Fatalf("QueryWorldSnapshot: %v", err)
	}
	if snapshot == nil {
		t.Fatal("expected non-nil snapshot")
	}
	t.Logf("Snapshot: world=%s chars=%d objects=%d threads=%d events=%d",
		snapshot.WorldID,
		len(snapshot.CharacterStates),
		len(snapshot.RelevantObjects),
		len(snapshot.OpenPlotThreads),
		snapshot.EventCount,
	)
	if snapshot.WorldID != "zhongyaowei_world" {
		t.Fatalf("expected world_id=zhongyaowei_world, got %q", snapshot.WorldID)
	}
	if snapshot.Chapter != 1 {
		t.Fatalf("expected chapter=1, got %d", snapshot.Chapter)
	}
}

func TestWorldEngineAdapter_QueryWorldSnapshot_EmptyConfig(t *testing.T) {
	ctx := context.Background()
	a := &WorldEngineAdapter{DBPath: "", ProjectPath: "", Timeout: 5 * time.Second}
	result, err := a.QueryWorldSnapshot(ctx, 1, nil)
	if err != nil {
		t.Fatalf("expected nil error for empty config, got: %v", err)
	}
	if result != nil {
		t.Fatalf("expected nil result for empty config, got %#v", result)
	}
}

func TestWorldEngineAdapter_QueryWorldSnapshot_ChapterBoundaries(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := seedTempDB(t, project)
	adapter := newTestAdapter(t, project, dbPath)
	ctx := context.Background()

	t.Run("chapter 25 (last)", func(t *testing.T) {
		snapshot, err := adapter.QueryWorldSnapshot(ctx, 25, []string{"song_wan"})
		if err != nil {
			t.Fatalf("QueryWorldSnapshot ch25: %v", err)
		}
		if snapshot == nil {
			t.Fatal("expected non-nil snapshot for ch25")
		}
		if snapshot.Chapter != 25 {
			t.Fatalf("expected chapter=25, got %d", snapshot.Chapter)
		}
	})

	t.Run("chapter 0 (invalid)", func(t *testing.T) {
		snapshot, err := adapter.QueryWorldSnapshot(ctx, 0, []string{"song_wan"})
		if err != nil {
			t.Fatalf("QueryWorldSnapshot ch0: %v", err)
		}
		if snapshot == nil {
			t.Fatal("expected non-nil snapshot for ch0")
		}
	})
}

// ────────────────────────────────────────
// QueryCognitiveContext
// ────────────────────────────────────────

func TestWorldEngineAdapter_QueryCognitiveContext(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := seedTempDB(t, project)
	adapter := newTestAdapter(t, project, dbPath)
	ctx := context.Background()

	result := adapter.QueryCognitiveContext(ctx, []string{"song_wan", "jiang_ci"}, 1)
	// Cognitive context may be empty if no public/forbidden facts are in the seed DB
	t.Logf("CognitiveContext length: %d chars", len([]rune(result)))
	// Should not panic or return error — returns empty string gracefully
	_ = result
}

func TestWorldEngineAdapter_QueryCognitiveContext_EmptyConfig(t *testing.T) {
	ctx := context.Background()
	a := &WorldEngineAdapter{DBPath: "", ProjectPath: "", Timeout: 5 * time.Second}
	result := a.QueryCognitiveContext(ctx, []string{"song_wan"}, 1)
	if result != "" {
		t.Fatalf("expected empty string for empty config, got %q", result)
	}
}

func TestWorldEngineAdapter_QueryCognitiveContext_EmptyPOV(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := seedTempDB(t, project)
	adapter := newTestAdapter(t, project, dbPath)
	ctx := context.Background()

	result := adapter.QueryCognitiveContext(ctx, []string{}, 1)
	if result != "" {
		t.Fatalf("expected empty string for empty POV list, got %q", result)
	}
}

// ────────────────────────────────────────
// NoopWorldEngineProvider
// ────────────────────────────────────────

func TestNoopWorldEngineProvider_AllMethodsReturnZeroValues(t *testing.T) {
	ctx := context.Background()
	n := &NoopWorldEngineProvider{}

	t.Run("Initialize", func(t *testing.T) {
		r, err := n.Initialize(ctx)
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("QueryForbiddenFacts", func(t *testing.T) {
		r, err := n.QueryForbiddenFacts(ctx, nil)
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("QueryWorldSnapshot", func(t *testing.T) {
		r, err := n.QueryWorldSnapshot(ctx, 0, nil)
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("CommitUnderwaterEvents", func(t *testing.T) {
		err := n.CommitUnderwaterEvents(ctx, nil)
		if err != nil {
			t.Fatalf("expected nil, got %v", err)
		}
	})

	t.Run("GenerateNPCTimeline", func(t *testing.T) {
		r, err := n.GenerateNPCTimeline(ctx, 0)
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("QueryCognitiveContext", func(t *testing.T) {
		r := n.QueryCognitiveContext(ctx, nil, 0)
		if r != "" {
			t.Fatalf("expected empty string, got %q", r)
		}
	})

	t.Run("RunFlashbackCandidates", func(t *testing.T) {
		r := n.RunFlashbackCandidates(ctx, 0)
		if r != "" {
			t.Fatalf("expected empty string, got %q", r)
		}
	})

	t.Run("RunDreamContext", func(t *testing.T) {
		r := n.RunDreamContext(ctx, 0)
		if r != "" {
			t.Fatalf("expected empty string, got %q", r)
		}
	})

	t.Run("RunChapterHealthCheck", func(t *testing.T) {
		r := n.RunChapterHealthCheck(ctx, 0)
		if r != "" {
			t.Fatalf("expected empty string, got %q", r)
		}
	})

	t.Run("GenerateCorrections", func(t *testing.T) {
		r := n.GenerateCorrections(ctx, "")
		if r != "" {
			t.Fatalf("expected empty string, got %q", r)
		}
	})

	t.Run("RunNovelClosureCheck", func(t *testing.T) {
		r, err := n.RunNovelClosureCheck(ctx)
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("RunFinalAudit", func(t *testing.T) {
		r, err := n.RunFinalAudit(ctx)
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("RunNPCDecision", func(t *testing.T) {
		r, err := n.RunNPCDecision(ctx, "", 0, "")
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("RunFourthWallStatus", func(t *testing.T) {
		r, err := n.RunFourthWallStatus(ctx, "")
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("RunDensityReport", func(t *testing.T) {
		r, err := n.RunDensityReport(ctx, "")
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("RunGoalList", func(t *testing.T) {
		r, err := n.RunGoalList(ctx, "")
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("RunEntityProjection", func(t *testing.T) {
		r, err := n.RunEntityProjection(ctx, "", 0)
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("RunEvalP1_5", func(t *testing.T) {
		r, err := n.RunEvalP1_5(ctx, 0, "")
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})
}

// ────────────────────────────────────────
// Flashback / Dream / HealthCheck (fast path: empty config returns "")
// ────────────────────────────────────────

func TestWorldEngineAdapter_EmptyConfigReturnsGracefully(t *testing.T) {
	ctx := context.Background()
	a := &WorldEngineAdapter{DBPath: "", ProjectPath: "", Timeout: 5 * time.Second}

	t.Run("RunFlashbackCandidates", func(t *testing.T) {
		r := a.RunFlashbackCandidates(ctx, 1)
		if r != "" {
			t.Fatalf("expected empty, got %q", r)
		}
	})

	t.Run("RunDreamContext", func(t *testing.T) {
		r := a.RunDreamContext(ctx, 1)
		if r != "" {
			t.Fatalf("expected empty, got %q", r)
		}
	})

	t.Run("RunChapterHealthCheck", func(t *testing.T) {
		r := a.RunChapterHealthCheck(ctx, 1)
		if r != "" {
			t.Fatalf("expected empty, got %q", r)
		}
	})

	t.Run("GenerateCorrections", func(t *testing.T) {
		r := a.GenerateCorrections(ctx, `{"test": true}`)
		if r != "" {
			t.Fatalf("expected empty, got %q", r)
		}
	})

	t.Run("RunNovelClosureCheck", func(t *testing.T) {
		r, err := a.RunNovelClosureCheck(ctx)
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})

	t.Run("RunFinalAudit", func(t *testing.T) {
		r, err := a.RunFinalAudit(ctx)
		if r != nil || err != nil {
			t.Fatalf("expected (nil, nil), got (%#v, %v)", r, err)
		}
	})
}

// ────────────────────────────────────────
// Initialize with check-only (idempotency)
// ────────────────────────────────────────

func TestWorldEngineAdapter_CheckInitialized(t *testing.T) {
	project := testWorldEngineProject(t)
	dbPath := seedTempDB(t, project)
	adapter := newTestAdapter(t, project, dbPath)
	ctx := context.Background()

	// Run Initialize first
	initResult, err := adapter.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if !initResult.OK {
		t.Fatalf("expected OK, got missing=%v", initResult.Missing)
	}

	// checkInitialized is private, but we test via Initialize which calls
	// runInit with checkOnly=false. The DB is already seeded, so
	// Initialize should be idempotent.
	result2, err := adapter.Initialize(ctx)
	if err != nil {
		t.Fatalf("second Initialize (idempotency check): %v", err)
	}
	if result2 != nil && !result2.OK {
		t.Fatalf("expected OK on second init, got missing=%v", result2.Missing)
	}
}

// ────────────────────────────────────────
// QueryForbiddenFacts with real populated DB
// ────────────────────────────────────────

func TestWorldEngineAdapter_QueryForbiddenFacts_WithRealDB(t *testing.T) {
	project := testWorldEngineProject(t)

	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Skip("cannot determine home dir:", err)
	}
	dbPath := filepath.Join(homeDir, "Projects/active/ai/world-engine/data/zhongyaowei.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Skipf("real WE database not found at %s", dbPath)
	}

	adapter := newTestAdapter(t, project, dbPath)
	ctx := context.Background()

	forbidden, err := adapter.QueryForbiddenFacts(ctx, []string{"song_wan", "jiang_ci"})
	if err != nil {
		t.Fatalf("QueryForbiddenFacts with real DB: %v", err)
	}
	if len(forbidden) == 0 {
		t.Log("no forbidden facts in real DB — may be expected")
	}
	t.Logf("ForbiddenFacts from real DB: %d facts", len(forbidden))
	for _, f := range forbidden {
		t.Logf("  fact=%q sensitivity=%q actor=%q", f.Statement[:min(len(f.Statement), 60)], f.Sensitivity, f.ActorID)
	}
}
