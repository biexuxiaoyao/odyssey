package noveldomain

import (
	"math"
	"testing"
)

// ── computeStats tests ──────────────────────────────────────────────────

func TestComputeStats_Uniform(t *testing.T) {
	values := []float64{10, 20, 30, 40, 50}
	stats := computeStats(values)

	if stats.Count != 5 {
		t.Errorf("expected Count=5, got %d", stats.Count)
	}
	if stats.Mean != 30 {
		t.Errorf("expected Mean=30, got %.2f", stats.Mean)
	}
	if stats.Min != 10 {
		t.Errorf("expected Min=10, got %.2f", stats.Min)
	}
	if stats.Max != 50 {
		t.Errorf("expected Max=50, got %.2f", stats.Max)
	}
	if stats.Median != 30 {
		t.Errorf("expected Median=30, got %.2f", stats.Median)
	}
	// P25 of [10,20,30,40,50] at index 0.25*4=1.0 → 20
	if stats.P25 != 20 {
		t.Errorf("expected P25=20, got %.2f", stats.P25)
	}
	// P75 at index 0.75*4=3.0 → 40
	if stats.P75 != 40 {
		t.Errorf("expected P75=40, got %.2f", stats.P75)
	}
}

func TestComputeStats_SingleValue(t *testing.T) {
	values := []float64{42}
	stats := computeStats(values)

	if stats.Count != 1 {
		t.Errorf("expected Count=1, got %d", stats.Count)
	}
	if stats.Mean != 42 {
		t.Errorf("expected Mean=42, got %.2f", stats.Mean)
	}
	if stats.Median != 42 {
		t.Errorf("expected Median=42, got %.2f", stats.Median)
	}
	if stats.P25 != 42 {
		t.Errorf("expected P25=42, got %.2f", stats.P25)
	}
	if stats.P75 != 42 {
		t.Errorf("expected P75=42, got %.2f", stats.P75)
	}
	if stats.StdDev != 0 {
		t.Errorf("expected StdDev=0 for single value, got %.2f", stats.StdDev)
	}
}

func TestComputeStats_Empty(t *testing.T) {
	stats := computeStats(nil)

	if stats.Count != 0 {
		t.Errorf("expected Count=0 for empty, got %d", stats.Count)
	}
}

func TestComputeStats_Skewed(t *testing.T) {
	// A left-skewed distribution: most values are high, a few are low.
	values := []float64{5, 10, 80, 85, 90, 95, 100}
	stats := computeStats(values)

	if stats.Median != 85 {
		t.Errorf("expected Median=85, got %.2f", stats.Median)
	}
	// P25 should be well above the minimum.
	if stats.P25 <= stats.Min {
		t.Errorf("expected P25 > Min, got P25=%.2f Min=%.2f", stats.P25, stats.Min)
	}
	if stats.P25 < 10 {
		t.Errorf("expected P25 >= 10 for left-skewed, got %.2f", stats.P25)
	}
}

func TestComputeStats_IdenticalValues(t *testing.T) {
	values := []float64{30, 30, 30, 30, 30}
	stats := computeStats(values)

	if stats.Mean != 30 {
		t.Errorf("expected Mean=30, got %.2f", stats.Mean)
	}
	if stats.StdDev != 0 {
		t.Errorf("expected StdDev=0, got %.2f", stats.StdDev)
	}
	if stats.P25 != 30 {
		t.Errorf("expected P25=30, got %.2f", stats.P25)
	}
	if stats.P75 != 30 {
		t.Errorf("expected P75=30, got %.2f", stats.P75)
	}
}

// ── CalibrateThresholds tests ──────────────────────────────────────────

func TestCalibrateThresholds_NormalDistribution(t *testing.T) {
	// Simulate a typical score distribution: scores centered around 40-60
	// with some spread.
	dist := map[string][]float64{
		"somatic":         {25, 30, 35, 40, 45, 50, 55, 60},
		"action":          {20, 25, 30, 35, 40, 45, 50, 55},
		"sensory":         {30, 35, 40, 45, 50, 55, 60, 65},
		"embodied_psych":  {28, 32, 36, 40, 44, 48, 52, 56},
		"explanation":     {35, 40, 45, 50, 55, 60, 65, 70},
		"gap":             {5, 8, 10, 12, 15, 18, 20, 22},
	}

	ref := &RecommendedThresholds{
		GapThreshold:              15.0,
		SomaticWeakThreshold:      30.0,
		ActionWeakThreshold:       30.0,
		SensoryWeakThreshold:      30.0,
		EmbodiedPsychWeakThreshold: 30.0,
		ExplanationWeakThreshold:  50.0,
	}

	rec, err := CalibrateThresholds(dist, ref)
	if err != nil {
		t.Fatalf("CalibrateThresholds failed: %v", err)
	}
	if rec == nil {
		t.Fatal("expected non-nil result")
	}

	// All thresholds should be in reasonable range.
	if rec.SomaticWeakThreshold <= 0 || rec.SomaticWeakThreshold > 80 {
		t.Errorf("SomaticWeakThreshold out of range: %.2f", rec.SomaticWeakThreshold)
	}
	if rec.ActionWeakThreshold <= 0 || rec.ActionWeakThreshold > 80 {
		t.Errorf("ActionWeakThreshold out of range: %.2f", rec.ActionWeakThreshold)
	}
	if rec.SensoryWeakThreshold <= 0 || rec.SensoryWeakThreshold > 80 {
		t.Errorf("SensoryWeakThreshold out of range: %.2f", rec.SensoryWeakThreshold)
	}
	if rec.EmbodiedPsychWeakThreshold <= 0 || rec.EmbodiedPsychWeakThreshold > 80 {
		t.Errorf("EmbodiedPsychWeakThreshold out of range: %.2f", rec.EmbodiedPsychWeakThreshold)
	}
	if rec.ExplanationWeakThreshold <= 0 || rec.ExplanationWeakThreshold > 80 {
		t.Errorf("ExplanationWeakThreshold out of range: %.2f", rec.ExplanationWeakThreshold)
	}
	if rec.GapThreshold <= 0 || rec.GapThreshold > 80 {
		t.Errorf("GapThreshold out of range: %.2f", rec.GapThreshold)
	}
}

func TestCalibrateThresholds_EmptyDistribution(t *testing.T) {
	_, err := CalibrateThresholds(map[string][]float64{}, nil)
	if err == nil {
		t.Error("expected error for empty distribution")
	}
}

func TestCalibrateThresholds_MissingDimensions(t *testing.T) {
	// Only provide one dimension — others should fall back to defaults.
	dist := map[string][]float64{
		"somatic": {10, 20, 30, 40, 50},
	}

	rec, err := CalibrateThresholds(dist, nil)
	if err != nil {
		t.Fatalf("CalibrateThresholds failed: %v", err)
	}

	// Somatic should be computed (P25 of [10,20,30,40,50] at index 1 → 20).
	if rec.SomaticWeakThreshold != 20 {
		t.Errorf("expected SomaticWeakThreshold=20, got %.2f", rec.SomaticWeakThreshold)
	}

	// Missing dimensions should use defaults.
	if rec.ActionWeakThreshold != 30.0 {
		t.Errorf("expected ActionWeakThreshold=30 (default), got %.2f", rec.ActionWeakThreshold)
	}
	if rec.SensoryWeakThreshold != 30.0 {
		t.Errorf("expected SensoryWeakThreshold=30 (default), got %.2f", rec.SensoryWeakThreshold)
	}
	if rec.EmbodiedPsychWeakThreshold != 30.0 {
		t.Errorf("expected EmbodiedPsychWeakThreshold=30 (default), got %.2f", rec.EmbodiedPsychWeakThreshold)
	}
	if rec.ExplanationWeakThreshold != 50.0 {
		t.Errorf("expected ExplanationWeakThreshold=50 (default), got %.2f", rec.ExplanationWeakThreshold)
	}
}

func TestCalibrateThresholds_LowScores(t *testing.T) {
	// All scores are very low — thresholds should be at least 5 (clamped).
	dist := map[string][]float64{
		"somatic": {1, 2, 3, 4, 5},
		"action":  {1, 2, 3, 4, 5},
	}

	rec, err := CalibrateThresholds(dist, nil)
	if err != nil {
		t.Fatalf("CalibrateThresholds failed: %v", err)
	}

	// P25 should be 2 (index 1 of sorted [1,2,3,4,5]), but clamped to min 5.
	if rec.SomaticWeakThreshold < 5 {
		t.Errorf("expected SomaticWeakThreshold >= 5 (clamped), got %.2f", rec.SomaticWeakThreshold)
	}
}

func TestCalibrateThresholds_HighScores(t *testing.T) {
	// All scores are very high — thresholds should be at most 80 (clamped).
	dist := map[string][]float64{
		"somatic": {85, 90, 92, 95, 98},
	}

	rec, err := CalibrateThresholds(dist, nil)
	if err != nil {
		t.Fatalf("CalibrateThresholds failed: %v", err)
	}

	// P25 should be 90 (at index 1), clamped to max 80.
	if rec.SomaticWeakThreshold > 80 {
		t.Errorf("expected SomaticWeakThreshold <= 80 (clamped), got %.2f", rec.SomaticWeakThreshold)
	}
}

// ── computeThresholdDelta tests ─────────────────────────────────────────

func TestComputeThresholdDelta(t *testing.T) {
	new := &RecommendedThresholds{
		GapThreshold:              20.0,
		SomaticWeakThreshold:      35.0,
		ActionWeakThreshold:       28.0,
		SensoryWeakThreshold:      32.0,
		EmbodiedPsychWeakThreshold: 30.0,
		ExplanationWeakThreshold:  55.0,
	}

	ref := &RecommendedThresholds{
		GapThreshold:              15.0,
		SomaticWeakThreshold:      30.0,
		ActionWeakThreshold:       30.0,
		SensoryWeakThreshold:      30.0,
		EmbodiedPsychWeakThreshold: 30.0,
		ExplanationWeakThreshold:  50.0,
	}

	delta := computeThresholdDelta(new, ref)

	expectedDeltas := map[string]float64{
		"GapThreshold":               5.0,
		"SomaticWeakThreshold":       5.0,
		"ActionWeakThreshold":       -2.0,
		"SensoryWeakThreshold":       2.0,
		"EmbodiedPsychWeakThreshold": 0.0,
		"ExplanationWeakThreshold":   5.0,
	}

	for field, expected := range expectedDeltas {
		got, ok := delta[field]
		if !ok {
			t.Errorf("missing delta for %s", field)
			continue
		}
		if math.Abs(got-expected) > 0.01 {
			t.Errorf("delta[%s] = %.2f, expected %.2f", field, got, expected)
		}
	}
}

// ── percentile helper test ─────────────────────────────────────────────

func TestPercentile(t *testing.T) {
	sorted := []float64{10, 20, 30, 40, 50}

	tests := []struct {
		p    float64
		want float64
	}{
		{0.0, 10},
		{0.25, 20},
		{0.5, 30},
		{0.75, 40},
		{1.0, 50},
	}

	for _, tt := range tests {
		got := percentile(sorted, tt.p)
		if math.Abs(got-tt.want) > 0.01 {
			t.Errorf("percentile(sorted, %.2f) = %.2f, want %.2f", tt.p, got, tt.want)
		}
	}
}
