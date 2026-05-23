package noveldomain

import (
	"context"
	"fmt"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// ═══════════════════════════════════════════════════════════════
// NearMissEvent — 错位美学事件
//
// Tracks spatial/temporal near-miss moments where two characters
// are physically close but miss each other, creating dramatic irony
// that is only resolved in the revelation chapter (ch24).
// ═══════════════════════════════════════════════════════════════

type NearMissEvent struct {
	ID                string   // "station_miss", "baota_road_miss", "wedding_miss"
	LabelCN           string   // "车站错过", "宝塔路错过", "婚礼错过"
	ChapterNum        int      // 发生章: ch12, ch17, ch18
	POV               string   // POV
	CharacterA        string   // "宋晚"
	CharacterB        string   // "江辞"
	Location          string   // "客运站", "宝塔路", "酒店"
	TimeOverlap       string   // "同时", "同一天不同时段"
	SpatialGap        string   // "柱子后面（约30米）", "同一条路隔几小时", "酒店对面（约40米）"
	MissKeywords      []string // "没看见", "没走到", "隔了", "不知道", "没露面"
	ProximityKeywords []string // 空间接近信号
	RevealedIn        int      // 24
	RevealKeywords    []string // "柱子后面送她", "回头看的那一眼", "酒店对面淋雨", "婚礼那天"
	Status            string   // "introduced", "resolved"
}

// predefinedNearMissEvents returns the 3 canonical near-miss events.
func predefinedNearMissEvents() []NearMissEvent {
	return []NearMissEvent{
		{
			ID:          "station_miss",
			LabelCN:     "车站错过",
			ChapterNum:  12,
			POV:         "宋晚",
			CharacterA:  "宋晚",
			CharacterB:  "江辞",
			Location:    "客运站",
			TimeOverlap: "同时",
			SpatialGap:  "柱子后面（约30米）",
			MissKeywords: []string{
				"没看见", "不知道", "没走到", "柱子后面", "没露面",
			},
			ProximityKeywords: []string{
				"柱子后面", "候车室", "客运站", "安检门", "大巴车", "靠窗", "回头",
			},
			RevealedIn: 24,
			RevealKeywords: []string{
				"柱子后面送她", "回头看的那一眼", "车站", "那天早上",
			},
			Status: "introduced",
		},
		{
			ID:          "baota_road_miss",
			LabelCN:     "宝塔路错过",
			ChapterNum:  17,
			POV:         "宋晚+江辞",
			CharacterA:  "宋晚",
			CharacterB:  "江辞",
			Location:    "宝塔路",
			TimeOverlap: "同一天不同时段",
			SpatialGap:  "同一条路隔几小时",
			MissKeywords: []string{
				"没看见", "隔了", "不知道", "如果", "没发消息",
			},
			ProximityKeywords: []string{
				"宝塔路", "梧桐树", "大巴车", "车窗", "下课", "低头",
			},
			RevealedIn: 24,
			RevealKeywords: []string{
				"宝塔路", "同一条路", "隔了几个小时", "那天",
			},
			Status: "introduced",
		},
		{
			ID:          "wedding_miss",
			LabelCN:     "婚礼错过",
			ChapterNum:  18,
			POV:         "宋晚+江辞",
			CharacterA:  "宋晚",
			CharacterB:  "江辞",
			Location:    "酒店",
			TimeOverlap: "同时",
			SpatialGap:  "酒店对面（约40米）",
			MissKeywords: []string{
				"没看见", "不知道", "没露面", "对面", "没带伞",
			},
			ProximityKeywords: []string{
				"酒店对面", "雨", "签到台", "红包", "婚礼", "淋雨", "四十米",
			},
			RevealedIn: 24,
			RevealKeywords: []string{
				"酒店对面淋雨", "婚礼那天", "红包", "没带伞",
			},
			Status: "introduced",
		},
	}
}

// ═══════════════════════════════════════════════════════════════
// nearMissValidator (P4 — 错位美学追踪)
//
// Two paths:
//
//	Path A — generation chapters (ch12, 17, 18):
//	  1. ProximityPresence: ProximityKeywords coverage ≥50%
//	  2. MissAwareness: MissKeywords coverage ≥60%
//	  3. NoDirectReveal: no omniscient reveal markers
//	  4. TensionEffect: miss feeling has tension markers
//
//	Path B — revelation chapter (ch24):
//	  1. RevealCoverage: ≥70% near-miss events explicitly revealed
//	  2. CognitiveClosure: ≥2 cognitive closure markers
//
// Cross-chapter protection: ch13-ch23 must not use reveal keywords.
// Weight=0.5, Sev=Warn (non-blocking).
// ═══════════════════════════════════════════════════════════════

type nearMissValidator struct{ p *Plugin }

func (v *nearMissValidator) Name() string { return "near_miss" }

func (v *nearMissValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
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

	events := predefinedNearMissEvents()

	// ── Cross-chapter protection (ch13-ch23): no reveal keywords ──
	if n > 12 && n < 24 {
		return v.checkCrossChapterProtection(text, n, events)
	}

	// ── Path A: generation chapters (ch12, 17, 18) ──
	if n == 12 || n == 17 || n == 18 {
		return v.checkPathAGeneration(text, n, events)
	}

	// ── Path B: revelation chapter (ch24) ──
	if n == 24 {
		return v.checkPathBRevelation(text, n, events)
	}

	// ── Other chapters: skip ──
	return quality.ValidationOutput{
		Passed: true, Score: 100, Weight: 0.5,
		Message:  fmt.Sprintf("near miss: ch%02d — no near-miss events, skip", n),
		Severity: quality.Info,
	}, nil
}

// ── Path A: Generation Chapter Checks ──

func (v *nearMissValidator) checkPathAGeneration(text string, chapterNum int, events []NearMissEvent) (quality.ValidationOutput, error) {
	// Find the event for this chapter
	var event *NearMissEvent
	for i := range events {
		if events[i].ChapterNum == chapterNum {
			event = &events[i]
			break
		}
	}
	if event == nil {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message:  fmt.Sprintf("near miss: ch%02d — no event definition, skip", chapterNum),
			Severity: quality.Info,
		}, nil
	}

	var issues []string
	score := 100.0

	// Check 1: ProximityPresence — ProximityKeywords coverage ≥50%
	proxCovered := 0
	for _, kw := range event.ProximityKeywords {
		if strings.Contains(text, kw) {
			proxCovered++
		}
	}
	proxCoverage := float64(proxCovered) / float64(len(event.ProximityKeywords))
	if proxCoverage < 0.5 {
		score -= 25
		issues = append(issues, fmt.Sprintf(
			"proximity: %q ProximityKeywords coverage %.0f%% below 50%% (%d/%d)",
			event.LabelCN, proxCoverage*100, proxCovered, len(event.ProximityKeywords)))
	}

	// Check 2: MissAwareness — MissKeywords coverage ≥60%
	missCovered := 0
	for _, kw := range event.MissKeywords {
		if strings.Contains(text, kw) {
			missCovered++
		}
	}
	missCoverage := float64(missCovered) / float64(len(event.MissKeywords))
	if missCoverage < 0.6 {
		score -= 25
		issues = append(issues, fmt.Sprintf(
			"miss awareness: %q MissKeywords coverage %.0f%% below 60%% (%d/%d)",
			event.LabelCN, missCoverage*100, missCovered, len(event.MissKeywords)))
	}

	// Check 3: NoDirectReveal — no omniscient reveal markers
	omniscientRevealMarkers := []string{
		"他不知道的是", "她不知道的是", "他永远不会知道", "她永远不会知道",
		"如果当时他知道", "如果当时她知道", "多年以后他才知道", "多年以后她才知道",
		"那时候他不知道", "那时候她不知道",
	}
	for _, marker := range omniscientRevealMarkers {
		if strings.Contains(text, marker) {
			score -= 20
			issues = append(issues, fmt.Sprintf(
				"no direct reveal: %q contains omniscient reveal marker %q",
				event.LabelCN, marker))
			break
		}
	}

	// Check 4: TensionEffect — miss markers have tension nearby
	tensionFound := false
	for _, missKw := range event.MissKeywords {
		if !strings.Contains(text, missKw) {
			continue
		}
		if hasNearbyTensionMarker(text, missKw) {
			tensionFound = true
			break
		}
	}
	// Also check proximity keywords for tension
	if !tensionFound {
		for _, proxKw := range event.ProximityKeywords {
			if !strings.Contains(text, proxKw) {
				continue
			}
			if hasNearbyTensionMarker(text, proxKw) {
				tensionFound = true
				break
			}
		}
	}
	if !tensionFound {
		score -= 15
		issues = append(issues, fmt.Sprintf(
			"tension: %q miss cues lack tension/contrast markers in surrounding text",
			event.LabelCN))
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":        chapterNum,
		"event":          event.LabelCN,
		"path":           "A (generation)",
		"prox_coverage":  fmt.Sprintf("%.0f%%", proxCoverage*100),
		"miss_coverage":  fmt.Sprintf("%.0f%%", missCoverage*100),
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		severity = quality.SeverityWarn
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("near miss (path A): ch%02d %q — %d issues", chapterNum, event.LabelCN, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ── Path B: Revelation Chapter Checks ──

func (v *nearMissValidator) checkPathBRevelation(text string, chapterNum int, events []NearMissEvent) (quality.ValidationOutput, error) {
	var issues []string
	score := 100.0

	// Check 1: RevealCoverage — ≥70% near-miss events explicitly revealed
	// An event is "revealed" if ≥50% of its RevealKeywords appear in text
	revealedCount := 0
	for _, event := range events {
		revealMatch := 0
		for _, kw := range event.RevealKeywords {
			if strings.Contains(text, kw) {
				revealMatch++
			}
		}
		revealCoverage := float64(revealMatch) / float64(len(event.RevealKeywords))
		if revealCoverage >= 0.5 {
			revealedCount++
		}
	}
	revealRatio := float64(revealedCount) / float64(len(events))
	if revealRatio < 0.7 {
		score -= 35
		issues = append(issues, fmt.Sprintf(
			"reveal coverage: only %d/%d near-miss events explicitly revealed (%.0f%%, below 70%%)",
			revealedCount, len(events), revealRatio*100))
	}

	// Check 2: CognitiveClosure — ≥2 cognitive closure markers
	closureMarkers := []string{
		"才知道", "原来", "那时候", "那天", "后来才知道",
		"终于知道", "这才知道", "才明白", "恍然大悟",
	}
	closureCount := 0
	for _, marker := range closureMarkers {
		if strings.Contains(text, marker) {
			closureCount++
		}
	}
	if closureCount < 2 {
		score -= 20
		issues = append(issues, fmt.Sprintf(
			"cognitive closure: only %d closure markers found (below 2 required)", closureCount))
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":        chapterNum,
		"path":           "B (revelation)",
		"revealed_count": revealedCount,
		"total_events":   len(events),
		"reveal_ratio":   fmt.Sprintf("%.0f%%", revealRatio*100),
		"closure_markers": closureCount,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		severity = quality.SeverityWarn
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("near miss (path B): ch%02d — %d/%d events revealed, %d closure markers, %d issues",
			chapterNum, revealedCount, len(events), closureCount, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ── Cross-chapter Protection (ch13-ch23) ──

func (v *nearMissValidator) checkCrossChapterProtection(text string, chapterNum int, events []NearMissEvent) (quality.ValidationOutput, error) {
	var issues []string
	score := 100.0

	for _, event := range events {
		// Only check events that have already been introduced but not yet revealed
		if event.ChapterNum >= chapterNum {
			continue // this event hasn't happened yet
		}
		if event.RevealedIn <= chapterNum {
			continue // already in or past the reveal chapter
		}
		// ch12+1 to ch24-1: check for reveal keywords
		for _, kw := range event.RevealKeywords {
			if strings.Contains(text, kw) {
				score -= 20
				issues = append(issues, fmt.Sprintf(
					"cross-chapter leak: ch%02d text contains reveal keyword %q for %q (reveal chapter: %d)",
					chapterNum, kw, event.LabelCN, event.RevealedIn))
				break // one issue per event
			}
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter": chapterNum,
		"path":    "cross-chapter protection",
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		severity = quality.SeverityWarn
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("near miss (protection): ch%02d — %d leaks", chapterNum, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ── Helpers ──

// hasNearbyTensionMarker checks if any tension/contrast marker appears within
// ±80 runes of a keyword in the text.
func hasNearbyTensionMarker(text, keyword string) bool {
	byteIdx := strings.Index(text, keyword)
	if byteIdx < 0 {
		return false
	}
	runes := []rune(text)
	runeIdx := len([]rune(text[:byteIdx]))
	ctxStart := runeIdx - 80
	if ctxStart < 0 {
		ctxStart = 0
	}
	ctxEnd := runeIdx + len([]rune(keyword)) + 80
	if ctxEnd > len(runes) {
		ctxEnd = len(runes)
	}
	contextWindow := string(runes[ctxStart:ctxEnd])
	for _, marker := range tensionMarkers {
		if strings.Contains(contextWindow, marker) {
			return true
		}
	}
	return false
}
