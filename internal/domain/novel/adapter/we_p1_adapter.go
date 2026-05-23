package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
)

// ═══════════════════════════════════════════════════════════════
// CLI 桥接辅助方法
// ═══════════════════════════════════════════════════════════════

// runWorldEngineCLI 执行 world-engine CLI 子命令并解析 JSON 输出。
func (a *WorldEngineAdapter) runWorldEngineCLI(ctx context.Context, result interface{}, subcommand ...string) error {
	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	args := append([]string{"run", "world-engine"}, subcommand...)
	args = append(args, "--output-format", "json")

	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	cmd.Dir = a.ProjectPath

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
// 1. RunNPCDecision — npc decide
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunNPCDecision(ctx context.Context, npcID string, tick int, worldID string) (*NPCDecisionResult, error) {
	var result NPCDecisionResult
	if err := a.runWorldEngineCLI(ctx, &result,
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
// 2. RunFourthWallStatus — fourth-wall status
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunFourthWallStatus(ctx context.Context, mode string) (*FourthWallStatus, error) {
	var result FourthWallStatus
	if err := a.runWorldEngineCLI(ctx, &result,
		"fourth-wall", "status",
		"--mode", mode,
	); err != nil {
		return nil, fmt.Errorf("fourth-wall status: %w", err)
	}
	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 3. RunDensityReport — density report
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunDensityReport(ctx context.Context, worldID string) (*DensityReport, error) {
	var result DensityReport
	if err := a.runWorldEngineCLI(ctx, &result,
		"density", "report",
		"--world", worldID,
	); err != nil {
		return nil, fmt.Errorf("density report: %w", err)
	}
	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 4. RunGoalList — goal list-goals
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunGoalList(ctx context.Context, worldID string) ([]GoalStatus, error) {
	var result []GoalStatus
	if err := a.runWorldEngineCLI(ctx, &result,
		"goal", "list-goals",
		"--world", worldID,
	); err != nil {
		return nil, fmt.Errorf("goal list-goals: %w", err)
	}
	return result, nil
}

// ═══════════════════════════════════════════════════════════════
// 5. RunEntityProjection — project character
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunEntityProjection(ctx context.Context, entityID string, tick int) (*EntityProjectionResult, error) {
	var result EntityProjectionResult
	if err := a.runWorldEngineCLI(ctx, &result,
		"project", "character",
		"--id", entityID,
		"--tick", strconv.Itoa(tick),
	); err != nil {
		return nil, fmt.Errorf("project character: %w", err)
	}
	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 6. RunEvalP1_5 — eval p1-5
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunEvalP1_5(ctx context.Context, runs int, world string) (json.RawMessage, error) {
	var result json.RawMessage
	if err := a.runWorldEngineCLI(ctx, &result,
		"eval", "p1-5",
		"--runs", strconv.Itoa(runs),
		"--world", world,
	); err != nil {
		return nil, fmt.Errorf("eval p1-5: %w", err)
	}
	return result, nil
}
