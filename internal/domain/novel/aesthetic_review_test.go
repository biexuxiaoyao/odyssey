package noveldomain

import (
	"strings"
	"testing"
)

// ──────────────────── Helpers ────────────────────

func ref(id, kind, chapterID string) SourceRef {
	return SourceRef{
		Kind:      kind,
		ID:        id,
		ChapterID: chapterID,
		Source:    "test",
		Display:   kind + ":" + id,
	}
}

func sceneEvent(id string, eventType string) SceneEvent {
	return SceneEvent{Ref: ref(id, "event", "ch01"), Type: eventType}
}

func motifMention(motif string, level int) MotifMention {
	return MotifMention{
		Ref:   ref(motif+"_"+itoa(level), "motif", "ch01"),
		Motif: motif,
		Level: level,
	}
}

func objRef(objID string, stage string) ObjectRef {
	return ObjectRef{
		Ref:    ref(objID+"_"+stage, "object", "ch01"),
		Object: objID,
		Stage:  stage,
	}
}

func characterConstraint(char string, constraint string, respected bool) CharacterConstraintInfo {
	return CharacterConstraintInfo{
		Character:  char,
		Constraint: constraint,
		Respected:  respected,
		Ref:        ref(char+"_constraint", "constraint", "ch01"),
	}
}

func knowledgeRef(char string, knowledge string, isNew bool, isMisread bool) KnowledgeStateRef {
	return KnowledgeStateRef{
		Character: char,
		Knowledge: knowledge,
		IsNew:     isNew,
		IsMisread: isMisread,
		Ref:       ref(char+"_knowledge", "knowledge", "ch01"),
	}
}

func relDelta(pair string, before, after float64) RelationshipDelta {
	return RelationshipDelta{
		Pair:   pair,
		Before: before,
		After:  after,
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	d := i
	r := ""
	for d > 0 {
		r = string(rune('0'+d%10)) + r
		d /= 10
	}
	return r
}

// ──────────────────── Fixture: Good Silence ────────────────────

func fixtureGoodSilence() StructuredEvidence {
	return StructuredEvidence{
		ChapterID: "ch01",
		SceneEvents: []SceneEvent{
			sceneEvent("silence_scene_1", "action"),
		},
		CharacterConstraints: []CharacterConstraintInfo{
			characterConstraint("江辞", "克制", true),
		},
		KnowledgeStateRefs: []KnowledgeStateRef{
			knowledgeRef("江辞", "对宋晚的感情", false, false),
		},
	}
}

func TestFixtureGoodSilence(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewSilenceQualityEvaluator(contract)
	evidence := fixtureGoodSilence()

	input := SilenceInput{
		ChapterID:            evidence.ChapterID,
		SceneEvents:          evidence.SceneEvents,
		CharacterConstraints: evidence.CharacterConstraints,
		KnowledgeStateRefs:   evidence.KnowledgeStateRefs,
	}

	result := eval.Evaluate(input)

	if result.Class != SilenceMotivatedEvidenced {
		t.Errorf("expected motivated_evidenced, got %s", result.Class)
	}
	if result.AutoRepairAllowed {
		t.Error("expected auto_repair_allowed = false for good silence")
	}
	if result.Confidence != 0.85 {
		t.Errorf("expected confidence 0.85, got %.2f", result.Confidence)
	}
	if result.Finding == nil {
		t.Fatal("expected finding")
	}
	if result.Finding.AutoRepairAllowed {
		t.Error("expected finding.AutoRepairAllowed = false")
	}
}

// ──────────────────── Fixture: Bad Silence ────────────────────

func fixtureBadSilence() StructuredEvidence {
	return StructuredEvidence{
		ChapterID:   "ch02",
		SceneEvents: []SceneEvent{
			// No action/dialogue/expression events
		},
		CharacterConstraints: []CharacterConstraintInfo{
			// No constraints that explain silence
		},
		KnowledgeStateRefs: []KnowledgeStateRef{
			// No misread knowledge
		},
	}
}

func TestFixtureBadSilence(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewSilenceQualityEvaluator(contract)
	evidence := fixtureBadSilence()

	input := SilenceInput{
		ChapterID:            evidence.ChapterID,
		SceneEvents:          evidence.SceneEvents,
		CharacterConstraints: evidence.CharacterConstraints,
		KnowledgeStateRefs:   evidence.KnowledgeStateRefs,
	}

	result := eval.Evaluate(input)

	if result.Class != SilenceUnmotivatedUnsupported {
		t.Errorf("expected unmotivated_unsupported, got %s", result.Class)
	}
	if !result.AutoRepairAllowed {
		t.Error("expected auto_repair_allowed = true for bad silence")
	}
	if result.Confidence != 0.90 {
		t.Errorf("expected confidence 0.90, got %.2f", result.Confidence)
	}
	if result.Finding == nil {
		t.Fatal("expected finding")
	}
	if result.Finding.Type != FindingSilenceQuality {
		t.Errorf("expected finding type silence_quality, got %s", result.Finding.Type)
	}
}

// ──────────────────── Fixture: Intentional Restraint ────────────────────

func fixtureIntentionalRestraint() StructuredEvidence {
	return StructuredEvidence{
		ChapterID:   "ch03",
		SceneEvents: []SceneEvent{
			// No action evidence — deliberate
		},
		CharacterConstraints: []CharacterConstraintInfo{
			characterConstraint("江辞", "克制", true),
		},
		KnowledgeStateRefs: []KnowledgeStateRef{
			knowledgeRef("江辞", "对宋晚的感情", false, true), // misread → restraint
		},
	}
}

func TestFixtureIntentionalRestraint(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewSilenceQualityEvaluator(contract)
	evidence := fixtureIntentionalRestraint()

	input := SilenceInput{
		ChapterID:            evidence.ChapterID,
		SceneEvents:          evidence.SceneEvents,
		CharacterConstraints: evidence.CharacterConstraints,
		KnowledgeStateRefs:   evidence.KnowledgeStateRefs,
	}

	result := eval.Evaluate(input)

	if result.Class != SilenceIntentionalRestraint {
		t.Errorf("expected intentional_restraint, got %s", result.Class)
	}
	if result.AutoRepairAllowed {
		t.Error("expected auto_repair_allowed = false for intentional restraint")
	}
	if result.RepairStrategy != RepairPreserveRestraint {
		t.Errorf("expected repair strategy preserve_restraint_slow_lane, got %s", result.RepairStrategy)
	}
}

// ──────────────────── Fixture: Motivated Under-Evidenced Silence ────────────────────

func fixtureMotivatedUnderEvidenced() StructuredEvidence {
	return StructuredEvidence{
		ChapterID:   "ch04",
		SceneEvents: []SceneEvent{
			// No action evidence
		},
		CharacterConstraints: []CharacterConstraintInfo{
			characterConstraint("宋晚", "骄傲", true), // internal motivation
		},
		KnowledgeStateRefs: []KnowledgeStateRef{
			// No misread (not intentional restraint)
		},
	}
}

func TestFixtureMotivatedUnderEvidenced(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewSilenceQualityEvaluator(contract)
	evidence := fixtureMotivatedUnderEvidenced()

	input := SilenceInput{
		ChapterID:            evidence.ChapterID,
		SceneEvents:          evidence.SceneEvents,
		CharacterConstraints: evidence.CharacterConstraints,
		KnowledgeStateRefs:   evidence.KnowledgeStateRefs,
	}

	result := eval.Evaluate(input)

	if result.Class != SilenceMotivatedUnderEvidenced {
		t.Errorf("expected motivated_under_evidenced, got %s", result.Class)
	}
	if result.AutoRepairAllowed {
		t.Error("expected auto_repair_allowed = false after P3-03 calibration")
	}
	if result.RepairStrategy != RepairAddActionEvidence {
		t.Errorf("expected repair strategy add_action_evidence_not_dialogue, got %s", result.RepairStrategy)
	}
}

// ──────────────────── Fixture: Object Life Only ────────────────────

func fixtureObjectLifeOnly() StructuredEvidence {
	return StructuredEvidence{
		ChapterID: "ch05",
		ObjectRefs: []ObjectRef{
			objRef("thermos", "life_object"),
		},
	}
}

func TestFixtureObjectLifeOnly(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewObjectWeightEvaluator(contract)
	evidence := fixtureObjectLifeOnly()

	input := ObjectInput{
		ChapterID:  evidence.ChapterID,
		ObjectRefs: evidence.ObjectRefs,
	}

	result := eval.Evaluate(input)

	if len(result.Results) == 0 {
		t.Fatal("expected at least one result")
	}

	// Find thermos result
	var thermosResult *ObjectResult
	for i, r := range result.Results {
		if r.ObjectDef.ID == "thermos" {
			thermosResult = &result.Results[i]
			break
		}
	}
	if thermosResult == nil {
		t.Fatal("expected thermos result")
	}

	if thermosResult.CurrentStage != "life_object" {
		t.Errorf("expected stage life_object, got %s", thermosResult.CurrentStage)
	}
	if thermosResult.ExpectedStage != "relationship_object" {
		t.Errorf("expected next stage relationship_object, got %s", thermosResult.ExpectedStage)
	}
	if thermosResult.FuturePayoffRisk != "high" {
		t.Errorf("expected high payoff risk when stuck at life_object, got %s", thermosResult.FuturePayoffRisk)
	}
	if thermosResult.Finding == nil {
		t.Fatal("expected finding for stuck object")
	}
	if thermosResult.Finding.Type != FindingObjectWeight {
		t.Errorf("expected finding type object_weight, got %s", thermosResult.Finding.Type)
	}
	if !thermosResult.Finding.AutoRepairAllowed {
		t.Error("expected auto_repair_allowed = true for stuck object")
	}
}

// ──────────────────── Fixture: Object with Misread ────────────────────

func fixtureObjectMisread() StructuredEvidence {
	return StructuredEvidence{
		ChapterID: "ch10",
		ObjectRefs: []ObjectRef{
			objRef("letter_prescription", "life_object"),
			objRef("letter_prescription", "misread_object"),
		},
	}
}

func TestFixtureObjectMisread(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewObjectWeightEvaluator(contract)
	evidence := fixtureObjectMisread()

	input := ObjectInput{
		ChapterID:  evidence.ChapterID,
		ObjectRefs: evidence.ObjectRefs,
	}

	result := eval.Evaluate(input)

	var letterResult *ObjectResult
	for i, r := range result.Results {
		if r.ObjectDef.ID == "letter_prescription" {
			letterResult = &result.Results[i]
			break
		}
	}
	if letterResult == nil {
		t.Fatal("expected letter_prescription result")
	}

	if letterResult.CurrentStage != "misread_object" {
		t.Errorf("expected stage misread_object, got %s", letterResult.CurrentStage)
	}
	if letterResult.ExpectedStage != "delayed_testimony" {
		t.Errorf("expected next stage delayed_testimony, got %s", letterResult.ExpectedStage)
	}
	if letterResult.FuturePayoffRisk != "medium" {
		t.Errorf("expected medium risk at misread stage, got %s", letterResult.FuturePayoffRisk)
	}
}

// ──────────────────── Fixture: Motif Atmosphere Only ────────────────────

func fixtureMotifAtmosphereOnly() StructuredEvidence {
	return StructuredEvidence{
		ChapterID: "ch03",
		MotifMentions: []MotifMention{
			motifMention("medicine_smell", 1), // Level 1: atmosphere only
		},
	}
}

func TestFixtureMotifAtmosphereOnly(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewMotifProgressionEvaluator(contract)
	evidence := fixtureMotifAtmosphereOnly()

	input := MotifInput{
		ChapterID:     evidence.ChapterID,
		MotifMentions: evidence.MotifMentions,
	}

	result := eval.Evaluate(input)

	if len(result.Results) == 0 {
		t.Fatal("expected at least one result")
	}

	medicineResult := result.Results[0]
	if medicineResult.MotifID != "medicine_smell" {
		t.Fatalf("expected medicine_smell, got %s", medicineResult.MotifID)
	}

	if medicineResult.CurrentLevel != MotifLevelAtmosphere {
		t.Errorf("expected Level 1 (atmosphere), got Level %d", medicineResult.CurrentLevel)
	}
	if medicineResult.Finding == nil {
		t.Fatal("expected finding for atmosphere-only motif")
	}
	if medicineResult.Finding.Type != FindingMotifProgression {
		t.Errorf("expected finding type motif_progression, got %s", medicineResult.Finding.Type)
	}
	if !medicineResult.Finding.AutoRepairAllowed {
		t.Error("expected auto_repair_allowed = true")
	}
}

// ──────────────────── Fixture: Motif Changes Distance (Level 3) ────────────────────

func fixtureMotifChangesDistance() StructuredEvidence {
	return StructuredEvidence{
		ChapterID: "ch08",
		MotifMentions: []MotifMention{
			motifMention("medicine_smell", 3), // Level 3: relationship mechanism
		},
	}
}

func TestFixtureMotifChangesDistance(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewMotifProgressionEvaluator(contract)
	evidence := fixtureMotifChangesDistance()

	input := MotifInput{
		ChapterID:     evidence.ChapterID,
		MotifMentions: evidence.MotifMentions,
	}

	result := eval.Evaluate(input)

	medicineResult := result.Results[0]
	if medicineResult.CurrentLevel != MotifLevelRelationshipMechanism {
		t.Errorf("expected Level 3 (relationship_mechanism), got Level %d", medicineResult.CurrentLevel)
	}
	// Level 3 should not have a finding (it's good progression for chapter scope)
	if medicineResult.Finding != nil {
		t.Errorf("expected no finding at Level 3: %s", medicineResult.Finding.Message)
	}
}

// ──────────────────── Fixture: Motif Level Cap (Level 4 capped in chapter) ────────────────────

func TestMotifLevelCapInChapter(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewMotifProgressionEvaluator(contract)

	input := MotifInput{
		ChapterID:     "ch12",
		MotifMentions: []MotifMention{motifMention("medicine_smell", 4)},
		// Not a book/ending review — should be capped
	}

	result := eval.Evaluate(input)

	medicineResult := result.Results[0]
	if !medicineResult.LevelCapped {
		t.Error("expected level_capped = true for chapter-level review with Level 4+")
	}
	if medicineResult.CurrentLevel != MotifLevelRelationshipMechanism {
		t.Errorf("expected capped at Level 3, got Level %d", medicineResult.CurrentLevel)
	}
}

// ──────────────────── Fixture: Motif Level 4 Allowed in Book Review ────────────────────

func TestMotifLevel4AllowedInBookReview(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewMotifProgressionEvaluator(contract)

	input := MotifInput{
		ChapterID:     "book",
		MotifMentions: []MotifMention{motifMention("medicine_smell", 4)},
		IsBookReview:  true,
	}

	result := eval.Evaluate(input)

	medicineResult := result.Results[0]
	if medicineResult.LevelCapped {
		t.Error("expected level_capped = false for book review")
	}
	if medicineResult.CurrentLevel != MotifLevelMemoryTrigger {
		t.Errorf("expected Level 4 (memory_trigger), got Level %d", medicineResult.CurrentLevel)
	}
}

// ──────────────────── Fixture: Correct But Flat ────────────────────

func fixtureCorrectButFlat() StructuredEvidence {
	return StructuredEvidence{
		ChapterID: "ch06",
		SceneEvents: []SceneEvent{
			sceneEvent("plot_event_1", "action"),
			sceneEvent("plot_event_2", "dialogue"),
		},
		CharacterConstraints: []CharacterConstraintInfo{
			characterConstraint("江辞", "克制", true),
		},
		// No motif mentions, no object refs, no relationship deltas → no aesthetic delta
	}
}

func TestFixtureCorrectButFlat(t *testing.T) {
	contract := DefaultNovelContract()
	detector := NewAestheticDeltaDetector(contract)

	evidence := fixtureCorrectButFlat()

	// Run silence eval to produce silence results
	silenceEval := NewSilenceQualityEvaluator(contract)
	silenceInput := SilenceInput{
		ChapterID:            evidence.ChapterID,
		SceneEvents:          evidence.SceneEvents,
		CharacterConstraints: evidence.CharacterConstraints,
	}
	silenceResult := silenceEval.Evaluate(silenceInput)

	// Run object eval
	objectEval := NewObjectWeightEvaluator(contract)
	objectResult := objectEval.Evaluate(ObjectInput{
		ChapterID:  evidence.ChapterID,
		ObjectRefs: evidence.ObjectRefs,
	})

	// Run motif eval
	motifEval := NewMotifProgressionEvaluator(contract)
	motifResult := motifEval.Evaluate(MotifInput{
		ChapterID:     evidence.ChapterID,
		MotifMentions: evidence.MotifMentions,
	})

	deltaInput := DeltaInput{
		ChapterID:            evidence.ChapterID,
		StructurePassed:      true,
		CausalityPassed:      true,
		SilenceResults:       []SilenceResult{silenceResult},
		ObjectResults:        objectResult.Results,
		MotifResults:         motifResult.Results,
		RelationshipDeltas:   evidence.RelationshipDeltas,
		CharacterConstraints: evidence.CharacterConstraints,
	}

	result := detector.Evaluate(deltaInput)

	if !result.IsCorrectButFlat {
		t.Error("expected correct_but_flat = true")
	}
	if result.Finding == nil {
		t.Fatal("expected finding for correct-but-flat")
	}
	if result.Finding.Type != FindingCorrectButFlat {
		t.Errorf("expected finding type correct_but_flat, got %s", result.Finding.Type)
	}
	if !result.Finding.AutoRepairAllowed {
		t.Error("expected auto_repair_allowed = true")
	}
}

// ──────────────────── Fixture: Correct But Flat Avoided (has delta) ────────────────────

func TestCorrectButFlatAvoided(t *testing.T) {
	contract := DefaultNovelContract()
	detector := NewAestheticDeltaDetector(contract)

	input := DeltaInput{
		ChapterID:       "ch07",
		StructurePassed: true,
		CausalityPassed: true,
		RelationshipDeltas: []RelationshipDelta{
			relDelta("江辞/宋晚", 0.5, 0.3), // distance changed → has delta
		},
	}

	result := detector.Evaluate(input)

	if result.IsCorrectButFlat {
		t.Error("expected correct_but_flat = false when relationship distance changes")
	}
	if len(result.Deltas) == 0 {
		t.Error("expected at least one delta")
	}
}

// ──────────────────── Fixture: IntentRevisionTask Builder ────────────────────

func TestIntentRevisionTaskBuilder(t *testing.T) {
	contract := DefaultNovelContract()
	builder := NewIntentRevisionTaskBuilder(contract)

	findings := []IntentFinding{
		{
			Type:              FindingSilenceQuality,
			ChapterID:         "ch04",
			Severity:          SeverityHigh,
			Confidence:        0.82,
			AutoRepairAllowed: true,
			SilenceClass:      SilenceMotivatedUnderEvidenced,
		},
		{
			Type:              FindingObjectWeight,
			ChapterID:         "ch05",
			Severity:          SeverityMedium,
			Confidence:        0.78,
			AutoRepairAllowed: true,
		},
		{
			Type:              FindingCorrectButFlat,
			ChapterID:         "ch06",
			Severity:          SeverityMedium,
			Confidence:        0.70,
			AutoRepairAllowed: false, // should be skipped
		},
		{
			Type:              FindingMotifProgression,
			ChapterID:         "ch03",
			Severity:          SeverityMedium,
			Confidence:        0.75,
			AutoRepairAllowed: true,
		},
	}

	tasks := builder.BuildTasks(findings)

	// Only 3 tasks (the auto_repair_allowed=false finding should be skipped)
	if len(tasks) != 3 {
		t.Errorf("expected 3 tasks, got %d", len(tasks))
	}

	// Sort tasks
	SortTasks(tasks)

	// First task should be P1 (silence evidence, severity high)
	if len(tasks) > 0 {
		if tasks[0].Priority != "P1" {
			t.Errorf("expected first task priority P1, got %s", tasks[0].Priority)
		}
		if tasks[0].Type != FindingSilenceQuality {
			t.Errorf("expected first task type silence_quality, got %s", tasks[0].Type)
		}
	}

	// Verify forbidden changes include contract + finding constraints
	if len(tasks) > 0 {
		if len(tasks[0].ForbiddenChange) == 0 {
			t.Error("expected forbidden changes on task")
		}
		hasDirectConfession := false
		for _, f := range tasks[0].ForbiddenChange {
			if f == "直接表白" {
				hasDirectConfession = true
				break
			}
		}
		if !hasDirectConfession {
			t.Error("expected forbidden change '直接表白' from contract")
		}
	}
}

// ──────────────────── Orchestrator Integration Test ────────────────────

func TestAestheticOrchestratorChapterReview(t *testing.T) {
	orchestrator := NewAestheticReviewOrchestrator(DefaultNovelContract())

	evidence := fixtureGoodSilence()
	review := orchestrator.ReviewChapter(evidence)

	if review.Scope != "chapter" {
		t.Errorf("expected scope chapter, got %s", review.Scope)
	}
	if review.ChapterID != "ch01" {
		t.Errorf("expected chapter_id ch01, got %s", review.ChapterID)
	}
}

func TestAestheticOrchestratorBookReview(t *testing.T) {
	orchestrator := NewAestheticReviewOrchestrator(DefaultNovelContract())

	allEvidence := []StructuredEvidence{
		fixtureGoodSilence(),
		fixtureBadSilence(),
		fixtureMotifAtmosphereOnly(),
		fixtureObjectLifeOnly(),
	}

	review := orchestrator.ReviewBook(allEvidence)

	if review.Scope != "book" {
		t.Errorf("expected scope book, got %s", review.Scope)
	}
	// Should have findings from bad silence and atmosphere-only motif
	findingCount := len(review.Findings)
	if findingCount == 0 {
		t.Error("expected at least one finding from book review")
	}
}

func TestAestheticBuildSummary(t *testing.T) {
	orchestrator := NewAestheticReviewOrchestrator(DefaultNovelContract())

	reviews := make([]IntentReview, 0)
	allEvidence := []StructuredEvidence{
		fixtureGoodSilence(),
		fixtureBadSilence(),
		fixtureObjectLifeOnly(),
	}
	for _, evidence := range allEvidence {
		reviews = append(reviews, orchestrator.ReviewChapter(evidence))
	}

	// Collect findings
	findings := make([]IntentFinding, 0)
	for _, review := range reviews {
		findings = append(findings, review.Findings...)
	}

	tasks := orchestrator.taskBuilder.BuildTasks(findings)
	SortTasks(tasks)

	summary := orchestrator.BuildSummaryFromReviews(reviews, tasks)

	if !summary.Enabled {
		t.Error("expected summary enabled")
	}
	if summary.RevisionTaskCount != len(tasks) {
		t.Errorf("expected task count %d, got %d", len(tasks), summary.RevisionTaskCount)
	}
	if summary.SoftRiskLevel == "" {
		t.Error("expected non-empty risk level")
	}
}

// ──────────────────── RunAestheticReview (Plugin integration) ────────────────────

func TestRunAestheticReview(t *testing.T) {
	p := &Plugin{
		chapters: []string{
			"plain test text without novel evidence",
			"another plain test text without novel evidence",
		},
	}

	summary, tasks := p.runAestheticReview()

	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
	if !summary.Enabled {
		t.Error("expected summary enabled")
	}
	// With empty evidence, there should be no findings
	if summary.RevisionTaskCount != 0 {
		t.Errorf("expected 0 tasks with empty evidence, got %d", summary.RevisionTaskCount)
	}
	if len(tasks) != 0 {
		t.Errorf("expected 0 tasks, got %d", len(tasks))
	}
}

// ──────────────────── SourceRef / StructuredEvidence Tests ────────────────────

func TestSourceRefConstruction(t *testing.T) {
	sr := SourceRef{
		Kind: "event", ID: "ch01.test_event", ChapterID: "ch01",
		Span: &Span{Start: 100, End: 150}, Source: "odyssey",
		Display: "event:ch01.test_event",
	}

	if sr.Kind != "event" {
		t.Errorf("expected kind event, got %s", sr.Kind)
	}
	if sr.Span.Start != 100 || sr.Span.End != 150 {
		t.Errorf("expected span 100-150, got %d-%d", sr.Span.Start, sr.Span.End)
	}
}

func TestStructuredEvidenceFields(t *testing.T) {
	evidence := StructuredEvidence{
		ChapterID: "ch01",
		SceneEvents: []SceneEvent{
			{Ref: ref("e1", "event", "ch01"), Type: "action", Actor: "江辞"},
		},
		MotifMentions: []MotifMention{
			{Ref: ref("m1", "motif", "ch01"), Motif: "medicine_smell", Level: 2},
		},
		RelationshipDeltas: []RelationshipDelta{
			{Pair: "江辞/宋晚", Before: 0.5, After: 0.4},
		},
	}

	if len(evidence.SceneEvents) != 1 {
		t.Errorf("expected 1 scene event, got %d", len(evidence.SceneEvents))
	}
	if evidence.SceneEvents[0].Actor != "江辞" {
		t.Errorf("expected actor 江辞, got %s", evidence.SceneEvents[0].Actor)
	}
	if len(evidence.MotifMentions) != 1 {
		t.Errorf("expected 1 motif mention, got %d", len(evidence.MotifMentions))
	}
	if evidence.MotifMentions[0].Level != 2 {
		t.Errorf("expected motif level 2, got %d", evidence.MotifMentions[0].Level)
	}
}

// ──────────────────── Unmotivated Evidenced Silence Test ────────────────────

func TestUnmotivatedEvidencedSilence(t *testing.T) {
	contract := DefaultNovelContract()
	eval := NewSilenceQualityEvaluator(contract)

	input := SilenceInput{
		ChapterID: "ch05",
		SceneEvents: []SceneEvent{
			sceneEvent("action_without_motivation", "action"),
		},
		// No character constraints (no internal motivation)
		CharacterConstraints: []CharacterConstraintInfo{},
		KnowledgeStateRefs:   []KnowledgeStateRef{},
	}

	result := eval.Evaluate(input)

	if result.Class != SilenceUnmotivatedEvidenced {
		t.Errorf("expected unmotivated_evidenced, got %s", result.Class)
	}
	if result.AutoRepairAllowed {
		t.Error("expected auto_repair_allowed = false")
	}
}

// ──────────────────── DefaultNovelContract Tests ────────────────────

func TestDefaultNovelContract(t *testing.T) {
	contract := DefaultNovelContract()

	if contract.ID != "bing-yang-yang-de-zhong-yao-wei" {
		t.Errorf("unexpected contract ID: %s", contract.ID)
	}
	if contract.Domain != "novel" {
		t.Errorf("unexpected domain: %s", contract.Domain)
	}
	if len(contract.Intent) == 0 {
		t.Error("expected at least one intent")
	}
	if len(contract.ForbiddenRepairs) == 0 {
		t.Error("expected at least one forbidden repair")
	}
	if len(contract.PreferredRepairs) == 0 {
		t.Error("expected at least one preferred repair")
	}
	if len(contract.DomainProfile.Motifs) == 0 {
		t.Error("expected at least one motif profile")
	}
	if len(contract.DomainProfile.AestheticObjects) == 0 {
		t.Error("expected at least one aesthetic object definition")
	}
	if len(contract.DomainProfile.SilenceRules) == 0 {
		t.Error("expected at least one silence rule")
	}
}

// ──────────────────── Delta Detector: Illness Constraint ────────────────────

func TestDeltaIllnessConstraint(t *testing.T) {
	contract := DefaultNovelContract()
	detector := NewAestheticDeltaDetector(contract)

	input := DeltaInput{
		ChapterID:       "ch09",
		StructurePassed: true,
		CausalityPassed: true,
		CharacterConstraints: []CharacterConstraintInfo{
			{Character: "宋晚", Constraint: "illness", Respected: true},
		},
	}

	result := detector.Evaluate(input)

	if result.IsCorrectButFlat {
		t.Error("expected not correct_but_flat when illness constraint affects choice")
	}
	hasIllnessDelta := false
	for _, d := range result.Deltas {
		if d.Type == DeltaIllnessConstrainedChoice {
			hasIllnessDelta = true
			break
		}
	}
	if !hasIllnessDelta {
		t.Error("expected illness_constraint_affected_choice delta")
	}
}

// ──────────────────── SortTasks Ordering ────────────────────

func TestSortTasksOrdering(t *testing.T) {
	tasks := []IntentRevisionTask{
		{ID: "t1", Type: FindingSilenceQuality, Priority: "P2", Confidence: 0.8},
		{ID: "t2", Type: FindingObjectWeight, Priority: "P1", Confidence: 0.9},
		{ID: "t3", Type: FindingMotifProgression, Priority: "P3", Confidence: 0.7},
	}

	SortTasks(tasks)

	if tasks[0].ID != "t2" {
		t.Errorf("expected t2 first (P1), got %s", tasks[0].ID)
	}
	if tasks[1].ID != "t1" {
		t.Errorf("expected t1 second (P2), got %s", tasks[1].ID)
	}
	if tasks[2].ID != "t3" {
		t.Errorf("expected t3 last (P3), got %s", tasks[2].ID)
	}
}

// ──────────────────── Evidence Refs Collection ────────────────────

func TestCollectEvidenceRefs(t *testing.T) {
	evidence := StructuredEvidence{
		ChapterID: "ch01",
		SceneEvents: []SceneEvent{
			{Ref: ref("e1", "event", "ch01"), Type: "action"},
		},
		MotifMentions: []MotifMention{
			{Ref: ref("m1", "motif", "ch01"), Motif: "medicine_smell", Level: 1},
		},
		ObjectRefs: []ObjectRef{
			{Ref: ref("o1", "object", "ch01"), Object: "thermos"},
		},
	}

	refs := collectEvidenceRefs(evidence)
	if len(refs) != 3 {
		t.Errorf("expected 3 refs, got %d", len(refs))
	}
}

// ──────────────────── Echo Evaluator ────────────────────

func TestEchoReviewEvaluator_PartialFailure(t *testing.T) {
	eval := NewEchoReviewEvaluator(nil)

	input := EchoReviewInput{
		ChapterTexts: map[int]string{
			1:  "空气中弥漫着一股中药味，保温杯里的药还温着。五米外的化肥厂冒着烟。",
			25: "没有味道了。空气很干净。烟囱已经拆了。",
			5:  "没有味道了。这件事以后再想。",
		},
	}

	result := eval.Evaluate(input)

	if len(result.Findings) == 0 {
		t.Fatal("expected at least one echo finding for partial failure input")
	}
	t.Logf("Echo findings: %d", len(result.Findings))
	t.Logf("Echo strengths: %d (resolved pairs)", len(result.Strengths))
	t.Logf("Resolved=%d Partial=%d Missing=%d", result.Resolved, result.Partial, result.Missing)

	for _, f := range result.Findings {
		t.Logf("  finding: %s", f.Message[:min(len(f.Message), 120)])
	}
	for _, s := range result.Strengths {
		t.Logf("  strength: %s", s.Strength[:min(len(s.Strength), 120)])
	}

	if result.Missing == 0 && result.Partial == 0 && result.Resolved == len(result.Pairs) {
		t.Log("all echo pairs resolved — unexpected given partial input, but not a failure")
	}
}

func TestEchoReviewEvaluator_FullResolve(t *testing.T) {
	eval := NewEchoReviewEvaluator(nil)

	input := EchoReviewInput{
		ChapterTexts: map[int]string{
			1:  "中药房的门被推开。深蓝色保温杯旋盖拧开，热开水冒着白气。空气中中药味弥漫，苦。一男一女隔着五米。宝塔路上梧桐树落了一地，化肥厂的烟囱还在冒烟。那时候还不知道，这会是最后一次。",
			2:  "黑色旧伞递了过来，伞骨是歪的。他站在门口没有动。",
			4:  "她问他，苦不苦。他说，不苦。她笑了笑。那时候还小，不懂得什么叫真正的不苦。",
			6:  "信是从意大利寄来的，里面夹着一张药方。她看不懂那些意大利文，第一次觉得语言是一种障碍。",
			12: "车站里有人在回头等她。那时候还不知道，这会是最后一次一起走这条路。",
			18: "婚礼那天淋雨了。她站在酒店对面，雨下得很大。再也没有这样的雨了。",
			19: "药盒在抽屉里放了六年，没拆过。她不知道是谁寄的。",
			20: "右手按住了左胸口——动作先于意识。她愣住了。身体记忆是最诚实的。",
			21: "歪骨伞撑开又合上，最后靠在墙角。保温杯已经变成了路人的物件，没有人知道它曾经意味着什么。",
			22: "保温杯在陌生人手里冒着热气。她已经很久没有喝药了。",
			23: "她终于看懂了那张药方。少了一味苦药。原来藏了十几年，她才知道。",
			24: "车站，他去送她，躲在柱子后面。婚礼那天淋雨，没带伞。药盒她认出来了，原来是她寄的。",
			25: "没有味道了，什么味道都没有。空气变得很干净。校门口有人往回走。烟囱拆了，天空变大了。右手按住了左胸口，最后一次。已经不喝药了，药早已不再需要。音乐结束了，几秒钟的安静。一男一女从路边走过，不是他们，是另外的人。",
		},
	}

	result := eval.Evaluate(input)

	t.Logf("Echo findings: %d", len(result.Findings))
	t.Logf("Echo strengths: %d", len(result.Strengths))
	t.Logf("Resolved=%d Partial=%d Missing=%d", result.Resolved, result.Partial, result.Missing)

	for _, s := range result.Strengths {
		t.Logf("  + %s", s.Strength)
	}

	if result.Resolved == 0 && result.Partial == 0 {
		t.Errorf("expected at least some echo pairs to resolve, got 0 resolved, 0 partial")
	}
	if len(result.Strengths) == 0 && len(result.Findings) == 0 {
		t.Errorf("expected at least some findings or strengths, got empty")
	}
}

func TestEchoReviewEvaluator_ProtectionDetection(t *testing.T) {
	eval := NewEchoReviewEvaluator(nil)

	input := EchoReviewInput{
		ChapterTexts: map[int]string{
			1:  "中药房的门被推开。中药味，苦。宝塔路五米。那时候还不知道。",
			25: "空气很干净。他往回走。",
			5:  "没有味道了。这件事以后再想。",
			10: "歪骨伞靠在墙角，他想起了一些事。",
		},
	}

	result := eval.Evaluate(input)

	protCount := countProtectionFailures(result)
	if protCount == 0 {
		t.Error("expected at least one protection failure")
	}

	// Check that the single aggregated finding mentions protection leaks
	foundProtectionCategory := false
	for _, f := range result.Findings {
		if f.Type == FindingEchoStructure && strings.Contains(f.Message, "中间章节保护泄露") {
			foundProtectionCategory = true
			break
		}
	}
	if !foundProtectionCategory {
		t.Error("expected protection leak category in aggregated echo finding")
	}

	// Verify that at most ONE aggregated finding is produced
	if len(result.Findings) > 1 {
		t.Errorf("expected exactly 1 aggregated echo finding, got %d", len(result.Findings))
	}

	t.Logf("Total findings: %d, protection failures: %d", len(result.Findings), protCount)
	t.Logf("Finding message: %s", result.Findings[0].Message)
}

func countProtectionFailures(r EchoReviewResult) int {
	count := 0
	for _, pr := range r.Pairs {
		if !pr.ProtectionOK {
			count++
		}
	}
	return count
}

// ──────────────────── Echo Dedup Test ────────────────────

func TestEchoReviewEvaluator_Dedup(t *testing.T) {
	eval := NewEchoReviewEvaluator(nil)

	// Use a minimal input where every echo pair fails on the same issues
	// (all have missing emotion seed + all early coverage is 0%).
	// Before dedup this would produce 13 findings; after aggregation it must
	// produce exactly 1.
	input := EchoReviewInput{
		ChapterTexts: map[int]string{
			1:  "nothing useful here for any echo pair",
			25: "also nothing useful",
		},
	}

	result := eval.Evaluate(input)

	if len(result.Findings) == 0 {
		t.Fatal("expected at least one aggregated echo finding")
	}
	if len(result.Findings) > 1 {
		t.Errorf("expected exactly 1 aggregated echo finding, got %d", len(result.Findings))
	}

	if result.Findings[0].Type != FindingEchoStructure {
		t.Errorf("expected FindingEchoStructure type, got %s", result.Findings[0].Type)
	}
	if !strings.Contains(result.Findings[0].Message, "回响结构质量") {
		t.Errorf("aggregated message should contain summary prefix, got: %s", result.Findings[0].Message)
	}
	t.Logf("Aggregated echo finding: %s", result.Findings[0].Message)
}

// ──────────────────── Mechanism Failure Detection Tests ────────────────────

// TestAestheticDetectMechanismFailures_All verifies that when aesthetic mechanisms are
// present but prose-grounded emotional payoff is low, both FindingMechanismNoPayoff
// and FindingEmotionNotCashedOut are appended.
func TestAestheticDetectMechanismFailures_All(t *testing.T) {
	contract := DefaultNovelContract()
	orchestrator := NewAestheticReviewOrchestrator(contract)

	evidence := []StructuredEvidence{
		{
			ChapterID: "ch01",
			MotifMentions: []MotifMention{
				motifMention("medicine_smell", 3),
			},
			ProseGroundedScore: 35.0, // low emotional payoff
		},
	}

	findings := []IntentFinding{
		{
			Type:              FindingEchoStructure,
			ChapterID:         "book",
			Severity:          SeverityMedium,
			AutoRepairAllowed: true,
			Message:           "echo issues exist",
		},
	}

	proseScore := averageProseGroundedScore(evidence) // 35.0
	result := detectMechanismFailures(orchestrator, findings, evidence, proseScore)

	// Should have original findings + mechanism_failure findings
	if len(result) <= len(findings) {
		t.Errorf("expected mechanism findings added, got %d findings (original: %d)",
			len(result), len(findings))
	}

	hasMechanismNoPayoff := false
	hasEmotionNotCashedOut := false
	for _, f := range result {
		switch f.Type {
		case FindingMechanismNoPayoff:
			hasMechanismNoPayoff = true
			if f.Confidence < 0.65 || f.Confidence > 0.9 {
				t.Errorf("mechanism_no_payoff confidence %.2f out of range [0.65, 0.9]", f.Confidence)
			}
		case FindingEmotionNotCashedOut:
			hasEmotionNotCashedOut = true
		}
	}

	if !hasMechanismNoPayoff {
		t.Error("expected FindingMechanismNoPayoff when mechanisms exist with low prose score")
	}
	if !hasEmotionNotCashedOut {
		t.Error("expected FindingEmotionNotCashedOut when motif level >= 3 and prose score < 40")
	}
}

// TestDetectMechanismFailures_HighProseScore verifies that no mechanism failures
// are produced when the prose-grounded score is high (mechanisms are working).
func TestAestheticDetectMechanismFailures_HighProseScore(t *testing.T) {
	contract := DefaultNovelContract()
	orchestrator := NewAestheticReviewOrchestrator(contract)

	evidence := []StructuredEvidence{
		{
			ChapterID:         "ch01",
			ProseGroundedScore: 85.0, // high emotional payoff
		},
	}

	findings := []IntentFinding{
		{
			Type:              FindingEchoStructure,
			ChapterID:         "book",
			Severity:          SeverityMedium,
			AutoRepairAllowed: true,
			Message:           "echo issues exist",
		},
	}

	result := detectMechanismFailures(orchestrator, findings, evidence, 85.0)

	var hasMechanismNoPayoff bool
	for _, f := range result {
		if f.Type == FindingMechanismNoPayoff {
			hasMechanismNoPayoff = true
			break
		}
	}
	if hasMechanismNoPayoff {
		t.Error("expected no FindingMechanismNoPayoff when prose score is high")
	}
}

// TestDetectMechanismFailures_NoMechanism verifies that no mechanism failures
// are produced when no aesthetic mechanisms have findings at all.
func TestAestheticDetectMechanismFailures_NoMechanism(t *testing.T) {
	contract := DefaultNovelContract()
	orchestrator := NewAestheticReviewOrchestrator(contract)

	evidence := []StructuredEvidence{
		{
			ChapterID:         "ch01",
			ProseGroundedScore: 20.0,
		},
	}

	// No findings of any mechanism type
	findings := []IntentFinding{}
	proseScore := averageProseGroundedScore(evidence)

	result := detectMechanismFailures(orchestrator, findings, evidence, proseScore)

	// Only the original (empty) findings — no mechanism failure added
	if len(result) != 0 {
		t.Errorf("expected 0 findings when no mechanisms exist, got %d", len(result))
	}
}

// ──────────────────── Dramatic Irony Tests ────────────────────

func TestDramaticIronyEvaluator_MinMet(t *testing.T) {
	eval := NewDramaticIronyEvaluator(nil)

	input := DramaticIronyInput{
		AllEvidence: []StructuredEvidence{
			{
				ChapterID: "ch01",
				KnowledgeStateRefs: []KnowledgeStateRef{
					{Character: "宋晚", Knowledge: "看到江辞"},
				},
			},
			{
				ChapterID: "ch04",
				KnowledgeStateRefs: []KnowledgeStateRef{
					{Character: "宋晚", Knowledge: "砂锅的缺口"},
				},
			},
			{
				ChapterID: "ch06",
				KnowledgeStateRefs: []KnowledgeStateRef{
					{Character: "江辞", Knowledge: "关注宋晚"},
				},
			},
			{
				ChapterID: "ch08",
				KnowledgeStateRefs: []KnowledgeStateRef{
					{Character: "宋晚", Knowledge: "柱子场景"},
				},
			},
			{
				ChapterID: "ch12",
				KnowledgeStateRefs: []KnowledgeStateRef{
					{Character: "宋晚", Knowledge: "毕业分离"},
				},
			},
		},
	}

	result := eval.Evaluate(input)

	if !result.TargetMet {
		t.Errorf("expected target met (>=%d irony moments), got %d", result.TargetMin, result.MomentCount)
	}
	if len(result.Strengths) == 0 {
		t.Error("expected at least one strength when irony target is met")
	}
	if result.Finding != nil {
		t.Errorf("expected no finding when target is met, got: %s", result.Finding.Message)
	}
	if result.MomentCount < result.TargetMin {
		t.Errorf("expected at least %d moments, got %d", result.TargetMin, result.MomentCount)
	}
}

func TestDramaticIronyEvaluator_BelowTarget(t *testing.T) {
	eval := NewDramaticIronyEvaluator(nil)

	input := DramaticIronyInput{
		AllEvidence: []StructuredEvidence{
			{
				ChapterID: "ch01",
				KnowledgeStateRefs: []KnowledgeStateRef{
					{Character: "宋晚", Knowledge: "什么都不知道"},
				},
			},
		},
	}

	result := eval.Evaluate(input)

	if result.TargetMet {
		t.Error("expected target NOT met with only 1 chapter")
	}
	if result.Finding == nil {
		t.Fatal("expected a finding when irony target is not met")
	}
	if result.Finding.Type != FindingDramaticIrony {
		t.Errorf("expected finding type dramatic_irony, got %s", result.Finding.Type)
	}
	if result.Finding.AutoRepairAllowed {
		t.Error("expected auto_repair_allowed = false for dramatic irony")
	}
	if result.MomentCount >= result.TargetMin {
		t.Errorf("expected moment count < %d, got %d", result.TargetMin, result.MomentCount)
	}
}
