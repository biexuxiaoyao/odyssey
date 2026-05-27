package noveldomain

// v1.0.1-P3 Calibration Reference: Typed accessors for default calibration values.
//
// These functions return deep-copied reference values assembled from the
// centralized diagnostic constants. They are the typed entry points for
// CLI-driven calibration workflows.

// DefaultReferenceLexicon returns a deep-copied MarkerLexicon assembled from
// the package-level marker lists in diagnostic_constants.go.
func DefaultReferenceLexicon() *MarkerLexicon {
	return &MarkerLexicon{
		BodyPainMarkers:          copyStringSlice(bodyPainMarkers),
		AbstractTragedyMarkers:   copyStringSlice(abstractTragedyMarkers),
		EmbodimentSensoryMarkers: copyStringSlice(embodimentSensoryMarkers),
	}
}

// DefaultReferenceThresholds returns a deep-copied RecommendedThresholds
// assembled from the package-level threshold constants.
func DefaultReferenceThresholds() *RecommendedThresholds {
	return &RecommendedThresholds{
		GapThreshold:               gapThreshold,
		SomaticWeakThreshold:       somaticWeakThreshold,
		ActionWeakThreshold:        actionWeakThreshold,
		SensoryWeakThreshold:       sensoryWeakThreshold,
		EmbodiedPsychWeakThreshold: embodiedPsychWeakThreshold,
		ExplanationWeakThreshold:   explanationWeakThreshold,
	}
}

// copyStringSlice returns a deep copy of a string slice.
func copyStringSlice(src []string) []string {
	if src == nil {
		return nil
	}
	dst := make([]string, len(src))
	copy(dst, src)
	return dst
}
