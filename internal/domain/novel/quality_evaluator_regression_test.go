package noveldomain

import (
	"context"
	"strings"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

func TestRuneContextWindowHandlesChineseByteIndex(t *testing.T) {
	text := strings.Repeat("中", 120) + "秘密" + strings.Repeat("药", 120)
	idx := strings.Index(text, "秘密")
	if idx < 0 {
		t.Fatal("missing marker")
	}
	window := runeContextWindow(text, idx, len([]rune("秘密")), 60)
	if !strings.Contains(window, "秘密") {
		t.Fatalf("context window missing match: %q", window)
	}
}

func TestBuildValidatorFailureClusters(t *testing.T) {
	chapters := []ChapterQualityReport{
		{Chapter: 1, ValidatorResults: []ValidatorQualityMetric{{Name: "world_rules_compliance", Passed: false, Severity: quality.Warn.String(), Message: "world rules: ch01 — 1 issues", Details: map[string]interface{}{"issues": []interface{}{"active plot thread \"药味联结\" from prior chapter not causally connected in ch01 text"}}}}},
		{Chapter: 2, ValidatorResults: []ValidatorQualityMetric{{Name: "world_rules_compliance", Passed: false, Severity: quality.Warn.String(), Message: "world rules: ch02 — 1 issues", Details: map[string]interface{}{"issues": []interface{}{"active plot thread \"药味联结\" from prior chapter not causally connected in ch02 text"}}}}},
	}

	clusters := buildValidatorFailureClusters(chapters)
	if len(clusters) != 1 {
		t.Fatalf("got %d clusters, want 1: %#v", len(clusters), clusters)
	}
	if clusters[0].Count != 2 || len(clusters[0].Chapters) != 2 {
		t.Fatalf("unexpected cluster aggregation: %#v", clusters[0])
	}
}

func TestFinalAuditIssueDetailsPersistIdentities(t *testing.T) {
	report := &FinalAuditReport{
		UnresolvedForeshadowing: []ForeshadowingGap{{Description: "药盒", PlantedChapter: 19, PayoffChapter: 23, Status: "unresolved"}},
		UnresolvedThreads:       []PlotThreadGap{{Title: "江辞退缩", IntroducedChapter: 5, ResolvedChapter: 0, Status: "active"}},
		OrphanedObjects:         []ObjectGap{{Name: "保温杯", TrajectoryType: "echo", Status: "orphaned", LastSeenChapter: 24}},
		MetaBeliefDrift:         []MetaBeliefGap{{BelieverID: "song_wan", TargetID: "jiang_ci", SubjectID: "退缩", DriftDescription: "偏差"}},
	}

	counts := countFinalAuditIssues(report)
	if counts.UnresolvedForeshadowing != 1 || counts.UnresolvedThreads != 1 || counts.OrphanedObjects != 1 || counts.MetaBeliefDrift != 1 {
		t.Fatalf("unexpected counts: %#v", counts)
	}
	if counts.ForeshadowingDetails[0].Description != "药盒" || counts.ThreadDetails[0].Title != "江辞退缩" || counts.ObjectDetails[0].Name != "保温杯" || counts.MetaBeliefDetails[0].BelieverID != "song_wan" {
		t.Fatalf("details not preserved: %#v", counts)
	}
}

func TestEvaluateNovelQualityIncludesValidatorFailureClusters(t *testing.T) {
	p := NewPluginWithConfig(Config{Chapters: AllChapters})
	p.chapters = []string{"太短"}
	report := p.EvaluateNovelQuality(context.Background(), &FinalAuditReport{Passed: true})
	if len(report.ValidatorFailureClusters) == 0 {
		t.Fatal("expected validator failure clusters for short chapter")
	}
}
