package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// TickLiteWorldEngineProvider implements WorldEngineProvider by reading from
// a WorldTickEngine EventLog (pre-populated by ``WorldSeed → tick → EventLog``).
//
// Unlike WorldEngineAdapter (which calls LLM-heavy V1 scripts to generate
// underwater events on the fly), TickLiteAdapter reads deterministic events
// that have already been committed by the WorldTickEngine.
//
// Usage:
//
//	import adapt "path/to/adapter"
//	provider := adapt.NewTickLiteAdapter(
//	    "/path/to/world.db",
//	    "/path/to/world-engine",
//	    "/path/to/world_seed",
//	    120 * time.Second,
//	)
type TickLiteWorldEngineProvider struct {
	DBPath              string
	ProjectPath         string
	CompiledDir         string
	ChapterTickRangesPath string // optional: path to chapter_tick_ranges.json
	ChapterContextDir   string // optional: path to compiled chapter_context/
	CalendarFilePath    string // optional: path to calendar_context.json
	Timeout             time.Duration
	UVCacheDir          string // optional
}

// NewTickLiteAdapter creates a TickLiteWorldEngineProvider.
//
// Parameters:
//   - dbPath: path to SQLite database file (world.db)
//   - projectPath: path to world-engine project root (for scripts/)
//   - compiledDir: path to compiled world_seed directory
//   - timeout: timeout for Python CLI calls
func NewTickLiteAdapter(dbPath, projectPath, compiledDir string, timeout time.Duration) *TickLiteWorldEngineProvider {
	if dbPath != "" && !strings.HasPrefix(dbPath, "/") {
		if abs, err := filepath.Abs(dbPath); err == nil {
			dbPath = abs
		}
	}
	return &TickLiteWorldEngineProvider{
		DBPath:      dbPath,
		ProjectPath: projectPath,
		CompiledDir: compiledDir,
		Timeout:     timeout,
	}
}

// ── helpers ───────────────────────────────────────────────────────────────

func (a *TickLiteWorldEngineProvider) scriptPath() string {
	return filepath.Join(a.ProjectPath, "scripts", "tick_lite_query.py")
}

func (a *TickLiteWorldEngineProvider) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	timeout := a.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return context.WithTimeout(ctx, timeout)
}

func (a *TickLiteWorldEngineProvider) configureCommand(cmd *exec.Cmd) {
	cmd.Dir = a.ProjectPath
	if a.UVCacheDir != "" {
		_ = os.MkdirAll(a.UVCacheDir, 0o755)
		cmd.Env = append(os.Environ(), "UV_CACHE_DIR="+a.UVCacheDir)
	}
}

// runScript executes ``uv run python scripts/tick_lite_query.py <subcommand> [args...]``
// and unmarshals the JSON stdout into *result.
func (a *TickLiteWorldEngineProvider) runScript(ctx context.Context, result interface{}, subcommand string, args ...string) error {
	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	cliArgs := append([]string{
		"run", "python", a.scriptPath(),
		"--json",
		subcommand,
	}, args...)

	cmd := exec.CommandContext(ctxWithTimeout, "uv", cliArgs...)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("tick_lite_query %s: %v\nstderr: %s", subcommand, err, stderr.String())
	}

	if err := json.Unmarshal(stdout.Bytes(), result); err != nil {
		return fmt.Errorf("tick_lite_query %s JSON parse: %w\nstdout: %s", subcommand, err, stdout.String())
	}

	return nil
}

// ── WorldEngineProvider implementation ────────────────────────────────────

// Initialize loads the world seed, commits seed events, and optionally
// advances the world to a pre-configured tick count.
//
// For Tick-lite, we initialise and run to a default tick budget
// (500 ticks ≈ ~21 world-days of hour-level simulation).
func (a *TickLiteWorldEngineProvider) Initialize(ctx context.Context) (*WorldInitResult, error) {
	if a.DBPath == "" || a.ProjectPath == "" || a.CompiledDir == "" {
		return nil, nil
	}

	var result struct {
		OK        bool   `json:"ok"`
		WorldID   string `json:"world_id"`
		EventCount int   `json:"event_count"`
	}

	// Determine max tick from chapter_tick_ranges.json if available.
	maxTick := 500 // fallback
	if a.ChapterTickRangesPath != "" {
		if data, err := os.ReadFile(a.ChapterTickRangesPath); err == nil {
			var ranges struct {
				Chapters []struct {
					TickEnd int `json:"tick_end"`
				} `json:"chapters"`
			}
			if json.Unmarshal(data, &ranges) == nil {
				for _, r := range ranges.Chapters {
					if r.TickEnd > maxTick {
						maxTick = r.TickEnd
					}
				}
			}
		}
	}
	runTo := fmt.Sprintf("%d", maxTick)
	err := a.runScript(ctx, &result, "init",
		"--world-seed", a.CompiledDir,
		"--db", a.DBPath,
		"--run-to", runTo,
	)
	if err != nil {
		return nil, fmt.Errorf("tick-lite init: %w", err)
	}

	initResult := &WorldInitResult{
		OK:             result.OK,
		WorldID:        result.WorldID,
		EventCount:     result.EventCount,
		InitializedNow: true,
	}

	if !result.OK {
		return initResult, fmt.Errorf("tick-lite init incomplete")
	}

	return initResult, nil
}

// QueryWorldSnapshot builds a WorldSnapshot for the given chapter by reading
// from the pre-populated EventLog — NO LLM calls.
func (a *TickLiteWorldEngineProvider) QueryWorldSnapshot(ctx context.Context, chapterNum int, povIDs []string) (*WorldSnapshot, error) {
	if a.DBPath == "" || a.ProjectPath == "" {
		return nil, nil
	}

	args := []string{
		"--db", a.DBPath,
		"--chapter", fmt.Sprintf("%d", chapterNum),
	}
	if a.CompiledDir != "" {
		args = append(args, "--world-seed", a.CompiledDir)
	}
	for _, pid := range povIDs {
		args = append(args, "--pov", pid)
	if a.ChapterTickRangesPath != "" {
		args = append(args, "--chapter-tick-ranges", a.ChapterTickRangesPath)
	}
	if a.CalendarFilePath != "" {
		args = append(args, "--calendar-file", a.CalendarFilePath)
	}
	if a.ChapterContextDir != "" {
		args = append(args, "--chapter-context-file", a.ChapterContextDir)
	}
	}


	var snap WorldSnapshot
	err := a.runScript(ctx, &snap, "snapshot", args...)
	if err != nil {
		fmt.Printf("  ⚠ tick-lite snapshot (ch%02d): %v\n", chapterNum, err)
		return nil, nil
	}

	if snap.WorldID == "" {
		snap.WorldID = "tick_lite_world"
	}
	if snap.Chapter == 0 {
		snap.Chapter = chapterNum
	}
	if len(snap.POVCharacterIDs) == 0 {
		snap.POVCharacterIDs = append([]string(nil), povIDs...)
	}
	snap.WorldInitialized = true

	return &snap, nil
}
// ── Stub methods (delegate to noop — Tick-lite doesn't need these yet) ────

func (a *TickLiteWorldEngineProvider) QueryForbiddenFacts(ctx context.Context, characterIDs []string) ([]ForbiddenFact, error) {
	return nil, nil
}

func (a *TickLiteWorldEngineProvider) CommitUnderwaterEvents(ctx context.Context, events []map[string]interface{}) error {
	return nil // events are pre-committed by WorldTickEngine
}

func (a *TickLiteWorldEngineProvider) GenerateNPCTimeline(ctx context.Context, chapterNum int) (*NPCTimelineResult, error) {
	return nil, nil
}

func (a *TickLiteWorldEngineProvider) QueryCognitiveContext(ctx context.Context, povIDs []string, chapterNum int) string {
	return ""
}

func (a *TickLiteWorldEngineProvider) RunFlashbackCandidates(ctx context.Context, chapterNum int) string {
	return ""
}

func (a *TickLiteWorldEngineProvider) RunDreamContext(ctx context.Context, chapterNum int) string {
	return ""
}

func (a *TickLiteWorldEngineProvider) RunChapterHealthCheck(ctx context.Context, chapterNum int) string {
	return ""
}

func (a *TickLiteWorldEngineProvider) GenerateCorrections(ctx context.Context, auditJSON string) string {
	return ""
}

func (a *TickLiteWorldEngineProvider) RunNovelClosureCheck(ctx context.Context) ([]ClosureFinding, error) {
	return nil, nil
}

func (a *TickLiteWorldEngineProvider) RunFinalAudit(ctx context.Context) (*WEAuditResult, error) {
	return nil, nil
}

// ── P1 stub methods ──

func (a *TickLiteWorldEngineProvider) RunNPCDecision(ctx context.Context, npcID string, tick int, worldID string) (*NPCDecisionResult, error) {
	return nil, nil
}

func (a *TickLiteWorldEngineProvider) RunFourthWallStatus(ctx context.Context, mode string) (*FourthWallStatus, error) {
	return nil, nil
}

func (a *TickLiteWorldEngineProvider) RunDensityReport(ctx context.Context, worldID string) (*DensityReport, error) {
	return nil, nil
}

func (a *TickLiteWorldEngineProvider) RunGoalList(ctx context.Context, worldID string) ([]GoalStatus, error) {
	return nil, nil
}

func (a *TickLiteWorldEngineProvider) RunEntityProjection(ctx context.Context, entityID string, tick int) (*EntityProjectionResult, error) {
	return nil, nil
}

func (a *TickLiteWorldEngineProvider) RunEvalP1_5(ctx context.Context, runs int, world string) (json.RawMessage, error) {
	return nil, nil
}
