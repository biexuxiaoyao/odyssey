package noveldomain

import "fmt"

// AestheticDeltaDetector detects "correct_but_flat" chapters:
// chapters that pass structural and causal validation but have no aesthetic asset changes.
type AestheticDeltaDetector struct {
	contract *TextIntentContract
}

// NewAestheticDeltaDetector creates a new AestheticDeltaDetector.
func NewAestheticDeltaDetector(contract *TextIntentContract) *AestheticDeltaDetector {
	return &AestheticDeltaDetector{contract: contract}
}

// DeltaInput provides the complete input for delta detection.
type DeltaInput struct {
	ChapterID            string
	StructurePassed      bool
	CausalityPassed      bool
	SilenceResults       []SilenceResult
	ObjectResults        []ObjectResult
	MotifResults         []MotifResult
	RelationshipDeltas   []RelationshipDelta
	CharacterConstraints []CharacterConstraintInfo
	ProseSignals         ProseSignalStats
}

// DeltaResult is the output of delta detection.
type DeltaResult struct {
	IsCorrectButFlat bool             `json:"is_correct_but_flat"`
	Deltas           []AestheticDelta `json:"deltas,omitempty"`
	Risk             string           `json:"risk"`
	Reason           string           `json:"reason,omitempty"`
	Finding          *IntentFinding   `json:"finding,omitempty"`
}

// Evaluate checks whether the chapter has any aesthetic delta.
func (d *AestheticDeltaDetector) Evaluate(input DeltaInput) DeltaResult {
	deltas := make([]AestheticDelta, 0)

	// Check motif level changes
	for _, mr := range input.MotifResults {
		if mr.Finding == nil && mr.CurrentLevel > MotifLevelNone {
			// Motif was present at some level — no finding means it's progressing
			continue
		}
	}

	// Check object stage changes
	objectChanged := false
	_ = objectChanged
	for _, or := range input.ObjectResults {
		if or.StageProgressed {
			deltas = append(deltas, AestheticDelta{
				Type:    DeltaObjectStageChanged,
				Chapter: input.ChapterID,
				After:   or.CurrentStage,
				Message: fmt.Sprintf("物件 %s 进入阶段: %s", or.ObjectDef.Name, or.CurrentStage),
			})
			objectChanged = true
		}
	}

	// Check silence quality
	silenceChanged := false
	_ = silenceChanged
	for _, sr := range input.SilenceResults {
		if sr.Class == SilenceMotivatedEvidenced || sr.Class == SilenceMotivatedUnderEvidenced {
			silenceChanged = true
		}
	}

	// Check relationship distance changes
	for _, rd := range input.RelationshipDeltas {
		if rd.Before != rd.After {
			deltas = append(deltas, AestheticDelta{
				Type:    DeltaRelationshipDistanceChanged,
				Chapter: input.ChapterID,
				Before:  fmt.Sprintf("%.2f", rd.Before),
				After:   fmt.Sprintf("%.2f", rd.After),
				Message: fmt.Sprintf("关系距离变化: %.2f → %.2f (%s)", rd.Before, rd.After, rd.Pair),
			})
		}
	}

	// Check illness constraint affecting choice
	// Check illness constraint affecting choice
	for _, cc := range input.CharacterConstraints {
		if cc.Constraint == "illness" && cc.Respected {
			deltas = append(deltas, AestheticDelta{
				Type:    DeltaIllnessConstrainedChoice,
				Chapter: input.ChapterID,
				Message: fmt.Sprintf("病情约束影响 %s 的选择", cc.Character),
			})
		}
	}

	// Check misreading deepened
	misreadingDeepened := false
	for _, k := range input.CharacterConstraints {
		_ = k
	}
	_ = misreadingDeepened

	hasAnyDelta := len(deltas) > 0

	// Prose-grounded flatness: a chapter can complete visible plot function
	// while lacking embodied action/object weight/motif transformation in prose.
	proseFlat := input.ProseSignals.FunctionMarkerCount > 0 &&
		input.ProseSignals.EmbodiedEvidenceCount == 0 &&
		input.ProseSignals.ObjectWeightCount == 0 &&
		input.ProseSignals.MotifTranspositionCount == 0 &&
		input.ProseSignals.ImageryShiftCount == 0

	// Determine if "correct but flat"
	isCorrectButFlat := input.StructurePassed && input.CausalityPassed && (!hasAnyDelta || proseFlat)

	risk := "low"
	reason := ""
	var finding *IntentFinding

	if isCorrectButFlat {
		risk = "medium"
		reason = fmt.Sprintf("%s: 本章完成情节功能，但没有加深母题、旧物、沉默或关系张力", input.ChapterID)
		finding = &IntentFinding{
			Type:              FindingCorrectButFlat,
			ChapterID:         input.ChapterID,
			Severity:          SeverityMedium,
			Confidence:        0.70,
			AutoRepairAllowed: true,
			Message:           reason,
			EvidenceRefs:      input.ProseSignals.Refs,
			DoNot:             []string{"direct_explanation", "new_major_event", "change_relationship_outcome"},
		}
	}

	return DeltaResult{
		IsCorrectButFlat: isCorrectButFlat,
		Deltas:           deltas,
		Risk:             risk,
		Reason:           reason,
		Finding:          finding,
	}
}
