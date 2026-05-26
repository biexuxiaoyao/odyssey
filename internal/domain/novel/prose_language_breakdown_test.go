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
			Source:           "statistical",
		}
		assertLanguageSignals(t, got, want)
	}

	// Verify all chapters have Source == "statistical" (no LLM available in tests).
	for key, signals := range report.LanguageLayerBreakdown {
		if signals.Source != "statistical" {
			t.Fatalf("%s: expected Source=statistical, got %q", key, signals.Source)
		}
		if signals.Analysis != nil {
			t.Fatalf("%s: expected nil Analysis in no-LLM mode", key)
		}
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

	assertLanguageSignals(t, breakdown["ch1"], LanguageChapterSignals{SentencePressure: 0.11, RhythmControl: 0.12, ParagraphBreath: 0.13, VoiceStability: 0.14, LanguageFatigue: 0.15, Source: "statistical"})
	assertLanguageSignals(t, breakdown["ch2"], LanguageChapterSignals{SentencePressure: 0.21, RhythmControl: 0.22, ParagraphBreath: 0.23, VoiceStability: 0.24, LanguageFatigue: 0.25, Source: "statistical"})
	assertLanguageSignals(t, breakdown["ch3"], LanguageChapterSignals{SentencePressure: 0.31, RhythmControl: 0.32, ParagraphBreath: 0.33, VoiceStability: 0.34, LanguageFatigue: 0.35, Source: "statistical"})

	// Verify Source field on all chapters.
	for key, signals := range breakdown {
		if signals.Source != "statistical" {
			t.Fatalf("%s: expected Source=statistical (no analysis), got %q", key, signals.Source)
		}
	}
}

func TestLanguageLayerBreakdownWithAnalysisOverlay(t *testing.T) {
	review := &StyleConsistencyReview{
		HasAnalysis: true,
		ChapterReports: []StyleConsistencyReport{
			{
				Chapter:          1,
				SentencePressure: 0.11, RhythmControl: 0.12, ParagraphBreath: 0.13, VoiceStability: 0.14, LanguageFatigue: 0.15,
				Analysis: &LanguageAnalysisOverlay{IntentionalPressure: 0.81, RhythmIntent: 0.72, VoiceCoherence: 0.63, ParagraphPacing: 0.54, LanguageFreshness: 0.45},
			},
			{
				Chapter:          2,
				SentencePressure: 0.21, RhythmControl: 0.22, ParagraphBreath: 0.23, VoiceStability: 0.24, LanguageFatigue: 0.25,
				Analysis: nil, // no analysis for this chapter
			},
			{
				Chapter:          3,
				SentencePressure: 0.31, RhythmControl: 0.32, ParagraphBreath: 0.33, VoiceStability: 0.34, LanguageFatigue: 0.35,
				Analysis: &LanguageAnalysisOverlay{IntentionalPressure: 0.91, RhythmIntent: 0.82, VoiceCoherence: 0.73, ParagraphPacing: 0.64, LanguageFreshness: 0.55},
			},
		},
	}

	breakdown := buildLanguageLayerBreakdown(review)
	if len(breakdown) != 3 {
		t.Fatalf("got %d chapter signals, want 3", len(breakdown))
	}

	// ch1 has analysis
	ch1 := breakdown["ch1"]
	if ch1.Source != "statistical+analysis" {
		t.Fatalf("ch1 source: got %q, want %q", ch1.Source, "statistical+analysis")
	}
	if ch1.Analysis == nil {
		t.Fatal("ch1: expected non-nil analysis overlay")
	}
	if ch1.Analysis.IntentionalPressure != 0.81 {
		t.Fatalf("ch1 analysis intentional_pressure: got %.2f, want 0.81", ch1.Analysis.IntentionalPressure)
	}
	if ch1.Analysis.RhythmIntent != 0.72 {
		t.Fatalf("ch1 analysis rhythm_intent: got %.2f, want 0.72", ch1.Analysis.RhythmIntent)
	}
	if ch1.Analysis.VoiceCoherence != 0.63 {
		t.Fatalf("ch1 analysis voice_coherence: got %.2f, want 0.63", ch1.Analysis.VoiceCoherence)
	}

	// ch2 has no analysis
	ch2 := breakdown["ch2"]
	if ch2.Source != "statistical" {
		t.Fatalf("ch2 source: got %q, want %q", ch2.Source, "statistical")
	}
	if ch2.Analysis != nil {
		t.Fatal("ch2: expected nil analysis overlay")
	}

	// ch3 has analysis
	ch3 := breakdown["ch3"]
	if ch3.Source != "statistical+analysis" {
		t.Fatalf("ch3 source: got %q, want %q", ch3.Source, "statistical+analysis")
	}
	if ch3.Analysis == nil {
		t.Fatal("ch3: expected non-nil analysis overlay")
	}
	if ch3.Analysis.IntentionalPressure != 0.91 {
		t.Fatalf("ch3 analysis intentional_pressure: got %.2f, want 0.91", ch3.Analysis.IntentionalPressure)
	}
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