package noveldomain

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateCalibrationReportFromQualityReport(t *testing.T) {
	// Create a minimal NovelQualityReport with EmbodimentDiagnosis and ReaderHitMap.
	report := &NovelQualityReport{
		Version: "novel_quality_v0",
		EmbodimentDiagnosis: &EmbodimentDiagnosisReport{
			Version: "v0.8",
			Chapters: []ChapterEmbodimentDiagnosis{
				{
					Chapter: 1,
					Title:   "第一章",
					DimensionScores: map[EmbodimentWeakness]float64{
						WeakSomatic:       45.0,
						WeakAction:        50.0,
						WeakSensory:       55.0,
						WeakEmbodiedPsych: 40.0,
						WeakExplanation:   60.0,
					},
				},
				{
					Chapter: 2,
					Title:   "第二章",
					DimensionScores: map[EmbodimentWeakness]float64{
						WeakSomatic:       30.0,
						WeakAction:        35.0,
						WeakSensory:       40.0,
						WeakEmbodiedPsych: 25.0,
						WeakExplanation:   70.0,
					},
				},
			},
		},
		ReaderHitMap: &ReaderHitMap{
			Version: "v0.7",
			Chapters: []ChapterHitProfile{
				{Chapter: 1, Title: "第一章", ReaderHitGap: 12.5},
				{Chapter: 2, Title: "第二章", ReaderHitGap: 25.0},
			},
		},
	}

	// We need a temp dir with .txt files for ExtractMarkerLexicon.
	targetDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(targetDir, "ch01.txt"), []byte("他握着她的手，胸口隐隐作痛。"), 0644); err != nil {
		t.Fatalf("write ch01.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "ch02.txt"), []byte("命运注定遗憾，但是他知道这一切。"), 0644); err != nil {
		t.Fatalf("write ch02.txt: %v", err)
	}

	refLexicon := DefaultReferenceLexicon()
	refThresholds := DefaultReferenceThresholds()

	calReport, err := GenerateCalibrationReportFromQualityReport(targetDir, refLexicon, report, refThresholds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if calReport.Lexicon == nil {
		t.Fatal("expected non-nil Lexicon")
	}
	if calReport.Thresholds == nil {
		t.Fatal("expected non-nil Thresholds")
	}
	if calReport.LexiconDiff == nil {
		t.Fatal("expected non-nil LexiconDiff")
	}
	if calReport.ThresholdDelta == nil {
		t.Fatal("expected non-nil ThresholdDelta")
	}
	if calReport.ScoreDistribution == nil {
		t.Fatal("expected non-nil ScoreDistribution")
	}
	if calReport.ScoreDistribution.ChapterCount != 2 {
		t.Errorf("expected 2 chapters in ScoreDistribution, got %d", calReport.ScoreDistribution.ChapterCount)
	}
	if calReport.TargetDir != targetDir {
		t.Errorf("TargetDir = %s, want %s", calReport.TargetDir, targetDir)
	}
}
