package noveldomain

import (
	"strings"
	"testing"
)

func TestBuildChapterIntentPlan_Deterministic(t *testing.T) {
	ch := AllChapters[0] // ch01
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:              zhongyaoweiWorldID,
		Chapter:              1,
		POVCharacterIDs:      []string{"宋晚"},
		WorldInitialized:     true,
		InitializationIssues: nil,
	}

	plan1 := BuildChapterIntentPlan(ch, contract, snapshot, "")
	plan2 := BuildChapterIntentPlan(ch, contract, snapshot, "")

	if plan1.ChapterPurpose != plan2.ChapterPurpose {
		t.Fatalf("non-deterministic ChapterPurpose: %s vs %s", plan1.ChapterPurpose, plan2.ChapterPurpose)
	}
	if plan1.PrimaryThread != plan2.PrimaryThread {
		t.Fatalf("non-deterministic PrimaryThread: %s vs %s", plan1.PrimaryThread, plan2.PrimaryThread)
	}
	if plan1.SceneSelectionReason != plan2.SceneSelectionReason {
		t.Fatalf("non-deterministic SceneSelectionReason:\n  %s\nvs\n  %s", plan1.SceneSelectionReason, plan2.SceneSelectionReason)
	}
	if len(plan1.EmotionalCashout) != len(plan2.EmotionalCashout) {
		t.Fatalf("non-deterministic EmotionalCashout length: %d vs %d", len(plan1.EmotionalCashout), len(plan2.EmotionalCashout))
	}
	if len(plan1.ForbiddenExplanations) != len(plan2.ForbiddenExplanations) {
		t.Fatalf("non-deterministic ForbiddenExplanations")
	}
}

func TestBuildChapterIntentPlan_Ch01_EstablishBond(t *testing.T) {
	ch := AllChapters[0]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:         zhongyaoweiWorldID,
		Chapter:         1,
		POVCharacterIDs: []string{"宋晚"},
	}

	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	if plan.ChapterID != "ch01" {
		t.Fatalf("expected ch01, got %s", plan.ChapterID)
	}
	if plan.ChapterPurpose != PurposeEstablishBond {
		t.Fatalf("expected establish_bond, got %s", plan.ChapterPurpose)
	}
	if plan.PrimaryThread != "药味联结" {
		t.Fatalf("expected primary thread 药味联结, got %s", plan.PrimaryThread)
	}
	if plan.SecondaryThread != "宋晚的不追问" {
		t.Fatalf("expected secondary thread 宋晚的不追问, got %s", plan.SecondaryThread)
	}
	if !strings.Contains(plan.SceneSelectionReason, "第一次让") {
		t.Fatalf("expected selection reason to mention '第一次让', got: %s", plan.SceneSelectionReason)
	}
	if len(plan.EmotionalCashout) == 0 {
		t.Fatal("expected at least one emotional cashout")
	}
	if len(plan.ForbiddenExplanations) == 0 {
		t.Fatal("expected at least one forbidden explanation")
	}
	if len(plan.ReaderDelta) == 0 {
		t.Fatal("expected at least one reader delta")
	}
	// ch01 has BeatType "meeting" → strengthen_action_evidence
	if len(plan.RevisionFocus) == 0 || plan.RevisionFocus[0] != "strengthen_action_evidence" {
		t.Fatalf("expected revision focus strengthen_action_evidence, got %v", plan.RevisionFocus)
	}
}

func TestBuildChapterIntentPlan_Ch08_ConfirmRetreat(t *testing.T) {
	ch := AllChapters[7]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:         zhongyaoweiWorldID,
		Chapter:         8,
		POVCharacterIDs: []string{"宋晚", "江辞"},
	}

	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	if plan.ChapterID != "ch08" {
		t.Fatalf("expected ch08, got %s", plan.ChapterID)
	}
	if plan.ChapterPurpose != PurposeConfirmRetreat {
		t.Fatalf("expected confirm_retreat, got %s", plan.ChapterPurpose)
	}
	if plan.PrimaryThread != "江辞的退缩" {
		t.Fatalf("expected primary thread 江辞的退缩, got %s", plan.PrimaryThread)
	}

	hasCloseWindow := false
	for _, ec := range plan.EmotionalCashout {
		if strings.Contains(ec, "关窗") || strings.Contains(ec, "窗") {
			hasCloseWindow = true
		}
	}
	if !hasCloseWindow {
		t.Fatal("expected emotional cashout to mention 关窗")
	}

	// ch08 ScentLevel is 0.0 → motif role should be absence_marker
	hasAbsence := false
	for _, ma := range plan.MotifAgenda {
		if ma.Motif == "中药味" && ma.TargetRole == "absence_marker" {
			hasAbsence = true
		}
	}
	if !hasAbsence {
		t.Fatalf("expected 中药味 motif target_role absence_marker at ch08, got %+v", plan.MotifAgenda)
	}

	// BeatType "decisive_miss" → tighten_reader_visible_closure
	if plan.RevisionFocus[0] != "tighten_reader_visible_closure" {
		t.Fatalf("expected revision focus tighten_reader_visible_closure, got %v", plan.RevisionFocus)
	}
}

func TestBuildChapterIntentPlan_Ch22_EchoPayoff(t *testing.T) {
	ch := AllChapters[21]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:         zhongyaoweiWorldID,
		Chapter:         22,
		POVCharacterIDs: []string{"宋晚"},
	}

	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	if plan.ChapterID != "ch22" {
		t.Fatalf("expected ch22, got %s", plan.ChapterID)
	}
	if plan.ChapterPurpose != PurposeEchoPayoff {
		t.Fatalf("expected echo_payoff, got %s", plan.ChapterPurpose)
	}

	// Should mention 药味联结 or 迟到回执链 as primary thread
	validPrimary := plan.PrimaryThread == "药味联结" || plan.PrimaryThread == "迟到回执链"
	if !validPrimary {
		t.Fatalf("expected primary thread 药味联结 or 迟到回执链, got %s", plan.PrimaryThread)
	}

	// Should have emotional cashout about Milan
	hasMilan := false
	for _, ec := range plan.EmotionalCashout {
		if strings.Contains(ec, "米兰") || strings.Contains(ec, "转三圈") || strings.Contains(ec, "没发送") {
			hasMilan = true
		}
	}
	if !hasMilan {
		t.Fatalf("expected emotional cashout about Milan/drug smell, got %v", plan.EmotionalCashout)
	}

	// Ch22 BeatType "look_back" → reduce_explanation
	if plan.RevisionFocus[0] != "reduce_explanation" {
		t.Fatalf("expected revision focus reduce_explanation, got %v", plan.RevisionFocus)
	}
}

func TestBuildChapterIntentPlan_Ch24_RecognitionClosure(t *testing.T) {
	ch := AllChapters[23]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:         zhongyaoweiWorldID,
		Chapter:         24,
		POVCharacterIDs: []string{"宋晚"},
	}

	plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

	if plan.ChapterID != "ch24" {
		t.Fatalf("expected ch24, got %s", plan.ChapterID)
	}
	if plan.ChapterPurpose != PurposeRecognitionClosure {
		t.Fatalf("expected recognition_closure, got %s", plan.ChapterPurpose)
	}

	// Should mention 迟到回执链 or related thread
	if plan.PrimaryThread == "" {
		t.Fatal("expected non-empty primary thread")
	}

	// Should have "我什么都不知道" emotional cashout
	hasNothing := false
	for _, ec := range plan.EmotionalCashout {
		if strings.Contains(ec, "什么都不知道") || strings.Contains(ec, "哪怕问过我") {
			hasNothing = true
		}
	}
	if !hasNothing {
		t.Fatalf("expected emotional cashout about 我什么都不知道 or 你哪怕问过我一次, got %v", plan.EmotionalCashout)
	}

	// BeatType "release" → reduce_explanation
	if plan.RevisionFocus[0] != "reduce_explanation" {
		t.Fatalf("expected revision focus reduce_explanation, got %v", plan.RevisionFocus)
	}
}

func TestChapterRenderPackage_IncludesIntentPlan(t *testing.T) {
	ch := AllChapters[0]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          1,
		POVCharacterIDs:  []string{"宋晚"},
		WorldInitialized: true,
	}

	pkg := ChapterRenderPackage{
		Chapter:         ch,
		Contract:        contract,
		Snapshot:        snapshot,
		CharacterPairs:  DefaultCharacterPairs(),
		PreviousSummary: "前文提要测试",
	}

	// Build intent plan
	pkg.IntentPlan = BuildChapterIntentPlan(ch, pkg.Contract, pkg.Snapshot, pkg.PreviousSummary)

	if pkg.IntentPlan.ChapterID == "" {
		t.Fatal("expected IntentPlan to be populated")
	}
	if pkg.IntentPlan.ChapterPurpose == "" {
		t.Fatal("expected non-empty ChapterPurpose")
	}
}

func TestIntentPlanPromptSection(t *testing.T) {
	ch := AllChapters[0]
	contract := BuildStoryContract(ch)
	snapshot := WorldStateSnapshot{
		WorldID:          zhongyaoweiWorldID,
		Chapter:          1,
		POVCharacterIDs:  []string{"宋晚"},
		WorldInitialized: true,
	}

	pkg := ChapterRenderPackage{
		Chapter:         ch,
		Contract:        contract,
		Snapshot:        snapshot,
		CharacterPairs:  DefaultCharacterPairs(),
		PreviousSummary: "前文提要",
	}
	pkg.IntentPlan = BuildChapterIntentPlan(ch, pkg.Contract, pkg.Snapshot, pkg.PreviousSummary)

	section := buildIntentPlanSection(pkg)

	if section == "" {
		t.Fatal("expected non-empty intent plan prompt section")
	}
	if !strings.Contains(section, "ChapterIntentPlan") {
		t.Fatal("expected section to contain ChapterIntentPlan header")
	}
	if !strings.Contains(section, "章责") {
		t.Fatal("expected section to contain 章责")
	}
	if !strings.Contains(section, "主线程") {
		t.Fatal("expected section to contain 主线程")
	}
	if !strings.Contains(section, "禁止解释") {
		t.Fatal("expected section to contain 禁止解释")
	}

	// Verify the section appears in the full prompt
	prompt := pkg.Prompt()
	if !strings.Contains(prompt, "ChapterIntentPlan") {
		t.Fatal("expected full prompt to contain ChapterIntentPlan section")
	}
}

func TestBuildChapterIntentPlan_EmptyPlanPromptReturnsEmpty(t *testing.T) {
	pkg := ChapterRenderPackage{}
	section := buildIntentPlanSection(pkg)
	if section != "" {
		t.Fatalf("expected empty section for zero-value plan, got: %s", section)
	}
}

func TestBuildChapterIntentPlan_Constraints_HardLimit(t *testing.T) {
	// Verify plan never exceeds design constraints for any defined chapter
	for i, ch := range AllChapters {
		if i >= 25 {
			break
		}
		contract := BuildStoryContract(ch)
		snapshot := WorldStateSnapshot{
			WorldID:     zhongyaoweiWorldID,
			Chapter:     ch.Number,
			WorldInitialized: true,
		}

		plan := BuildChapterIntentPlan(ch, contract, snapshot, "")

		if plan.PrimaryThread == "" {
			t.Errorf("ch%02d: PrimaryThread must not be empty", ch.Number)
		}
		// SecondaryThread can be empty
		if len(plan.ReaderDelta) > 3 {
			t.Errorf("ch%02d: ReaderDelta count %d exceeds max 3", ch.Number, len(plan.ReaderDelta))
		}
		if len(plan.EmotionalCashout) > 2 {
			t.Errorf("ch%02d: EmotionalCashout count %d exceeds max 2", ch.Number, len(plan.EmotionalCashout))
		}
		if len(plan.ObjectAgenda) > 2 {
			t.Errorf("ch%02d: ObjectAgenda count %d exceeds max 2", ch.Number, len(plan.ObjectAgenda))
		}
		if len(plan.MotifAgenda) > 2 {
			t.Errorf("ch%02d: MotifAgenda count %d exceeds max 2", ch.Number, len(plan.MotifAgenda))
		}
		if len(plan.ForbiddenExplanations) > 3 {
			t.Errorf("ch%02d: ForbiddenExplanations count %d exceeds max 3", ch.Number, len(plan.ForbiddenExplanations))
		}
	}
}