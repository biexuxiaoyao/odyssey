package noveldomain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/odyssey-ai/odyssey/internal/domain/novel/adapter"
	"github.com/odyssey-ai/odyssey/internal/quality"
)

const novelQualityVersion = "novel_quality_v0"

type NovelQualityReport struct {
	Version                  string                            `json:"version"`
	Deterministic            bool                              `json:"deterministic"`
	InputHash                string                            `json:"input_hash"`
	OverallScore             float64                           `json:"overall_score"`
	ChapterCount             int                               `json:"chapter_count"`
	TotalWords               int                               `json:"total_words"`
	TargetWords              int                               `json:"target_words"`
	TargetWordRatio          float64                           `json:"target_word_ratio"`
	ValidatorPassRate        float64                           `json:"validator_pass_rate"`
	WeightedValidatorScore   float64                           `json:"weighted_validator_score"`
	KeyDetailCoverage        float64                           `json:"key_detail_coverage"`
	ClosureScoreAvg          float64                           `json:"closure_score_avg"`
	ProseClosureScoreAvg     float64                           `json:"prose_closure_score_avg"`
	FinalAuditPassed         bool                              `json:"final_audit_passed"`
	FinalAuditIssueCounts    FinalAuditIssueCounts             `json:"final_audit_issue_counts"`
	ValidatorFailureClusters []ValidatorFailureCluster         `json:"validator_failure_clusters,omitempty"`
	WorldEngineMetrics       *WorldEngineQualityMetrics        `json:"world_engine_metrics,omitempty"`
	QualityGateStatus        string                            `json:"quality_gate_status"`
	SoftGateTargets          []SoftGateTarget                  `json:"soft_gate_targets,omitempty"`
	BlockingReasons          []string                          `json:"blocking_reasons"`
	WarningReasons           []string                          `json:"warning_reasons"`
	Charts                   QualityCharts                     `json:"charts"`
	MetricLayers             QualityMetricLayers               `json:"metric_layers"`
	AffectiveQuality         *AudienceAffectiveQuality         `json:"affective_quality,omitempty"`
	RelationshipArc          *RelationshipArcReview            `json:"relationship_arc,omitempty"`
	StyleConsistency         *StyleConsistencyReview           `json:"style_consistency,omitempty"`
	LanguageLayerBreakdown   map[string]LanguageChapterSignals `json:"language_layer_breakdown"`
	MotifContinuity          *MotifContinuityReview            `json:"motif_continuity,omitempty"`
	StructuralReview         *StructuralReview                 `json:"structural_review,omitempty"`
	CharacterArc             *CharacterArcReview               `json:"character_arc,omitempty"`
	ForeshadowPayoff         *ForeshadowPayoffReview           `json:"foreshadow_payoff,omitempty"`
	PacingReview             *PacingReview                     `json:"pacing_review,omitempty"`
	ReleaseReadiness         *ReleaseReadinessReview           `json:"release_readiness,omitempty"`
	RevisionPlan             *RevisionPlan                     `json:"revision_plan,omitempty"`
	RevisionRepairQueue      []RevisionTask                    `json:"revision_repair_queue,omitempty"`
	TopRiskPackages          []RevisionRepairPackage           `json:"top_risk_packages,omitempty"`
	ChapterRepairBriefs      []ChapterRepairBrief              `json:"chapter_repair_briefs,omitempty"`
	WeakChapterRepairOrder   *WeakChapterRepairOrder           `json:"weak_chapter_repair_order,omitempty"`
	RevisionPromptBundles    []RevisionPromptBundle            `json:"revision_prompt_bundles,omitempty"`
	BaselineDiff             *RevisionBaselineDiff             `json:"revision_baseline_diff,omitempty"`
	RevisionLoop             *RevisionLoopArtifact             `json:"revision_loop,omitempty"`
	AestheticSummary         *AestheticSummary                 `json:"aesthetic_summary,omitempty"`
	AestheticRevisionTasks   []IntentRevisionTask              `json:"aesthetic_revision_tasks,omitempty"`
	ReaderSignals            *ReaderSignalSummary              `json:"reader_signals,omitempty"`
	ReaderHitMap             *ReaderHitMap                     `json:"reader_hit_map,omitempty"`
	EmbodimentDiagnosis      *EmbodimentDiagnosisReport        `json:"embodiment_diagnosis,omitempty"`
	InevitabilityMap         *InevitabilityMapReport           `json:"inevitability_map,omitempty"`
	Chapters                 []ChapterQualityReport            `json:"chapters"`
	Recommendations          []QualityRecommendation           `json:"recommendations"`
	Summary                  string                            `json:"summary"`
	QualityContractSummary   *QualityContractSummary           `json:"quality_contract_summary,omitempty"`
	PromisePlanSummary       *PromisePlanSummary               `json:"promise_plan_summary,omitempty"`
}

type LanguageChapterSignals struct {
	SentencePressure float64 `json:"sentence_pressure"`
	RhythmControl    float64 `json:"rhythm_control"`
	ParagraphBreath  float64 `json:"paragraph_breath"`
	VoiceStability   float64 `json:"voice_stability"`
	LanguageFatigue  float64 `json:"language_fatigue"`
	// Analysis overlay (nil when no LLM available — deterministic-only mode)
	Analysis *LanguageAnalysisOverlay `json:"analysis,omitempty"`
	// Source indicates how the language score was computed: "statistical" or "statistical+analysis"
	Source string `json:"source"`
}

type NovelQualitySummary struct {
	OverallScore           float64 `json:"overall_score"`
	ValidatorPassRate      float64 `json:"validator_pass_rate"`
	WeightedValidatorScore float64 `json:"weighted_validator_score"`
	KeyDetailCoverage      float64 `json:"key_detail_coverage"`
	TargetWordRatio        float64 `json:"target_word_ratio"`
	QualityGateStatus      string  `json:"quality_gate_status"`
	InputHash              string  `json:"input_hash"`
}

type ChapterQualityReport struct {
	Version                string                   `json:"version"`
	Chapter                int                      `json:"chapter"`
	Title                  string                   `json:"title"`
	Volume                 string                   `json:"volume"`
	WordCount              int                      `json:"word_count"`
	TargetWords            int                      `json:"target_words"`
	TargetWordRatio        float64                  `json:"target_word_ratio"`
	RuneCount              int                      `json:"rune_count"`
	KeyDetailCoverage      float64                  `json:"key_detail_coverage"`
	KeyDetailsCovered      int                      `json:"key_details_covered"`
	KeyDetailsTotal        int                      `json:"key_details_total"`
	ValidatorPassRate      float64                  `json:"validator_pass_rate"`
	WeightedValidatorScore float64                  `json:"weighted_validator_score"`
	QualityGatePassed      bool                     `json:"quality_gate_passed"`
	ClosureScore           float64                  `json:"closure_score"`
	ProseClosureScore      float64                  `json:"prose_closure_score"`
	StalledThreadCount     int                      `json:"stalled_thread_count"`
	WarningsCount          int                      `json:"warnings_count"`
	ValidatorResults       []ValidatorQualityMetric `json:"validator_results"`
	Score                  float64                  `json:"score"`
}

type ValidatorQualityMetric struct {
	Name     string                 `json:"name"`
	Passed   bool                   `json:"passed"`
	Score    float64                `json:"score"`
	Weight   float64                `json:"weight"`
	Severity string                 `json:"severity"`
	Message  string                 `json:"message"`
	Details  map[string]interface{} `json:"details,omitempty"`
}

type ValidatorFailureCluster struct {
	Validator string   `json:"validator"`
	Key       string   `json:"key"`
	Message   string   `json:"message"`
	Severity  string   `json:"severity"`
	Count     int      `json:"count"`
	Chapters  []int    `json:"chapters"`
	Examples  []string `json:"examples,omitempty"`
}

type QualityRecommendation struct {
	Priority string `json:"priority"`
	Category string `json:"category"`
	Chapter  int    `json:"chapter,omitempty"`
	Title    string `json:"title,omitempty"`
	Message  string `json:"message"`
}

type FinalAuditIssueCounts struct {
	UnresolvedForeshadowing int `json:"unresolved_foreshadowing"`
	UnresolvedThreads       int `json:"unresolved_threads"`
	OrphanedObjects         int `json:"orphaned_objects"`
	CognitiveClosureGaps    int `json:"cognitive_closure_gaps"`
	NeverRevealFactLeaks    int `json:"never_reveal_fact_leaks"`
	KeyDetailCoverageGaps   int `json:"key_detail_coverage_gaps"`
	MetaBeliefDrift         int `json:"meta_belief_drift"`
	DramaticIronyGaps       int `json:"dramatic_irony_gaps"`
	BlockingClosureFindings int `json:"blocking_closure_findings"`
	WorldEngineCritical     int `json:"world_engine_critical"`
	WorldEngineWarning      int `json:"world_engine_warning"`

	// Prose-visible closure (v0.5.1-P1-2)
	VisibilityGaps        int `json:"visibility_gaps"`
	BookkeepingOnlyIssues int `json:"bookkeeping_only_issues"`

	ForeshadowingDetails     []ForeshadowingGap       `json:"foreshadowing_details,omitempty"`
	ThreadDetails            []PlotThreadGap          `json:"thread_details,omitempty"`
	ObjectDetails            []ObjectGap              `json:"object_details,omitempty"`
	CognitiveClosureDetails  []CognitiveClosureGap    `json:"cognitive_closure_details,omitempty"`
	NeverRevealLeakDetails   []NeverRevealFactLeak    `json:"never_reveal_leak_details,omitempty"`
	KeyDetailCoverageDetails []KeyDetailCoverageGap   `json:"key_detail_coverage_details,omitempty"`
	MetaBeliefDetails        []MetaBeliefGap          `json:"meta_belief_details,omitempty"`
	DramaticIronyDetails     []DramaticIronyGap       `json:"dramatic_irony_details,omitempty"`
	ClosureFindingDetails    []adapter.ClosureFinding `json:"closure_finding_details,omitempty"`
	VisibilityGapDetails     []string                 `json:"visibility_gap_details,omitempty"`
}

type QualityCharts struct {
	ChapterScoreTrend        []ChapterScorePoint      `json:"chapter_score_trend"`
	ChapterComponentBars     []ChapterComponentPoint  `json:"chapter_component_bars"`
	ValidatorHeatmap         []ValidatorHeatmapCell   `json:"validator_heatmap"`
	FinalAuditIssueBars      []IssueCountPoint        `json:"final_audit_issue_bars"`
	WorldEngineHealthRadar   []NamedScorePoint        `json:"world_engine_health_radar,omitempty"`
	KeyDetailCoverageTrend   []ChapterCoveragePoint   `json:"key_detail_coverage_trend"`
	ClosureTimeline          []ChapterClosurePoint    `json:"closure_timeline"`
	EmotionCurve             []EmotionCurvePoint      `json:"emotion_curve,omitempty"`
	RelationshipTension      []ChapterScorePoint      `json:"relationship_tension_curve,omitempty"`
	AudienceAlignmentBars    []AudienceAlignmentPoint `json:"audience_alignment_bars,omitempty"`
	RelationshipStageCurve   []RelationshipStagePoint `json:"relationship_stage_curve,omitempty"`
	RelationshipArcTension   []ChapterScorePoint      `json:"relationship_arc_tension_curve,omitempty"`
	RelationshipPayoff       []ChapterScorePoint      `json:"relationship_payoff_curve,omitempty"`
	StyleSensoryDensity      []ChapterScorePoint      `json:"style_sensory_density_curve,omitempty"`
	StyleSummaryTone         []ChapterScorePoint      `json:"style_summary_tone_curve,omitempty"`
	StyleRepetitionRisk      []ChapterScorePoint      `json:"style_repetition_risk_curve,omitempty"`
	MotifCoverageMatrix      []MotifCoverageCell      `json:"motif_coverage_matrix,omitempty"`
	MotifArcCurve            []MotifArcPoint          `json:"motif_arc_curve,omitempty"`
	ActCurve                 []StructuralActPoint     `json:"act_curve,omitempty"`
	StructureStageCurve      []StructuralStagePoint   `json:"structure_stage_curve,omitempty"`
	CharacterChangeCurve     []CharacterGrowthPoint   `json:"character_change_curve,omitempty"`
	ForeshadowPayoffTimeline []ForeshadowPayoffPoint  `json:"foreshadow_payoff_timeline,omitempty"`
	EventDensityCurve        []ChapterScorePoint      `json:"event_density_curve,omitempty"`
	EmotionalDensityCurve    []ChapterScorePoint      `json:"emotional_density_curve,omitempty"`
	DialogueRatioCurve       []ChapterScorePoint      `json:"dialogue_ratio_curve,omitempty"`
	RevisionWorkload         []RevisionCategoryRank   `json:"revision_workload,omitempty"`
}

type ChapterScorePoint struct {
	Chapter int     `json:"chapter"`
	Title   string  `json:"title"`
	Score   float64 `json:"score"`
}

type ChapterComponentPoint struct {
	Chapter        int     `json:"chapter"`
	ValidatorScore float64 `json:"validator_score"`
	WordScore      float64 `json:"word_score"`
	KeyDetailScore float64 `json:"key_detail_score"`
	ClosureScore   float64 `json:"closure_score"`
}

type ValidatorHeatmapCell struct {
	Chapter   int     `json:"chapter"`
	Validator string  `json:"validator"`
	Passed    bool    `json:"passed"`
	Score     float64 `json:"score"`
	Severity  string  `json:"severity"`
}

type IssueCountPoint struct {
	IssueType string `json:"issue_type"`
	Count     int    `json:"count"`
}

type NamedScorePoint struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

type ChapterCoveragePoint struct {
	Chapter int     `json:"chapter"`
	Covered int     `json:"covered"`
	Total   int     `json:"total"`
	Ratio   float64 `json:"ratio"`
}

type ChapterClosurePoint struct {
	Chapter           int     `json:"chapter"`
	ClosureScore      float64 `json:"closure_score"`
	ProseClosureScore float64 `json:"prose_closure_score"`
	StalledThread     int     `json:"stalled_thread_count"`
}

type QualityMetricLayers struct {
	WhiteBox QualityLayerMetrics `json:"white_box"`
	BlackBox QualityLayerMetrics `json:"black_box"`
}

type QualityLayerMetrics struct {
	Score   float64            `json:"score"`
	Signals map[string]float64 `json:"signals"`
}

type WorldEngineQualityMetrics struct {
	HealthOverallScore       float64 `json:"health_overall_score"`
	NarrativeRhythmScore     float64 `json:"narrative_rhythm_score"`
	CausalIntegrityScore     float64 `json:"causal_integrity_score"`
	EpistemicBoundaryScore   float64 `json:"epistemic_boundary_score"`
	NPCLifecycleScore        float64 `json:"npc_lifecycle_score"`
	MemoryHealthScore        float64 `json:"memory_health_score"`
	CausalDensityScore       float64 `json:"causal_density_score"`
	HealthWarningCount       int     `json:"health_warning_count"`
	HealthCriticalCount      int     `json:"health_critical_count"`
	HealthHighCount          int     `json:"health_high_count"`
	GranularityFindingsCount int     `json:"granularity_findings_count"`
	GranularityCriticalCount int     `json:"granularity_critical_count"`
	GranularityWarningCount  int     `json:"granularity_warning_count"`
	DensityWorldRatio        float64 `json:"density_world_ratio,omitempty"`
	DensityPayoffRate        float64 `json:"density_payoff_rate,omitempty"`
}

func (r NovelQualityReport) JSON() []byte {
	data, _ := json.MarshalIndent(r, "", "  ")
	return data
}

func (r NovelQualityReport) SummaryView() NovelQualitySummary {
	return NovelQualitySummary{
		OverallScore:           r.OverallScore,
		ValidatorPassRate:      r.ValidatorPassRate,
		WeightedValidatorScore: r.WeightedValidatorScore,
		KeyDetailCoverage:      r.KeyDetailCoverage,
		TargetWordRatio:        r.TargetWordRatio,
		QualityGateStatus:      r.QualityGateStatus,
		InputHash:              r.InputHash,
	}
}

func (p *Plugin) EvaluateChapterQuality(ctx context.Context, chapterNum int, text string, closure ChapterClosureReport) ChapterQualityReport {
	defs := p.qualityChapterDefs()
	report := ChapterQualityReport{Version: novelQualityVersion, Chapter: chapterNum, QualityGatePassed: closure.QualityGatePassed}
	if chapterNum > 0 && chapterNum <= len(defs) {
		ch := defs[chapterNum-1]
		report.Title = ch.Title
		report.Volume = ch.Volume
		report.TargetWords = ch.WordTarget
		report.KeyDetailsTotal = len(ch.KeyDetails)
		report.KeyDetailsCovered = countCoveredDetails(text, ch.KeyDetails)
	}
	if report.Title == "" {
		report.Title = fmt.Sprintf("第%d章", chapterNum)
	}
	report.WordCount = len(wordSplit(text))
	report.RuneCount = utf8.RuneCountInString(text)
	if report.TargetWords > 0 {
		report.TargetWordRatio = round4(float64(report.WordCount) / float64(report.TargetWords))
	} else {
		report.TargetWordRatio = 1
	}
	if report.KeyDetailsTotal > 0 {
		report.KeyDetailCoverage = round4(float64(report.KeyDetailsCovered) / float64(report.KeyDetailsTotal))
	} else {
		report.KeyDetailCoverage = 1
	}
	report.ClosureScore = round4(closure.ClosureScore)
	if report.ClosureScore == 0 && closure.ChapterNumber == 0 {
		report.ClosureScore = 1
	}

	// Use prose closure score from closure report (v0.5.1-P1-2)
	// Falls back to closure cues or 1 for edge cases.
	if closure.ProseClosureScore > 0 {
		report.ProseClosureScore = closure.ProseClosureScore
	} else if len(closure.ProseClosureCues) > 0 {
		var cueSum float64
		for _, conf := range closure.ProseClosureCues {
			cueSum += conf
		}
		report.ProseClosureScore = round4(cueSum / float64(len(closure.ProseClosureCues)))
	}
	if report.ProseClosureScore == 0 && closure.ChapterNumber == 0 {
		report.ProseClosureScore = 1
	}

	report.StalledThreadCount = len(closure.PlotThreadsStalled)
	report.WarningsCount = len(closure.Warnings)
	report.ValidatorResults = p.evaluateValidatorsIsolated(ctx, chapterNum, text)
	report.ValidatorPassRate, report.WeightedValidatorScore = summarizeValidatorMetrics(report.ValidatorResults)
	report.Score = round2(chapterQualityScore(report))
	return report
}

func (p *Plugin) LoadChaptersForQuality(chapters []string) {
	p.chapters = append([]string(nil), chapters...)
	p.wordCount = 0
	for _, chapter := range p.chapters {
		p.wordCount += len(wordSplit(chapter))
	}
}

func (p *Plugin) EvaluateLoadedNovelQuality(ctx context.Context) NovelQualityReport {
	report, _ := p.runFinalAudit()
	return p.EvaluateNovelQuality(ctx, report)
}

func (p *Plugin) EvaluateNovelQuality(ctx context.Context, report *FinalAuditReport) NovelQualityReport {
	chapters := make([]ChapterQualityReport, 0, len(p.chapters))
	var totalWords, targetWords int
	var scoreSum, validatorPassSum, validatorScoreSum, keyCoverageSum, closureSum, proseClosureSum float64
	for i, text := range p.chapters {
		chapterNum := i + 1
		closure := p.generateChapterClosure(ctx, chapterNum, true)
		chapterReport := p.EvaluateChapterQuality(ctx, chapterNum, text, closure)
		chapters = append(chapters, chapterReport)
		totalWords += chapterReport.WordCount
		targetWords += chapterReport.TargetWords
		scoreSum += chapterReport.Score
		validatorPassSum += chapterReport.ValidatorPassRate
		validatorScoreSum += chapterReport.WeightedValidatorScore
		keyCoverageSum += chapterReport.KeyDetailCoverage
		closureSum += chapterReport.ClosureScore
		proseClosureSum += chapterReport.ProseClosureScore
	}

	qualityReport := NovelQualityReport{
		Version:               novelQualityVersion,
		Deterministic:         true,
		ChapterCount:          len(chapters),
		TotalWords:            totalWords,
		TargetWords:           targetWords,
		FinalAuditIssueCounts: countFinalAuditIssues(report),
		FinalAuditPassed:      report != nil && report.Passed,
		WorldEngineMetrics:    extractWorldEngineQualityMetrics(report),
		Chapters:              chapters,
	}
	if targetWords > 0 {
		qualityReport.TargetWordRatio = round4(float64(totalWords) / float64(targetWords))
	} else {
		qualityReport.TargetWordRatio = 1
	}
	if len(chapters) > 0 {
		qualityReport.ValidatorPassRate = round4(validatorPassSum / float64(len(chapters)))
		qualityReport.WeightedValidatorScore = round2(validatorScoreSum / float64(len(chapters)))
		qualityReport.KeyDetailCoverage = round4(keyCoverageSum / float64(len(chapters)))
		qualityReport.ClosureScoreAvg = round4(closureSum / float64(len(chapters)))
		qualityReport.ProseClosureScoreAvg = round4(proseClosureSum / float64(len(chapters)))
	}
	qualityReport.AffectiveQuality = p.EvaluateAudienceAffectiveQuality(chapters)
	qualityReport.RelationshipArc = p.EvaluateRelationshipArcReview()
	qualityReport.StyleConsistency = p.EvaluateStyleConsistencyReview(ctx)
	qualityReport.LanguageLayerBreakdown = buildLanguageLayerBreakdown(qualityReport.StyleConsistency)
	qualityReport.MotifContinuity = p.EvaluateMotifContinuityReview()
	qualityReport.StructuralReview = p.EvaluateStructuralReview(chapters)
	qualityReport.CharacterArc = p.EvaluateCharacterArcReview()
	qualityReport.ForeshadowPayoff = p.EvaluateForeshadowPayoffReview(report)
	qualityReport.PacingReview = p.EvaluatePacingReview(chapters)
	qualityReport.AestheticSummary, qualityReport.AestheticRevisionTasks = p.runAestheticReview()
	// Compute language layer signal from StyleConsistency.OverallScore
	// and fold it into the overall score with 0.1 weight.
	languageScore := 0.0
	if qualityReport.StyleConsistency != nil {
		languageScore = qualityReport.StyleConsistency.OverallScore
	}
	// Generate reader panel signals (P3, OD-4/OD-5).
	// Primary path: LLM reader panel with deterministic fallback.
	// Secondary fallback: deterministic reader panel.
	// Tertiary fallback: NormalizeReaderPanelReview(nil) on panic.
	readerSignals := func() (s ReaderSignalSummary) {
		defer func() {
			if r := recover(); r != nil {
				s = NormalizeReaderPanelReview(nil)
			}
		}()

		// Primary: LLM reader panel (if the LLM backend supports system prompts).
		// RunReaderPanelLLM with ReaderPanelModeDeterministicFallback handles
		// LLM failure internally by falling back to buildDeterministicReaderPanelReview.
		if llm, ok := p.llm.(APILLMWithSystemPrompt); ok {
			review, err := RunReaderPanelLLM(ctx, llm, p.qualityChapterDefs(), p.chapters, ReaderPanelModeDeterministicFallback)
			if err == nil && review != nil {
				return NormalizeReaderPanelReview(review)
			}
		}

		// Fallback: deterministic reader panel enriched with style consistency reports
		// when available. This produces substantially richer findings than the bare
		// prose-only fallback in reader_panel_llm.go.
		if qualityReport.StyleConsistency != nil {
			panel := NewDeterministicReaderPanel(qualityReport.StyleConsistency)
			review := buildDeterministicReviewFromPanel(panel, p.qualityChapterDefs(), p.chapters)
			return NormalizeReaderPanelReview(review)
		}
		review := buildDeterministicReaderPanelReview(p.qualityChapterDefs(), p.chapters, nil)
		return NormalizeReaderPanelReview(review)
	}()
	qualityReport.ReaderSignals = &readerSignals
	// Build reader hit map from existing signals (v0.7 读者命中).
	qualityReport.ReaderHitMap = BuildReaderHitMap(qualityReport, p.qualityChapterDefs(), p.chapters, qualityReport.StyleConsistency)
	// Build embodiment diagnosis from style signals (v0.8 语言体感).
	qualityReport.EmbodimentDiagnosis = BuildEmbodimentDiagnosis(p.qualityChapterDefs(), p.chapters, qualityReport.StyleConsistency)
	// Build inevitability map from chapter definitions (v0.9 不可避免性).
	qualityReport.InevitabilityMap = BuildInevitabilityMap(p.qualityChapterDefs(), qualityReport.ReaderHitMap)
	readerScore := readerSignalsToScore(readerSignals)
	aestheticScore := 0.0
	if qualityReport.AestheticSummary != nil {
		aestheticScore = qualityReport.AestheticSummary.AestheticScore
	}
	arcScore := 0.0
	if qualityReport.CharacterArc != nil {
		arcScore = qualityReport.CharacterArc.OverallScore
	}
	structureScore := 0.0
	if qualityReport.StructuralReview != nil {
		structureScore = qualityReport.StructuralReview.OverallScore
	}
	payoffScore := 0.0
	if qualityReport.ForeshadowPayoff != nil {
		payoffScore = qualityReport.ForeshadowPayoff.OverallScore
	}
	qualityReport.OverallScore = round2(novelQualityScore(qualityReport, scoreSum, languageScore, readerScore, aestheticScore, arcScore, structureScore, payoffScore))

	// Truncate report-level tasks to top N; full tasks live only in the artifact bundle.
	const defaultAestheticTopN = 20
	if len(qualityReport.AestheticRevisionTasks) > defaultAestheticTopN {
		qualityReport.AestheticRevisionTasks = qualityReport.AestheticRevisionTasks[:defaultAestheticTopN]
	}

	// Persist P5 aesthetic artifacts (non-blocking to evaluation flow).
	if p.aestheticArtifactBundle != nil {
		bundle := p.aestheticArtifactBundle
		p.aestheticArtifactBundle = nil
		if err := p.storeAestheticArtifacts(ctx, p.lastTaskID, bundle); err != nil {
			_ = err
		}
	}
	qualityReport.ValidatorFailureClusters = buildValidatorFailureClusters(chapters)
	qualityReport.QualityGateStatus, qualityReport.BlockingReasons, qualityReport.WarningReasons = evaluateSoftQualityGateWithP3(qualityReport, p.p3Gate)
	qualityReport.ReleaseReadiness = BuildReleaseReadinessReview(qualityReport)
	qualityReport.Recommendations = buildQualityRecommendations(qualityReport)
	qualityReport.RevisionPlan = BuildRevisionPlan(qualityReport)
	qualityReport.RevisionRepairQueue = BuildRevisionRepairQueue(qualityReport)
	qualityReport.BaselineDiff = BuildRevisionBaselineDiff(qualityReport)
	qualityReport.RevisionLoop = BuildRevisionLoopArtifact(qualityReport)
	qualityReport.TopRiskPackages = p.PluginBuildTopRiskRevisionPackages(qualityReport)
	qualityReport.ChapterRepairBriefs = p.BuildChapterRepairBriefs(qualityReport, 5)
	qualityReport.WeakChapterRepairOrder = BuildWeakChapterRepairOrder(qualityReport)
	qualityReport.RevisionPromptBundles = p.PluginBuildRevisionPromptBundles(qualityReport)
	qualityReport.SoftGateTargets = BuildSoftGateTargets(qualityReport)
	qualityReport.Recommendations = append(qualityReport.Recommendations, buildRevisionPlanRecommendations(qualityReport.RevisionPlan)...)
	qualityReport.Charts = buildQualityCharts(qualityReport)
	qualityReport.MetricLayers = buildQualityMetricLayers(qualityReport)
	qualityReport.InputHash = p.qualityInputHash(report, chapters)
	// Populate quality contract summary from validator results
	if p.qualityContract != nil {
		var allResults []quality.ValidationOutput
		for _, ch := range chapters {
			for _, vm := range ch.ValidatorResults {
				allResults = append(allResults, quality.ValidationOutput{
					Passed:  vm.Passed,
					Message: vm.Message,
					Details: vm.Details,
				})
			}
		}
		qualityReport.QualityContractSummary = p.BuildQualityContractSummary(allResults)
	}
	// Populate promise plan summary (non-blocking reporting only)
	if p.promisePlan != nil {
		qualityReport.PromisePlanSummary = p.BuildPromisePlanSummary()
	}
	qualityReport.Summary = fmt.Sprintf("Novel quality: %.1f/100 across %d chapters, validator pass %.0f%%, affective %.1f, stage %s, final audit issues %d",
		qualityReport.OverallScore, qualityReport.ChapterCount, qualityReport.ValidatorPassRate*100, qualityReport.AffectiveQuality.OverallScore, qualityReport.ReleaseReadiness.Stage, qualityReport.FinalAuditIssueCounts.total())
	return qualityReport
}

func buildLanguageLayerBreakdown(review *StyleConsistencyReview) map[string]LanguageChapterSignals {
	breakdown := make(map[string]LanguageChapterSignals)
	if review == nil {
		return breakdown
	}
	for _, chapter := range review.ChapterReports {
		signals := LanguageChapterSignals{
			SentencePressure: chapter.SentencePressure,
			RhythmControl:    chapter.RhythmControl,
			ParagraphBreath:  chapter.ParagraphBreath,
			VoiceStability:   chapter.VoiceStability,
			LanguageFatigue:  chapter.LanguageFatigue,
			Analysis:         chapter.Analysis,
			Source:           "statistical",
		}
		if chapter.Analysis != nil {
			signals.Source = "statistical+analysis"
		}
		breakdown[fmt.Sprintf("ch%d", chapter.Chapter)] = signals
	}
	return breakdown
}

func (p *Plugin) evaluateValidatorsIsolated(ctx context.Context, chapterNum int, text string) []ValidatorQualityMetric {
	evaluator := *p
	evaluator.chapterNum = chapterNum
	evaluator.chapterText = text
	evaluator.keyDetailTracker = NewCrossChapterKeyDetailTracker()
	if chapterNum > 0 && chapterNum <= len(p.chapters) {
		evaluator.chapters = append([]string(nil), p.chapters[:chapterNum]...)
	} else {
		evaluator.chapters = append([]string(nil), p.chapters...)
	}
	evaluator.segmentTexts = append([]string(nil), p.segmentTexts...)

	validators := evaluator.buildValidators()
	metrics := make([]ValidatorQualityMetric, 0, len(validators))
	input := quality.ValidationInput{State: fmt.Sprintf("ch%02d", chapterNum)}
	for _, validator := range validators {
		metric := func() (metric ValidatorQualityMetric) {
			defer func() {
				if recovered := recover(); recovered != nil {
					metric = ValidatorQualityMetric{
						Name:     validator.Name(),
						Passed:   false,
						Score:    0,
						Weight:   1,
						Severity: quality.Error.String(),
						Message:  fmt.Sprintf("validator panic: %v", recovered),
					}
				}
			}()
			out, err := validator.Validate(ctx, input)
			if err != nil {
				return ValidatorQualityMetric{
					Name:     validator.Name(),
					Passed:   false,
					Score:    0,
					Weight:   1,
					Severity: quality.Error.String(),
					Message:  err.Error(),
				}
			}
			return validatorMetric(validator.Name(), out)
		}()
		metrics = append(metrics, metric)
	}
	sort.Slice(metrics, func(i, j int) bool { return metrics[i].Name < metrics[j].Name })
	return metrics
}

func validatorMetric(name string, out quality.ValidationOutput) ValidatorQualityMetric {
	weight := out.Weight
	if weight <= 0 {
		weight = 1
	}
	return ValidatorQualityMetric{
		Name:     name,
		Passed:   out.Passed,
		Score:    round2(out.Score),
		Weight:   weight,
		Severity: out.Severity.String(),
		Message:  out.Message,
		Details:  normalizeDetails(out.Details),
	}
}

func buildValidatorFailureClusters(chapters []ChapterQualityReport) []ValidatorFailureCluster {
	clustersByKey := make(map[string]*ValidatorFailureCluster)
	for _, chapter := range chapters {
		for _, metric := range chapter.ValidatorResults {
			if metric.Passed {
				continue
			}
			failureKey, example := validatorFailureKey(metric)
			clusterKey := metric.Name + "|" + failureKey
			cluster := clustersByKey[clusterKey]
			if cluster == nil {
				cluster = &ValidatorFailureCluster{
					Validator: metric.Name,
					Key:       failureKey,
					Message:   metric.Message,
					Severity:  metric.Severity,
				}
				clustersByKey[clusterKey] = cluster
			}
			cluster.Count++
			if !containsChapterInt(cluster.Chapters, chapter.Chapter) {
				cluster.Chapters = append(cluster.Chapters, chapter.Chapter)
			}
			if example != "" && !containsString(cluster.Examples, example) && len(cluster.Examples) < 3 {
				cluster.Examples = append(cluster.Examples, example)
			}
			if severityRank(metric.Severity) > severityRank(cluster.Severity) {
				cluster.Severity = metric.Severity
			}
		}
	}

	clusters := make([]ValidatorFailureCluster, 0, len(clustersByKey))
	for _, cluster := range clustersByKey {
		sort.Ints(cluster.Chapters)
		clusters = append(clusters, *cluster)
	}
	sort.Slice(clusters, func(i, j int) bool {
		if clusters[i].Count != clusters[j].Count {
			return clusters[i].Count > clusters[j].Count
		}
		if clusters[i].Validator != clusters[j].Validator {
			return clusters[i].Validator < clusters[j].Validator
		}
		return clusters[i].Key < clusters[j].Key
	})
	return clusters
}

func validatorFailureKey(metric ValidatorQualityMetric) (string, string) {
	if issues, ok := stringSliceDetail(metric.Details["issues"]); ok && len(issues) > 0 {
		return normalizeValidatorFailureText(issues[0]), issues[0]
	}
	if metric.Message != "" {
		return normalizeValidatorFailureText(metric.Message), metric.Message
	}
	return "failed", ""
}

func stringSliceDetail(value interface{}) ([]string, bool) {
	switch typed := value.(type) {
	case []string:
		return typed, true
	case []interface{}:
		items := make([]string, 0, len(typed))
		for _, item := range typed {
			items = append(items, fmt.Sprint(item))
		}
		return items, true
	default:
		return nil, false
	}
}

func normalizeValidatorFailureText(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	var b strings.Builder
	lastSpace := false
	inNumber := false
	for _, r := range text {
		if r >= '0' && r <= '9' {
			if !inNumber {
				b.WriteRune('#')
				inNumber = true
			}
			lastSpace = false
			continue
		}
		inNumber = false
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !lastSpace {
				b.WriteRune(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

func severityRank(severity string) int {
	switch strings.ToLower(severity) {
	case "error", "critical":
		return 3
	case "warn", "warning":
		return 2
	case "info":
		return 1
	default:
		return 0
	}
}

func containsChapterInt(items []int, target int) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func summarizeValidatorMetrics(metrics []ValidatorQualityMetric) (float64, float64) {
	if len(metrics) == 0 {
		return 1, 100
	}
	passed := 0
	var weighted, totalWeight float64
	for _, metric := range metrics {
		if metric.Passed {
			passed++
		}
		weight := metric.Weight
		if weight <= 0 {
			weight = 1
		}
		weighted += metric.Score * weight
		totalWeight += weight
	}
	if totalWeight == 0 {
		return round4(float64(passed) / float64(len(metrics))), 100
	}
	return round4(float64(passed) / float64(len(metrics))), round2(weighted / totalWeight)
}

func chapterQualityScore(report ChapterQualityReport) float64 {
	wordScore := math.Min(report.TargetWordRatio, 1) * 100
	keyScore := report.KeyDetailCoverage * 100
	closureScore := report.ClosureScore * 100
	return report.WeightedValidatorScore*0.4 + wordScore*0.2 + keyScore*0.2 + closureScore*0.2
}

func novelQualityScore(report NovelQualityReport, chapterScoreSum float64, languageScore float64, readerScore float64, aestheticScore float64, arcScore float64, structureScore float64, payoffScore float64) float64 {
	avgChapter := 100.0
	if report.ChapterCount > 0 {
		avgChapter = chapterScoreSum / float64(report.ChapterCount)
	}
	finalAuditScore := math.Max(0, 100-float64(report.FinalAuditIssueCounts.total())*5)
	if report.WorldEngineMetrics == nil || report.WorldEngineMetrics.HealthOverallScore == 0 {
		return avgChapter*0.20 + finalAuditScore*0.15 + report.WeightedValidatorScore*0.15 + languageScore*0.1 + readerScore*0.10 + aestheticScore*0.10 + arcScore*0.07 + structureScore*0.07 + payoffScore*0.06
	}
	return avgChapter*0.05 + report.WeightedValidatorScore*0.15 + finalAuditScore*0.15 + report.WorldEngineMetrics.HealthOverallScore*100*0.15 + languageScore*0.1 + readerScore*0.10 + aestheticScore*0.10 + arcScore*0.07 + structureScore*0.07 + payoffScore*0.06
}

func buildQualityCharts(report NovelQualityReport) QualityCharts {
	charts := QualityCharts{
		ChapterScoreTrend:      make([]ChapterScorePoint, 0, len(report.Chapters)),
		ChapterComponentBars:   make([]ChapterComponentPoint, 0, len(report.Chapters)),
		ValidatorHeatmap:       make([]ValidatorHeatmapCell, 0),
		KeyDetailCoverageTrend: make([]ChapterCoveragePoint, 0, len(report.Chapters)),
		ClosureTimeline:        make([]ChapterClosurePoint, 0, len(report.Chapters)),
	}
	for _, chapter := range report.Chapters {
		charts.ChapterScoreTrend = append(charts.ChapterScoreTrend, ChapterScorePoint{
			Chapter: chapter.Chapter,
			Title:   chapter.Title,
			Score:   chapter.Score,
		})
		charts.ChapterComponentBars = append(charts.ChapterComponentBars, ChapterComponentPoint{
			Chapter:        chapter.Chapter,
			ValidatorScore: chapter.WeightedValidatorScore,
			WordScore:      round2(math.Min(chapter.TargetWordRatio, 1) * 100),
			KeyDetailScore: round2(chapter.KeyDetailCoverage * 100),
			ClosureScore:   round2(chapter.ClosureScore * 100),
		})
		charts.KeyDetailCoverageTrend = append(charts.KeyDetailCoverageTrend, ChapterCoveragePoint{
			Chapter: chapter.Chapter,
			Covered: chapter.KeyDetailsCovered,
			Total:   chapter.KeyDetailsTotal,
			Ratio:   chapter.KeyDetailCoverage,
		})
		charts.ClosureTimeline = append(charts.ClosureTimeline, ChapterClosurePoint{
			Chapter:           chapter.Chapter,
			ClosureScore:      chapter.ClosureScore,
			ProseClosureScore: chapter.ProseClosureScore,
			StalledThread:     chapter.StalledThreadCount,
		})
		for _, metric := range chapter.ValidatorResults {
			charts.ValidatorHeatmap = append(charts.ValidatorHeatmap, ValidatorHeatmapCell{
				Chapter:   chapter.Chapter,
				Validator: metric.Name,
				Passed:    metric.Passed,
				Score:     metric.Score,
				Severity:  metric.Severity,
			})
		}
	}
	charts.FinalAuditIssueBars = buildIssueCountPoints(report.FinalAuditIssueCounts)
	charts.WorldEngineHealthRadar = buildWorldEngineHealthRadar(report.WorldEngineMetrics)
	if report.AffectiveQuality != nil {
		charts.EmotionCurve = report.AffectiveQuality.EmotionCurve
		charts.RelationshipTension = report.AffectiveQuality.RelationshipTensionCurve
		charts.AudienceAlignmentBars = report.AffectiveQuality.AudienceAlignmentBars
	}
	if report.RelationshipArc != nil {
		charts.RelationshipStageCurve = report.RelationshipArc.StageCurve
		charts.RelationshipArcTension = report.RelationshipArc.TensionCurve
		charts.RelationshipPayoff = report.RelationshipArc.PayoffCurve
	}
	if report.StyleConsistency != nil {
		charts.StyleSensoryDensity = report.StyleConsistency.SensoryDensityCurve
		charts.StyleSummaryTone = report.StyleConsistency.SummaryToneCurve
		charts.StyleRepetitionRisk = report.StyleConsistency.RepetitionRiskCurve
	}
	if report.MotifContinuity != nil {
		charts.MotifCoverageMatrix = report.MotifContinuity.CoverageMatrix
		charts.MotifArcCurve = report.MotifContinuity.MotifArcCurve
	}
	if report.StructuralReview != nil {
		charts.ActCurve = report.StructuralReview.ActCurve
		charts.StructureStageCurve = report.StructuralReview.StageCurve
	}
	if report.CharacterArc != nil {
		charts.CharacterChangeCurve = report.CharacterArc.CharacterChangeCurve
	}
	if report.ForeshadowPayoff != nil {
		charts.ForeshadowPayoffTimeline = report.ForeshadowPayoff.Timeline
	}
	if report.PacingReview != nil {
		charts.EventDensityCurve = report.PacingReview.EventDensityCurve
		charts.EmotionalDensityCurve = report.PacingReview.EmotionalDensityCurve
		charts.DialogueRatioCurve = report.PacingReview.DialogueRatioCurve
	}
	if report.RevisionPlan != nil {
		charts.RevisionWorkload = report.RevisionPlan.CategoryPriorities
	}
	return charts
}

func evaluateSoftQualityGate(report NovelQualityReport) (string, []string, []string) {
	return evaluateSoftQualityGateWithP3(report, P3GateConfig{})
}

func evaluateSoftQualityGateWithP3(report NovelQualityReport, p3 P3GateConfig) (string, []string, []string) {
	blocking := make([]string, 0)
	warnings := make([]string, 0)
	if report.ChapterCount == 0 {
		blocking = append(blocking, "no chapters were evaluated")
	}
	if report.TargetWords > 0 && report.TargetWordRatio < 0.4 {
		blocking = append(blocking, fmt.Sprintf("total length is %.1f%% of target, below 40%% soft gate", report.TargetWordRatio*100))
	} else if report.TargetWords > 0 && report.TargetWordRatio < 0.7 {
		warnings = append(warnings, fmt.Sprintf("total length is %.1f%% of target, below 70%% recommended minimum", report.TargetWordRatio*100))
	}
	if report.ClosureScoreAvg < 0.4 {
		blocking = append(blocking, fmt.Sprintf("average closure score is %.1f%%, below 40%% soft gate", report.ClosureScoreAvg*100))
	} else if report.ClosureScoreAvg < 0.7 {
		warnings = append(warnings, fmt.Sprintf("average closure score is %.1f%%, below 70%% recommended minimum", report.ClosureScoreAvg*100))
	}
	if report.ValidatorPassRate < 0.5 {
		blocking = append(blocking, fmt.Sprintf("validator pass rate is %.1f%%, below 50%% soft gate", report.ValidatorPassRate*100))
	} else if report.ValidatorPassRate < 0.8 {
		warnings = append(warnings, fmt.Sprintf("validator pass rate is %.1f%%, below 80%% recommended minimum", report.ValidatorPassRate*100))
	}
	if report.FinalAuditIssueCounts.WorldEngineCritical > 0 {
		blocking = append(blocking, fmt.Sprintf("world engine critical issue count is %d", report.FinalAuditIssueCounts.WorldEngineCritical))
	}
	if !report.FinalAuditPassed {
		warnings = append(warnings, fmt.Sprintf("final audit not passed: %d unresolved issue(s) prevent full pass", report.FinalAuditIssueCounts.total()))
	} else if report.FinalAuditIssueCounts.total() > 0 {
		warnings = append(warnings, fmt.Sprintf("final audit passed but has %d open issue(s) (bookkeeping/warning only, non-blocking)", report.FinalAuditIssueCounts.total()))
	}
	if report.AffectiveQuality != nil {
		if report.AffectiveQuality.ReaderRetentionRisk == "high" {
			warnings = append(warnings, "audience reader retention risk is high")
		}
		if report.AffectiveQuality.EmotionalPayoffRisk == "high" {
			warnings = append(warnings, "emotional payoff risk is high")
		}
	}
	if report.RelationshipArc != nil && report.RelationshipArc.ArcRisk == "high" {
		warnings = append(warnings, "primary relationship arc risk is high")
	}
	if report.StyleConsistency != nil && report.StyleConsistency.StyleRisk == "high" {
		warnings = append(warnings, "style consistency risk is high")
	}
	if report.MotifContinuity != nil && report.MotifContinuity.MotifRisk == "high" {
		warnings = append(warnings, "motif continuity risk is high")
	}
	if report.StructuralReview != nil && report.StructuralReview.StructuralRisk == "high" {
		warnings = append(warnings, "structural review risk is high")
	}
	if report.CharacterArc != nil && report.CharacterArc.CharacterArcRisk == "high" {
		warnings = append(warnings, "character arc risk is high")
	}
	if report.ForeshadowPayoff != nil && report.ForeshadowPayoff.PayoffRisk == "high" {
		warnings = append(warnings, "foreshadow payoff risk is high")
	}
	if report.PacingReview != nil && report.PacingReview.PacingRisk == "high" {
		warnings = append(warnings, "pacing risk is high")
	}
	if p3.EnableReaderGate && report.ReaderSignals != nil {
		threshold := normalizeReaderRiskThreshold(p3.ReaderRiskThreshold)
		if readerRiskAtLeast(report.ReaderSignals.ReaderRisk, threshold) {
			blocking = append(blocking, fmt.Sprintf("reader panel risk is %s, at or above %s threshold", report.ReaderSignals.ReaderRisk, threshold))
		}
		if p3.MaxReaderDebt > 0 && report.ReaderSignals.ReaderDebt > p3.MaxReaderDebt {
			blocking = append(blocking, fmt.Sprintf("reader panel debt is %d, above max %d", report.ReaderSignals.ReaderDebt, p3.MaxReaderDebt))
		}
	}
	for _, chapter := range report.Chapters {
		if chapter.RuneCount == 0 {
			blocking = append(blocking, fmt.Sprintf("ch%02d is empty", chapter.Chapter))
		}
		for _, metric := range chapter.ValidatorResults {
			if strings.Contains(strings.ToLower(metric.Message), "validator panic") {
				blocking = append(blocking, fmt.Sprintf("ch%02d validator %s panicked", chapter.Chapter, metric.Name))
			}
		}
	}
	if len(blocking) > 0 {
		return "fail", blocking, warnings
	}
	if len(warnings) > 0 {
		return "warn", blocking, warnings
	}
	return "pass", blocking, warnings
}

func buildQualityRecommendations(report NovelQualityReport) []QualityRecommendation {
	recommendations := make([]QualityRecommendation, 0)
	if report.TargetWords > 0 && report.TargetWordRatio < 0.7 {
		recommendations = append(recommendations, QualityRecommendation{
			Priority: "high",
			Category: "length",
			Message:  fmt.Sprintf("Expand draft length from %.1f%% to at least 70%% of the planned word target before judging prose-level polish.", report.TargetWordRatio*100),
		})
	}
	if report.ClosureScoreAvg < 0.7 {
		recommendations = append(recommendations, QualityRecommendation{
			Priority: "high",
			Category: "closure",
			Message:  fmt.Sprintf("Repair unresolved chapter closure signals; current average closure is %.1f%%.", report.ClosureScoreAvg*100),
		})
	}
	if !report.FinalAuditPassed {
		recommendations = append(recommendations, QualityRecommendation{
			Priority: "high",
			Category: "final_audit",
			Message:  fmt.Sprintf("Resolve final audit findings before release; current blocking issue count is %d.", report.FinalAuditIssueCounts.total()),
		})
	} else if report.FinalAuditIssueCounts.total() > 0 {
		recommendations = append(recommendations, QualityRecommendation{
			Priority: "medium",
			Category: "final_audit",
			Message:  fmt.Sprintf("Final audit passed but %d non-blocking issue(s) remain (bookkeeping/warning only).", report.FinalAuditIssueCounts.total()),
		})
	}
	if report.ValidatorPassRate < 0.8 {
		recommendations = append(recommendations, QualityRecommendation{
			Priority: "medium",
			Category: "validators",
			Message:  fmt.Sprintf("Review recurring validator failures; pass rate is %.1f%%.", report.ValidatorPassRate*100),
		})
	}
	if report.KeyDetailCoverage < 0.9 {
		recommendations = append(recommendations, QualityRecommendation{
			Priority: "medium",
			Category: "key_details",
			Message:  fmt.Sprintf("Backfill missing key details; current coverage is %.1f%%.", report.KeyDetailCoverage*100),
		})
	}
	if report.AffectiveQuality != nil {
		recommendations = append(recommendations, buildAffectiveRecommendations(report.AffectiveQuality)...)
	}
	if report.RelationshipArc != nil {
		recommendations = append(recommendations, buildRelationshipRecommendations(report.RelationshipArc)...)
	}
	if report.StyleConsistency != nil {
		recommendations = append(recommendations, buildStyleRecommendations(report.StyleConsistency)...)
	}
	if report.MotifContinuity != nil {
		recommendations = append(recommendations, buildMotifRecommendations(report.MotifContinuity)...)
	}
	if report.StructuralReview != nil {
		recommendations = append(recommendations, buildStructuralRecommendations(report.StructuralReview)...)
	}
	if report.CharacterArc != nil {
		recommendations = append(recommendations, buildCharacterArcRecommendations(report.CharacterArc)...)
	}
	if report.ForeshadowPayoff != nil {
		recommendations = append(recommendations, buildForeshadowPayoffRecommendations(report.ForeshadowPayoff)...)
	}
	if report.PacingReview != nil {
		recommendations = append(recommendations, buildPacingRecommendations(report.PacingReview)...)
	}
	if report.ReleaseReadiness != nil {
		recommendations = append(recommendations, buildReleaseReadinessRecommendations(report.ReleaseReadiness)...)
	}

	weak := append([]ChapterQualityReport(nil), report.Chapters...)
	sort.Slice(weak, func(i, j int) bool { return weak[i].Score < weak[j].Score })
	for _, chapter := range firstNWeakChapters(weak, 3) {
		if chapter.Score >= 70 {
			continue
		}
		priority := "medium"
		if chapter.Score < 60 {
			priority = "high"
		}
		recommendations = append(recommendations, QualityRecommendation{
			Priority: priority,
			Category: "chapter",
			Chapter:  chapter.Chapter,
			Title:    chapter.Title,
			Message:  fmt.Sprintf("Revise ch%02d %s: score %.1f, words %.1f%%, closure %.1f%%.", chapter.Chapter, chapter.Title, chapter.Score, chapter.TargetWordRatio*100, chapter.ClosureScore*100),
		})
	}
	return recommendations
}

func firstNWeakChapters(chapters []ChapterQualityReport, n int) []ChapterQualityReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func buildQualityMetricLayers(report NovelQualityReport) QualityMetricLayers {
	whiteBoxSignals := map[string]float64{
		"validator_weighted_score": report.WeightedValidatorScore,
		"validator_pass_rate":      round2(report.ValidatorPassRate * 100),
		"key_detail_coverage":      round2(report.KeyDetailCoverage * 100),
		"closure_score_avg":        round2(report.ClosureScoreAvg * 100),
		"final_audit_issue_score":  round2(math.Max(0, 100-float64(report.FinalAuditIssueCounts.total())*5)),
	}
	if report.WorldEngineMetrics != nil && report.WorldEngineMetrics.HealthOverallScore > 0 {
		whiteBoxSignals["world_engine_health"] = round2(report.WorldEngineMetrics.HealthOverallScore * 100)
	}
	if report.StructuralReview != nil {
		whiteBoxSignals["structural_review_score"] = report.StructuralReview.OverallScore
	}
	if report.ForeshadowPayoff != nil {
		whiteBoxSignals["foreshadow_payoff_score"] = report.ForeshadowPayoff.OverallScore
	}
	if report.RevisionPlan != nil {
		whiteBoxSignals["revision_plan_clearance_score"] = revisionPlanClearanceScore(report.RevisionPlan)
	}
	blackBoxSignals := map[string]float64{
		"target_word_ratio":            round2(math.Min(report.TargetWordRatio, 1) * 100),
		"length_completion_score":      round2(math.Min(report.TargetWordRatio, 1) * 100),
		"chapter_length_balance_score": chapterLengthBalanceScore(report.Chapters),
		"text_presence_score":          textPresenceScore(report.Chapters),
	}
	if report.AffectiveQuality != nil {
		blackBoxSignals["affective_overall_score"] = report.AffectiveQuality.OverallScore
		blackBoxSignals["affective_alignment_score"] = averageAudienceAlignment(report.AffectiveQuality.AudienceAlignmentBars)
	}
	if report.RelationshipArc != nil {
		blackBoxSignals["relationship_arc_score"] = report.RelationshipArc.OverallScore
	}
	if report.StyleConsistency != nil {
		blackBoxSignals["style_consistency_score"] = report.StyleConsistency.OverallScore
	}
	if report.MotifContinuity != nil {
		blackBoxSignals["motif_continuity_score"] = report.MotifContinuity.OverallScore
	}
	if report.CharacterArc != nil {
		blackBoxSignals["character_arc_score"] = report.CharacterArc.OverallScore
	}
	if report.ForeshadowPayoff != nil {
		blackBoxSignals["emotional_payoff_score"] = report.ForeshadowPayoff.EmotionalPayoffScore
	}
	if report.PacingReview != nil {
		blackBoxSignals["pacing_score"] = report.PacingReview.OverallScore
	}
	return QualityMetricLayers{
		WhiteBox: QualityLayerMetrics{Score: averageSignalScore(whiteBoxSignals), Signals: whiteBoxSignals},
		BlackBox: QualityLayerMetrics{Score: averageSignalScore(blackBoxSignals), Signals: blackBoxSignals},
	}
}

func buildIssueCountPoints(counts FinalAuditIssueCounts) []IssueCountPoint {
	return []IssueCountPoint{
		{IssueType: "unresolved_foreshadowing", Count: counts.UnresolvedForeshadowing},
		{IssueType: "unresolved_threads", Count: counts.UnresolvedThreads},
		{IssueType: "orphaned_objects", Count: counts.OrphanedObjects},
		{IssueType: "cognitive_closure_gaps", Count: counts.CognitiveClosureGaps},
		{IssueType: "never_reveal_fact_leaks", Count: counts.NeverRevealFactLeaks},
		{IssueType: "key_detail_coverage_gaps", Count: counts.KeyDetailCoverageGaps},
		{IssueType: "meta_belief_drift", Count: counts.MetaBeliefDrift},
		{IssueType: "dramatic_irony_gaps", Count: counts.DramaticIronyGaps},
		{IssueType: "blocking_closure_findings", Count: counts.BlockingClosureFindings},
		{IssueType: "world_engine_critical", Count: counts.WorldEngineCritical},
		{IssueType: "world_engine_warning", Count: counts.WorldEngineWarning},
		{IssueType: "visibility_gaps", Count: counts.VisibilityGaps},
		{IssueType: "bookkeeping_only_issues", Count: counts.BookkeepingOnlyIssues},
	}
}

func buildWorldEngineHealthRadar(metrics *WorldEngineQualityMetrics) []NamedScorePoint {
	if metrics == nil {
		return nil
	}
	return []NamedScorePoint{
		{Name: "overall", Score: round2(metrics.HealthOverallScore * 100)},
		{Name: "narrative_rhythm", Score: round2(metrics.NarrativeRhythmScore * 100)},
		{Name: "causal_integrity", Score: round2(metrics.CausalIntegrityScore * 100)},
		{Name: "epistemic_boundary", Score: round2(metrics.EpistemicBoundaryScore * 100)},
		{Name: "npc_lifecycle", Score: round2(metrics.NPCLifecycleScore * 100)},
		{Name: "memory_health", Score: round2(metrics.MemoryHealthScore * 100)},
		{Name: "causal_density", Score: round2(metrics.CausalDensityScore * 100)},
	}
}

func chapterLengthBalanceScore(chapters []ChapterQualityReport) float64 {
	if len(chapters) == 0 {
		return 100
	}
	var totalRatio float64
	count := 0
	for _, chapter := range chapters {
		if chapter.TargetWords <= 0 {
			continue
		}
		totalRatio += math.Min(chapter.TargetWordRatio, 1)
		count++
	}
	if count == 0 {
		return 100
	}
	avg := totalRatio / float64(count)
	var variance float64
	for _, chapter := range chapters {
		if chapter.TargetWords <= 0 {
			continue
		}
		delta := math.Min(chapter.TargetWordRatio, 1) - avg
		variance += delta * delta
	}
	stddev := math.Sqrt(variance / float64(count))
	return round2(math.Max(0, 100-stddev*100))
}

func textPresenceScore(chapters []ChapterQualityReport) float64 {
	if len(chapters) == 0 {
		return 100
	}
	present := 0
	for _, chapter := range chapters {
		if chapter.RuneCount > 0 {
			present++
		}
	}
	return round2(float64(present) / float64(len(chapters)) * 100)
}

func averageSignalScore(signals map[string]float64) float64 {
	if len(signals) == 0 {
		return 100
	}
	var total float64
	for _, score := range signals {
		total += score
	}
	return round2(total / float64(len(signals)))
}

func countFinalAuditIssues(report *FinalAuditReport) FinalAuditIssueCounts {
	if report == nil {
		return FinalAuditIssueCounts{}
	}
	counts := FinalAuditIssueCounts{
		UnresolvedForeshadowing: len(report.UnresolvedForeshadowing),
		UnresolvedThreads:       len(report.UnresolvedThreads),
		OrphanedObjects:         len(report.OrphanedObjects),
		CognitiveClosureGaps:    len(report.CognitiveClosureGaps),
		NeverRevealFactLeaks:    len(report.NeverRevealFactLeaks),
		KeyDetailCoverageGaps:   len(report.KeyDetailCoverageGaps),
		MetaBeliefDrift:         len(report.MetaBeliefDrift),
		DramaticIronyGaps:       len(report.DramaticIronyGaps),
		BlockingClosureFindings: countBlockingNovelClosureFindings(report.NovelClosureFindings),

		// Prose-visible closure (v0.5.1-P1-2)
		VisibilityGaps:        len(report.VisibilityGaps),
		BookkeepingOnlyIssues: report.BookkeepingOnlyIssues,

		ForeshadowingDetails:     append([]ForeshadowingGap(nil), report.UnresolvedForeshadowing...),
		ThreadDetails:            append([]PlotThreadGap(nil), report.UnresolvedThreads...),
		ObjectDetails:            append([]ObjectGap(nil), report.OrphanedObjects...),
		CognitiveClosureDetails:  append([]CognitiveClosureGap(nil), report.CognitiveClosureGaps...),
		NeverRevealLeakDetails:   append([]NeverRevealFactLeak(nil), report.NeverRevealFactLeaks...),
		KeyDetailCoverageDetails: append([]KeyDetailCoverageGap(nil), report.KeyDetailCoverageGaps...),
		MetaBeliefDetails:        append([]MetaBeliefGap(nil), report.MetaBeliefDrift...),
		DramaticIronyDetails:     append([]DramaticIronyGap(nil), report.DramaticIronyGaps...),
		ClosureFindingDetails:    blockingNovelClosureFindings(report.NovelClosureFindings),
		VisibilityGapDetails:     append([]string(nil), report.VisibilityGaps...),
	}
	if metrics := extractWorldEngineQualityMetrics(report); metrics != nil {
		counts.WorldEngineCritical = metrics.HealthCriticalCount + metrics.GranularityCriticalCount
		counts.WorldEngineWarning = metrics.HealthWarningCount + metrics.GranularityWarningCount
	}
	return counts
}

func blockingNovelClosureFindings(findings []adapter.ClosureFinding) []adapter.ClosureFinding {
	blocking := make([]adapter.ClosureFinding, 0, len(findings))
	for _, finding := range findings {
		if novelClosureFindingBlocks(finding) {
			blocking = append(blocking, finding)
		}
	}
	return blocking
}

func (c FinalAuditIssueCounts) total() int {
	return c.UnresolvedForeshadowing + c.UnresolvedThreads + c.OrphanedObjects + c.CognitiveClosureGaps +
		c.NeverRevealFactLeaks + c.KeyDetailCoverageGaps + c.MetaBeliefDrift + c.DramaticIronyGaps +
		c.BlockingClosureFindings + c.WorldEngineCritical
	// BookkeepingOnlyIssues and WorldEngineWarning are excluded:
	// - BookkeepingOnlyIssues are already excluded from Passed (visibility-gap
	//   warnings, not blocking). Including them in total() created a mismatch
	//   between the displayed count and the pass/fail decision.
	// - WorldEngineWarning covers GranularityFindings (missing_event / missing_trace
	//   / insufficient_cause) which are technical diagnostics, not reader-visible
	//   prose closure issues.
}

func extractWorldEngineQualityMetrics(report *FinalAuditReport) *WorldEngineQualityMetrics {
	if report == nil {
		return nil
	}
	metrics := &WorldEngineQualityMetrics{
		GranularityFindingsCount: len(report.GranularityFindings),
	}
	metrics.GranularityWarningCount = len(report.GranularityFindings)
	if len(report.WorldEngineHealthReport) > 0 {
		extractHealthMetrics(report.WorldEngineHealthReport, metrics)
	}
	if metrics.HealthOverallScore == 0 && metrics.GranularityFindingsCount == 0 && metrics.HealthWarningCount == 0 && metrics.HealthCriticalCount == 0 {
		return nil
	}
	return metrics
}

func extractHealthMetrics(raw json.RawMessage, metrics *WorldEngineQualityMetrics) {
	var payload map[string]interface{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return
	}
	healthIndex := firstMap(payload, "health_index", "world_health_index", "index")
	if nested := firstMap(payload, "health_report", "report"); len(nested) > 0 {
		if len(healthIndex) == 0 {
			healthIndex = firstMap(nested, "health_index", "world_health_index", "index")
		}
		mergeWarningCounts(nested, metrics)
	}
	metrics.HealthOverallScore = firstFloat(healthIndex, "overall", "overall_score", "score")
	metrics.NarrativeRhythmScore = firstFloat(healthIndex, "narrative_rhythm_score", "narrative_rhythm")
	metrics.CausalIntegrityScore = firstFloat(healthIndex, "causal_integrity_score", "causal_integrity")
	metrics.EpistemicBoundaryScore = firstFloat(healthIndex, "epistemic_boundary_score", "epistemic_boundary")
	metrics.NPCLifecycleScore = firstFloat(healthIndex, "npc_lifecycle_score", "npc_lifecycle")
	metrics.MemoryHealthScore = firstFloat(healthIndex, "memory_health_score", "memory_health")
	metrics.CausalDensityScore = firstFloat(healthIndex, "causal_density_score", "causal_density")
	mergeWarningCounts(payload, metrics)
}

func mergeWarningCounts(payload map[string]interface{}, metrics *WorldEngineQualityMetrics) {
	metrics.HealthWarningCount += int(firstFloat(payload, "warning_count", "warnings_count"))
	metrics.HealthCriticalCount += int(firstFloat(payload, "critical_count", "criticals_count"))
	metrics.HealthHighCount += int(firstFloat(payload, "high_count", "high_severity_count"))
	warnings, _ := payload["warnings"].([]interface{})
	for _, item := range warnings {
		warning, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		severity := strings.ToLower(fmt.Sprint(warning["severity"]))
		switch severity {
		case "critical", "error":
			metrics.HealthCriticalCount++
		case "high":
			metrics.HealthHighCount++
		case "warning", "warn":
			metrics.HealthWarningCount++
		}
	}
}

func (p *Plugin) qualityInputHash(report *FinalAuditReport, chapters []ChapterQualityReport) string {
	payload := struct {
		Version  string                     `json:"version"`
		Defs     []ChapterDef               `json:"defs"`
		Texts    []string                   `json:"texts"`
		Audit    *FinalAuditIssueCounts     `json:"audit,omitempty"`
		WE       *WorldEngineQualityMetrics `json:"we,omitempty"`
		Chapters []ChapterQualityReport     `json:"chapters"`
	}{
		Version:  novelQualityVersion,
		Defs:     p.qualityChapterDefs(),
		Texts:    append([]string(nil), p.chapters...),
		Chapters: chapters,
	}
	if report != nil {
		counts := countFinalAuditIssues(report)
		payload.Audit = &counts
		payload.WE = extractWorldEngineQualityMetrics(report)
	}
	data, _ := json.Marshal(payload)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (p *Plugin) qualityChapterDefs() []ChapterDef {
	return p.chapterDefsOrFallback()
}

func normalizeDetails(details map[string]interface{}) map[string]interface{} {
	if len(details) == 0 {
		return nil
	}
	data, err := json.Marshal(details)
	if err != nil {
		return map[string]interface{}{"unserializable": true}
	}
	var normalized map[string]interface{}
	if err := json.Unmarshal(data, &normalized); err != nil {
		return map[string]interface{}{"unserializable": true}
	}
	return normalized
}

func firstMap(payload map[string]interface{}, keys ...string) map[string]interface{} {
	for _, key := range keys {
		if value, ok := payload[key].(map[string]interface{}); ok {
			return value
		}
	}
	return nil
}

func firstFloat(payload map[string]interface{}, keys ...string) float64 {
	for _, key := range keys {
		switch value := payload[key].(type) {
		case float64:
			return value
		case int:
			return float64(value)
		case json.Number:
			f, _ := value.Float64()
			return f
		}
	}
	return 0
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
