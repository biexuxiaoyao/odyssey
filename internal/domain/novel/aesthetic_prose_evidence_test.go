package noveldomain

import "testing"

func TestProseExtractorSilenceDrivenByProseOnly(t *testing.T) {
	base := StructuredEvidence{ChapterID: "ch01"}
	textA := "宋晚站在门口。她没说话。"
	textB := "宋晚站在门口。她没说话，指尖攥紧杯沿，因为她怕声音发抖。"

	x := NewProseEvidenceExtractor()
	a := base
	mergeProseEvidence(&a, x.Extract("ch01", textA))
	b := base
	mergeProseEvidence(&b, x.Extract("ch01", textB))

	eval := NewSilenceQualityEvaluator(DefaultNovelContract())
	ra := eval.Evaluate(SilenceInput{ChapterID: a.ChapterID, SceneEvents: a.SceneEvents, CharacterConstraints: a.CharacterConstraints, KnowledgeStateRefs: a.KnowledgeStateRefs})
	rb := eval.Evaluate(SilenceInput{ChapterID: b.ChapterID, SceneEvents: b.SceneEvents, CharacterConstraints: b.CharacterConstraints, KnowledgeStateRefs: b.KnowledgeStateRefs})

	if ra.Class == rb.Class {
		t.Fatalf("expected prose-only change to alter silence class, both=%s", ra.Class)
	}
	if rb.Class != SilenceMotivatedEvidenced {
		t.Fatalf("expected embodied motivated silence, got %s", rb.Class)
	}
	if len(rb.Finding.EvidenceRefs) == 0 || rb.Finding.EvidenceRefs[0].Span == nil {
		t.Fatal("expected span-backed prose evidence refs")
	}
}

func TestProseExtractorObjectWeightCase(t *testing.T) {
	ev := NewProseEvidenceExtractor().Extract("ch02", "江辞把保温杯递给宋晚，她握了一下才收下。")
	if len(ev.ObjectRefs) == 0 {
		t.Fatal("expected object refs")
	}
	if ev.ObjectRefs[0].Stage != string(ObjectStageRelationship) {
		t.Fatalf("expected relationship object, got %s", ev.ObjectRefs[0].Stage)
	}
	if ev.ObjectRefs[0].Ref.Span == nil || ev.ObjectRefs[0].Ref.Source != sourceProse {
		t.Fatal("expected prose span ref")
	}
}

func TestProseExtractorMotifTranspositionCase(t *testing.T) {
	ev := NewProseEvidenceExtractor().Extract("ch13", "中药味从她围巾里漫出来，江辞下意识退了一步，距离忽然变得清楚。")
	if len(ev.MotifMentions) == 0 {
		t.Fatal("expected motif mention")
	}
	if ev.MotifMentions[0].Level < int(MotifLevelRelationshipMechanism) {
		t.Fatalf("expected relationship-level motif, got %d", ev.MotifMentions[0].Level)
	}
}

func TestProseExtractorIronyCase(t *testing.T) {
	ev := NewProseEvidenceExtractor().Extract("ch08", "宋晚没有看见柱子后面的江辞，她以为操场上只有自己。")
	if ev.ProseSignals.IronyClueCount == 0 || len(ev.KnowledgeStateRefs) == 0 {
		t.Fatal("expected irony clue knowledge refs")
	}
	if ev.KnowledgeStateRefs[0].Ref.Span == nil {
		t.Fatal("expected span-backed irony ref")
	}
}

func TestCorrectButFlatUsesProseSignals(t *testing.T) {
	d := NewAestheticDeltaDetector(DefaultNovelContract())
	flat := d.Evaluate(DeltaInput{ChapterID: "ch10", StructurePassed: true, CausalityPassed: true, ProseSignals: ProseSignalStats{FunctionMarkerCount: 2}})
	if !flat.IsCorrectButFlat || flat.Finding == nil {
		t.Fatal("expected prose-flat finding")
	}
	scene := d.Evaluate(DeltaInput{ChapterID: "ch10", StructurePassed: true, CausalityPassed: true, CharacterConstraints: []CharacterConstraintInfo{{Character: "宋晚", Constraint: "illness", Respected: true}}, ProseSignals: ProseSignalStats{FunctionMarkerCount: 2, EmbodiedEvidenceCount: 1, MotifTranspositionCount: 1}})
	if scene.IsCorrectButFlat {
		t.Fatal("expected embodied/imagery prose not to be flat")
	}
}

func TestProseExtractorDeterministic(t *testing.T) {
	x := NewProseEvidenceExtractor()
	text := "她没说话，指尖攥紧保温杯。中药味让江辞退了一步，其实她不知道他在柱子后面。"
	a := x.Extract("ch08", text)
	b := x.Extract("ch08", text)
	if len(a.ProseEvidence) != len(b.ProseEvidence) || a.ProseSignals.IronyClueCount != b.ProseSignals.IronyClueCount {
		t.Fatalf("expected deterministic extraction")
	}
}
