package noveldomain

import (
	"fmt"
	"testing"
)

// TestDiagnosticConstants_Thresholds ensures all centralized thresholds
// are within expected ranges and have not drifted.
func TestDiagnosticConstants_Thresholds(t *testing.T) {
	if gapThreshold <= 0 || gapThreshold > 50 {
		t.Errorf("gapThreshold=%0.f outside expected range (0, 50]", gapThreshold)
	}
	if fatalismScoreThreshold <= 0 || fatalismScoreThreshold > 100 {
		t.Errorf("fatalismScoreThreshold=%0.f outside expected range (0, 100]", fatalismScoreThreshold)
	}
	if fatalismWeakThreshold <= 0 || fatalismWeakThreshold > 100 {
		t.Errorf("fatalismWeakThreshold=%0.f outside expected range (0, 100]", fatalismWeakThreshold)
	}
	if fatalismWeakThreshold >= fatalismScoreThreshold {
		t.Errorf("fatalismWeakThreshold(%0.f) should be < fatalismScoreThreshold(%0.f)",
			fatalismWeakThreshold, fatalismScoreThreshold)
	}
}

// TestDiagnosticConstants_IronyChapters ensures the shared irony chapter
// map is non-empty and has expected structural properties.
func TestDiagnosticConstants_IronyChapters(t *testing.T) {
	if len(knownIronyChapters) == 0 {
		t.Fatal("knownIronyChapters should not be empty")
	}
	// All irony chapter numbers should be positive.
	for ch := range knownIronyChapters {
		if ch <= 0 {
			t.Errorf("knownIronyChapters contains invalid chapter number: %d", ch)
		}
	}
}

// TestDiagnosticConstants_IronyChaptersConsistency ensures that
// detectHitCategories and inevitability_map both use the same
// knownIronyChapters map, not an inline duplicate.
func TestDiagnosticConstants_IronyChaptersConsistency(t *testing.T) {
	// detectHitCategories should recognize irony chapters without foreshadowing.
	ch := ChapterDef{
		Number:    12, // known irony chapter
		BeatType:  "undercurrent",
		VolumeNum: 2,
	}
	prose := "neutral prose without markers"
	present, missing := detectHitCategories(ch, prose, nil)
	foundDelayed := false
	for _, h := range present {
		if h == HitDelayedHit {
			foundDelayed = true
			break
		}
	}
	if !foundDelayed {
		t.Errorf("ch12 (irony chapter) should have HitDelayedHit in detectHitCategories, present=%v, missing=%v",
			present, missing)
	}

	// A non-irony chapter should NOT get delayed hit without foreshadowing.
	chNormal := ChapterDef{
		Number:    2,
		BeatType:  "resonance",
		VolumeNum: 1,
	}
	present2, _ := detectHitCategories(chNormal, prose, nil)
	for _, h := range present2 {
		if h == HitDelayedHit {
			t.Error("ch2 (non-irony, no foreshadowing) should NOT have HitDelayedHit")
		}
	}
}

// TestDiagnosticConstants_ThresholdBoundaries ensures threshold values
// have reasonable granularity and do not drift into degenerate ranges.
func TestDiagnosticConstants_ThresholdBoundaries(t *testing.T) {
	// gapThreshold must be a whole or half value (not a random float).
	if gapThreshold != float64(int(gapThreshold)) && gapThreshold != float64(int(gapThreshold*2))/2 {
		t.Errorf("gapThreshold=%.1f should be a whole or half value", gapThreshold)
	}
	// fatalism thresholds should be positive and <= 100.
	if fatalismScoreThreshold > 100 || fatalismScoreThreshold <= 0 {
		t.Errorf("fatalismScoreThreshold=%.0f out of range (0, 100]", fatalismScoreThreshold)
	}
	if fatalismWeakThreshold > 100 || fatalismWeakThreshold <= 0 {
		t.Errorf("fatalismWeakThreshold=%.0f out of range (0, 100]", fatalismWeakThreshold)
	}
	// gapThreshold should be positive and < 100.
	if gapThreshold <= 0 || gapThreshold >= 100 {
		t.Errorf("gapThreshold=%.0f out of range (0, 100)", gapThreshold)
	}
}

// TestDiagnosticConfig_ExportsAllParams verifies GetDiagnosticConfig returns
// the expected set of diagnostic parameters with correct domain labels.
func TestDiagnosticConfig_ExportsAllParams(t *testing.T) {
	params := GetDiagnosticConfig()
	if len(params) < 3 {
		t.Errorf("GetDiagnosticConfig() returned %d params, expected at least 3", len(params))
	}
	// Verify all params have non-empty values.
	for _, p := range params {
		if p.Name == "" {
			t.Error("GetDiagnosticConfig() returned a param with empty Name")
		}
		if p.Value == "" {
			t.Errorf("GetDiagnosticConfig() param %q has empty Value", p.Name)
		}
		if p.Domain != "zhongyaowei-specific" {
			t.Errorf("GetDiagnosticConfig() param %q has unexpected Domain %q (all params are zhongyaowei-specific)", p.Name, p.Domain)
		}
	}
	// Verify knownIronyChapters is included.
	foundIrony := false
	for _, p := range params {
		if p.Name == "knownIronyChapters" {
			foundIrony = true
			break
		}
	}
	if !foundIrony {
		t.Error("GetDiagnosticConfig() should include knownIronyChapters")
	}
}

// TestDiagnosticConstants_AllThresholdBoundaries validates ALL numeric
// diagnostic constants are within their expected operational ranges.
func TestDiagnosticConstants_AllThresholdBoundaries(t *testing.T) {
	// ── Gap threshold (5-50) ──
	if gapThreshold < 5 || gapThreshold > 50 {
		t.Errorf("gapThreshold=%.1f outside expected range [5, 50]", gapThreshold)
	}

	// ── Fatalism thresholds ──
	// fatalismScoreThreshold: 30-90 (urgency classification)
	if fatalismScoreThreshold < 30 || fatalismScoreThreshold > 90 {
		t.Errorf("fatalismScoreThreshold=%.1f outside expected range [30, 90]", fatalismScoreThreshold)
	}
	// fatalismWeakThreshold: 20-80 (weak chapter classification)
	if fatalismWeakThreshold < 20 || fatalismWeakThreshold > 80 {
		t.Errorf("fatalismWeakThreshold=%.1f outside expected range [20, 80]", fatalismWeakThreshold)
	}
	// Invariant: weak threshold < score threshold
	if fatalismWeakThreshold >= fatalismScoreThreshold {
		t.Errorf("fatalismWeakThreshold(%.1f) >= fatalismScoreThreshold(%.1f), should be strictly less",
			fatalismWeakThreshold, fatalismScoreThreshold)
	}

	// ── Embodiment dimension thresholds (10-60 for non-explanation) ──
	for _, tc := range []struct {
		name  string
		value float64
	}{
		{"somaticWeakThreshold", somaticWeakThreshold},
		{"actionWeakThreshold", actionWeakThreshold},
		{"sensoryWeakThreshold", sensoryWeakThreshold},
		{"embodiedPsychWeakThreshold", embodiedPsychWeakThreshold},
	} {
		if tc.value < 10 || tc.value > 60 {
			t.Errorf("%s=%.1f outside expected range [10, 60]", tc.name, tc.value)
		}
	}

	// explanationWeakThreshold: 20-80 (higher because explaining is more common)
	if explanationWeakThreshold < 20 || explanationWeakThreshold > 80 {
		t.Errorf("explanationWeakThreshold=%.1f outside expected range [20, 80]", explanationWeakThreshold)
	}

	// ── Volume scaling factors (0.05-0.25) ──
	if expectedWeightVolFactor < 0.05 || expectedWeightVolFactor > 0.25 {
		t.Errorf("expectedWeightVolFactor=%.3f outside expected range [0.05, 0.25]", expectedWeightVolFactor)
	}
	if causalCentralityVolFactor < 0.05 || causalCentralityVolFactor > 0.25 {
		t.Errorf("causalCentralityVolFactor=%.3f outside expected range [0.05, 0.25]", causalCentralityVolFactor)
	}

	// ── Pain signal detection ──
	// painSignalDensityThreshold: 0.1-2.0 markers per 1000 runes
	if painSignalDensityThreshold < 0.1 || painSignalDensityThreshold > 2.0 {
		t.Errorf("painSignalDensityThreshold=%.2f outside expected range [0.1, 2.0]", painSignalDensityThreshold)
	}
	// painSignalScalingFactor: 10-50
	if painSignalScalingFactor < 10 || painSignalScalingFactor > 50 {
		t.Errorf("painSignalScalingFactor=%.1f outside expected range [10, 50]", painSignalScalingFactor)
	}
}

// TestDiagnosticConstants_DomainTags validates each parameter in
// GetDiagnosticConfig() carries the correct domain tag.
func TestDiagnosticConstants_DomainTags(t *testing.T) {
	params := GetDiagnosticConfig()
	if len(params) == 0 {
		t.Fatal("GetDiagnosticConfig() returned empty slice")
	}

	// Every param must be zhongyaowei-specific.
	for _, p := range params {
		if p.Domain != "zhongyaowei-specific" {
			t.Errorf("param %q has invalid domain tag: %q (all params are zhongyaowei-specific)", p.Name, p.Domain)
		}
	}

	// All 17 params are zhongyaowei-specific (calibrated for this novel's score distribution).
	zhongyaoweiSpecific := map[string]bool{
		"gapThreshold":               true,
		"fatalismScoreThreshold":     true,
		"fatalismWeakThreshold":      true,
		"somaticWeakThreshold":       true,
		"actionWeakThreshold":        true,
		"sensoryWeakThreshold":       true,
		"embodiedPsychWeakThreshold": true,
		"explanationWeakThreshold":   true,
		"expectedWeightVolFactor":    true,
		"causalCentralityVolFactor":  true,
		"painSignalDensityThreshold": true,
		"painSignalScalingFactor":    true,
		"knownIronyChapters":         true,
		"beatTypeWeight":             true,
		"bodyPainMarkers":            true,
		"abstractTragedyMarkers":     true,
		"embodimentSensoryMarkers":   true,
	}

	for _, p := range params {
		if !zhongyaoweiSpecific[p.Name] {
			t.Errorf("param %q is not recognized as zhongyaowei-specific", p.Name)
		}
		if p.Domain != "zhongyaowei-specific" {
			t.Errorf("param %q should be zhongyaowei-specific, got %q", p.Name, p.Domain)
		}
	}
}

// TestDiagnosticConfig_Completeness verifies GetDiagnosticConfig() returns
// all 17 parameters by name.
func TestDiagnosticConfig_Completeness(t *testing.T) {
	params := GetDiagnosticConfig()
	if len(params) != 17 {
		t.Errorf("GetDiagnosticConfig() returned %d params, expected exactly 17", len(params))
	}

	paramNames := make(map[string]bool, len(params))
	for _, p := range params {
		if p.Name == "" {
			t.Error("GetDiagnosticConfig() returned a param with empty Name")
			continue
		}
		if paramNames[p.Name] {
			t.Errorf("GetDiagnosticConfig() returned duplicate param name %q", p.Name)
		}
		paramNames[p.Name] = true
	}

	requiredParams := []string{
		"gapThreshold",
		"fatalismScoreThreshold",
		"fatalismWeakThreshold",
		"somaticWeakThreshold",
		"actionWeakThreshold",
		"sensoryWeakThreshold",
		"embodiedPsychWeakThreshold",
		"explanationWeakThreshold",
		"expectedWeightVolFactor",
		"causalCentralityVolFactor",
		"painSignalDensityThreshold",
		"painSignalScalingFactor",
		"knownIronyChapters",
		"beatTypeWeight",
		"bodyPainMarkers",
		"abstractTragedyMarkers",
		"embodimentSensoryMarkers",
	}

	for _, name := range requiredParams {
		if !paramNames[name] {
			t.Errorf("required param %q not found in GetDiagnosticConfig()", name)
			// Print all returned names to aid debugging.
			allNames := make([]string, 0, len(paramNames))
			for n := range paramNames {
				allNames = append(allNames, n)
			}
			t.Logf("params returned: %v", allNames)
		}
	}
}

// TestDiagnosticConfig_ValueFormat ensures the string representations of
// numeric values in GetDiagnosticConfig() are parseable and match their
// source constants to within formatting precision.
func TestDiagnosticConfig_ValueFormat(t *testing.T) {
	params := GetDiagnosticConfig()

	// Map expected formatters by param name.
	type formatCase struct {
		expected float64
		fmtStr   string // go format like "%.1f"
	}
	cases := map[string]formatCase{
		"gapThreshold":               {gapThreshold, "%.1f"},
		"fatalismScoreThreshold":     {fatalismScoreThreshold, "%.1f"},
		"fatalismWeakThreshold":      {fatalismWeakThreshold, "%.1f"},
		"somaticWeakThreshold":       {somaticWeakThreshold, "%.1f"},
		"actionWeakThreshold":        {actionWeakThreshold, "%.1f"},
		"sensoryWeakThreshold":       {sensoryWeakThreshold, "%.1f"},
		"embodiedPsychWeakThreshold": {embodiedPsychWeakThreshold, "%.1f"},
		"explanationWeakThreshold":   {explanationWeakThreshold, "%.1f"},
		"expectedWeightVolFactor":    {expectedWeightVolFactor, "%.2f"},
		"causalCentralityVolFactor":  {causalCentralityVolFactor, "%.2f"},
		"painSignalDensityThreshold": {painSignalDensityThreshold, "%.1f"},
		"painSignalScalingFactor":    {painSignalScalingFactor, "%.1f"},
	}

	for _, p := range params {
		c, ok := cases[p.Name]
		if !ok {
			continue // non-numeric params skip this check
		}
		want := fmt.Sprintf(c.fmtStr, c.expected)
		if p.Value != want {
			t.Errorf("param %q value mismatch: got %q, want %q (from constant %.4f formatted with %q)",
				p.Name, p.Value, want, c.expected, c.fmtStr)
		}
	}
}
