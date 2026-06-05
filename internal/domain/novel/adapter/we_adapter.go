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

const (
	zhongyaoweiWorldID = "zhongyaowei_world"
)

// WorldEngineAdapter 实现 WorldEngineProvider 接口，
// 通过 uv run python scripts/xxx.py CLI 调用 World Engine。
type WorldEngineAdapter struct {
	DBPath      string
	ProjectPath string
	Timeout     time.Duration
	UVCacheDir  string // optional; falls back to ProjectPath/.cache/uv
	CompiledDir string // optional; points to the compiled setting dir for init/query compatibility
}

func NewWorldEngineAdapter(dbPath, projectPath string, timeout time.Duration, compiledDir string) *WorldEngineAdapter {
	// Resolve DB path to absolute so it works after configureCommand
	// changes the working directory to projectPath.
	if dbPath != "" && !strings.HasPrefix(dbPath, "/") {
		if abs, err := filepath.Abs(dbPath); err == nil {
			dbPath = abs
		}
	}
	return &WorldEngineAdapter{
		DBPath:      dbPath,
		ProjectPath: projectPath,
		Timeout:     timeout,
		CompiledDir: compiledDir,
	}
}

// ═══════════════════════════════════════════════════════════════
// 辅助方法
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	timeout := a.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return context.WithTimeout(ctx, timeout)
}

func (a *WorldEngineAdapter) configureCommand(cmd *exec.Cmd) {
	cmd.Dir = a.ProjectPath
	if a.UVCacheDir != "" {
		_ = os.MkdirAll(a.UVCacheDir, 0o755)
		cmd.Env = append(os.Environ(), "UV_CACHE_DIR="+a.UVCacheDir)
	}
}

func (a *WorldEngineAdapter) dbDir() string {
	idx := strings.LastIndex(a.DBPath, "/")
	if idx < 0 {
		return "."
	}
	return a.DBPath[:idx]
}

func (a *WorldEngineAdapter) resolvedCompiledDir() string {
	if a.CompiledDir != "" {
		return a.CompiledDir
	}
	return filepath.Join(a.ProjectPath, "..", "setting-compiler", "output", "zhongyaowei")
}

// ═══════════════════════════════════════════════════════════════
// 1. Initialize — init_setting.py (replaced init_zhongyaowei.py)
// ═══════════════════════════════════════════════════════════════

// Initialize 运行 init_setting.py 用 setting-compiler 输出初始化 World Engine。
// checkOnly=false 时执行完整初始化，checkOnly=true 时仅检查状态。
// 返回 WorldInitResult。
func (a *WorldEngineAdapter) Initialize(ctx context.Context) (*WorldInitResult, error) {
	if a.DBPath == "" && a.ProjectPath == "" {
		return nil, nil
	}
	if a.DBPath == "" || a.ProjectPath == "" {
		return nil, fmt.Errorf("world engine config incomplete: db=%q project=%q", a.DBPath, a.ProjectPath)
	}
	if err := os.MkdirAll(a.dbDir(), 0o755); err != nil {
		return nil, fmt.Errorf("prepare world engine db dir: %w", err)
	}

	result, err := a.runInit(ctx, false)
	if err != nil {
		return nil, err
	}
	result.InitializedNow = true
	if !result.OK {
		return result, fmt.Errorf("world engine init incomplete: missing %v", result.Missing)
	}
	return result, nil
}

func (a *WorldEngineAdapter) checkInitialized(ctx context.Context) (*WorldInitResult, error) {
	if a.DBPath == "" && a.ProjectPath == "" {
		return nil, nil
	}
	if a.DBPath == "" || a.ProjectPath == "" {
		return nil, fmt.Errorf("world engine config incomplete: db=%q project=%q", a.DBPath, a.ProjectPath)
	}
	return a.runInit(ctx, true)
}

func (a *WorldEngineAdapter) runInit(ctx context.Context, checkOnly bool) (*WorldInitResult, error) {
	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	// init_setting.py replaces deleted init_zhongyaowei.py.
	// Uses compiled JSON from setting-compiler instead of hand-written YAML.
	script := a.ProjectPath + "/scripts/init_setting.py"
	compiledDir := a.resolvedCompiledDir()
	args := []string{"run", "python", script, "--compiled-dir", compiledDir, "--db", a.DBPath}
	if checkOnly {
		args = append(args, "--check-only")
	}
	if a.DBPath != ":memory:" && strings.HasPrefix(a.DBPath, "/") {
		// DB path is absolute — pass as-is
	} else if a.DBPath != ":memory:" {
		if abs, err := filepath.Abs(a.DBPath); err == nil {
			args = append(args, "--db", abs)
		}
	}
	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	var result WorldInitResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		if runErr != nil {
			return nil, fmt.Errorf("init_zhongyaowei: %v\nstderr: %s\nstdout: %s", runErr, stderr.String(), stdout.String())
		}
		return nil, fmt.Errorf("parse init_zhongyaowei output: %w\nstdout: %s", err, stdout.String())
	}
	if runErr != nil {
		return &result, fmt.Errorf("init_zhongyaowei: %v; missing=%v; stderr: %s", runErr, result.Missing, stderr.String())
	}
	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 2. QueryForbiddenFacts — knowledge_context.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) QueryForbiddenFacts(ctx context.Context, characterIDs []string) ([]ForbiddenFact, error) {
	if a.DBPath == "" || a.ProjectPath == "" {
		return nil, nil
	}

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	var allForbidden []ForbiddenFact
	seen := make(map[string]bool)

	for _, characterID := range characterIDs {
		script := a.ProjectPath + "/scripts/knowledge_context.py"
		cmd := exec.CommandContext(ctxWithTimeout, "uv", "run", "python", script,
			"--character-id", characterID,
			"--db-path", a.DBPath,
			"--world-id", zhongyaoweiWorldID,
		)
		a.configureCommand(cmd)

		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("knowledge_context for %s: %v\nstderr: %s", characterID, err, stderr.String())
		}

		var result struct {
			Forbidden []struct {
				FactID      string `json:"fact_id"`
				Statement   string `json:"statement"`
				Sensitivity string `json:"sensitivity"`
			} `json:"forbidden"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
			return nil, fmt.Errorf("parse knowledge_context for %s: %v", characterID, err)
		}

		for _, fb := range result.Forbidden {
			if !seen[fb.FactID] {
				seen[fb.FactID] = true
				allForbidden = append(allForbidden, ForbiddenFact{
					FactID:      fb.FactID,
					Statement:   fb.Statement,
					Sensitivity: fb.Sensitivity,
					ActorID:     characterID,
				})
			}
		}
	}
	return allForbidden, nil
}

// ═══════════════════════════════════════════════════════════════
// 3. QueryWorldSnapshot — world_snapshot.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) QueryWorldSnapshot(ctx context.Context, chapterNum int, povIDs []string) (*WorldSnapshot, error) {
	if a.DBPath == "" || a.ProjectPath == "" {
		return nil, nil
	}

	script := a.ProjectPath + "/scripts/world_snapshot.py"
	args := []string{
		"run", "python", script,
		"--db", a.DBPath,
		"--world", zhongyaoweiWorldID,
		"--chapter", fmt.Sprintf("%d", chapterNum),
	}
	for _, pid := range povIDs {
		args = append(args, "--pov", pid)
	}

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("  ⚠ world_snapshot (ch%02d): %v\n  stderr: %s\n", chapterNum, err, stderr.String())
		return nil, nil
	}

	var result WorldSnapshot
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		fmt.Printf("  ⚠ world_snapshot JSON parse (ch%02d): %v\n", chapterNum, err)
		return nil, nil
	}

	a.hydrateWorldSnapshot(ctx, &result, chapterNum, povIDs)

	return &result, nil
}

func (a *WorldEngineAdapter) hydrateWorldSnapshot(ctx context.Context, result *WorldSnapshot, chapterNum int, povIDs []string) {
	if result == nil {
		return
	}
	if result.WorldID == "" {
		result.WorldID = zhongyaoweiWorldID
	}
	if result.Chapter == 0 {
		result.Chapter = chapterNum
	}
	if len(result.POVCharacterIDs) == 0 {
		result.POVCharacterIDs = append([]string(nil), povIDs...)
	}
	if len(result.ForbiddenFacts) == 0 && len(povIDs) > 0 {
		if forbidden, err := a.QueryForbiddenFacts(context.Background(), povIDs); err == nil {
			result.ForbiddenFacts = make([]struct {
				FactID      string `json:"fact_id"`
				Statement   string `json:"statement"`
				Sensitivity string `json:"sensitivity"`
				ActorID     string `json:"actor_id"`
			}, 0, len(forbidden))
			for _, fb := range forbidden {
				result.ForbiddenFacts = append(result.ForbiddenFacts, struct {
					FactID      string `json:"fact_id"`
					Statement   string `json:"statement"`
					Sensitivity string `json:"sensitivity"`
					ActorID     string `json:"actor_id"`
				}{
					FactID:      fb.FactID,
					Statement:   fb.Statement,
					Sensitivity: fb.Sensitivity,
					ActorID:     fb.ActorID,
				})
			}
		}
	}
	if !result.WorldInitialized {
		hasConstraints := len(result.PhysicsConstraints)+len(result.HealthConstraints)+len(result.ScentConstraints)+len(result.SpatialConstraints)+len(result.EconomyConstraints) > 0
		if hasConstraints {
			result.WorldInitialized = true
		}
	}
	if len(result.CharacterStates) == 0 || len(result.RelevantObjects) == 0 {
		a.fillSnapshotFromEventLog(ctx, result, chapterNum)
	}
}

func (a *WorldEngineAdapter) fillSnapshotFromEventLog(ctx context.Context, result *WorldSnapshot, chapterNum int) {
	events, err := a.queryEvents(ctx, 0, chapterToTick(chapterNum))
	if err != nil {
		return
	}

	if len(result.CharacterStates) == 0 {
		seen := map[string]bool{}
		for _, event := range events {
			for key, raw := range event.Payload.StateDelta {
				state, ok := raw.(map[string]interface{})
				if !ok || key == "objects" {
					continue
				}
				if seen[key] {
					continue
				}
				name := characterIDToChineseName(key)
				if name == "" {
					continue
				}
				role, _ := state["role"].(string)
				mood, _ := state["mood"].(string)
				medicalCondition, _ := state["medical_condition"].(string)
				sensoryAnchor, _ := state["sensory_trait"].(string)
				roleValue := role
				if roleValue == "" {
					// Event log state delta does not carry role profile; map from known character IDs.
					switch key {
					case "song_wan":
						roleValue = "protagonist"
					case "jiang_ci":
						roleValue = "deuteragonist"
					case "su_nianbei":
						roleValue = "supporting"
					case "jiang_mother", "song_mother", "song_father":
						roleValue = "supporting"
					default:
						roleValue = "world character"
					}
				}
				result.CharacterStates = append(result.CharacterStates, struct {
					CharacterID       string   `json:"character_id"`
					Name              string   `json:"name"`
					Role              string   `json:"role"`
					KnownFactCount    int      `json:"known_fact_count"`
					LastActiveTick    int      `json:"last_active_tick"`
					MedicalCondition  string   `json:"medical_condition"`
					MedicalStatus     string   `json:"medical_status"`
					SensoryAnchor     string   `json:"sensory_anchor"`
					CoreBeliefs       []string `json:"core_beliefs"`
					PersonalityTraits []string `json:"personality_traits"`
				}{
					CharacterID:      key,
					Name:             name,
					Role:             roleValue,
					LastActiveTick:   event.Tick,
					MedicalCondition: medicalCondition,
					MedicalStatus:    medicalCondition,
					SensoryAnchor:    sensoryAnchor,
					KnownFactCount:   0,
				})
				if mood != "" {
					// Mood is not part of adapter.CharacterStates, but last_active_tick is.
				}
				seen[key] = true
			}
		}
	}

	if len(result.RelevantObjects) == 0 {
		seen := map[string]bool{}
		for _, event := range events {
			objectsRaw, ok := event.Payload.StateDelta["objects"].(map[string]interface{})
			if !ok {
				continue
			}
			for objID, raw := range objectsRaw {
				if seen[objID] {
					continue
				}
				objMap, ok := raw.(map[string]interface{})
				if !ok {
					continue
				}
				name, _ := objMap["name"].(string)
				if name == "" {
					name = objID
				}
				firstTick, _ := objMap["first_tick"].(float64)
				result.RelevantObjects = append(result.RelevantObjects, struct {
					Name                 string `json:"name"`
					Description          string `json:"description"`
					TrajectoryType       string `json:"trajectory_type"`
					CurrentHolder        string `json:"current_holder"`
					FirstAppearedChapter int    `json:"first_appeared_chapter"`
					LastSeenChapter      int    `json:"last_seen_chapter"`
					Status               string `json:"status"`
					Significance         string `json:"significance"`
				}{
					Name:                 name,
					Description:          fmt.Sprintf("WE object seed: %s", objID),
					TrajectoryType:       "world_seed",
					CurrentHolder:        "",
					FirstAppearedChapter: int(firstTick),
					LastSeenChapter:      int(firstTick),
					Status:               "active",
					Significance:         "world object",
				})
				seen[objID] = true
			}
		}
	}
}

type queryEventRecord struct {
	EventID string `json:"event_id"`
	Tick    int    `json:"tick"`
	Payload struct {
		Summary    string                 `json:"summary"`
		StateDelta map[string]interface{} `json:"state_delta"`
	} `json:"payload"`
}

func (a *WorldEngineAdapter) queryEvents(ctx context.Context, tickFrom, tickTo int) ([]queryEventRecord, error) {
	if a.DBPath == "" || a.ProjectPath == "" {
		return nil, nil
	}

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	script := a.ProjectPath + "/scripts/query_events.py"
	cmd := exec.CommandContext(ctxWithTimeout, "uv", "run", "python", script,
		"--db", a.DBPath,
		"--world", zhongyaoweiWorldID,
		"--tick-from", fmt.Sprintf("%d", tickFrom),
		"--tick-to", fmt.Sprintf("%d", tickTo),
	)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("query_events: %v\nstderr: %s", err, stderr.String())
	}

	var result []queryEventRecord
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return nil, fmt.Errorf("parse query_events output: %w", err)
	}
	return result, nil
}

func characterIDToChineseName(id string) string {
	switch id {
	case "song_wan":
		return "宋晚"
	case "jiang_ci":
		return "江辞"
	case "su_nianbei":
		return "苏念北"
	case "jiang_mother":
		return "江辞母亲"
	case "song_mother":
		return "李素云"
	case "song_father":
		return "宋远志"
	case "chen_lin":
		return "陈凛"
	case "zhou_yun":
		return "周昀"
	case "wang_hai":
		return "王海"
	case "lin_xiao":
		return "林晓"
	default:
		return ""
	}
}

func chapterToTick(chapterNum int) int {
	if chapterNum <= 1 {
		return 1
	}
	return (chapterNum - 1) * 3
}

// ═══════════════════════════════════════════════════════════════
// 4. CommitUnderwaterEvents — commit_events.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) CommitUnderwaterEvents(ctx context.Context, events []map[string]interface{}) error {
	payload, err := json.Marshal(events)
	if err != nil {
		return fmt.Errorf("marshal events: %w", err)
	}

	script := a.ProjectPath + "/scripts/commit_events.py"
	timeout := a.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	ctx2, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx2, "uv", "run", "python", script, "--db", a.DBPath)
	a.configureCommand(cmd)
	cmd.Stdin = bytes.NewReader(payload)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("commit_events: %v\nstderr: %s", err, stderr.String())
	}

	var result struct {
		Committed int      `json:"committed"`
		Errors    []string `json:"errors"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return fmt.Errorf("parse commit_events output: %v\noutput: %s", err, stdout.String())
	}

	fmt.Printf("  ✓ committed %d underwater events\n", result.Committed)
	if len(result.Errors) > 0 {
		fmt.Printf("  ⚠ commit errors: %v\n", result.Errors)
	}
	return nil
}

// ═══════════════════════════════════════════════════════════════
// 5. GenerateNPCTimeline — npc_timeline_cli.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) GenerateNPCTimeline(ctx context.Context, chapterNum int) (*NPCTimelineResult, error) {
	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	outputPath := fmt.Sprintf("/tmp/npc_timeline_%d.json", chapterNum)
	script := a.ProjectPath + "/scripts/npc_timeline_cli.py"
	fixturesDir := a.ProjectPath + "/fixtures/zhongyaowei"

	cmd := exec.CommandContext(ctxWithTimeout, "uv", "run", "python", script,
		"--chapter", fmt.Sprintf("%d", chapterNum),
		"--fixtures-dir", fixturesDir,
		"--db", a.DBPath,
		"--output", outputPath,
	)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("npc_timeline_cli: %v\nstderr: %s", err, stderr.String())
	}

	var cliResult struct {
		OK         bool   `json:"ok"`
		Tick       int    `json:"tick"`
		EventCount int    `json:"event_count"`
		Output     string `json:"output"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &cliResult); err != nil {
		return nil, fmt.Errorf("parse npc_timeline_cli stdout: %w", err)
	}
	if !cliResult.OK {
		return nil, fmt.Errorf("npc_timeline_cli reported failure")
	}

	// Read the output JSON file
	data, err := os.ReadFile(outputPath)
	if err != nil {
		return nil, fmt.Errorf("read npc_timeline output file: %w", err)
	}

	var result NPCTimelineResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parse npc_timeline output: %w", err)
	}

	return &result, nil
}

// ═══════════════════════════════════════════════════════════════
// 6. QueryCognitiveContext — knowledge_context.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) QueryCognitiveContext(ctx context.Context, povIDs []string, chapterNum int) string {
	if a.DBPath == "" || a.ProjectPath == "" || len(povIDs) == 0 {
		return ""
	}

	var b strings.Builder

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	for _, povID := range povIDs {
		script := a.ProjectPath + "/scripts/knowledge_context.py"
		cmd := exec.CommandContext(ctxWithTimeout, "uv", "run", "python", script,
			"--character-id", povID,
			"--db-path", a.DBPath,
			"--world-id", zhongyaoweiWorldID,
		)
		a.configureCommand(cmd)

		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		if err := cmd.Run(); err != nil {
			fmt.Printf("  ⚠ knowledge_context (ch%02d, %s): %v\n  stderr: %s\n", chapterNum, povID, err, stderr.String())
			continue
		}

		var result struct {
			Character       string `json:"character"`
			PublicFactCount int    `json:"public_fact_count"`
			ForbiddenCount  int    `json:"forbidden_count"`
			PublicFacts     []struct {
				FactID     string  `json:"fact_id"`
				Statement  string  `json:"statement"`
				Confidence float64 `json:"confidence"`
			} `json:"public_facts"`
			Forbidden []struct {
				FactID      string `json:"fact_id"`
				Statement   string `json:"statement"`
				Sensitivity string `json:"sensitivity"`
			} `json:"forbidden"`
		}

		if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
			fmt.Printf("  ⚠ knowledge_context JSON parse (ch%02d, %s): %v\n", chapterNum, povID, err)
			continue
		}

		if result.PublicFactCount > 0 {
			b.WriteString(fmt.Sprintf("\n本章视角角色【%s】已经知道的事实（可以写入正文）：\n", result.Character))
			for _, pf := range result.PublicFacts {
				b.WriteString(fmt.Sprintf("- %s\n", pf.Statement))
			}
		}

		if result.ForbiddenCount > 0 {
			b.WriteString(fmt.Sprintf("\n本章视角角色【%s】绝对不能知道或提及的事实（禁止写入正文）：\n", result.Character))
			for _, fb := range result.Forbidden {
				b.WriteString(fmt.Sprintf("- [%s] %s\n", fb.Sensitivity, fb.Statement))
			}
		}
	}

	return b.String()
}

// ═══════════════════════════════════════════════════════════════
// 7. RunFlashbackCandidates — flashback_candidates.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunFlashbackCandidates(ctx context.Context, chapterNum int) string {
	if a.DBPath == "" || a.ProjectPath == "" {
		return ""
	}

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	script := a.ProjectPath + "/scripts/flashback_candidates.py"
	args := []string{
		"run", "python", script,
		"--world-id", zhongyaoweiWorldID,
		"--db-path", a.DBPath,
		"--current-tick", fmt.Sprintf("%d", chapterNum),
	}
	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("  ⚠ flashback_candidates (ch%02d): %v\n", chapterNum, err)
		return ""
	}

	return strings.TrimSpace(stdout.String())
}

// ═══════════════════════════════════════════════════════════════
// 8. RunDreamContext — dream_context.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunDreamContext(ctx context.Context, chapterNum int) string {
	if a.DBPath == "" || a.ProjectPath == "" {
		return ""
	}

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	script := a.ProjectPath + "/scripts/dream_context.py"
	args := []string{
		"run", "python", script,
		"--world-id", zhongyaoweiWorldID,
		"--db-path", a.DBPath,
		"--chapter-tick", fmt.Sprintf("%d", chapterNum),
	}
	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("  ⚠ dream_context (ch%02d): %v\n", chapterNum, err)
		return ""
	}

	return strings.TrimSpace(stdout.String())
}

// ═══════════════════════════════════════════════════════════════
// 9. RunChapterHealthCheck — chapter_health_check.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunChapterHealthCheck(ctx context.Context, chapterNum int) string {
	if a.DBPath == "" || a.ProjectPath == "" {
		return ""
	}

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	script := a.ProjectPath + "/scripts/chapter_health_check.py"
	args := []string{
		"run", "python", script,
		"--world-id", zhongyaoweiWorldID,
		"--db-path", a.DBPath,
		"--chapter-tick", fmt.Sprintf("%d", chapterNum),
	}
	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("  ⚠ chapter_health_check (ch%02d): %v\n", chapterNum, err)
		return ""
	}

	return strings.TrimSpace(stdout.String())
}

// ═══════════════════════════════════════════════════════════════
// 10. GenerateCorrections — generate_corrections.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) GenerateCorrections(ctx context.Context, auditJSON string) string {
	if a.DBPath == "" || a.ProjectPath == "" {
		return ""
	}

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	script := a.ProjectPath + "/scripts/generate_corrections.py"
	args := []string{
		"run", "python", script,
		"--world-id", zhongyaoweiWorldID,
		"--db-path", a.DBPath,
	}
	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("  ⚠ generate_corrections: %v\n", err)
		return ""
	}

	return strings.TrimSpace(stdout.String())
}

// ═══════════════════════════════════════════════════════════════
// 11. RunNovelClosureCheck — novel_closure_check.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunNovelClosureCheck(ctx context.Context) ([]ClosureFinding, error) {
	if a.DBPath == "" || a.ProjectPath == "" {
		return nil, nil
	}

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	script := a.ProjectPath + "/scripts/novel_closure_check.py"
	cmd := exec.CommandContext(ctxWithTimeout, "uv", "run", "python", script,
		"--db", a.DBPath,
		"--world", zhongyaoweiWorldID,
		"--json",
	)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	var raw struct {
		Passed   bool `json:"passed"`
		Findings []struct {
			Severity    string `json:"severity"`
			Description string `json:"description"`
			Chapter     int    `json:"chapter"`
		} `json:"findings"`
		ClosureGaps []struct {
			GapID       string `json:"gap_id"`
			Description string `json:"description"`
			Chapter     int    `json:"chapter"`
		} `json:"closure_gaps"`
		TimelineIssues []struct {
			Tick  int    `json:"tick"`
			Issue string `json:"issue"`
		} `json:"timeline_issues"`
		WorldStateConflicts []struct {
			CharacterID string `json:"character_id"`
			FactID      string `json:"fact_id"`
			Chapter     int    `json:"chapter"`
			Description string `json:"description"`
		} `json:"world_state_conflicts"`
		ThreadResolutionReport struct {
			Unresolved []struct {
				ThreadID                  string `json:"thread_id"`
				Name                      string `json:"name"`
				ExpectedResolutionChapter int    `json:"expected_resolution_chapter"`
				Reason                    string `json:"reason"`
			} `json:"unresolved"`
		} `json:"thread_resolution_report"`
	}

	if parseErr := json.Unmarshal(stdout.Bytes(), &raw); parseErr != nil {
		fmt.Printf("  ⚠ novel_closure_check JSON parse: %v\n", parseErr)
		return nil, nil
	}
	if err != nil {
		fmt.Printf("  ⚠ novel_closure_check found issues: %v\n  stderr: %s\n", err, stderr.String())
	}

	var findings []ClosureFinding
	for _, f := range raw.Findings {
		findings = append(findings, ClosureFinding{
			Severity:    f.Severity,
			Description: f.Description,
			Chapter:     f.Chapter,
		})
	}
	for _, gap := range raw.ClosureGaps {
		findings = append(findings, ClosureFinding{
			Severity:    "error",
			Description: fmt.Sprintf("closure gap %s: %s", gap.GapID, gap.Description),
			Chapter:     gap.Chapter,
		})
	}
	for _, issue := range raw.TimelineIssues {
		findings = append(findings, ClosureFinding{
			Severity:    "error",
			Description: issue.Issue,
			Chapter:     issue.Tick,
		})
	}
	for _, conflict := range raw.WorldStateConflicts {
		findings = append(findings, ClosureFinding{
			Severity:    "error",
			Description: fmt.Sprintf("world state conflict %s/%s: %s", conflict.CharacterID, conflict.FactID, conflict.Description),
			Chapter:     conflict.Chapter,
		})
	}
	for _, unresolved := range raw.ThreadResolutionReport.Unresolved {
		findings = append(findings, ClosureFinding{
			Severity:    "warn",
			Description: fmt.Sprintf("unresolved thread %s: %s", unresolved.Name, unresolved.Reason),
			Chapter:     unresolved.ExpectedResolutionChapter,
		})
	}

	if len(findings) > 0 {
		fmt.Printf("  📋 novel closure check: %d findings\n", len(findings))
		for _, f := range findings {
			fmt.Printf("    [%s] %s\n", f.Severity, f.Description)
		}
	}

	return findings, nil
}

// ═══════════════════════════════════════════════════════════════
// 12. RunFinalAudit — world_full_audit.py
// ═══════════════════════════════════════════════════════════════

func (a *WorldEngineAdapter) RunFinalAudit(ctx context.Context) (*WEAuditResult, error) {
	if a.DBPath == "" || a.ProjectPath == "" {
		return nil, nil
	}

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	script := a.ProjectPath + "/scripts/world_full_audit.py"
	args := []string{
		"run", "python", script,
		"--world-id", zhongyaoweiWorldID,
		"--db-path", a.DBPath,
	}
	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	if runErr != nil {
		// Try event_log_audit.py as fallback
		return a.runFinalAuditLegacy(ctx)
	}

	var parsed struct {
		OK            bool   `json:"ok"`
		WorldID       string `json:"world_id"`
		Status        string `json:"status"`
		InputHash     string `json:"input_hash"`
		EventHeadHash string `json:"event_head_hash"`
		AuditReport   struct {
			WorldID       string          `json:"world_id"`
			Status        string          `json:"status"`
			HealthReport  json.RawMessage `json:"health_report"`
			ChapterAudit  json.RawMessage `json:"chapter_audit"`
			CriticalCount int             `json:"critical_count"`
			WarningCount  int             `json:"warning_count"`
			InfoCount     int             `json:"info_count"`
			InputHash     string          `json:"input_hash"`
			EventHeadHash string          `json:"event_head_hash"`
		} `json:"audit_report"`
	}

	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		return a.runFinalAuditLegacy(ctx)
	}
	if !parsed.OK {
		return a.runFinalAuditLegacy(ctx)
	}

	result := &WEAuditResult{
		OK:            parsed.OK,
		WorldID:       parsed.WorldID,
		Status:        parsed.Status,
		InputHash:     parsed.InputHash,
		EventHeadHash: parsed.EventHeadHash,
		HealthReport:  parsed.AuditReport.HealthReport,
		ChapterAudit:  parsed.AuditReport.ChapterAudit,
		CriticalCount: parsed.AuditReport.CriticalCount,
		WarningCount:  parsed.AuditReport.WarningCount,
		InfoCount:     parsed.AuditReport.InfoCount,
	}

	return result, nil
}

// runFinalAuditLegacy falls back to event_log_audit.py.
func (a *WorldEngineAdapter) runFinalAuditLegacy(ctx context.Context) (*WEAuditResult, error) {
	if a.DBPath == "" || a.ProjectPath == "" {
		return nil, nil
	}

	ctxWithTimeout, cancel := a.withTimeout(ctx)
	defer cancel()

	script := a.ProjectPath + "/scripts/event_log_audit.py"
	args := []string{
		"run", "python", script,
		"--db", a.DBPath,
		"--world", zhongyaoweiWorldID,
		"--json",
	}
	cmd := exec.CommandContext(ctxWithTimeout, "uv", args...)
	a.configureCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("  ⚠ event_log_audit.py failed: %v\n", err)
		return &WEAuditResult{OK: false, Status: "fallback_inline"}, nil
	}

	var parsed struct {
		OK        bool   `json:"ok"`
		WorldID   string `json:"world_id"`
		Status    string `json:"status"`
		InputHash string `json:"input_hash"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		return &WEAuditResult{OK: false, Status: "parse_failed"}, nil
	}

	return &WEAuditResult{
		OK:        parsed.OK,
		WorldID:   parsed.WorldID,
		Status:    parsed.Status,
		InputHash: parsed.InputHash,
	}, nil
}
