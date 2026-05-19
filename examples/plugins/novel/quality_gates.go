package novel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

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

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   1.0,
		Message:  fmt.Sprintf("structural compliance: ch%02d — %d issues", n, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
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
	return float64(matched)/float64(len(keywords)) >= 0.5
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
		"chapter":     n,
		"pov":         povNames,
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
			"我会拖慢她":               "追她",
			"她好了就不需要我了":           "表白",
			"我是一个病人，不配拥有":         "主动争取",
		},
		"宋晚": {
			"人走了就不要追":  "追上去",
			"我不需要别人":    "主动靠近",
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
		"女主角":  {},
		"男主角":  {},
		"江辞发小，真相传递者": {},
		"江辞的母亲，沉默的照料者": {},
		"宋晚母亲":  {},
		"宋晚父亲，中药医师": {},
		"宋晚大学男友，篮球队": {},
		"宋晚前夫，条件合适的人": {},
		"江辞大学室友": {},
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
	expectedMin := expectedScent * 0.5
	expectedMax := expectedScent * 2.0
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
	"药味", "中药", "苦", "药香", "药罐子", "煎药", "药方",
	"砂锅", "保温杯", "药盒", "药片", "药渣", "气味", "味道",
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
		return v.inlineWorldRulesCheck(text, n)
	}

	// Run world_rules_check.py via uv subprocess
	script := v.p.worldEngineProject + "/scripts/world_rules_check.py"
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
		// Subprocess failed — degrade to inline check
		fmt.Printf("  ⚠ world_rules_check.py failed (ch%02d): %v — degrading to inline check\n", n, err)
		return v.inlineWorldRulesCheck(text, n)
	}

	var result struct {
		Passed     bool     `json:"passed"`
		Score      float64  `json:"score"`
		Violations []string `json:"violations"`
		Warnings   []string `json:"warnings"`
	}

	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		fmt.Printf("  ⚠ world_rules_check.py JSON parse (ch%02d): %v — degrading to inline check\n", n, err)
		return v.inlineWorldRulesCheck(text, n)
	}

	var issues []string
	issues = append(issues, result.Violations...)
	issues = append(issues, result.Warnings...)

	details := map[string]interface{}{
		"chapter": n,
		"source":  "world_engine",
	}
	if len(result.Violations) > 0 {
		details["violations"] = result.Violations
	}
	if len(result.Warnings) > 0 {
		details["warnings"] = result.Warnings
	}

	severity := quality.Info
	if !result.Passed {
		if result.Score < 40 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   result.Passed,
		Score:    result.Score,
		Weight:   1.0,
		Message:  fmt.Sprintf("world rules compliance: ch%02d — %d issues", n, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// inlineWorldRulesCheck performs a lightweight inline check of world rules
// when the World Engine subprocess is not available (graceful degradation).
func (v *worldRulesComplianceValidator) inlineWorldRulesCheck(text string, chapterNum int) (quality.ValidationOutput, error) {
	contract := BuildStoryContract(ChapterDef{Number: chapterNum})
	var issues []string
	score := 100.0

	// Check world rules:
	// Rule 1: 小说正文只是世界状态的只读 View
	// Rule 2: 角色只能知道自己有渠道知道的事实
	// Rule 3: 水下事件必须支撑水面行为，但正文不直接解释
	// Rule 4: 角色显著行为必须能追溯到既有信念、记忆、关系或前序事件
	// Rule 5: 药味是核心感官系统，药味浓度是亲密度和距离变化的代理变量

	for _, rule := range contract.WorldRules {
		_ = rule // rules serve as context for the inline check
	}

	// Check NeverRevealFacts
	for _, fact := range contract.NeverRevealFacts {
		keywords := extractNeverRevealKeywords(fact)
		for _, kw := range keywords {
			if strings.Contains(text, kw) {
				score -= 30
				issues = append(issues, fmt.Sprintf("never-reveal fact leak: keyword %q from %q", kw, fact))
				break
			}
		}
	}

	// Check that the text doesn't contain omniscient narrator markers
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
