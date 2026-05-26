package noveldomain

import "testing"

func TestReaderSignalFallbackMissingPerspectiveAndAftertaste(t *testing.T) {
	review := &ReaderPanelReview{NovelID: "x", Version: ReaderPanelVersion, Perspectives: []PerspectiveReview{{Perspective: DefaultPerspectives()[0], Observations: []ReaderObservation{{Type: ObservationIssue, Chapter: "ch05", Text: "退缩动机不足"}}}}}
	s := NormalizeReaderPanelReview(review)
	if s.ReaderRisk != "medium" && s.ReaderRisk != "high" {
		t.Fatalf("expected non-low reader risk, got %s", s.ReaderRisk)
	}
	if s.ReaderConfidence == "high" {
		t.Fatal("expected fallback to lower confidence")
	}
	if s.ReaderDebt == 0 || len(s.Fallbacks) == 0 {
		t.Fatal("expected reader debt and fallbacks")
	}
	if len(s.Findings) == 0 || s.Findings[0].Severity != "notable" || s.Findings[0].Confidence != "medium" {
		t.Fatalf("expected normalized issue defaults, got %+v", s.Findings)
	}
}

func TestReaderSignalEmptyReviewFallback(t *testing.T) {
	s := NormalizeReaderPanelReview(nil)
	if s.ReaderRisk != "medium" || s.ReaderConfidence != "low" || s.ReaderDebt == 0 {
		t.Fatalf("unexpected nil fallback: %+v", s)
	}
}

func TestReleaseReadinessIncludesReaderSignals(t *testing.T) {
	report := NovelQualityReport{OverallScore: 80, TargetWordRatio: 1, ValidatorPassRate: 1, WeightedValidatorScore: 90, ClosureScoreAvg: 1, KeyDetailCoverage: 1, QualityGateStatus: "warn", ReaderSignals: &ReaderSignalSummary{ReaderRisk: "medium", ReaderConfidence: "medium", ReaderDebt: 4}}
	review := BuildReleaseReadinessReview(report)
	if review.Signals.ReaderRisk != "medium" || review.Signals.ReaderDebt != 4 {
		t.Fatalf("reader signals missing from readiness: %+v", review.Signals)
	}
	foundRisk, foundPriority := false, false
	for _, r := range review.TopRisks {
		if r.Category == "reader_panel" {
			foundRisk = true
		}
	}
	for _, p := range review.RevisionPriorities {
		if p.Category == "reader_panel" {
			foundPriority = true
		}
	}
	if !foundRisk || !foundPriority {
		t.Fatalf("expected reader risk and priority, risks=%+v priorities=%+v", review.TopRisks, review.RevisionPriorities)
	}
}

func TestReaderSignalsToScore(t *testing.T) {
	t.Run("perfect review yields 100", func(t *testing.T) {
		s := ReaderSignalSummary{
			PerspectiveCompleteness: 1.0,
			IssueSeverityScore:      1.0,
			AftertasteCompleteness:  1.0,
			CrossCuttingRichness:    1.0,
			ConfidencePenalty:       0,
		}
		score := readerSignalsToScore(s)
		if score != 100 {
			t.Fatalf("expected 100, got %.1f", score)
		}
	})

	t.Run("terrible review yields 0", func(t *testing.T) {
		s := ReaderSignalSummary{
			PerspectiveCompleteness: 0,
			IssueSeverityScore:      0,
			AftertasteCompleteness:  0,
			CrossCuttingRichness:    0,
			ConfidencePenalty:       100,
		}
		score := readerSignalsToScore(s)
		if score != 0 {
			t.Fatalf("expected 0, got %.1f", score)
		}
	})

	t.Run("mid-range score from moderate signals", func(t *testing.T) {
		// baseScore = 0.5*20 + 0.6*40 + 0.5*20 + 0.3*20 = 10+24+10+6 = 50
		// result = 50 - 15 = 35
		s := ReaderSignalSummary{
			PerspectiveCompleteness: 0.5,
			IssueSeverityScore:      0.6,
			AftertasteCompleteness:  0.5,
			CrossCuttingRichness:    0.3,
			ConfidencePenalty:       15,
		}
		score := readerSignalsToScore(s)
		if score < 30 || score > 40 {
			t.Fatalf("expected ~35, got %.1f", score)
		}
	})

	t.Run("excessive confidence penalty yields zero score", func(t *testing.T) {
		s := ReaderSignalSummary{
			PerspectiveCompleteness: 0.3,
			IssueSeverityScore:      0.3,
			AftertasteCompleteness:  0.3,
			CrossCuttingRichness:    0.3,
			ConfidencePenalty:       60, // caps to 35 in computeContinuousReaderFields; results in <0 here
		}
		score := readerSignalsToScore(s)
		// baseScore = 0.3*20 + 0.3*40 + 0.3*20 + 0.3*20 = 6+12+6+6 = 30
		// result = 30 - 60 = -30 → clamped to 0
		if score != 0 {
			t.Fatalf("expected 0, got %.1f", score)
		}
	})
}

func TestNormalizeReaderPanelReview(t *testing.T) {
	t.Run("nil review returns medium risk with continuous defaults", func(t *testing.T) {
		s := NormalizeReaderPanelReview(nil)
		if s.ReaderRisk != "medium" || s.ReaderConfidence != "low" || s.ReaderDebt != 1 {
			t.Fatalf("unexpected nil fallback: risk=%s conf=%s debt=%d", s.ReaderRisk, s.ReaderConfidence, s.ReaderDebt)
		}
		if s.PerspectiveCompleteness != 0 || s.IssueSeverityScore != 0.7 {
			t.Fatalf("unexpected continuous defaults: pc=%.2f iss=%.2f", s.PerspectiveCompleteness, s.IssueSeverityScore)
		}
	})

	t.Run("continuous score derived from computed fields matches deterministic thresholds", func(t *testing.T) {
		review := &ReaderPanelReview{
			NovelID: "test", Version: ReaderPanelVersion,
			Perspectives: []PerspectiveReview{
				{
					Perspective: DefaultPerspectives()[0],
					Observations: []ReaderObservation{
						{Type: ObservationStrength, Chapter: "ch01", Text: "good", Confidence: "high"},
					},
				},
				{
					Perspective: DefaultPerspectives()[1],
					Observations: []ReaderObservation{
						{Type: ObservationStrength, Chapter: "ch01", Text: "good", Confidence: "high"},
					},
				},
				{
					Perspective: DefaultPerspectives()[2],
					Observations: []ReaderObservation{
						{Type: ObservationStrength, Chapter: "ch01", Text: "good", Confidence: "high"},
					},
				},
			},
			Aftertaste: []AftertasteResponse{
				{Question: DefaultAftertasteQuestions()[0], Signal: "positive"},
				{Question: DefaultAftertasteQuestions()[1], Signal: "mixed"},
				{Question: DefaultAftertasteQuestions()[2], Signal: "positive"},
				{Question: DefaultAftertasteQuestions()[3], Signal: "positive"},
				{Question: DefaultAftertasteQuestions()[4], Signal: "positive"},
			},
			CrossCutting: []CrossCuttingPattern{
				{Title: "test pattern", Description: "test", Perspectives: []ReaderPerspective{PerspectiveSlowBurnEmotion}},
			},
		}
		s := NormalizeReaderPanelReview(review)
		if s.PerspectiveCompleteness != 1.0 {
			t.Fatalf("expected full perspective completeness, got %.2f", s.PerspectiveCompleteness)
		}
		if s.IssueSeverityScore != 1.0 {
			t.Fatalf("expected max issue severity score (no issues), got %.2f", s.IssueSeverityScore)
		}
		if s.AftertasteCompleteness != 1.0 {
			t.Fatalf("expected full aftertaste completeness, got %.2f", s.AftertasteCompleteness)
		}
		if s.CrossCuttingRichness <= 0 {
			t.Fatalf("expected non-zero cross-cutting richness, got %.2f", s.CrossCuttingRichness)
		}
		if s.ReaderRisk != "low" || s.ReaderConfidence != "high" {
			t.Fatalf("expected low risk / high confidence for clean review, got risk=%s conf=%s", s.ReaderRisk, s.ReaderConfidence)
		}
	})

	t.Run("findings with deterministic prefixes add fallback entries", func(t *testing.T) {
		review := &ReaderPanelReview{
			NovelID: "test", Version: ReaderPanelVersion,
			Perspectives: []PerspectiveReview{
				{
					Perspective: DefaultPerspectives()[0],
					Observations: []ReaderObservation{
						{Type: ObservationIssue, Chapter: "ch01", Text: "silence: 沉默缺乏身体锚点", Severity: "mild", Confidence: "medium"},
						{Type: ObservationIssue, Chapter: "ch01", Text: "voice: 对话偏多", Severity: "mild", Confidence: "medium"},
					},
				},
			},
		}
		s := NormalizeReaderPanelReview(review)
		foundSilence := false
		foundVoice := false
		for _, fb := range s.Fallbacks {
			if fb == "deterministic:silence" {
				foundSilence = true
			}
			if fb == "deterministic:voice" {
				foundVoice = true
			}
		}
		if !foundSilence {
			t.Fatal("expected deterministic:silence fallback from finding prefix")
		}
		if !foundVoice {
			t.Fatal("expected deterministic:voice fallback from finding prefix")
		}
	})
}
