package noveldomain

import (
	"fmt"
	"sort"
)

// v1.0.1-P1 Centralized diagnostic constants and thresholds.
//
// ALL diagnostic thresholds, shared lookup tables, marker lists, and
// calibration parameters are defined here as the single source of truth.
// Each constant is annotated with its scope:
//   - zhongyaowei-specific — calibrated for this novel's score distribution
//   - domain-general — reusable across similar works

// ── Thresholds ──

// gapThreshold controls the minimum ReaderHitGap before a chapter is
// classified as emotionally weak. Calibrated for this novel's score
// distribution.
// zhongyaowei-specific
// zhongyaowei-specific
const gapThreshold = 15.0

// fatalismScoreThreshold controls the minimum FatalismScore before a
// chapter enters the priority finalize list (lower = more urgent).
// zhongyaowei-specific
const fatalismScoreThreshold = 60.0

// fatalismWeakThreshold is used by generateInevitabilitySummary to
// count "weak" chapters for the summary line.
// zhongyaowei-specific
const fatalismWeakThreshold = 50.0

// ── Embodiment dimension thresholds ──
// zhongyaowei-specific — thresholds for the 5 embodiment dimensions.

const (
	somaticWeakThreshold       = 30.0 // zhongyaowei-specific
	actionWeakThreshold        = 30.0 // zhongyaowei-specific
	sensoryWeakThreshold       = 30.0 // zhongyaowei-specific
	embodiedPsychWeakThreshold = 30.0 // zhongyaowei-specific
	explanationWeakThreshold   = 50.0 // zhongyaowei-specific
)

// ── Volume scaling factors ──
// zhongyaowei-specific — volume multiplier for expected weight / centrality.

const (
	expectedWeightVolFactor   = 0.12 // volume contribution to expected weight
	causalCentralityVolFactor = 0.15 // volume contribution to causal centrality
)

// ── Pain signal detection ──
// zhongyaowei-specific

const (
	painSignalDensityThreshold = 0.6  // markers per 1000 runes for "pain present" in detectHitCategories
	painSignalScalingFactor    = 25.0 // multiplier from raw density (per 1000) to 0-100 score
)

// ── Shared lookups ──

// knownIronyChapters identifies chapters where dramatic irony is
// structurally present — the reader knows more than the characters,
// creating retroactive pain when re-reading.
//
// These chapter numbers are specific to 病怏怏的中药味's plot structure
// and must be rebuilt per work.
// zhongyaowei-specific
var knownIronyChapters = map[int]bool{
	5:  true, // first_retreat — reader knows more about the relationship
	11: true, // pretend_normal — corridor scene, reader knows farewell is near
	12: true, // undercurrent — graduation fork, reader knows both still care
	19: true, // separate_lives — 药盒, reader has both POVs
	24: true, // release — 苏念北的信, full knowledge reframes earlier chapters
}

// beatTypeWeight maps each beat type to its baseline expected weight (0-100).
// Higher weight = reader expects more emotional impact from this chapter.
// zhongyaowei-specific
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

// ── Marker lists ──

// bodyPainMarkers signal embodied physical/emotional pain in prose.
// These anchor tragedy in the body rather than in abstractions.
// zhongyaowei-specific
var bodyPainMarkers = []string{
	"疼", "痛", "按", "胸口", "心口", "咳", "喘", "呼吸",
	"握", "攥", "手指", "掌心", "眼眶", "眼泪", "低头",
	"转身", "停住", "发冷", "发热", "喉咙", "肩膀",
	"淋", "雨",
}

// abstractTragedyMarkers signal explaining tragedy rather than embodying it.
// High density of these = the prose TELLS about tragedy instead of making
// the reader feel it.
// zhongyaowei-specific
var abstractTragedyMarkers = []string{
	"其实", "虽然", "但是", "可是", "然而",
	"命运", "注定", "遗憾", "难过", "悲伤",
	"如果", "要是", "假如",
	"想", "觉得", "感到",
	"知道", "明白", "理解", "以为", "认为",
}

// embodimentSensoryMarkers signal sensory anchors in prose
// (sight, sound, smell, touch, temperature).
// zhongyaowei-specific
var embodimentSensoryMarkers = []string{
	"看", "见", "听", "闻", "味", "香", "臭",
	"冷", "热", "暖", "凉", "暗", "光", "影",
	"声音", "安静", "沉默", "气味", "味道",
}

// DiagnosticParam represents a single diagnostic configuration parameter
// for CLI output in -format diagnostic-config.
type DiagnosticParam struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"` // "domain-general" or "zhongyaowei-specific"
}

// GetDiagnosticConfig returns all centralized diagnostic constants
// as a slice of DiagnosticParam for CLI display.
func GetDiagnosticConfig() []DiagnosticParam {
	// Format knownIronyChapters as a sorted slice.
	ironyNums := make([]int, 0, len(knownIronyChapters))
	for ch := range knownIronyChapters {
		ironyNums = append(ironyNums, ch)
	}
	sort.Ints(ironyNums)
	ironyStr := fmt.Sprintf("%v", ironyNums)

	return []DiagnosticParam{
		// All thresholds are zhongyaowei-specific (calibrated for this novel's score distribution)
		{Name: "gapThreshold", Value: fmt.Sprintf("%.1f", gapThreshold), Domain: "zhongyaowei-specific"},
		{Name: "fatalismScoreThreshold", Value: fmt.Sprintf("%.1f", fatalismScoreThreshold), Domain: "zhongyaowei-specific"},
		{Name: "fatalismWeakThreshold", Value: fmt.Sprintf("%.1f", fatalismWeakThreshold), Domain: "zhongyaowei-specific"},

		// Embodiment dimension thresholds (zhongyaowei-specific)
		{Name: "somaticWeakThreshold", Value: fmt.Sprintf("%.1f", somaticWeakThreshold), Domain: "zhongyaowei-specific"},
		{Name: "actionWeakThreshold", Value: fmt.Sprintf("%.1f", actionWeakThreshold), Domain: "zhongyaowei-specific"},
		{Name: "sensoryWeakThreshold", Value: fmt.Sprintf("%.1f", sensoryWeakThreshold), Domain: "zhongyaowei-specific"},
		{Name: "embodiedPsychWeakThreshold", Value: fmt.Sprintf("%.1f", embodiedPsychWeakThreshold), Domain: "zhongyaowei-specific"},
		{Name: "explanationWeakThreshold", Value: fmt.Sprintf("%.1f", explanationWeakThreshold), Domain: "zhongyaowei-specific"},

		// Volume scaling factors (zhongyaowei-specific)
		{Name: "expectedWeightVolFactor", Value: fmt.Sprintf("%.2f", expectedWeightVolFactor), Domain: "zhongyaowei-specific"},
		{Name: "causalCentralityVolFactor", Value: fmt.Sprintf("%.2f", causalCentralityVolFactor), Domain: "zhongyaowei-specific"},

		// Pain signal detection (zhongyaowei-specific)
		{Name: "painSignalDensityThreshold", Value: fmt.Sprintf("%.1f", painSignalDensityThreshold), Domain: "zhongyaowei-specific"},
		{Name: "painSignalScalingFactor", Value: fmt.Sprintf("%.1f", painSignalScalingFactor), Domain: "zhongyaowei-specific"},

		// Shared lookups (zhongyaowei-specific)
		{Name: "knownIronyChapters", Value: ironyStr, Domain: "zhongyaowei-specific"},
		{Name: "beatTypeWeight", Value: fmt.Sprintf("%d beat types", len(beatTypeWeight)), Domain: "zhongyaowei-specific"},
		{Name: "bodyPainMarkers", Value: fmt.Sprintf("%d markers", len(bodyPainMarkers)), Domain: "zhongyaowei-specific"},
		{Name: "abstractTragedyMarkers", Value: fmt.Sprintf("%d markers", len(abstractTragedyMarkers)), Domain: "zhongyaowei-specific"},
		{Name: "embodimentSensoryMarkers", Value: fmt.Sprintf("%d markers", len(embodimentSensoryMarkers)), Domain: "zhongyaowei-specific"},
	}
}
