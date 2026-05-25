package noveldomain

import "fmt"

// ObjectWeightEvaluator evaluates whether aesthetic objects from the contract
// are progressing through their expected lifecycle stages.
type ObjectWeightEvaluator struct {
	contract *TextIntentContract
}

// NewObjectWeightEvaluator creates a new ObjectWeightEvaluator.
func NewObjectWeightEvaluator(contract *TextIntentContract) *ObjectWeightEvaluator {
	return &ObjectWeightEvaluator{contract: contract}
}

// ObjectInput provides per-chapter object references for evaluation.
type ObjectInput struct {
	ChapterID  string
	ObjectRefs []ObjectRef
}

// ObjectResult is the output for a single object's lifecycle evaluation.
type ObjectResult struct {
	ObjectDef          AestheticObjectDef `json:"object_def"`
	CurrentStage       string             `json:"current_stage"`
	ExpectedStage      string             `json:"expected_stage"`
	MissingTransitions []string           `json:"missing_transitions,omitempty"`
	FuturePayoffRisk   string             `json:"future_payoff_risk,omitempty"`
	StageProgressed    bool               `json:"stage_progressed"`
	Finding            *IntentFinding     `json:"finding,omitempty"`
}

// ObjectWeightResult is the complete output of ObjectWeightEvaluator.
type ObjectWeightResult struct {
	Results []ObjectResult `json:"results"`
}

// Evaluate checks each contract object against current chapter evidence.
func (e *ObjectWeightEvaluator) Evaluate(input ObjectInput) ObjectWeightResult {
	if e.contract == nil {
		return ObjectWeightResult{}
	}

	results := make([]ObjectResult, 0, len(e.contract.DomainProfile.AestheticObjects))

	for _, objDef := range e.contract.DomainProfile.AestheticObjects {
		// Skip objects that haven't appeared yet in the chapter timeline
		if objDef.FirstApp != "" && input.ChapterID != "" && input.ChapterID < objDef.FirstApp {
			continue
		}
		result := e.evaluateObject(objDef, input)
		results = append(results, result)
	}

	return ObjectWeightResult{Results: results}
}

func (e *ObjectWeightEvaluator) evaluateObject(objDef AestheticObjectDef, input ObjectInput) ObjectResult {
	// Determine current stage based on refs in this chapter
	currentStage, stageIndex := detectCurrentStage(objDef, input.ObjectRefs)
	firstAppearance := input.ChapterID == objDef.FirstApp

	// Determine expected stage based on lifecycle position
	lifecycle := objDef.ExpectedLifecycle
	expectedStage := ""
	expectedIndex := -1
	_ = expectedIndex
	if len(lifecycle) > 0 {
		expectedStage = lifecycle[0]
		expectedIndex = 0
	}

	// If we already have a stage, expected is the next one
	if stageIndex >= 0 && stageIndex+1 < len(lifecycle) {
		expectedStage = lifecycle[stageIndex+1]
		expectedIndex = stageIndex + 1
	}

	// Find missing transitions (skip stages)
	missingTransitions := findMissingTransitions(lifecycle, stageIndex)

	// Assess future payoff risk
	risk := assessPayoffRisk(objDef, stageIndex, lifecycle)

	stageProgressed := false
	if stageIndex >= 0 {
		// Check if any ref has a stage that matches our detected stage
		for _, ref := range input.ObjectRefs {
			if ref.Object == objDef.ID || ref.Object == objDef.Name {
				if ref.Stage == currentStage {
					stageProgressed = true
					break
				}
			}
		}
	}

	// Create finding if object is stuck or missing transition
	var finding *IntentFinding
	if stageIndex <= 0 && len(lifecycle) > 1 && !firstAppearance {
		// Object appears but no lifecycle stage → life_object only, stuck
		finding = &IntentFinding{
			Type:              FindingObjectWeight,
			ChapterID:         input.ChapterID,
			Severity:          SeverityMedium,
			Confidence:        0.75,
			AutoRepairAllowed: true,
			Message:           fmt.Sprintf("%s: %s 只作为生活物出现，尚未变成关系物", input.ChapterID, objDef.Name),
			DoNot:             []string{"direct_explanation", "premature_resolution"},
		}
	} else if len(missingTransitions) > 0 {
		finding = &IntentFinding{
			Type:              FindingObjectWeight,
			ChapterID:         input.ChapterID,
			Severity:          SeverityMedium,
			Confidence:        0.80,
			AutoRepairAllowed: true,
			Message:           fmt.Sprintf("%s: %s 跳过了阶段: %s", input.ChapterID, objDef.Name, joinStrings(missingTransitions)),
			DoNot:             []string{"direct_explanation", "premature_resolution"},
		}
	}

	return ObjectResult{
		ObjectDef:          objDef,
		CurrentStage:       currentStage,
		ExpectedStage:      expectedStage,
		MissingTransitions: missingTransitions,
		FuturePayoffRisk:   risk,
		StageProgressed:    stageProgressed,
		Finding:            finding,
	}
}

// detectCurrentStage finds the current lifecycle stage from evidence.
func detectCurrentStage(objDef AestheticObjectDef, refs []ObjectRef) (string, int) {
	stageIndex := -1
	currentStage := ""

	for _, ref := range refs {
		if ref.Object != objDef.ID && ref.Object != objDef.Name {
			continue
		}
		for i, stage := range objDef.ExpectedLifecycle {
			if ref.Stage == stage && i > stageIndex {
				stageIndex = i
				currentStage = stage
			}
		}
	}

	if currentStage == "" && len(objDef.ExpectedLifecycle) > 0 {
		return string(ObjectStageLife), 0 // default to life_object
	}
	return currentStage, stageIndex
}

func findMissingTransitions(lifecycle []string, currentIndex int) []string {
	if currentIndex < 0 || currentIndex <= 1 {
		return nil
	}
	missing := make([]string, 0)
	for i := 0; i < currentIndex; i++ {
		if !isStagePresent(i, lifecycle) {
			missing = append(missing, lifecycle[i])
		}
	}
	return missing
}

func isStagePresent(index int, lifecycle []string) bool {
	return index >= 0 && index < len(lifecycle)
}

func assessPayoffRisk(objDef AestheticObjectDef, stageIndex int, lifecycle []string) string {
	if len(lifecycle) == 0 {
		return "unknown"
	}
	if stageIndex < 0 {
		return "high"
	}
	// If object is past midpoint but still at early stage characterization
	if stageIndex < len(lifecycle)/2 {
		return "high"
	}
	// If at midpoint or later, risk depends on whether echo/testimony stage is reached
	if stageIndex >= len(lifecycle)-1 {
		return "low"
	}
	return "medium"
}

func joinStrings(items []string) string {
	result := ""
	for i, item := range items {
		if i > 0 {
			result += ", "
		}
		result += item
	}
	return result
}

func objectRefsFor(objDef AestheticObjectDef, refs []ObjectRef) []SourceRef {
	out := make([]SourceRef, 0)
	for _, r := range refs {
		if r.Object == objDef.ID || r.Object == objDef.Name {
			out = append(out, r.Ref)
		}
	}
	return out
}
