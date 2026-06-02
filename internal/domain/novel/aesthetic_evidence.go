package noveldomain

// SourceRef is a strongly-typed reference to an evidence source.
// P5 does not own facts — it only references them via SourceRef.
type SourceRef struct {
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	ChapterID string `json:"chapter_id"`
	Span      *Span  `json:"span,omitempty"`
	Source    string `json:"source"`
	Display   string `json:"display"`
}

// Span represents a text span within a chapter.
type Span struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Unit  string `json:"unit,omitempty"`
}

// ProseEvidence is a deterministic, structured projection from chapter prose.
// It lets P5 stay deterministic and evidence-driven while still grounding
// findings in actual chapter text spans.
type ProseEvidence struct {
	Ref      SourceRef `json:"ref"`
	Category string    `json:"category"`
	Subtype  string    `json:"subtype,omitempty"`
	Text     string    `json:"text,omitempty"`
	Signals  []string  `json:"signals,omitempty"`
}

// ProseSignalStats summarizes prose-derived affordances used by evaluators,
// especially correct-but-flat detection.
type ProseSignalStats struct {
	SilenceMarkerCount      int         `json:"silence_marker_count,omitempty"`
	EmbodiedEvidenceCount   int         `json:"embodied_evidence_count,omitempty"`
	InternalCauseCount      int         `json:"internal_cause_count,omitempty"`
	ObjectWeightCount       int         `json:"object_weight_count,omitempty"`
	MotifTranspositionCount int         `json:"motif_transposition_count,omitempty"`
	IronyClueCount          int         `json:"irony_clue_count,omitempty"`
	FunctionMarkerCount     int         `json:"function_marker_count,omitempty"`
	ImageryShiftCount       int         `json:"imagery_shift_count,omitempty"`
	Refs                    []SourceRef `json:"refs,omitempty"`
}

// SceneEvent is a structured representation of an in-scene event.
type SceneEvent struct {
	Ref     SourceRef `json:"ref"`
	Type    string    `json:"type"`
	Actor   string    `json:"actor,omitempty"`
	Target  string    `json:"target,omitempty"`
	Outcome string    `json:"outcome,omitempty"`
}

// MotifMention is a structured mention of a motif in the chapter.
type MotifMention struct {
	Ref    SourceRef `json:"ref"`
	Motif  string    `json:"motif"`
	Level  int       `json:"level"` // 0-5 motivational level assessed
	Effect string    `json:"effect,omitempty"`
}

// ObjectRef is a structured reference to an aesthetic object's appearance.
type ObjectRef struct {
	Ref     SourceRef `json:"ref"`
	Object  string    `json:"object"`
	Stage   string    `json:"stage,omitempty"`
	Context string    `json:"context,omitempty"`
}

// RelationshipDelta describes a change in relationship distance between characters.
type RelationshipDelta struct {
	Pair    string    `json:"pair"`
	Before  float64   `json:"before"`
	After   float64   `json:"after"`
	Context string    `json:"context,omitempty"`
	Ref     SourceRef `json:"ref,omitempty"`
}

// CharacterConstraintInfo describes character personality/constraint evidence.
type CharacterConstraintInfo struct {
	Character  string    `json:"character"`
	Constraint string    `json:"constraint"`
	Respected  bool      `json:"respected"`
	Ref        SourceRef `json:"ref,omitempty"`
}

// KnowledgeStateRef describes a character's knowledge state change.
type KnowledgeStateRef struct {
	Character string    `json:"character"`
	Knowledge string    `json:"knowledge"`
	IsNew     bool      `json:"is_new"`
	IsMisread bool      `json:"is_misread"`
	Ref       SourceRef `json:"ref,omitempty"`
}

// StructuredEvidence is the complete structured evidence input for a single chapter.
// P5 deterministic evaluators consume ONLY this — never raw text.
type StructuredEvidence struct {
	ChapterID            string                    `json:"chapter_id"`
	SceneEvents          []SceneEvent              `json:"scene_events"`
	MotifMentions        []MotifMention            `json:"motif_mentions"`
	ObjectRefs           []ObjectRef               `json:"object_refs"`
	RelationshipDeltas   []RelationshipDelta       `json:"relationship_deltas"`
	CharacterConstraints []CharacterConstraintInfo `json:"character_constraints"`
	KnowledgeStateRefs   []KnowledgeStateRef       `json:"knowledge_state_refs"`
	BeatType             string                    `json:"beat_type,omitempty"`
	MonoNoAware          string                    `json:"mono_no_aware,omitempty"`
	RetreatIndex         int                       `json:"retreat_index,omitempty"`
	ProseEvidence        []ProseEvidence           `json:"prose_evidence,omitempty"`
	ProseSignals         ProseSignalStats          `json:"prose_signals,omitempty"`
	ProseGroundedScore   float64                   `json:"prose_grounded_score"`
		ProseFullText        string                    `json:"prose_full_text,omitempty"`
}

// computeProseGroundedScore compresses prose-derived evidence into a 0-100 score.
// It intentionally rewards the five deterministic prose evidence families used by
// P5 (silence, object, motif, dramatic irony, and correct-but-flat/function
// markers) with shallow saturation so repeated keyword hits do not dominate.
func computeProseGroundedScore(ev *StructuredEvidence) float64 {
	if ev == nil {
		return 0
	}

	s := ev.ProseSignals
	if len(ev.ProseEvidence) == 0 && s.SilenceMarkerCount == 0 && s.EmbodiedEvidenceCount == 0 &&
		s.InternalCauseCount == 0 && s.ObjectWeightCount == 0 && s.MotifTranspositionCount == 0 &&
		s.IronyClueCount == 0 && s.FunctionMarkerCount == 0 && s.ImageryShiftCount == 0 {
		return 0
	}

	silence := saturatedScore(float64(s.SilenceMarkerCount)*0.5+float64(s.EmbodiedEvidenceCount)+float64(s.InternalCauseCount), 3)
	object := saturatedScore(float64(s.ObjectWeightCount)+float64(s.ImageryShiftCount)*0.5, 3)
	motif := saturatedScore(float64(s.MotifTranspositionCount)+float64(s.ImageryShiftCount)*0.5, 3)
	irony := saturatedScore(float64(s.IronyClueCount), 2)

	assetSupport := s.EmbodiedEvidenceCount + s.InternalCauseCount + s.ObjectWeightCount + s.MotifTranspositionCount + s.IronyClueCount + s.ImageryShiftCount
	function := 0.0
	if s.FunctionMarkerCount > 0 {
		// Function markers alone indicate possible correct-but-flat prose; they earn
		// full credit only when paired with embodied/object/motif/irony support.
		function = saturatedScore(float64(s.FunctionMarkerCount), 3) * saturatedScore(float64(assetSupport), 4)
	} else if assetSupport > 0 {
		function = saturatedScore(float64(assetSupport), 6) * 0.5
	}

	return clampScore((silence*0.20 + object*0.20 + motif*0.20 + irony*0.20 + function*0.20) * 100)
}

func saturatedScore(value, target float64) float64 {
	if value <= 0 || target <= 0 {
		return 0
	}
	if value >= target {
		return 1
	}
	return value / target
}

func clampScore(score float64) float64 {
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}
