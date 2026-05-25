package noveldomain

import (
	"fmt"
	"math"
)

// MotifProgressionEvaluator evaluates motif progression against the contract.
// For MVP, it only checks the "medicine_smell" (中药味) motif.
type MotifProgressionEvaluator struct {
	contract *TextIntentContract
}

// NewMotifProgressionEvaluator creates a new MotifProgressionEvaluator.
func NewMotifProgressionEvaluator(contract *TextIntentContract) *MotifProgressionEvaluator {
	return &MotifProgressionEvaluator{contract: contract}
}

// MotifInput provides per-chapter motif mentions for evaluation.
type MotifInput struct {
	ChapterID      string
	ChapterNum     int // chapter number (1-indexed), 0 if unknown
	MotifMentions  []MotifMention
	IsBookReview   bool // true when doing whole-book review
	IsEndingReview bool // true when doing ending review
}

// MotifResult is the output for a single motif's progression evaluation.
type MotifResult struct {
	MotifID       string         `json:"motif_id"`
	MotifName     string         `json:"motif_name"`
	CurrentLevel  MotifLevel     `json:"current_level"`
	ExpectedLevel MotifLevel     `json:"expected_level"`
	Description   string         `json:"description"`
	LevelCapped   bool           `json:"level_capped"`
	Finding       *IntentFinding `json:"finding,omitempty"`
}

// MotifProgressionResult is the complete output of MotifProgressionEvaluator.
type MotifProgressionResult struct {
	Results []MotifResult `json:"results"`
}

// Evaluate checks each contract motif against current chapter evidence.
func (e *MotifProgressionEvaluator) Evaluate(input MotifInput) MotifProgressionResult {
	if e.contract == nil {
		return MotifProgressionResult{}
	}

	results := make([]MotifResult, 0, len(e.contract.DomainProfile.Motifs))

	for _, motifDef := range e.contract.DomainProfile.Motifs {
		result := e.evaluateMotif(motifDef, input)
		results = append(results, result)
	}

	return MotifProgressionResult{Results: results}
}

func (e *MotifProgressionEvaluator) evaluateMotif(motifDef MotifProfile, input MotifInput) MotifResult {
	// Determine current level from structured evidence
	currentLevel := detectMotifLevel(motifDef, input.MotifMentions)

	// Enforce level cap: single chapter max Level 3
	// Whole-book/ending review allows Level 4-5
	levelCapped := false
	if !input.IsBookReview && !input.IsEndingReview {
		if currentLevel > MotifLevelRelationshipMechanism {
			currentLevel = MotifLevelRelationshipMechanism
			levelCapped = true
		}
	}

	// Determine expected level from progression position
	expectedLevel := MotifLevelNone
	for i, stage := range motifDef.ExpectedProgression {
		if stageToLevel(stage) <= currentLevel {
			expectedLevel = stageToLevel(stage)
		}
		_ = i
	}
	// Expected is current + 1 if not at max
	if int(currentLevel) < len(motifDef.ExpectedProgression)-1 {
		nextStage := motifDef.ExpectedProgression[int(currentLevel)+1]
		expectedLevel = stageToLevel(nextStage)
	} else {
		expectedLevel = currentLevel
	}

	// P3-03 calibration: Volume 1 (ch01-12) relaxation
	// Reader panel confirms 中药味 is novel's strongest aesthetic asset;
	// early chapters should not be flagged for motif being atmosphere/body-fact only.
	inVolume1 := input.ChapterNum >= 1 && input.ChapterNum <= 12

	// Create finding if motif is stagnant (atmosphere-only when it should be affecting relationships)
	var finding *IntentFinding
	if currentLevel <= MotifLevelAtmosphere && !levelCapped {
		if inVolume1 {
			// Volume 1: atmosphere is acceptable — don't flag
		} else {
			finding = &IntentFinding{
				Type:              FindingMotifProgression,
				ChapterID:         input.ChapterID,
				Severity:          SeverityMedium,
				Confidence:        0.78,
				AutoRepairAllowed: true,
				Message:           fmt.Sprintf("%s: %s 仅作为装饰氛围出现（Level %d），未影响人物行动或关系", input.ChapterID, motifDef.Name, currentLevel),
				DoNot:             []string{"direct_explanation", "premature_resolution"},
			}
		}
	} else if currentLevel == MotifLevelBodyFact && !levelCapped {
		if inVolume1 {
			// Volume 1: body_fact is acceptable — don't flag
		} else {
			finding = &IntentFinding{
				Type:              FindingMotifProgression,
				ChapterID:         input.ChapterID,
				Severity:          SeverityMedium,
				Confidence:        0.75,
				AutoRepairAllowed: true,
				Message:           fmt.Sprintf("%s: %s 是身体事实（Level %d），但尚未成为关系机制", input.ChapterID, motifDef.Name, currentLevel),
				DoNot:             []string{"direct_explanation", "premature_resolution"},
			}
		}
	}

	return MotifResult{
		MotifID:       motifDef.ID,
		MotifName:     motifDef.Name,
		CurrentLevel:  currentLevel,
		ExpectedLevel: expectedLevel,
		Description:   motifLevelDescription(currentLevel),
		LevelCapped:   levelCapped,
		Finding:       finding,
	}
}

// detectMotifLevel determines the current motif level from structured mentions.
func detectMotifLevel(motifDef MotifProfile, mentions []MotifMention) MotifLevel {
	highestLevel := MotifLevelNone

	for _, mention := range mentions {
		if mention.Motif != motifDef.ID && mention.Motif != motifDef.Name {
			continue
		}
		level := mention.Level
		if level < 0 {
			level = 0
		}
		if level > 5 {
			level = 5
		}
		if MotifLevel(level) > highestLevel {
			highestLevel = MotifLevel(level)
		}
	}

	return highestLevel
}

// stageToLevel maps expected progression stage names to motif levels.
func stageToLevel(stage string) MotifLevel {
	switch stage {
	case "atmosphere":
		return MotifLevelAtmosphere
	case "body_fact":
		return MotifLevelBodyFact
	case "relationship_mechanism":
		return MotifLevelRelationshipMechanism
	case "memory_trigger":
		return MotifLevelMemoryTrigger
	case "fate_symbol":
		return MotifLevelFateSymbol
	default:
		return MotifLevelNone
	}
}

// motifLevelDescription provides a human-readable description.
func motifLevelDescription(level MotifLevel) string {
	switch level {
	case MotifLevelNone:
		return "未出现"
	case MotifLevelAtmosphere:
		return "装饰氛围：只描写气味/环境，不影响人物行动"
	case MotifLevelBodyFact:
		return "身体事实：与病情、喝药、身体状态直接关联"
	case MotifLevelRelationshipMechanism:
		return "关系机制：导致靠近、退缩、照顾、尴尬、回避之一"
	case MotifLevelMemoryTrigger:
		return "记忆触发器：触发人物对过去事件的重新理解"
	case MotifLevelFateSymbol:
		return "命运象征：在结局/回收场景中重写整段关系意义"
	default:
		return "未知"
	}
}

// MotifRiskLevel returns a summary risk level for aggregate reporting.
func (r MotifResult) MotifRiskLevel() string {
	if r.LevelCapped {
		return "low"
	}
	if r.CurrentLevel <= MotifLevelAtmosphere {
		return "high"
	}
	if r.CurrentLevel == MotifLevelBodyFact {
		return "medium"
	}
	if int(r.CurrentLevel) < int(r.ExpectedLevel) {
		return "medium"
	}
	return "low"
}

// AggregateMotifScore computes a whole-book motif progression score (0-100).
func AggregateMotifScore(results []MotifResult) float64 {
	if len(results) == 0 {
		return 100
	}
	var total float64
	for _, r := range results {
		score := float64(r.CurrentLevel) / 5.0 * 100
		if r.LevelCapped {
			score = math.Min(score, 100)
		}
		total += score
	}
	return math.Round(total/float64(len(results))*100) / 100
}

func motifRefsFor(motifDef MotifProfile, mentions []MotifMention) []SourceRef {
	refs := make([]SourceRef, 0)
	for _, m := range mentions {
		if m.Motif == motifDef.ID || m.Motif == motifDef.Name {
			refs = append(refs, m.Ref)
		}
	}
	return refs
}
