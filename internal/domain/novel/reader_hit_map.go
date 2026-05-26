package noveldomain

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"
)

// v0.7 Reader Hit Map
//
// Core question: "读者会不会被击中？" — which chapters make the reader
// actually FEEL the tragedy, and which ones just EXPLAIN it?
//
// Three hit types:
//   - pain_point (发疼点): reader feels emotional pain IN the moment
//   - delayed_hit (延迟命中点): retroactive pain that emerges when later
//     information reframes this chapter
//   - immersion_break (出戏点): prose that pulls the reader out, replacing
//     embodied experience with explanation
//
// The ReaderHitMap is NOT a new evaluator or hard gate. It's a diagnostic
// view that answers: "which chapters are structurally sound but
// emotionally flat — and why?"

const readerHitMapVersion = "v0.7"

// HitCategory classifies the type of reader experience (or lack thereof).
type HitCategory string

const (
	HitPainPoint      HitCategory = "pain_point"       // 发疼点
	HitDelayedHit     HitCategory = "delayed_hit"      // 延迟命中点
	HitImmersionBreak HitCategory = "immersion_break"  // 出戏点
)

// ChapterHitProfile captures how well a chapter embodies tragedy vs
// explains it. The key metric is ReaderHitGap: the distance between what
// a chapter SHOULD deliver emotionally and what it actually delivers.
type ChapterHitProfile struct {
	Chapter           int          `json:"chapter"`
	Title             string       `json:"title"`
	Score             float64      `json:"score"`
	TragedyEmbodiment float64      `json:"tragedy_embodiment"`
	PainSignalDensity float64      `json:"pain_signal_density"`
	ExplanationRatio  float64      `json:"explanation_ratio"`
	ExpectedWeight    float64      `json:"expected_weight"`
	ReaderHitGap      float64      `json:"reader_hit_gap"`
	HitTypesPresent   []HitCategory `json:"hit_types_present"`
	HitTypesMissing   []HitCategory `json:"hit_types_missing"`
	GapAnalysis       string       `json:"gap_analysis,omitempty"`
}

// ReaderHitMap is the chapter-level reader-hit view.
// It answers: which chapters hurt, which don't, and why.
type ReaderHitMap struct {
	Version               string               `json:"version"`
	Chapters              []ChapterHitProfile   `json:"chapters"`
	EmotionalWeakChapters []ChapterHitProfile   `json:"emotional_weak_chapters"`
	SortByHitGap          []int                `json:"sort_by_hit_gap"`
}

// ── Expected weight ────────────────────────────────────────────────

var beatTypeWeight = map[string]float64{
	"meeting":        30, // 初遇 — light by design
	"resonance":      40, // 共鸣 — warming
	"undercurrent":   50, // 暗流 — quiet weight
	"warmth":         35, // 温暖 — lighter
	"first_retreat":  55, // 第一次退缩 — first real pain
	"decisive_miss":  80, // 决定性错过 — should hit hard
	"pretend_normal": 45, // 假装正常 — tension without release
	"separate_lives": 55, // 平行生活 — chronic ache
	"look_back":      70, // 回望 — quiet devastation
	"second_retreat": 70, // 第二次退缩 — confirming loss
	"release":        65, // 释放/揭示 — catharsis
}

func computeExpectedWeight(ch ChapterDef) float64 {
	weight := beatTypeWeight[ch.BeatType]
	if weight == 0 {
		weight = 50
	}
	// Later volumes carry heavier expectations.
	volFactor := 1.0 + float64(ch.VolumeNum-1)*0.12
	// Chapters that resolve plot threads should hit harder.
	resolvedCount := 0
	for _, pt := range ch.PlotThreads {
		if pt.Status == "resolved" {
			resolvedCount++
		}
	}
	result := weight*volFactor + float64(resolvedCount)*10
	if result > 100 {
		result = 100
	}
	return result
}

// ── Pain signal detection ──────────────────────────────────────────

// bodyPainMarkers signal embodied physical/emotional pain in prose.
// These anchor tragedy in the body rather than in abstractions.
var bodyPainMarkers = []string{
	"疼", "痛", "按", "胸口", "心口", "咳", "喘", "呼吸",
	"握", "攥", "手指", "掌心", "眼眶", "眼泪", "低头",
	"转身", "停住", "发冷", "发热", "喉咙", "肩膀",
	"淋", "雨",
}

// abstractTragedyMarkers signal explaining tragedy rather than embodying it.
// High density of these = the prose TELLS about tragedy instead of making
// the reader feel it.
var abstractTragedyMarkers = []string{
	"其实", "虽然", "但是", "可是", "然而",
	"命运", "注定", "遗憾", "难过", "悲伤",
	"如果", "要是", "假如",
	"想", "觉得", "感到",
	"知道", "明白", "理解", "以为", "认为",
}

func countBodyPainMarkers(prose string) int {
	c := 0
	for _, m := range bodyPainMarkers {
		c += strings.Count(prose, m)
	}
	return c
}

func countAbstractTragedyMarkers(prose string) int {
	c := 0
	for _, m := range abstractTragedyMarkers {
		c += strings.Count(prose, m)
	}
	return c
}

// computePainSignalDensity returns 0-100: density of embodied pain markers
// in the prose, normalized per 1000 runes.
func computePainSignalDensity(prose string) float64 {
	prose = strings.TrimSpace(prose)
	runeCount := float64(utf8.RuneCountInString(prose))
	if runeCount == 0 {
		return 0
	}
	bodyCount := float64(countBodyPainMarkers(prose))
	// ~2 pain markers per 1000 runes ≈ score 50
	rawDensity := bodyCount / runeCount * 1000
	score := rawDensity * 25
	if score > 100 {
		score = 100
	}
	return score
}

// ── Explanation ratio (telling vs showing) ─────────────────────────

func computeExplanationRatio(ch ChapterDef, prose string, report *StyleConsistencyReport) float64 {
	// When a style report is available, use psych density adjusted for somatic anchor.
	if report != nil {
		narrativeAbstract := report.PsychologicalDensity*0.6 + report.NarrativeDistanceDrift*0.4
		// If somatic density provides a body anchor, the psychology is embodied, not abstract.
		if report.SomaticDensity > 0.03 && report.PsychologicalDensity > 0 {
			embodiedRatio := report.SomaticDensity / report.PsychologicalDensity
			if embodiedRatio >= 1.0 {
				return 0 // fully embodied
			}
			narrativeAbstract *= (1.0 - embodiedRatio)
		}
		return math.Min(1.0, narrativeAbstract)
	}

	// Fallback: prose-only estimation.
	prose = strings.TrimSpace(prose)
	if prose == "" {
		return 0.5
	}
	runeCount := float64(utf8.RuneCountInString(prose))
	if runeCount == 0 {
		return 0.5
	}
	bodyCount := float64(countBodyPainMarkers(prose))
	abstractCount := float64(countAbstractTragedyMarkers(prose))
	ratio := abstractCount / (abstractCount + bodyCount + 1)
	return math.Min(1.0, ratio)
}

// ── Tragedy embodiment ─────────────────────────────────────────────

func computeTragedyEmbodiment(ch ChapterDef, prose string, report *StyleConsistencyReport) float64 {
	if report != nil {
		return computeEmbodimentFromReport(report)
	}
	return computeEmbodimentFromProse(prose)
}

func computeEmbodimentFromReport(r *StyleConsistencyReport) float64 {
	somatic := r.SomaticDensity * 100 * 0.30
	sensory := r.SensoryDensity * 100 * 0.25
	action := r.ActionDensity * 100 * 0.15
	// Embodied psychology: psychology that has a somatic anchor is good;
	// unanchored psychology is explaining.
	embodiedPsych := 0.0
	if r.PsychologicalDensity > 0.02 && r.SomaticDensity > 0.02 {
		embodiedRatio := math.Min(1.0, r.SomaticDensity/r.PsychologicalDensity)
		embodiedPsych = math.Min(100, r.PsychologicalDensity*100) * 0.15 * embodiedRatio
	}
	fatiguePenalty := r.LanguageFatigue * 40
	driftPenalty := r.NarrativeDistanceDrift * 30

	score := somatic + sensory + action + embodiedPsych - fatiguePenalty - driftPenalty
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return score
}

func computeEmbodimentFromProse(prose string) float64 {
	prose = strings.TrimSpace(prose)
	if prose == "" {
		return 30
	}
	runeCount := float64(utf8.RuneCountInString(prose))
	if runeCount == 0 {
		return 30
	}
	bodyCount := float64(countBodyPainMarkers(prose))
	abstractCount := float64(countAbstractTragedyMarkers(prose))
	embodimentRatio := bodyCount / (bodyCount + abstractCount + 1)
	score := embodimentRatio * 50
	bodyDensity := bodyCount / runeCount * 1000
	score += math.Min(30, bodyDensity*15)
	if score > 100 {
		score = 100
	}
	return score
}

// ── Hit category detection ─────────────────────────────────────────

func detectHitCategories(ch ChapterDef, prose string, report *StyleConsistencyReport) (present, missing []HitCategory) {
	runeCount := utf8.RuneCountInString(strings.TrimSpace(prose))
	bodyCount := countBodyPainMarkers(prose)
	expectedWeight := computeExpectedWeight(ch)
	shouldBeHeavy := expectedWeight >= 55

	// Pain point: body-level pain markers present in prose.
	hasPain := runeCount > 0 && float64(bodyCount)/float64(runeCount)*1000 > 0.6
	if report != nil {
		if report.SomaticDensity > 0.08 {
			hasPain = true
		}
	}
	if hasPain {
		present = append(present, HitPainPoint)
	} else if shouldBeHeavy {
		missing = append(missing, HitPainPoint)
	}

	// Delayed hit: the chapter plants something the reader will feel later.
	hasDelayed := false
	for _, fs := range ch.Foreshadowing {
		if fs.Status == "planted" || fs.Status == "reinforced" {
			hasDelayed = true
			break
		}
	}
	if !hasDelayed {
		// Chapters known to carry dramatic irony (reader knows more).
		ironyChapters := map[int]bool{5: true, 11: true, 12: true, 19: true, 24: true}
		if ironyChapters[ch.Number] {
			hasDelayed = true
		}
	}
	if hasDelayed {
		present = append(present, HitDelayedHit)
	}

	// Immersion break: prose features that pull the reader out.
	hasBreak := false
	if report != nil {
		if report.LanguageFatigue > 0.35 || report.NarrativeDistanceDrift > 0.6 || report.RepetitionRisk > 0.3 {
			hasBreak = true
		}
	}
	if !hasBreak && runeCount > 0 {
		abstractCount := countAbstractTragedyMarkers(prose)
		if float64(abstractCount)/float64(bodyCount+1) > 3.0 {
			hasBreak = true
		}
	}
	if hasBreak {
		present = append(present, HitImmersionBreak)
	}

	return present, missing
}

// ── Gap analysis text ─────────────────────────────────────────────

func generateGapAnalysis(ch ChapterDef, embodiment float64, explanationRatio float64, present, missing []HitCategory, expectedWeight float64) string {
	var parts []string

	if expectedWeight >= 55 {
		for _, m := range missing {
			switch m {
			case HitPainPoint:
				if embodiment < 40 {
					parts = append(parts, "应该发疼但未命中——散文未把悲剧意识变成身体经验")
				} else if explanationRatio > 0.5 {
					parts = append(parts, "应该发疼但未命中——过多解释替代了动作和感官细节")
				} else {
					parts = append(parts, "应该发疼但强度不足——已有身体锚点但仍不够")
				}
			}
		}
	}

	if explanationRatio > 0.6 && embodiment < 50 {
		parts = append(parts, "偏向解释悲剧而非体现悲剧——抽象描述多于感官动作")
	}

	for _, p := range present {
		if p == HitImmersionBreak {
			parts = append(parts, "存在出戏点——语言疲劳/叙事距离漂移/抽象过多")
		}
	}

	if len(parts) == 0 {
		if embodiment < 30 {
			parts = append(parts, "散文层面未体现悲剧气质")
		} else if expectedWeight >= 55 && embodiment < 60 {
			parts = append(parts, "有悲剧气质但未充分落实到身体经验")
		} else {
			parts = append(parts, "工程上成立，但读者可能未被情感命中")
		}
	}

	return strings.Join(parts, "；")
}

// ── main builder ──────────────────────────────────────────────────

// BuildReaderHitMap is the main entry point. It produces a deterministic
// chapter-level reader-hit view from the quality report and prose texts.
func BuildReaderHitMap(report NovelQualityReport, defs []ChapterDef, chapterTexts []string, review *StyleConsistencyReview) *ReaderHitMap {
	if len(defs) == 0 {
		return nil
	}

	m := &ReaderHitMap{
		Version:  readerHitMapVersion,
		Chapters: make([]ChapterHitProfile, 0, len(defs)),
	}

	// Build score lookup from the quality report's chapter results.
	scoreMap := make(map[int]float64, len(report.Chapters))
	for _, c := range report.Chapters {
		scoreMap[c.Chapter] = c.Score
	}

	// Build style report lookup.
	styleLookup := make(map[int]*StyleConsistencyReport)
	if review != nil {
		for _, r := range review.ChapterReports {
			cp := r
			styleLookup[r.Chapter] = &cp
		}
	}

	gapThreshold := 15.0

	for i, ch := range defs {
		prose := ""
		if i < len(chapterTexts) {
			prose = chapterTexts[i]
		}

		score := scoreMap[ch.Number]
		expectedWeight := computeExpectedWeight(ch)
		styleReport := styleLookup[ch.Number]
		embodiment := computeTragedyEmbodiment(ch, prose, styleReport)
		painDensity := computePainSignalDensity(prose)
		explRatio := computeExplanationRatio(ch, prose, styleReport)
		hitGap := math.Max(0, expectedWeight-embodiment)

		present, missing := detectHitCategories(ch, prose, styleReport)
		gapAnalysis := generateGapAnalysis(ch, embodiment, explRatio, present, missing, expectedWeight)

		profile := ChapterHitProfile{
			Chapter:           ch.Number,
			Title:             ch.Title,
			Score:             score,
			TragedyEmbodiment: round2(embodiment),
			PainSignalDensity: round2(painDensity),
			ExplanationRatio:  round2(explRatio * 100),
			ExpectedWeight:    round2(expectedWeight),
			ReaderHitGap:      round2(hitGap),
			HitTypesPresent:   present,
			HitTypesMissing:   missing,
			GapAnalysis:       gapAnalysis,
		}
		m.Chapters = append(m.Chapters, profile)

		if hitGap >= gapThreshold {
			m.EmotionalWeakChapters = append(m.EmotionalWeakChapters, profile)
		}
	}

	// Sort emotional weak chapters by hit gap descending (worst first).
	sort.Slice(m.EmotionalWeakChapters, func(i, j int) bool {
		if m.EmotionalWeakChapters[i].ReaderHitGap != m.EmotionalWeakChapters[j].ReaderHitGap {
			return m.EmotionalWeakChapters[i].ReaderHitGap > m.EmotionalWeakChapters[j].ReaderHitGap
		}
		return m.EmotionalWeakChapters[i].Chapter < m.EmotionalWeakChapters[j].Chapter
	})

	// Build full sort order by hit gap descending.
	type chapGap struct {
		num int
		gap float64
	}
	sorted := make([]chapGap, len(m.Chapters))
	for i, p := range m.Chapters {
		sorted[i] = chapGap{p.Chapter, p.ReaderHitGap}
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].gap != sorted[j].gap {
			return sorted[i].gap > sorted[j].gap
		}
		return sorted[i].num < sorted[j].num
	})
	m.SortByHitGap = make([]int, len(sorted))
	for i, s := range sorted {
		m.SortByHitGap[i] = s.num
	}

	return m
}

// FormatHitMapShort returns a human-readable summary of the reader hit map
// suitable for CLI output.
func FormatHitMapShort(m *ReaderHitMap) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Reader Hit Map (%s)\n", m.Version)
	fmt.Fprintf(&b, "All chapters sorted by hit gap (worst first):\n")
	fmt.Fprintf(&b, "ch\tembodiment\texpected\thit-gap\texplain\tpain\tscore\tgap analysis\n")

	// Build chapter-number to profile lookup (chapters may be non-sequential).
	chByNum := make(map[int]ChapterHitProfile, len(m.Chapters))
	for _, p := range m.Chapters {
		chByNum[p.Chapter] = p
	}
	for _, num := range m.SortByHitGap {
		p, ok := chByNum[num]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "ch%02d\t%.0f\t%.0f\t%.0f\t%.0f\t%.0f\t%.1f",
			p.Chapter, p.TragedyEmbodiment, p.ExpectedWeight, p.ReaderHitGap,
			p.ExplanationRatio, p.PainSignalDensity, p.Score)

		// Mark missing pain points.
		for _, m := range p.HitTypesMissing {
			if m == HitPainPoint {
				fmt.Fprintf(&b, "\t⚠ MISSING pain_point")
			}
		}
		if len(p.HitTypesMissing) == 0 && p.ReaderHitGap > 0 {
			fmt.Fprintf(&b, "\t✓ has all expected hit types")
		} else if p.ReaderHitGap == 0 {
			fmt.Fprintf(&b, "\t✓ fully embodied")
		}
		fmt.Fprintf(&b, "\n")
	}

	if len(m.EmotionalWeakChapters) > 0 {
		fmt.Fprintf(&b, "\nEmotional weak chapters (hit gap ≥ 15):\n")
		for _, p := range m.EmotionalWeakChapters {
			fmt.Fprintf(&b, "  %d. ch%02d %s — gap=%.0f (expect %.0f, embody %.0f)\n",
				p.Chapter, p.Chapter, p.Title, p.ReaderHitGap, p.ExpectedWeight, p.TragedyEmbodiment)
			fmt.Fprintf(&b, "     %s\n", p.GapAnalysis)
		}
	} else {
		fmt.Fprintf(&b, "\nNo emotional weak chapters (all hit gaps < 15)\n")
	}

	fmt.Fprintf(&b, "\nPriority repair order (by hit gap ÷ why):\n")
	for i, p := range m.EmotionalWeakChapters {
		fmt.Fprintf(&b, "  %d. ch%02d %s: %s\n", i+1, p.Chapter, p.Title, p.GapAnalysis)
	}

	return b.String()
}
