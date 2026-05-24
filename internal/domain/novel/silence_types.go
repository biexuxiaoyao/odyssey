package noveldomain

// ═══════════════════════════════════════════════════════════════
// silence_types.go — 沉默/停顿计数的核心数据模型
//
// Design invariant:
//   Silence is NOT the absence of content — it is a POSITIVE quality
//   dimension with measurable indicators. This file defines the taxonomy
//   of "not-saying" in Chinese BE literature and the data structures
//   that make silence quantifiable and verifiable.
// ═══════════════════════════════════════════════════════════════

// SilenceCategory classifies instances of negative space into four domains:
// structural, dialogic, narrative, and somatic.
type SilenceCategory string

const (
	// StructuralSilence (结构沉默) — rhythm breaks, paragraph-length shifts,
	// trailing-off chapter endings. The text's skeleton creates pauses.
	SilenceCatStructural SilenceCategory = "structural"

	// DialogicSilence (对话沉默) — withheld speech, interrupted conversation,
	// action replacing expected verbal response. The "almost said it" moment.
	SilenceCatDialogic SilenceCategory = "dialogic"

	// NarrativeSilence (叙事留白) — what the narrator chooses not to describe,
	// time jumps that skip emotional processing, events shown only through consequence.
	SilenceCatNarrative SilenceCategory = "narrative"

	// SomaticSilence (身体沉默) — physical stillness as emotional signal,
	// breathing changes, gaze without speech, a character standing still.
	SilenceCatSomatic SilenceCategory = "somatic"
)

// SilenceInstance is a single detected instance of negative space in text.
// Each instance captures what was NOT said/done and how it manifests.
type SilenceInstance struct {
	Category SilenceCategory `json:"category"`

	// ContextWindow is ±60 characters around the silence marker for human review.
	ContextWindow string `json:"context_window"`

	// Offset is the rune offset in the chapter text where this silence occurs.
	Offset int `json:"offset"`

	// MatchedPattern is the specific pattern that triggered detection
	// (e.g. "没说出口", "转身走开", paragraph-length burst).
	MatchedPattern string `json:"matched_pattern"`

	// RelevanceScore is 0-1 indicating how significant this silence is.
	// A character not responding to an emotional prompt scores higher than
	// a routine paragraph break.
	RelevanceScore float64 `json:"relevance_score"`

	// RelatedCharacter is the character involved (if any), empty for structural.
	RelatedCharacter string `json:"related_character,omitempty"`

	// EmotionalContext describes what was NOT said: the withheld content.
	// e.g. "江辞没有回答她跑完八百米的消息"
	EmotionalContext string `json:"emotional_context,omitempty"`
}

// SilenceChapterMetrics aggregates all silence measurements for one chapter.
type SilenceChapterMetrics struct {
	ChapterNumber int    `json:"chapter_number"`
	Title         string `json:"title"`

	// ── Category counts ──
	StructuralCount int `json:"structural_count"`
	DialogicCount   int `json:"dialogic_count"`
	NarrativeCount  int `json:"narrative_count"`
	SomaticCount    int `json:"somatic_count"`
	TotalCount      int `json:"total_count"`

	// ── Densities (per 1000 characters) ──
	SilenceDensity         float64 `json:"silence_density"`
	DialogicDensity        float64 `json:"dialogic_density"`
	ActionSubstitutionRate float64 `json:"action_substitution_rate"`
	SomaticDensity         float64 `json:"somatic_density"`

	// ── Rhythm metrics ──
	ParagraphLengthStdDev  float64 `json:"paragraph_length_std_dev"`
	ShortParaBurstCount    int     `json:"short_para_burst_count"` // consecutive short paras
	LongToShortTransitions int     `json:"long_to_short_transitions"`

	// ── Dialogue metrics ──
	DialoguePercentage      float64 `json:"dialogue_percentage"`        // % of chars in quotes
	SaidCount               int     `json:"said_count"`                 // occurrences of "说"
	SilenceActionRatio      float64 `json:"silence_action_ratio"`       // silence-actions / "说"
	EmotionalPrompts        int     `json:"emotional_prompts"`          // questions/vulnerable moments
	PromptsAnsweredByAction int     `json:"prompts_answered_by_action"` // action instead of speech

	// ── Distribution metric ──
	ClusterScore float64 `json:"cluster_score"` // 1.0 = evenly distributed, < 0.5 = clustered

	// ── Raw instances (for audit / debugging) ──
	Instances []SilenceInstance `json:"instances,omitempty"`
}

// SilenceCurvePoint represents the expected silence profile at a given chapter.
type SilenceCurvePoint struct {
	ChapterNumber    int     `json:"chapter_number"`
	ExpectedDensity  float64 `json:"expected_density"`
	ExpectedDialogic float64 `json:"expected_dialogic"`
	ExpectedSomatic  float64 `json:"expected_somatic"`
	ToleranceLow     float64 `json:"tolerance_low"`
	ToleranceHigh    float64 `json:"tolerance_high"`
	Phase            string  `json:"phase"` // "establishment", "peak_silence", "acceptance"
}

// SilenceTarget is a per-chapter silence objective injected into the prompt.
type SilenceTarget struct {
	ChapterNumber         int      `json:"chapter_number"`
	TargetDensity         float64  `json:"target_density"`
	TargetDialogicRate    float64  `json:"target_dialogic_rate"`
	MaxDialoguePercent    float64  `json:"max_dialogue_percent"`
	MandatorySilenceBeats []string `json:"mandatory_silence_beats"` // specific moments that MUST be silent
	AntiPatterns          []string `json:"anti_patterns"`           // what NOT to do
}

// CrossChapterSilenceReport is the full silence curve analysis across all chapters.
type CrossChapterSilenceReport struct {
	WorldID   string                  `json:"world_id"`
	Chapters  []SilenceChapterMetrics `json:"chapters"`
	CurveFit  float64                 `json:"curve_fit"` // 0-1 correlation with expected curve
	Anomalies []SilenceCurveAnomaly   `json:"anomalies"`
	Summary   string                  `json:"summary"`
}

// SilenceCurveAnomaly flags a chapter whose silence deviates from the expected curve.
type SilenceCurveAnomaly struct {
	Chapter  int     `json:"chapter"`
	Issue    string  `json:"issue"`
	Expected float64 `json:"expected"`
	Actual   float64 `json:"actual"`
	Severity string  `json:"severity"` // "warn", "error"
}

// SilenceTargetForChapter returns expected silence target for a chapter.
func SilenceTargetForChapter(n int, ch ChapterDef) *SilenceTarget {
	density := 0.35
	if n <= 5 {
		density = 0.25
	} else if n > 20 {
		density = 0.45
	}
	return &SilenceTarget{
		ChapterNumber:      n,
		TargetDensity:      density,
		TargetDialogicRate: 0.4,
		MaxDialoguePercent: 0.6,
	}
}

// PhaseForChapter returns the narrative phase for a chapter number.
func PhaseForChapter(n int) string {
	switch {
	case n <= 5:
		return "establishment"
	case n <= 10:
		return "rising_tension"
	case n <= 15:
		return "peak_silence"
	case n <= 20:
		return "resolution"
	default:
		return "acceptance"
	}
}

// SilenceCurveForChapter returns expected silence curve point for a chapter.
func SilenceCurveForChapter(n int) *SilenceCurvePoint {
	density := 0.35
	switch {
	case n <= 5:
		density = 0.25
	case n <= 10:
		density = 0.30
	case n <= 15:
		density = 0.45
	case n <= 20:
		density = 0.40
	}
	return &SilenceCurvePoint{
		ChapterNumber:   n,
		ExpectedDensity: density,
		ToleranceLow:    density * 0.6,
		ToleranceHigh:   density * 1.4,
		Phase:           PhaseForChapter(n),
	}
}
