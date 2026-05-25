package noveldomain

import (
	"context"
	"fmt"
	"testing"
)

func TestLanguageLayerBreakdownIncludesAllChapterSignals(t *testing.T) {
	p := NewPluginWithConfig(Config{Chapters: AllChapters})
	p.LoadChaptersForQuality([]string{
		"风从窗缝里挤进来。宋晚指尖攥住保温杯，喉咙里那点苦味慢慢沉下去。\n江辞没有说话，只把伞往她那边偏了一寸。",
		"本章开始推动关系发展。随后角色意识到问题。然后故事进入下一阶段。最后完成铺垫，说明两个人关系变化。",
		"她看着他。她看着他。她看着他。然后她知道了。然后她知道了。然后她知道了。",
	})

	report := p.EvaluateNovelQuality(context.Background(), &FinalAuditReport{Passed: true})
	if report.LanguageLayerBreakdown == nil {
		t.Fatal("expected non-nil language layer breakdown")
	}
	if len(report.LanguageLayerBreakdown) != len(report.StyleConsistency.ChapterReports) {
		t.Fatalf("got %d chapter signals, want %d: %#v", len(report.LanguageLayerBreakdown), len(report.StyleConsistency.ChapterReports), report.LanguageLayerBreakdown)
	}

	for _, chapter := range report.StyleConsistency.ChapterReports {
		key := fmt.Sprintf("ch%d", chapter.Chapter)
		got, ok := report.LanguageLayerBreakdown[key]
		if !ok {
			t.Fatalf("missing language layer signals for %s", key)
		}
		want := LanguageChapterSignals{
			SentencePressure: chapter.SentencePressure,
			RhythmControl:    chapter.RhythmControl,
			ParagraphBreath:  chapter.ParagraphBreath,
			VoiceStability:   chapter.VoiceStability,
			LanguageFatigue:  chapter.LanguageFatigue,
		}
		assertLanguageSignals(t, got, want)
	}
}

func TestLanguageLayerBreakdownCopiesMockReportSignals(t *testing.T) {
	review := &StyleConsistencyReview{ChapterReports: []StyleConsistencyReport{
		{Chapter: 1, SentencePressure: 0.11, RhythmControl: 0.12, ParagraphBreath: 0.13, VoiceStability: 0.14, LanguageFatigue: 0.15},
		{Chapter: 2, SentencePressure: 0.21, RhythmControl: 0.22, ParagraphBreath: 0.23, VoiceStability: 0.24, LanguageFatigue: 0.25},
		{Chapter: 3, SentencePressure: 0.31, RhythmControl: 0.32, ParagraphBreath: 0.33, VoiceStability: 0.34, LanguageFatigue: 0.35},
	}}

	breakdown := buildLanguageLayerBreakdown(review)
	if breakdown == nil {
		t.Fatal("expected non-nil language layer breakdown")
	}
	if len(breakdown) != 3 {
		t.Fatalf("got %d chapter signals, want 3: %#v", len(breakdown), breakdown)
	}

	assertLanguageSignals(t, breakdown["ch1"], LanguageChapterSignals{SentencePressure: 0.11, RhythmControl: 0.12, ParagraphBreath: 0.13, VoiceStability: 0.14, LanguageFatigue: 0.15})
	assertLanguageSignals(t, breakdown["ch2"], LanguageChapterSignals{SentencePressure: 0.21, RhythmControl: 0.22, ParagraphBreath: 0.23, VoiceStability: 0.24, LanguageFatigue: 0.25})
	assertLanguageSignals(t, breakdown["ch3"], LanguageChapterSignals{SentencePressure: 0.31, RhythmControl: 0.32, ParagraphBreath: 0.33, VoiceStability: 0.34, LanguageFatigue: 0.35})
}

func TestLanguageLayerBreakdownEmptyChaptersIsNonNil(t *testing.T) {
	p := NewPluginWithConfig(Config{Chapters: AllChapters})
	p.LoadChaptersForQuality(nil)

	report := p.EvaluateNovelQuality(context.Background(), &FinalAuditReport{Passed: true})
	if report.LanguageLayerBreakdown == nil {
		t.Fatal("expected non-nil language layer breakdown for empty chapter list")
	}
	if len(report.LanguageLayerBreakdown) != 0 {
		t.Fatalf("got %d language layer signals, want 0", len(report.LanguageLayerBreakdown))
	}
}

func assertLanguageSignals(t *testing.T, got, want LanguageChapterSignals) {
	t.Helper()
	if got != want {
		t.Fatalf("language signals mismatch\n got: %#v\nwant: %#v", got, want)
	}
}
