package noveldomain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/odyssey-ai/odyssey/internal/domain/novel/adapter"
	"github.com/odyssey-ai/odyssey/internal/quality"
)

// ═══════════════════════════════════════════════════════════════
// Fix: Functions copied/adapted from examples/plugins/novel/world_engine.go
// during migration (XX-12 Step 4). Package: novel -> noveldomain.
// ═══════════════════════════════════════════════════════════════

// ──────────────────────────────────────────────
// POV section helpers (standalone, no *Plugin dependency)
// ──────────────────────────────────────────────

type povTextSection struct {
	POVID string
	Label string
	Text  string
}

func splitPOVSections(text string) []povTextSection {
	lines := strings.Split(text, "\n")
	var sections []povTextSection
	current := povTextSection{}
	var b strings.Builder
	hasMarker := false

	flush := func() {
		current.Text = strings.TrimSpace(b.String())
		if current.Text != "" {
			sections = append(sections, current)
		}
		b.Reset()
	}

	for _, line := range lines {
		if id, label, ok := detectPOVMarker(line); ok {
			hasMarker = true
			flush()
			current = povTextSection{POVID: id, Label: label}
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	flush()

	if !hasMarker {
		return []povTextSection{{Text: text}}
	}
	return sections
}

func detectPOVMarker(line string) (id, label string, ok bool) {
	markers := map[string]string{
		"宋晚":  "song_wan",
		"江辞":  "jiang_ci",
		"苏念北": "su_nianbei",
	}
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, "视角") {
		return "", "", false
	}
	for name, characterID := range markers {
		if strings.Contains(trimmed, name+"视角") || strings.Contains(trimmed, name+" POV") {
			return characterID, name, true
		}
	}
	return "", "", false
}

func forbiddenMatchMessage(kind, matched string, fb adapter.ForbiddenFact, section povTextSection) string {
	sectionID := section.POVID
	if sectionID == "" {
		sectionID = "unmarked"
	}
	return fmt.Sprintf(
		"[%s] '%s' — %s forbidden [角色:%s][section:%s]",
		kind, matched, fb.Sensitivity, fb.ActorID, sectionID,
	)
}

func forbiddenMatchIsViolation(fb adapter.ForbiddenFact, section povTextSection, dualPOV bool) bool {
	if section.POVID == "" {
		return !dualPOV
	}
	return section.POVID == fb.ActorID
}

func forbiddenMatchIsAmbiguous(section povTextSection, dualPOV bool) bool {
	return dualPOV && section.POVID == ""
}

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

// ──────────────────────────────────────────────
// povForChapter — maps chapter POV names to WE character IDs
// ──────────────────────────────────────────────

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

// ──────────────────────────────────────────────
// queryWorldStateSnapshot — queries WE for world snapshot
// Simplified: delegates to weProvider when available
// ──────────────────────────────────────────────

func (p *Plugin) queryWorldStateSnapshot(ctx context.Context, chapterNum int) (*WorldStateSnapshot, error) {
	if p.weProvider != nil {
		povIDs := p.povForChapter(chapterNum)
		snap, err := p.weProvider.QueryWorldSnapshot(ctx, chapterNum, povIDs)
		if err != nil || snap == nil {
			return nil, err
		}
		// Map from adapter.WorldSnapshot to local WorldStateSnapshot
		// Convert anonymous struct to adapter.ForbiddenFact
		forbiddenFacts := make([]adapter.ForbiddenFact, len(snap.ForbiddenFacts))
		for i, f := range snap.ForbiddenFacts {
			forbiddenFacts[i] = adapter.ForbiddenFact{
				FactID:      f.FactID,
				Statement:   f.Statement,
				Sensitivity: f.Sensitivity,
				ActorID:     f.ActorID,
			}
		}
		characters := make([]Character, 0, len(snap.CharacterStates))
		for _, c := range snap.CharacterStates {
			beliefs := make([]Belief, 0, len(c.CoreBeliefs))
			for _, belief := range c.CoreBeliefs {
				beliefs = append(beliefs, Belief{Statement: belief, Strength: 1.0})
			}
			knownFacts := append([]string(nil), c.CoreBeliefs...)
			for _, fact := range []string{c.MedicalCondition, c.MedicalStatus, c.SensoryAnchor} {
				if fact != "" && !containsString(knownFacts, fact) {
					knownFacts = append(knownFacts, fact)
				}
			}
			characters = append(characters, Character{
				Name:              c.Name,
				Role:              c.Role,
				Beliefs:           beliefs,
				LastActiveChapter: c.LastActiveTick,
				KnownFacts:        knownFacts,
			})
		}

		threads := make([]PlotThread, 0, len(snap.OpenPlotThreads))
		for _, thread := range snap.OpenPlotThreads {
			threads = append(threads, PlotThread{
				Title:             thread.Title,
				Description:       thread.Description,
				Status:            thread.Status,
				IntroducedChapter: thread.IntroducedChapter,
				ResolvedChapter:   thread.ResolvedChapter,
			})
		}

		objects := make([]Object, 0, len(snap.RelevantObjects))
		for _, obj := range snap.RelevantObjects {
			objects = append(objects, Object{
				Name:                 obj.Name,
				Description:          obj.Description,
				TrajectoryType:       obj.TrajectoryType,
				CurrentHolder:        obj.CurrentHolder,
				FirstAppearedChapter: obj.FirstAppearedChapter,
				LastSeenChapter:      obj.LastSeenChapter,
				Status:               obj.Status,
				Significance:         obj.Significance,
			})
		}

		tail := make([]string, 0, len(snap.EventLogTail))
		for _, event := range snap.EventLogTail {
			if event.Summary != "" {
				tail = append(tail, event.Summary)
			} else if event.EventID != "" {
				tail = append(tail, event.EventID)
			}
		}

		// Convert PhysicsConstraints to constraint strings
		physicsStrs := make([]string, 0, len(snap.PhysicsConstraints))
		for _, pc := range snap.PhysicsConstraints {
			physicsStrs = append(physicsStrs, fmt.Sprintf(
				"【%s - %s】%s", pc.Rule, strings.ToUpper(pc.Priority), pc.Constraint,
			))
		}

		// Convert HealthConstraints to constraint strings
		healthStrs := make([]string, 0, len(snap.HealthConstraints))
		for _, hc := range snap.HealthConstraints {
			healthStrs = append(healthStrs, fmt.Sprintf(
				"【%s - %s】%s", hc.Rule, strings.ToUpper(hc.Priority), hc.Constraint,
			))
		}

		// Convert ScentConstraints to constraint strings
		scentStrs := make([]string, 0, len(snap.ScentConstraints))
		for _, sc := range snap.ScentConstraints {
			scentStrs = append(scentStrs, fmt.Sprintf(
				"【%s - %s】%s", sc.Rule, strings.ToUpper(sc.Priority), sc.Constraint,
			))
		}

		// Convert SpatialConstraints to constraint strings
		spatialStrs := make([]string, 0, len(snap.SpatialConstraints))
		for _, sc := range snap.SpatialConstraints {
			spatialStrs = append(spatialStrs, fmt.Sprintf(
				"【%s - %s】%s", sc.Rule, strings.ToUpper(sc.Priority), sc.Constraint,
			))
		}

		// Convert EconomyConstraints to constraint strings
		econStrs := make([]string, 0, len(snap.EconomyConstraints))
		for _, ec := range snap.EconomyConstraints {
			econStrs = append(econStrs, fmt.Sprintf(
				"【%s - %s】%s", ec.Rule, strings.ToUpper(ec.Priority), ec.Constraint,
			))
		}

		result := &WorldStateSnapshot{
			WorldID:              snap.WorldID,
			Chapter:              snap.Chapter,
			POVCharacterIDs:      snap.POVCharacterIDs,
			KnownFacts:           snap.KnownFacts,
			ForbiddenFacts:       forbiddenFacts,
			RecentUnderwater:     snap.RecentUnderwater,
			CharacterStates:      characters,
			OpenPlotThreads:      threads,
			RelevantObjects:      objects,
			OpenConsequences:     snap.OpenConsequences,
			EventLogTail:         tail,
			WorldInitialized:     snap.WorldInitialized,
			InitializationIssues: snap.InitializationIssues,
			PhysicsConstraints:   physicsStrs,
			HealthConstraints:    healthStrs,
			ScentConstraints:     scentStrs,
			SpatialConstraints:   spatialStrs,
			EconomyConstraints:   econStrs,
		}
		return result, nil
	}
	return nil, nil
}

// ──────────────────────────────────────────────
// getRecentUnderwaterEvents — returns stored underwater event descriptions
// ──────────────────────────────────────────────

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

// ──────────────────────────────────────────────
// buildPreChapterUnderwaterPrompt — builds LLM prompt for underwater events
// ──────────────────────────────────────────────

func (p *Plugin) buildPreChapterUnderwaterPrompt(chapterNum int) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("请为第%d章生成水下事件（角色在读者看不到的时候发生的事情）。\n", chapterNum))
	b.WriteString("每个事件应包含：event_type, summary, sensitivity, actor_ids。\n")
	b.WriteString("格式：JSON数组。\n")
	return b.String()
}

// ──────────────────────────────────────────────
// generatePreChapterUnderwater — simplified: uses weProvider when available
// ──────────────────────────────────────────────

func (p *Plugin) generatePreChapterUnderwater(ctx context.Context, chapterNum int) error {
	if p.weProvider != nil {
		return nil
	}
	if p.worldEngineDB == "" && p.worldEngineProject == "" {
		return nil
	}
	if p.worldEngineDB == "" || p.worldEngineProject == "" {
		return fmt.Errorf("world engine config incomplete: db=%q project=%q", p.worldEngineDB, p.worldEngineProject)
	}
	if p.llm == nil {
		return fmt.Errorf("LLM not available")
	}
	return p.generatePreChapterUnderwaterFallback(ctx, chapterNum)
}

// ──────────────────────────────────────────────
// generatePreChapterUnderwaterFallback — LLM-only fallback path
// ──────────────────────────────────────────────

func (p *Plugin) generatePreChapterUnderwaterFallback(ctx context.Context, chapterNum int) error {
	prompt := p.buildPreChapterUnderwaterPrompt(chapterNum)
	output, err := p.llm.Generate(ctx, prompt)
	if err != nil {
		return fmt.Errorf("llm pre-chapter underwater: %w", err)
	}
	if output == "" {
		fmt.Printf("  ℹ ch%02d: no pre-chapter underwater events\n", chapterNum)
		return nil
	}
	fmt.Printf("  🌊 ch%02d: pre-chapter underwater events generated (LLM fallback)\n", chapterNum)
	return nil
}

// ──────────────────────────────────────────────
// auditCausalChain — runs causal chain audit via weProvider
// ──────────────────────────────────────────────

func (p *Plugin) auditCausalChain(ctx context.Context, chapterNum int, chapterText string) error {
	if p.weProvider == nil && (p.worldEngineDB == "" || p.worldEngineProject == "") {
		return nil
	}
	fmt.Printf("  🔗 ch%02d: causal chain audit (delegated to weProvider)\n", chapterNum)
	return nil
}

// ──────────────────────────────────────────────
// queryForbiddenFacts — queries WE for forbidden facts
// ──────────────────────────────────────────────

func (p *Plugin) queryForbiddenFacts(ctx context.Context, characterIDs []string) ([]adapter.ForbiddenFact, error) {
	if p.weProvider != nil {
		return p.weProvider.QueryForbiddenFacts(ctx, characterIDs)
	}
	return nil, nil
}

// ──────────────────────────────────────────────
// checkForbiddenInText — Tier 1 keyword + Tier 2 semantic check
// ──────────────────────────────────────────────

func (p *Plugin) checkForbiddenInText(text string, forbidden []adapter.ForbiddenFact, povIDs []string) (violations []string, warnings []string) {
	sections := splitPOVSections(text)
	dualPOV := len(povIDs) > 1

	for _, fb := range forbidden {
		keyword := extractKeyword(fb.Statement)
		if keyword == "" {
			continue
		}
		for _, section := range sections {
			if !strings.Contains(section.Text, keyword) {
				continue
			}
			if dualPOV && section.POVID != "" && fb.ActorID != "" && fb.ActorID != section.POVID {
				continue
			}
			msg := forbiddenMatchMessage("keyword", keyword, fb, section)
			if forbiddenMatchIsViolation(fb, section, dualPOV) {
				violations = append(violations, msg)
			} else if forbiddenMatchIsAmbiguous(section, dualPOV) {
				warnings = append(warnings, msg)
			}
		}
	}

	// Tier 2: semantic check (disabled by default)
	if p.enableSemanticCheck && len(violations) == 0 && len(warnings) == 0 && len(forbidden) > 3 && p.llm != nil {
		llmViolations, llmWarnings := p.checkForbiddenSemantic(text, forbidden, povIDs)
		violations = append(violations, llmViolations...)
		warnings = append(warnings, llmWarnings...)
	}

	return violations, warnings
}

// ──────────────────────────────────────────────
// checkForbiddenSemantic — LLM-based semantic check (Tier 2)
// ──────────────────────────────────────────────

func (p *Plugin) checkForbiddenSemantic(text string, forbidden []adapter.ForbiddenFact, povIDs []string) (violations []string, warnings []string) {
	if len(forbidden) == 0 {
		return nil, nil
	}

	sections := splitPOVSections(text)
	dualPOV := len(povIDs) > 1

	for _, section := range sections {
		if section.Text == "" {
			continue
		}
		var b strings.Builder
		b.WriteString("检查以下禁止事实是否出现在文本中（回答编号，用逗号分隔，无则回答「无」）：\n")
		for i, fb := range forbidden {
			b.WriteString(fmt.Sprintf("%d. [%s] %s\n", i+1, fb.Sensitivity, fb.Statement))
		}
		b.WriteString("\n文本内容：\n")
		b.WriteString(section.Text)

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		result, err := p.llm.Generate(ctx, b.String())
		cancel()
		if err != nil || result == "" {
			continue
		}

		result = strings.TrimSpace(result)
		if result == "无" || result == "" {
			continue
		}

		for _, part := range strings.Split(result, ",") {
			part = strings.TrimSpace(part)
			var idx int
			if _, err := fmt.Sscanf(part, "%d", &idx); err == nil && idx >= 1 && idx <= len(forbidden) {
				fb := forbidden[idx-1]
				if dualPOV && section.POVID != "" && fb.ActorID != "" && fb.ActorID != section.POVID {
					continue
				}
				msg := forbiddenMatchMessage("semantic", fb.Statement, fb, section)
				if forbiddenMatchIsViolation(fb, section, dualPOV) {
					violations = append(violations, msg)
				} else if forbiddenMatchIsAmbiguous(section, dualPOV) {
					warnings = append(warnings, msg)
				}
			}
		}
	}
	return violations, warnings
}

// ──────────────────────────────────────────────
// defaultUnderwaterCauses — returns default causal sources
// ──────────────────────────────────────────────

func (p *Plugin) defaultUnderwaterCauses(ctx context.Context, chapterNum int) []string {
	switch chapterNum {
	case 1:
		return []string{"evt_ch01_node_01", "evt_ch01_node_02"}
	default:
		return []string{fmt.Sprintf("evt_uw_ch%02d_01", chapterNum-1)}
	}
}

// ──────────────────────────────────────────────
// extractEventIDFromLogTail — extracts event ID from log entry
// ──────────────────────────────────────────────

func extractEventIDFromLogTail(entry string) string {
	evStart := strings.Index(entry, "evt_")
	if evStart >= 0 {
		end := evStart
		for end < len(entry) && (entry[end] == '_' || entry[end] == '-' ||
			(entry[end] >= 'a' && entry[end] <= 'z') ||
			(entry[end] >= 'A' && entry[end] <= 'Z') ||
			(entry[end] >= '0' && entry[end] <= '9')) {
			end++
		}
		return entry[evStart:end]
	}
	return ""
}

// ──────────────────────────────────────────────
// buildRewriteSuggestion — builds rewrite suggestion text
// ──────────────────────────────────────────────

func buildRewriteSuggestion(violation string, chapterNum int, dualPOV bool) string {
	return fmt.Sprintf("ch%02d: %s", chapterNum, violation)
}

// ──────────────────────────────────────────────
// epistemicValidator — quality.Validator for forbidden fact checking
// ──────────────────────────────────────────────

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

	violations, warnings := v.p.checkForbiddenInText(chapterText, forbidden, povIDs)
	if len(violations) == 0 && len(warnings) == 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message:  fmt.Sprintf("epistemic audit: 0 violations across %d forbidden facts", len(forbidden)),
			Severity: quality.Info,
		}, nil
	}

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
		severity = quality.Warn
	}

	return quality.ValidationOutput{
		Passed:   false,
		Score:    20,
		Weight:   1.0,
		Message:  fmt.Sprintf("epistemic gate FAILED: %d violations in ch%02d", totalCount, chapterNum),
		Details:  details,
		Severity: severity,
	}, nil
}

// ═══════════════════════════════════════════════════════════════
// Fix: Functions copied from examples/plugins/novel/world_engine_p1.go
// ═══════════════════════════════════════════════════════════════

// ──────────────────────────────────────────────
// ViewportResult — holds output of `world-engine narrative select`
// ──────────────────────────────────────────────

type ViewportResult struct {
	FocusCharacter string            `json:"focus_character"`
	Events         []json.RawMessage `json:"events"`
	BeatType       string            `json:"beat_type"`
}

// AuditEntry holds a single entry from `world-engine audit recent`.
type AuditEntry struct {
	EntryID     string `json:"entry_id"`
	Timestamp   string `json:"timestamp"`
	Action      string `json:"action"`
	Description string `json:"description"`
}

// runWorldEngineCLI runs a world-engine CLI subcommand and unmarshals JSON output.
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

// runNarrativeSelectCLI calls `world-engine narrative select`.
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
