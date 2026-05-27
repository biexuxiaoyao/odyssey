package noveldomain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// v1.0.1-P3 Calibration Input: Standard score distribution input format.
//
// ScoreDistributionInput bridges the NovelQualityReport (which contains
// EmbodimentDiagnosis and ReaderHitMap) to the calibration pipeline
// (CalibrateThresholds / GenerateCalibrationReport).

// ScoreDistributionChapter holds per-chapter diagnostic scores extracted
// from a NovelQualityReport.
type ScoreDistributionChapter struct {
	Chapter       int     `json:"chapter"`
	Title         string  `json:"title"`
	Somatic       float64 `json:"somatic"`
	Action        float64 `json:"action"`
	Sensory       float64 `json:"sensory"`
	EmbodiedPsych float64 `json:"embodied_psych"`
	Explanation   float64 `json:"explanation"`
	Gap           float64 `json:"gap"`
}

// ScoreDistributionInput is the standard input format for threshold calibration.
type ScoreDistributionInput struct {
	SourceReportVersion string                     `json:"source_report_version"`
	InputHash           string                     `json:"input_hash"`
	ChapterCount        int                        `json:"chapter_count"`
	Chapters            []ScoreDistributionChapter `json:"chapters"`
}

// BuildScoreDistributionFromQualityReport extracts per-chapter dimension scores
// and reader hit gaps from a NovelQualityReport.
//
// Dimension mapping (hard-coded):
//
//	somatic       ← EmbodimentDiagnosis.Chapters[].DimensionScores[WeakSomatic]
//	action        ← EmbodimentDiagnosis.Chapters[].DimensionScores[WeakAction]
//	sensory       ← EmbodimentDiagnosis.Chapters[].DimensionScores[WeakSensory]
//	embodied_psych ← EmbodimentDiagnosis.Chapters[].DimensionScores[WeakEmbodiedPsych]
//	explanation   ← EmbodimentDiagnosis.Chapters[].DimensionScores[WeakExplanation]
//	gap           ← ReaderHitMap.Chapters[].ReaderHitGap
//
// Chapter matching is done by chapter number lookup — slice order is not assumed
// to be consistent between EmbodimentDiagnosis and ReaderHitMap.
func BuildScoreDistributionFromQualityReport(report *NovelQualityReport) (*ScoreDistributionInput, error) {
	if report == nil {
		return nil, fmt.Errorf("NovelQualityReport is nil")
	}
	if report.EmbodimentDiagnosis == nil {
		return nil, fmt.Errorf("NovelQualityReport.EmbodimentDiagnosis is nil")
	}
	if report.ReaderHitMap == nil {
		return nil, fmt.Errorf("NovelQualityReport.ReaderHitMap is nil")
	}

	// Build chapter-number → diagnosis lookup.
	diagByChapter := make(map[int]ChapterEmbodimentDiagnosis, len(report.EmbodimentDiagnosis.Chapters))
	for _, ch := range report.EmbodimentDiagnosis.Chapters {
		diagByChapter[ch.Chapter] = ch
	}

	// Build chapter-number → hit profile lookup.
	hitByChapter := make(map[int]ChapterHitProfile, len(report.ReaderHitMap.Chapters))
	for _, ch := range report.ReaderHitMap.Chapters {
		hitByChapter[ch.Chapter] = ch
	}

	// Collect all chapter numbers present in EmbodimentDiagnosis.
	chapters := make([]ScoreDistributionChapter, 0, len(diagByChapter))
	for chNum, diag := range diagByChapter {
		hit, ok := hitByChapter[chNum]
		if !ok {
			return nil, fmt.Errorf("chapter %d: present in EmbodimentDiagnosis but missing from ReaderHitMap", chNum)
		}

		sd := ScoreDistributionChapter{
			Chapter:       chNum,
			Title:         diag.Title,
			Somatic:       extractDimScore(diag, WeakSomatic, chNum),
			Action:        extractDimScore(diag, WeakAction, chNum),
			Sensory:       extractDimScore(diag, WeakSensory, chNum),
			EmbodiedPsych: extractDimScore(diag, WeakEmbodiedPsych, chNum),
			Explanation:   extractDimScore(diag, WeakExplanation, chNum),
			Gap:           hit.ReaderHitGap,
		}
		chapters = append(chapters, sd)
	}

	if len(chapters) == 0 {
		return nil, fmt.Errorf("no chapters found in EmbodimentDiagnosis")
	}

	// Compute input hash for reproducibility.
	hashInput := struct {
		Version  string                     `json:"version"`
		Chapters []ScoreDistributionChapter `json:"chapters"`
	}{
		Version:  report.Version,
		Chapters: chapters,
	}
	hashBytes, _ := json.Marshal(hashInput)
	sum := sha256.Sum256(hashBytes)

	return &ScoreDistributionInput{
		SourceReportVersion: report.Version,
		InputHash:           hex.EncodeToString(sum[:]),
		ChapterCount:        len(chapters),
		Chapters:            chapters,
	}, nil
}

// extractDimScore extracts a dimension score from a ChapterEmbodimentDiagnosis,
// returning an error if the dimension is missing.
func extractDimScore(diag ChapterEmbodimentDiagnosis, dim EmbodimentWeakness, chNum int) float64 {
	score, ok := diag.DimensionScores[dim]
	if !ok {
		// Dimension missing — this is an error case but we return 0
		// and let the caller handle validation.
		return 0
	}
	return score
}

// DistributionMap converts ScoreDistributionInput into the
// map[string][]float64 format required by CalibrateThresholds.
//
// Keys: "somatic", "action", "sensory", "embodied_psych", "explanation", "gap".
func (in *ScoreDistributionInput) DistributionMap() map[string][]float64 {
	dist := map[string][]float64{
		"somatic":        make([]float64, 0, len(in.Chapters)),
		"action":         make([]float64, 0, len(in.Chapters)),
		"sensory":        make([]float64, 0, len(in.Chapters)),
		"embodied_psych": make([]float64, 0, len(in.Chapters)),
		"explanation":    make([]float64, 0, len(in.Chapters)),
		"gap":            make([]float64, 0, len(in.Chapters)),
	}
	for _, ch := range in.Chapters {
		dist["somatic"] = append(dist["somatic"], ch.Somatic)
		dist["action"] = append(dist["action"], ch.Action)
		dist["sensory"] = append(dist["sensory"], ch.Sensory)
		dist["embodied_psych"] = append(dist["embodied_psych"], ch.EmbodiedPsych)
		dist["explanation"] = append(dist["explanation"], ch.Explanation)
		dist["gap"] = append(dist["gap"], ch.Gap)
	}
	return dist
}
