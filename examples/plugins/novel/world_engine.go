package novel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// ForbiddenFact represents a forbidden knowledge fact with its source character.
type ForbiddenFact struct {
	FactID      string
	Statement   string
	Sensitivity string
	ActorID     string // World Engine character ID this fact belongs to
}

// AuditViolation is a single quality issue found during chapter audit.
type AuditViolation struct {
	Type        string `json:"type"`        // "epistemic_leak", "causal_break", "character_inconsistency"
	Description string `json:"description"` // human-readable description
	Severity    string `json:"severity"`    // "error", "warn"
	Suggestion  string `json:"suggestion"`  // rewrite suggestion for the LLM
}

// ChapterAuditReport holds the result of a single-chapter epistemic audit.
type ChapterAuditReport struct {
	Chapter    int              `json:"chapter"`
	Passed     bool             `json:"passed"`
	Violations []AuditViolation `json:"violations"`
	Warnings   []AuditViolation `json:"warnings"`
	Summary    string           `json:"summary"`
}

// ToDetails converts the report to a map suitable for ValidationOutput.Details.
func (r *ChapterAuditReport) ToDetails() map[string]interface{} {
	details := make(map[string]interface{})
	details["chapter"] = r.Chapter
	details["passed"] = r.Passed
	details["summary"] = r.Summary
	if len(r.Violations) > 0 {
		violationStrs := make([]string, len(r.Violations))
		violationSuggestions := make([]string, 0, len(r.Violations))
		for i, v := range r.Violations {
			violationStrs[i] = v.Description
			if v.Suggestion != "" {
				violationSuggestions = append(violationSuggestions, v.Suggestion)
			}
		}
		details["violations"] = violationStrs
		details["rewrite_suggestions"] = violationSuggestions
	}
	if len(r.Warnings) > 0 {
		warningStrs := make([]string, len(r.Warnings))
		for i, w := range r.Warnings {
			warningStrs[i] = w.Description
		}
		details["warnings"] = warningStrs
	}
	return details
}

type worldEngineInitResult struct {
	OK             bool     `json:"ok"`
	Missing        []string `json:"missing"`
	WorldID        string   `json:"world_id"`
	EventCount     int      `json:"event_count"`
	RequiredCount  int      `json:"required_count"`
	Ch01AnchorIDs  []string `json:"ch01_anchor_ids"`
	RootIDs        []string `json:"root_ids"`
	HeadHash       string   `json:"head_hash"`
	InitializedNow bool
}

// ═══════════════════════════════════════════════════════════════
// 章前：水下推演
//
// 在 LLM 生成正文之前，推进非 POV 角色的时间线。
// 结构节点（KeyDetails）是铁轨上的锚点。
// 锚点之间的因果缝隙——角色在读者看不到的时候做了什么——
// 由 LLM 在此步骤中推演出来，commit 到世界引擎。
//
// 推演约束：
//   1. 结构节点是必经之路——推演事件必须与节点在时间线上对齐
//   2. 角色性格驱动——江辞不会主动表白，宋晚不会追问
//   3. 已有因果网——前一章水下事件是本章推演的前因
// ═══════════════════════════════════════════════════════════════

func (p *Plugin) generatePreChapterUnderwater(ctx context.Context, chapterNum int) error {
	if p.worldEngineDB == "" && p.worldEngineProject == "" {
		return nil
	}
	if p.worldEngineDB == "" || p.worldEngineProject == "" {
		return fmt.Errorf("world engine config incomplete: db=%q project=%q", p.worldEngineDB, p.worldEngineProject)
	}
	if _, err := p.ensureWorldEngineInitialized(ctx); err != nil {
		return err
	}
	if p.llm == nil {
		return fmt.Errorf("LLM not available")
	}

	prompt := p.buildPreChapterUnderwaterPrompt(chapterNum)
	output, err := p.llm.Generate(ctx, prompt)
	if err != nil {
		return fmt.Errorf("llm pre-chapter underwater: %w", err)
	}

	events := p.parseUnderwaterEvents(output, chapterNum)
	if len(events) == 0 {
		fmt.Printf("  ℹ ch%02d: no pre-chapter underwater events\n", chapterNum)
		return nil
	}

	// Store underwater event summaries for prompt injection (Fix #2)
	for _, evt := range events {
		if payload, ok := evt["payload"].(map[string]interface{}); ok {
			if summary, ok := payload["summary"].(string); ok && summary != "" {
				p.underwaterEventDescs = append(p.underwaterEventDescs, summary)
			}
		}
	}

	fmt.Printf("  🌊 ch%02d: %d pre-chapter underwater events\n", chapterNum, len(events))
	return p.commitEvents(events)
}

func (p *Plugin) ensureWorldEngineInitialized(ctx context.Context) (*worldEngineInitResult, error) {
	if p.worldEngineDB == "" && p.worldEngineProject == "" {
		return nil, nil
	}
	if p.worldEngineDB == "" || p.worldEngineProject == "" {
		return nil, fmt.Errorf("world engine config incomplete: db=%q project=%q", p.worldEngineDB, p.worldEngineProject)
	}
	if err := os.MkdirAll(p.worldEngineDBDir(), 0o755); err != nil {
		return nil, fmt.Errorf("prepare world engine db dir: %w", err)
	}

	result, err := p.runZhongyaoweiInit(ctx, false)
	if err != nil {
		return nil, err
	}
	result.InitializedNow = true
	if !result.OK {
		return result, fmt.Errorf("world engine init incomplete: missing %v", result.Missing)
	}
	return result, nil
}

func (p *Plugin) checkWorldEngineInitialized(ctx context.Context) (*worldEngineInitResult, error) {
	if p.worldEngineDB == "" && p.worldEngineProject == "" {
		return nil, nil
	}
	if p.worldEngineDB == "" || p.worldEngineProject == "" {
		return nil, fmt.Errorf("world engine config incomplete: db=%q project=%q", p.worldEngineDB, p.worldEngineProject)
	}
	return p.runZhongyaoweiInit(ctx, true)
}

func (p *Plugin) runZhongyaoweiInit(ctx context.Context, checkOnly bool) (*worldEngineInitResult, error) {
	script := p.worldEngineProject + "/scripts/init_zhongyaowei.py"
	args := []string{"run", "python", script, "--db", p.worldEngineDB}
	if checkOnly {
		args = append(args, "--check-only")
	}
	cmd := exec.CommandContext(ctx, "uv", args...)
	p.configureWorldEngineCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	var result worldEngineInitResult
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

func (p *Plugin) configureWorldEngineCommand(cmd *exec.Cmd) {
	cmd.Dir = p.worldEngineProject
	cacheDir := p.worldEngineProject + "/.cache/uv"
	_ = os.MkdirAll(cacheDir, 0o755)
	cmd.Env = append(os.Environ(), "UV_CACHE_DIR="+cacheDir)
}

func (p *Plugin) worldEngineDBDir() string {
	idx := strings.LastIndex(p.worldEngineDB, "/")
	if idx < 0 {
		return "."
	}
	return p.worldEngineDB[:idx]
}

func (p *Plugin) buildPreChapterUnderwaterPrompt(chapterNum int) string {
	var b strings.Builder

	// 获取本章的结构节点（KeyDetails）
	title := fmt.Sprintf("第%d章", chapterNum)
	var anchors []string
	if chapterNum > 0 && chapterNum <= len(p.chaptersDef) {
		ch := p.chaptersDef[chapterNum-1]
		title = fmt.Sprintf("第%d章「%s」", chapterNum, ch.Title)
		anchors = ch.KeyDetails
	}

	// 获取 POV 角色
	povName := ""
	if chapterNum > 0 && chapterNum <= len(p.chaptersDef) {
		povName = p.chaptersDef[chapterNum-1].POV
	}

	b.WriteString("【章前推演任务】\n\n")
	b.WriteString(fmt.Sprintf("即将生成%s的正文。在此之前，请推演本章时间窗内发生但正文不会直接写的事件。\n\n", title))

	b.WriteString("本章结构节点（必须发生的事件）：\n")
	for i, a := range anchors {
		b.WriteString(fmt.Sprintf("  %d. %s\n", i+1, a))
	}

	b.WriteString(fmt.Sprintf("\n本章POV视角：%s\n", povName))
	b.WriteString("\n请推演 2-4 条在相同时间窗内发生但不在POV视角下的事件：\n")
	b.WriteString("  1. 非POV角色在本章时间窗内的活动（1-2条）——他们经历了什么？\n")
	b.WriteString("  2. 环境/旁支的变化（1条）——教室里有什么变化？家里呢？\n")
	b.WriteString("  3. 未来伏笔的种子（1条，可选）——为后面章节种下些什么\n\n")
	b.WriteString("约束：\n")
	b.WriteString("  · 不能与结构节点矛盾\n")
	b.WriteString("  · 角色行为必须符合性格（江辞不主动，宋晚不追问，苏念北是旁观者）\n")
	b.WriteString("  · 必须有因果基础——不凭空产生新冲突\n\n")
	b.WriteString("每条用以下JSON格式输出，每行一条：\n")
	b.WriteString(`{"event_type":"<npc_decision|environment_delta|memory_update|consequence_opened>","actor_ids":["<角色ID>"],"summary":"一句话描述事件","sensitivity":"private|secret"}`)

	return b.String()
}

// ═══════════════════════════════════════════════════════════════
// 章后：因果链回检
//
// 正文生成后，检查它是否违反了水下世界的因果一致性。
// 这不是"生成水下事件"，而是"审计——正文与已存在的水下
// 因果网是否自洽"。
//
// 检查项：
//   1. POV 角色知道了不该知道的事（认知越界）
//   2. 正文事件与水下事件矛盾（因果断裂）
//   3. 角色行为偏离了已建立的角色信念（性格不一致）
// ═══════════════════════════════════════════════════════════════

func (p *Plugin) auditCausalChain(ctx context.Context, chapterNum int, chapterText string) error {
	if p.worldEngineDB == "" || p.worldEngineProject == "" {
		return nil
	}

	// Ensure chapter state is set for the epistemic validator.
	p.chapterText = chapterText
	p.chapterNum = chapterNum

	// Delegate to epistemicValidator for the check logic.
	// auditCausalChain is now HARD — violations cause the ExitHook to fail,
	// routing the task to DLQ until the causal chain is consistent.
	validator := &epistemicValidator{p: p}
	result, err := validator.Validate(ctx, quality.ValidationInput{})
	if err != nil {
		return fmt.Errorf("epistemic validation: %w", err)
	}

	if !result.Passed {
		fmt.Printf("  ⛔ ch%02d: epistemic audit FAILED — %s\n", chapterNum, result.Message)
		if violations, ok := result.Details["violations"].([]string); ok {
			for _, v := range violations {
				fmt.Printf("    · %s\n", v)
			}
		}
		if warnings, ok := result.Details["warnings"].([]string); ok {
			for _, w := range warnings {
				fmt.Printf("    ⚠ %s\n", w)
			}
		}
		return fmt.Errorf("causal chain audit failed for ch%02d: %s", chapterNum, result.Message)
	}

	return nil
}

func (p *Plugin) queryForbiddenFacts(ctx context.Context, characterIDs []string) ([]ForbiddenFact, error) {
	var allForbidden []ForbiddenFact
	seen := make(map[string]bool)

	for _, characterID := range characterIDs {
		script := p.worldEngineProject + "/scripts/knowledge_context.py"
		cmd := exec.CommandContext(ctx, "uv", "run", "python", script,
			"--character", characterID,
			"--db", p.worldEngineDB,
			"--world", "zhongyaowei_world",
			"--json",
		)
		p.configureWorldEngineCommand(cmd)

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

// checkForbiddenInText searches chapter text for forbidden fact violations.
// Tier 1 uses fast keyword matching; Tier 2 (when Tier 1 finds nothing but
// there are >3 forbidden facts) delegates to lightweight LLM semantic analysis.
//
// Returns violations (cross-character leaks → hard error) and warnings
// (own-character forbidden facts appearing in their POV section → soft warn).
func (p *Plugin) checkForbiddenInText(text string, forbidden []ForbiddenFact, povIDs []string) (violations []string, warnings []string) {
	povSet := make(map[string]bool, len(povIDs))
	for _, id := range povIDs {
		povSet[id] = true
	}

	// ── Tier 1: 关键词匹配（快速） ──
	for _, fb := range forbidden {
		keyword := extractKeyword(fb.Statement)
		if keyword == "" {
			continue
		}
		if strings.Contains(text, keyword) {
			msg := fmt.Sprintf(
				"[keyword] '%s' — %s forbidden [角色:%s]", keyword, fb.Sensitivity, fb.ActorID,
			)
			if povSet[fb.ActorID] {
				warnings = append(warnings, msg)
			} else {
				violations = append(violations, msg)
			}
		}
	}

	// ── Tier 2: LLM 语义分析（关键词未命中但 forbidden 事实 > 3 时）──
	if len(violations) == 0 && len(warnings) == 0 && len(forbidden) > 3 && p.llm != nil {
		llmViolations, llmWarnings := p.checkForbiddenSemantic(text, forbidden, povIDs)
		violations = append(violations, llmViolations...)
		warnings = append(warnings, llmWarnings...)
	}

	return violations, warnings
}

// checkForbiddenSemantic delegates to a lightweight LLM call to check whether
// the chapter text semantically contains any forbidden facts despite keyword
// mismatch (e.g. paraphrased or implied violations).
func (p *Plugin) checkForbiddenSemantic(text string, forbidden []ForbiddenFact, povIDs []string) (violations []string, warnings []string) {
	if len(forbidden) == 0 {
		return nil, nil
	}

	povSet := make(map[string]bool, len(povIDs))
	for _, id := range povIDs {
		povSet[id] = true
	}

	// Build a compact prompt: list forbidden facts + text excerpt (max 200 chars)
	var b strings.Builder
	b.WriteString("检查以下中文小说片段是否语义等价于任何一条禁止陈述。只输出违规编号（逗号分隔），无违规则输出\"无\"。\n\n禁止陈述：\n")
	for i, fb := range forbidden {
		b.WriteString(fmt.Sprintf("%d. %s\n", i+1, fb.Statement))
	}
	runes := []rune(text)
	excerpt := text
	if len(runes) > 200 {
		excerpt = string(runes[:200])
	}
	b.WriteString(fmt.Sprintf("\n正文片段：\n%s\n", excerpt))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result, err := p.llm.Generate(ctx, b.String())
	if err != nil || result == "" {
		return nil, nil
	}

	result = strings.TrimSpace(result)
	if result == "无" || result == "" {
		return nil, nil
	}

	// Parse violation indices, classify by actor ownership
	for _, part := range strings.Split(result, ",") {
		part = strings.TrimSpace(part)
		var idx int
		if _, err := fmt.Sscanf(part, "%d", &idx); err == nil && idx >= 1 && idx <= len(forbidden) {
			fb := forbidden[idx-1]
			msg := fmt.Sprintf(
				"[semantic] '%s' — %s forbidden [角色:%s]", fb.Statement, fb.Sensitivity, fb.ActorID,
			)
			if povSet[fb.ActorID] {
				warnings = append(warnings, msg)
			} else {
				violations = append(violations, msg)
			}
		}
	}
	return violations, warnings
}

// extractKeyword 从 forbidden 陈述中提取用于匹配的关键词（前 15 个有效字符）。
func extractKeyword(statement string) string {
	cleanStmt := statement
	for _, prefix := range []string{"（内心独白：", "（根基事实：", "（回溯记忆：", "（内心解读："} {
		if strings.HasPrefix(cleanStmt, prefix) {
			cleanStmt = strings.TrimPrefix(cleanStmt, prefix)
			cleanStmt = strings.TrimSuffix(cleanStmt, "）")
			break
		}
	}
	if idx := strings.Index(cleanStmt, "——"); idx >= 0 {
		cleanStmt = cleanStmt[:idx]
	}
	runes := []rune(cleanStmt)
	if len(runes) > 15 {
		runes = runes[:15]
	}
	return string(runes)
}

// ═══════════════════════════════════════════════════════════════
// 章前：认知上下文查询
// ═══════════════════════════════════════════════════════════════

// getCognitiveContext queries the World Engine for the POV character's
// cognitive state and returns a formatted string to inject into the prompt.
// Returns "" if World Engine is not configured or unavailable.
func (p *Plugin) getCognitiveContext(ctx context.Context, chapterNum int) string {
	if p.worldEngineDB == "" || p.worldEngineProject == "" {
		return ""
	}

	povIDs := p.povForChapter(chapterNum)
	if len(povIDs) == 0 {
		return ""
	}

	var b strings.Builder

	for _, povID := range povIDs {
		script := p.worldEngineProject + "/scripts/knowledge_context.py"
		cmd := exec.CommandContext(ctx, "uv", "run", "python", script,
			"--character", povID,
			"--db", p.worldEngineDB,
			"--world", "zhongyaowei_world",
			"--json",
		)
		p.configureWorldEngineCommand(cmd)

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

	// Append recent underwater events for author awareness (Fix #2)
	underwaterEvents := p.getRecentUnderwaterEvents(chapterNum)
	if underwaterEvents != "" {
		b.WriteString("\n=== 水下世界（正文不直接写但作者应该知道）===\n")
		b.WriteString(underwaterEvents)
	}

	return b.String()
}

// ═══════════════════════════════════════════════════════════════
// 工具函数
// ═══════════════════════════════════════════════════════════════

// parseUnderwaterEvents extracts JSON event objects from LLM output.
func (p *Plugin) parseUnderwaterEvents(output string, chapterNum int) []map[string]interface{} {
	var events []map[string]interface{}

	// Strategy 1: Try parsing the entire output as a JSON array
	if err := json.Unmarshal([]byte(output), &events); err == nil {
		return p.enrichEvents(events, chapterNum)
	}

	// Strategy 2: Scan line by line for JSON objects
	events = nil
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var evt map[string]interface{}
		if err := json.Unmarshal([]byte(line), &evt); err == nil {
			if _, ok := evt["event_type"]; ok {
				events = append(events, evt)
			}
		}
	}
	if len(events) > 0 {
		return p.enrichEvents(events, chapterNum)
	}

	// Strategy 3: Extract JSON objects from mixed text
	events = nil
	for i := 0; i < len(output); i++ {
		if output[i] == '{' {
			depth := 1
			for j := i + 1; j < len(output) && depth > 0; j++ {
				if output[j] == '{' {
					depth++
				} else if output[j] == '}' {
					depth--
				}
				if depth == 0 {
					candidate := output[i : j+1]
					var evt map[string]interface{}
					if err := json.Unmarshal([]byte(candidate), &evt); err == nil {
						if _, ok := evt["event_type"]; ok {
							events = append(events, evt)
						}
					}
					i = j
					break
				}
			}
		}
	}
	return p.enrichEvents(events, chapterNum)
}

// enrichEvents adds required fields (event_id, idempotency_key, tick) to raw events.
func (p *Plugin) enrichEvents(raw []map[string]interface{}, chapterNum int) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(raw))
	for i, evt := range raw {
		eventType, _ := evt["event_type"].(string)
		if eventType == "" {
			continue
		}

		enriched := map[string]interface{}{
			"event_id":        fmt.Sprintf("evt_uw_ch%02d_%02d", chapterNum, i+1),
			"world_id":        "zhongyaowei_world",
			"tick":            chapterNum,
			"sequence_no":     100 + i,
			"event_type":      eventType,
			"source_type":     "llm",
			"idempotency_key": fmt.Sprintf("sha256:uw_ch%02d_%02d", chapterNum, i+1),
			"payload": map[string]interface{}{
				"summary":     evt["summary"],
				"sensitivity": evt["sensitivity"],
				"causes":      p.defaultUnderwaterCauses(chapterNum),
			},
		}
		if causes, ok := evt["causes"].([]interface{}); ok && len(causes) > 0 {
			enriched["payload"].(map[string]interface{})["causes"] = causes
		}
		if consequences, ok := evt["consequences"].([]interface{}); ok && len(consequences) > 0 {
			enriched["payload"].(map[string]interface{})["consequences"] = consequences
		}
		if aids, ok := evt["actor_ids"].([]interface{}); ok {
			strIDs := make([]string, 0, len(aids))
			for _, aid := range aids {
				if s, ok := aid.(string); ok {
					strIDs = append(strIDs, s)
				}
			}
			enriched["actor_ids"] = strIDs
		}
		result = append(result, enriched)
	}
	return result
}

func (p *Plugin) defaultUnderwaterCauses(chapterNum int) []string {
	switch chapterNum {
	case 1:
		return []string{"evt_ch01_node_01", "evt_ch01_node_02"}
	default:
		return []string{fmt.Sprintf("evt_uw_ch%02d_01", chapterNum-1)}
	}
}

// commitEvents calls commit_events.py to persist underwater events to World Engine.
func (p *Plugin) commitEvents(events []map[string]interface{}) error {
	payload, err := json.Marshal(events)
	if err != nil {
		return fmt.Errorf("marshal events: %w", err)
	}

	script := p.worldEngineProject + "/scripts/commit_events.py"
	cmd := exec.Command("uv", "run", "python", script, "--db", p.worldEngineDB)
	p.configureWorldEngineCommand(cmd)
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
// 质量门：epistemicValidator
//
// 注册为奥德赛 quality.Validator，在每章生成后自动运行。
// 通过世界引擎的 EpistemicModel 检查因果链一致性。
// 检测到违规时返回 FailureAction: Retry，奥德赛管线自动重试。
// ═══════════════════════════════════════════════════════════════

type epistemicValidator struct{ p *Plugin }

func (v *epistemicValidator) Name() string { return "world_engine_epistemic" }

func (v *epistemicValidator) Validate(ctx context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	chapterText := v.p.chapterText
	if chapterText == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	chapterNum := v.p.chapterNum
	if chapterNum <= 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "chapter number not set", Severity: quality.Info,
		}, nil
	}

	povIDs := v.p.povForChapter(chapterNum)
	if len(povIDs) == 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message:  fmt.Sprintf("no POV mapping for chapter %d", chapterNum),
			Severity: quality.Info,
		}, nil
	}

	// Query forbidden facts from World Engine for all POV characters
	forbidden, err := v.p.queryForbiddenFacts(ctx, povIDs)
	if err != nil {
		return quality.ValidationOutput{
			Passed: false, Score: 50, Weight: 0.5,
			Message:  fmt.Sprintf("world engine query failed: %v", err),
			Severity: quality.Warn,
		}, nil
	}

	if len(forbidden) == 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message:  "no forbidden facts — epistemic gate passed",
			Severity: quality.Info,
		}, nil
	}

	// Check for violations with POV-aware classification.
	// A forbidden fact belonging to a POV character may legitimately appear
	// in that character's own section → classified as "warn".
	// A forbidden fact from a non-POV character leaking into text → "violation".
	violations, warnings := v.p.checkForbiddenInText(chapterText, forbidden, povIDs)
	if len(violations) == 0 && len(warnings) == 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message:  fmt.Sprintf("epistemic audit: 0 violations across %d forbidden facts", len(forbidden)),
			Severity: quality.Info,
		}, nil
	}

	// Build structured violation details
	details := make(map[string]interface{})
	var rewriteSuggestions []string
	if len(violations) > 0 {
		details["violations"] = violations
		for _, v := range violations {
			suggestion := buildRewriteSuggestion(v, chapterNum, len(povIDs) > 1)
			rewriteSuggestions = append(rewriteSuggestions, suggestion)
		}
	}
	if len(warnings) > 0 {
		details["warnings"] = warnings
		for _, w := range warnings {
			suggestion := buildRewriteSuggestion(w, chapterNum, len(povIDs) > 1)
			rewriteSuggestions = append(rewriteSuggestions, suggestion)
		}
	}
	if len(rewriteSuggestions) > 0 {
		details["rewrite_suggestions"] = rewriteSuggestions
	}
	details["forbidden_checked"] = len(forbidden)
	details["chapter"] = chapterNum
	details["dual_pov"] = len(povIDs) > 1

	totalCount := len(violations) + len(warnings)
	severity := quality.Error
	if len(violations) == 0 {
		// Only own-character forbidden facts (warnings) → downgrade to Warn
		severity = quality.Warn
	}

	return quality.ValidationOutput{
		Passed:   false,
		Score:    20,
		Weight:   1.0,
		Message:  fmt.Sprintf("epistemic gate FAILED: %d causal chain violations in ch%02d", totalCount, chapterNum),
		Details:  details,
		Severity: severity,
	}, nil
}

// povForChapter returns the World Engine character IDs for the POV of a chapter.
// Dual-POV chapters (e.g. "宋晚+江辞") return both character IDs.
func (p *Plugin) povForChapter(chapterNum int) []string {
	if len(p.chaptersDef) == 0 || chapterNum < 1 || chapterNum > len(p.chaptersDef) {
		return nil
	}
	pov := p.chaptersDef[chapterNum-1].POV
	nameToID := map[string]string{
		"宋晚":  "song_wan",
		"江辞":  "jiang_ci",
		"苏念北": "su_nianbei",
	}
	if strings.Contains(pov, "+") {
		parts := strings.Split(pov, "+")
		var ids []string
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if id, ok := nameToID[part]; ok {
				ids = append(ids, id)
			}
		}
		return ids
	}
	if id, ok := nameToID[pov]; ok {
		return []string{id}
	}
	return nil
}

// getRecentUnderwaterEvents returns a formatted bullet list of recent underwater
// events that the LLM should be aware of when generating the chapter body.
// These events are invisible to POV characters but shape the causal fabric.
// Simplified approach: returns all stored underwater event descriptions for the
// current chapter (generated by generatePreChapterUnderwater moments earlier).
func (p *Plugin) getRecentUnderwaterEvents(chapterNum int) string {
	if len(p.underwaterEventDescs) == 0 {
		return ""
	}
	var b strings.Builder
	for _, desc := range p.underwaterEventDescs {
		b.WriteString(fmt.Sprintf("- %s\n", desc))
	}
	return b.String()
}

// ═══════════════════════════════════════════════════════════════
// WorldStateSnapshot：世界引擎快照查询
//
// 在每章 EnterHook 阶段调用 world_snapshot.py，
// 获取完整的世界状态快照（已知/禁止事实、水下事件、因果状态）。
// 世界引擎不可用时返回 nil（降级到 seeder 推导）。
// ═══════════════════════════════════════════════════════════════

type worldSnapshotResult struct {
	WorldID            string   `json:"world_id"`
	Chapter            int      `json:"chapter"`
	POVCharacterIDs    []string `json:"pov_character_ids"`
	KnownFacts         []string `json:"known_facts"`
	ForbiddenFacts     []struct {
		FactID      string `json:"fact_id"`
		Statement   string `json:"statement"`
		Sensitivity string `json:"sensitivity"`
		ActorID     string `json:"actor_id"`
	} `json:"forbidden_facts"`
	RecentUnderwater []string `json:"recent_underwater"`
	CharacterStates  []struct {
		CharacterID    string `json:"character_id"`
		Name           string `json:"name"`
		KnownFactCount int    `json:"known_fact_count"`
		LastActiveTick int    `json:"last_active_tick"`
	} `json:"character_states"`
	EventLogTail []struct {
		EventID             string   `json:"event_id"`
		Type                string   `json:"type"`
		SourceType          string   `json:"source_type"`
		Tick                int      `json:"tick"`
		SequenceNo          int      `json:"sequence_no"`
		Summary             string   `json:"summary"`
		ActorIDs            []string `json:"actor_ids"`
		HasUnderwaterTraces bool     `json:"has_underwater_traces"`
	} `json:"event_log_tail"`
	OpenConsequences    []string `json:"open_consequences"`
	EventCount          int      `json:"event_count"`
	WorldInitialized    bool     `json:"world_initialized"`
	InitializationIssues []string `json:"initialization_issues"`
}

func (p *Plugin) queryWorldStateSnapshot(ctx context.Context, chapterNum int) (*WorldStateSnapshot, error) {
	if p.worldEngineDB == "" || p.worldEngineProject == "" {
		return nil, nil
	}

	povIDs := p.povForChapter(chapterNum)

	script := p.worldEngineProject + "/scripts/world_snapshot.py"
	args := []string{
		"run", "python", script,
		"--db", p.worldEngineDB,
		"--world", "zhongyaowei_world",
		"--chapter", fmt.Sprintf("%d", chapterNum),
	}
	for _, pid := range povIDs {
		args = append(args, "--pov", pid)
	}

	cmd := exec.CommandContext(ctx, "uv", args...)
	p.configureWorldEngineCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("  ⚠ world_snapshot (ch%02d): %v\n  stderr: %s\n", chapterNum, err, stderr.String())
		return nil, nil
	}

	var result worldSnapshotResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		fmt.Printf("  ⚠ world_snapshot JSON parse (ch%02d): %v\n", chapterNum, err)
		return nil, nil
	}

	snapshot := &WorldStateSnapshot{
		WorldID:              result.WorldID,
		Chapter:              result.Chapter,
		POVCharacterIDs:      result.POVCharacterIDs,
		KnownFacts:           result.KnownFacts,
		RecentUnderwater:     result.RecentUnderwater,
		OpenConsequences:     result.OpenConsequences,
		WorldInitialized:     result.WorldInitialized,
		InitializationIssues: result.InitializationIssues,
	}

	for _, fb := range result.ForbiddenFacts {
		snapshot.ForbiddenFacts = append(snapshot.ForbiddenFacts, ForbiddenFact{
			FactID:      fb.FactID,
			Statement:   fb.Statement,
			Sensitivity: fb.Sensitivity,
			ActorID:     fb.ActorID,
		})
	}

	for _, evt := range result.EventLogTail {
		if evt.Summary != "" {
			snapshot.EventLogTail = append(snapshot.EventLogTail,
				fmt.Sprintf("[tick%d %s] %s", evt.Tick, evt.Type, evt.Summary))
		}
	}

	return snapshot, nil
}

// buildRewriteSuggestion creates a rewrite hint for a single violation/warning.
func buildRewriteSuggestion(violation string, chapterNum int, dualPOV bool) string {
	switch {
	case strings.Contains(violation, "[keyword]"):
		return fmt.Sprintf("ch%02d: 重写时移除或改写包含禁止事实关键词的段落，确保非POV角色的秘密不出现在正文中", chapterNum)
	case strings.Contains(violation, "[semantic]"):
		return fmt.Sprintf("ch%02d: 重写时用POV角色的外部观察（动作、距离、沉默）替代对禁止事实的直接或间接陈述", chapterNum)
	case strings.Contains(violation, "forbidden"):
		return fmt.Sprintf("ch%02d: 重写时确保正文只包含POV角色有渠道知道的信息，移除任何越界认知", chapterNum)
	default:
		return fmt.Sprintf("ch%02d: 重写相关段落以解决认知越界问题", chapterNum)
	}
}

// ═══════════════════════════════════════════════════════════════
// 全书闭合检查
//
// 在所有章节生成后，运行 novel_closure_check.py 对整书进行
// 认知闭合检查。检查项包括：
//   1. 认知缺口闭合状态（角色之间应当填补的认知差）
//   2. 永不揭示事实完整性（核心秘密是否在正文中被泄漏）
//   3. 故事边界契约履行情况
//
// 闭合检查失败不中止完成流程，但将发现的问题写入最终审计报告。
// ═══════════════════════════════════════════════════════════════

// NovelClosureFinding is a single finding from the novel closure check.
type NovelClosureFinding struct {
	Severity    string `json:"severity"` // "error", "warn", "info"
	Description string `json:"description"`
	Chapter     int    `json:"chapter,omitempty"`
}

func (p *Plugin) checkNovelClosure(ctx context.Context) []NovelClosureFinding {
	if p.worldEngineDB == "" || p.worldEngineProject == "" {
		return nil
	}

	script := p.worldEngineProject + "/scripts/novel_closure_check.py"
	cmd := exec.CommandContext(ctx, "uv", "run", "python", script,
		"--db", p.worldEngineDB,
		"--world", zhongyaoweiWorldID,
		"--json",
	)
	p.configureWorldEngineCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("  ⚠ novel_closure_check failed: %v\n  stderr: %s\n", err, stderr.String())
		return nil
	}

	var result struct {
		Findings []struct {
			Severity    string `json:"severity"`
			Description string `json:"description"`
			Chapter     int    `json:"chapter"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		fmt.Printf("  ⚠ novel_closure_check JSON parse: %v\n", err)
		return nil
	}

	var findings []NovelClosureFinding
	for _, f := range result.Findings {
		findings = append(findings, NovelClosureFinding{
			Severity:    f.Severity,
			Description: f.Description,
			Chapter:     f.Chapter,
		})
	}

	if len(findings) > 0 {
		fmt.Printf("  📋 novel closure check: %d findings\n", len(findings))
		for _, f := range findings {
			fmt.Printf("    [%s] %s\n", f.Severity, f.Description)
		}
	}

	return findings
}

// buildAuditReport constructs a ChapterAuditReport from violations and warnings.
func buildAuditReport(chapterNum int, violations, warnings []string) *ChapterAuditReport {
	report := &ChapterAuditReport{
		Chapter: chapterNum,
		Passed:  len(violations) == 0,
	}
	for _, v := range violations {
		report.Violations = append(report.Violations, AuditViolation{
			Type:        "epistemic_leak",
			Description: v,
			Severity:    "error",
			Suggestion:  buildRewriteSuggestion(v, chapterNum, false),
		})
	}
	for _, w := range warnings {
		report.Warnings = append(report.Warnings, AuditViolation{
			Type:        "epistemic_leak",
			Description: w,
			Severity:    "warn",
			Suggestion:  buildRewriteSuggestion(w, chapterNum, false),
		})
	}
	if len(report.Violations) > 0 {
		report.Summary = fmt.Sprintf("ch%02d: %d violations, %d warnings", chapterNum, len(report.Violations), len(report.Warnings))
	} else if len(report.Warnings) > 0 {
		report.Summary = fmt.Sprintf("ch%02d: %d warnings (own-POV forbidden facts in text)", chapterNum, len(report.Warnings))
	} else {
		report.Summary = fmt.Sprintf("ch%02d: clean", chapterNum)
	}
	return report
}
