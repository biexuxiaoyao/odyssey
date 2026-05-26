package noveldomain

import (
	"fmt"
	"strings"
)

// CorrectionSource indicates what triggered a plan correction.
type CorrectionSource string

const (
	CorrectionSourceP5Silence      CorrectionSource = "p5_silence_evidence_gap"
	CorrectionSourceP5ObjectWeight CorrectionSource = "p5_object_weight_weak"
	CorrectionSourceP5MotifFlat    CorrectionSource = "p5_motif_structure_only"
	CorrectionSourceP3NoCashout    CorrectionSource = "p3_emotion_not_cashed_out"
	CorrectionSourceP3OverExplain  CorrectionSource = "p3_over_explanation"
	CorrectionSourceP3MechanismGap CorrectionSource = "p3_mechanism_no_payoff"
	CorrectionSourceRevisionFocus  CorrectionSource = "revision_focus_adjustment"
)

// ChapterIntentPlanCorrection is a targeted patch for the next round's
// ChapterIntentPlan. It does not replace the plan — it adjusts it.
type ChapterIntentPlanCorrection struct {
	ChapterID               string           `json:"chapter_id"`
	CorrectionSource        CorrectionSource `json:"correction_source"`
	WhyCorrectionNeeded     string           `json:"why_correction_needed"`

	// Override fields — only set when evidence is strong.
	PrimaryThreadOverride   string `json:"primary_thread_override,omitempty"`
	SecondaryThreadOverride string `json:"secondary_thread_override,omitempty"`

	// Additive fields — appended to existing plan values.
	AddReaderDelta          []string `json:"add_reader_delta,omitempty"`
	AddPOVDelta             []string `json:"add_pov_delta,omitempty"`
	AddEmotionalCashout     []string `json:"add_emotional_cashout,omitempty"`
	AddRequiredActionEvidence []string `json:"add_required_action_evidence,omitempty"`
	AddForbiddenExplanations []string `json:"add_forbidden_explanations,omitempty"`
	AddRevisionFocus        []string `json:"add_revision_focus,omitempty"`
	RemoveRevisionFocus     []string `json:"remove_revision_focus,omitempty"`

	// Add motif/object agenda adjustments.
	AddObjectAgenda []IntentObjectAgenda `json:"add_object_agenda,omitempty"`
	AddMotifAgenda  []IntentMotifAgenda  `json:"add_motif_agenda,omitempty"`

	EvidenceRefs []SourceRef `json:"evidence_refs,omitempty"`
}

// ─── Finding → Correction deterministic mapper ───

// BuildPlanCorrectionFromTask examines an IntentRevisionTask and decides whether
// it warrants a ChapterIntentPlan correction (not just a prose revision).
// Returns nil if the finding is better handled at the prose level only.
func BuildPlanCorrectionFromTask(task IntentRevisionTask) *ChapterIntentPlanCorrection {
	if task.ChapterID == "" {
		return nil
	}

	corr := &ChapterIntentPlanCorrection{
		ChapterID: task.ChapterID,
	}

	switch task.Type {
	case FindingSilenceQuality, "silence_evidence":
		return buildSilenceCorrection(task, corr)
	case FindingObjectWeight:
		return buildObjectWeightCorrection(task, corr)
	case FindingMotifProgression:
		return buildMotifCorrection(task, corr)
	case FindingEchoStructure:
		// Echo structure is soft debt — prose-only, no plan correction.
		return nil
	default:
		return nil
	}
}

// BuildPlanCorrectionFromReaderFinding examines a ReaderFinding and decides
// whether it warrants a ChapterIntentPlan correction.
// Returns nil if the finding is better handled at the prose level only.
func BuildPlanCorrectionFromReaderFinding(finding ReaderFinding) *ChapterIntentPlanCorrection {
	if finding.Chapter == "" {
		return nil
	}

	corr := &ChapterIntentPlanCorrection{
		ChapterID: finding.Chapter,
	}

	text := finding.Text

	switch {
	case finding.Type == ObservationIssue && containsPlanCorrectionSignal(text, "情绪未兑现", "emotion_not_cashed", "cash_out"):
		corr.CorrectionSource = CorrectionSourceP3NoCashout
		corr.WhyCorrectionNeeded = "读者面板指出：结构成立但情绪未在感知层兑现"
		corr.AddEmotionalCashout = append(corr.AddEmotionalCashout,
			"补一个不需要解释的动作兑现——读者的情绪需要在正文中有一个物理落点")
		corr.AddRevisionFocus = append(corr.AddRevisionFocus, "cash_out_motif")
		corr.RemoveRevisionFocus = append(corr.RemoveRevisionFocus, "reduce_explanation")
		return corr

	case finding.Type == ObservationIssue && containsPlanCorrectionSignal(text, "解释", "说破", "explain", "说明"):
		corr.CorrectionSource = CorrectionSourceP3OverExplain
		corr.WhyCorrectionNeeded = "读者面板指出：本章存在解释过度、说破情感的问题"
		corr.AddForbiddenExplanations = append(corr.AddForbiddenExplanations,
			"避免用叙述句解释人物情感动机")
		corr.AddRevisionFocus = append(corr.AddRevisionFocus, "reduce_explanation")
		return corr

	case finding.Type == ObservationIssue && containsPlanCorrectionSignal(text, "mechanism", "机制", "payoff", "兑现"):
		corr.CorrectionSource = CorrectionSourceP3MechanismGap
		corr.WhyCorrectionNeeded = "读者面板指出：母题/物件机制存在但未在正文层兑现"
		corr.AddRequiredActionEvidence = append(corr.AddRequiredActionEvidence,
			"确保物件/母题不只是结构层的存在，有一个物理动作让它被读者感知")
		corr.AddRevisionFocus = append(corr.AddRevisionFocus, "cash_out_motif")
		return corr

	case finding.Type == ObservationIssue && containsPlanCorrectionSignal(text, "散了", "焦点", "主线不", "multiple"):
		corr.CorrectionSource = CorrectionSourceRevisionFocus
		corr.WhyCorrectionNeeded = fmt.Sprintf("读者面板指出：本章叙事焦点分散。原文：%s", text)
		corr.AddRevisionFocus = append(corr.AddRevisionFocus, "tighten_reader_visible_closure")
		return corr

	default:
		// ObservationQuestion and ObservationStrength don't generate plan corrections.
		return nil
	}
}

func containsPlanCorrectionSignal(text string, signals ...string) bool {
	lower := strings.ToLower(text)
	for _, s := range signals {
		if strings.Contains(lower, strings.ToLower(s)) {
			return true
		}
	}
	return false
}

// ─── Per-finding-type correction builders ───

func buildSilenceCorrection(task IntentRevisionTask, corr *ChapterIntentPlanCorrection) *ChapterIntentPlanCorrection {
	corr.CorrectionSource = CorrectionSourceP5Silence
	corr.WhyCorrectionNeeded = fmt.Sprintf("P5 沉默质量评审：沉默缺乏动作证据支撑。%s", task.Summary)

	corr.AddRequiredActionEvidence = append(corr.AddRequiredActionEvidence,
		"沉默必须有物理动作作为证据——沉默本身不能是空的")
	corr.AddEmotionalCashout = append(corr.AddEmotionalCashout,
		"在不解释的前提下，用动作让读者感知到沉默的重量")

	corr.AddForbiddenExplanations = append(corr.AddForbiddenExplanations,
		"沉默不能通过叙述句解释原因——必须通过动作让读者自己感受")

	corr.AddRevisionFocus = append(corr.AddRevisionFocus, "strengthen_action_evidence")
	return corr
}

func buildObjectWeightCorrection(task IntentRevisionTask, corr *ChapterIntentPlanCorrection) *ChapterIntentPlanCorrection {
	corr.CorrectionSource = CorrectionSourceP5ObjectWeight
	corr.WhyCorrectionNeeded = fmt.Sprintf("P5 物件重量评审：物件意义停留在表面，未形成回声。%s", task.Summary)

	corr.AddObjectAgenda = append(corr.AddObjectAgenda, IntentObjectAgenda{
		Name:         "物件回声",
		CurrentStage: "life_object",
		TargetStage:  "echo_object",
		WhyNow:       "物件需要从一次性使用变为跨章回声——让同一个物件在读者记忆中积累重量",
	})

	corr.AddRequiredActionEvidence = append(corr.AddRequiredActionEvidence,
		"物件必须以物理动作参与场景，不能只被提及名称")

	corr.AddRevisionFocus = append(corr.AddRevisionFocus, "strengthen_action_evidence")
	return corr
}

func buildMotifCorrection(task IntentRevisionTask, corr *ChapterIntentPlanCorrection) *ChapterIntentPlanCorrection {
	corr.CorrectionSource = CorrectionSourceP5MotifFlat
	corr.WhyCorrectionNeeded = fmt.Sprintf("P5 母题进展评审：母题停留在结构/氛围层，未变成人物命运机制。%s", task.Summary)

	corr.AddMotifAgenda = append(corr.AddMotifAgenda, IntentMotifAgenda{
		Motif:       "中药味",
		CurrentRole: "atmosphere",
		TargetRole:  "relation_proxy",
		WhyNow:       "母题需要从背景氛围变成影响人物靠近或退缩的关系代理——不是'场景里有药味'，而是'药味变化等于关系变化'",
	})

	corr.AddEmotionalCashout = append(corr.AddEmotionalCashout,
		"本章必须有一个药味触发身体记忆的动作——先感知后意识")

	corr.AddRevisionFocus = append(corr.AddRevisionFocus, "cash_out_motif")
	return corr
}

// ─── Apply correction to plan ───

// ApplyChapterIntentPlanCorrection applies a correction patch to a
// ChapterIntentPlan and returns the adjusted plan. The original is not mutated.
//
// Rules:
//   - Additive fields (EmotionalCashout, ForbiddenExplanations, etc.) are deduped and appended.
//   - Override fields only take effect when non-empty.
//   - Hard limits are enforced: EmotionalCashout ≤ 2, ReaderDelta ≤ 3,
//     ForbiddenExplanations ≤ 3, ObjectAgenda ≤ 2, MotifAgenda ≤ 2.
//   - ChapterPurpose and PrimaryThread are NOT overridden unless
//     PrimaryThreadOverride is non-empty.
func ApplyChapterIntentPlanCorrection(plan ChapterIntentPlan, correction ChapterIntentPlanCorrection) ChapterIntentPlan {
	// Override fields (only when set).
	if correction.PrimaryThreadOverride != "" {
		plan.PrimaryThread = correction.PrimaryThreadOverride
	}
	if correction.SecondaryThreadOverride != "" {
		plan.SecondaryThread = correction.SecondaryThreadOverride
	}

	// Append additive fields with dedup.
	plan.ReaderDelta = appendDedupLimit(plan.ReaderDelta, correction.AddReaderDelta, 3)
	plan.POVDelta = appendDedupLimit(plan.POVDelta, correction.AddPOVDelta, 2)
	plan.EmotionalCashout = appendDedupLimit(plan.EmotionalCashout, correction.AddEmotionalCashout, 2)
	plan.RequiredActionEvidence = appendDedupLimit(plan.RequiredActionEvidence, correction.AddRequiredActionEvidence, 3)
	plan.ForbiddenExplanations = appendDedupLimit(plan.ForbiddenExplanations, correction.AddForbiddenExplanations, 3)
	plan.ObjectAgenda = appendObjectAgendaDedup(plan.ObjectAgenda, correction.AddObjectAgenda, 2)
	plan.MotifAgenda = appendMotifAgendaDedup(plan.MotifAgenda, correction.AddMotifAgenda, 2)

	// Revision focus: add and remove.
	for _, add := range correction.AddRevisionFocus {
		if !containsString(plan.RevisionFocus, add) {
			plan.RevisionFocus = append(plan.RevisionFocus, add)
		}
	}
	for _, rem := range correction.RemoveRevisionFocus {
		plan.RevisionFocus = removeString(plan.RevisionFocus, rem)
	}
	if len(plan.RevisionFocus) > 2 {
		plan.RevisionFocus = plan.RevisionFocus[:2]
	}

	// Merge evidence refs.
	for _, ref := range correction.EvidenceRefs {
		if !hasSourceRef(plan.EvidenceRefs, ref) {
			plan.EvidenceRefs = append(plan.EvidenceRefs, ref)
		}
	}

	return plan
}

// ─── Batch correction generation ───

// BuildPlanCorrections generates ChapterIntentPlanCorrection entries from a
// quality report's aesthetic tasks and reader findings. Only findings that
// warrant plan-level (not just prose-level) correction are included.
func BuildPlanCorrections(report NovelQualityReport) []ChapterIntentPlanCorrection {
	corrections := make([]ChapterIntentPlanCorrection, 0)

	for _, task := range report.AestheticRevisionTasks {
		corr := BuildPlanCorrectionFromTask(task)
		if corr != nil {
			corrections = append(corrections, *corr)
		}
	}

	if report.ReaderSignals != nil {
		for _, finding := range report.ReaderSignals.Findings {
			corr := BuildPlanCorrectionFromReaderFinding(finding)
			if corr != nil {
				corrections = append(corrections, *corr)
			}
		}
	}

	return corrections
}

// ─── Dedup and limit helpers ───

func appendDedupLimit(existing, additions []string, limit int) []string {
	for _, add := range additions {
		if !containsString(existing, add) {
			existing = append(existing, add)
		}
	}
	if len(existing) > limit {
		existing = existing[:limit]
	}
	return existing
}

func appendObjectAgendaDedup(existing, additions []IntentObjectAgenda, limit int) []IntentObjectAgenda {
	for _, add := range additions {
		dup := false
		for _, ex := range existing {
			if ex.Name == add.Name {
				dup = true
				break
			}
		}
		if !dup {
			existing = append(existing, add)
		}
	}
	if len(existing) > limit {
		existing = existing[:limit]
	}
	return existing
}

func appendMotifAgendaDedup(existing, additions []IntentMotifAgenda, limit int) []IntentMotifAgenda {
	for _, add := range additions {
		dup := false
		for _, ex := range existing {
			if ex.Motif == add.Motif {
				dup = true
				break
			}
		}
		if !dup {
			existing = append(existing, add)
		}
	}
	if len(existing) > limit {
		existing = existing[:limit]
	}
	return existing
}

func hasSourceRef(refs []SourceRef, target SourceRef) bool {
	for _, r := range refs {
		if r.Kind == target.Kind && r.ID == target.ID {
			return true
		}
	}
	return false
}

func removeString(slice []string, target string) []string {
	result := make([]string, 0, len(slice))
	for _, s := range slice {
		if s != target {
			result = append(result, s)
		}
	}
	return result
}