package noveldomain

import (
	"fmt"
	"math"
	"sort"
)

// v1.0.1 Calibration: Threshold Calibrator
//
// Analyzes diagnostic score distributions from a reference run and recommends
// initial threshold values for a new work based on percentile statistics.

// RecommendedThresholds holds suggested initial thresholds for a new work.
type RecommendedThresholds struct {
	GapThreshold              float64 `json:"gap_threshold"`
	SomaticWeakThreshold      float64 `json:"somatic_weak_threshold"`
	ActionWeakThreshold       float64 `json:"action_weak_threshold"`
	SensoryWeakThreshold      float64 `json:"sensory_weak_threshold"`
	EmbodiedPsychWeakThreshold float64 `json:"embodied_psych_weak_threshold"`
	ExplanationWeakThreshold  float64 `json:"explanation_weak_threshold"`
}

// ── Statistics helpers ──────────────────────────────────────────────────

type distributionStats struct {
	Mean   float64
	Median float64
	P25    float64
	P75    float64
	StdDev float64
	Min    float64
	Max    float64
	Count  int
}

// computeStats computes descriptive statistics from a sorted copy of values.
func computeStats(values []float64) distributionStats {
	n := len(values)
	if n == 0 {
		return distributionStats{}
	}

	sorted := make([]float64, n)
	copy(sorted, values)
	sort.Float64s(sorted)

	var sum float64
	for _, v := range sorted {
		sum += v
	}
	mean := sum / float64(n)

	var varianceSum float64
	for _, v := range sorted {
		d := v - mean
		varianceSum += d * d
	}
	stdDev := math.Sqrt(varianceSum / float64(n))

	return distributionStats{
		Mean:   mean,
		Median: percentile(sorted, 0.50),
		P25:    percentile(sorted, 0.25),
		P75:    percentile(sorted, 0.75),
		StdDev: stdDev,
		Min:    sorted[0],
		Max:    sorted[n-1],
		Count:  n,
	}
}

// percentile returns the p-th percentile (0.0–1.0) of a sorted slice using
// linear interpolation.
func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if p <= 0 {
		return sorted[0]
	}
	if p >= 1 {
		return sorted[n-1]
	}

	// Compute the exact index.
	idx := p * float64(n-1)
	lo := int(idx)
	hi := lo + 1
	if hi >= n {
		return sorted[lo]
	}
	frac := idx - float64(lo)
	return sorted[lo] + frac*(sorted[hi]-sorted[lo])
}

// ── Dimension name mapping ─────────────────────────────────────────────

// dimensionThresholdField maps score distribution keys to the corresponding
// field in RecommendedThresholds. The key is the diagnostic name used in
// scoreDistribution input.
var dimensionThresholdField = map[string]string{
	"somatic":        "SomaticWeakThreshold",
	"action":         "ActionWeakThreshold",
	"sensory":        "SensoryWeakThreshold",
	"embodied_psych": "EmbodiedPsychWeakThreshold",
	"explanation":    "ExplanationWeakThreshold",
	"gap":            "GapThreshold",
}

// dimensionDefaultThreshold maps each dimension to a reasonable default when
// no distribution data is available.
var dimensionDefaultThreshold = map[string]float64{
	"somatic":        30.0,
	"action":         30.0,
	"sensory":        30.0,
	"embodied_psych": 30.0,
	"explanation":    50.0,
	"gap":            15.0,
}

// ── Calibration logic ──────────────────────────────────────────────────

// recommendFromDistribution recommends a threshold from a score distribution
// using the P25 (25th percentile) as the initial value. This means
// approximately 25% of chapters will fall below the threshold, which is a
// conservative starting point for identifying weak dimensions.
//
// The value is clamped to [5, 80] to avoid extreme recommendations.
func recommendFromDistribution(stats distributionStats) float64 {
	if stats.Count == 0 {
		return 0
	}

	// Use P25 as the primary recommendation.
	threshold := stats.P25

	// But don't go below 5 or above 80.
	if threshold < 5 {
		threshold = 5
	}
	if threshold > 80 {
		threshold = 80
	}

	return round2(threshold)
}

// ── Public API ─────────────────────────────────────────────────────────

// CalibrateThresholds analyzes diagnostic scores from a reference run
// and recommends initial threshold values for a new work.
//
//   - scoreDistribution: map of diagnostic name → []float64 (scores across
//     chapters). Expected keys: "somatic", "action", "sensory",
//     "embodied_psych", "explanation", "gap".
//   - referenceThresholds: the current threshold values (from 中药味).
//     May be nil (only the recommended thresholds are returned, no diff).
//
// Returns: recommended new thresholds.
func CalibrateThresholds(
	scoreDistribution map[string][]float64,
	referenceThresholds *RecommendedThresholds,
) (*RecommendedThresholds, error) {
	if len(scoreDistribution) == 0 {
		return nil, fmt.Errorf("scoreDistribution is empty")
	}

	recommended := &RecommendedThresholds{}

	// Process each known dimension.
	type dimField struct {
		key     string
		target  *float64
	}
	dims := []dimField{
		{"somatic", &recommended.SomaticWeakThreshold},
		{"action", &recommended.ActionWeakThreshold},
		{"sensory", &recommended.SensoryWeakThreshold},
		{"embodied_psych", &recommended.EmbodiedPsychWeakThreshold},
		{"explanation", &recommended.ExplanationWeakThreshold},
		{"gap", &recommended.GapThreshold},
	}

	for _, d := range dims {
		values, ok := scoreDistribution[d.key]
		if !ok || len(values) == 0 {
			// Fall back to default if no distribution data.
			def := dimensionDefaultThreshold[d.key]
			*d.target = def
			continue
		}

		stats := computeStats(values)
		*d.target = recommendFromDistribution(stats)
	}

	return recommended, nil
}
