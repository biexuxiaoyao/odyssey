package noveldomain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/domain/novel/adapter"
	"github.com/odyssey-ai/odyssey/internal/quality"
)

// P3GateConfig controls optional release-gate enforcement for LLM reader-panel signals.
// The zero value is backward-compatible: reader signals are reported but never block.
type P3GateConfig struct {
	ReaderRiskThreshold string
	MaxReaderDebt       int
	EnableReaderGate    bool
}

func normalizeReaderRiskThreshold(threshold string) string {
	threshold = strings.ToLower(strings.TrimSpace(threshold))
	if threshold == "" {
		return "high"
	}
	return threshold
}

func readerRiskRank(risk string) int {
	switch strings.ToLower(strings.TrimSpace(risk)) {
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

func readerRiskAtLeast(risk, threshold string) bool {
	return readerRiskRank(risk) >= readerRiskRank(normalizeReaderRiskThreshold(threshold))
}

// ═══════════════════════════════════════════════════════════════
// 1. structuralComplianceValidator
//
// Checks chapter output against StoryContract:
//   - MustHitBeats all present (via keyDetailCoverage)
//   - ForbiddenMoves absent
//   - Chapter goal (EmotionalTarget) met
// ═══════════════════════════════════════════════════════════════

type structuralComplianceValidator struct{ p *Plugin }

func (v *structuralComplianceValidator) Name() string { return "structural_compliance" }

func (v *structuralComplianceValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum
	if n <= 0 || n > len(v.p.chaptersDef) {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter definition available", Severity: quality.Info,
		}, nil
	}

	ch := v.p.chaptersDef[n-1]
	contract := BuildStoryContract(ch)

	var issues []string
	score := 100.0

	// ── Chapter identity / heading coherence ──
	// Fail fast when the body advertises itself as another chapter or title.
	if mismatch := detectChapterIdentityMismatch(text, ch, v.p.chaptersDef); mismatch != "" {
		score -= 80
		issues = append(issues, mismatch)
	}

	// ── MustHitBeats ──
	if len(contract.MustHitBeats) > 0 {
		coverage := keyDetailCoverage(text, contract.MustHitBeats)
		covered := countCoveredDetails(text, contract.MustHitBeats)
		if coverage < 0.6 {
			score -= 40
			issues = append(issues, fmt.Sprintf(
				"MustHitBeats coverage %.0f%% below 60%% (%d/%d beats found)",
				coverage*100, covered, len(contract.MustHitBeats)))
		} else if coverage < 0.8 {
			score -= 15
			issues = append(issues, fmt.Sprintf(
				"MustHitBeats coverage %.0f%% below 80%% (%d/%d beats found)",
				coverage*100, covered, len(contract.MustHitBeats)))
		}
	}

	// ── ForbiddenMoves ──
	for _, forbidden := range contract.ForbiddenMoves {
		keyword := extractKeyword(forbidden)
		if keyword != "" && strings.Contains(text, keyword) {
			score -= 25
			issues = append(issues, fmt.Sprintf("forbidden move detected: %q", forbidden))
		}
	}

	// ── Chapter goal ──
	if contract.ChapterGoal != "" {
		if !goalPresenceCheck(text, contract.ChapterGoal) {
			score -= 20
			issues = append(issues, fmt.Sprintf("chapter goal may not be met: %s", contract.ChapterGoal))
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":         n,
		"must_hit_beats":  contract.MustHitBeats,
		"forbidden_moves": contract.ForbiddenMoves,
		"chapter_goal":    contract.ChapterGoal,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 40 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	// A3: record covered KeyDetails for cross-chapter tracking
	if v.p.keyDetailTracker != nil {
		for _, detail := range contract.MustHitBeats {
			if keyDetailPresent(text, detail) {
				v.p.keyDetailTracker.Record(detail, n)
			}
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   1.0,
		Message:  fmt.Sprintf("structural compliance: ch%02d — %d issues", n, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

func detectChapterIdentityMismatch(text string, ch ChapterDef, defs []ChapterDef) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ""
	}

	lines := strings.Split(trimmed, "\n")
	header := strings.TrimSpace(lines[0])
	if strings.HasPrefix(header, "#") {
		header = strings.TrimSpace(strings.TrimLeft(header, "#"))
	}

	if header == "" {
		return ""
	}

	expectedNum := fmt.Sprintf("第%d章", ch.Number)
	expectedTitle := ch.Title

	// If a chapter-style heading is present, it must match the current chapter.
	if strings.Contains(header, "第") && strings.Contains(header, "章") {
		if !strings.Contains(header, expectedNum) {
			return fmt.Sprintf("chapter identity mismatch: heading %q does not match expected %s", header, expectedNum)
		}
		if expectedTitle != "" && !strings.Contains(header, expectedTitle) {
			return fmt.Sprintf("chapter identity mismatch: heading %q does not contain expected title %q", header, expectedTitle)
		}
	}

	// Strong drift signal: the current title is absent while the immediate next
	// chapter title is explicitly present in the heading/body lead.
	if expectedTitle != "" && !strings.Contains(trimmed, expectedTitle) {
		next, ok := chapterDefOrAllChapters(defs, ch.Number+1)
		if ok && next.Title != "" && strings.Contains(trimmed, next.Title) {
			return fmt.Sprintf("chapter identity drift: expected title %q missing while next chapter title %q is present", expectedTitle, next.Title)
		}
	}

	return ""
}

// goalPresenceCheck does a lightweight keyword-based check that the chapter
// emotional target is reflected in the generated text.
func goalPresenceCheck(text, goal string) bool {
	keywords := extractGoalKeywords(goal)
	if len(keywords) == 0 {
		return true
	}
	matched := 0
	for _, kw := range keywords {
		if strings.Contains(text, kw) {
			matched++
		}
	}
	return float64(matched)/float64(len(keywords)) >= 0.3
}

// extractGoalKeywords splits a goal description into keyword chunks.
func extractGoalKeywords(goal string) []string {
	parts := strings.FieldsFunc(goal, func(r rune) bool {
		return r == '，' || r == '。' || r == '、' || r == ' ' || r == '：'
	})
	var result []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		runes := []rune(p)
		if len(runes) >= 2 {
			result = append(result, p)
		}
	}
	return result
}

// ═══════════════════════════════════════════════════════════════
// 2. characterConsistencyValidator
//
// Checks POV character voice/behavior matches seeder-defined
// character traits via:
//   - Character beliefs from seedCharacterMap
//   - Known facts alignment
//   - Open plot thread status consistency
// ═══════════════════════════════════════════════════════════════

type characterConsistencyValidator struct{ p *Plugin }

func (v *characterConsistencyValidator) Name() string { return "character_consistency" }

func (v *characterConsistencyValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum
	if n <= 0 || n > len(v.p.chaptersDef) {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter definition for character consistency", Severity: quality.Info,
		}, nil
	}

	ch := v.p.chaptersDef[n-1]
	povNames := povNamesForChapter(ch)

	charMap := seedCharacterMap()

	var issues []string
	score := 100.0

	for _, povName := range povNames {
		character, ok := charMap[povName]
		if !ok {
			issues = append(issues, fmt.Sprintf("POV character %q not found in seeder", povName))
			score -= 20
			continue
		}

		// Check beliefs consistency: for each strong belief (strength >= 0.85),
		// verify the text doesn't show behavior contradicting it.
		for _, belief := range character.Beliefs {
			if belief.Strength < 0.85 {
				continue
			}
			if contradiction := beliefContradiction(text, belief.Statement, povName); contradiction != "" {
				score -= 15
				issues = append(issues, fmt.Sprintf("%s: belief contradiction — %q vs text: %s",
					povName, belief.Statement, contradiction))
			}
		}

		// Check voice: POV character's known facts should not appear as
		// first-time revelations in their POV chapter (they already know them).
		// Instead, check that the character isn't written out-of-character
		// by checking role-appropriate behavior markers.
		voiceIssue := checkCharacterVoice(text, character)
		if voiceIssue != "" {
			score -= 10
			issues = append(issues, fmt.Sprintf("%s: voice inconsistency — %s", povName, voiceIssue))
		}
	}

	// Check open plot threads for this chapter
	threads := openPlotThreadsForChapter(n)
	for _, thread := range threads {
		// Verify active threads are referenced in text
		if thread.Status == "active" || thread.Status == "progressed" {
			if !threadReferenced(text, thread) {
				score -= 5
				issues = append(issues, fmt.Sprintf("active plot thread %q not referenced in ch%02d text",
					thread.Title, n))
			}
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter": n,
		"pov":     povNames,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 50 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   1.0,
		Message:  fmt.Sprintf("character consistency: ch%02d — %d issues", n, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// beliefContradiction checks if the text contains behavior contradicting a
// character's core belief. Returns a description of the contradiction, or "".
func beliefContradiction(text, belief, charName string) string {
	cMap := map[string]map[string]string{
		"江辞": {
			"我会拖慢她":       "追她",
			"她好了就不需要我了":   "表白",
			"我是一个病人，不配拥有": "主动争取",
		},
		"宋晚": {
			"人走了就不要追": "追上去",
			"我不需要别人":  "主动靠近",
		},
		"苏念北": {
			"江辞的决定是错的但我尊重他": "拆穿江辞",
		},
	}
	if charPatterns, ok := cMap[charName]; ok {
		for beliefPat, contraWord := range charPatterns {
			if strings.Contains(belief, beliefPat) && strings.Contains(text, contraWord) {
				return fmt.Sprintf("found %q in text while character believes %q", contraWord, beliefPat)
			}
		}
	}
	return ""
}

// checkCharacterVoice checks if the POV character's voice matches their role.
func checkCharacterVoice(text string, c Character) string {
	rolePatterns := map[string][]string{
		"女主角":          {},
		"男主角":          {},
		"江辞发小，真相传递者":   {},
		"江辞的母亲，沉默的照料者": {},
		"宋晚母亲":         {},
		"宋晚父亲，中药医师":    {},
		"宋晚大学男友，篮球队":   {},
		"宋晚前夫，条件合适的人":  {},
		"江辞大学室友":       {},
		"急诊室护士，江辞初中同学": {},
	}
	_ = rolePatterns // reserved for future voice pattern matching

	// Check for specific voice inconsistencies per character
	switch c.Name {
	case "江辞":
		// 江辞 should not use overly direct/assertive language
		assertivePatterns := []string{"我爱你", "我喜欢你", "和我在一起"}
		for _, p := range assertivePatterns {
			if strings.Contains(text, p) {
				return fmt.Sprintf("江辞 using direct emotional expression %q violates his withdrawn character", p)
			}
		}
	case "宋晚":
		// 宋晚 should not be emotionally needy in narration
		needyPatterns := []string{"为什么不理我", "我需要你", "请不要走"}
		for _, p := range needyPatterns {
			if strings.Contains(text, p) {
				return fmt.Sprintf("宋晚 using needy language %q contradicts her independence", p)
			}
		}
	}
	return ""
}

// threadReferenced checks if a plot thread's title or key terms appear in text.
func threadReferenced(text string, thread PlotThread) bool {
	title := thread.Title
	if strings.Contains(text, title) {
		return true
	}
	// Check description keywords (first 2 Chinese characters minimum)
	descRunes := []rune(thread.Description)
	for i := 0; i < len(descRunes)-2; i++ {
		chunk := string(descRunes[i : i+2])
		if !isFuncWord(chunk) && strings.Contains(text, chunk) {
			return true
		}
	}
	return false
}

func isFuncWord(s string) bool {
	return len([]rune(s)) < 2
}

// povNamesForChapter extracts POV character names from a ChapterDef.
func povNamesForChapter(ch ChapterDef) []string {
	if strings.Contains(ch.POV, "+") {
		parts := strings.Split(ch.POV, "+")
		var names []string
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				names = append(names, p)
			}
		}
		return names
	}
	if ch.POV != "" {
		return []string{ch.POV}
	}
	return nil
}

// ═══════════════════════════════════════════════════════════════
// 3. continuityValidator
//
// Checks chapter N's starting state matches chapter N-1's ending state:
//   - Time progression between TimeLabel fields
//   - Location consistency via keyword bridging
//   - Character mood evolution
//
// Skips ch01 (no prior chapter).
// ═══════════════════════════════════════════════════════════════

type continuityValidator struct{ p *Plugin }

func (v *continuityValidator) Name() string { return "continuity" }

func (v *continuityValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	n := v.p.chapterNum
	if n <= 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "chapter number not set", Severity: quality.Info,
		}, nil
	}

	// Skip ch01 — no prior chapter to check against
	if n == 1 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "ch01: no prior chapter — continuity check skipped", Severity: quality.Info,
		}, nil
	}

	if n > len(v.p.chaptersDef) {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter definition available", Severity: quality.Info,
		}, nil
	}

	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	currentCh := v.p.chaptersDef[n-1]
	prevCh := v.p.chaptersDef[n-2]

	var issues []string
	score := 100.0

	// ── Time continuity ──
	if currentCh.TimeLabel != "" && prevCh.TimeLabel != "" {
		if !timeLabelsConsistent(prevCh.TimeLabel, currentCh.TimeLabel) {
			score -= 15
			issues = append(issues, fmt.Sprintf(
				"time discontinuity: ch%02d %q → ch%02d %q",
				n-1, prevCh.TimeLabel, n, currentCh.TimeLabel))
		}
	}

	// ── Character mood continuity ──
	prevChars := make(map[string]string) // name → state
	for _, cc := range prevCh.Characters {
		prevChars[cc.Name] = cc.State
	}
	for _, cc := range currentCh.Characters {
		if prevState, existed := prevChars[cc.Name]; existed {
			if !moodEvolvesContinuously(prevState, cc.State) {
				score -= 10
				issues = append(issues, fmt.Sprintf(
					"abrupt mood change for %q: ch%02d %q → ch%02d %q",
					cc.Name, n-1, prevState, n, cc.State))
			}
		}
	}

	// ── Previous chapter text bridging ──
	// Check that the last paragraph of previous chapter and first paragraph
	// of current chapter share some continuity terms.
	prevIdx := n - 2
	if prevIdx < len(v.p.chapters) && v.p.chapters[prevIdx] != "" {
		prevText := v.p.chapters[prevIdx]
		prevEnding := lastNRunes(prevText, 100)
		currentOpening := firstNRunes(text, 100)
		if !hasSharedTerms(prevEnding, currentOpening) {
			score -= 10
			issues = append(issues, fmt.Sprintf(
				"weak bridging between ch%02d ending and ch%02d opening", n-1, n))
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":         n,
		"prev_time_label": prevCh.TimeLabel,
		"curr_time_label": currentCh.TimeLabel,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 50 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   1.0,
		Message:  fmt.Sprintf("continuity: ch%02d — %d issues", n, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// timeLabelsConsistent checks that two chapter time labels form a reasonable
// progression (not going backward in time, not skipping unreasonably).
func timeLabelsConsistent(prev, current string) bool {
	// Simple heuristic: if both contain year references, check they progress forward
	prevLower := strings.ToLower(prev)
	currLower := strings.ToLower(current)

	// Check for grade/semester progression
	gradeTerms := map[string]int{
		"初一": 1, "初二": 2, "初三": 3,
		"高一": 4, "高二": 5, "高三": 6,
		"大一": 7, "大二": 8, "大三": 9, "大四": 10,
	}
	prevGrade := -1
	currGrade := -1
	for term, val := range gradeTerms {
		if strings.Contains(prevLower, term) {
			prevGrade = val
		}
		if strings.Contains(currLower, term) {
			currGrade = val
		}
	}
	if prevGrade >= 0 && currGrade >= 0 && currGrade < prevGrade {
		return false // going backward in grade
	}

	// Check season progression
	seasons := []string{"春", "夏", "秋", "冬"}
	prevSeason := -1
	currSeason := -1
	for i, s := range seasons {
		if strings.Contains(prevLower, s) {
			prevSeason = i
		}
		if strings.Contains(currLower, s) {
			currSeason = i
		}
	}
	// Allow same season (same year context) or next season
	if prevSeason >= 0 && currSeason >= 0 {
		diff := currSeason - prevSeason
		if diff < 0 {
			diff += 4
		}
		if diff > 3 {
			return false // skip more than 3 seasons without explanation
		}
	}

	return true
}

// moodEvolvesContinuously checks that character state changes between chapters
// are not abrupt without cause.
func moodEvolvesContinuously(prevState, currState string) bool {
	// If states are identical or one contains the other, they're continuous
	if prevState == currState {
		return true
	}
	if strings.Contains(prevState, currState) || strings.Contains(currState, prevState) {
		return true
	}
	// Allow reasonable evolution — states that share at least one keyword
	prevParts := strings.FieldsFunc(prevState, func(r rune) bool {
		return r == '，' || r == '、' || r == ' '
	})
	currParts := strings.FieldsFunc(currState, func(r rune) bool {
		return r == '，' || r == '、' || r == ' '
	})
	for _, pp := range prevParts {
		for _, cp := range currParts {
			if strings.Contains(pp, cp) || strings.Contains(cp, pp) {
				return true
			}
		}
	}
	return false
}

// lastNRunes returns the last n runes of text.
func lastNRunes(text string, n int) string {
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	return string(runes[len(runes)-n:])
}

// firstNRunes returns the first n runes of text.
func firstNRunes(text string, n int) string {
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	return string(runes[:n])
}

// hasSharedTerms checks if two text fragments share meaningful content terms.
func hasSharedTerms(a, b string) bool {
	// Extract 2-rune chunks from a and check presence in b
	aRunes := []rune(a)
	matched := 0
	for i := 0; i < len(aRunes)-1; i++ {
		chunk := string(aRunes[i : i+2])
		if !isFuncChunk(chunk) && strings.Contains(b, chunk) {
			matched++
			if matched >= 2 {
				return true
			}
		}
	}
	return false
}

// isFuncChunk checks if a 2-rune chunk is functional/marker only.
func isFuncChunk(s string) bool {
	if len([]rune(s)) < 2 {
		return true
	}
	// Filter pure function word pairs
	funcPairs := map[string]bool{
		"的是": true, "了的": true, "在的": true, "是在": true,
		"和了": true, "但与": true, "就也": true, "都还": true,
	}
	return funcPairs[s]
}

// ═══════════════════════════════════════════════════════════════
// 4. sensorialConsistencyValidator
//
// Tracks 药味 (scent) mentions across chapter text:
//   - Counts scent-related term density
//   - Compares against expected ScentLevel from chapter definition
//   - Warns when scent references contradict the 药味曲线
// ═══════════════════════════════════════════════════════════════

type sensorialConsistencyValidator struct{ p *Plugin }

func (v *sensorialConsistencyValidator) Name() string { return "sensorial_consistency" }

func (v *sensorialConsistencyValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum
	if n <= 0 || n > len(v.p.chaptersDef) {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter definition for sensorial check", Severity: quality.Info,
		}, nil
	}

	expectedScent := v.p.chaptersDef[n-1].ScentLevel

	// Count scent mentions
	scentCount := countScentMentions(text)
	textLen := float64(len([]rune(text)))
	if textLen == 0 {
		textLen = 1
	}
	scentDensity := float64(scentCount) * 1000.0 / textLen // mentions per 1000 chars

	// Expected density range based on ScentLevel
	expectedMin := expectedScent * 0.3
	expectedMax := expectedScent * 5.0
	if expectedMin < 0.1 {
		expectedMin = 0.1
	}
	if expectedMax < 0.5 {
		expectedMax = 0.5
	}

	var issues []string
	score := 100.0

	// Check scent density alignment
	if scentDensity < expectedMin {
		score -= 20
		issues = append(issues, fmt.Sprintf(
			"scent density %.2f below expected min %.2f (expected ScentLevel=%.2f, mentions=%d)",
			scentDensity, expectedMin, expectedScent, scentCount))
	} else if scentDensity > expectedMax {
		score -= 15
		issues = append(issues, fmt.Sprintf(
			"scent density %.2f above expected max %.2f (expected ScentLevel=%.2f, mentions=%d)",
			scentDensity, expectedMax, expectedScent, scentCount))
	}

	// Check for scent contradiction patterns
	contradictions := checkScentContradictions(text, expectedScent)
	for _, c := range contradictions {
		score -= 10
		issues = append(issues, c)
	}

	// Check 药味 curve alignment against narrative goal
	goalIssue := checkScentCurveAlignment(n, scentDensity, expectedScent)
	if goalIssue != "" {
		score -= 10
		issues = append(issues, goalIssue)
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":        n,
		"scent_mentions": scentCount,
		"scent_density":  fmt.Sprintf("%.2f/1000chars", scentDensity),
		"expected_level": expectedScent,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 50 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   1.0,
		Message:  fmt.Sprintf("sensorial consistency: ch%02d — %d scent mentions, density=%.2f", n, scentCount, scentDensity),
		Details:  details,
		Severity: severity,
	}, nil
}

// scentTerms returns all terms that indicate 药味 presence.
var scentTerms = []string{
	"药味", "中药", "药香", "药罐子", "煎药", "药方",
	"砂锅", "药盒", "药片", "药渣", "气味",
}

// countScentMentions counts occurrences of scent-related terms in text.
func countScentMentions(text string) int {
	count := 0
	for _, term := range scentTerms {
		count += strings.Count(text, term)
	}
	return count
}

// checkScentContradictions checks for patterns where scent references
// contradict the intended emotional distance.
func checkScentContradictions(text string, expectedScent float64) []string {
	var issues []string

	// High scent level expected but text contains "药味消失" or similar
	if expectedScent >= 0.8 {
		diminishingTerms := []string{"药味淡了", "药味消失", "没有药味", "不再有药味", "药味散了"}
		for _, dt := range diminishingTerms {
			if strings.Contains(text, dt) {
				issues = append(issues, fmt.Sprintf(
					"scent contradiction: expected ScentLevel=%.2f but found %q", expectedScent, dt))
			}
		}
	}

	// Low scent level expected but text contains strong scent language
	if expectedScent <= 0.3 {
		strongTerms := []string{"药味很重", "药味浓烈", "浓烈的药味", "刺鼻的药味", "满屋药味"}
		for _, st := range strongTerms {
			if strings.Contains(text, st) {
				issues = append(issues, fmt.Sprintf(
					"scent contradiction: expected ScentLevel=%.2f but found %q", expectedScent, st))
			}
		}
	}

	return issues
}

// checkScentCurveAlignment verifies the chapter's scent density aligns with
// the 药味曲线 narrative goal trajectory.
func checkScentCurveAlignment(chapterNum int, density, expectedScent float64) string {
	goals := NarrativeGoals()
	for _, goal := range goals {
		if chapterNum < goal.TargetWindowStart || chapterNum > goal.TargetWindowEnd {
			continue
		}
		// For goals in this chapter's window, scent should be tracking
		if expectedScent >= 0.8 && density < 0.1 {
			return fmt.Sprintf("narrative goal %q expects high scent (ScentLevel=%.2f) but density=%.2f",
				goal.Title, expectedScent, density)
		}
		if expectedScent <= 0.2 && density > 1.0 {
			return fmt.Sprintf("narrative goal %q expects low scent (ScentLevel=%.2f) but density=%.2f",
				goal.Title, expectedScent, density)
		}
	}
	return ""
}

// ═══════════════════════════════════════════════════════════════
// 5. worldRulesComplianceValidator
//
// Calls scripts/world_rules_check.py via uv subprocess to validate
// chapter text against world rules. Gracefully degrades when
// World Engine is not available.
// ═══════════════════════════════════════════════════════════════

type worldRulesComplianceValidator struct{ p *Plugin }

func (v *worldRulesComplianceValidator) Name() string { return "world_rules_compliance" }

func (v *worldRulesComplianceValidator) Validate(ctx context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum

	// Graceful degradation: if World Engine is not configured, run an
	// inline rules check and return a pass with caveat.
	if v.p.worldEngineDB == "" || v.p.worldEngineProject == "" {
		return v.inlineWorldRulesCheck(ctx, text, n)
	}

	// Run world_rules_check.py via uv subprocess.
	// --text-stdin pipes chapter text for chapter-level prose validation (validate_chapter).
	script := v.p.worldEngineProject + "/scripts/world_rules_check.py"
	cmd := exec.CommandContext(ctx, "uv", "run", "python", script,
		"--db", v.p.worldEngineDB,
		"--world", zhongyaoweiWorldID,
		"--chapter", fmt.Sprintf("%d", n),
		"--json",
		"--text-stdin",
	)
	v.p.configureWorldEngineCommand(cmd)

	// Pipe chapter text to stdin so validate_chapter() runs chapter-level prose checks
	cmd.Stdin = strings.NewReader(text)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		// Subprocess failed — degrade to inline check
		fmt.Printf("  ⚠ world_rules_check.py failed (ch%02d): %v — degrading to inline check\n", n, err)
		return v.inlineWorldRulesCheck(ctx, text, n)
	}

	var result struct {
		Chapter      int     `json:"chapter"`
		Passed       bool    `json:"passed"`
		OverallScore float64 `json:"overall_score"`
		EventCount   int     `json:"event_count"`
		Rules        []struct {
			RuleName   string `json:"rule_name"`
			Passed     bool   `json:"passed"`
			Active     bool   `json:"active"`
			Violations []struct {
				EventID    string `json:"event_id"`
				Severity   string `json:"severity"`
				Detail     string `json:"detail"`
				Suggestion string `json:"suggestion"`
			} `json:"violations"`
		} `json:"rules"`
		ChapterValidation *struct {
			Passed     bool    `json:"passed"`
			Score      float64 `json:"score"`
			Violations []struct {
				RuleID     string `json:"rule_id"`
				Severity   string `json:"severity"`
				Detail     string `json:"detail"`
				Suggestion string `json:"suggestion"`
			} `json:"violations"`
			TextLength int `json:"text_length"`
		} `json:"chapter_validation"`
	}

	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		fmt.Printf("  ⚠ world_rules_check.py JSON parse (ch%02d): %v — degrading to inline check\n", n, err)
		return v.inlineWorldRulesCheck(ctx, text, n)
	}

	// Convert 0-1 overall_score to 0-100 scale
	score := result.OverallScore * 100
	if score > 100 {
		score = 100
	}

	var issues []string

	// Collect event-level rule violations
	for _, rule := range result.Rules {
		for _, v := range rule.Violations {
			issues = append(issues, fmt.Sprintf("[%s/%s] %s (suggestion: %s)",
				v.Severity, rule.RuleName, v.Detail, v.Suggestion))
		}
	}

	// Collect chapter-level validation violations from --text-stdin
	passed := result.Passed
	if result.ChapterValidation != nil {
		for _, v := range result.ChapterValidation.Violations {
			issues = append(issues, fmt.Sprintf("[chapter/%s] %s: %s (suggestion: %s)",
				v.Severity, v.RuleID, v.Detail, v.Suggestion))
		}
		if !result.ChapterValidation.Passed {
			passed = false
		}
	}

	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":       n,
		"source":        "world_engine",
		"overall_score": result.OverallScore,
		"event_count":   result.EventCount,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}
	if result.ChapterValidation != nil {
		details["chapter_validation"] = map[string]interface{}{
			"passed":      result.ChapterValidation.Passed,
			"score":       result.ChapterValidation.Score,
			"text_length": result.ChapterValidation.TextLength,
			"violations":  len(result.ChapterValidation.Violations),
		}
	}

	severity := quality.Info
	if !passed {
		if score < 40 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   1.0,
		Message:  fmt.Sprintf("world rules compliance: ch%02d — %d issues", n, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// inlineWorldRulesCheck performs a lightweight inline check of world rules
// when the World Engine subprocess is not available (graceful degradation).
//
// GAP-001: Now calls 5 enhanced inline checkers (POV shift, forbidden knowledge,
// causal references, setting consistency, character personality alignment) instead
// of only checking NeverRevealFacts and omniscient markers.
func (v *worldRulesComplianceValidator) inlineWorldRulesCheck(ctx context.Context, text string, chapterNum int) (quality.ValidationOutput, error) {
	contract := BuildStoryContract(ChapterDef{Number: chapterNum})
	var issues []string
	score := 100.0

	// ── Chapter definition for context ──
	if chapterNum <= 0 || chapterNum > len(v.p.chaptersDef) {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter definition available", Severity: quality.Info,
		}, nil
	}
	ch := v.p.chaptersDef[chapterNum-1]
	povNames := povNamesForChapter(ch)
	povSet := make(map[string]bool, len(povNames))
	for _, name := range povNames {
		povSet[name] = true
	}

	// ── GAP-001 Check 1: POV Shift ──
	povIssues := checkPOVShift(text, povNames, povSet)
	for _, issue := range povIssues {
		score -= 15
		issues = append(issues, issue)
	}

	// ── GAP-001 + GAP-008 Check 2: Forbidden Knowledge (WE-first, seeder fallback) ──
	fkIssues := checkForbiddenKnowledge(ctx, v.p, text, contract, povNames)
	for _, issue := range fkIssues {
		score -= 25
		issues = append(issues, issue)
	}

	// ── GAP-001 Check 3: Causal References (+ temporal markers) ──
	crIssues := checkCausalReferences(text, chapterNum, v.p.chaptersDef)
	for _, issue := range crIssues {
		score -= 15
		issues = append(issues, issue)
	}

	// ── GAP-001 Check 4: Setting Consistency (+ contradictory detection) ──
	scIssues := checkSettingConsistency(text, chapterNum, v.p.chaptersDef)
	for _, issue := range scIssues {
		score -= 10
		issues = append(issues, issue)
	}

	// ── GAP-001 Check 5: Character Personality Alignment (+ trait-action verbs) ──
	paIssues := checkCharacterPersonalityAlignment(text)
	for _, issue := range paIssues {
		score -= 15
		issues = append(issues, issue)
	}

	// ── Omniscient narrator markers (supplementary check) ──
	omniscientMarkers := []string{
		"她永远不会知道", "他永远不会知道", "命运的安排",
		"多年以后", "如果当时她知道",
	}
	for _, marker := range omniscientMarkers {
		if strings.Contains(text, marker) {
			score -= 15
			issues = append(issues, fmt.Sprintf("omniscient narrator marker: %q (violates world rule: text is POV-bound)", marker))
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter": chapterNum,
		"source":  "inline_fallback",
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 40 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   1.0,
		Message:  fmt.Sprintf("world rules compliance (inline): ch%02d — %d issues", chapterNum, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ── Inline World Rule Check Helpers ──

// checkPOVShift detects when the narration shifts away from POV characters.
func checkPOVShift(text string, povNames []string, povSet map[string]bool) []string {
	if len(povNames) == 0 {
		return nil
	}
	var issues []string

	// Non-POV inner thought patterns (Tier 1: direct mental state markers)
	innerThoughtPatterns := []string{
		"她觉得", "他感到", "她感到", "他觉得",
		"心想", "心想道", "暗想", "思忖", "寻思",
		"心里想", "心中暗想", "内心", "心底",
	}

	// Tier 2: internal-state action verbs — suggest memory/planning/awareness
	// that only the POV character could narrate from within
	internalStateVerbs := []string{
		"她想起", "他想起", "她回忆", "他回忆",
		"她计划", "他计划", "她打算", "他打算",
		"她记得", "他记得", "她决定", "他决定",
		"她意识到", "他意识到", "她明白", "他明白",
		"她以为", "他以为", "她认为", "他认为",
		"她期待", "他期待", "她渴望", "他渴望",
		"她后悔", "他后悔", "她害怕", "他害怕",
	}

	allPatterns := append(innerThoughtPatterns, internalStateVerbs...)

	// For each match, check if the subject is a non-POV character
	for _, pat := range allPatterns {
		patIdx := runeIndex(text, pat)
		if patIdx < 0 {
			continue
		}
		// Extract preceding context (up to 15 runes before) to find the subject
		runes := []rune(text)
		start := patIdx - 15
		if start < 0 {
			start = 0
		}
		contextStr := string(runes[start:patIdx])

		// Check if any POV character name appears in the context
		subjectIsPOV := false
		for _, name := range povNames {
			if strings.Contains(contextStr, name) {
				subjectIsPOV = true
				break
			}
		}

		if !subjectIsPOV && len(contextStr) > 0 {
			// Also check if the context contains any known non-POV character name
			nonPOVName := findNonPOVName(contextStr, povSet)
			if nonPOVName != "" {
				issues = append(issues, fmt.Sprintf(
					"POV shift: internal state verb %q attributed to non-POV character %q",
					pat, nonPOVName))
			} else if !isSurfaceSafeDescriptor(contextStr) {
				issues = append(issues, fmt.Sprintf(
					"possible POV shift: %q found near non-POV subject context %q",
					pat, strings.TrimSpace(contextStr)))
			}
		}
	}
	return issues
}

// findNonPOVName checks if context contains any character name that is NOT in povSet.
func findNonPOVName(context string, povSet map[string]bool) string {
	knownNames := []string{"江辞", "宋晚", "苏念北", "沈医生", "林护士", "周老师", "陈老板"}
	for _, name := range knownNames {
		if strings.Contains(context, name) && !povSet[name] {
			return name
		}
	}
	return ""
}

// runeIndex returns the rune index of substr in s, or -1.
func runeIndex(s, substr string) int {
	byteIdx := strings.Index(s, substr)
	if byteIdx < 0 {
		return -1
	}
	return len([]rune(s[:byteIdx]))
}

// isSurfaceSafeDescriptor checks if the context surrounding an inner-thought
// pattern is actually a surface-safe observation description.
func isSurfaceSafeDescriptor(context string) bool {
	safeTerms := []string{
		"脸色", "眼神", "表情", "语气", "动作", "脚步",
		"声音", "手势", "姿态", "嘴唇", "眉头", "手指",
	}
	for _, term := range safeTerms {
		if strings.Contains(context, term) {
			return true
		}
	}
	return false
}

func byteToRuneIndex(text string, byteIndex int) int {
	if byteIndex <= 0 {
		return 0
	}
	if byteIndex >= len(text) {
		return len([]rune(text))
	}
	return len([]rune(text[:byteIndex]))
}

func runeContextWindow(text string, byteIndex, matchRuneLen, radius int) string {
	runes := []rune(text)
	matchStart := byteToRuneIndex(text, byteIndex)
	ctxStart := matchStart - radius
	if ctxStart < 0 {
		ctxStart = 0
	}
	ctxEnd := matchStart + matchRuneLen + radius
	if ctxEnd > len(runes) {
		ctxEnd = len(runes)
	}
	if ctxStart > ctxEnd {
		ctxStart = ctxEnd
	}
	return string(runes[ctxStart:ctxEnd])
}

// checkForbiddenKnowledge cross-references text against NeverRevealFacts and
// character knowledge boundaries.
//
// GAP-008: Tries World Engine first via queryForbiddenFacts for POV characters.
// Falls back to seedCharacterMap() only when WE is unavailable.
//
// GAP-001: Context window check — when a forbidden fact keyword is found,
// examines surrounding text (±60 chars) for clustered related knowledge that
// confirms the leak is semantic rather than coincidental.
func checkForbiddenKnowledge(ctx context.Context, p *Plugin, text string, contract StoryContract, povNames []string) []string {
	var issues []string

	// ── POV name → WE character ID mapping ──
	nameToWEID := map[string]string{
		"宋晚": "song_wan", "江辞": "jiang_ci", "苏念北": "su_nianbei",
	}

	// ── GAP-008: Try World Engine first ──
	weAvailable := p != nil && p.worldEngineDB != "" && p.worldEngineProject != ""
	var forbiddenFromWE []adapter.ForbiddenFact
	if weAvailable {
		var povIDs []string
		for _, name := range povNames {
			if id, ok := nameToWEID[name]; ok {
				povIDs = append(povIDs, id)
			}
		}
		if len(povIDs) > 0 {
			facts, err := p.queryForbiddenFacts(ctx, povIDs)
			if err == nil && len(facts) > 0 {
				forbiddenFromWE = facts
			}
		}
	}

	// ── Check NeverRevealFacts (globally forbidden) ──
	for _, fact := range contract.NeverRevealFacts {
		keywords := extractNeverRevealKeywords(fact)
		for _, kw := range keywords {
			idx := strings.Index(text, kw)
			if idx < 0 {
				continue
			}
			contextWindow := runeContextWindow(text, idx, len([]rune(kw)), 60)

			// Check if other forbidden keywords cluster in the same window
			clusterCount := countForbiddenCluster(contextWindow, contract.NeverRevealFacts, kw)
			if clusterCount > 0 {
				issues = append(issues, fmt.Sprintf(
					"never-reveal fact leak: keyword %q from %q (+%d related forbidden keywords in context window)",
					kw, fact, clusterCount))
			} else {
				issues = append(issues, fmt.Sprintf(
					"never-reveal fact leak: keyword %q from %q", kw, fact))
			}
			break
		}
	}

	// ── WE-based forbidden fact check (primary data source) ──
	if len(forbiddenFromWE) > 0 {
		povSet := make(map[string]bool, len(povNames))
		for _, name := range povNames {
			povSet[name] = true
		}
		for _, fb := range forbiddenFromWE {
			if !strings.Contains(text, fb.Statement) {
				continue
			}
			// Check context window for clustering
			clusterCount := countForbiddenFactCluster(text, fb.Statement, forbiddenFromWE)
			msg := fmt.Sprintf("%s's WE-forbidden fact %q appears in text (sensitivity=%s)",
				fb.ActorID, fb.Statement, fb.Sensitivity)
			if clusterCount > 0 {
				msg += fmt.Sprintf(" — %d related forbidden facts cluster nearby", clusterCount)
			}
			issues = append(issues, msg)
		}
		return issues
	}
	// ── Fallback: seedCharacterMap (when WE unavailable) ──
	// readerKnowledgeValidator and helper functions (extractSignificantKeywords,
	// findPOVContexts) are defined at package level below (lines 2842–2995).
	charMap := seedCharacterMap()
	for _, povName := range povNames {
		char, ok := charMap[povName]
		if !ok {
			continue
		}
		knownSet := make(map[string]bool)
		for _, kf := range char.KnownFacts {
			knownSet[kf] = true
		}
		for otherName, otherChar := range charMap {
			if otherName == povName {
				continue
			}
			for _, secret := range otherChar.Secrets {
				idx := strings.Index(text, secret)
				if idx < 0 || knownSet[secret] {
					continue
				}
				contextWindow := runeContextWindow(text, idx, len([]rune(secret)), 60)
				clusterCount := countSecretCluster(contextWindow, otherChar.Secrets, secret)
				if clusterCount > 0 {
					issues = append(issues, fmt.Sprintf(
						"%s appears to know %s's secret %q (+%d related secrets in context window) without documented exposure",
						povName, otherName, secret, clusterCount))
				} else {
					issues = append(issues, fmt.Sprintf(
						"%s appears to know %s's secret %q without documented exposure",
						povName, otherName, secret))
				}
			}
		}
	}
	return issues
}

// countForbiddenCluster counts how many OTHER NeverRevealFact keywords appear
// in the context window around a matched keyword.
func countForbiddenCluster(contextWindow string, allFacts []string, excludeKeyword string) int {
	count := 0
	for _, fact := range allFacts {
		keywords := extractNeverRevealKeywords(fact)
		for _, kw := range keywords {
			if kw != excludeKeyword && strings.Contains(contextWindow, kw) {
				count++
				break // count each fact only once
			}
		}
	}
	return count
}

// countForbiddenFactCluster counts other ForbiddenFact statements clustered
// near a matched statement in text.
func countForbiddenFactCluster(text, matchedStmt string, allFacts []adapter.ForbiddenFact) int {
	idx := strings.Index(text, matchedStmt)
	if idx < 0 {
		return 0
	}
	contextWindow := runeContextWindow(text, idx, len([]rune(matchedStmt)), 60)
	count := 0
	for _, fb := range allFacts {
		if fb.Statement != matchedStmt && strings.Contains(contextWindow, fb.Statement) {
			count++
		}
	}
	return count
}

// countSecretCluster counts other secrets from the same character clustered
// near a matched secret in a context window.
func countSecretCluster(contextWindow string, allSecrets []string, excludeSecret string) int {
	count := 0
	for _, s := range allSecrets {
		if s != excludeSecret && strings.Contains(contextWindow, s) {
			count++
		}
	}
	return count
}

// checkCausalReferences verifies that the chapter text references key details
// that build upon prior chapter events (basic causal chain check).
//
// GAP-001: Also checks for temporal markers that should reference prior events
// ("正如之前", "和上次一样", "意料之中"). If these appear without a nearby prior
// event reference, flags them as dangling causal references.
//
// chapterDefs is the chapter definition slice to use (typically p.chaptersDef,
// falling back to AllChapters when empty). This parameter avoids a direct
// AllChapters dependency.
func checkCausalReferences(text string, chapterNum int, chapterDefs []ChapterDef) []string {
	var issues []string
	ch, ok := chapterDefOrAllChapters(chapterDefs, chapterNum)
	if !ok {
		return nil
	}

	// Check MustHitBeats / KeyDetails coverage
	covered := countCoveredDetails(text, ch.KeyDetails)
	if len(ch.KeyDetails) > 0 {
		coverage := float64(covered) / float64(len(ch.KeyDetails))
		if coverage < 0.5 {
			issues = append(issues, fmt.Sprintf(
				"KeyDetails coverage %.0f%% below 50%% (%d/%d details referenced in text)",
				coverage*100, covered, len(ch.KeyDetails)))
		}
	}

	// Check that open plot threads from prior chapters are referenced
	var priorEventTerms []string
	if chapterNum > 1 {
		prevThreads := openPlotThreadsForChapter(chapterNum - 1)
		for _, thread := range prevThreads {
			if thread.Status == "active" || thread.Status == "progressed" {
				if !threadReferenced(text, thread) {
					issues = append(issues, fmt.Sprintf(
						"active plot thread %q from prior chapter not causally connected in ch%02d text",
						thread.Title, chapterNum))
				}
			}
			// Collect thread titles and description terms as known prior event references
			priorEventTerms = append(priorEventTerms, thread.Title)
			descRunes := []rune(thread.Description)
			for i := 0; i < len(descRunes)-2; i++ {
				chunk := string(descRunes[i : i+2])
				if !isFuncWord(chunk) {
					priorEventTerms = append(priorEventTerms, chunk)
				}
			}
		}
		// Also collect prior chapter KeyDetails as known prior events
		defs := chapterDefsOrAllChapters(chapterDefs)
		if chapterNum-2 >= 0 && chapterNum-2 < len(defs) {
			for _, kd := range defs[chapterNum-2].KeyDetails {
				priorEventTerms = append(priorEventTerms, kd)
			}
		}
	}

	// GAP-001: Temporal marker check
	// Markers that imply a prior event — must have a nearby reference in text
	temporalMarkers := []string{
		"正如之前", "正如上次", "和上次一样", "意料之中",
		"果然如此", "如他所料", "如她所料", "一如既往",
		"和往常一样", "不出所料", "还记得上次",
	}

	for _, marker := range temporalMarkers {
		markerIdx := strings.Index(text, marker)
		if markerIdx < 0 {
			continue
		}
		// ch01 has no prior events — any temporal marker is suspect
		if chapterNum == 1 {
			issues = append(issues, fmt.Sprintf(
				"ch01 contains temporal marker %q implying prior events, but there is no prior chapter", marker))
			continue
		}
		contextWindow := runeContextWindow(text, markerIdx, len([]rune(marker)), 80)

		hasPriorRef := false
		for _, term := range priorEventTerms {
			if strings.Contains(contextWindow, term) {
				hasPriorRef = true
				break
			}
		}
		if !hasPriorRef {
			issues = append(issues, fmt.Sprintf(
				"temporal marker %q implies prior event but no prior event reference found in ±80 char context window", marker))
		}
	}
	return issues
}

// checkSettingConsistency compares settings in chapter text against chapter
// definitions and flags contradictions.
func checkSettingConsistency(text string, chapterNum int, chaptersDef []ChapterDef) []string {
	var issues []string
	if chapterNum <= 0 || chapterNum > len(chaptersDef) {
		return nil
	}
	ch := chaptersDef[chapterNum-1]

	// Check time label presence
	if ch.TimeLabel != "" {
		timeTerms := strings.FieldsFunc(ch.TimeLabel, func(r rune) bool {
			return r == '，' || r == ' ' || r == '年' || r == '秋' || r == '春' || r == '夏' || r == '冬'
		})
		for _, term := range timeTerms {
			term = strings.TrimSpace(term)
			if len([]rune(term)) >= 2 && !strings.Contains(text, term) {
				// Only flag if the time label is specific enough to matter
				if len([]rune(term)) >= 3 {
					issues = append(issues, fmt.Sprintf(
						"time setting %q (from TimeLabel %q) not referenced in chapter text",
						term, ch.TimeLabel))
				}
				break
			}
		}
	}

	// Check that character states from chapter definition are reflected
	for _, cc := range ch.Characters {
		if cc.State != "" {
			stateParts := strings.FieldsFunc(cc.State, func(r rune) bool {
				return r == '，' || r == '、' || r == ' '
			})
			matched := 0
			for _, part := range stateParts {
				if len([]rune(part)) >= 2 && strings.Contains(text, part) {
					matched++
				}
			}
			if matched == 0 && len(stateParts) > 0 {
				issues = append(issues, fmt.Sprintf(
					"character %s state %q not reflected in chapter text",
					cc.Name, cc.State))
			}
		}
	}

	// ── GAP-001: Contradictory setting detection ──

	// Temperature contradictions: hot/cold in same scene without transition
	tempPairs := [][2]string{
		{"寒冷", "炎热"}, {"冰冷", "酷热"}, {"冷得", "热得"},
		{"寒气", "热浪"}, {"凛冽", "闷热"},
	}
	for _, pair := range tempPairs {
		idx1 := strings.Index(text, pair[0])
		idx2 := strings.Index(text, pair[1])
		if idx1 >= 0 && idx2 >= 0 && !hasNarrativeTransition(text, idx1, idx2) {
			issues = append(issues, fmt.Sprintf(
				"temperature contradiction: both %q and %q appear without narrative transition", pair[0], pair[1]))
		}
	}

	// Lighting/time-of-day contradictions
	lightPairs := [][2]string{
		{"清晨", "深夜"}, {"天亮", "天黑"}, {"黎明", "黄昏"},
		{"旭日", "夜幕"}, {"晨光", "月色"},
	}
	for _, pair := range lightPairs {
		idx1 := strings.Index(text, pair[0])
		idx2 := strings.Index(text, pair[1])
		if idx1 >= 0 && idx2 >= 0 && !hasNarrativeTransition(text, idx1, idx2) {
			issues = append(issues, fmt.Sprintf(
				"lighting/time contradiction: both %q and %q appear without narrative transition", pair[0], pair[1]))
		}
	}

	// Time-of-day progression: check for backward jumps
	timePhases := []string{"早上", "上午", "中午", "下午", "傍晚", "晚上", "夜里", "凌晨"}
	type timeHit struct {
		term string
		idx  int
		rank int
	}
	var timeHits []timeHit
	for rank, term := range timePhases {
		idx := strings.Index(text, term)
		if idx >= 0 {
			timeHits = append(timeHits, timeHit{term, idx, rank})
		}
	}
	for i := range timeHits {
		for j := i + 1; j < len(timeHits); j++ {
			if timeHits[j].idx > timeHits[i].idx && timeHits[j].rank < timeHits[i].rank {
				if !hasNarrativeTransition(text, timeHits[i].idx, timeHits[j].idx) {
					issues = append(issues, fmt.Sprintf(
						"time-of-day regression: %q → %q without narrative transition",
						timeHits[i].term, timeHits[j].term))
				}
			}
		}
	}

	return issues
}

// hasNarrativeTransition checks if a time/temperature transition phrase exists
// between two positions in text that would justify a setting change.
func hasNarrativeTransition(text string, pos1, pos2 int) bool {
	if pos1 > pos2 {
		pos1, pos2 = pos2, pos1
	}
	segment := text[pos1:pos2]
	transitionPhrases := []string{
		"过了一会儿", "不久之后", "时间过去", "到了", "转眼",
		"等到", "不知过了多久", "随后", "待", "时针",
		"夜色降临", "天色渐", "温度渐渐", "天亮了",
	}
	for _, phrase := range transitionPhrases {
		if strings.Contains(segment, phrase) {
			return true
		}
	}
	return false
}

// ── Character Trait Profiles (mirrors world-engine/fixtures/zhongyaowei/character_profiles.yaml) ──
// Data-driven trait definitions eliminate hardcoded switch statements.
// When character_profiles.yaml changes, update these profiles to match.

// traitVerbCategory groups action verbs that are inconsistent with a
// character's personality traits, paired with a human-readable description
// for violation messages.
type traitVerbCategory struct {
	CategoryDesc string   // e.g. "gentle/passive character using aggressive action"
	Verbs        []string // action verbs inconsistent with this character
}

// characterTraitProfile mirrors the personality_traits and core_beliefs
// from character_profiles.yaml for quality gate trait-action alignment checks.
type characterTraitProfile struct {
	NameCN            string              // Chinese character name
	ForbiddenPatterns []string            // text patterns contradicting character voice
	VerbCategories    []traitVerbCategory // action verb categories to check
}

var characterTraitProfiles = []characterTraitProfile{
	{
		NameCN: "江辞",
		// personality_traits: 沉默, 站在某样东西后面, '嗯'是最高频回应, 走路慢半步
		// core_beliefs: 我是负担, 保持距离是对别人好, 不表达就不会被拒绝
		ForbiddenPatterns: []string{"我爱你", "我喜欢你", "和我在一起"},
		VerbCategories: []traitVerbCategory{
			{CategoryDesc: "gentle/passive character using aggressive action", Verbs: []string{"打", "摔", "推搡", "怒吼", "砸", "踹"}},
			{CategoryDesc: "withdrawn character showing bold initiative", Verbs: []string{"勇敢面对", "毫不退缩", "挺身而出", "主动表白"}},
		},
	},
	{
		NameCN: "宋晚",
		// personality_traits: 安静、素净、不争不抢, 从不追问, 回头看一眼
		// core_beliefs: 人走了就不要追, 不期待就不会失望
		ForbiddenPatterns: []string{"为什么不理我", "我需要你", "请不要走"},
		VerbCategories: []traitVerbCategory{
			{CategoryDesc: "independent character showing emotional dependence", Verbs: []string{"依赖", "离不开", "不能没有", "求你"}},
			{CategoryDesc: "independent character using physical aggression", Verbs: []string{"打", "摔", "推搡", "扇", "踹"}},
		},
	},
	{
		NameCN: "苏念北",
		// personality_traits: 观察者, 什么都知道但从不主动说, 说一半留一半
		// core_beliefs: 有些事情不该由我说破, 旁观不代表不在乎
		VerbCategories: []traitVerbCategory{
			{CategoryDesc: "boundary-respecting observer using direct intervention", Verbs: []string{"拆穿", "当面质问", "直接干预", "毫不顾忌"}},
		},
	},
}

// checkCharacterPersonalityAlignment verifies that character actions in the
// text align with their documented traits from seedCharacterMap.
//
// GAP-001: Also checks for action verbs inconsistent with character traits —
// gentle characters using violence without trigger, fearful characters showing
// bravery without catalyst.
func checkCharacterPersonalityAlignment(text string) []string {
	var issues []string
	charMap := seedCharacterMap()

	// Check strong beliefs for each character against text
	for _, char := range charMap {
		for _, belief := range char.Beliefs {
			if belief.Strength < 0.85 {
				continue
			}
			contradiction := findPersonalityContradiction(text, belief.Statement, char.Name)
			if contradiction != "" {
				issues = append(issues, fmt.Sprintf(
					"%s personality contradiction: belief %q conflicts with text: %s",
					char.Name, belief.Statement, contradiction))
			}
		}

		// Check role-based behavior markers
		roleIssue := checkRoleAlignment(text, char)
		if roleIssue != "" {
			issues = append(issues, fmt.Sprintf(
				"%s role misalignment: %s", char.Name, roleIssue))
		}

		// GAP-001: Check trait-action verb inconsistency
		traitIssue := checkTraitActionAlignment(text, char)
		if traitIssue != "" {
			issues = append(issues, fmt.Sprintf(
				"%s trait-action misalignment: %s", char.Name, traitIssue))
		}
	}
	return issues
}

// checkTraitActionAlignment checks if a character's actions in text are
// inconsistent with their documented personality traits.
// e.g. gentle character using violence without a visible trigger,
// fearful character showing bravery without a narrative catalyst.
func checkTraitActionAlignment(text string, c Character) string {
	for _, profile := range characterTraitProfiles {
		if profile.NameCN != c.Name {
			continue
		}
		for _, cat := range profile.VerbCategories {
			for _, verb := range cat.Verbs {
				if strings.Contains(text, verb) && !hasTraitCatalyst(text, verb) {
					return fmt.Sprintf("%s %q without narrative catalyst", cat.CategoryDesc, verb)
				}
			}
		}
		return "" // found matching profile, checked all categories
	}
	return ""
}

// hasTraitCatalyst checks if a narrative catalyst/trigger exists near an action
// that would otherwise be inconsistent with a character's traits.
// Looks for catalyst phrases within a ±50 char window around the action verb.
func hasTraitCatalyst(text, actionVerb string) bool {
	byteIdx := strings.Index(text, actionVerb)
	if byteIdx < 0 {
		return false
	}
	runes := []rune(text)
	idx := len([]rune(text[:byteIdx]))
	ctxStart := idx
	if ctxStart > 50 {
		ctxStart -= 50
	} else {
		ctxStart = 0
	}
	ctxEnd := idx + len([]rune(actionVerb)) + 50
	if ctxEnd > len(runes) {
		ctxEnd = len(runes)
	}
	contextWindow := string(runes[ctxStart:ctxEnd])

	// Catalyst phrases: emotional triggers, external provocations, prior buildup
	catalystPhrases := []string{
		"忍无可忍", "忍不住", "终于", "被逼", "逼得",
		"冲动", "失控", "愤怒", "崩溃", "绝望",
		"不得不", "没办法", "情急之下", "顾不上了",
		"急", "慌", "怕极了", "怒火",
	}
	for _, phrase := range catalystPhrases {
		if strings.Contains(contextWindow, phrase) {
			return true
		}
	}
	return false
}

func findPersonalityContradiction(text, belief, charName string) string {
	cMap := map[string]map[string]string{
		"江辞": {
			"我会拖慢她":       "追她",
			"她好了就不需要我了":   "表白",
			"我是一个病人，不配拥有": "主动争取",
		},
		"宋晚": {
			"人走了就不要追": "追上去",
			"我不需要别人":  "主动靠近",
		},
		"苏念北": {
			"江辞的决定是错的但我尊重他": "拆穿江辞",
		},
	}
	if charPatterns, ok := cMap[charName]; ok {
		for beliefPat, contraWord := range charPatterns {
			if strings.Contains(belief, beliefPat) && strings.Contains(text, contraWord) {
				return fmt.Sprintf("found %q in text while character believes %q", contraWord, beliefPat)
			}
		}
	}
	return ""
}

// checkRoleAlignment verifies that a character's actions in the text match
// their role description, using data-driven ForbiddenPatterns from characterTraitProfiles.
func checkRoleAlignment(text string, c Character) string {
	for _, profile := range characterTraitProfiles {
		if profile.NameCN != c.Name {
			continue
		}
		for _, p := range profile.ForbiddenPatterns {
			if strings.Contains(text, p) {
				switch c.Name {
				case "江辞":
					return fmt.Sprintf("direct emotional expression %q violates withdrawn character", p)
				case "宋晚":
					return fmt.Sprintf("needy language %q contradicts independence", p)
				}
			}
		}
		return "" // found profile, checked all patterns
	}
	return ""
}

// ═══════════════════════════════════════════════════════════════
// 6. causalChainValidator
//
// Calls world-engine causal_check.py to validate per-chapter causal
// chain integrity. Checks for dangling causes, orphan effects, and
// unclosed consequences. Chapter 1 is skipped (no prior chain).
// ═══════════════════════════════════════════════════════════════

type causalChainValidator struct{ p *Plugin }

func (v *causalChainValidator) Name() string { return "causal_chain" }

func (v *causalChainValidator) Validate(ctx context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	n := v.p.chapterNum
	if n <= 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "chapter number not set", Severity: quality.Info,
		}, nil
	}

	// Chapter 1 has no prior causal chain to validate
	if n == 1 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "ch01: no prior causal chain — causal check skipped", Severity: quality.Info,
		}, nil
	}

	// Graceful degradation when World Engine is not configured
	if v.p.worldEngineDB == "" || v.p.worldEngineProject == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message:  "causal check skipped — World Engine not configured",
			Severity: quality.Info,
		}, nil
	}

	script := v.p.worldEngineProject + "/scripts/causal_check.py"
	cmd := exec.CommandContext(ctx, "uv", "run", "python", script,
		"--db", v.p.worldEngineDB,
		"--world", zhongyaoweiWorldID,
		"--chapter", fmt.Sprintf("%d", n),
		"--json",
	)
	v.p.configureWorldEngineCommand(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return quality.ValidationOutput{
			Passed: false, Score: 30, Weight: 1.0,
			Message:  fmt.Sprintf("causal_check.py failed: %v — stderr: %s", err, stderr.String()),
			Severity: quality.Error,
		}, nil
	}

	var result struct {
		Chapter              int      `json:"chapter"`
		Passed               bool     `json:"passed"`
		CausalChainScore     float64  `json:"causal_chain_score"`
		DanglingCauses       []string `json:"dangling_causes"`
		OrphanEffects        []string `json:"orphan_effects"`
		UnclosedConsequences []string `json:"unclosed_consequences"`
		ChapterEventCount    int      `json:"chapter_event_count"`
		TotalWorldEvents     int      `json:"total_world_events"`
		Summary              string   `json:"summary"`
	}

	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return quality.ValidationOutput{
			Passed: false, Score: 20, Weight: 1.0,
			Message:  fmt.Sprintf("causal_check.py JSON parse: %v", err),
			Severity: quality.Error,
		}, nil
	}

	// Evaluate: fail if score < 0.8, dangling causes exist, or orphan effects exist
	var issues []string
	passed := true
	score := 100.0

	if result.CausalChainScore < 0.8 {
		passed = false
		score -= 40
		issues = append(issues, fmt.Sprintf("causal_chain_score %.2f below 0.8 threshold", result.CausalChainScore))
	}

	if len(result.DanglingCauses) > 0 {
		passed = false
		score -= float64(len(result.DanglingCauses)) * 15
		issues = append(issues, fmt.Sprintf("%d dangling causes: %v", len(result.DanglingCauses), result.DanglingCauses))
	}

	if len(result.OrphanEffects) > 0 {
		passed = false
		score -= float64(len(result.OrphanEffects)) * 10
		issues = append(issues, fmt.Sprintf("%d orphan effects: %v", len(result.OrphanEffects), result.OrphanEffects))
	}

	if len(result.UnclosedConsequences) > 0 {
		score -= float64(len(result.UnclosedConsequences)) * 10
		issues = append(issues, fmt.Sprintf("%d unclosed consequences: %v", len(result.UnclosedConsequences), result.UnclosedConsequences))
	}

	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":               n,
		"causal_chain_score":    result.CausalChainScore,
		"dangling_causes":       result.DanglingCauses,
		"orphan_effects":        result.OrphanEffects,
		"unclosed_consequences": result.UnclosedConsequences,
		"chapter_event_count":   result.ChapterEventCount,
		"total_world_events":    result.TotalWorldEvents,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 40 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   1.0,
		Message:  fmt.Sprintf("causal chain: ch%02d — score=%.2f, %d issues", n, result.CausalChainScore, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ═══════════════════════════════════════════════════════════════
// 7. semanticOverlapValidator
//
// Lightweight heuristic-based semantic analysis. Checks chapter text
// for contradictions that keyword matching would miss:
//   - Rapid sentiment polarity shifts within short windows
//     (positive→negative jump within 3 sentences)
//   - Contradictory statements about the same subject
//     (e.g. "江辞 温暖" followed by "江辞 冰冷" without transition)
//
// This is NOT an LLM call — it uses term classification and
// sliding-window detection. Results are Warning severity since
// heuristics may produce false positives with literary prose.
// ═══════════════════════════════════════════════════════════════

type semanticOverlapValidator struct{ p *Plugin }

func (v *semanticOverlapValidator) Name() string { return "semantic_overlap" }

func (v *semanticOverlapValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum

	sentences := splitChineseSentences(text)
	if len(sentences) < 3 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message:  fmt.Sprintf("semantic overlap: ch%02d — %d sentences (too few)", n, len(sentences)),
			Severity: quality.Info,
		}, nil
	}

	var issues []string
	score := 100.0

	// ── Check 1: rapid sentiment shifts ──
	sentimentIssues := detectSentimentShifts(sentences, 3)
	for _, issue := range sentimentIssues {
		score -= 10
		issues = append(issues, issue)
	}

	// ── Check 2: contradictory statements about same subject ──
	contradictionIssues := detectSubjectContradictions(sentences, 3)
	for _, issue := range contradictionIssues {
		score -= 15
		issues = append(issues, issue)
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":        n,
		"sentence_count": len(sentences),
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		severity = quality.Warn
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("semantic overlap: ch%02d — %d possible semantic issues", n, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ── Semantic Overlap Helpers ──

// splitChineseSentences splits Chinese text into sentences using Chinese
// and universal sentence-ending punctuation.
func splitChineseSentences(text string) []string {
	sep := func(r rune) bool {
		return r == '。' || r == '！' || r == '？' || r == '；' || r == '\n'
	}
	parts := strings.FieldsFunc(text, sep)
	var sentences []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if len([]rune(p)) >= 4 {
			sentences = append(sentences, p)
		}
	}
	return sentences
}

// positiveSentimentTerms and negativeSentimentTerms hold Chinese sentiment
// terms for heuristic polarity classification.
var (
	positiveSentimentTerms = []string{
		"温暖", "幸福", "开心", "快乐", "微笑", "安心", "满足", "欣喜",
		"温柔", "平静", "释然", "感激", "期待", "希望", "勇气", "亲近",
		"好转", "坦诚", "主动", "靠近", "信任",
	}
	negativeSentimentTerms = []string{
		"痛苦", "悲伤", "绝望", "愤怒", "恐惧", "冷漠", "失落", "焦虑",
		"无助", "孤独", "压抑", "苦涩", "哀伤", "窒息", "沉", "疏远",
		"恶化", "隐瞒", "被动", "远离", "怀疑", "冰冷",
	}
)

// classifySentiment returns 1 for positive, -1 for negative, 0 for neutral.
func classifySentiment(sentence string) int {
	pos, neg := 0, 0
	for _, term := range positiveSentimentTerms {
		if strings.Contains(sentence, term) {
			pos++
		}
	}
	for _, term := range negativeSentimentTerms {
		if strings.Contains(sentence, term) {
			neg++
		}
	}
	if pos > neg {
		return 1
	}
	if neg > pos {
		return -1
	}
	return 0
}

// detectSentimentShifts finds rapid sentiment polarity changes within a
// sliding window of N sentences. Returns issues for each detected shift.
func detectSentimentShifts(sentences []string, window int) []string {
	var issues []string
	for i := 0; i < len(sentences)-1; i++ {
		curr := classifySentiment(sentences[i])
		if curr == 0 {
			continue
		}
		end := i + window
		if end > len(sentences) {
			end = len(sentences)
		}
		for j := i + 1; j < end; j++ {
			next := classifySentiment(sentences[j])
			if next != 0 && next != curr {
				issues = append(issues, fmt.Sprintf(
					"rapid sentiment shift: sentence %d (%s) → sentence %d (%s) within %d-sentence window",
					i+1, trimSentimentSample(sentences[i]), j+1, trimSentimentSample(sentences[j]), window))
				break // one issue per anchor sentence
			}
		}
	}
	return issues
}

// subjectTerms lists named entities and concept keywords tracked for
// contradictory-statement detection.
var subjectTerms = []string{
	"江辞", "宋晚", "苏念北", "沈医生", "林护士",
	"药", "病", "医院", "学校", "家",
}

// detectSubjectContradictions finds contradictory statements about the
// same subject within a sliding window of sentences.
func detectSubjectContradictions(sentences []string, window int) []string {
	var issues []string
	for i := 0; i < len(sentences)-1; i++ {
		subjects := findSubjects(sentences[i])
		if len(subjects) == 0 {
			continue
		}
		end := i + window
		if end > len(sentences) {
			end = len(sentences)
		}
		for j := i + 1; j < end; j++ {
			otherSubjects := findSubjects(sentences[j])
			for _, subj := range subjects {
				for _, otherSubj := range otherSubjects {
					if subj == otherSubj && hasContradictoryPredicate(sentences[i], sentences[j]) {
						issues = append(issues, fmt.Sprintf(
							"contradictory statements about %q: s%d %q vs s%d %q",
							subj, i+1, trimSentimentSample(sentences[i]),
							j+1, trimSentimentSample(sentences[j])))
						goto nextSentence
					}
				}
			}
		nextSentence:
		}
	}
	return issues
}

func findSubjects(sentence string) []string {
	var found []string
	for _, subj := range subjectTerms {
		if strings.Contains(sentence, subj) {
			found = append(found, subj)
		}
	}
	return found
}

// contradictoryPredicatePairs defines term pairs that are semantically
// opposites when applied to the same subject.
var contradictoryPredicatePairs = [][2]string{
	{"温暖", "冰冷"}, {"亲近", "疏远"}, {"靠近", "远离"},
	{"好转", "恶化"}, {"希望", "绝望"}, {"信任", "怀疑"},
	{"坦诚", "隐瞒"}, {"主动", "被动"},
}

func hasContradictoryPredicate(s1, s2 string) bool {
	for _, pair := range contradictoryPredicatePairs {
		if strings.Contains(s1, pair[0]) && strings.Contains(s2, pair[1]) {
			return true
		}
		if strings.Contains(s1, pair[1]) && strings.Contains(s2, pair[0]) {
			return true
		}
	}
	return false
}

func trimSentimentSample(s string) string {
	runes := []rune(s)
	if len(runes) > 20 {
		return string(runes[:20]) + "..."
	}
	return s
}

// ═══════════════════════════════════════════════════════════════
// 8. beatTypeValidator (T3 — 情感节拍与物哀一致性)
//
// Verifies that the generated chapter text aligns with its declared
// BeatType and MonoNoAware moment:
//   - BeatType presence: checks that the emotional beat description
//     keywords appear in the text (e.g. "meeting" should have
//     encounter/陌生/初遇 markers).
//   - MonoNoAware presence: checks that the 物哀 sentence's key
//     image words appear in the chapter text (fuzzy match).
//   - Beat coherence: detects contradictory emotional patterns
//     (e.g. "release" chapter containing unresolved-tension markers
//     from early beats).
// ═══════════════════════════════════════════════════════════════

type beatTypeValidator struct{ p *Plugin }

func (v *beatTypeValidator) Name() string { return "beat_type" }

func (v *beatTypeValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum
	if n <= 0 || n > len(v.p.chaptersDef) {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no chapter definition for beat type check", Severity: quality.Info,
		}, nil
	}

	ch := v.p.chaptersDef[n-1]
	var issues []string
	score := 100.0

	// ── Check BeatType presence ──
	if ch.BeatType != "" {
		expectedKeywords := beatTypeExpectedKeywords(ch.BeatType)
		matched := 0
		for _, kw := range expectedKeywords {
			if strings.Contains(text, kw) {
				matched++
			}
		}
		if len(expectedKeywords) > 0 {
			coverage := float64(matched) / float64(len(expectedKeywords))
			if coverage < 0.3 {
				score -= 25
				issues = append(issues, fmt.Sprintf(
					"BeatType %q: expected keywords coverage %.0f%% below 30%% (%d/%d keywords found)",
					ch.BeatType, coverage*100, matched, len(expectedKeywords)))
			} else if coverage < 0.5 {
				score -= 10
				issues = append(issues, fmt.Sprintf(
					"BeatType %q: expected keywords coverage %.0f%% below 50%% (%d/%d keywords found)",
					ch.BeatType, coverage*100, matched, len(expectedKeywords)))
			}
		}
	}

	// ── Check MonoNoAware presence ──
	if ch.MonoNoAware != "" {
		keywords := extractMonoKeywords(ch.MonoNoAware)
		matched := 0
		for _, kw := range keywords {
			if strings.Contains(text, kw) {
				matched++
			}
		}
		if len(keywords) > 0 {
			coverage := float64(matched) / float64(len(keywords))
			if coverage < 0.4 {
				score -= 20
				issues = append(issues, fmt.Sprintf(
					"物哀瞬间: key image words coverage %.0f%% below 40%% (%d/%d keywords found in text: %q)",
					coverage*100, matched, len(keywords), ch.MonoNoAware))
			}
		}
	}

	// ── Check beat coherence ──
	contraIssue := checkBeatCoherence(text, ch.BeatType, n)
	if contraIssue != "" {
		score -= 15
		issues = append(issues, contraIssue)
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":       n,
		"beat_type":     ch.BeatType,
		"mono_no_aware": ch.MonoNoAware,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 50 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("beat type: ch%02d — beat=%s, %d issues", n, ch.BeatType, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// beatTypeExpectedKeywords returns words/phrases expected in text for a given beat type.
func beatTypeExpectedKeywords(beat string) []string {
	switch beat {
	case "meeting":
		return []string{"第一次", "陌生", "药味", "保温杯", "马路对面"}
	case "resonance":
		return []string{"绕", "没说破", "伞", "梧桐", "碰在"}
	case "undercurrent":
		return []string{"不知道", "没说", "没告诉", "以为", "秘密"}
	case "first_retreat":
		return []string{"没挽留", "不是他", "没有走", "转身", "沉默"}
	case "warmth":
		return []string{"等", "苦不苦", "习惯了", "准备了"}
	case "second_retreat":
		return []string{"日记", "承认", "已经", "关灯", "合上"}
	case "pretend_normal":
		return []string{"路过", "没看到", "走廊", "五十米", "没有走过"}
	case "decisive_miss":
		return []string{"没回头", "没送到", "没招手", "关窗", "雨"}
	case "separate_lives":
		return []string{"新", "没有联系", "朋友圈", "急诊", "大学"}
	case "look_back":
		return []string{"想起", "闻到", "药味", "转身", "站了"}
	case "release":
		return []string{"知道", "最后一", "回了", "走了", "没有味道"}
	default:
		return nil
	}
}

// extractMonoKeywords extracts key image-bearing words from a 物哀 sentence,
// filtering out function words and keeping content-bearing 2-3 rune chunks.
func extractMonoKeywords(monoNoAware string) []string {
	// Split by punctuation
	parts := strings.FieldsFunc(monoNoAware, func(r rune) bool {
		return r == '，' || r == '。' || r == '、' || r == ' '
	})
	var keywords []string
	for _, part := range parts {
		runes := []rune(part)
		for i := 0; i < len(runes)-1; i++ {
			chunk := string(runes[i : i+2])
			if !isFuncChunk(chunk) && len([]rune(chunk)) >= 2 {
				keywords = append(keywords, chunk)
			}
		}
	}
	return keywords
}

// checkBeatCoherence detects contradictory emotional patterns.
// For example, a "release" chapter should not have early-beat tension markers.
func checkBeatCoherence(text, beat string, chapterNum int) string {
	// Late-beat chapters (release, look_back) should not contain
	// early-beat markers of unresolved tension in a contradictory way
	lateBeats := map[string]bool{"release": true, "look_back": true, "separate_lives": true}
	if !lateBeats[beat] {
		return ""
	}

	// Check for contradiction: "release" chapter with active "退缩" language
	if beat == "release" {
		contraTerms := []string{"不敢", "退缩", "不敢说", "没说出口", "还是没有"}
		for _, term := range contraTerms {
			if strings.Contains(text, term) {
				// Allow if this is ch24 (苏念北的信) where revelations occur
				if chapterNum == 24 && (strings.Contains(text, "说") || strings.Contains(text, "告诉")) {
					continue
				}
				return fmt.Sprintf("beat coherence: 'release' chapter contains unresolved tension marker %q", term)
			}
		}
	}

	return ""
}

// ═══════════════════════════════════════════════════════════════
// 9. relationshipValidator (T5 — 关系图双向感知校验)
//
// Validates that chapter text respects the bidirectional relationship
// perception states defined in RelationshipState:
//   - Perception boundary: characters should not act on information
//     they don't have (based on perceived vs actual gap).
//   - Misperception preservation: key misperceptions should NOT be
//     resolved before their designated payoff chapter.
//   - Relationship trajectory: emotional distance changes should
//     follow the expected narrative arc for the chapter.
// ═══════════════════════════════════════════════════════════════

type relationshipValidator struct{ p *Plugin }

func (v *relationshipValidator) Name() string { return "relationship" }

func (v *relationshipValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum
	if n <= 0 || n > 25 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "chapter number out of range", Severity: quality.Info,
		}, nil
	}

	var issues []string
	score := 100.0

	// ── Check 1: Perception boundary ──
	// Characters should not act on information they don't have.
	// This checks key misperceptions against their designated payoff chapters.
	perceptionIssues := checkPerceptionBoundary(text, n)
	for _, issue := range perceptionIssues {
		score -= 20
		issues = append(issues, issue)
	}

	// ── Check 2: Misperception preservation ──
	// Key misperceptions should NOT resolve before their payoff chapter.
	preservationIssues := checkMisperceptionPreservation(text, n)
	for _, issue := range preservationIssues {
		score -= 25
		issues = append(issues, issue)
	}

	// ── Check 3: Relationship distance arc ──
	// Emotional distance should follow the expected narrative trajectory.
	arcIssues := checkRelationshipDistanceArc(text, n)
	for _, issue := range arcIssues {
		score -= 10
		issues = append(issues, issue)
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter": n,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 50 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("relationship: ch%02d — %d issues", n, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// misperceptionPayoffChapter maps each major misperception to its designated
// payoff chapter — the chapter where the truth is revealed to the relevant character.
var misperceptionPayoffChapter = map[string]int{
	"江辞在躲她":       24, // 苏念北的信 reveals everything
	"宋晚不需要他了":     24, // 苏念北 tells her the truth
	"宋晚不知道他知道的一切": 24, // Su Nianbei's letter
	"药盒是苏念北送的":    24, // She recognizes the packaging
	"她回头只是随便看一眼":  24, // Learned from Su Nianbei
	"他去车站只是路过":    24, // Learned from Su Nianbei
}

// checkPerceptionBoundary verifies that characters don't act on information
// they shouldn't have at this point in the narrative.
func checkPerceptionBoundary(text string, chapterNum int) []string {
	var issues []string

	// Before chapter 24, Song Wan should not know what Jiang Ci did for her
	if chapterNum < 24 {
		// Song Wan acting on knowledge she doesn't have yet
		prematureKnowledge := []string{
			"他去了车站送我", "他去了婚礼", "他在酒店对面",
			"他烧了铁盒子", "他枕头底下压着药方",
		}
		for _, knowledge := range prematureKnowledge {
			if strings.Contains(text, knowledge) {
				// Check if this is from Song Wan's POV
				if strings.Contains(text, "宋晚") || strings.Contains(text, "她知道") || strings.Contains(text, "她才") {
					issues = append(issues, fmt.Sprintf(
						"perception boundary violation: ch%02d text contains %q before payoff chapter 24", chapterNum, knowledge))
				}
			}
		}
	}

	// Before chapter 23, Song Wan should not know about the prescription on the back of the letter
	if chapterNum < 23 {
		prescriptionKnowledge := []string{"药方是给她调的", "他为她调了药方", "加减方", "按她的体质"}
		for _, knowledge := range prescriptionKnowledge {
			if strings.Contains(text, knowledge) {
				if strings.Contains(text, "宋晚") || strings.Contains(text, "她知道") {
					issues = append(issues, fmt.Sprintf(
						"perception boundary violation: ch%02d text contains prescription knowledge %q before payoff chapter 23", chapterNum, knowledge))
				}
			}
		}
	}

	// Before chapter 20, Song Wan should not remember Jiang Ci through body memory
	if chapterNum < 20 {
		prematureRecall := []string{"想起江辞", "药味让她想到",
			"她的手按住了胸口，想到了江辞"}
		for _, recall := range prematureRecall {
			if strings.Contains(text, recall) {
				issues = append(issues, fmt.Sprintf(
					"perception boundary violation: ch%02d text contains premature recall %q before body-memory trigger in ch20", chapterNum, recall))
			}
		}
	}

	return issues
}

// checkMisperceptionPreservation verifies that key misperceptions are not
// accidentally resolved before their payoff chapter.
func checkMisperceptionPreservation(text string, chapterNum int) []string {
	var issues []string

	for misperception, payoffCh := range misperceptionPayoffChapter {
		if chapterNum >= payoffCh {
			continue // resolution is allowed at or after payoff
		}

		// Check if the text contains resolution language for this misperception
		resolutionPatterns := misperceptionResolutionPatterns(misperception)
		for _, pattern := range resolutionPatterns {
			if strings.Contains(text, pattern) {
				issues = append(issues, fmt.Sprintf(
					"misperception %q resolved prematurely in ch%02d (payoff chapter: %d): text contains %q",
					misperception, chapterNum, payoffCh, pattern))
			}
		}
	}

	return issues
}

// misperceptionResolutionPatterns returns text patterns that would indicate
// a misperception has been resolved (revealed to the unknowing character).
func misperceptionResolutionPatterns(misperception string) []string {
	switch misperception {
	case "江辞在躲她":
		return []string{
			"原来他不是在躲她", "他不是在躲", "她知道他不是在躲",
			"他不是不想见她", "江辞不是讨厌她",
		}
	case "宋晚不需要他了":
		return []string{
			"原来她还需要他", "她还需要他", "她没有不需要他",
		}
	case "药盒是苏念北送的":
		return []string{
			"原来是宋晚送的", "她送的药", "宋晚寄的药",
			"那盒药是宋晚",
		}
	case "她回头只是随便看一眼":
		return []string{
			"她是在等他", "她在等他", "宋晚在等他",
		}
	case "他去车站只是路过":
		return []string{
			"他是去送她", "他去送她", "江辞去车站送",
		}
	}
	return nil
}

// checkRelationshipDistanceArc verifies emotional distance follows expected
// trajectory for the given chapter range.
func checkRelationshipDistanceArc(text string, chapterNum int) []string {
	var issues []string

	// Chapters 1-7: 药味联结期 — emotional distance should be decreasing
	// Characters should show incremental closeness (not sudden intimacy)
	if chapterNum >= 1 && chapterNum <= 7 {
		// Sudden intimacy markers are suspicious in early chapters
		suddenIntimacy := []string{"她突然明白了一切", "他完全理解了", "心灵相通"}
		for _, marker := range suddenIntimacy {
			if strings.Contains(text, marker) {
				issues = append(issues, fmt.Sprintf(
					"relationship arc: ch%02d (bonding phase) contains sudden intimacy marker %q", chapterNum, marker))
			}
		}
	}

	// Chapters 8-12: 退缩期 — distance growing, misperceptions deepening
	if chapterNum >= 8 && chapterNum <= 12 {
		// Closure language should not appear during retreat phase
		closureMarkers := []string{"释怀", "放下了", "不再在意", "已经不重要了"}
		for _, marker := range closureMarkers {
			if strings.Contains(text, marker) {
				issues = append(issues, fmt.Sprintf(
					"relationship arc: ch%02d (retreat phase) contains premature closure marker %q", chapterNum, marker))
			}
		}
	}

	// Chapters 13-19: 分离期 — distance at maximum, parallel lives
	if chapterNum >= 13 && chapterNum <= 19 {
		// Direct contact when they're supposedly in separate lives
		// Allow ch13 (宋晚's message to 江辞) and ch18 (wedding) as exceptions
		if chapterNum != 13 && chapterNum != 18 {
			directContact := []string{"江辞和宋晚见面", "江辞找到了宋晚", "宋晚去找江辞"}
			for _, contact := range directContact {
				if strings.Contains(text, contact) {
					issues = append(issues, fmt.Sprintf(
						"relationship arc: ch%02d (separation phase) contains direct contact %q without narrative justification", chapterNum, contact))
				}
			}
		}
	}

	return issues
}

// ── readerKnowledgeValidator ─────────────────────────────────────────────
// T4 (P1): Validates that the LLM output respects dramatic irony boundaries.
// The reader knows facts the POV character does not — the narrative must
// maintain this information asymmetry until the designated reveal chapter.

type readerKnowledgeValidator struct{ p *Plugin }

func (v *readerKnowledgeValidator) Name() string { return "reader-knowledge" }

func (v *readerKnowledgeValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}
	n := v.p.chapterNum
	if n <= 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "chapter number out of range", Severity: quality.Info,
		}, nil
	}
	povIDs := v.p.povForChapter(n)
	snap := v.p.buildReaderKnowledgeSnapshot(n, povIDs)
	if snap == nil || snap.isEmpty() {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message:  fmt.Sprintf("reader knowledge: ch%02d — no dramatic irony gaps", n),
			Severity: quality.Info,
		}, nil
	}
	var issues []string
	score := 100.0
	for _, gap := range snap.Gaps {
		if gap.RevealChapter > 0 && n < gap.RevealChapter {
			keywords := extractSignificantKeywords(gap.FactStatement)
			for _, kw := range keywords {
				if len([]rune(kw)) >= 3 && strings.Contains(text, kw) {
					povContexts := findPOVContexts(text, v.p.povForChapter(n))
					for _, ctx := range povContexts {
						if strings.Contains(ctx, kw) {
							score -= 20
							issues = append(issues, fmt.Sprintf(
								"irony boundary: ch%02d POV shows awareness of reader-only fact %q (reveal chapter: %d)",
								n, gap.FactStatement, gap.RevealChapter))
							break
						}
					}
				}
			}
		}
	}
	if snap.IronyScore > 0.5 && len(snap.ReaderOnlyFacts) > 2 {
		resolutionMarkers := []string{"原来", "终于明白", "恍然大悟", "才知道", "这才知道"}
		for _, marker := range resolutionMarkers {
			if strings.Contains(text, marker) {
				score -= 10
				issues = append(issues, fmt.Sprintf(
					"gap preservation: ch%02d (irony=%.2f) contains resolution marker %q despite %d unresolved gaps",
					n, snap.IronyScore, marker, len(snap.ReaderOnlyFacts)))
				break
			}
		}
	}
	for _, povOnlyFact := range snap.POVOnlyFacts {
		if strings.Contains(text, povOnlyFact) {
			issues = append(issues, fmt.Sprintf(
				"pov-only revelation: ch%02d text reveals POV-only fact to reader: %q",
				n, povOnlyFact))
		}
	}
	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}
	details := map[string]interface{}{
		"chapter":           n,
		"irony_score":       snap.IronyScore,
		"reader_only_count": len(snap.ReaderOnlyFacts),
		"pov_only_count":    len(snap.POVOnlyFacts),
		"gap_count":         len(snap.Gaps),
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}
	severity := quality.Info
	if !passed {
		if score < 40 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}
	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("reader knowledge: ch%02d — irony=%.2f, %d gaps, %d issues", n, snap.IronyScore, len(snap.Gaps), len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

func extractSignificantKeywords(statement string) []string {
	runes := []rune(statement)
	var keywords []string
	stopChars := map[rune]bool{'，': true, '。': true, '！': true, '？': true, '；': true, '：': true,
		'的': true, '了': true, '吗': true, '呢': true, '吧': true, '啊': true}
	var current []rune
	for _, r := range runes {
		if stopChars[r] {
			if len(current) >= 2 {
				keywords = append(keywords, string(current))
			}
			current = nil
		} else {
			current = append(current, r)
		}
	}
	if len(current) >= 2 {
		keywords = append(keywords, string(current))
	}
	// For any keyword longer than 4 runes, also emit all 2-char and 3-char
	// substrings so that the fact has a reasonable chance of matching
	// natural prose.  Chinese narrative text rarely reproduces the
	// exact phrasing of a fact statement.
	var shortKeywords []string
	seen := make(map[string]bool)
	for _, kw := range keywords {
		kwRunes := []rune(kw)
		if len(kwRunes) <= 4 {
			continue
		}
		for i := 0; i < len(kwRunes)-1; i++ {
			bi := string(kwRunes[i : i+2])
			if !seen[bi] && len([]rune(bi)) == 2 {
				shortKeywords = append(shortKeywords, bi)
				seen[bi] = true
			}
			if i+2 <= len(kwRunes) {
				ti := string(kwRunes[i : i+3])
				if !seen[ti] && len([]rune(ti)) == 3 {
					shortKeywords = append(shortKeywords, ti)
					seen[ti] = true
				}
			}
		}
	}
	keywords = append(keywords, shortKeywords...)
	return keywords
}

func findPOVContexts(text string, povIDs []string) []string {
	idToName := map[string]string{
		"song_wan": "宋晚", "jiang_ci": "江辞", "su_nianbei": "苏念北",
	}
	var contexts []string
	runes := []rune(text)
	for _, povID := range povIDs {
		name, ok := idToName[povID]
		if !ok {
			continue
		}
		nameRunes := []rune(name)
		for i := 0; i <= len(runes)-len(nameRunes); i++ {
			match := true
			for j, nr := range nameRunes {
				if runes[i+j] != nr {
					match = false
					break
				}
			}
			if match {
				start := i - 30
				if start < 0 {
					start = 0
				}
				end := i + len(nameRunes) + 30
				if end > len(runes) {
					end = len(runes)
				}
				contexts = append(contexts, string(runes[start:end]))
				i += len(nameRunes) - 1
			}
		}
	}
	return contexts
}

// ═══════════════════════════════════════════════════════════════
// 10. metaBeliefValidator (T6 — meta-belief perception accuracy)

type metaBeliefValidator struct{ p *Plugin }

func (v *metaBeliefValidator) Name() string { return "meta_belief_perception" }

func (v *metaBeliefValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.3,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}
	n := v.p.chapterNum
	if n <= 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.3,
			Message: "chapter number not set", Severity: quality.Info,
		}, nil
	}

	beliefs := DefaultCharacterPairs()
	if len(beliefs) == 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.3,
			Message: "no meta beliefs seeded", Severity: quality.Info,
		}, nil
	}

	var issues []string
	score := 100.0

	perceptionVerbs := []string{
		"以为", "认为", "觉得", "想", "知道", "明白",
		"意识到", "察觉到", "感觉到", "看出",
	}

	for _, pair := range beliefs {
		for _, mb := range pair.MetaBeliefs {
			believerRunes := []rune(mb.BelieverID)
			textRunes := []rune(text)

			for i := 0; i <= len(textRunes)-len(believerRunes); i++ {
				match := true
				for j, r := range believerRunes {
					if textRunes[i+j] != r {
						match = false
						break
					}
				}
				if !match {
					continue
				}

				ctxStart := i - 30
				if ctxStart < 0 {
					ctxStart = 0
				}
				ctxEnd := i + len(believerRunes) + 30
				if ctxEnd > len(textRunes) {
					ctxEnd = len(textRunes)
				}
				contextWindow := string(textRunes[ctxStart:ctxEnd])

				for _, verb := range perceptionVerbs {
					if !strings.Contains(contextWindow, verb) {
						continue
					}
					if !strings.Contains(contextWindow, mb.TargetID) {
						continue
					}

					beliefKeywords := extractMetaBeliefKeywords(mb.Content)
					contradictionFound := false
					for _, kw := range beliefKeywords {
						if strings.Contains(contextWindow, kw) {
							contradictionFound = true
							break
						}
					}

					if mb.Accuracy < 0.3 && contradictionFound {
						score -= 10
						issues = append(issues, fmt.Sprintf(
							"meta-belief accuracy deviation: %s → %s (accuracy=%.0f%%) but text shows understanding near perception verb %q",
							mb.BelieverID, mb.TargetID, mb.Accuracy*100, verb))
					}
					break
				}
			}
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":      n,
		"meta_beliefs": len(beliefs),
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		severity = quality.Warn
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.3,
		Message:  fmt.Sprintf("meta-belief perception: ch%02d — %d issues", n, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

func extractMetaBeliefKeywords(content string) []string {
	parts := strings.FieldsFunc(content, func(r rune) bool {
		return r == '，' || r == '。' || r == '的' || r == '了' || r == '是' || r == '在'
	})
	var keywords []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if len([]rune(p)) >= 2 {
			keywords = append(keywords, p)
		}
	}
	return keywords
}

// ═══════════════════════════════════════════════════════════════
// 11. somaticMarkerConsistencyValidator
//
// Checks that key somatic markers (body-state sensory anchors)
// appear in chapter text. Somatic markers are the physical
// manifestations of emotional states — lip color, walking pace,
// breathing rhythm, hand temperature — and serve as the primary
// vehicle for emotional expression in 余华/张爱玲 style prose.
// ═══════════════════════════════════════════════════════════════

type somaticMarkerConsistencyValidator struct{ p *Plugin }

func (v *somaticMarkerConsistencyValidator) Name() string { return "somatic_marker_consistency" }

func (v *somaticMarkerConsistencyValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	markers := DefaultSomaticMarkers()
	if len(markers) == 0 {
		return quality.ValidationOutput{Passed: true, Score: 100, Weight: 0.2,
			Message: "no somatic markers configured", Severity: quality.Info}, nil
	}
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{Passed: true, Score: 100, Weight: 0.2,
			Message: "no chapter text", Severity: quality.Info}, nil
	}
	n := v.p.chapterNum
	if n <= 0 {
		return quality.ValidationOutput{Passed: true, Score: 100, Weight: 0.2,
			Message: "chapter not set", Severity: quality.Info}, nil
	}

	var issues []string
	score := 100.0

	for _, m := range markers {
		if m.LastUpdated > n {
			continue
		}
		keywords := extractSomaticKeywords(m)
		found := 0
		for _, kw := range keywords {
			if strings.Contains(text, kw) {
				found++
			}
		}
		if found == 0 && n > m.LastUpdated+2 {
			issues = append(issues, fmt.Sprintf(
				"somatic marker missing: %s的%s（%s）在ch%02d未出现",
				m.CharacterID, m.Description, m.EmotionalProxy, n))
			score -= 5
		}
	}

	passed := len(issues) == 0
	severity := quality.Warn
	if passed {
		severity = quality.Info
	}
	return quality.ValidationOutput{
		Passed: passed, Score: score, Weight: 0.2,
		Message:  fmt.Sprintf("somatic markers: ch%02d — %d issues", n, len(issues)),
		Severity: severity,
	}, nil
}

// extractSomaticKeywords returns search keywords for a somatic marker.
func extractSomaticKeywords(m SomaticMarker) []string {
	kwMap := map[string][]string{
		"song_lip":        {"唇", "嘴唇", "血色", "苍白"},
		"song_walking":    {"走", "步履", "脚步", "慢"},
		"song_hand_chest": {"胸口", "按", "捂", "胸前"},
		"song_hand_temp":  {"手凉", "手心", "温度", "冰凉"},
		"jiang_breath":    {"呼吸", "喘", "气", "喘息"},
		"jiang_cough":     {"咳嗽", "咳", "呛"},
		"jiang_medicine":  {"中药", "药味", "气味", "苦涩"},
	}
	if kw, ok := kwMap[m.ID]; ok {
		return kw
	}
	return []string{m.Description}
}

// ═══════════════════════════════════════════════════════════════
// 12. staleDetailValidator (A3 — 跨章 KeyDetails 追踪)
//
// Uses CrossChapterKeyDetailTracker to detect KeyDetails that have
// not appeared in the text for more than maxGap consecutive chapters.
// FailureAction=Warn: stale details are flagged but don't block.
// ═══════════════════════════════════════════════════════════════

const defaultStaleDetailMaxGap = 5

type staleDetailValidator struct{ p *Plugin }

func (v *staleDetailValidator) Name() string { return "stale_detail" }

func (v *staleDetailValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	n := v.p.chapterNum
	if n <= 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.3,
			Message: "chapter number not set", Severity: quality.Info,
		}, nil
	}

	if v.p.keyDetailTracker == nil {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.3,
			Message: "tracker not initialized", Severity: quality.Info,
		}, nil
	}

	// Skip early chapters — not enough history for stale detection
	if n <= defaultStaleDetailMaxGap {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.3,
			Message:  fmt.Sprintf("ch%02d: too early for stale detection (need > %d chapters)", n, defaultStaleDetailMaxGap),
			Severity: quality.Info,
		}, nil
	}

	staleDetails := v.p.keyDetailTracker.GetStale(n, defaultStaleDetailMaxGap)
	if len(staleDetails) == 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.3,
			Message:  fmt.Sprintf("stale detail: ch%02d — no stale details", n),
			Severity: quality.Info,
		}, nil
	}

	// Stale details found — Warn, don't block
	var issues []string
	for _, detail := range staleDetails {
		issues = append(issues, fmt.Sprintf("stale KeyDetail not referenced for > %d chapters: %q", defaultStaleDetailMaxGap, detail))
	}

	return quality.ValidationOutput{
		Passed:   false,
		Score:    70,
		Weight:   0.3,
		Message:  fmt.Sprintf("stale detail: ch%02d — %d details stale (>%d chapters)", n, len(staleDetails), defaultStaleDetailMaxGap),
		Details:  map[string]interface{}{"chapter": n, "stale_details": staleDetails},
		Severity: quality.Warn,
	}, nil
}

// ═══════════════════════════════════════════════════════════════
// 13. segmentContinuityValidator (A1 — 分段衔接验证)
//
// When a chapter is generated in multiple segments, checks that
// adjacent segments don't have abrupt breaks:
//   - Topic jump: no shared content terms between segment end and start
//   - Dialogue interruption: segment ends with dialogue but next starts unrelated
//   - Scene mutation: location/time change without transition
//
// FailureAction=Warn: continuity issues are flagged but don't block.
// ═══════════════════════════════════════════════════════════════

type segmentContinuityValidator struct{ p *Plugin }

func (v *segmentContinuityValidator) Name() string { return "segment_continuity" }

func (v *segmentContinuityValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	segTexts := v.p.segmentTexts
	n := v.p.chapterNum

	if len(segTexts) <= 1 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.4,
			Message:  fmt.Sprintf("segment continuity: ch%02d — single segment, skip", n),
			Severity: quality.Info,
		}, nil
	}

	var issues []string
	score := 100.0

	for i := 0; i < len(segTexts)-1; i++ {
		segEnd := lastNRunes(segTexts[i], 120)
		segStart := firstNRunes(segTexts[i+1], 120)

		// Check 1: shared terms bridging
		if !hasSharedTerms(segEnd, segStart) {
			score -= 20
			issues = append(issues, fmt.Sprintf(
				"weak segment bridge: seg%d→seg%d — no shared content terms between segment end and start",
				i+1, i+2))
		}

		// Check 2: dialogue continuity
		if endsWithDialogue(segTexts[i]) && !startsWithDialogueContext(segTexts[i+1]) {
			score -= 15
			issues = append(issues, fmt.Sprintf(
				"dialogue interruption: seg%d ends with dialogue, seg%d starts without dialogue context",
				i+1, i+2))
		}

		// Check 3: abrupt scene change
		if hasSceneJump(segEnd, segStart) {
			score -= 15
			issues = append(issues, fmt.Sprintf(
				"abrupt scene change: seg%d→seg%d — location/time shift without transition phrase",
				i+1, i+2))
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	severity := quality.Info
	if !passed {
		severity = quality.Warn
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.4,
		Message:  fmt.Sprintf("segment continuity: ch%02d — %d segments, %d issues", n, len(segTexts), len(issues)),
		Details:  map[string]interface{}{"chapter": n, "segments": len(segTexts), "issues": issues},
		Severity: severity,
	}, nil
}

// endsWithDialogue checks if a segment ends with dialogue markers.
func endsWithDialogue(text string) bool {
	runes := []rune(text)
	if len(runes) < 10 {
		return false
	}
	tail := string(runes[len(runes)-30:])
	dialogueMarkers := []string{"\"", "\"", "「", "」", "：", "说", "问", "道", "喊"}
	for _, m := range dialogueMarkers {
		if strings.Contains(tail, m) {
			return true
		}
	}
	return false
}

// startsWithDialogueContext checks if a segment start continues dialogue context.
func startsWithDialogueContext(text string) bool {
	runes := []rune(text)
	if len(runes) < 10 {
		return false
	}
	head := string(runes[:min(30, len(runes))])
	continuityMarkers := []string{"\"", "\"", "「", "」", "说", "问", "道", "答", "接着", "然后", "继续"}
	for _, m := range continuityMarkers {
		if strings.Contains(head, m) {
			return true
		}
	}
	return false
}

// hasSceneJump detects abrupt location/time changes between two text fragments.
func hasSceneJump(prevEnding, nextOpening string) bool {
	// Location change markers in prev ending vs next opening
	prevLocations := extractLocationTerms(prevEnding)
	nextLocations := extractLocationTerms(nextOpening)

	if len(prevLocations) > 0 && len(nextLocations) > 0 {
		hasOverlap := false
		for _, pl := range prevLocations {
			for _, nl := range nextLocations {
				if pl == nl || strings.Contains(pl, nl) || strings.Contains(nl, pl) {
					hasOverlap = true
					break
				}
			}
			if hasOverlap {
				break
			}
		}
		if !hasOverlap && !hasTransitionPhrase(prevEnding) {
			return true
		}
	}

	// Time jump: different time-of-day without transition
	prevTimes := extractTimeTerms(prevEnding)
	nextTimes := extractTimeTerms(nextOpening)
	if len(prevTimes) > 0 && len(nextTimes) > 0 {
		hasOverlap := false
		for _, pt := range prevTimes {
			for _, nt := range nextTimes {
				if pt == nt {
					hasOverlap = true
					break
				}
			}
			if hasOverlap {
				break
			}
		}
		if !hasOverlap && !hasTransitionPhrase(prevEnding) {
			return true
		}
	}

	return false
}

// extractLocationTerms returns location-related terms from text.
func extractLocationTerms(text string) []string {
	locationTerms := []string{
		"教室", "走廊", "操场", "宝塔路", "家", "医院", "宿舍",
		"图书馆", "车站", "酒店", "广场", "教堂", "药房", "出租屋",
		"三班", "七班", "校门口", "客运站", "输液室", "米兰",
	}
	var found []string
	for _, term := range locationTerms {
		if strings.Contains(text, term) {
			found = append(found, term)
		}
	}
	return found
}

// extractTimeTerms returns time-related terms from text.
func extractTimeTerms(text string) []string {
	timeTerms := []string{
		"早上", "上午", "中午", "下午", "傍晚", "晚上", "夜里", "凌晨",
		"第二天", "那天", "第三天", "几个月后", "同一个月",
	}
	var found []string
	for _, term := range timeTerms {
		if strings.Contains(text, term) {
			found = append(found, term)
		}
	}
	return found
}

// hasTransitionPhrase checks if text contains a narrative transition phrase.
func hasTransitionPhrase(text string) bool {
	phrases := []string{
		"过了一会儿", "不久之后", "时间过去", "到了", "转眼",
		"等到", "不知过了多久", "随后", "待", "时针",
		"夜色降临", "天色渐", "天亮了", "与此同时", "另一边",
	}
	for _, phrase := range phrases {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}

// ═══════════════════════════════════════════════════════════════
// 14. monoNoAwareValidator
//
// Validates that the 物哀 (mono-no-aware) moment described in the
// chapter definition is reflected in the generated text. This is a
// standalone quality gate separate from beatTypeValidator — it only
// checks the 物哀 sentence's key image words against the chapter prose.
//
// FailureAction is always Warn — missing 物哀 is a quality note,
// never a blocking error.
// ═══════════════════════════════════════════════════════════════

type monoNoAwareValidator struct{ p *Plugin }

func (v *monoNoAwareValidator) Name() string { return "mono_no_aware" }

func (v *monoNoAwareValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum
	if n <= 0 || n > len(v.p.chaptersDef) {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no chapter definition for mono-no-aware check", Severity: quality.Info,
		}, nil
	}

	ch := v.p.chaptersDef[n-1]
	if ch.MonoNoAware == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no mono-no-aware moment defined for this chapter", Severity: quality.Info,
		}, nil
	}

	keywords := extractMonoKeywords(ch.MonoNoAware)
	if len(keywords) == 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no extractable keywords from mono-no-aware description", Severity: quality.Info,
		}, nil
	}

	matched := 0
	for _, kw := range keywords {
		if strings.Contains(text, kw) {
			matched++
		}
	}
	coverage := float64(matched) / float64(len(keywords))

	passed := coverage >= 0.3
	score := 100.0
	var issues []string

	if coverage < 0.3 {
		score = 70.0
		issues = append(issues, fmt.Sprintf(
			"物哀: key image words coverage %.0f%% below 30%% (%d/%d keywords found): %q",
			coverage*100, matched, len(keywords), ch.MonoNoAware))
	} else if coverage < 0.5 {
		score = 85.0
		issues = append(issues, fmt.Sprintf(
			"物哀: key image words coverage %.0f%% below 50%% (%d/%d keywords found): %q",
			coverage*100, matched, len(keywords), ch.MonoNoAware))
	}

	details := map[string]interface{}{
		"chapter":          n,
		"mono_no_aware":    ch.MonoNoAware,
		"keyword_coverage": coverage,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("mono-no-aware: ch%02d — coverage=%.0f%%, %d issues", n, coverage*100, len(issues)),
		Details:  details,
		Severity: quality.Warn, // FailureAction=Warn — never block on 物哀
	}, nil
}

// ═══════════════════════════════════════════════════════════════
// 15. dramaticIronyValidator (P1 — D1 反讽校验器)
//
// Validates dramatic irony rendering in chapter text via three checks:
//   1. Coverage: ≥60% of ReaderOnlyFacts keywords appear in text
//   2. POV violation: POV character dialog must not contain facts
//      from ReaderOnlyFacts list (they shouldn't know them)
//   3. Tension effect: ironic facts should show contrast/tension
//      markers nearby — not just mentioned in passing
//
// Chapters without ReaderOnlyFacts are automatically skipped (score=1.0).
// ═══════════════════════════════════════════════════════════════

type dramaticIronyValidator struct{ p *Plugin }

func (v *dramaticIronyValidator) Name() string { return "dramatic_irony" }

func (v *dramaticIronyValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum
	if n <= 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "chapter number not set", Severity: quality.Info,
		}, nil
	}

	povIDs := v.p.povForChapter(n)
	snap := v.p.buildReaderKnowledgeSnapshot(n, povIDs)

	// No ReaderOnlyFacts → automatic skip
	if snap == nil || len(snap.ReaderOnlyFacts) == 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message:  fmt.Sprintf("dramatic irony: ch%02d — no ReaderOnlyFacts, skip", n),
			Severity: quality.Info,
		}, nil
	}

	var issues []string
	score := 100.0

	// ── Check 1: Coverage (≥40% of ReaderOnlyFacts appear in text) ──
	coveredCount := 0
	for _, fact := range snap.ReaderOnlyFacts {
		if factKeywordInText(text, fact) {
			coveredCount++
		}
	}
	coverage := float64(coveredCount) / float64(len(snap.ReaderOnlyFacts))
	if coverage < 0.4 {
		score -= 35
		issues = append(issues, fmt.Sprintf(
			"coverage: ReaderOnlyFacts coverage %.0f%% below 40%% (%d/%d facts referenced in text)",
			coverage*100, coveredCount, len(snap.ReaderOnlyFacts)))
	}

	// ── Check 2: POV violation ──
	// POV character dialog must not contain ReaderOnlyFacts they shouldn't know
	povNames := povNamesForCurrentChapter(v.p, n)
	povDialogCtxs := extractPOVDialogContexts(text, povNames)
	for _, fact := range snap.ReaderOnlyFacts {
		if factInPOVDialog(fact, povDialogCtxs) {
			score -= 25
			issues = append(issues, fmt.Sprintf(
				"POV violation: POV dialog reveals reader-only fact: %q", fact))
		}
	}

	// ── Check 3: Tension effect ──
	// Referenced facts should be surrounded by contrast/tension markers
	if coveredCount > 0 {
		tensionCount := countFactsWithTensionMarkers(text, snap.ReaderOnlyFacts)
		tensionRatio := float64(tensionCount) / float64(coveredCount)
		if tensionRatio < 0.3 {
			score -= 20
			issues = append(issues, fmt.Sprintf(
				"tension: only %d/%d referenced facts show contrast/tension markers (%.0f%%, below 30%%)",
				tensionCount, coveredCount, tensionRatio*100))
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":           n,
		"reader_only_count": len(snap.ReaderOnlyFacts),
		"coverage":          fmt.Sprintf("%.0f%%", coverage*100),
		"covered":           coveredCount,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 50 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("dramatic irony: ch%02d — coverage=%.0f%%, %d issues", n, coverage*100, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ── dramaticIronyValidator helpers ──

// factKeywordInText returns true if any content-bearing keyword from the fact
// statement appears in the chapter text.
func factKeywordInText(text, fact string) bool {
	keywords := extractSignificantKeywords(fact)
	for _, kw := range keywords {
		if len([]rune(kw)) >= 2 && strings.Contains(text, kw) {
			return true
		}
	}
	return false
}

// povNamesForCurrentChapter returns the POV character Chinese names for a chapter.
func povNamesForCurrentChapter(p *Plugin, chapterNum int) []string {
	if chapterNum <= 0 || chapterNum > len(p.chaptersDef) {
		return nil
	}
	return povNamesForChapter(p.chaptersDef[chapterNum-1])
}

// extractPOVDialogContexts extracts text segments (±80 runes) around POV character
// names that appear near dialog markers (quotes, speech verbs).
func extractPOVDialogContexts(text string, povNames []string) []string {
	if len(povNames) == 0 {
		return nil
	}
	var contexts []string
	runes := []rune(text)
	dialogMarkers := []string{"\"", "\"", "「", "」", "“", "”", "说", "问", "道", "喊", "答", "讲"}

	for _, name := range povNames {
		nameRunes := []rune(name)
		for i := 0; i <= len(runes)-len(nameRunes); i++ {
			match := true
			for j, nr := range nameRunes {
				if runes[i+j] != nr {
					match = false
					break
				}
			}
			if !match {
				continue
			}
			ctxStart := i - 80
			if ctxStart < 0 {
				ctxStart = 0
			}
			ctxEnd := i + len(nameRunes) + 80
			if ctxEnd > len(runes) {
				ctxEnd = len(runes)
			}
			contextWindow := string(runes[ctxStart:ctxEnd])
			for _, dm := range dialogMarkers {
				if strings.Contains(contextWindow, dm) {
					contexts = append(contexts, contextWindow)
					break
				}
			}
		}
	}
	return contexts
}

// factInPOVDialog returns true if any keyword from the fact appears in POV dialog contexts.
func factInPOVDialog(fact string, povDialogCtxs []string) bool {
	keywords := extractSignificantKeywords(fact)
	for _, kw := range keywords {
		if len([]rune(kw)) < 2 {
			continue
		}
		for _, ctx := range povDialogCtxs {
			if strings.Contains(ctx, kw) {
				return true
			}
		}
	}
	return false
}

// tensionMarkers lists Chinese contrast/tension markers that indicate dramatic
// irony is being actively rendered rather than passively mentioned.
var tensionMarkers = []string{
	"但是", "却", "然而", "只不过", "偏偏",
	"不知道", "没察觉", "没发现", "毫不知情", "不知道的是",
	"她不知道", "他不知道", "殊不知", "哪里知道",
	"还以为", "怎么也没想到", "哪里想得到",
}

// countFactsWithTensionMarkers counts how many referenced ReaderOnlyFacts have
// at least one tension/contrast marker within ±100 runes in the text.
func countFactsWithTensionMarkers(text string, readerOnlyFacts []string) int {
	runes := []rune(text)
	count := 0

	for _, fact := range readerOnlyFacts {
		keywords := extractSignificantKeywords(fact)
		found := false
		for _, kw := range keywords {
			if len([]rune(kw)) < 2 {
				continue
			}
			byteIdx := strings.Index(text, kw)
			if byteIdx < 0 {
				continue
			}
			found = true
			runeIdx := len([]rune(text[:byteIdx]))
			ctxStart := runeIdx - 100
			if ctxStart < 0 {
				ctxStart = 0
			}
			ctxEnd := runeIdx + len([]rune(kw)) + 100
			if ctxEnd > len(runes) {
				ctxEnd = len(runes)
			}
			contextWindow := string(runes[ctxStart:ctxEnd])
			for _, marker := range tensionMarkers {
				if strings.Contains(contextWindow, marker) {
					count++
					goto nextFact
				}
			}
			break
		nextFact:
		}
		_ = found
	}
	return count
}

// ═══════════════════════════════════════════════════════════════
// 9. proseTextureValidator (Q1 Prose Texture Gate)
//
// Checks mechanical prose quality that no existing validator covers:
//   - Enumeration patterns ("落在X上落在Y上", "X的Y的Z的")
//   - Confirmation loops ("又X了一下")
//   - Defensive writing ("不是……是……")
//   - Simile density ("像" comparisons)
//   - Subject density (excessive "她"/"他" within paragraphs)
//   - Paragraph length (max paragraph word count)
//
// This is a soft gate — output goes into NovelQualityReport as soft signal.
// ═══════════════════════════════════════════════════════════════

type proseTextureValidator struct{ p *Plugin }

func (v *proseTextureValidator) Name() string { return "prose_texture" }

func (v *proseTextureValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}
	n := v.p.chapterNum

	var issues []string
	score := 100.0
	runes := []rune(text)
	textLen := len(runes)

	// ── 1. Enumeration patterns ──
	enumViolations := 0
	enumClusterPats := []string{"落在", "洒在", "照在", "滴在", "飘在", "贴在"}
	for _, pat := range enumClusterPats {
		lastIdx := -1
		for i := 0; i < textLen; i++ {
			idx := strings.Index(text[lastIdx+1:], pat)
			if idx < 0 {
				break
			}
			absIdx := lastIdx + 1 + idx
			if lastIdx > 0 && absIdx-lastIdx < 60 {
				enumViolations++
			}
			lastIdx = absIdx
		}
	}
	tripleAdj := 0
	for i := 0; i < textLen-6; i++ {
		chunk := string(runes[i : i+6])
		if strings.Count(chunk, "的") >= 3 {
			tripleAdj++
		}
	}
	totalEnum := enumViolations + tripleAdj
	if totalEnum > 1 {
		score -= float64(totalEnum) * 10
		issues = append(issues, fmt.Sprintf("enumeration patterns: %d violations (max 1 per chapter)", totalEnum))
	}

	// ── 2. Confirmation loops: "又X了一下" ──
	confirmCount := 0
	for i := 0; i < textLen-4; i++ {
		if runes[i] == '又' && runes[i+2] == '了' && runes[i+3] == '一' && runes[i+4] == '下' {
			confirmCount++
		}
	}
	if confirmCount > 2 {
		score -= float64(confirmCount-2) * 15
		issues = append(issues, fmt.Sprintf("confirmation loops (又X了一下): %d occurrences (max 2 per chapter)", confirmCount))
	}

	// ── 3. Defensive writing: "不是……是……" ──
	defensiveCount := 0
	for i := 0; i < textLen-1; i++ {
		if i+4 < textLen && runes[i] == '不' && runes[i+1] == '是' {
			for j := i + 2; j < i+30 && j < textLen; j++ {
				if runes[j] == '是' {
					defensiveCount++
					break
				}
			}
		}
	}
	if defensiveCount > 2 {
		score -= float64(defensiveCount-2) * 10
		issues = append(issues, fmt.Sprintf("defensive writing (不是...是): %d occurrences (max 2 per chapter)", defensiveCount))
	}

	// ── 4. Simile density ("像" comparisons) ──
	simileCount := strings.Count(text, "像")
	if simileCount > 2 {
		score -= float64(simileCount-2) * 10
		issues = append(issues, fmt.Sprintf("simile density (像): %d occurrences (max 2 per chapter)", simileCount))
	}

	// ── 5. Subject density in paragraphs ──
	paraSubjects := 0
	paras := strings.Split(text, "\n\n")
	if len(paras) < 2 {
		paras = strings.Split(text, "\n")
	}
	for _, para := range paras {
		paraRunes := []rune(para)
		if len(paraRunes) < 10 {
			continue
		}
		taCount := strings.Count(para, "她") + strings.Count(para, "他")
		if float64(taCount)/float64(len(paraRunes))*100 > 30 {
			paraSubjects++
		}
	}
	if paraSubjects > 0 {
		p := float64(paraSubjects)
		if p > 3 {
			p = 3
		}
		score -= p * 8
		issues = append(issues, fmt.Sprintf("high subject density in %d paragraphs (她/他 >30%% of runes)", paraSubjects))
	}

	// ── 6. Paragraph length ──
	longParas := 0
	for _, para := range paras {
		if len(wordSplit(para)) > 150 {
			longParas++
		}
	}
	if longParas > 0 {
		score -= float64(longParas) * 5
		issues = append(issues, fmt.Sprintf("overlong paragraphs: %d paragraphs exceed 150 words", longParas))
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":                n,
		"enumeration_violations": totalEnum,
		"confirm_loops":          confirmCount,
		"defensive_writing":      defensiveCount,
		"simile_count":           simileCount,
		"high_subject_paras":     paraSubjects,
		"long_paragraphs":        longParas,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 50 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed: passed, Score: score, Weight: 0.5,
		Message: fmt.Sprintf("prose texture: ch%02d — %d issues, score=%.1f", n, len(issues), score),
		Details: details, Severity: severity,
	}, nil
}
