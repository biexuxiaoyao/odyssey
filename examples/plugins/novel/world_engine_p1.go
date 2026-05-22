package novel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
)

// ═══════════════════════════════════════════════════════════════
// P1 / P1.5 数据模型
// ═══════════════════════════════════════════════════════════════

// NPCDecisionResult holds the output of `world-engine npc decide`.
type NPCDecisionResult struct {
	NpcID              string          `json:"npc_id"`
	Decision           json.RawMessage `json:"decision"`
	ConstraintsApplied int             `json:"constraints_applied"`
	Violations         []string        `json:"constraint_violations"`
	Attempts           int             `json:"attempts"`
}

// FourthWallStatus holds the output of `world-engine fourth-wall status`.
type FourthWallStatus struct {
	Mode          string `json:"mode"`
	SeedsInjected int    `json:"seeds_injected"`
	ZoneBlurs     int    `json:"zone_blurs"`
}

// TickResult holds the output of `world-engine tick run`.
type TickResult struct {
	CurrentTick int `json:"current_tick"`
	OffScreen   int `json:"off_screen_ticks"`
	Dream       int `json:"dream_ticks"`
	Narrative   int `json:"narrative_ticks"`
}

// ViewportResult holds the output of `world-engine narrative select`.
type ViewportResult struct {
	FocusCharacter string            `json:"focus_character"`
	Events         []json.RawMessage `json:"events"`
	BeatType       string            `json:"beat_type"`
}

// DensityReport holds the output of `world-engine density report`.
type DensityReport struct {
	WorldDensity    float64 `json:"world_density_ratio"`
	PayoffRate      float64 `json:"payoff_rate"`
	WorldHealth     string  `json:"world_health"`
	NarrativeHealth string  `json:"narrative_health"`
}

// AuditEntry holds a single entry from `world-engine audit recent`.
type AuditEntry struct {
	EntryID     string `json:"entry_id"`
	Timestamp   string `json:"timestamp"`
	Action      string `json:"action"`
	Description string `json:"description"`
}

// EntityProjectionResult holds the output of `world-engine project character`.
type EntityProjectionResult struct {
	EntityID      string `json:"entity_id"`
	CurrentMood   string `json:"current_mood"`
	Location      string `json:"current_location"`
	LastEventTick int    `json:"last_event_tick"`
}

// GoalStatus holds a single goal from `world-engine goal list-goals`.
type GoalStatus struct {
	GoalID      string `json:"goal_id"`
	Description string `json:"description"`
	Status      string `json:"status"`
	DriftCount  int    `json:"drift_count"`
}

// ═══════════════════════════════════════════════════════════════
// CLI 桥接辅助方法
// ═══════════════════════════════════════════════════════════════

// runWorldEngineCLI executes a world-engine CLI subcommand with the given args
// and unmarshals the JSON output into the provided result pointer.
func (p *Plugin) runWorldEngineCLI(ctx context.Context, result interface{}, subcommand ...string) error {
	ctxWithTimeout, cancel := p.withWETimeout(ctx)
	defer cancel()

	args := append([]string{"run", "world-engine"}, subcommand...)
	args = append(args, "--output-format", "json")

	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	cmd.Dir = p.worldEngineProject

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("world-engine %v: %v\nstderr: %s", subcommand, err, stderr.String())
	}

	if err := json.Unmarshal(stdout.Bytes(), result); err != nil {
		return fmt.Errorf("parse world-engine %v output: %w\nstdout: %s", subcommand, err, stdout.String())
	}

	return nil
}

// ═══════════════════════════════════════════════════════════════
// 1. NPC Decision — npc decide
// ═══════════════════════════════════════════════════════════════

// runNPCDecisionCLI calls `world-engine npc decide` with the given parameters.
func (p *Plugin) runNPCDecisionCLI(ctx context.Context, npcID string, tick int, worldID string) (*NPCDecisionResult, error) {
	var result NPCDecisionResult
	if err := p.runWorldEngineCLI(ctx, &result,
		"npc", "decide",
		"--npc", npcID,
		"--tick", strconv.Itoa(tick),
		"--world-id", worldID,
	); err != nil {
		return nil, fmt.Errorf("npc decide: %w", err)
	}
	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 2. Fourth-Wall Status — fourth-wall status
// ═══════════════════════════════════════════════════════════════

// runFourthWallStatusCLI calls `world-engine fourth-wall status`.
func (p *Plugin) runFourthWallStatusCLI(ctx context.Context, mode string) (*FourthWallStatus, error) {
	var result FourthWallStatus
	if err := p.runWorldEngineCLI(ctx, &result,
		"fourth-wall", "status",
		"--mode", mode,
	); err != nil {
		return nil, fmt.Errorf("fourth-wall status: %w", err)
	}
	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 3. Tick Run — tick run
// ═══════════════════════════════════════════════════════════════

// runTickCLI calls `world-engine tick run` with the given count.
func (p *Plugin) runTickCLI(ctx context.Context, count int) (*TickResult, error) {
	var result TickResult
	if err := p.runWorldEngineCLI(ctx, &result,
		"tick", "run",
		"--count", strconv.Itoa(count),
	); err != nil {
		return nil, fmt.Errorf("tick run: %w", err)
	}
	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 4. Narrative Select — narrative select
// ═══════════════════════════════════════════════════════════════

// runNarrativeSelectCLI calls `world-engine narrative select` with focus and tick.
func (p *Plugin) runNarrativeSelectCLI(ctx context.Context, focus string, tick int) (*ViewportResult, error) {
	var result ViewportResult
	if err := p.runWorldEngineCLI(ctx, &result,
		"narrative", "select",
		"--focus", focus,
		"--tick", strconv.Itoa(tick),
	); err != nil {
		return nil, fmt.Errorf("narrative select: %w", err)
	}
	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 5. Density Report — density report
// ═══════════════════════════════════════════════════════════════

// runDensityReportCLI calls `world-engine density report` for the given world.
func (p *Plugin) runDensityReportCLI(ctx context.Context, worldID string) (*DensityReport, error) {
	var result DensityReport
	if err := p.runWorldEngineCLI(ctx, &result,
		"density", "report",
		"--world", worldID,
	); err != nil {
		return nil, fmt.Errorf("density report: %w", err)
	}
	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 6. Audit Recent — audit recent
// ═══════════════════════════════════════════════════════════════

// runAuditRecentCLI calls `world-engine audit recent` with a limit.
func (p *Plugin) runAuditRecentCLI(ctx context.Context, limit int) ([]AuditEntry, error) {
	var result []AuditEntry
	if err := p.runWorldEngineCLI(ctx, &result,
		"audit", "recent",
		"--limit", strconv.Itoa(limit),
	); err != nil {
		return nil, fmt.Errorf("audit recent: %w", err)
	}
	return result, nil
}

// ═══════════════════════════════════════════════════════════════
// 7. Entity Projection — project character
// ═══════════════════════════════════════════════════════════════

// runEntityProjectionCLI calls `world-engine project character` for an entity.
func (p *Plugin) runEntityProjectionCLI(ctx context.Context, entityID string, tick int) (*EntityProjectionResult, error) {
	var result EntityProjectionResult
	if err := p.runWorldEngineCLI(ctx, &result,
		"project", "character",
		"--id", entityID,
		"--tick", strconv.Itoa(tick),
	); err != nil {
		return nil, fmt.Errorf("project character: %w", err)
	}
	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 8. Goal List — goal list-goals
// ═══════════════════════════════════════════════════════════════

// runGoalListCLI calls `world-engine goal list-goals` for the given world.
func (p *Plugin) runGoalListCLI(ctx context.Context, worldID string) ([]GoalStatus, error) {
	var result []GoalStatus
	if err := p.runWorldEngineCLI(ctx, &result,
		"goal", "list-goals",
		"--world", worldID,
	); err != nil {
		return nil, fmt.Errorf("goal list-goals: %w", err)
	}
	return result, nil
}

// ═══════════════════════════════════════════════════════════════
// 9. Eval P1-5 — eval p1-5
// ═══════════════════════════════════════════════════════════════

// runEvalP1_5CLI calls `world-engine eval p1-5` with run count and world name.
func (p *Plugin) runEvalP1_5CLI(ctx context.Context, runs int, world string) (json.RawMessage, error) {
	var result json.RawMessage
	if err := p.runWorldEngineCLI(ctx, &result,
		"eval", "p1-5",
		"--runs", strconv.Itoa(runs),
		"--world", world,
	); err != nil {
		return nil, fmt.Errorf("eval p1-5: %w", err)
	}
	return result, nil
}
