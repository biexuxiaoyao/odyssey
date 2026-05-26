package noveldomain

import (
	"strings"
	"testing"
)

func TestBuildPlanCorrectionFromTask_Silence(t *testing.T) {
	task := IntentRevisionTask{
		ID:        "silence_quality/ch01/P1",
		Type:      FindingSilenceQuality,
		ChapterID: "ch01",
		Summary:   "沉默缺乏动作证据",
	}

	corr := BuildPlanCorrectionFromTask(task)
	if corr == nil {
		t.Fatal("expected non-nil correction for silence quality finding")
	}
	if corr.ChapterID != "ch01" {
		t.Fatalf("expected ch01, got %s", corr.ChapterID)
	}
	if corr.CorrectionSource != CorrectionSourceP5Silence {
		t.Fatalf("expected p5_silence_evidence_gap, got %s", corr.CorrectionSource)
	}
	if len(corr.AddRequiredActionEvidence) == 0 {
		t.Fatal("expected AddRequiredActionEvidence to be populated")
	}
	if len(corr.AddEmotionalCashout) == 0 {
		t.Fatal("expected AddEmotionalCashout to be populated")
	}
	if len(corr.AddForbiddenExplanations) == 0 {
		t.Fatal("expected AddForbiddenExplanations to be populated")
	}
	if len(corr.AddRevisionFocus) == 0 || corr.AddRevisionFocus[0] != "strengthen_action_evidence" {
		t.Fatalf("expected revision focus strengthen_action_evidence, got %v", corr.AddRevisionFocus)
	}
}

func TestBuildPlanCorrectionFromTask_ObjectWeight(t *testing.T) {
	task := IntentRevisionTask{
		ID:        "object_weight/ch02/P2",
		Type:      FindingObjectWeight,
		ChapterID: "ch02",
		Summary:   "物件意义停留在表面",
	}

	corr := BuildPlanCorrectionFromTask(task)
	if corr == nil {
		t.Fatal("expected non-nil correction for object weight finding")
	}
	if corr.CorrectionSource != CorrectionSourceP5ObjectWeight {
		t.Fatalf("expected p5_object_weight_weak, got %s", corr.CorrectionSource)
	}
	if len(corr.AddObjectAgenda) == 0 {
		t.Fatal("expected AddObjectAgenda to be populated")
	}
	if len(corr.AddRequiredActionEvidence) == 0 {
		t.Fatal("expected AddRequiredActionEvidence")
	}
}

func TestBuildPlanCorrectionFromTask_MotifFlat(t *testing.T) {
	task := IntentRevisionTask{
		ID:        "motif_progression/ch03/P3",
		Type:      FindingMotifProgression,
		ChapterID: "ch03",
		Summary:   "母题停留在结构层",
	}

	corr := BuildPlanCorrectionFromTask(task)
	if corr == nil {
		t.Fatal("expected non-nil correction for motif progression finding")
	}
	if corr.CorrectionSource != CorrectionSourceP5MotifFlat {
		t.Fatalf("expected p5_motif_structure_only, got %s", corr.CorrectionSource)
	}
	if len(corr.AddMotifAgenda) == 0 {
		t.Fatal("expected AddMotifAgenda to be populated")
	}
	if len(corr.AddEmotionalCashout) == 0 {
		t.Fatal("expected AddEmotionalCashout")
	}
	if len(corr.AddRevisionFocus) == 0 || corr.AddRevisionFocus[0] != "cash_out_motif" {
		t.Fatalf("expected revision focus cash_out_motif, got %v", corr.AddRevisionFocus)
	}
}

func TestBuildPlanCorrectionFromTask_EchoStructure_ReturnsNil(t *testing.T) {
	task := IntentRevisionTask{
		ID:        "echo_structure/ch01/P5",
		Type:      FindingEchoStructure,
		ChapterID: "ch01",
		Summary:   "echo structure debt",
	}

	corr := BuildPlanCorrectionFromTask(task)
	if corr != nil {
		t.Fatal("expected nil correction for echo_structure — should be prose-only soft debt")
	}
}

func TestBuildPlanCorrectionFromTask_NoChapterID_ReturnsNil(t *testing.T) {
	task := IntentRevisionTask{
		ID:   "silence/no_chapter/P1",
		Type: FindingSilenceQuality,
	}

	corr := BuildPlanCorrectionFromTask(task)
	if corr != nil {
		t.Fatal("expected nil correction for task with empty ChapterID")
	}
}

func TestBuildPlanCorrectionFromReaderFinding_EmotionNotCashedOut(t *testing.T) {
	finding := ReaderFinding{
		Chapter: "ch08",
		Type:    ObservationIssue,
		Text:    "结构成立但情绪未兑现——读者没有被击中",
	}

	corr := BuildPlanCorrectionFromReaderFinding(finding)
	if corr == nil {
		t.Fatal("expected non-nil correction for emotion_not_cashed_out")
	}
	if corr.CorrectionSource != CorrectionSourceP3NoCashout {
		t.Fatalf("expected p3_emotion_not_cashed_out, got %s", corr.CorrectionSource)
	}
	if len(corr.AddEmotionalCashout) == 0 {
		t.Fatal("expected AddEmotionalCashout to be populated")
	}
}

func TestBuildPlanCorrectionFromReaderFinding_OverExplain(t *testing.T) {
	finding := ReaderFinding{
		Chapter: "ch05",
		Type:    ObservationIssue,
		Text:    "这一章解释过多，直接说破了人物的情感动机",
	}

	corr := BuildPlanCorrectionFromReaderFinding(finding)
	if corr == nil {
		t.Fatal("expected non-nil correction for over_explanation")
	}
	if corr.CorrectionSource != CorrectionSourceP3OverExplain {
		t.Fatalf("expected p3_over_explanation, got %s", corr.CorrectionSource)
	}
	if len(corr.AddForbiddenExplanations) == 0 {
		t.Fatal("expected AddForbiddenExplanations")
	}
	if len(corr.AddRevisionFocus) == 0 || corr.AddRevisionFocus[0] != "reduce_explanation" {
		t.Fatalf("expected revision focus reduce_explanation, got %v", corr.AddRevisionFocus)
	}
}

func TestBuildPlanCorrectionFromReaderFinding_Strength_ReturnsNil(t *testing.T) {
	finding := ReaderFinding{
		Chapter: "ch01",
		Type:    ObservationStrength,
		Text:    "这一章写得很好",
	}

	corr := BuildPlanCorrectionFromReaderFinding(finding)
	if corr != nil {
		t.Fatal("expected nil correction for ObservationStrength")
	}
}

func TestBuildPlanCorrectionFromReaderFinding_Question_ReturnsNil(t *testing.T) {
	finding := ReaderFinding{
		Chapter: "ch03",
		Type:    ObservationQuestion,
		Text:    "这里为什么选择这个视角？",
	}

	corr := BuildPlanCorrectionFromReaderFinding(finding)
	if corr != nil {
		t.Fatal("expected nil correction for generic ObservationQuestion")
	}
}

func TestBuildPlanCorrectionFromReaderFinding_NoChapter_ReturnsNil(t *testing.T) {
	finding := ReaderFinding{
		Type: ObservationIssue,
		Text: "情绪未兑现",
	}

	corr := BuildPlanCorrectionFromReaderFinding(finding)
	if corr != nil {
		t.Fatal("expected nil correction for finding with empty Chapter")
	}
}

func TestApplyChapterIntentPlanCorrection_AdditiveMerge(t *testing.T) {
	ch := AllChapters[0]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          1,
		POVCharacterIDs:  []string{"宋晚"},
		WorldInitialized: true,
	}
	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	origCashoutLen := len(plan.EmotionalCashout)

	correction := ChapterIntentPlanCorrection{
		ChapterID:           "ch01",
		CorrectionSource:    CorrectionSourceP5Silence,
		WhyCorrectionNeeded: "test correction",
		AddEmotionalCashout: []string{"新的情绪兑现动作"},
		AddForbiddenExplanations: []string{
			"不能解释沉默原因",
			"不能直接写内心动机",
		},
		AddRevisionFocus:    []string{"strengthen_action_evidence"},
		RemoveRevisionFocus: []string{"cash_out_motif"},
	}

	updated := ApplyChapterIntentPlanCorrection(plan, correction)

	if len(updated.EmotionalCashout) <= origCashoutLen {
		t.Fatalf("expected EmotionalCashout to grow from %d, got %d", origCashoutLen, len(updated.EmotionalCashout))
	}
	// ForbiddenExplanations may be at hard limit (3) already — verify limit is respected.
	if len(updated.ForbiddenExplanations) > 3 {
		t.Fatalf("ForbiddenExplanations exceeded hard limit: %d > 3", len(updated.ForbiddenExplanations))
	}

	// Verify ChapterPurpose and PrimaryThread are preserved (no override set).
	if updated.ChapterPurpose != plan.ChapterPurpose {
		t.Fatalf("ChapterPurpose should not change without override: %s vs %s", updated.ChapterPurpose, plan.ChapterPurpose)
	}
	if updated.PrimaryThread != plan.PrimaryThread {
		t.Fatalf("PrimaryThread should not change without override: %s vs %s", updated.PrimaryThread, plan.PrimaryThread)
	}
}

func TestApplyChapterIntentPlanCorrection_Dedup(t *testing.T) {
	ch := AllChapters[0]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          1,
		POVCharacterIDs:  []string{"宋晚"},
		WorldInitialized: true,
	}
	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	// Add a duplicate of an existing emotional cashout.
	existingCashout := ""
	if len(plan.EmotionalCashout) > 0 {
		existingCashout = plan.EmotionalCashout[0]
	}

	correction := ChapterIntentPlanCorrection{
		ChapterID:           "ch01",
		CorrectionSource:    CorrectionSourceP5Silence,
		WhyCorrectionNeeded: "test dedup",
		AddEmotionalCashout: []string{existingCashout, "全新的兑现动作"},
	}

	updated := ApplyChapterIntentPlanCorrection(plan, correction)

	// Count occurrences of the existing cashout.
	count := 0
	for _, ec := range updated.EmotionalCashout {
		if ec == existingCashout {
			count++
		}
	}
	if count > 1 {
		t.Fatalf("expected dedup of emotional cashout %q, found %d occurrences", existingCashout, count)
	}
}

func TestApplyChapterIntentPlanCorrection_HardLimits(t *testing.T) {
	ch := AllChapters[0]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          1,
		POVCharacterIDs:  []string{"宋晚"},
		WorldInitialized: true,
	}
	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	correction := ChapterIntentPlanCorrection{
		ChapterID:               "ch01",
		CorrectionSource:        CorrectionSourceP5Silence,
		WhyCorrectionNeeded:     "test limits",
		AddEmotionalCashout:     []string{"cashout-a", "cashout-b", "cashout-c"},
		AddForbiddenExplanations: []string{"forbid-a", "forbid-b", "forbid-c", "forbid-d"},
		AddReaderDelta:          []string{"delta-a", "delta-b", "delta-c", "delta-d"},
	}

	updated := ApplyChapterIntentPlanCorrection(plan, correction)

	if len(updated.EmotionalCashout) > 2 {
		t.Fatalf("EmotionalCashout exceeded hard limit: %d > 2", len(updated.EmotionalCashout))
	}
	if len(updated.ForbiddenExplanations) > 3 {
		t.Fatalf("ForbiddenExplanations exceeded hard limit: %d > 3", len(updated.ForbiddenExplanations))
	}
	if len(updated.ReaderDelta) > 3 {
		t.Fatalf("ReaderDelta exceeded hard limit: %d > 3", len(updated.ReaderDelta))
	}
}

func TestApplyChapterIntentPlanCorrection_OverridePrimaryThread(t *testing.T) {
	ch := AllChapters[0]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          1,
		POVCharacterIDs:  []string{"宋晚"},
		WorldInitialized: true,
	}
	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	correction := ChapterIntentPlanCorrection{
		ChapterID:              "ch01",
		CorrectionSource:       CorrectionSourceP3MechanismGap,
		WhyCorrectionNeeded:    "test override",
		PrimaryThreadOverride:  "迟到回执链",
	}

	updated := ApplyChapterIntentPlanCorrection(plan, correction)

	if updated.PrimaryThread != "迟到回执链" {
		t.Fatalf("expected PrimaryThread override to 迟到回执链, got %s", updated.PrimaryThread)
	}
	// ChapterPurpose should NOT change (no mechanism to override it).
	if updated.ChapterPurpose != plan.ChapterPurpose {
		t.Fatalf("ChapterPurpose should not change: %s vs %s", updated.ChapterPurpose, plan.ChapterPurpose)
	}
}

func TestApplyChapterIntentPlanCorrection_RemoveRevisionFocus(t *testing.T) {
	ch := AllChapters[7] // ch08 — decisive_miss → tighten_reader_visible_closure
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          8,
		POVCharacterIDs:  []string{"宋晚", "江辞"},
		WorldInitialized: true,
	}
	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	origFocus := make([]string, len(plan.RevisionFocus))
	copy(origFocus, plan.RevisionFocus)

	correction := ChapterIntentPlanCorrection{
		ChapterID:           "ch08",
		CorrectionSource:    CorrectionSourceP3NoCashout,
		WhyCorrectionNeeded: "test remove focus",
		AddRevisionFocus:    []string{"cash_out_motif"},
		RemoveRevisionFocus: origFocus, // remove original focus
	}

	updated := ApplyChapterIntentPlanCorrection(plan, correction)

	for _, removed := range origFocus {
		for _, f := range updated.RevisionFocus {
			if f == removed {
				t.Fatalf("expected %q to be removed from RevisionFocus, got %v", removed, updated.RevisionFocus)
			}
		}
	}
	if len(updated.RevisionFocus) == 0 || updated.RevisionFocus[0] != "cash_out_motif" {
		t.Fatalf("expected cash_out_motif in revision focus after removal+add, got %v", updated.RevisionFocus)
	}
}

func TestBuildPlanCorrections_Integration(t *testing.T) {
	report := NovelQualityReport{
		AestheticRevisionTasks: []IntentRevisionTask{
			{ID: "silence/ch01/P1", Type: FindingSilenceQuality, ChapterID: "ch01", Summary: "沉默无动作证据"},
			{ID: "object/ch02/P2", Type: FindingObjectWeight, ChapterID: "ch02", Summary: "物件轻"},
			{ID: "motif/ch03/P3", Type: FindingMotifProgression, ChapterID: "ch03", Summary: "母题扁平"},
			{ID: "echo/ch01/P5", Type: FindingEchoStructure, ChapterID: "ch01", Summary: "echo debt"},
		},
		ReaderSignals: &ReaderSignalSummary{
			Findings: []ReaderFinding{
				{Chapter: "ch08", Type: ObservationIssue, Text: "结构成立但情绪未兑现"},
				{Chapter: "ch05", Type: ObservationIssue, Text: "解释过度说破了情感"},
				{Chapter: "ch01", Type: ObservationStrength, Text: "开场很好"},
				{Chapter: "ch03", Type: ObservationQuestion, Text: "一般性问题"},
			},
		},
	}

	corrections := BuildPlanCorrections(report)

	// Should have:
	// - 3 from tasks (silence, object, motif; echo excluded)
	// - 2 from readers (emotion_not_cashed_out, over_explain; strength+question excluded)
	if len(corrections) < 5 {
		t.Fatalf("expected at least 5 corrections, got %d: %+v", len(corrections), corrections)
	}

	// Verify no echo_structure corrections.
	for _, c := range corrections {
		if c.CorrectionSource == "echo_structure" {
			t.Fatal("echo_structure should not generate plan corrections")
		}
	}

	// Verify no strength-based corrections.
	for _, c := range corrections {
		if c.CorrectionSource == "" {
			t.Fatal("correction source should never be empty")
		}
	}
}

func TestRevisionLoopArtifact_IncludesPlanCorrections(t *testing.T) {
	report := NovelQualityReport{
		AestheticRevisionTasks: []IntentRevisionTask{
			{ID: "silence/ch01/P1", Type: FindingSilenceQuality, ChapterID: "ch01", Summary: "沉默无证据"},
		},
		ReaderSignals: &ReaderSignalSummary{
			Findings: []ReaderFinding{
				{Chapter: "ch08", Type: ObservationIssue, Text: "情绪未兑现"},
			},
		},
	}

	artifact := BuildRevisionLoopArtifact(report)

	if len(artifact.PlanCorrections) == 0 {
		t.Fatal("expected PlanCorrections to be populated in artifact")
	}
	if !strings.Contains(artifact.Summary, "plan correction") {
		t.Fatalf("expected summary to mention plan corrections, got: %s", artifact.Summary)
	}

	hasSilence := false
	hasEmotion := false
	for _, c := range artifact.PlanCorrections {
		if c.CorrectionSource == CorrectionSourceP5Silence {
			hasSilence = true
		}
		if c.CorrectionSource == CorrectionSourceP3NoCashout {
			hasEmotion = true
		}
	}
	if !hasSilence {
		t.Fatal("expected a silence correction in artifact")
	}
	if !hasEmotion {
		t.Fatal("expected an emotion_not_cashed_out correction in artifact")
	}
}

func TestApplyChapterIntentPlanCorrection_DoesNotMutateOriginal(t *testing.T) {
	ch := AllChapters[0]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          1,
		POVCharacterIDs:  []string{"宋晚"},
		WorldInitialized: true,
	}
	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	origPrimary := plan.PrimaryThread
	origCashoutLen := len(plan.EmotionalCashout)

	correction := ChapterIntentPlanCorrection{
		ChapterID:              "ch01",
		CorrectionSource:       CorrectionSourceP5Silence,
		WhyCorrectionNeeded:    "test non-mutation",
		PrimaryThreadOverride:  "江辞的退缩",
		AddEmotionalCashout:    []string{"新的兑现"},
	}

	_ = ApplyChapterIntentPlanCorrection(plan, correction)

	if plan.PrimaryThread != origPrimary {
		t.Fatal("Apply mutated the original plan's PrimaryThread")
	}
	if len(plan.EmotionalCashout) != origCashoutLen {
		t.Fatal("Apply mutated the original plan's EmotionalCashout")
	}
}

func TestBuildPlanCorrectionFromReaderFinding_Scattered(t *testing.T) {
	finding := ReaderFinding{
		Chapter: "ch12",
		Type:    ObservationIssue,
		Text:    "本章主线不清晰，叙事焦点散了，多个线索争夺注意力",
	}

	corr := BuildPlanCorrectionFromReaderFinding(finding)
	if corr == nil {
		t.Fatal("expected non-nil correction for scattered focus")
	}
	if corr.CorrectionSource != CorrectionSourceRevisionFocus {
		t.Fatalf("expected revision_focus_adjustment, got %s", corr.CorrectionSource)
	}
	if len(corr.AddRevisionFocus) == 0 || corr.AddRevisionFocus[0] != "tighten_reader_visible_closure" {
		t.Fatalf("expected revision focus tighten_reader_visible_closure, got %v", corr.AddRevisionFocus)
	}
}

func TestBuildPlanCorrectionFromReaderFinding_MechanismNoPayoff(t *testing.T) {
	finding := ReaderFinding{
		Chapter: "ch14",
		Type:    ObservationIssue,
		Text:    "药味机制存在但本章没有兑现——读者知道药味是该变淡了但没在正文里感受到",
	}

	corr := BuildPlanCorrectionFromReaderFinding(finding)
	if corr == nil {
		t.Fatal("expected non-nil correction for mechanism gap")
	}
	if corr.CorrectionSource != CorrectionSourceP3MechanismGap {
		t.Fatalf("expected p3_mechanism_no_payoff, got %s", corr.CorrectionSource)
	}
	if len(corr.AddRequiredActionEvidence) == 0 {
		t.Fatal("expected AddRequiredActionEvidence")
	}
}

func TestApplyChapterIntentPlanCorrection_DoesNotLeakForbiddenExplanationsIntoForbiddenMoves(t *testing.T) {
	ch := AllChapters[0]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          1,
		POVCharacterIDs:  []string{"宋晚"},
		WorldInitialized: true,
	}
	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	// ForbiddenExplanations is at hard limit for ch01, so start with room.
	plan.ForbiddenExplanations = []string{"只有一条占位"}

	origForbiddenMoves := make([]string, len(plan.ForbiddenMoves))
	copy(origForbiddenMoves, plan.ForbiddenMoves)

	correction := ChapterIntentPlanCorrection{
		ChapterID:                "ch01",
		CorrectionSource:         CorrectionSourceP5Silence,
		WhyCorrectionNeeded:      "test leak prevention",
		AddForbiddenExplanations: []string{"不能解释沉默原因", "不能直接写内心动机"},
	}

	updated := ApplyChapterIntentPlanCorrection(plan, correction)

	// ForbiddenExplanations: the new items should be appended (subject to limit 3).
	if len(updated.ForbiddenExplanations) < 2 {
		t.Fatalf("expected ForbiddenExplanations to grow from 1, got %d items: %v",
			len(updated.ForbiddenExplanations), updated.ForbiddenExplanations)
	}
	hasNew := false
	for _, fe := range updated.ForbiddenExplanations {
		if fe == "不能解释沉默原因" {
			hasNew = true
		}
	}
	if !hasNew {
		t.Fatalf("expected ForbiddenExplanations to contain the added item, got %v", updated.ForbiddenExplanations)
	}

	// ForbiddenMoves must NOT be polluted by AddForbiddenExplanations.
	if len(updated.ForbiddenMoves) != len(origForbiddenMoves) {
		t.Fatalf("ForbiddenMoves changed: was %v (%d items), now %v (%d items)",
			origForbiddenMoves, len(origForbiddenMoves),
			updated.ForbiddenMoves, len(updated.ForbiddenMoves))
	}
	for i, fm := range updated.ForbiddenMoves {
		if i >= len(origForbiddenMoves) || fm != origForbiddenMoves[i] {
			t.Fatalf("ForbiddenMoves[%d] changed: was %q, now %q", i, origForbiddenMoves[i], fm)
		}
	}
}