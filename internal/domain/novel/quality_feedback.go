package noveldomain

import (
	"fmt"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// QualityFeedback contains structured feedback for the LLM retry loop.
type QualityFeedback struct {
	GateName         string
	Score            float64
	ViolationDetails []string
	RewritePrompt    string // actionable instruction for the LLM
}

// FeedbackPackage bundles correction guidance for a single retry round.
// Only the most recent round's feedback is injected; no history accumulation.
type FeedbackPackage struct {
	RewritePrompt  string   // full rewrite instruction text (Chinese)
	TargetSegment  string   // context paragraph summary for the LLM to focus on
	ViolationTypes []string // distinct violation categories found (e.g. "epistemic", "structural")
}

// buildRewriteInstruction analyzes a single violation's Details map and the
// violation message string to compose a specific, actionable rewrite instruction
// in Chinese. Unlike the old generic templates, this produces guidance tailored
// to the exact violation: which character, which fact, which chapter, and what
// concrete action to take.
func buildRewriteInstruction(details map[string]interface{}, violation string) string {
	var parts []string

	// ── Extract chapter number ──
	chapterNum := 0
	if ch, ok := details["chapter"].(int); ok {
		chapterNum = ch
	}
	if ch, ok := details["chapter"].(float64); ok {
		chapterNum = int(ch)
	}

	// ── Extract character names ──
	charNames := extractCharacterNames(violation, details)

	// ── Extract forbidden fact ──
	forbiddenFact := extractForbiddenFact(violation)

	// ── Extract text snippet ──
	textSnippet := extractContextSnippet(violation)

	// ── Build specific instruction ──

	// 1. Location: which chapter
	if chapterNum > 0 {
		parts = append(parts, fmt.Sprintf("第%d章", chapterNum))
	}

	// 2. Character perspective
	if len(charNames) > 0 {
		for _, name := range charNames {
			parts = append(parts, fmt.Sprintf("从%s的有限认知视角出发", name))
		}
	}

	// 3. Forbidden fact — "do not reveal"
	if forbiddenFact != "" {
		parts = append(parts, fmt.Sprintf("不得在正文中揭示或暗示：「%s」", truncateText(forbiddenFact, 100)))
	}

	// 4. Offending text context
	if textSnippet != "" {
		parts = append(parts, fmt.Sprintf("违规段落：「%s」", truncateText(textSnippet, 100)))
	}

	// 5. Type-specific concrete rewrite action
	action := composeRewriteAction(violation, details)
	if action != "" {
		parts = append(parts, action)
	}

	if len(parts) == 0 {
		return "根据检测到的问题修改相关内容"
	}

	result := strings.Join(parts, "；")
	return result + "。"
}

// ── Helpers for buildRewriteInstruction ──

// extractCharacterNames pulls character names from the violation message
// and the Details map (pov field).
func extractCharacterNames(violation string, details map[string]interface{}) []string {
	seen := make(map[string]bool)
	var names []string

	// From Details["pov"] ([]string)
	if pov, ok := details["pov"].([]string); ok {
		for _, name := range pov {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	// From Details["pov"] as []interface{}
	if povRaw, ok := details["pov"].([]interface{}); ok {
		for _, p := range povRaw {
			if name, ok := p.(string); ok && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}

	// From violation string: "角色:X" pattern
	if idx := strings.Index(violation, "角色:"); idx >= 0 {
		rest := violation[idx+len("角色:"):]
		end := strings.IndexAny(rest, "]）,，。\n")
		if end < 0 {
			end = len(rest)
		}
		charID := strings.TrimSpace(rest[:end])
		charName := resolveCharIDToName(charID)
		if charName != "" && !seen[charName] {
			seen[charName] = true
			names = append(names, charName)
		}
	}

	// From known character names appearing in violation
	knownChars := []string{"江辞", "宋晚", "苏念北", "宋晚母亲", "江辞母亲"}
	for _, name := range knownChars {
		if strings.Contains(violation, name) && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}

	return names
}

// resolveCharIDToName maps World Engine character IDs to Chinese names.
func resolveCharIDToName(id string) string {
	m := map[string]string{
		"song_wan":   "宋晚",
		"jiang_ci":   "江辞",
		"su_nianbei": "苏念北",
	}
	if name, ok := m[id]; ok {
		return name
	}
	return id
}

// extractForbiddenFact pulls the forbidden fact statement from a violation
// message. For [keyword] violations it's the keyword; for [semantic] it's
// the full statement; for never-reveal facts it's the leaked keyword/fact.
func extractForbiddenFact(violation string) string {
	// generic forbidden term: forbidden term "七班"
	if idx := strings.Index(violation, "forbidden term \""); idx >= 0 {
		rest := violation[idx+len("forbidden term \""):]
		if end := strings.Index(rest, "\""); end >= 0 {
			return rest[:end]
		}
	}

	// [keyword] '感冒药' — ...
	if idx := strings.Index(violation, "[keyword]"); idx >= 0 {
		rest := violation[idx+len("[keyword]"):]
		if q1 := strings.Index(rest, "'"); q1 >= 0 {
			if q2 := strings.Index(rest[q1+1:], "'"); q2 >= 0 {
				return rest[q1+1 : q1+1+q2]
			}
		}
	}

	// [semantic] '（内心独白：我还爱着他）' — ...
	if idx := strings.Index(violation, "[semantic]"); idx >= 0 {
		rest := violation[idx+len("[semantic]"):]
		if q1 := strings.Index(rest, "'"); q1 >= 0 {
			if q2 := strings.Index(rest[q1+1:], "'"); q2 >= 0 {
				return rest[q1+1 : q1+1+q2]
			}
		}
	}

	// never-reveal fact leak: keyword "X" from "Y"
	if idx := strings.Index(violation, "never-reveal"); idx >= 0 {
		if kw := strings.Index(violation, "keyword \""); kw >= 0 {
			rest := violation[kw+len("keyword \""):]
			if end := strings.Index(rest, "\""); end >= 0 {
				return rest[:end]
			}
		}
		if fr := strings.Index(violation, "from \""); fr >= 0 {
			rest := violation[fr+len("from \""):]
			if end := strings.Index(rest, "\""); end >= 0 {
				return truncateText(rest[:end], 80)
			}
		}
	}

	// forbidden move detected: "主动表白"
	if idx := strings.Index(violation, "forbidden move"); idx >= 0 {
		if q1 := strings.Index(violation[idx:], "\""); q1 >= 0 {
			rest := violation[idx+q1+1:]
			if q2 := strings.Index(rest, "\""); q2 >= 0 {
				return rest[:q2]
			}
		}
	}

	// belief contradiction: "我会拖慢她" vs text: ...
	if idx := strings.Index(violation, "belief contradiction"); idx >= 0 {
		rest := violation[idx:]
		if q1 := strings.Index(rest, "\""); q1 >= 0 {
			if q2 := strings.Index(rest[q1+1:], "\""); q2 >= 0 {
				return rest[q1+1 : q1+1+q2]
			}
		}
	}

	// omniscient narrator marker: "她永远不会知道"
	if idx := strings.Index(violation, "omniscient"); idx >= 0 {
		if q1 := strings.Index(violation[idx:], "\""); q1 >= 0 {
			rest := violation[idx+q1+1:]
			if q2 := strings.Index(rest, "\""); q2 >= 0 {
				return rest[:q2]
			}
		}
	}

	return ""
}

// extractContextSnippet extracts the offending text/context referenced in the
// violation message (e.g. text after "vs text:", "found ... in text", etc.).
func extractContextSnippet(violation string) string {
	// "vs text: found X in text while character believes Y"
	if idx := strings.Index(violation, "vs text:"); idx >= 0 {
		rest := violation[idx+len("vs text:"):]
		return strings.TrimSpace(rest)
	}

	// "found \"X\" in text"
	if idx := strings.Index(violation, "found \""); idx >= 0 {
		rest := violation[idx+len("found \""):]
		if end := strings.Index(rest, "\" in text"); end >= 0 {
			return rest[:end]
		}
	}

	// Scent contradiction: "found \"药味淡了\""
	if idx := strings.Index(violation, "found \""); idx >= 0 {
		rest := violation[idx+len("found \""):]
		if end := strings.Index(rest, "\""); end >= 0 {
			return rest[:end]
		}
	}

	return ""
}

// composeRewriteAction produces a concrete rewrite action instruction based
// on the violation type and associated details.
func composeRewriteAction(violation string, details map[string]interface{}) string {
	if strings.Contains(violation, "forbidden term \"") {
		fact := extractForbiddenFact(violation)
		chapterNum := 0
		if ch, ok := details["chapter"].(int); ok {
			chapterNum = ch
		}
		if ch, ok := details["chapter"].(float64); ok {
			chapterNum = int(ch)
		}
		if chapterNum == 6 {
			return fmt.Sprintf("彻底删除“%s”及其对应的高中/分班语义，改回初中毕业当下的信件场景，只能写毕业、信、意大利、初中这一时间层", fact)
		}
		return fmt.Sprintf("彻底删除“%s”及其对应的违规语义，改写为符合本章时间线和关系状态的场景", fact)
	}

	// ── Epistemic violations ──
	if strings.Contains(violation, "[keyword]") {
		return "重写时移除或改写包含该禁止事实关键词的句子，确保非POV角色的秘密不通过正文泄露"
	}
	if strings.Contains(violation, "[semantic]") {
		return "用角色的外部感官观察（动作、表情、距离、沉默）替代对禁止事实的语义等价陈述"
	}

	// ── Belief / character consistency ──
	if strings.Contains(violation, "belief contradiction") || strings.Contains(violation, "personality contradiction") {
		return "确保角色行为与其核心信念完全一致，去除任何与角色性格矛盾的描写"
	}
	if strings.Contains(violation, "voice inconsistency") || strings.Contains(violation, "role misalignment") {
		return "调整角色的语言风格和内心活动，使其符合角色的性格定位和身份"
	}
	if strings.Contains(violation, "direct emotional expression") || strings.Contains(violation, "needy language") {
		return "用含蓄的、符合角色性格的间接表达替代直接的情感或需求表述"
	}
	if strings.Contains(violation, "POV character") && strings.Contains(violation, "not found in seeder") {
		return "确认POV角色的名称和定义与章节配置一致"
	}

	// ── Plot thread ──
	if strings.Contains(violation, "plot thread") && strings.Contains(violation, "not referenced") {
		return "在正文中自然地引用该情节线的进展，使读者感知到该线索仍在发展中"
	}
	if strings.Contains(violation, "not causally connected") {
		return "在正文中建立与前序章节情节线的因果联系，不要让活跃情节线凭空消失"
	}

	// ── Structural compliance ──
	if strings.Contains(violation, "MustHitBeats coverage") {
		if beats, ok := details["must_hit_beats"].([]string); ok && len(beats) > 0 {
			return fmt.Sprintf("确保正文中覆盖以下关键节拍：%s", strings.Join(beats, "、"))
		}
		return "确保正文覆盖章节定义中的所有关键节拍"
	}
	if strings.Contains(violation, "forbidden move") {
		return "彻底移除上述被禁止的情节动作，替换为符合故事契约的替代推进"
	}
	if strings.Contains(violation, "chapter goal") && strings.Contains(violation, "not met") {
		if goal, ok := details["chapter_goal"].(string); ok && goal != "" {
			return fmt.Sprintf("确保正文的情感走向和服务于章节目标：「%s」", goal)
		}
		return "确保正文的情感走向服务于章节目标"
	}

	// ── Continuity ──
	if strings.Contains(violation, "time discontinuity") {
		return "修正时间线描述，确保与前一章的时间标签形成合理的推进关系"
	}
	if strings.Contains(violation, "abrupt mood change") {
		return "平滑角色情绪转折，添加导致情绪变化的因果事件或内心过渡"
	}
	if strings.Contains(violation, "weak bridging") {
		return "在章首与前一章章末之间建立叙事桥接，确保场景、情绪或事件的连续性"
	}

	// ── Sensorial consistency ──
	if strings.Contains(violation, "scent density") {
		if strings.Contains(violation, "below") {
			return "增加药味相关的感官描写（煎药、药香、药盒、保温杯等），确保感官密度符合本章药味曲线"
		}
		return "适当减少药味相关的感官描写，保持与本章药味曲线一致"
	}
	if strings.Contains(violation, "scent contradiction") {
		return "修正药味描写，使其与本章期望的药味浓度水平一致，不要出现矛盾的感官描述"
	}

	// ── World rules ──
	if strings.Contains(violation, "never-reveal") {
		return "彻底删除涉及禁止揭示事实的句子，用POV角色可见的纯粹外部观察替代"
	}
	if strings.Contains(violation, "omniscient") {
		return "移除全知叙述者标记，所有叙述必须严格绑定在当前POV角色的感知范围内"
	}
	if strings.Contains(violation, "POV shift") {
		return "确保内心活动的叙述主语是当前POV角色，不要跳转到非POV角色的内心"
	}

	// ── Causal chain ──
	if strings.Contains(violation, "causal_chain_score") && strings.Contains(violation, "below") {
		return "加强因果链的完整性，为每个事件提供清晰的前因和后果，消除悬空的因果关系"
	}
	if strings.Contains(violation, "dangling causes") {
		return "为悬空原因添加对应的后果事件，或移除没有后果的原因线"
	}
	if strings.Contains(violation, "orphan effects") {
		return "为孤立的后果添加对应的前因事件，确保每个结果都有可追溯的原因"
	}
	if strings.Contains(violation, "unclosed consequences") {
		return "闭合未完成的因果链，为每个开启的后果线提供明确的解决或推进"
	}

	// ── KeyDetails coverage ──
	if strings.Contains(violation, "KeyDetails coverage") {
		return "确保正文引用或体现章节定义的关键细节，使读者能感知到叙事承诺的履行"
	}

	return ""
}

// truncateText truncates s to at most maxRunes runes, adding "…" if truncated.
func truncateText(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}

// ═══════════════════════════════════════════════════════════════
// buildRetryFeedback — structured retry feedback for the LLM
//
// Collects all gate failures and generates a structured retry prompt
// that includes num_issues, severity, per-violation specifics, and
// chapter span information. Each violation gets a concrete rewrite
// instruction composed by buildRewriteInstruction.
// ═══════════════════════════════════════════════════════════════

func buildRetryFeedback(results []quality.ValidationOutput) string {
	var failures []quality.ValidationOutput
	for _, r := range results {
		if !r.Passed {
			failures = append(failures, r)
		}
	}
	if len(failures) == 0 {
		return ""
	}

	// ── Aggregate metadata ──
	numIssues := countTotalIssues(failures)
	highestSev := findHighestSeverity(failures)
	chapters := collectChapters(failures)

	// ── Build structured feedback ──
	var b strings.Builder
	b.WriteString("\n\n=== 修正指令 ===\n\n")
	b.WriteString(fmt.Sprintf("上一轮生成未通过 %d 项品质检查。\n\n", len(failures)))
	b.WriteString(fmt.Sprintf("· 违规总数：%d 项\n", numIssues))
	b.WriteString(fmt.Sprintf("· 最高严重级别：%s\n", severityLabelCN(highestSev)))

	if len(chapters) == 1 {
		b.WriteString(fmt.Sprintf("· 涉及章节：第%d章\n", chapters[0]))
	} else if len(chapters) > 1 {
		chapterStrs := make([]string, len(chapters))
		for i, ch := range chapters {
			chapterStrs[i] = fmt.Sprintf("第%d章", ch)
		}
		b.WriteString(fmt.Sprintf("· 涉及章节：%s\n", strings.Join(chapterStrs, "、")))
	}

	b.WriteString("\n━━━ 逐项修正要求 ━━━\n\n")

	// Generate specific instructions for each failure
	for i, f := range failures {
		b.WriteString(fmt.Sprintf("【%d】%s（得分: %.0f/100，严重级别: %s）\n",
			i+1, f.Message, f.Score, severityLabelCN(f.Severity)))

		// Collect all violations, warnings, and issues from Details
		specifics := collectSpecifics(f)
		for _, spec := range specifics {
			b.WriteString(fmt.Sprintf("  → %s\n", spec))
		}

		// If Details has no structured violations, generate guidance from the message
		if len(specifics) == 0 && f.Message != "" {
			instruction := buildRewriteInstruction(f.Details, f.Message)
			b.WriteString(fmt.Sprintf("  → %s\n", instruction))
		}

		b.WriteString("\n")
	}

	b.WriteString("请逐一解决上述问题后重写本章正文。不要简单重试相同内容——必须根据具体修正要求进行实质性重写。")

	return b.String()
}

// ═══════════════════════════════════════════════════════════════
// BuildFeedbackPackage — structured retry feedback entry point
//
// Takes validation results from a quality gate run, collects failures,
// and produces a FeedbackPackage with:
//   - RewritePrompt: full Chinese rewrite instruction (via buildRetryFeedback)
//   - TargetSegment: context paragraph summary of the failed chapter text
//   - ViolationTypes: distinct violation categories for logging/triage
//
// Returns nil when all validations passed (no failures).
// ═══════════════════════════════════════════════════════════════

func BuildFeedbackPackage(results []quality.ValidationOutput, chapterText string, chapterNum int) *FeedbackPackage {
	var failures []quality.ValidationOutput
	for _, r := range results {
		if !r.Passed {
			failures = append(failures, r)
		}
	}
	if len(failures) == 0 {
		return nil
	}

	prompt := buildRetryFeedback(results)
	violationTypes := collectViolationTypes(failures)
	targetSegment := buildTargetContextSummary(chapterText, chapterNum, collectForbiddenTerms(failures))

	return &FeedbackPackage{
		RewritePrompt:  prompt,
		TargetSegment:  targetSegment,
		ViolationTypes: violationTypes,
	}
}

// BuildFeedbackPackageWithPromisePlan wraps BuildFeedbackPackage and appends
// promise_plan revision hints for the given chapter when the plan is available.
// When promisePlan is nil, the behavior is identical to BuildFeedbackPackage.
// The hints are appended to the RewritePrompt as a "承诺/力场修订提示" section.
func BuildFeedbackPackageWithPromisePlan(results []quality.ValidationOutput, chapterText string, chapterNum int, promisePlan *NovelPromisePlan) *FeedbackPackage {
	pkg := BuildFeedbackPackage(results, chapterText, chapterNum)
	if pkg == nil {
		return nil
	}

	hardRules := buildChapterHardRulesSection(chapterNum)
	if hardRules != "" {
		var b strings.Builder
		b.WriteString(pkg.RewritePrompt)
		b.WriteString("\n\n=== 本轮重写必须遵守的硬规则 ===\n")
		b.WriteString(strings.TrimSpace(hardRules))
		b.WriteString("\n")
		pkg.RewritePrompt = b.String()
	}

	if promisePlan == nil {
		return pkg
	}
	hints := BuildChapterPromiseHints(promisePlan, chapterNum)
	if len(hints) == 0 {
		return pkg
	}
	var b strings.Builder
	b.WriteString(pkg.RewritePrompt)
	b.WriteString("\n\n=== 承诺/力场修订提示 ===\n")
	for _, h := range hints {
		b.WriteString(fmt.Sprintf("- %s\n", h))
	}
	b.WriteString("\n请参考以上叙事承诺和力场提示，确保修订不削弱已有的 promise 力和 force arc 张力。\n")
	pkg.RewritePrompt = b.String()
	return pkg
}

// collectViolationTypes extracts distinct violation category labels from
// failed validations. Categories are derived from gate names and message
// content to produce a concise triage summary.
func collectViolationTypes(failures []quality.ValidationOutput) []string {
	seen := make(map[string]bool)
	var types []string

	// Map gate-specific messages to canonical violation types
	typePatterns := map[string]string{
		"word":          "字数不足",
		"KeyDetails":    "关键细节缺失",
		"forbidden":     "禁止情节",
		"belief":        "信念矛盾",
		"personality":   "性格矛盾",
		"voice":         "语气不符",
		"role":          "角色错位",
		"POV":           "POV越界",
		"plot thread":   "情节线断裂",
		"causal":        "因果链断裂",
		"dangling":      "悬空原因",
		"orphan":        "孤立后果",
		"unclosed":      "未闭合后果",
		"scent":         "药味感官",
		"time":          "时间不连续",
		"mood":          "情绪突变",
		"bridging":      "衔接薄弱",
		"omniscient":    "全知叙述",
		"never-reveal":  "禁止揭示",
		"world rule":    "世界规则",
		"sentiment":     "情感突兀",
		"contradictory": "语义矛盾",
		"beat":          "节拍不符",
		"mono":          "物哀缺失",
		"relationship":  "关系越界",
		"misperception": "误解提前解除",
		"reader":        "读者知识泄露",
		"irony":         "反讽泄露",
		"somatic":       "躯体标记缺失",
		"stale":         "细节过期",
		"segment":       "分段断裂",
		"semantic":      "禁止语义",
		"keyword":       "禁止关键词",
		"MustHitBeats":  "关键节拍缺失",
		"chapter goal":  "章目标未达成",
		"miss":          "错位美学",
		"echo":          "回响结构",
	}

	for _, f := range failures {
		msgLower := f.Message
		matched := false
		for pattern, label := range typePatterns {
			if len(pattern) >= 3 && containsFold(msgLower, pattern) {
				if !seen[label] {
					seen[label] = true
					types = append(types, label)
				}
				matched = true
				break
			}
		}
		if !matched {
			// Derive from gate name embedded in message (e.g. "structural compliance: ch02 — 2 issues")
			label := deriveTypeFromMessage(f.Message)
			if label != "" && !seen[label] {
				seen[label] = true
				types = append(types, label)
			}
		}
	}
	return types
}

// buildTargetContextSummary extracts key context paragraphs from the failed
// chapter text, providing the LLM with a focused window to rewrite.
func buildTargetContextSummary(chapterText string, chapterNum int, focusTerms []string) string {
	if chapterText == "" {
		return fmt.Sprintf("第%d章（无已有正文）", chapterNum)
	}

	runes := []rune(chapterText)
	// Take first ~120 runes (opening), middle ~120 runes, and last ~120 runes (closing)
	// to give the LLM a balanced context snapshot.
	var parts []string

	// Opening
	openEnd := 120
	if openEnd > len(runes) {
		openEnd = len(runes)
	}
	parts = append(parts, fmt.Sprintf("【章首】%s", string(runes[:openEnd])))

	// Middle (if text is long enough)
	if len(runes) > 300 {
		midStart := len(runes)/2 - 60
		midEnd := midStart + 120
		if midEnd > len(runes) {
			midEnd = len(runes)
		}
		parts = append(parts, fmt.Sprintf("【章中】%s", string(runes[midStart:midEnd])))
	}

	// Closing
	if len(runes) > 120 {
		closeStart := len(runes) - 120
		if closeStart < 0 {
			closeStart = 0
		}
		parts = append(parts, fmt.Sprintf("【章末】%s", string(runes[closeStart:])))
	}

	for _, window := range buildFocusTermWindows(chapterText, focusTerms) {
		parts = append(parts, window)
	}

	return fmt.Sprintf("第%d章正文摘要（供重写参考）：\n%s", chapterNum, strings.Join(parts, "\n"))
}

func collectForbiddenTerms(failures []quality.ValidationOutput) []string {
	seen := make(map[string]bool)
	var terms []string
	for _, f := range failures {
		if f.Details == nil {
			continue
		}
		for _, key := range []string{"violations", "warnings", "issues"} {
			values, ok := f.Details[key].([]string)
			if !ok {
				continue
			}
			for _, value := range values {
				term := extractForbiddenFact(value)
				if term != "" && !seen[term] {
					seen[term] = true
					terms = append(terms, term)
				}
			}
		}
	}
	return terms
}

func buildFocusTermWindows(chapterText string, focusTerms []string) []string {
	if chapterText == "" || len(focusTerms) == 0 {
		return nil
	}

	seen := make(map[string]bool)
	var windows []string
	for _, term := range focusTerms {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		for _, window := range contextWindowsForTerm(chapterText, term, 70) {
			if !seen[window] {
				seen[window] = true
				windows = append(windows, fmt.Sprintf("【命中禁词：%s】%s", term, window))
			}
		}
	}
	return windows
}

func contextWindowsForTerm(text, term string, radius int) []string {
	if text == "" || term == "" {
		return nil
	}

	textRunes := []rune(text)
	termRunes := []rune(term)
	if len(termRunes) == 0 {
		return nil
	}

	var windows []string
	for start := 0; start <= len(textRunes)-len(termRunes); start++ {
		matched := true
		for j := range termRunes {
			if textRunes[start+j] != termRunes[j] {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}

		windowStart := start - radius
		if windowStart < 0 {
			windowStart = 0
		}
		windowEnd := start + len(termRunes) + radius
		if windowEnd > len(textRunes) {
			windowEnd = len(textRunes)
		}
		windows = append(windows, strings.TrimSpace(string(textRunes[windowStart:windowEnd])))
		start += len(termRunes) - 1
	}
	return windows
}

// containsFold is a simple case-insensitive contains for ASCII; for Chinese
// it's equivalent to strings.Contains since Chinese has no case.
func containsFold(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

// deriveTypeFromMessage extracts a violation type label from a validator
// message string (e.g. "structural compliance: ch02 — 2 issues" → "结构合规").
func deriveTypeFromMessage(msg string) string {
	prefixes := map[string]string{
		"structural compliance": "结构合规",
		"character consistency": "角色一致",
		"continuity":            "连续性",
		"sensorial consistency": "感官一致",
		"world rules":           "世界规则",
		"semantic overlap":      "语义重叠",
		"beat type":             "节拍类型",
		"relationship":          "关系图",
		"reader knowledge":      "读者知识",
		"meta-belief":           "元信念",
		"somatic markers":       "躯体标记",
		"stale detail":          "细节过期",
		"segment continuity":    "分段衔接",
		"mono-no-aware":         "物哀",
		"dramatic irony":        "戏剧反讽",
		"causal chain":          "因果链",
		"near miss":             "错位美学",
		"near_miss":             "错位美学",
		"echo structure":        "回响结构",
		"echo_structure":        "回响结构",
	}
	msgLower := strings.ToLower(msg)
	for prefix, label := range prefixes {
		if strings.HasPrefix(msgLower, prefix) {
			return label
		}
	}
	return ""
}

// ── buildRetryFeedback helpers ──

// countTotalIssues counts violations + warnings across all failed validations.
func countTotalIssues(failures []quality.ValidationOutput) int {
	total := 0
	for _, f := range failures {
		if f.Details == nil {
			total++
			continue
		}
		counted := false
		if violations, ok := f.Details["violations"].([]string); ok {
			total += len(violations)
			counted = true
		}
		if warnings, ok := f.Details["warnings"].([]string); ok {
			total += len(warnings)
			counted = true
		}
		if issues, ok := f.Details["issues"].([]string); ok {
			total += len(issues)
			counted = true
		}
		if !counted {
			total++ // at least one issue (the failure itself)
		}
	}
	return total
}

// findHighestSeverity returns the maximum severity among failed validations.
func findHighestSeverity(failures []quality.ValidationOutput) quality.ValidationSeverity {
	highest := quality.Info
	for _, f := range failures {
		if f.Severity > highest {
			highest = f.Severity
		}
	}
	return highest
}

// severityLabelCN returns a Chinese label for the severity level.
func severityLabelCN(s quality.ValidationSeverity) string {
	switch s {
	case quality.Info:
		return "信息"
	case quality.Warn:
		return "警告"
	case quality.Error:
		return "错误"
	case quality.Critical:
		return "严重"
	default:
		return "未知"
	}
}

// collectChapters extracts unique chapter numbers from all failures.
func collectChapters(failures []quality.ValidationOutput) []int {
	seen := make(map[int]bool)
	var chapters []int
	for _, f := range failures {
		if f.Details == nil {
			continue
		}
		var ch int
		switch v := f.Details["chapter"].(type) {
		case int:
			ch = v
		case float64:
			ch = int(v)
		default:
			continue
		}
		if ch > 0 && !seen[ch] {
			seen[ch] = true
			chapters = append(chapters, ch)
		}
	}
	// Sort ascending
	for i := 0; i < len(chapters); i++ {
		for j := i + 1; j < len(chapters); j++ {
			if chapters[i] > chapters[j] {
				chapters[i], chapters[j] = chapters[j], chapters[i]
			}
		}
	}
	return chapters
}

// collectSpecifics gathers concrete rewrite instructions for a single failed
// validation. It builds one instruction per violation/warning/issue using
// buildRewriteInstruction for maximum specificity.
func collectSpecifics(f quality.ValidationOutput) []string {
	if f.Details == nil {
		return nil
	}

	var specifics []string

	// Check for pre-computed rewrite_suggestions (from epistemic validator)
	if suggestions, ok := f.Details["rewrite_suggestions"].([]string); ok {
		for _, s := range suggestions {
			if s != "" {
				specifics = append(specifics, s)
			}
		}
	}

	// For each violation, compose a specific instruction
	if violations, ok := f.Details["violations"].([]string); ok {
		for _, v := range violations {
			instruction := buildRewriteInstruction(f.Details, v)
			if instruction != "" {
				specifics = append(specifics, instruction)
			}
		}
	}

	// For each warning, compose a specific instruction
	if warnings, ok := f.Details["warnings"].([]string); ok {
		for _, w := range warnings {
			instruction := buildRewriteInstruction(f.Details, w)
			if instruction != "" {
				specifics = append(specifics, instruction)
			}
		}
	}

	// For generic issues list (used by structural/character/continuity validators)
	if issues, ok := f.Details["issues"].([]string); ok {
		// Only add if no rewrite_suggestions were already added from violations/warnings
		hasRewriteSuggestions := false
		if _, ok := f.Details["rewrite_suggestions"]; ok {
			hasRewriteSuggestions = true
		}
		if !hasRewriteSuggestions {
			for _, issue := range issues {
				instruction := buildRewriteInstruction(f.Details, issue)
				if instruction != "" {
					specifics = append(specifics, instruction)
				}
			}
		}
	}

	// Append contract violation feedback when contract rules are attached
	if contractFB := BuildContractViolationFeedback(f); contractFB != "" {
		specifics = append(specifics, contractFB)
	}

	return specifics
}
