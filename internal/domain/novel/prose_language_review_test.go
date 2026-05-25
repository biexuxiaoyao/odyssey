package noveldomain

import "testing"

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
