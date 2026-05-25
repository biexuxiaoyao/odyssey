package noveldomain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const sourceProse = "chapter_prose"

// ProseEvidenceExtractor deterministically projects chapter prose into the same
// structured evidence stream used by P5. Evaluators still consume structured
// evidence, not raw text.
type ProseEvidenceExtractor struct{}

func NewProseEvidenceExtractor() *ProseEvidenceExtractor { return &ProseEvidenceExtractor{} }

func (x *ProseEvidenceExtractor) Extract(chapterID, text string) StructuredEvidence {
	ev := StructuredEvidence{ChapterID: chapterID}
	if strings.TrimSpace(text) == "" {
		return ev
	}

	prose := make([]ProseEvidence, 0)
	add := func(category, subtype, snippet string, start, end int, signals ...string) SourceRef {
		id := fmt.Sprintf("%s.prose.%s.%03d", chapterID, category, len(prose)+1)
		ref := SourceRef{Kind: category, ID: id, ChapterID: chapterID, Span: &Span{Start: start, End: end}, Source: sourceProse, Display: snippet}
		pe := ProseEvidence{Ref: ref, Category: category, Subtype: subtype, Text: snippet, Signals: signals}
		prose = append(prose, pe)
		return ref
	}

	// Silence: dialogue absence becomes useful only when grounded by body/action
	// or internal-cause prose, otherwise it remains unsupported silence.
	for _, hit := range findAny(text, []string{"没说话", "没有说话", "沉默", "没再开口", "说不出口", "没有问"}) {
		snippet := contextSnippet(text, hit.start, hit.end, 18)
		ref := add("silence", "dialogue_absence", snippet, hit.start, hit.end, "dialogue_absence")
		ev.ProseSignals.SilenceMarkerCount++
		ev.ProseSignals.Refs = append(ev.ProseSignals.Refs, ref)
	}
	for _, hit := range findAny(text, []string{"攥", "捏", "握紧", "松开", "低头", "垂眼", "喉咙", "指尖", "肩", "锁骨", "发抖", "停住", "退后", "避开", "没回头"}) {
		snippet := contextSnippet(text, hit.start, hit.end, 18)
		ref := add("silence", "body_or_action", snippet, hit.start, hit.end, "embodied_evidence")
		ev.SceneEvents = append(ev.SceneEvents, SceneEvent{Ref: ref, Type: "action", Actor: inferActor(snippet), Outcome: "embodied_silence"})
		ev.ProseSignals.EmbodiedEvidenceCount++
		ev.ProseSignals.Refs = append(ev.ProseSignals.Refs, ref)
	}
	for _, hit := range findAny(text, []string{"因为", "不是不", "怕", "不敢", "以为", "误会", "克制", "忍住", "来不及", "不能"}) {
		snippet := contextSnippet(text, hit.start, hit.end, 18)
		ref := add("silence", "internal_motivation", snippet, hit.start, hit.end, "internal_cause")
		ev.CharacterConstraints = append(ev.CharacterConstraints, CharacterConstraintInfo{Character: inferActor(snippet), Constraint: "prose_motivated_silence", Respected: true, Ref: ref})
		ev.ProseSignals.InternalCauseCount++
		ev.ProseSignals.Refs = append(ev.ProseSignals.Refs, ref)
	}

	// Aesthetic objects: object recurrence gains weight only when local context
	// shows relation, misread, delayed testimony, or echo semantics.
	for _, obj := range []struct{ name, id string }{{"保温杯", "thermos"}, {"信", "letter_prescription"}, {"药方", "letter_prescription"}, {"砂锅", "casserole"}} {
		for _, hit := range findAny(text, []string{obj.name}) {
			snippet := contextSnippet(text, hit.start, hit.end, 24)
			stage := inferObjectStage(obj.id, snippet)
			ref := add("object", stage, snippet, hit.start, hit.end, "object_recurrence", stage)
			ev.ObjectRefs = append(ev.ObjectRefs, ObjectRef{Ref: ref, Object: obj.id, Stage: stage, Context: snippet})
			if stage != string(ObjectStageLife) {
				ev.ProseSignals.ImageryShiftCount++
			}
			ev.ProseSignals.ObjectWeightCount++
			ev.ProseSignals.Refs = append(ev.ProseSignals.Refs, ref)
		}
	}

	// Motif transposition: 中药味 should move from atmosphere to body,
	// relationship mechanism, memory trigger, or fate symbol based on context.
	for _, hit := range findAny(text, []string{"中药味", "药味", "苦味", "药香"}) {
		snippet := contextSnippet(text, hit.start, hit.end, 28)
		level := inferMotifLevel(snippet)
		ref := add("motif", fmt.Sprintf("level_%d", level), snippet, hit.start, hit.end, "motif_context")
		ev.MotifMentions = append(ev.MotifMentions, MotifMention{Ref: ref, Motif: "medicine_smell", Level: level, Effect: snippet})
		ev.ProseSignals.MotifTranspositionCount++
		if level >= int(MotifLevelRelationshipMechanism) {
			ev.ProseSignals.ImageryShiftCount++
		}
		ev.ProseSignals.Refs = append(ev.ProseSignals.Refs, ref)
	}

	// Dramatic irony: reveal-before/after-clue evidence. This is consumed by the
	// book-level irony evaluator as structured prose clues.
	for _, hit := range findAny(text, []string{"读者", "她不知道", "他不知道", "柱子后面", "以为", "其实", "后来才知道", "没有看见"}) {
		snippet := contextSnippet(text, hit.start, hit.end, 30)
		if containsAny(snippet, []string{"不知道", "以为", "其实", "柱子", "后来"}) {
			ref := add("dramatic_irony", "reveal_clue", snippet, hit.start, hit.end, "reveal_before_after", "knowledge_asymmetry")
			ev.KnowledgeStateRefs = append(ev.KnowledgeStateRefs, KnowledgeStateRef{Character: inferActor(snippet), Knowledge: snippet, IsMisread: true, Ref: ref})
			ev.ProseSignals.IronyClueCount++
			ev.ProseSignals.Refs = append(ev.ProseSignals.Refs, ref)
		}
	}

	for _, hit := range findAny(text, []string{"于是", "然后", "决定", "去了", "离开", "回到", "开始", "结束", "终于"}) {
		ref := SourceRef{Kind: "prose_function", ID: fmt.Sprintf("%s.prose.function.%03d", chapterID, ev.ProseSignals.FunctionMarkerCount+1), ChapterID: chapterID, Span: &Span{Start: hit.start, End: hit.end}, Source: sourceProse, Display: contextSnippet(text, hit.start, hit.end, 14)}
		ev.ProseSignals.FunctionMarkerCount++
		ev.ProseSignals.Refs = append(ev.ProseSignals.Refs, ref)
	}

	ev.ProseEvidence = prose
	return ev
}

func mergeProseEvidence(dst *StructuredEvidence, prose StructuredEvidence) {
	dst.SceneEvents = append(dst.SceneEvents, prose.SceneEvents...)
	dst.MotifMentions = append(dst.MotifMentions, prose.MotifMentions...)
	dst.ObjectRefs = append(dst.ObjectRefs, prose.ObjectRefs...)
	dst.RelationshipDeltas = append(dst.RelationshipDeltas, prose.RelationshipDeltas...)
	dst.CharacterConstraints = append(dst.CharacterConstraints, prose.CharacterConstraints...)
	dst.KnowledgeStateRefs = append(dst.KnowledgeStateRefs, prose.KnowledgeStateRefs...)
	dst.ProseEvidence = append(dst.ProseEvidence, prose.ProseEvidence...)
	dst.ProseSignals.merge(prose.ProseSignals)
}

func (s *ProseSignalStats) merge(o ProseSignalStats) {
	s.SilenceMarkerCount += o.SilenceMarkerCount
	s.EmbodiedEvidenceCount += o.EmbodiedEvidenceCount
	s.InternalCauseCount += o.InternalCauseCount
	s.ObjectWeightCount += o.ObjectWeightCount
	s.MotifTranspositionCount += o.MotifTranspositionCount
	s.IronyClueCount += o.IronyClueCount
	s.FunctionMarkerCount += o.FunctionMarkerCount
	s.ImageryShiftCount += o.ImageryShiftCount
	s.Refs = append(s.Refs, o.Refs...)
}

type proseHit struct{ start, end int }

func findAny(text string, needles []string) []proseHit {
	out := make([]proseHit, 0)
	for _, n := range needles {
		searchFrom := 0
		for {
			idx := strings.Index(text[searchFrom:], n)
			if idx < 0 {
				break
			}
			byteStart := searchFrom + idx
			byteEnd := byteStart + len(n)
			out = append(out, proseHit{start: utf8.RuneCountInString(text[:byteStart]), end: utf8.RuneCountInString(text[:byteEnd])})
			searchFrom = byteEnd
		}
	}
	return out
}

func contextSnippet(text string, startRune, endRune, radius int) string {
	r := []rune(text)
	if startRune < 0 {
		startRune = 0
	}
	if endRune > len(r) {
		endRune = len(r)
	}
	s := startRune - radius
	if s < 0 {
		s = 0
	}
	e := endRune + radius
	if e > len(r) {
		e = len(r)
	}
	return strings.TrimSpace(string(r[s:e]))
}

func containsAny(text string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(text, n) {
			return true
		}
	}
	return false
}

func inferActor(snippet string) string {
	switch {
	case strings.Contains(snippet, "宋晚"):
		return "宋晚"
	case strings.Contains(snippet, "江辞"):
		return "江辞"
	default:
		return "unknown"
	}
}

func inferObjectStage(objectID, ctx string) string {
	if objectID == "letter_prescription" {
		if containsAny(ctx, []string{"后来", "终于", "才知道", "药方", "真相"}) {
			return string(ObjectStageDelayedTestimony)
		}
		if containsAny(ctx, []string{"误会", "以为", "没寄", "没看"}) {
			return string(ObjectStageMisread)
		}
	}
	if containsAny(ctx, []string{"五年", "后来", "最后", "尾声", "还给", "退回", "墓", "回声", "旧"}) {
		return string(ObjectStageEcho)
	}
	if containsAny(ctx, []string{"递", "给", "替", "一起", "握", "收下", "靠近", "照顾"}) {
		return string(ObjectStageRelationship)
	}
	return string(ObjectStageLife)
}

func inferMotifLevel(ctx string) int {
	switch {
	case containsAny(ctx, []string{"命", "一生", "最后", "墓", "尾声", "再也"}):
		return int(MotifLevelFateSymbol)
	case containsAny(ctx, []string{"想起", "记得", "五年", "旧", "后来", "回到"}):
		return int(MotifLevelMemoryTrigger)
	case containsAny(ctx, []string{"靠近", "退", "避", "照顾", "递", "距离", "说不出口", "没说话", "一起"}):
		return int(MotifLevelRelationshipMechanism)
	case containsAny(ctx, []string{"胃", "喉", "疼", "咳", "病", "喝", "药碗", "发苦"}):
		return int(MotifLevelBodyFact)
	default:
		return int(MotifLevelAtmosphere)
	}
}
