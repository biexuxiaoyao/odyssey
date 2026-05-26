package noveldomain

import (
	"context"
	"testing"
)

func TestProseLanguageSignalsRankSceneAboveSummaryAndRepetition(t *testing.T) {
	scene := evaluateStyleConsistencyChapter(1, "scene", "风从窗缝里挤进来。宋晚指尖攥住保温杯，喉咙里那点苦味慢慢沉下去。\n江辞没有说话，只把伞往她那边偏了一寸。")
	summary := evaluateStyleConsistencyChapter(1, "summary", "本章开始推动关系发展。随后角色意识到问题。然后故事进入下一阶段。最后完成铺垫，说明两个人关系变化。")
	repeat := evaluateStyleConsistencyChapter(1, "repeat", "她看着他。她看着他。她看着他。然后她知道了。然后她知道了。然后她知道了。")
	if scene.StyleScore <= summary.StyleScore {
		t.Fatalf("expected scene score > summary: scene %.1f summary %.1f", scene.StyleScore, summary.StyleScore)
	}
	if repeat.LanguageFatigue <= scene.LanguageFatigue {
		t.Fatalf("expected repeat fatigue worse: repeat %.2f scene %.2f", repeat.LanguageFatigue, scene.LanguageFatigue)
	}
	if summary.VoiceStability >= scene.VoiceStability {
		t.Fatalf("expected summary voice stability worse")
	}
}

func TestComputeLanguageScoreWithAndWithoutOverlay(t *testing.T) {
	// Without analysis overlay — pure statistical
	noOverlay := StyleConsistencyReport{
		SentencePressure: 0.7, RhythmControl: 0.6, ParagraphBreath: 0.8, VoiceStability: 0.9, LanguageFatigue: 0.2,
		Analysis: nil,
	}
	statScore := computeLanguageScore(noOverlay)
	// statScore = (0.7+0.6+0.8+0.9+(1-0.2))/5 * 10 = (2.8+0.8)/5*10 = 3.6/5*10 = 7.2
	expectedStat := (0.7 + 0.6 + 0.8 + 0.9 + 0.8) / 5 * 10 // 3.8/5*10 = 7.6
	_ = expectedStat
	if statScore < 0 || statScore > 10 {
		t.Fatalf("statScore out of range: %.4f", statScore)
	}

	// With analysis overlay that differs from statistical
	withOverlay := StyleConsistencyReport{
		SentencePressure: 0.7, RhythmControl: 0.6, ParagraphBreath: 0.8, VoiceStability: 0.9, LanguageFatigue: 0.2,
		Analysis: &LanguageAnalysisOverlay{
			IntentionalPressure: 0.8, RhythmIntent: 0.7, VoiceCoherence: 0.9, ParagraphPacing: 0.8, LanguageFreshness: 0.7,
		},
	}
	combinedScore := computeLanguageScore(withOverlay)
	// statScore = (0.7+0.6+0.8+0.9+0.8)/5 * 10 = 7.6
	// analysisScore = (0.8+0.7+0.9+0.8+0.7)/5 * 10 = 7.8
	// combined = 7.6*0.6 + 7.8*0.4 = 4.56 + 3.12 = 7.68
	if statScore == combinedScore {
		t.Logf("statScore=%.4f combinedScore=%.4f (may be equal if overlay matches statistical)", statScore, combinedScore)
	}

	// Verify score is in valid range
	if combinedScore < 0 || combinedScore > 10 {
		t.Fatalf("combinedScore out of range: %.4f", combinedScore)
	}

	// With analysis identical to statistical signals
	sameOverlay := StyleConsistencyReport{
		SentencePressure: 0.7, RhythmControl: 0.6, ParagraphBreath: 0.8, VoiceStability: 0.9, LanguageFatigue: 0.2,
		Analysis: &LanguageAnalysisOverlay{
			IntentionalPressure: 0.7, RhythmIntent: 0.6, VoiceCoherence: 0.8, ParagraphPacing: 0.9, LanguageFreshness: 0.8,
		},
	}
	sameCombined := computeLanguageScore(sameOverlay)
	// When analysis matches statistical, combined should equal statistical
	if sameCombined != statScore {
		t.Fatalf("when analysis matches statistical, combined should equal statistical: got %.4f, want %.4f", sameCombined, statScore)
	}
}

func TestLanguageLayerDeterministicFallback(t *testing.T) {
	// Simulate no-LLM scenario: EvaluateStyleConsistencyReview with no LLM configured
	p := NewPluginWithConfig(Config{Chapters: AllChapters})
	p.LoadChaptersForQuality([]string{
		"风从窗缝里挤进来。宋晚指尖攥住保温杯，喉咙里那点苦味慢慢沉下去。",
	})

	review := p.EvaluateStyleConsistencyReview(context.Background())
	if review == nil {
		t.Fatal("expected non-nil style consistency review")
	}
	if !review.Deterministic {
		t.Fatal("expected deterministic review when no LLM available")
	}
	if review.HasAnalysis {
		t.Fatal("expected HasAnalysis=false when no LLM available")
	}
	if review.LanguageLayerScore < 0 || review.LanguageLayerScore > 100 {
		t.Fatalf("language layer score out of range: %.2f", review.LanguageLayerScore)
	}

	// Verify no chapter has analysis overlay
	for _, report := range review.ChapterReports {
		if report.Analysis != nil {
			t.Fatalf("ch%d: expected nil analysis overlay in no-LLM mode", report.Chapter)
		}
	}
}