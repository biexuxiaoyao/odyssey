package noveldomain

import "testing"

func TestRevisionLoopP5AndP3AndEchoSoftDebt(t *testing.T) {
	report := NovelQualityReport{
		AestheticRevisionTasks: []IntentRevisionTask{{ID: "p5-1", Type: FindingCorrectButFlat, ChapterID: "ch03"}, {ID: "echo-1", Type: FindingEchoStructure, ChapterID: "ch01"}},
		ReaderSignals:          &ReaderSignalSummary{Findings: []ReaderFinding{{Type: ObservationIssue, Chapter: "ch05", Text: "退缩动机不足"}, {Type: ObservationQuestion, Chapter: "ch01", Text: "回响结构是否过密"}}},
	}
	art := BuildRevisionLoopArtifact(report)
	if len(art.Items) < 5 {
		t.Fatalf("expected p5+p3+merged items, got %+v", art.Items)
	}
	hasP5, hasP3, echoHold := false, false, false
	for _, it := range art.Items {
		if it.FindingSource == "IntentFinding" && it.NextDecision == "continue_revision" {
			hasP5 = true
		}
		if it.FindingSource == "ReaderFinding" && it.NextDecision == "continue_revision" {
			hasP3 = true
		}
		if it.FindingType == string(FindingEchoStructure) && it.NextDecision == "hold_as_soft_debt" {
			echoHold = true
		}
	}
	if !hasP5 || !hasP3 || !echoHold {
		t.Fatalf("unexpected loop items: %+v", art.Items)
	}
}
