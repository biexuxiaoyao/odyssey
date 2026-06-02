package noveldomain

// IntentFindingType categorizes the nature of an aesthetic finding.
type IntentFindingType string

const (
	FindingSilenceEvidence  IntentFindingType = "silence_evidence"
	FindingObjectWeight     IntentFindingType = "object_weight"
	FindingMotifProgression IntentFindingType = "motif_progression"
	FindingCorrectButFlat   IntentFindingType = "correct_but_flat"
	FindingSilenceQuality   IntentFindingType = "silence_quality"
	FindingEchoStructure          IntentFindingType = "echo_structure"
	FindingDramaticIrony          IntentFindingType = "dramatic_irony"
	FindingMechanismNoPayoff      IntentFindingType = "mechanism_present_but_no_payoff"
	FindingEmotionNotCashedOut    IntentFindingType = "emotion_not_cashed_out"
	FindingProseTexture           IntentFindingType = "prose_texture"
)

// IntentSeverity represents the severity of a finding.
type IntentSeverity string

const (
	SeverityLow    IntentSeverity = "low"
	SeverityMedium IntentSeverity = "medium"
	SeverityHigh   IntentSeverity = "high"
)

// SilenceClass classifies the quality of narrative silence.
type SilenceClass string

const (
	SilenceMotivatedEvidenced      SilenceClass = "motivated_evidenced"
	SilenceMotivatedUnderEvidenced SilenceClass = "motivated_under_evidenced"
	SilenceIntentionalRestraint    SilenceClass = "intentional_restraint"
	SilenceUnmotivatedEvidenced    SilenceClass = "unmotivated_evidenced"
	SilenceUnmotivatedUnsupported  SilenceClass = "unmotivated_unsupported"
)

// ObjectStage represents the lifecycle stage of an aesthetic object.
type ObjectStage string

const (
	ObjectStageLife             ObjectStage = "life_object"
	ObjectStageRelationship     ObjectStage = "relationship_object"
	ObjectStageMisread          ObjectStage = "misread_object"
	ObjectStageEcho             ObjectStage = "echo_object"
	ObjectStageDelayedTestimony ObjectStage = "delayed_testimony"
)

// MotifLevel represents the progression level of a motif.
type MotifLevel int

const (
	MotifLevelNone                  MotifLevel = 0
	MotifLevelAtmosphere            MotifLevel = 1
	MotifLevelBodyFact              MotifLevel = 2
	MotifLevelRelationshipMechanism MotifLevel = 3
	MotifLevelMemoryTrigger         MotifLevel = 4
	MotifLevelFateSymbol            MotifLevel = 5
)

// AestheticDeltaType describes what kind of aesthetic change occurred.
type AestheticDeltaType string

const (
	DeltaMotifLevelChanged           AestheticDeltaType = "motif_level_changed"
	DeltaObjectStageChanged          AestheticDeltaType = "object_stage_changed"
	DeltaSilenceQualityChanged       AestheticDeltaType = "silence_quality_changed"
	DeltaMisreadingDeepened          AestheticDeltaType = "misreading_deepened"
	DeltaRelationshipDistanceChanged AestheticDeltaType = "relationship_distance_changed"
	DeltaIllnessConstrainedChoice    AestheticDeltaType = "illness_constraint_affected_choice"
)

// RepairStrategy describes the strategy for repairing a finding.
type RepairStrategy string

const (
	RepairAddActionEvidence     RepairStrategy = "add_action_evidence_not_dialogue"
	RepairAddObjectEcho         RepairStrategy = "add_object_echo"
	RepairStrengthenMisread     RepairStrategy = "strengthen_misread"
	RepairPreserveRestraint     RepairStrategy = "preserve_restraint_slow_lane"
	RepairDeepenMotifConnection RepairStrategy = "deepen_motif_connection"
)

// IntentFinding is a single finding from an aesthetic evaluator.
type IntentFinding struct {
	Type              IntentFindingType `json:"type"`
	ChapterID         string            `json:"chapter_id"`
	Severity          IntentSeverity    `json:"severity"`
	Confidence        float64           `json:"confidence"`
	SilenceClass      SilenceClass      `json:"silence_class,omitempty"`
	RepairStrategy    RepairStrategy    `json:"repair_strategy,omitempty"`
	AutoRepairAllowed bool              `json:"auto_repair_allowed"`
	DoNot             []string          `json:"do_not,omitempty"`
	Message           string            `json:"message"`
	EvidenceRefs      []SourceRef       `json:"evidence_refs,omitempty"`
	DedupKey          string            `json:"dedup_key,omitempty"`
	DuplicateCount    int               `json:"duplicate_count,omitempty"`
}

// IntentDebt tracks accumulated aesthetic debt across the entire work.
type IntentDebt struct {
	Type    IntentFindingType `json:"type"`
	Chapter string            `json:"chapter"`
	Debt    string            `json:"debt"`
	Risk    string            `json:"risk,omitempty"`
}

// IntentStrength tracks accumulated aesthetic strength across the entire work.
type IntentStrength struct {
	Type     IntentFindingType `json:"type"`
	Chapter  string            `json:"chapter"`
	Strength string            `json:"strength"`
}

// AestheticSummary is a light-weight summary embedded in NovelQualityReport.
type AestheticSummary struct {
	Enabled            bool             `json:"enabled"`
	SoftRiskLevel      string           `json:"soft_risk_level"`
	AestheticScore     float64          `json:"aesthetic_score"`
	ProseGroundedScore float64          `json:"prose_grounded_score"`
	TopStrengths       []IntentStrength `json:"top_strengths"`
	TopDebts           []IntentDebt     `json:"top_debts"`
	RevisionTaskCount  int              `json:"revision_task_count"`
}

// IntentReview is the complete review result for a single chapter or the whole book.
type IntentReview struct {
	Scope     string           `json:"scope"` // "chapter" or "book"
	ChapterID string           `json:"chapter_id,omitempty"`
	Findings  []IntentFinding  `json:"findings"`
	Strengths []IntentStrength `json:"strengths"`
	Debts     []IntentDebt     `json:"debts"`
	Deltas    []AestheticDelta `json:"deltas,omitempty"`
}

// AestheticDelta records a single aesthetic change (or lack thereof).
type AestheticDelta struct {
	Type    AestheticDeltaType `json:"type"`
	Chapter string             `json:"chapter"`
	Before  string             `json:"before,omitempty"`
	After   string             `json:"after,omitempty"`
	Message string             `json:"message"`
}

// IntentRevisionTaskID is a typed revision task ID for aesthetic tasks.
type IntentRevisionTaskID string

// IntentRevisionTask is a constrained revision task generated by P5 evaluators.
type IntentRevisionTask struct {
	ID                IntentRevisionTaskID `json:"id"`
	Type              IntentFindingType    `json:"type"`
	Priority          string               `json:"priority"`
	Confidence        float64              `json:"confidence"`
	RiskIfUnfixed     string               `json:"risk_if_unfixed,omitempty"`
	AutoRepairAllowed bool                 `json:"auto_repair_allowed"`
	TargetScope       string               `json:"target_scope,omitempty"`
	AllowedChange     string               `json:"allowed_change,omitempty"`
	ForbiddenChange   []string             `json:"forbidden_change,omitempty"`
	Preserve          []string             `json:"preserve,omitempty"`
	Instruction       string               `json:"instruction"`
	ChapterID         string               `json:"chapter_id,omitempty"`
	Summary           string               `json:"summary"`
}

// AestheticArtifactBundle holds all P5 artifacts for persistence.
type AestheticArtifactBundle struct {
	Contract      *TextIntentContract  `json:"contract"`
	Reviews       []IntentReview       `json:"reviews"`
	RevisionTasks []IntentRevisionTask `json:"revision_tasks"`
	EvidenceRefs  []SourceRef          `json:"evidence_refs"`
}
