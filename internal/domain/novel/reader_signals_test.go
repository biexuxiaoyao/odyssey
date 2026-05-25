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
