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
	crIssues := checkCausalReferences(text, chapterNum)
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
	var forbiddenFromWE []ForbiddenFact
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
			// Context window: extract ±60 runes around the match
			runes := []rune(text)
			ctxStart := idx
			if ctxStart > 60 {
				ctxStart -= 60
			} else {
				ctxStart = 0
			}
			ctxEnd := idx + len([]rune(kw)) + 60
			if ctxEnd > len(runes) {
				ctxEnd = len(runes)
			}
			contextWindow := string(runes[ctxStart:ctxEnd])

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
				// Context window: check if other secrets from same character cluster nearby
				runes := []rune(text)
				ctxStart := idx
				if ctxStart > 60 {
					ctxStart -= 60
				} else {
					ctxStart = 0
				}
				ctxEnd := idx + len([]rune(secret)) + 60
				if ctxEnd > len(runes) {
					ctxEnd = len(runes)
				}
				contextWindow := string(runes[ctxStart:ctxEnd])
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
func countForbiddenFactCluster(text, matchedStmt string, allFacts []ForbiddenFact) int {
	idx := strings.Index(text, matchedStmt)
	if idx < 0 {
		return 0
	}
	runes := []rune(text)
	ctxStart := idx
	if ctxStart > 60 {
		ctxStart -= 60
	} else {
		ctxStart = 0
	}
	ctxEnd := idx + len([]rune(matchedStmt)) + 60
	if ctxEnd > len(runes) {
		ctxEnd = len(runes)
	}
	contextWindow := string(runes[ctxStart:ctxEnd])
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
func checkCausalReferences(text string, chapterNum int) []string {
	var issues []string
	if chapterNum < 1 || chapterNum > len(AllChapters) {
		return nil
	}
	ch := AllChapters[chapterNum-1]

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
		if chapterNum-2 >= 0 && chapterNum-2 < len(AllChapters) {
			for _, kd := range AllChapters[chapterNum-2].KeyDetails {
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
		// For ch02+, check if any prior event term appears within ±80 runes
		runes := []rune(text)
		ctxStart := markerIdx
		if ctxStart > 80 {
			ctxStart -= 80
		} else {
			ctxStart = 0
		}
		ctxEnd := markerIdx + len([]rune(marker)) + 80
		if ctxEnd > len(runes) {
			ctxEnd = len(runes)
		}
		contextWindow := string(runes[ctxStart:ctxEnd])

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
	idx := len([]rune(text[:byteIdx])) // convert byte index to rune index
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
			"我会拖慢她":     "追她",
			"她好了就不需要我了": "表白",
			"我是一个病人，不配拥有": "主动争取",
		},
		"宋晚": {
			"人走了就不要追": "追上去",
			"我不需要别人":   "主动靠近",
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
