package noveldomain

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// v0.8 Language Embodiment Diagnosis (语言体感诊断)
//
// Decomposes tragedy embodiment into 5 constituent dimensions per chapter:
//   - somatic (身体感): body-level pain/contact/temperature markers
//   - action (动作密度): characters doing, not narrating
//   - sensory (感官锚点): sensory anchors (sight, sound, smell, touch)
//   - embodied_psych (具身心理): psychology grounded in somatic experience
//   - explanation (解释 vs 感受): showing vs telling
//
// Unlike the ReaderHitMap (which measures emotional delivery deficit via hit-gap),
// this layer identifies WHY a chapter fails — which specific dimension is weakest.
//
// Priority ordering (different from hit-gap):
//   Primary: number of weak dimensions (more = worse)
//   Secondary: severity of weakest dimension (further below threshold = worse)
//   Tertiary: hit-gap (break ties)

const embodimentDiagnosisVersion = "v0.8"

// EmbodimentWeakness identifies a specific embodiment dimension as a bottleneck.
type EmbodimentWeakness string

const (
	WeakSomatic       EmbodimentWeakness = "somatic_weak"        // 身体感不足
	WeakAction        EmbodimentWeakness = "action_weak"         // 动作密度不够
	WeakSensory       EmbodimentWeakness = "sensory_weak"        // 感官锚点不足
	WeakEmbodiedPsych EmbodimentWeakness = "embodied_psych_weak" // 心理未具身
	WeakExplanation   EmbodimentWeakness = "explanation_excess"  // 解释多于感受
)

// ChapterEmbodimentDiagnosis captures the per-chapter embodiment breakdown.
type ChapterEmbodimentDiagnosis struct {
	Chapter           int                          `json:"chapter"`
	Title             string                       `json:"title"`
	HitGap            float64                      `json:"hit_gap"`
	EmbodimentScore   float64                      `json:"embodiment_score"`
	DimensionScores   map[EmbodimentWeakness]float64 `json:"dimension_scores"`
	WeakestDimensions []EmbodimentWeakness          `json:"weakest_dimensions"`
	RepairFocus       []string                     `json:"repair_focus"`
	RepairPriority    int                          `json:"repair_priority"`
}

// EmbodimentDiagnosisReport is the chapter-level language embodiment view.
type EmbodimentDiagnosisReport struct {
	Version         string                        `json:"version"`
	Chapters        []ChapterEmbodimentDiagnosis  `json:"chapters"`
	PriorityRepairs []ChapterEmbodimentDiagnosis  `json:"priority_repairs"`
	Summary         string                        `json:"summary"`
}

// ── Dimension thresholds ─────────────────────────────────────────────

const (
	somaticWeakThreshold       = 30.0
	actionWeakThreshold        = 30.0
	sensoryWeakThreshold       = 30.0
	embodiedPsychWeakThreshold = 30.0
	explanationWeakThreshold   = 50.0
)

// ── Dimension computation ────────────────────────────────────────────

// computeEmbodimentDimensionScores computes all 5 dimension scores (0-100,
// higher = better) from the style report or prose fallback.
func computeEmbodimentDimensionScores(ch ChapterDef, prose string, report *StyleConsistencyReport) map[EmbodimentWeakness]float64 {
	scores := make(map[EmbodimentWeakness]float64, 5)

	if report != nil {
		scores[WeakSomatic] = math.Min(100, report.SomaticDensity*200)
		scores[WeakAction] = math.Min(100, report.ActionDensity*200)
		scores[WeakSensory] = math.Min(100, report.SensoryDensity*200)

		// Embodied psychology: psychology grounded in somatic experience.
		if report.PsychologicalDensity > 0.02 && report.SomaticDensity > 0.02 {
			scores[WeakEmbodiedPsych] = math.Min(100, (report.SomaticDensity/report.PsychologicalDensity)*100)
		} else {
			scores[WeakEmbodiedPsych] = 50
		}

		// Explanation: inverse of explanation ratio.
		// Lower explanation ratio = more embodied = higher score.
		explRatio := computeExplanationRatio(ch, prose, report)
		scores[WeakExplanation] = math.Max(0, (1-explRatio)*100)
	} else {
		// Prose-only fallback.
		scores[WeakSomatic] = computeSomaticFromProse(prose)
		scores[WeakAction] = computeActionFromProse(prose)
		scores[WeakSensory] = computeSensoryFromProse(prose)
		scores[WeakEmbodiedPsych] = computeEmbodiedPsychFromProse(prose)

		explRatio := computeExplanationRatio(ch, prose, nil)
		scores[WeakExplanation] = math.Max(0, (1-explRatio)*100)
	}

	return scores
}

// computeSomaticFromProse estimates somatic density from pain marker frequency.
func computeSomaticFromProse(prose string) float64 {
	prose = strings.TrimSpace(prose)
	if prose == "" {
		return 30
	}
	runeCount := float64(len([]rune(prose)))
	if runeCount == 0 {
		return 30
	}
	bodyCount := float64(countBodyPainMarkers(prose))
	// ~2 pain markers per 1000 runes ≈ score 30
	rawDensity := bodyCount / runeCount * 1000
	score := math.Min(100, rawDensity*25)
	return score
}

// computeActionFromProse estimates action density from body-movement markers.
func computeActionFromProse(prose string) float64 {
	prose = strings.TrimSpace(prose)
	if prose == "" {
		return 30
	}
	runeCount := float64(len([]rune(prose)))
	if runeCount == 0 {
		return 30
	}
	// Reuse body pain markers as a rough proxy for action density.
	bodyCount := float64(countBodyPainMarkers(prose))
	rawDensity := bodyCount / runeCount * 1000
	score := math.Min(100, rawDensity*20)
	return score
}

// computeSensoryFromProse estimates sensory density from sensory marker frequency.
var embodimentSensoryMarkers = []string{
	"看", "见", "听", "闻", "味", "香", "臭",
	"冷", "热", "暖", "凉", "暗", "光", "影",
	"声音", "安静", "沉默", "气味", "味道",
}

func countSensoryMarkers(prose string) int {
	c := 0
	for _, m := range embodimentSensoryMarkers {
		c += strings.Count(prose, m)
	}
	return c
}

func computeSensoryFromProse(prose string) float64 {
	prose = strings.TrimSpace(prose)
	if prose == "" {
		return 30
	}
	runeCount := float64(len([]rune(prose)))
	if runeCount == 0 {
		return 30
	}
	sensoryCount := float64(countSensoryMarkers(prose))
	rawDensity := sensoryCount / runeCount * 1000
	score := math.Min(100, rawDensity*15)
	return score
}

// computeEmbodiedPsychFromProse estimates embodied psychology ratio from
// the balance of abstract vs body markers.
func computeEmbodiedPsychFromProse(prose string) float64 {
	prose = strings.TrimSpace(prose)
	if prose == "" {
		return 50
	}
	bodyCount := float64(countBodyPainMarkers(prose))
	abstractCount := float64(countAbstractTragedyMarkers(prose))
	if bodyCount+abstractCount == 0 {
		return 50
	}
	ratio := bodyCount / (bodyCount + abstractCount)
	return math.Min(100, ratio*100)
}

// ── Weakness identification ──────────────────────────────────────────

var weakThresholds = map[EmbodimentWeakness]float64{
	WeakSomatic:       somaticWeakThreshold,
	WeakAction:        actionWeakThreshold,
	WeakSensory:       sensoryWeakThreshold,
	WeakEmbodiedPsych: embodiedPsychWeakThreshold,
	WeakExplanation:   explanationWeakThreshold,
}

// identifyWeakestDimensions returns dimensions below threshold,
// sorted by severity (furthest below threshold first).
func identifyWeakestDimensions(scores map[EmbodimentWeakness]float64) []EmbodimentWeakness {
	var weak []EmbodimentWeakness
	for dim, score := range scores {
		threshold, ok := weakThresholds[dim]
		if ok && score < threshold {
			weak = append(weak, dim)
		}
	}
	sort.Slice(weak, func(i, j int) bool {
		si := scores[weak[i]]
		sj := scores[weak[j]]
		ti := weakThresholds[weak[i]]
		tj := weakThresholds[weak[j]]
		// Severity: how far below threshold (larger gap = worse)
		severityI := ti - si
		severityJ := tj - sj
		if severityI != severityJ {
			return severityI > severityJ
		}
		return weak[i] < weak[j]
	})
	return weak
}

// ── Repair guidance ──────────────────────────────────────────────────

var repairTexts = map[EmbodimentWeakness]string{
	WeakSomatic:       "缺身体锚点——疼痛/接触/体温等具体身体反应描写不足",
	WeakAction:        "缺动作密度——人物在叙述内心而不是在做具体动作",
	WeakSensory:       "缺感官细节——场景缺少气味/温度/光线/触觉等感官锚点",
	WeakEmbodiedPsych: "心理未落地——内心活动没有和身体感受绑定，偏抽象",
	WeakExplanation:   "解释多于呈现——用抽象归纳替代了动作和感官细节",
}

func generateRepairFocus(weakest []EmbodimentWeakness) []string {
	if len(weakest) == 0 {
		return nil
	}
	focus := make([]string, 0, len(weakest))
	for _, w := range weakest {
		if text, ok := repairTexts[w]; ok {
			focus = append(focus, text)
		}
	}
	return focus
}

// ── Summary generation ───────────────────────────────────────────────

func generateEmbodimentSummary(chapters []ChapterEmbodimentDiagnosis) string {
	if len(chapters) == 0 {
		return "无诊断数据"
	}

	weakCount := 0
	for _, ch := range chapters {
		if len(ch.WeakestDimensions) > 0 {
			weakCount++
		}
	}

	dimCounts := make(map[EmbodimentWeakness]int)
	for _, ch := range chapters {
		for _, dim := range ch.WeakestDimensions {
			dimCounts[dim]++
		}
	}

	var dimParts []string
	orderedDims := []EmbodimentWeakness{WeakSomatic, WeakAction, WeakSensory, WeakEmbodiedPsych, WeakExplanation}
	dimNames := map[EmbodimentWeakness]string{
		WeakSomatic:       "身体感",
		WeakAction:        "动作密度",
		WeakSensory:       "感官锚点",
		WeakEmbodiedPsych: "具身心理",
		WeakExplanation:   "解释过载",
	}
	for _, dim := range orderedDims {
		if count, ok := dimCounts[dim]; ok && count > 0 {
			dimParts = append(dimParts, fmt.Sprintf("%s=%d章", dimNames[dim], count))
		}
	}
	dimSummary := strings.Join(dimParts, ", ")

	summary := fmt.Sprintf("语言体感弱章：%d/%d章有至少一个体感维度低于阈值。维度分布：%s",
		weakCount, len(chapters), dimSummary)
	return summary
}

// ── Builder ──────────────────────────────────────────────────────────

// BuildEmbodimentDiagnosis is the main entry point. It produces a
// chapter-level embodiment diagnosis from style consistency data and prose.
func BuildEmbodimentDiagnosis(defs []ChapterDef, chapterTexts []string, review *StyleConsistencyReview) *EmbodimentDiagnosisReport {
	if len(defs) == 0 {
		return nil
	}

	r := &EmbodimentDiagnosisReport{
		Version:  embodimentDiagnosisVersion,
		Chapters: make([]ChapterEmbodimentDiagnosis, 0, len(defs)),
	}

	// Build style report lookup.
	styleLookup := make(map[int]*StyleConsistencyReport)
	if review != nil {
		for i := range review.ChapterReports {
			cp := review.ChapterReports[i]
			styleLookup[cp.Chapter] = &cp
		}
	}

	for i, ch := range defs {
		prose := ""
		if i < len(chapterTexts) {
			prose = chapterTexts[i]
		}

		styleReport := styleLookup[ch.Number]

		// Compute embodiment score from existing tragedy embodiment function.
		embodimentScore := computeTragedyEmbodiment(ch, prose, styleReport)

		// Compute hit gap.
		expectedWeight := computeExpectedWeight(ch)
		hitGap := math.Max(0, expectedWeight-embodimentScore)

		// Compute dimension scores.
		dimScores := computeEmbodimentDimensionScores(ch, prose, styleReport)

		// Identify weaknesses.
		weakest := identifyWeakestDimensions(dimScores)

		// Generate repair focus.
		repairFocus := generateRepairFocus(weakest)

		diagnosis := ChapterEmbodimentDiagnosis{
			Chapter:           ch.Number,
			Title:             ch.Title,
			HitGap:            round2(hitGap),
			EmbodimentScore:   round2(embodimentScore),
			DimensionScores:   dimScores,
			WeakestDimensions: weakest,
			RepairFocus:       repairFocus,
			RepairPriority:    0, // assigned after sorting
		}

		r.Chapters = append(r.Chapters, diagnosis)
	}

	// Build priority repairs: chapters with at least one weak dimension,
	// sorted by (weak count desc, weakest severity desc, hit-gap desc).
	var priority []ChapterEmbodimentDiagnosis
	for _, ch := range r.Chapters {
		if len(ch.WeakestDimensions) > 0 {
			priority = append(priority, ch)
		}
	}

	sort.Slice(priority, func(i, j int) bool {
		// Primary: more weak dimensions = worse.
		wi := len(priority[i].WeakestDimensions)
		wj := len(priority[j].WeakestDimensions)
		if wi != wj {
			return wi > wj
		}
		// Secondary: weakest dimension severity (furthest below threshold).
		sevI := weakestSeverity(priority[i].DimensionScores, priority[i].WeakestDimensions)
		sevJ := weakestSeverity(priority[j].DimensionScores, priority[j].WeakestDimensions)
		if sevI != sevJ {
			return sevI > sevJ
		}
		// Tertiary: hit-gap.
		if priority[i].HitGap != priority[j].HitGap {
			return priority[i].HitGap > priority[j].HitGap
		}
		return priority[i].Chapter < priority[j].Chapter
	})

	// Assign repair priority.
	for i := range priority {
		priority[i].RepairPriority = i + 1
	}
	r.PriorityRepairs = priority

	// Generate summary.
	r.Summary = generateEmbodimentSummary(r.Chapters)

	return r
}

// weakestSeverity returns how far the weakest dimension is below its threshold.
func weakestSeverity(scores map[EmbodimentWeakness]float64, weakest []EmbodimentWeakness) float64 {
	if len(weakest) == 0 {
		return 0
	}
	maxSeverity := 0.0
	for _, dim := range weakest {
		threshold, ok := weakThresholds[dim]
		if !ok {
			continue
		}
		score := scores[dim]
		severity := threshold - score
		if severity > maxSeverity {
			maxSeverity = severity
		}
	}
	return maxSeverity
}

// ── Helper ───────────────────────────────────────────────────────────
// round2 is defined in quality_evaluator.go

// ── Formatter ────────────────────────────────────────────────────────

// FormatEmbodimentDiagnosisShort returns a human-readable summary of the
// embodiment diagnosis suitable for CLI output.
func FormatEmbodimentDiagnosisShort(r *EmbodimentDiagnosisReport) string {
	if r == nil {
		return "Embodiment Diagnosis: no data\n"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Embodiment Diagnosis (%s)\n", r.Version)
	fmt.Fprintf(&b, "%s\n\n", r.Summary)

	if len(r.PriorityRepairs) == 0 {
		fmt.Fprintf(&b, "No weak dimensions found — all chapters meet embodiment thresholds.\n")
		return b.String()
	}

	fmt.Fprintf(&b, "Priority repair order (weak dimension count → severity → hit-gap):\n")
	for _, d := range r.PriorityRepairs {
		fmt.Fprintf(&b, "\n  %d. ch%02d %s (repair priority %d)\n", d.RepairPriority, d.Chapter, d.Title, d.RepairPriority)
		fmt.Fprintf(&b, "     HitGap=%.0f EmbodimentScore=%.0f\n", d.HitGap, d.EmbodimentScore)
		fmt.Fprintf(&b, "     Weak dimensions (%d):\n", len(d.WeakestDimensions))

		dimNames := map[EmbodimentWeakness]string{
			WeakSomatic:       "身体感",
			WeakAction:        "动作密度",
			WeakSensory:       "感官锚点",
			WeakEmbodiedPsych: "具身心理",
			WeakExplanation:   "解释过载",
		}
		for _, dim := range d.WeakestDimensions {
			score := d.DimensionScores[dim]
			threshold := weakThresholds[dim]
			name := dimNames[dim]
			if name == "" {
				name = string(dim)
			}
			fmt.Fprintf(&b, "       - %s: %.0f/100 (threshold %.0f, gap %.0f)\n", name, score, threshold, threshold-score)
		}

		if len(d.RepairFocus) > 0 {
			fmt.Fprintf(&b, "     Repair focus:\n")
			for _, rf := range d.RepairFocus {
				fmt.Fprintf(&b, "       - %s\n", rf)
			}
		}
	}

	return b.String()
}
