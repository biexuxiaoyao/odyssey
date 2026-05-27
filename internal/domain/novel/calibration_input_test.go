package noveldomain

import (
	"testing"
)

func TestBuildScoreDistributionFromQualityReport(t *testing.T) {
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
				{
					Chapter: 3,
					Title:   "第三章",
					DimensionScores: map[EmbodimentWeakness]float64{
						WeakSomatic:       60.0,
						WeakAction:        65.0,
						WeakSensory:       70.0,
						WeakEmbodiedPsych: 55.0,
						WeakExplanation:   80.0,
					},
				},
			},
		},
		ReaderHitMap: &ReaderHitMap{
			Version: "v0.7",
			Chapters: []ChapterHitProfile{
				{Chapter: 1, Title: "第一章", ReaderHitGap: 12.5},
				{Chapter: 2, Title: "第二章", ReaderHitGap: 25.0},
				{Chapter: 3, Title: "第三章", ReaderHitGap: 5.0},
			},
		},
	}

	input, err := BuildScoreDistributionFromQualityReport(report)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if input.ChapterCount != 3 {
		t.Errorf("expected 3 chapters, got %d", input.ChapterCount)
	}
	if input.SourceReportVersion != "novel_quality_v0" {
		t.Errorf("expected version novel_quality_v0, got %s", input.SourceReportVersion)
	}
	if input.InputHash == "" {
		t.Error("expected non-empty input hash")
	}

	// Verify lookup by chapter number.
	chByNum := make(map[int]ScoreDistributionChapter)
	for _, ch := range input.Chapters {
		chByNum[ch.Chapter] = ch
	}

	ch1, ok := chByNum[1]
	if !ok {
		t.Fatal("chapter 1 not found")
	}
	if ch1.Somatic != 45.0 {
		t.Errorf("ch1 somatic = %f, want 45.0", ch1.Somatic)
	}
	if ch1.Gap != 12.5 {
		t.Errorf("ch1 gap = %f, want 12.5", ch1.Gap)
	}

	ch2, ok := chByNum[2]
	if !ok {
		t.Fatal("chapter 2 not found")
	}
	if ch2.Explanation != 70.0 {
		t.Errorf("ch2 explanation = %f, want 70.0", ch2.Explanation)
	}
	if ch2.Gap != 25.0 {
		t.Errorf("ch2 gap = %f, want 25.0", ch2.Gap)
	}
}

func TestBuildScoreDistributionFromQualityReport_MissingReaderHitMap(t *testing.T) {
	report := &NovelQualityReport{
		Version: "novel_quality_v0",
		EmbodimentDiagnosis: &EmbodimentDiagnosisReport{
			Chapters: []ChapterEmbodimentDiagnosis{
				{Chapter: 1, DimensionScores: map[EmbodimentWeakness]float64{WeakSomatic: 45.0}},
			},
		},
		// ReaderHitMap intentionally nil
	}
	_, err := BuildScoreDistributionFromQualityReport(report)
	if err == nil {
		t.Fatal("expected error for missing ReaderHitMap, got nil")
	}
}

func TestBuildScoreDistributionFromQualityReport_MissingEmbodimentDiagnosis(t *testing.T) {
	report := &NovelQualityReport{
		Version: "novel_quality_v0",
		ReaderHitMap: &ReaderHitMap{
			Chapters: []ChapterHitProfile{
				{Chapter: 1, ReaderHitGap: 12.5},
			},
		},
		// EmbodimentDiagnosis intentionally nil
	}
	_, err := BuildScoreDistributionFromQualityReport(report)
	if err == nil {
		t.Fatal("expected error for missing EmbodimentDiagnosis, got nil")
	}
}

func TestBuildScoreDistributionFromQualityReport_ChapterMismatch(t *testing.T) {
	// Chapter present in EmbodimentDiagnosis but not in ReaderHitMap.
	report := &NovelQualityReport{
		Version: "novel_quality_v0",
		EmbodimentDiagnosis: &EmbodimentDiagnosisReport{
			Chapters: []ChapterEmbodimentDiagnosis{
				{Chapter: 1, DimensionScores: map[EmbodimentWeakness]float64{WeakSomatic: 45.0, WeakAction: 50.0, WeakSensory: 55.0, WeakEmbodiedPsych: 40.0, WeakExplanation: 60.0}},
				{Chapter: 99, DimensionScores: map[EmbodimentWeakness]float64{WeakSomatic: 45.0, WeakAction: 50.0, WeakSensory: 55.0, WeakEmbodiedPsych: 40.0, WeakExplanation: 60.0}},
			},
		},
		ReaderHitMap: &ReaderHitMap{
			Chapters: []ChapterHitProfile{
				{Chapter: 1, ReaderHitGap: 12.5},
				// Chapter 99 missing from ReaderHitMap
			},
		},
	}
	_, err := BuildScoreDistributionFromQualityReport(report)
	if err == nil {
		t.Fatal("expected error for chapter mismatch, got nil")
	}
}

func TestScoreDistributionInput_DistributionMap(t *testing.T) {
	input := &ScoreDistributionInput{
		ChapterCount: 2,
		Chapters: []ScoreDistributionChapter{
			{Chapter: 1, Somatic: 10.0, Action: 20.0, Sensory: 30.0, EmbodiedPsych: 40.0, Explanation: 50.0, Gap: 5.0},
			{Chapter: 2, Somatic: 15.0, Action: 25.0, Sensory: 35.0, EmbodiedPsych: 45.0, Explanation: 55.0, Gap: 10.0},
		},
	}

	dist := input.DistributionMap()

	if len(dist["somatic"]) != 2 {
		t.Errorf("expected 2 somatic values, got %d", len(dist["somatic"]))
	}
	if dist["somatic"][0] != 10.0 || dist["somatic"][1] != 15.0 {
		t.Errorf("somatic values mismatch: %v", dist["somatic"])
	}
	if len(dist["gap"]) != 2 {
		t.Errorf("expected 2 gap values, got %d", len(dist["gap"]))
	}
	if dist["gap"][0] != 5.0 || dist["gap"][1] != 10.0 {
		t.Errorf("gap values mismatch: %v", dist["gap"])
	}

	// Verify all expected keys exist.
	expectedKeys := []string{"somatic", "action", "sensory", "embodied_psych", "explanation", "gap"}
	for _, key := range expectedKeys {
		if _, ok := dist[key]; !ok {
			t.Errorf("missing key %q in distribution map", key)
		}
	}
}
