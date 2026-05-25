package noveldomain

import "fmt"

// SilenceQualityEvaluator evaluates the quality of narrative silence in a chapter.
// It distinguishes good silence (motivated + evidenced) from bad silence
// (unmotivated + unsupported) and intermediate states.
type SilenceQualityEvaluator struct {
	contract *TextIntentContract
}

// NewSilenceQualityEvaluator creates a new evaluator with the given contract.
func NewSilenceQualityEvaluator(contract *TextIntentContract) *SilenceQualityEvaluator {
	return &SilenceQualityEvaluator{contract: contract}
}

// SilenceInput is the input for silence evaluation.
type SilenceInput struct {
	ChapterID            string
	SceneEvents          []SceneEvent
	CharacterConstraints []CharacterConstraintInfo
	KnowledgeStateRefs   []KnowledgeStateRef
	BeatType             string // narrative context: decisive_miss, look_back, release, etc.
	MonoNoAware          string // mono no aware moment description, for poetic silence detection
	RetreatIndex         int    // P3-03: 0=not a retreat, 1=first retreat in sequence, 2=second, 3=third
}

// SilenceResult is the output of silence evaluation.
type SilenceResult struct {
	Class             SilenceClass   `json:"class"`
	RepairStrategy    RepairStrategy `json:"repair_strategy"`
	AutoRepairAllowed bool           `json:"auto_repair_allowed"`
	DoNot             []string       `json:"do_not"`
	Confidence        float64        `json:"confidence"`
	Finding           *IntentFinding `json:"finding,omitempty"`
}

// Evaluate classifies the silence quality for a chapter.
func (e *SilenceQualityEvaluator) Evaluate(input SilenceInput) SilenceResult {
	// Count evidence of internal motivation (character constraints that explain silence)
	motivationCount := countMotivationEvidence(input.CharacterConstraints, input.KnowledgeStateRefs)

	// Count evidence of external action/expression
	actionEvidenceCount := countActionEvidence(input.SceneEvents)

	// Detect intentional restraint markers (includes poetic silence from MonoNoAware)
	isIntentionalRestraint := detectIntentionalRestraint(input.KnowledgeStateRefs, input.CharacterConstraints, input.MonoNoAware, input.BeatType)

	// P3-03 calibration: first retreat in a sequence needs higher motivation threshold.
	// Reader panel: ch05 (first retreat) needs more internal cause than ch07/ch09.
	needMotivation := 1
	if input.RetreatIndex == 1 {
		needMotivation = 2
	}

	// Default forbidden actions from contract
	doNot := make([]string, 0)
	if e.contract != nil {
		doNot = append(doNot, e.contract.ForbiddenRepairs...)
	}
	// Always add silence-specific constraints
	doNot = append(doNot, "direct_explanation", "premature_resolution")

	var result SilenceResult

	switch {
	case motivationCount >= needMotivation && actionEvidenceCount >= 1:
		// Good silence: has internal cause AND external evidence
		result = SilenceResult{
			Class:             SilenceMotivatedEvidenced,
			RepairStrategy:    "",
			AutoRepairAllowed: false,
			DoNot:             doNot,
			Confidence:        0.85,
		}

	case motivationCount >= needMotivation && actionEvidenceCount == 0 && isIntentionalRestraint:
		// Intentional restraint: has cause but no evidence, and it's deliberate
		result = SilenceResult{
			Class:             SilenceIntentionalRestraint,
			RepairStrategy:    RepairPreserveRestraint,
			AutoRepairAllowed: false,
			DoNot:             doNot,
			Confidence:        0.75,
		}

	case motivationCount >= needMotivation && actionEvidenceCount == 0:
		// Motivated but under-evidenced: has internal cause but no external evidence
		result = SilenceResult{
			Class:             SilenceMotivatedUnderEvidenced,
			RepairStrategy:    RepairAddActionEvidence,
			AutoRepairAllowed: false,
			DoNot:             doNot,
			Confidence:        0.65, // P3-03 calibrated: was 0.82
		}

	case motivationCount == 0 && actionEvidenceCount >= 1:
		// Unmotivated but evidenced: has action but no internal cause → stylistic
		result = SilenceResult{
			Class:             SilenceUnmotivatedEvidenced,
			RepairStrategy:    RepairPreserveRestraint,
			AutoRepairAllowed: false,
			DoNot:             doNot,
			Confidence:        0.60,
		}

	default:
		// Unmotivated + unsupported: bad silence, pure plot tool
		result = SilenceResult{
			Class:             SilenceUnmotivatedUnsupported,
			RepairStrategy:    RepairAddActionEvidence,
			AutoRepairAllowed: true,
			DoNot:             doNot,
			Confidence:        0.90,
		}
	}

	// Map result to a finding
	finding := &IntentFinding{
		Type:              FindingSilenceQuality,
		ChapterID:         input.ChapterID,
		Severity:          silenceSeverity(result.Class),
		Confidence:        result.Confidence,
		SilenceClass:      result.Class,
		RepairStrategy:    result.RepairStrategy,
		AutoRepairAllowed: result.AutoRepairAllowed,
		DoNot:             result.DoNot,
		Message:           silenceMessage(result.Class, input.ChapterID),
		EvidenceRefs:      append(sceneEventRefs(input.SceneEvents), constraintRefs(input.CharacterConstraints)...),
	}
	result.Finding = finding

	return result
}

func countMotivationEvidence(constraints []CharacterConstraintInfo, knowledgeRefs []KnowledgeStateRef) int {
	count := 0
	for _, c := range constraints {
		if c.Respected {
			count++
		}
	}
	for _, k := range knowledgeRefs {
		if k.IsMisread {
			count++
		}
	}
	return count
}

func countActionEvidence(events []SceneEvent) int {
	count := 0
	for _, e := range events {
		if e.Type == "action" || e.Type == "dialogue" || e.Type == "expression" {
			count++
		}
	}
	return count
}

// poeticBeatTypes are chapter beat types where silence is part of the novel's aesthetic
// (留白美学), not a flaw. These are identified by the LLM reader panel calibration.
var poeticBeatTypes = map[string]bool{
	"decisive_miss":  true, // silent missed connection
	"first_retreat":  true, // P3-03: first retreat needs higher motivation threshold
	"second_retreat": true, // character's silent withdrawal
	"look_back":      true, // silent memory/realization
	"release":        true, // ending silence
	"pretend_normal": true, // silence of avoidance
	"separate_lives": true, // silence of growing distance
}

func detectIntentionalRestraint(knowledgeRefs []KnowledgeStateRef, constraints []CharacterConstraintInfo, monoNoAware, beatType string) bool {
	// P3-03 calibration: poetic context from MonoNoAware + BeatType
	// When a chapter has a mono no aware moment AND motivated character constraints,
	// the silence is part of the novel's aesthetic, not a flaw.
	if monoNoAware != "" && len(constraints) > 0 {
		// Check if any constraint is respected (has character motivation)
		for _, c := range constraints {
			if c.Respected {
				return true
			}
		}
	}

	// P3-03 calibration: certain beat types are inherently about poetic silence
	if beatType != "" && poeticBeatTypes[beatType] {
		for _, c := range constraints {
			if c.Respected {
				return true
			}
		}
	}

	// Original heuristic: misread knowledge + "克制" constraint
	hasMisread := false
	hasConstraint := false
	for _, k := range knowledgeRefs {
		if k.IsMisread {
			hasMisread = true
		}
	}
	for _, c := range constraints {
		if c.Respected && c.Constraint == "克制" {
			hasConstraint = true
		}
	}
	return hasMisread && hasConstraint
}

func silenceSeverity(class SilenceClass) IntentSeverity {
	switch class {
	case SilenceMotivatedEvidenced:
		return SeverityLow
	case SilenceIntentionalRestraint:
		return SeverityLow
	case SilenceMotivatedUnderEvidenced:
		return SeverityMedium
	case SilenceUnmotivatedEvidenced:
		return SeverityMedium
	case SilenceUnmotivatedUnsupported:
		return SeverityHigh
	default:
		return SeverityMedium
	}
}

func silenceMessage(class SilenceClass, chapterID string) string {
	switch class {
	case SilenceMotivatedEvidenced:
		return fmt.Sprintf("%s: 好沉默——有内因且有证据支持", chapterID)
	case SilenceIntentionalRestraint:
		return fmt.Sprintf("%s: 刻意留白——有内因但故意不表达，属于风格性克制", chapterID)
	case SilenceMotivatedUnderEvidenced:
		return fmt.Sprintf("%s: 有内因但证据弱——可补动作证据，不补解释", chapterID)
	case SilenceUnmotivatedEvidenced:
		return fmt.Sprintf("%s: 有行为证据但缺少内因——风格性克制需人工复核", chapterID)
	case SilenceUnmotivatedUnsupported:
		return fmt.Sprintf("%s: 坏沉默——无内因无证据，显得像剧情工具", chapterID)
	default:
		return fmt.Sprintf("%s: 沉默未分类", chapterID)
	}
}

// SilenceRiskLevel returns a risk summary string for aggregate reporting.
func (s SilenceResult) SilenceRiskLevel() string {
	switch s.Class {
	case SilenceMotivatedEvidenced, SilenceIntentionalRestraint:
		return "low"
	case SilenceMotivatedUnderEvidenced:
		return "medium"
	case SilenceUnmotivatedEvidenced:
		return "medium"
	case SilenceUnmotivatedUnsupported:
		return "high"
	default:
		return "unknown"
	}
}

func sceneEventRefs(events []SceneEvent) []SourceRef {
	refs := make([]SourceRef, 0, len(events))
	for _, e := range events {
		refs = append(refs, e.Ref)
	}
	return refs
}

func constraintRefs(items []CharacterConstraintInfo) []SourceRef {
	refs := make([]SourceRef, 0, len(items))
	for _, c := range items {
		refs = append(refs, c.Ref)
	}
	return refs
}
