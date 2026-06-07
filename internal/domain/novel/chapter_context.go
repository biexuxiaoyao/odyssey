package noveldomain

// ChapterContextPacket is a compiled per-chapter visibility packet from
// setting-compiler's chapter_context/chNN.json.
type ChapterContextPacket struct {
	SchemaVersion string `json:"schema_version"`
	NovelID       string `json:"novel_id"`
	Chapter       int    `json:"chapter"`
	Title         string `json:"title"`
	Status        string `json:"status"`

	Identity                map[string]any      `json:"identity"`
	ObservationFrames       []ObservationFrame  `json:"observation_frames"`
	GenerationSurface       *GenerationSurface  `json:"generation_surface"`
	PromiseStage            []PromiseStageEntry `json:"promise_stage"`
	HiddenFactHandles       []HiddenFactHandle  `json:"hidden_fact_handles"`
	AuthorOnly              []string            `json:"author_only"`
	BoundaryRisks           []BoundaryRiskEntry `json:"boundary_risks"`
	PreviousChapterScrubbed []string            `json:"previous_chapter_summary_scrubbed"`
	QualityExpectations     map[string]any      `json:"quality_expectations"`
	Provenance              []ProvenanceEntry   `json:"provenance"`
}

// ObservationFrame is one POV's window into the world for this chapter.
type ObservationFrame struct {
	FrameID           string             `json:"frame_id"`
	POV               string             `json:"pov"`
	TemporalBoundary  *TemporalBoundary  `json:"temporal_boundary"`
	SpatialBoundary   *SpatialBoundary   `json:"spatial_boundary"`
	EpistemicBoundary *EpistemicBoundary `json:"epistemic_boundary"`
	SensoryBoundary   *SensoryBoundary   `json:"sensory_boundary"`
}

type TemporalBoundary struct {
	Allowed     []string `json:"allowed"`
	MaskedAfter []string `json:"masked_after"`
}

type SpatialBoundary struct {
	AllowedLocations []string `json:"allowed_locations"`
	MaskedLocations  []string `json:"masked_locations"`
}

type EpistemicBoundary struct {
	Known   []string `json:"known"`
	Unknown []string `json:"unknown"`
}

type SensoryBoundary struct {
	Allowed []string `json:"allowed"`
	Masked  []string `json:"masked"`
}

// GenerationSurface is what the LLM generation surface may write.
type GenerationSurface struct {
	AllowedCharacters []string `json:"allowed_characters"`
	AllowedObjects    []string `json:"allowed_objects"`
	AllowedActions    []string `json:"allowed_actions"`
	MustEstablish     []string `json:"must_establish"`
	AllowedLiterals   []string `json:"allowed_text_literals"`
	ReaderInference   []string `json:"reader_inference"`
	MustNotSurface    []string `json:"must_not_surface"`
}

// PromiseStageEntry is a single promise's stage at this chapter.
type PromiseStageEntry struct {
	PromiseID         string   `json:"promise_id"`
	Stage             string   `json:"stage"`
	Weight            float64  `json:"weight"`
	SetupSurface      []string `json:"setup_surface,omitempty"`
	PayoffChapter     int      `json:"payoff_chapter"`
	PayoffTruthHandle string   `json:"payoff_truth_handle,omitempty"`
}

// HiddenFactHandle is a fact that must be established without revealing its meaning.
type HiddenFactHandle struct {
	HandleID      string `json:"handle_id"`
	SurfaceAlias  string `json:"surface_alias"`
	RevealChapter int    `json:"reveal_chapter"`
	RiskIfExposed string `json:"risk_if_exposed,omitempty"`
}

// BoundaryRiskEntry is a single boundary risk for this chapter.
type BoundaryRiskEntry struct {
	RiskID          string   `json:"risk_id"`
	Type            string   `json:"type"`
	FromZone        string   `json:"from_zone,omitempty"`
	ToZone          string   `json:"to_zone,omitempty"`
	Policy          string   `json:"policy,omitempty"`
	ProhibitedTerms []string `json:"prohibited_terms,omitempty"`
	Severity        string   `json:"severity"`
}

// ProvenanceEntry tracks the source of data in this packet.
type ProvenanceEntry struct {
	Source string   `json:"source"`
	Lines  string   `json:"lines,omitempty"`
	Fields []string `json:"fields"`
}
