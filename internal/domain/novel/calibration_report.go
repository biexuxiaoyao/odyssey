package noveldomain

// v1.0.1 Calibration Report
//
// CalibrationReport is the complete output of the cross-work calibration
// process, bundling the extracted marker lexicon and recommended thresholds
// alongside their diffs against the reference (中药味) configuration.

// LexiconDiff captures the comparison between an extracted marker lexicon
// and the existing reference lexicon from 病怏怏的中药味.
type LexiconDiff struct {
	NewMarkers     []string `json:"new_markers"`
	SharedMarkers  []string `json:"shared_markers"`
	MissingMarkers []string `json:"missing_markers"`
}

// CalibrationReport is the complete output of the calibration process.
type CalibrationReport struct {
	TargetDir         string                  `json:"target_dir"`
	Lexicon           *MarkerLexicon          `json:"extracted_lexicon"`
	LexiconDiff       *LexiconDiff            `json:"lexicon_diff_vs_reference"`
	Thresholds        *RecommendedThresholds  `json:"recommended_thresholds"`
	ThresholdDelta    map[string]float64      `json:"threshold_delta_vs_reference"`
	ReferenceProfile  string                  `json:"reference_profile,omitempty"`
	ScoreDistribution *ScoreDistributionInput `json:"score_distribution_input,omitempty"`
}

// GenerateCalibrationReport runs the full calibration pipeline for a new work:
//  1. Extract marker lexicon from chapter prose files
//  2. Build diff vs the reference lexicon
//  3. Calibrate thresholds from score distributions
//  4. Compute threshold delta vs reference thresholds
//
// referenceLexicon may be nil (skip diff computation).
// referenceThresholds may be nil (skip delta computation).
func GenerateCalibrationReport(
	targetDir string,
	existingLexicon *MarkerLexicon,
	scoreDistribution map[string][]float64,
	referenceThresholds *RecommendedThresholds,
) (*CalibrationReport, error) {
	// Step 1: Extract marker lexicon.
	lexicon, err := ExtractMarkerLexicon(targetDir, existingLexicon)
	if err != nil {
		return nil, err
	}

	report := &CalibrationReport{
		TargetDir: targetDir,
		Lexicon:   lexicon,
	}

	// Step 2: Compute lexicon diff against reference (if available).
	if existingLexicon != nil {
		report.LexiconDiff = computeLexiconDiff(lexicon, existingLexicon)
	}

	// Step 3: Calibrate thresholds from score distributions.
	if len(scoreDistribution) > 0 {
		thresholds, err := CalibrateThresholds(scoreDistribution, referenceThresholds)
		if err != nil {
			return nil, err
		}
		report.Thresholds = thresholds

		// Step 4: Compute threshold delta (if reference provided).
		if referenceThresholds != nil {
			report.ThresholdDelta = computeThresholdDelta(thresholds, referenceThresholds)
		}
	}

	return report, nil
}

// computeThresholdDelta returns the difference (new - reference) for each
// threshold field.
func computeThresholdDelta(new, ref *RecommendedThresholds) map[string]float64 {
	delta := make(map[string]float64)
	delta["GapThreshold"] = new.GapThreshold - ref.GapThreshold
	delta["SomaticWeakThreshold"] = new.SomaticWeakThreshold - ref.SomaticWeakThreshold
	delta["ActionWeakThreshold"] = new.ActionWeakThreshold - ref.ActionWeakThreshold
	delta["SensoryWeakThreshold"] = new.SensoryWeakThreshold - ref.SensoryWeakThreshold
	delta["EmbodiedPsychWeakThreshold"] = new.EmbodiedPsychWeakThreshold - ref.EmbodiedPsychWeakThreshold
	delta["ExplanationWeakThreshold"] = new.ExplanationWeakThreshold - ref.ExplanationWeakThreshold
	return delta
}

// GenerateCalibrationReportFromQualityReport is a convenience wrapper that
// builds a ScoreDistributionInput from a NovelQualityReport, then delegates
// to GenerateCalibrationReport.
//
// The ScoreDistributionInput is also attached to the returned CalibrationReport.
func GenerateCalibrationReportFromQualityReport(
	targetDir string,
	existingLexicon *MarkerLexicon,
	report *NovelQualityReport,
	referenceThresholds *RecommendedThresholds,
) (*CalibrationReport, error) {
	distInput, err := BuildScoreDistributionFromQualityReport(report)
	if err != nil {
		return nil, err
	}

	calReport, err := GenerateCalibrationReport(targetDir, existingLexicon, distInput.DistributionMap(), referenceThresholds)
	if err != nil {
		return nil, err
	}

	calReport.ScoreDistribution = distInput
	return calReport, nil
}
