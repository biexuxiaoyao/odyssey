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
	Start int `json:"start"`
	End   int `json:"end"`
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
}
