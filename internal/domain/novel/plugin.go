package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/domain/novel/adapter"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/knowledge"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/quality"
	"os"
)

const PluginID = "example.novel-writer"

const (
	DefaultBatchCount       = 100
	DefaultWordsPerBatch    = 10000
	DefaultTotalWords       = DefaultBatchCount * DefaultWordsPerBatch
	DefaultMaxReDriveRounds = 2
)

// Legacy aliases for backward compatibility.
const (
	BatchCount    = DefaultBatchCount
	WordsPerBatch = DefaultWordsPerBatch
	TotalWords    = DefaultTotalWords
)

// NovelRuntime is the interface the plugin needs from the IntegratedRuntime.
type NovelRuntime interface {
	RegisterEnterHook(state string, hook fsm.Hook) error
	RegisterExitHook(state string, hook fsm.Hook) error
	RegisterTransitionHook(fromState, toState string, hook fsm.Hook) error
	RegisterValidator(v quality.Validator) error
	CreateArtifact(ctx context.Context, req artifact.CreateRequest) (artifact.Artifact, error)
	ListArtifactsForTask(ctx context.Context, taskID string) ([]artifact.Artifact, error)
	GetArtifactByID(ctx context.Context, id string) (artifact.Artifact, error)
	CreateKnowledgeSnapshot(ctx context.Context, taskID string, writes []knowledge.Write) (*knowledge.Version, error)
	GetKnowledgeSnapshot(ctx context.Context, versionID string) (*knowledge.Snapshot, error)
	GetLatestKnowledgeVersion(ctx context.Context, taskID string) (*knowledge.Version, error)
	GetKnowledgeManager() *knowledge.Manager
}

// Config controls the novel plugin behavior.
type Config struct {
	BatchCount       int
	WordsPerBatch    int
	ChapterCount     int // number of chapters; when set, FSM uses ch01..chNN states
	FullChapterCount int // total compiled chapter count before any CLI truncation
	StartChapter int // 1-based start chapter (0 or 1 = start from ch01)
	Enhanced         bool
	LLM              LLM
	Chapters         []ChapterDef // chapter definitions for knowledge-aware generation

	// World Engine integration (optional)
	// When set, cognitive context is injected pre-generation and
	// underwater events are committed post-generation.
	WorldEngineDB      string // path to SQLite DB (empty = disabled)
	WorldEngineProject string // path to world-engine project root (for uv run python ...)

	// WorldEngineMode selects the WE integration strategy:
	//   "" (default) — V1/V2 adapter with Python CLI scripts, LLM-assisted
	//   "tick-lite"  — read-only query from pre-populated WorldTickEngine EventLog
	WorldEngineMode string

	// Quality gate thresholds (0 = use Odyssey built-in defaults)
	PreGateMinScore     float64
	PreGateMinPassRate  float64
	PostGateMinScore    float64
	PostGateMinPassRate float64

	// MaxReDriveRounds controls the maximum number of audit→rewrite→re-audit
	// cycles after the final audit. If still failing after these rounds,
	// remaining issues are logged and the pipeline completes. Default 2.
	MaxReDriveRounds int

	// WeTimeout is the timeout for individual World Engine Python CLI calls
	// (e.g. npc_timeline_cli.py, knowledge_context.py, world_snapshot.py).
	// Default 120s when not set. Increase if Python scripts take longer
	// due to large LLM calls.
	WeTimeout time.Duration

	// EnableSemanticCheck enables Tier 2 LLM-based semantic forbidden fact
	// detection. When false (default), only Tier 1 keyword matching runs.
	// When true, the LLM is consulted for semantic-level violations when
	// Tier 1 finds nothing. Experimental — low priority.
	EnableSemanticCheck bool

	// P3Gate controls optional reader-panel release gate integration.
	// Default zero value keeps EnableReaderGate=false for backward compatibility.
	P3Gate P3GateConfig

	// NovelDataDir is the path to setting-compiler output directory containing
	// chapters.json and character_seed.json. When set, these JSON files are
	// loaded at startup and override hardcoded AllChapters/seed functions.
	// Empty string = use hardcoded defaults.
	NovelDataDir string

	// ProseDir is the directory containing chapter .txt files for revision loop.
	// When set, the revision loop executes after the quality report is generated.
	ProseDir string

	// ProseStyle holds the loaded prose_style.json data (global_rules,
	// chapter_forbidden, character_voices). When nil, the plugin will
	// attempt to load from NovelDataDir at startup.
	ProseStyle *NovelProseStyle

	// QualityContract holds the loaded quality_contract.json data.
	// When nil, the plugin will attempt to load from NovelDataDir at startup.
	QualityContract *NovelQualityContract

	// PromisePlan holds the loaded promise_plan.json data (narrative promises and force arcs).
	// When nil, the plugin will attempt to load from NovelDataDir at startup.
	PromisePlan *NovelPromisePlan

	// StrictWorldTruth constrains canonical world truth to World Engine only.
	// When true, world fact snapshots must come exclusively from the World Engine;
	// Odyssey built-in fallbacks (charactersForChapter, openPlotThreadsForChapter,
	// objectsForChapter, openConsequencesForChapter, loadWorldSnapshots,
	// computeWorldRulesConstraints) are disabled. Failure to obtain a valid
	// WE snapshot blocks generation with a hard error.
	//
	// This flag only constrains canonical world truth. It does NOT affect:
	//   - PackSpec expression (chapter structure, POV, beat, word target, prose style)
	//   - QualityContract validation rules
	//   - Odyssey orchestration (hooks, validators, artifacts)
	StrictWorldTruth bool
}

// Plugin is the Odyssey novel writer plugin.
type Plugin struct {
	batchCount            int
	WordsPerBatch         int
	chapterCount          int
	requestedChapterCount int
	fullChapterCount      int
	startChapter          int
	enhanced              bool
	llm                   LLM
	chaptersDef           []ChapterDef

	// World Engine integration state
	worldEngineDB      string
	worldEngineProject string
	weTimeout          time.Duration // timeout for World Engine Python CLI calls
	weProvider         adapter.WorldEngineProvider

	// Legacy state
	chapters  []string
	wordCount int

	// Enhanced state: bridge between hooks and Execute
	prompt       string
	chapterText  string
	chapterNum   int
	knowledgeVer string
	rt           NovelRuntime

	// Pipeline gap fixes
	chapterSummaries     []string // summaries of previous chapters (up to last 3)
	underwaterEventDescs []string // recent underwater event descriptions

	// Chapter render package (assembled in EnterHook, consumed in Execute)
	renderPackage *ChapterRenderPackage

	// Retry tracking for quality gate failures
	retryCount int
	maxRetries int

	// Auto-re-drive rounds limit (from Config.MaxReDriveRounds, default 2)
	maxReDriveRounds int

	// novelDataDir is the path to setting-compiler output with chapters.json etc.
	novelDataDir string
	// novelSeedData holds loaded character_seed.json (replaces hardcoded seeder.go)
	novelSeedData *NovelSeedData
	// proseStyle holds loaded prose_style.json (global_rules, chapter_forbidden, character_voices)
	proseStyle *NovelProseStyle
	// qualityContract holds loaded quality_contract.json (quality rules for validation mapping)
	qualityContract *NovelQualityContract

	// promisePlan holds loaded promise_plan.json (narrative promises and force arcs)
	promisePlan *NovelPromisePlan

	// EnableSemanticCheck enables Tier 2 LLM-based semantic forbidden fact
	// detection (default false, experimental).
	enableSemanticCheck bool

	// P3 reader-panel gate config (default disabled for backward compatibility).
	p3Gate P3GateConfig

	// 品质门是否通过（由 executeEnhanced 设置，processChapterOutput 消费）
	qualityGatePassed bool
	// proseDir is the output directory for chapter files (read by revision loop)
	proseDir string

	// 上一次运行的任务 ID（供 ReDriveFlaggedChapters 使用）
	lastTaskID string

	// P5: aesthetic artifact bundle stashed by runAestheticReview, consumed by EvaluateNovelQuality.
	aestheticArtifactBundle *AestheticArtifactBundle

	// strictWorldTruth enables fail-closed World Engine world truth mode.
	strictWorldTruth bool

	// A3: 跨章 KeyDetails 追踪
	keyDetailTracker *CrossChapterKeyDetailTracker

	// A1: 分段生成文本（供 segmentContinuityValidator 使用）
	segmentTexts []string

	// P3: cached world_full_audit.py result (populated in runWEFinalAudit)
	lastFullAuditReport *struct {
		OK            bool   `json:"ok"`
		WorldID       string `json:"world_id"`
		Status        string `json:"status"`
		InputHash     string `json:"input_hash"`
		EventHeadHash string `json:"event_head_hash"`
		AuditReport   struct {
			WorldID               string                 `json:"world_id"`
			Status                string                 `json:"status"`
			HealthReport          json.RawMessage        `json:"health_report"`
			ChapterAudit          json.RawMessage        `json:"chapter_audit"`
			InterventionProposals []InterventionProposal `json:"intervention_proposals"`
			Suggestions           []AuditSuggestion      `json:"suggestions"`
			CriticalCount         int                    `json:"critical_count"`
			WarningCount          int                    `json:"warning_count"`
			InfoCount             int                    `json:"info_count"`
			InputHash             string                 `json:"input_hash"`
			EventHeadHash         string                 `json:"event_head_hash"`
		} `json:"audit_report"`
		// Legacy flat fields (from event_log_audit.py fallback)
		CognitiveGaps         []CognitiveClosureGap  `json:"cognitive_gaps"`
		NeverRevealLeaks      []NeverRevealFactLeak  `json:"never_reveal_leaks"`
		HealthReport          json.RawMessage        `json:"health_report"`
		InterventionProposals []InterventionProposal `json:"intervention_proposals"`
		GranularityFindings   []GranularityFinding   `json:"granularity_findings"`
		SelfHealSuggestions   []AuditSuggestion      `json:"self_heal_suggestions"`
	}

	// P1 bridge state (populated by P1 CLI calls in hooks)
	lastNPCDecision      *adapter.NPCDecisionResult
	lastFourthWallStatus *adapter.FourthWallStatus
	lastDensityReport    *adapter.DensityReport
	lastViewport         interface{} // was *ViewportResult (in world_engine_p1.go)
	lastProjection       *adapter.EntityProjectionResult
	lastGoalStatuses     []adapter.GoalStatus
	lastP1_5EvalResult   json.RawMessage
	lastAuditEntries     interface{} // was []AuditEntry (in world_engine_p1.go)
}

func NewPlugin() *Plugin {
	p := &Plugin{
		batchCount:       DefaultBatchCount,
		WordsPerBatch:    DefaultWordsPerBatch,
		llm:              NewMockLLM(),
		keyDetailTracker: NewCrossChapterKeyDetailTracker(),
	}
	plugins.Register(p)
	return p
}

func NewPluginWithConfig(cfg Config) *Plugin {
	if cfg.BatchCount <= 0 {
		cfg.BatchCount = DefaultBatchCount
	}
	if cfg.WordsPerBatch <= 0 {
		cfg.WordsPerBatch = DefaultWordsPerBatch
	}
	llm := cfg.LLM
	if llm == nil {
		llm = NewMockLLM()
	}
	p := &Plugin{
		batchCount:            cfg.BatchCount,
		WordsPerBatch:         cfg.WordsPerBatch,
		chapterCount:          cfg.ChapterCount,
		requestedChapterCount: cfg.ChapterCount,
		fullChapterCount:      cfg.FullChapterCount,
			startChapter:          cfg.StartChapter,
		enhanced:              cfg.Enhanced,
		llm:                   llm,
		chaptersDef:           cfg.Chapters,
		worldEngineDB:         cfg.WorldEngineDB,
		worldEngineProject:    cfg.WorldEngineProject,
		maxReDriveRounds:      cfg.MaxReDriveRounds,
		enableSemanticCheck:   cfg.EnableSemanticCheck,
		p3Gate:                cfg.P3Gate,
		novelDataDir:          cfg.NovelDataDir,
		proseDir:              cfg.ProseDir,
		keyDetailTracker:      NewCrossChapterKeyDetailTracker(),
		strictWorldTruth:      cfg.StrictWorldTruth,
	}
	// Resolve World Engine DB path to absolute for subprocess calls
	// that change working directory (quality gates, adapter CLIs).
	if p.worldEngineDB != "" && !strings.HasPrefix(p.worldEngineDB, "/") {
		if abs, err := filepath.Abs(p.worldEngineDB); err == nil {
			p.worldEngineDB = abs
		}
	}
	if p.maxReDriveRounds <= 0 {
		p.maxReDriveRounds = DefaultMaxReDriveRounds
	}
	if p.fullChapterCount <= 0 {
		p.fullChapterCount = len(cfg.Chapters)
	}
	if cfg.WeTimeout <= 0 {
		p.weTimeout = 120 * time.Second
	} else {
		p.weTimeout = cfg.WeTimeout
	}
	// Initialize World Engine adapter if configured
	if p.worldEngineDB != "" && p.worldEngineProject != "" {
		switch cfg.WorldEngineMode {
		case "tick-lite":
			compiledDir := p.novelDataDir
			if compiledDir == "" {
				compiledDir = filepath.Join(p.worldEngineProject, "fixtures", "world_seed_v2")
			}
			p.weProvider = adapter.NewTickLiteAdapter(
				p.worldEngineDB, p.worldEngineProject, compiledDir, p.weTimeout,
			)
			// Wire up optional paths for refined snapshot queries.
			if ada, ok := p.weProvider.(*adapter.TickLiteWorldEngineProvider); ok {
				pn := filepath.Join(p.novelDataDir, "packs", "novel")
				if ctr := filepath.Join(pn, "chapter_tick_ranges.json"); fileExists(ctr) {
					ada.ChapterTickRangesPath = ctr
				}
				if cal := filepath.Join(pn, "calendar_context.json"); fileExists(cal) {
					ada.CalendarFilePath = cal
				}
				if cc := filepath.Join(p.novelDataDir, "chapter_context"); dirExists(cc) {
					ada.ChapterContextDir = cc
				}
			}
		default:
			p.weProvider = adapter.NewWorldEngineAdapter(
				p.worldEngineDB, p.worldEngineProject, p.weTimeout, p.novelDataDir,
			)
		}
	} else {
		p.weProvider = &adapter.NoopWorldEngineProvider{}
	}
	// Load novel data from compiler output directory (if configured).
	// JSON chapters and character_seed override hardcoded defaults.
	if p.novelDataDir != "" {
		loadedChapters, seedData, err := LoadNovelData(p.novelDataDir)
		if err == nil {
			if p.fullChapterCount <= 0 {
				p.fullChapterCount = len(loadedChapters)
			}
			if len(loadedChapters) > 0 {
				if p.chapterCount > 0 && p.chapterCount < len(loadedChapters) {
					startIdx := 0
					if p.startChapter > 1 {
						startIdx = p.startChapter - 1
					}
					endIdx := startIdx + p.chapterCount
					if endIdx > len(loadedChapters) {
						endIdx = len(loadedChapters)
					}
					p.chaptersDef = loadedChapters[startIdx:endIdx]
					p.chapterCount = len(p.chaptersDef)
				} else {
					p.chaptersDef = loadedChapters
					p.chapterCount = len(loadedChapters)
				}
			}
			if seedData != nil {
				p.novelSeedData = seedData
			}
		} else {
			fmt.Fprintf(os.Stderr, "⚠ novel data dir %s: %v\n", p.novelDataDir, err)
		}
	}
	// Load prose_style.json from config or data directory.
	// Graceful degradation when file is missing.
	if p.proseStyle == nil {
		if ps := cfg.ProseStyle; ps != nil {
			p.proseStyle = ps
		} else if p.novelDataDir != "" {
			p.proseStyle = LoadProseStyle(p.novelDataDir)
		}
	}
	// Load quality_contract.json from config or data directory.
	// Graceful degradation when file is missing.
	if qc := cfg.QualityContract; qc != nil {
		p.qualityContract = qc
	} else if p.novelDataDir != "" {
		p.qualityContract = LoadQualityContract(p.novelDataDir)
	}
	// Load promise_plan.json from config or data directory.
	// Graceful degradation when file is missing.
	if pp := cfg.PromisePlan; pp != nil {
		p.promisePlan = pp
	} else if p.novelDataDir != "" {
		p.promisePlan = LoadPromisePlan(p.novelDataDir)
	}
	plugins.Register(p)
	return p
}

func (p *Plugin) Manifest() plugins.Manifest {
	desc := fmt.Sprintf("Simulates writing a %d-word novel in %d batches", p.WordsPerBatch*p.batchCount, p.batchCount)
	if p.enhanced {
		if p.chapterCount > 0 {
			desc = fmt.Sprintf("Writes a %d-chapter novel「病怏怏的中药味」with knowledge layer, quality gates, and AI generation", p.chapterCount)
		} else {
			desc = fmt.Sprintf("Writes a %d-chapter novel with knowledge layer, quality gates, and AI generation", p.batchCount)
		}
	}
	return plugins.Manifest{
		ID:          PluginID,
		Name:        "Novel Writer",
		Version:     "0.3.0",
		Description: desc,
	}
}

func (p *Plugin) Definition() fsm.Definition {
	count := p.chapterCount
	if count <= 0 {
		count = p.batchCount
	}
	useChapterNames := p.chapterCount > 0

	// Determine first chapter number
	start := 1
	if p.startChapter > 1 {
		start = p.startChapter
	}
	if len(p.chaptersDef) > 0 && p.chaptersDef[0].Number > 1 {
		start = p.chaptersDef[0].Number
		count = len(p.chaptersDef)
	}

	skipOutline := start > 1

	// Build states
	states := []string{}
	if !skipOutline {
		states = append(states, "outline")
	}
	lastState := start
	for i := start; i < start+count; i++ {
		lastState = i
		if useChapterNames {
			states = append(states, fmt.Sprintf("ch%02d", i))
		} else {
			states = append(states, fmt.Sprintf("batch_%04d", i))
		}
	}
	states = append(states, "completed")

	// Initial state
	initialState := stateName(start, useChapterNames)
	if !skipOutline {
		initialState = "outline"
	}

	// Build transitions
	transitions := []fsm.Transition{}
	if !skipOutline {
		transitions = append(transitions, fsm.Transition{
			From: "outline", To: stateName(start, useChapterNames), Trigger: "start_writing",
		})
	}
	for i := start; i < lastState; i++ {
		transitions = append(transitions, fsm.Transition{
			From: stateName(i, useChapterNames), To: stateName(i+1, useChapterNames), Trigger: "continue_writing",
		})
	}
	transitions = append(transitions, fsm.Transition{
		From: stateName(lastState, useChapterNames), To: "completed", Trigger: "finish",
	})

	return fsm.Definition{
		InitialState: initialState,
		States:       states,
		Transitions:  transitions,
		Version:      "0.3.0",
	}
}

func stateName(n int, chapterMode bool) string {
	if chapterMode {
		return fmt.Sprintf("ch%02d", n)
	}
	return fmt.Sprintf("batch_%04d", n)
}

func (p *Plugin) Execute(ctx context.Context, ec plugins.ExecutionContext) error {
	// Restore plugin internal state from durable task context before execution.
	// This ensures that after a checkpoint restore, the plugin picks up where
	// it left off rather than losing in-memory progress (chapters, wordCount, etc.).
	p.restoreStateFromContext(ec.TaskContext)

	if ec.State == "outline" {
		if !p.enhanced || len(p.chaptersDef) == 0 {
			time.Sleep(time.Duration(1+rand.Intn(3)) * time.Millisecond)
			return nil
		}
		return p.executeOutlinePreValidation(ctx, ec)
	}

	var err error
	if p.enhanced {
		err = p.executeEnhanced(ctx, ec)
	} else {
		err = p.executeLegacy(ctx, ec)
	}

	// Persist plugin internal state into durable task context after execution.
	// The runtime syncs ec.TaskContext back to Task.Context, and checkpoints
	// capture it via ContextSnapshot, making it survive crash/restart cycles.
	p.saveStateToContext(ec.TaskContext)

	return err
}

// executeOutlinePreValidation performs StoryContract pre-validation during the
// outline phase before any chapter generation begins. It audits every chapter
// definition for required fields (KeyDetails, POV, MustHitBeats, ForbiddenMoves)
// and stores a structured audit report as an artifact.
func (p *Plugin) executeOutlinePreValidation(ctx context.Context, ec plugins.ExecutionContext) error {
	type chapterAudit struct {
		Chapter int      `json:"chapter"`
		Title   string   `json:"title"`
		POV     string   `json:"pov"`
		Issues  []string `json:"issues"`
	}

	type storyContractAudit struct {
		Passed   bool           `json:"passed"`
		Summary  string         `json:"summary"`
		Chapters []chapterAudit `json:"chapters"`
	}

	var report storyContractAudit
	report.Passed = true
	var totalIssues int

	for i, ch := range p.chaptersDef {
		n := i + 1
		audit := chapterAudit{Chapter: n, Title: ch.Title, POV: ch.POV}
		contract := BuildStoryContract(ch)

		// Check 1: KeyDetails must be non-empty
		if len(ch.KeyDetails) == 0 {
			audit.Issues = append(audit.Issues, "KeyDetails is empty — chapter has no structural anchors")
		}

		// Check 2: POV character mapping must exist
		povIDs := p.povForChapter(n)
		if len(povIDs) == 0 {
			audit.Issues = append(audit.Issues, fmt.Sprintf("no POV character mapping for %q", ch.POV))
		}

		// Check 3: MustHitBeats must be defined
		if len(contract.MustHitBeats) == 0 {
			audit.Issues = append(audit.Issues, "MustHitBeats is empty — no required beats defined")
		}

		// Check 4: ForbiddenMoves must be defined
		if len(contract.ForbiddenMoves) == 0 {
			audit.Issues = append(audit.Issues, "ForbiddenMoves is empty — no constraints defined")
		}

		if len(audit.Issues) > 0 {
			report.Passed = false
			totalIssues += len(audit.Issues)
		}
		report.Chapters = append(report.Chapters, audit)
	}

	if report.Passed {
		report.Summary = fmt.Sprintf("StoryContract pre-validation passed: all %d chapters have complete framework definitions", len(p.chaptersDef))
	} else {
		report.Summary = fmt.Sprintf("StoryContract pre-validation FAILED: %d issues across chapters", totalIssues)
	}

	// Store audit report as artifact
	if p.rt != nil {
		reportJSON, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal story contract audit: %w", err)
		}
		if err := p.storeArtifact(ctx, ec.TaskID, "story_contract_audit.json", "audit/story_contract_audit.json", artifact.TypeDocument, map[string]interface{}{
			"passed":  report.Passed,
			"summary": report.Summary,
			"payload": string(reportJSON),
		}); err != nil {
			return fmt.Errorf("store story contract audit: %w", err)
		}
	}

	fmt.Printf("  📋 outline phase: StoryContract pre-validation — %s\n", report.Summary)
	if !report.Passed {
		for _, ch := range report.Chapters {
			if len(ch.Issues) > 0 {
				for _, issue := range ch.Issues {
					fmt.Printf("    · ch%02d %q: %s\n", ch.Chapter, ch.Title, issue)
				}
			}
		}
	}

	return nil
}

func (p *Plugin) executeLegacy(_ context.Context, ec plugins.ExecutionContext) error {
	batchWords := p.WordsPerBatch
	time.Sleep(time.Duration(1+rand.Intn(5)) * time.Millisecond)

	chapter := generateChapter(len(p.chapters)+1, batchWords)
	p.chapters = append(p.chapters, chapter)
	p.wordCount += batchWords

	if ec.Input["fail_at"] == ec.State {
		return fmt.Errorf("novel plugin failed at state %s (word count: %d)", ec.State, p.wordCount)
	}
	return nil
}

func (p *Plugin) executeEnhanced(ctx context.Context, ec plugins.ExecutionContext) error {
	n := parseChapterNum(ec.State)

	// ── 获取 prompt（在 EnterHook 中已组装 ChapterRenderPackage）──
	var basePrompt string
	if p.renderPackage != nil {
		basePrompt = p.renderPackage.Prompt()
	} else if p.strictWorldTruth {
		return fmt.Errorf("strict_world_truth: missing_render_package — renderPackage is nil at chapter %d (enter hook must assemble WE snapshot before execute)", n)
	} else {
		// 恢复场景 fallback：renderPackage 未组装时从 chaptersDef 构建
		summaries := p.buildSummariesString()
		basePrompt = p.buildPromptForChapter(n, summaries)
	}

	// ── 注入水下世界的认知上下文 ──
	cognitiveCtx := p.weProvider.QueryCognitiveContext(ctx, p.povForChapter(n), n)
	if cognitiveCtx != "" {
		basePrompt += "\n\n=== 认知约束（角色知道/不知道的边界）===\n" + cognitiveCtx
	}

	// ── 分段生成逻辑：仅在非Mock LLM时生效 ──
	wordTarget := 0
	if p.renderPackage != nil {
		wordTarget = p.renderPackage.Contract.WordTarget
	} else if n > 0 && n <= len(p.chaptersDef) {
		wordTarget = p.chaptersDef[n-1].WordTarget
	}
	if wordTarget <= 0 {
		wordTarget = p.WordsPerBatch
	}

	_, isMock := p.llm.(*MockLLM)
	segments := 1
	if !isMock {
		segments = SegmentCount(wordTarget)
	}
	wordsPerSeg := WordsPerSegment(wordTarget, segments)

	if segments > 1 {
		fmt.Printf("  📦 ch%02d: 分段生成 — %d字目标，拆为%d段\n", n, wordTarget, segments)
	}

	// OD-02: Inject previous chapter text for style/tone continuity.
	// Populate APILLM.PreviousChapters with text from chapters N-2 and N-1.
	p.injectPreviousChaptersIntoLLM(n)

	// ── LLM 生成正文 + 品质门重试 ──
	maxAttempts := 1 + p.maxRetries // 1 initial + retries
	if maxAttempts < 1 {
		maxAttempts = 1
	}

	var text string
	var err error
	var gatePassed bool
	var lastFailedCount int // P2: track for warn on exhaustion
	var validators []quality.Validator
	var bestSafeText string
	var bestSafeSegmentTexts []string
	var lastValidationResults []quality.ValidationOutput

	if segments == 1 {
		// 单段生成（原始路径）
		p.segmentTexts = nil // reset for current chapter
		currentPrompt := basePrompt
		for attempt := 0; attempt < maxAttempts; attempt++ {
			text, err = p.llm.Generate(ctx, currentPrompt)
			if err != nil {
				return fmt.Errorf("llm generate at %s: %w", ec.State, err)
			}

			p.chapterText = text
			p.chapterNum = n

			// 每轮均运行校验器（Critical/Blocker 将被 fail-closed 拦截）

			// ── 品质门自检：运行所有已注册的校验器 ──
			var validationResults []quality.ValidationOutput

			validators = p.buildValidators()

			for _, v := range validators {
				result, err := v.Validate(ctx, quality.ValidationInput{})
				if err == nil {
					validationResults = append(validationResults, result)
				}
			}
			lastValidationResults = validationResults
			if !hasCriticalOrBlocker(validationResults) {
				bestSafeText = text
				bestSafeSegmentTexts = nil
			}

			allPassed := true
			for _, r := range validationResults {
				if !r.Passed && isBlockingSeverity(r.Severity) {
					allPassed = false
					break
				}
			}
			if allPassed {
				gatePassed = true
				break
			}

			// P2: 生成修正指令并注入到下一轮 prompt（只最近一轮，不累积历史）
			lastFailedCount = countFailedResults(validationResults)
			fbPkg := BuildFeedbackPackageWithPromisePlan(validationResults, text, n, p.promisePlan)
			if fbPkg != nil {
				// Inject feedback into render package for the next prompt build
				if p.renderPackage != nil {
					p.renderPackage.FeedbackPrompt = fbPkg.RewritePrompt
				}
				currentPrompt = basePrompt + fbPkg.RewritePrompt
				// P2: 局部重试时附加上下文段落摘要
				if fbPkg.TargetSegment != "" {
					currentPrompt += "\n\n" + fbPkg.TargetSegment
				}
				fmt.Printf("  🔄 ch%02d: quality gate failed (attempt %d/%d), types=%v, retrying with rewrite guidance\n",
					n, attempt+1, maxAttempts, fbPkg.ViolationTypes)
			}
		}
		// P2: retries exhausted — warn, don't silently discard
		if !gatePassed {
			fmt.Printf("  🔴 ch%02d: maxRetries (%d) exhausted, %d validators failed\n", n, p.maxRetries, lastFailedCount)
			if hasCriticalOrBlocker(lastValidationResults) {
				writeBlockerDiagnostics(ec.TaskContext, n, lastValidationResults, bestSafeText)
				logBlockerResults(n, lastValidationResults)
				if bestSafeText != "" {
					text = bestSafeText
					p.chapterText = text
					p.segmentTexts = bestSafeSegmentTexts
					fmt.Printf("  ↩ ch%02d: falling back to last non-blocking draft after blocker regression\n", n)
				} else {
					return fmt.Errorf("ch%02d: fail-closed: blocker violation", n)
				}
			}
			fmt.Printf("  ⚠ ch%02d: max retries exhausted, accepting as-is (no blocker)\n", n)
		}
	} else {
		// 分段生成：逐段调用 LLM 后合并
		var sb strings.Builder
		p.segmentTexts = nil         // reset for current chapter
		var prevSegmentEnding string // last ~200 chars of previous segment as anchor
		for seg := 1; seg <= segments; seg++ {
			segPrompt := p.renderPackage.BuildSegmentPrompt(basePrompt, seg, segments, wordsPerSeg[seg-1], prevSegmentEnding)

			segText, segErr := p.llm.Generate(ctx, segPrompt)
			if segErr != nil {
				return fmt.Errorf("llm generate segment %d/%d at %s: %w", seg, segments, ec.State, segErr)
			}

			p.segmentTexts = append(p.segmentTexts, segText)
			sb.WriteString(segText)
			if seg < segments {
				sb.WriteString("\n\n")
			}

			// Capture last ~200 chars of this segment as anchor for the next segment
			prevSegmentEnding = lastNRunes(segText, 200)

			segWords := len([]rune(strings.ReplaceAll(segText, " ", "")))
			fmt.Printf("  ✅ ch%02d 第%d/%d段: %d字\n", n, seg, segments, segWords)
		}

		text = sb.String()
		p.chapterText = text
		p.chapterNum = n

		// 分段生成后运行品质门自检
		var validationResults []quality.ValidationOutput
		validators = p.buildValidators()
		for _, v := range validators {
			result, err := v.Validate(ctx, quality.ValidationInput{})
			if err == nil {
				validationResults = append(validationResults, result)
			}
		}
		lastValidationResults = validationResults
		if !hasCriticalOrBlocker(validationResults) {
			bestSafeText = text
			bestSafeSegmentTexts = append([]string(nil), p.segmentTexts...)
		}

		allPassed := true
		for _, r := range validationResults {
			if !r.Passed && isBlockingSeverity(r.Severity) {
				allPassed = false
				break
			}
		}
		if allPassed {
			gatePassed = true
		} else {
			// P2: 生成修正指令并重试一次（整章重写，不再分段）
			// 附加上下文段落摘要供 LLM 聚焦重写范围
			lastFailedCount = countFailedResults(validationResults)
			fbPkg := BuildFeedbackPackageWithPromisePlan(validationResults, text, n, p.promisePlan)
			if fbPkg != nil {
				if p.renderPackage != nil {
					p.renderPackage.FeedbackPrompt = fbPkg.RewritePrompt
				}
				// 附加 TargetSegment 上下文段落摘要
				retryPrompt := basePrompt + fbPkg.RewritePrompt
				if fbPkg.TargetSegment != "" {
					retryPrompt += "\n\n" + fbPkg.TargetSegment
				}
				retryText, retryErr := p.llm.Generate(ctx, retryPrompt)
				if retryErr == nil {
					text = retryText
					p.chapterText = text
					// 再次检查
					var retryValidationResults []quality.ValidationOutput
					allPassed2 := true
					for _, v := range validators {
						result, err := v.Validate(ctx, quality.ValidationInput{})
						if err == nil {
							retryValidationResults = append(retryValidationResults, result)
							if !result.Passed && isBlockingSeverity(result.Severity) {
								allPassed2 = false
							}
						}
					}
					lastValidationResults = retryValidationResults
					if !hasCriticalOrBlocker(retryValidationResults) {
						bestSafeText = text
						bestSafeSegmentTexts = nil
					}
					gatePassed = allPassed2
					if !gatePassed {
						if hasCriticalOrBlocker(lastValidationResults) {
							writeBlockerDiagnostics(ec.TaskContext, n, lastValidationResults, bestSafeText)
							logBlockerResults(n, lastValidationResults)
							if bestSafeText != "" {
								text = bestSafeText
								p.chapterText = text
								p.segmentTexts = bestSafeSegmentTexts
								fmt.Printf("  ↩ ch%02d: falling back to last non-blocking draft after segmented blocker regression\n", n)
							} else {
								return fmt.Errorf("ch%02d: fail-closed: segmented retry blocker", n)
							}
						}
						fmt.Printf("  ⚠ ch%02d: segmented retry failed (non-blocking)\n", n)
					}
				}
				fmt.Printf("  🔄 ch%02d: quality gate failed after segmented generation, retrying as single pass, types=%v\n",
					n, fbPkg.ViolationTypes)
			}
		}
	}

	p.qualityGatePassed = gatePassed
	p.chapterText = text
	p.chapters = append(p.chapters, text)
	p.wordCount += len(wordSplit(text))
	p.chapterNum = n

	if ec.Input["fail_at"] == ec.State {
		return fmt.Errorf("novel plugin failed at state %s (word count: %d)", ec.State, p.wordCount)
	}
	return nil
}

// storeArtifact is a helper that creates an artifact through the NovelRuntime.
func (p *Plugin) storeArtifact(ctx context.Context, taskID string, name, path string, mediaType artifact.ArtifactType, metadata map[string]interface{}) error {
	if p.rt == nil {
		return nil
	}
	// Compute size from payload or first large string value in metadata.
	sizeBytes := int64(0)
	if v, ok := metadata["payload"]; ok {
		if s, ok := v.(string); ok {
			sizeBytes = int64(len(s))
		}
	} else if v, ok := metadata["text"]; ok {
		if s, ok := v.(string); ok {
			sizeBytes = int64(len(s))
		}
	} else if v, ok := metadata["full_text"]; ok {
		if s, ok := v.(string); ok {
			sizeBytes = int64(len(s))
		}
	}
	_, err := p.rt.CreateArtifact(ctx, artifact.CreateRequest{
		TaskID:    taskID,
		Type:      mediaType,
		Name:      name,
		Path:      path,
		SizeBytes: sizeBytes,
		Metadata:  metadata,
	})
	return err
}

// restoreStateFromContext recovers plugin internal state from the durable
// task context after a checkpoint/restore cycle. This ensures the plugin
// continues from where it left off instead of losing accumulated progress.
func (p *Plugin) restoreStateFromContext(ctx map[string]interface{}) {
	if ctx == nil {
		return
	}
	if v, ok := ctx["novel_chapters_json"]; ok {
		if s, ok := v.(string); ok && s != "" {
			var chapters []string
			if err := json.Unmarshal([]byte(s), &chapters); err == nil {
				p.chapters = chapters
			}
		}
	}
	if v, ok := ctx["novel_word_count"]; ok {
		if f, ok := v.(float64); ok {
			p.wordCount = int(f)
		}
	}
	if v, ok := ctx["novel_chapter_num"]; ok {
		if f, ok := v.(float64); ok {
			p.chapterNum = int(f)
		}
	}
	if v, ok := ctx["novel_prompt"]; ok {
		if s, ok := v.(string); ok {
			p.prompt = s
		}
	}
}

// listArtifacts returns artifacts for a task via the NovelRuntime.
func (p *Plugin) listArtifacts(ctx context.Context, taskID string) ([]artifact.Artifact, error) {
	if p.rt == nil {
		return nil, nil
	}
	return p.rt.ListArtifactsForTask(ctx, taskID)
}

// getArtifactByID returns an artifact by ID via the NovelRuntime.
func (p *Plugin) getArtifactByID(ctx context.Context, id string) (artifact.Artifact, error) {
	if p.rt == nil {
		return artifact.Artifact{}, fmt.Errorf("rt not initialized")
	}
	return p.rt.GetArtifactByID(ctx, id)
}

// saveStateToContext persists the plugin's internal state into the execution
// context so that the runtime can sync it back to Task.Context and checkpoints.
func (p *Plugin) saveStateToContext(ctx map[string]interface{}) {
	if ctx == nil {
		return
	}
	if len(p.chapters) > 0 {
		if b, err := json.Marshal(p.chapters); err == nil {
			ctx["novel_chapters_json"] = string(b)
		}
	}
	if p.wordCount > 0 {
		ctx["novel_word_count"] = p.wordCount
	}
	if p.chapterNum > 0 {
		ctx["novel_chapter_num"] = p.chapterNum
	}
	if p.chapterText != "" {
		ctx["novel_current_text"] = p.chapterText
	}
	if p.prompt != "" {
		ctx["novel_prompt"] = p.prompt
	}
}

func (p *Plugin) buildPromptForChapter(n int, summaries string) string {
	pkg, err := p.buildChapterRenderPackageWithError(context.Background(), n, summaries)
	if err != nil {
		if p.strictWorldTruth {
			return fmt.Sprintf("strict_world_truth: %v", err)
		}
		// Fallback for non-strict mode: build without error propagation
		pkg = p.buildChapterRenderPackage(n, summaries)
	}
	base := pkg.Prompt()

	// Fix 1: KeyDetails prompt reinforcement
	if len(p.chaptersDef) > 0 && n > 0 && n <= len(p.chaptersDef) {
		details := p.chaptersDef[n-1].KeyDetails
		if len(details) > 0 {
			base += "\n\n注意：以下关键内容必须全部在正文中呈现：\n"
			for _, d := range details {
				base += fmt.Sprintf("- %s\n", d)
			}
		}
	}

	return base
}

// buildPreviousChapterContext returns the previous 1-2 chapters' body text
// truncated to 500 Chinese characters each, formatted for prompt injection.
func (p *Plugin) buildPreviousChapterContext(n int) string {
	var b strings.Builder
	b.WriteString("\n=== 前文正文（最近章节） ===\n")
	// Take up to 2 previous chapters
	start := n - 2
	if start < 1 {
		start = 1
	}
	for i := start; i < n; i++ {
		idx := i - 1
		if idx >= len(p.chapters) {
			break
		}
		text := p.chapters[idx]
		const maxChars = 800
		runes := []rune(text)
		if len(runes) > maxChars {
			text = string(runes[:maxChars]) + "…"
		}
		b.WriteString(fmt.Sprintf("\n第%d章正文（前%d字）：\n%s\n", i, maxChars, text))
	}
	return b.String()
}

// reloadChaptersFromArtifacts rebuilds the plugin's internal chapter list from
// artifact store metadata after a checkpoint recovery. It populates p.chapters
// with placeholder entries so the plugin knows which chapters were already
// completed, preventing double-generation and enabling context injection.
func (p *Plugin) reloadChaptersFromArtifacts(ctx context.Context, taskID string, upToChapter int) {
	arts, err := p.rt.ListArtifactsForTask(ctx, taskID)
	if err != nil {
		return
	}
	for i := 1; i <= upToChapter; i++ {
		chPrefix := fmt.Sprintf("ch%02d", i)
		found := false
		for _, art := range arts {
			if strings.Contains(art.Path, chPrefix) {
				words := 0
				if w, ok := art.Metadata["words"]; ok {
					switch v := w.(type) {
					case float64:
						words = int(v)
					case int:
						words = v
					}
				}
				// 从 Metadata 恢复章节全文（B2 修复）
				fullText := ""
				if t, ok := art.Metadata["text"]; ok {
					if s, ok := t.(string); ok {
						fullText = s
					}
				}
				if fullText == "" {
					fullText = fmt.Sprintf("[第%d章已生成，%d字 — 从checkpoint恢复]\n", i, words)
				}
				p.chapters = append(p.chapters, fullText)
				p.wordCount += words

				// 恢复章节摘要
				summary := p.generateChapterSummary(i, fullText)
				p.chapterSummaries = append(p.chapterSummaries, summary)

				found = true
				break
			}
		}
		if !found {
			break
		}
	}
}

// buildSummariesString returns formatted summaries of the last 3 chapters,
// one per line in the format "第N章（POV视角）：摘要内容".
func (p *Plugin) buildSummariesString() string {
	if len(p.chapterSummaries) == 0 {
		return ""
	}
	start := len(p.chapterSummaries) - 3
	if start < 0 {
		start = 0
	}
	return strings.Join(p.chapterSummaries[start:], "\n")
}

// generateChapterSummary produces a 150-200 character summary of chapter text.
// For MockLLM, it extracts the first ~180 Chinese characters;
// for real LLM backends, it calls the LLM with a summarization prompt.
func (p *Plugin) generateChapterSummary(chapterNum int, text string) string {
	pov := ""
	if chapterNum > 0 && chapterNum <= len(p.chaptersDef) {
		pov = p.chaptersDef[chapterNum-1].POV
	}

	var summaryText string
	if _, isMock := p.llm.(*MockLLM); isMock {
		// For MockLLM, extract first ~180 Chinese characters
		runes := []rune(text)
		if len(runes) > 180 {
			runes = runes[:180]
		}
		summaryText = string(runes)
	} else {
		// For real LLM backends, generate summary via LLM
		summaryPrompt := fmt.Sprintf("请用150-200字概括以下章节内容：\n\n%s", text)
		summary, err := p.llm.Generate(context.Background(), summaryPrompt)
		if err != nil {
			runes := []rune(text)
			if len(runes) > 180 {
				runes = runes[:180]
			}
			summaryText = string(runes)
		} else {
			summaryText = summary
		}
	}

	return fmt.Sprintf("第%d章（%s视角）：%s", chapterNum, pov, summaryText)
}

// SetChapters sets the chapter definitions for knowledge-aware generation.
func (p *Plugin) SetChapters(chapters []ChapterDef) {
	p.chaptersDef = chapters
	p.chapterCount = len(chapters)
}

func (p *Plugin) WordCount() int         { return p.wordCount }
func (p *Plugin) ChapterCount() int      { return len(p.chapters) }
func (p *Plugin) ChapterText() string    { return p.chapterText }
func (p *Plugin) IsEnhanced() bool       { return p.enhanced }
func (p *Plugin) ChapterTexts() []string { return p.chapters }

// WireUp registers novel-specific hooks and validators with the IntegratedRuntime.
// When enhanced mode is active and chapter definitions are provided, it also seeds
// initial knowledge.
// buildValidators returns all validators for this plugin.
// This is the single source of truth — WireUp registers them and executeEnhanced
// runs them during generation retries. Add new validators here only.
func (p *Plugin) buildValidators() []quality.Validator {
	validators := []quality.Validator{
		&ChapterValidator{p: p},
		&contractAwareValidator{inner: &structuralComplianceValidator{p: p}, p: p},
		&characterConsistencyValidator{p: p},
		&continuityValidator{p: p},
		&sensorialConsistencyValidator{p: p},
		&semanticOverlapValidator{p: p},
		&contractAwareValidator{inner: &worldRulesComplianceValidator{p: p}, p: p},
		&contractAwareValidator{inner: &beatTypeValidator{p: p}, p: p},
		&relationshipValidator{p: p},
		&readerKnowledgeValidator{p: p},
		&somaticMarkerConsistencyValidator{p: p},
		&staleDetailValidator{p: p},
		&segmentContinuityValidator{p: p},
		&monoNoAwareValidator{p: p},
		&dramaticIronyValidator{p: p},
		&nearMissValidator{p: p},
		&echoValidator{p: p},
		&proseTextureValidator{p: p},
		&chapterAnchorConflictValidator{p: p},
		&relationshipStateValidator{p: p},
	}
	if p.worldEngineDB != "" {
		validators = append(validators,
			&contractAwareValidator{inner: &epistemicValidator{p: p}, p: p},
			&contractAwareValidator{inner: &causalChainValidator{p: p}, p: p},
		)
	}
	return validators
}

func (p *Plugin) isPartialRun() bool {
	if p.requestedChapterCount <= 0 {
		return false
	}
	total := p.fullChapterCount
	if total <= 0 {
		total = len(p.chaptersDef)
	}
	if total == 0 {
		return false
	}
	return p.requestedChapterCount < total
}

func (p *Plugin) WireUp(rt NovelRuntime) error {
	if !p.enhanced {
		return nil
	}

	p.rt = rt

	// Initialize World Engine provider adapter (preserve if already set by WireUpBefore)
	if p.weProvider == nil {
		if p.worldEngineDB != "" && p.worldEngineProject != "" {
			p.weProvider = adapter.NewWorldEngineAdapter(p.worldEngineDB, p.worldEngineProject, p.weTimeout, p.novelDataDir)
		} else {
			p.weProvider = &adapter.NoopWorldEngineProvider{}
		}
	}

	// Seed initial knowledge if chapters are defined
	if len(p.chaptersDef) > 0 {
		mgr := rt.GetKnowledgeManager()
		if mgr != nil {
			// Use a background context since WireUp is called at setup time.
			// The task ID will be provided when the first hook fires.
			_ = mgr // seeding deferred to first enter hook
		}
	}

	states := p.Definition().States
	for _, state := range states {
		if state == "outline" || state == "completed" {
			continue
		}
		if err := rt.RegisterEnterHook(state, p.enterChapterHook(state)); err != nil {
			return fmt.Errorf("register enter hook for %s: %w", state, err)
		}
		if err := rt.RegisterExitHook(state, p.exitChapterHook(state)); err != nil {
			return fmt.Errorf("register exit hook for %s: %w", state, err)
		}
	}

	if err := rt.RegisterEnterHook("completed", p.completedHook()); err != nil {
		return fmt.Errorf("register completed hook: %w", err)
	}

	for _, v := range p.buildValidators() {
		if err := rt.RegisterValidator(v); err != nil {
			return fmt.Errorf("register %s validator: %w", v.Name(), err)
		}
	}

	return nil
}

// --- Validator ---

type ChapterValidator struct{ p *Plugin }

func (v *ChapterValidator) Name() string { return "chapter_output" }

func (v *ChapterValidator) Validate(_ context.Context, input quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	words := wordSplit(text)
	wordCount := len(words)

	// 从章节定义获取 WordTarget，计算最小字数门槛（WordTarget * 0.6）
	// Mock LLM 模式下跳过字数检查（当 BypassMinWords 为 true）
	m, isMock := v.p.llm.(*MockLLM)
	if isMock && m.BypassMinWords {
		return quality.ValidationOutput{Passed: true, Score: 100, Weight: 1.0,
			Message: "mock LLM: skipping word count check", Severity: quality.Info}, nil
	}

	wordTarget := 0
	n := v.p.chapterNum
	if len(v.p.chaptersDef) > 0 && n > 0 && n <= len(v.p.chaptersDef) {
		wordTarget = v.p.chaptersDef[n-1].WordTarget
	}
	if wordTarget <= 0 {
		wordTarget = v.p.WordsPerBatch
	}
	minWords := int(float64(wordTarget) * 0.6)
	maxWords := int(float64(wordTarget) * 1.5)

	if wordCount < minWords {
		return quality.ValidationOutput{
			Passed: false, Score: 30, Weight: 1.0,
			Message:  fmt.Sprintf("chapter too short: %d words (min %d)", wordCount, minWords),
			Severity: quality.Error,
		}, nil
	}

	if wordCount > maxWords {
		return quality.ValidationOutput{
			Passed: false, Score: 40, Weight: 1.0,
			Message:  fmt.Sprintf("chapter too long: %d words (max %d, target %d)", wordCount, maxWords, wordTarget),
			Severity: quality.Warn,
		}, nil
	}

	// Fix 1: KeyDetails coverage check
	if len(v.p.chaptersDef) > 0 && n > 0 && n <= len(v.p.chaptersDef) {
		details := v.p.chaptersDef[n-1].KeyDetails
		if len(details) > 0 {
			coverage := keyDetailCoverage(text, details)
			if coverage < 0.6 {
				return quality.ValidationOutput{
					Passed: false, Score: 40, Weight: 1.0,
					Message:  fmt.Sprintf("KeyDetails coverage %.0f%% below 60%% threshold: %d/%d details found", coverage*100, countCoveredDetails(text, details), len(details)),
					Severity: quality.Error,
				}, nil
			}
		}
	}

	return quality.ValidationOutput{
		Passed: true, Score: 85, Weight: 1.0,
		Message:  fmt.Sprintf("chapter valid: %d words", wordCount),
		Severity: quality.Info,
	}, nil
}

// keyDetailCoverage returns the fraction of KeyDetails whose entity words appear in text.
func keyDetailCoverage(text string, details []string) float64 {
	if len(details) == 0 {
		return 1.0
	}
	covered := countCoveredDetails(text, details)
	return float64(covered) / float64(len(details))
}

func countCoveredDetails(text string, details []string) int {
	covered := 0
	for _, detail := range details {
		if keyDetailPresent(text, detail) {
			covered++
		}
	}
	return covered
}

func keyDetailPresent(text, detail string) bool {
	runes := []rune(detail)
	for i := 0; i < len(runes); i++ {
		for j := i + 2; j <= len(runes) && j-i <= 6; j++ {
			chunk := string(runes[i:j])
			if isContentChunk(chunk) && strings.Contains(text, chunk) {
				return true
			}
		}
	}
	return false
}

var funcWords = map[rune]bool{
	'的': true, '了': true, '着': true, '过': true, '在': true, '是': true,
	'和': true, '与': true, '或': true, '但': true, '而': true, '就': true,
	'也': true, '都': true, '很': true, '还': true, '把': true, '被': true,
	'从': true, '对': true, '向': true, '跟': true, '到': true, '让': true,
	'叫': true, '使': true, '将': true, '以': true, '会': true, '能': true,
	'要': true, '该': true, '不': true, '没': true, '有': true, '这': true,
	'那': true, '哪': true, '什': true, '么': true, '吗': true, '呢': true,
	'吧': true, '啊': true, '哦': true, '嗯': true, '哈': true, '呀': true,
	'一': true, '二': true, '三': true, '两': true, '几': true, '每': true,
	'来': true, '去': true, '上': true, '下': true, '里': true, '外': true,
	'中': true, '前': true, '后': true, '左': true, '右': true, '个': true,
	'些': true, '点': true, '种': true, '次': true, '回': true, '遍': true,
	'它': true, '她': true, '他': true, '我': true, '你': true, '们': true,
	'说': true, '看': true, '想': true, '做': true, '走': true, '可': true,
}

func isContentChunk(s string) bool {
	runes := []rune(s)
	contentCount := 0
	for _, r := range runes {
		if !funcWords[r] && r != '，' && r != '、' && r != '。' && r != ' ' && r != '\n' {
			contentCount++
		}
	}
	return contentCount >= 2
}

// --- Hooks ---

func (p *Plugin) enterChapterHook(state string) fsm.Hook {
	return fsm.Hook{
		Name: "novel.enter_chapter",
		Type: fsm.HookEnter,
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			n := parseChapterNum(state)
			p.chapterNum = n
			p.chapterText = ""

			// Fix 4: if recovering from checkpoint (n > 1 but chapters empty),
			// reload completed chapters from artifact store.
			if n > 1 && len(p.chapters) == 0 && p.rt != nil {
				p.reloadChaptersFromArtifacts(ctx, input.TaskID, n-1)
			}

			// Seed knowledge on first effective chapter
			effectiveStart := p.startChapter
			if effectiveStart < 1 {
				effectiveStart = 1
			}
			if len(p.chaptersDef) > 0 && n == effectiveStart {
				mgr := p.rt.GetKnowledgeManager()
				if mgr != nil {
					ver, err := mgr.GetLatestVersion(ctx, input.TaskID)
					if err != nil || ver.ID == "" {
						ver, err := SeedNovelKnowledge(ctx, mgr, input.TaskID, p.novelSeedData)
						if err != nil {
							return fsm.HookOutput{}, fmt.Errorf("seed knowledge: %w", err)
						}
						p.knowledgeVer = ver.ID
					}
				}
			}
			if p.worldEngineDB != "" || p.worldEngineProject != "" {
				initResult, err := p.weProvider.Initialize(ctx)
				if err != nil {
					return fsm.HookOutput{}, fmt.Errorf("world engine initialization: %w", err)
				}
				if initResult != nil {
					fmt.Printf("  ✓ world engine ready: %s (%d events)\n", initResult.WorldID, initResult.EventCount)
				}

				// P1: 约束引擎NPC决策 — 在LLM生成前，用约束引擎生成NPC水下决策
				if initResult != nil && initResult.WorldID != "" {
					// 约束引擎生成NPC决策（含静态/动态/硬约束校验）
					npcResult, err := p.weProvider.RunNPCDecision(ctx, "npc_bartender", n, initResult.WorldID)
					if err == nil && npcResult != nil {
						p.lastNPCDecision = npcResult
					}

					// 第四面墙状态检查
					fwStatus, err := p.weProvider.RunFourthWallStatus(ctx, "auto")
					if err == nil && fwStatus != nil {
						p.lastFourthWallStatus = fwStatus
					}
				}
			}

			// ── 章前水下推演（结构节点之间的自主因果）──
			if err := p.generatePreChapterUnderwater(ctx, n); err != nil {
				fmt.Printf("  ⚠ pre-chapter underwater (ch%02d): %v\n", n, err)
			}

			// ── P3: 闪回候选注入 ──
			flashbackCandidates := p.weProvider.RunFlashbackCandidates(ctx, n)

			// ── P3: Dream Tick 上下文注入 ──
			dreamContext := p.weProvider.RunDreamContext(ctx, n)

			// ── 组装 ChapterRenderPackage ──
			summaries := p.buildSummariesString()
			pkg, err := p.buildChapterRenderPackageWithError(ctx, n, summaries)
			if err != nil {
				return fsm.HookOutput{}, fmt.Errorf("chapter render package: %w", err)
			}
			pkg.FlashbackCandidates = flashbackCandidates
			pkg.DreamContext = dreamContext
			p.renderPackage = &pkg
			p.retryCount = 0
			p.maxRetries = 3 // P2: maxGlobalRetries=3, exhaust emits warn

			return fsm.HookOutput{Success: true}, nil
		},
	}
}

func (p *Plugin) exitChapterHook(state string) fsm.Hook {
	return fsm.Hook{
		Name: "novel.exit_chapter",
		Type: fsm.HookExit,
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			return p.processChapterOutput(ctx, input, parseChapterNum(state))
		},
	}
}

func (p *Plugin) completedHook() fsm.Hook {
	return fsm.Hook{
		Name: "novel.completed",
		Type: fsm.HookEnter,
		Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
			var knowledgeWrites []fsm.KnowledgeWrite

			// Process last chapter artifact (existing behavior).
			if p.chapterText != "" {
				lastChapter := parseChapterNum(fmt.Sprintf("ch%02d", p.chapterCount))
				if lastChapter == 0 {
					lastChapter = p.chapterCount
				}
				out, err := p.processChapterOutput(ctx, input, lastChapter)
				if err != nil {
					return fsm.HookOutput{}, err
				}
				knowledgeWrites = append(knowledgeWrites, out.KnowledgeWrites...)
				// Clear chapterText so re-entry (via re-drive cycle) won't
				// double-process the same chapter body.
				p.chapterText = ""
			}

			if p.isPartialRun() {
				total := p.fullChapterCount
				if total <= 0 {
					total = len(p.chaptersDef)
				}
				fmt.Printf("  ⏭ partial run detected (%d/%d chapters) — skipping full novel closure/final audit/re-drive\n",
					p.requestedChapterCount, total)
				return fsm.HookOutput{
					Success:         true,
					KnowledgeWrites: knowledgeWrites,
				}, nil
			}

			// P0: run novel closure check via World Engine (if available)
			var closureFindings []adapter.ClosureFinding
			if p.worldEngineDB != "" && p.worldEngineProject != "" && p.weProvider != nil {
				cf, err := p.weProvider.RunNovelClosureCheck(ctx)
				if err == nil {
					closureFindings = make([]adapter.ClosureFinding, len(cf))
					for i, f := range cf {
						closureFindings[i] = adapter.ClosureFinding{
							Severity:    f.Severity,
							Description: f.Description,
							Chapter:     f.Chapter,
						}
					}
				}
			}

			// P0: run final audit — scan all chapters for unresolved items
			// and update NarrativeGoal.DriftStatus.
			report, auditWrites := p.runFinalAudit()
			report.NovelClosureFindings = closureFindings

			// P3: populate World Engine full audit fields from cached result
			if p.lastFullAuditReport != nil {
				rpt := p.lastFullAuditReport
				// Prefer nested AuditReport (new world_full_audit.py format)
				if rpt.AuditReport.HealthReport != nil {
					report.WorldEngineHealthReport = rpt.AuditReport.HealthReport
					report.InterventionProposals = rpt.AuditReport.InterventionProposals
					report.GranularityFindings = p.convertAuditSuggestionsToFindings(rpt.AuditReport.Suggestions)
					report.SelfHealSuggestions = rpt.AuditReport.Suggestions
				} else {
					// Legacy flat format (event_log_audit.py fallback)
					report.WorldEngineHealthReport = rpt.HealthReport
					report.InterventionProposals = rpt.InterventionProposals
					report.GranularityFindings = rpt.GranularityFindings
					report.SelfHealSuggestions = rpt.SelfHealSuggestions
				}
				p.lastFullAuditReport = nil // reset to avoid stale data in re-drive
			}

			report.recalculateStatus()

			// ── Auto re-drive loop ────────────────────────────
			// If the final audit finds issues, automatically re-generate
			// flagged chapters and re-audit, up to maxReDriveRounds.
			maxRounds := p.maxReDriveRounds
			if maxRounds <= 0 {
				maxRounds = 2
			}

			beforeIssues := countReportIssues(report)
			for round := 0; round < maxRounds && !report.Passed; round++ {
				rewritePlan := p.buildAuditRewritePlan(report)
				if rewritePlan == nil || len(rewritePlan.ChaptersToRewrite) == 0 {
					break
				}

				beforeChapters := len(rewritePlan.ChaptersToRewrite)
				fmt.Printf("  🔄 Final audit found %d issues across %d chapters, auto-triggering re-drive (round %d/%d)...\n",
					beforeIssues, beforeChapters, round+1, maxRounds)

				if err := p.executeReDrive(ctx, rewritePlan); err != nil {
					fmt.Printf("  ⚠ Re-drive round %d failed: %v\n", round+1, err)
					break
				}

				// Re-run audit after re-drive.
				report, auditWrites = p.runFinalAudit()
				report.NovelClosureFindings = closureFindings
				report.recalculateStatus()

				afterIssues := countReportIssues(report)
				delta := afterIssues - beforeIssues
				fmt.Printf("  📊 Re-drive round %d: %d → %d issues (Δ%+d)\n",
					round+1, beforeIssues, afterIssues, delta)

				if report.Passed {
					fmt.Printf("  ✅ All issues resolved after re-drive round %d\n", round+1)
					break
				}
				beforeIssues = afterIssues
			}

			if !report.Passed {
				fmt.Printf("  ⚠ Max re-drive rounds (%d) reached. %d issues remain unresolved.\n",
					maxRounds, countReportIssues(report))
				logRemainingAuditIssues(report)
			}

			qualityReport := p.EvaluateNovelQuality(ctx, report)
			qualitySummary := qualityReport.SummaryView()
			report.Quality = &qualitySummary

			// P4: Run revision loop if proseDir is configured.
			// Generate revision packages and apply in direct-apply mode.
			if p.proseDir != "" && qualityReport.RevisionLoop != nil && len(qualityReport.RevisionLoop.Items) > 0 {
				packages, err := qualityReport.RevisionLoop.ExecuteRevisionLoop(ctx, qualityReport, p.proseDir)
				if err != nil {
					fmt.Printf("  ⚠ revision loop execution: %v\n", err)
				} else if len(packages) > 0 {
					fmt.Printf("  📋 revision loop: %d package(s) generated\n", len(packages))
					for _, pkgPath := range packages {
						pkgData, rErr := os.ReadFile(pkgPath)
						if rErr == nil {
							_ = p.storeArtifact(ctx, input.TaskID,
								filepath.Base(pkgPath),
								"revision/"+filepath.Base(pkgPath),
								artifact.TypeDocument,
								map[string]interface{}{"payload": string(pkgData)},
							)
						}
					}
					// Apply revision packages in direct-apply mode.
					// Creates .bak backups, calls LLM, computes baseline diff.
					if err := applyRevisionPackages(ctx, packages, p.proseDir, ModeDirectApply, qualityReport.RevisionLoop); err != nil {
						fmt.Printf("  ⚠ revision direct-apply: %v\n", err)
					} else {
						fmt.Printf("  ✅ revision direct-apply: %d package(s) applied\n", len(packages))
						// Rerun quality evaluator and compute baseline diff.
						// Re-reads chapters, re-evaluates, compares against pre-revision baseline.
						if diff, diffErr := qualityReport.RevisionLoop.RerunAndCompare(p.proseDir); diffErr != nil {
							fmt.Printf("  ⚠ revision baseline diff: %v\n", diffErr)
						} else if diff != nil {
							diffDecision := revisionLoopDiffDecision(diff)
							fmt.Printf("  📊 revision baseline diff: %s (score %.1f→%.1f, delta%+.1f)\n",
								diffDecision,
								diff.Before.OverallScore,
								diff.TargetAfter.OverallScore,
								diff.Deltas.OverallScore)
							if diffDecision == "regressed" {
								fmt.Printf("  ⚠ revision regressed — backups restored automatically\n")
							}
						}
					}
				}
			}

			// Store audit report as artifact.
			if p.rt != nil {
				if err := p.storeNovelQualityReport(ctx, input.TaskID, qualityReport); err != nil {
					return fsm.HookOutput{}, fmt.Errorf("store novel quality report: %w", err)
				}
				reportJSON := report.JSON()
				if err := p.storeArtifact(ctx, input.TaskID, "final_audit_report.json", "audit/final_audit_report.json", artifact.TypeDocument, map[string]interface{}{
					"passed":  report.Passed,
					"summary": report.Summary,
					"payload": string(reportJSON),
				}); err != nil {
					return fsm.HookOutput{}, fmt.Errorf("store audit report: %w", err)
				}

				// Generate and store AuditRewritePlan if issues found.
				if !report.Passed {
					rewritePlan := p.buildAuditRewritePlan(report)
					if rewritePlan != nil {
						planJSON, _ := json.MarshalIndent(rewritePlan, "", "  ")
						if err := p.storeArtifact(ctx, input.TaskID, "audit_rewrite_plan.json", "audit/audit_rewrite_plan.json", artifact.TypeDocument, map[string]interface{}{
							"chapters_to_rewrite": len(rewritePlan.ChaptersToRewrite),
							"summary":             rewritePlan.Summary,
							"payload":             string(planJSON),
						}); err != nil {
							return fsm.HookOutput{}, fmt.Errorf("store rewrite plan: %w", err)
						}
					}
				}
			}
			// Append drift-status knowledge writes.
			for _, w := range auditWrites {
				knowledgeWrites = append(knowledgeWrites, fsm.KnowledgeWrite{
					EntityType: w.EntityType,
					EntityID:   w.EntityID,
					Payload:    w.Payload,
				})
			}

			// P3: Generate correction proposals from audit report
			if p.worldEngineDB != "" && p.worldEngineProject != "" && p.weProvider != nil && p.rt != nil {
				reportJSON := string(report.JSON())
				corrections := p.weProvider.GenerateCorrections(ctx, reportJSON)
				if corrections != "" {
					if err := p.storeArtifact(ctx, input.TaskID, "correction_proposals.json", "audit/correction_proposals.json", artifact.TypeDocument, map[string]interface{}{
						"source":  "generate_corrections.py",
						"payload": corrections,
					}); err != nil {
						fmt.Printf("  ⚠ store correction proposals: %v\n", err)
					} else {
						fmt.Printf("  📋 correction proposals stored as artifact\n")
					}
				}
			}

			// P1: 最终评估
			if p.worldEngineDB != "" && p.worldEngineProject != "" && p.weProvider != nil {
				// 运行完整 E2E 评估
				evalResult, err := p.weProvider.RunEvalP1_5(ctx, 1, "p0_tavern_world")
				if err == nil && evalResult != nil {
					p.lastP1_5EvalResult = evalResult
				}

				// 审计日志
				auditEntries, err := p.runAuditRecentCLI(ctx, 50)
				if err == nil && auditEntries != nil {
					p.lastAuditEntries = auditEntries
				}
			}

			return fsm.HookOutput{
				Success:         true,
				KnowledgeWrites: knowledgeWrites,
			}, nil
		},
	}
}

func (p *Plugin) processChapterOutput(ctx context.Context, input fsm.HookInput, chapterNum int) (fsm.HookOutput, error) {
	text := p.chapterText
	if text == "" {
		return fsm.HookOutput{Success: true}, nil
	}

	wordCount := len(wordSplit(text))

	// Store chapter as artifact
	if p.rt != nil {
		var volDir string
		if len(p.chaptersDef) > 0 && chapterNum > 0 && chapterNum <= len(p.chaptersDef) {
			ch := p.chaptersDef[chapterNum-1]
			switch ch.VolumeNum {
			case 1:
				volDir = "vol1"
			case 2:
				volDir = "vol2"
			case 3:
				volDir = "vol3"
			default:
				volDir = "chapters"
			}
		} else {
			volDir = "chapters"
		}

		chapterTitle := fmt.Sprintf("chapter_%04d", chapterNum)
		if len(p.chaptersDef) > 0 && chapterNum > 0 && chapterNum <= len(p.chaptersDef) {
			chapterTitle = p.chaptersDef[chapterNum-1].Title
		}

		if err := p.storeArtifact(ctx, input.TaskID,
			fmt.Sprintf("ch%02d_%s.txt", chapterNum, chapterTitle),
			fmt.Sprintf("%s/ch%02d_%s.txt", volDir, chapterNum, chapterTitle),
			artifact.TypeDocument,
			map[string]interface{}{
				"chapter": chapterNum, "words": wordCount, "state": input.FromState,
				"text": text,
			}); err != nil {
			return fsm.HookOutput{}, fmt.Errorf("store chapter artifact: %w", err)
		}
	}

	// Generate chapter summary for context injection in future chapters
	summary := p.generateChapterSummary(chapterNum, text)
	p.chapterSummaries = append(p.chapterSummaries, summary)

	// 记录任务 ID（供 ReDriveFlaggedChapters 使用）
	p.lastTaskID = input.TaskID

	// ── 章节闭环报告（Enhanced 模式）──
	if p.enhanced {
		closureReport := p.generateChapterClosure(ctx, chapterNum, p.qualityGatePassed)

		// P3: Run chapter health check and attach warnings
		healthWarnings := p.weProvider.RunChapterHealthCheck(ctx, chapterNum)
		if healthWarnings != "" {
			if closureReport.Warnings == nil {
				closureReport.Warnings = make([]string, 0)
			}
			closureReport.Warnings = append(closureReport.Warnings, healthWarnings)
		}

		if err := p.storeClosureReport(ctx, input.TaskID, closureReport); err != nil {
			fmt.Printf("  ⚠ closure report ch%02d: %v\n", chapterNum, err)
		} else {
			fmt.Printf("  📊 ch%02d 闭环: score=%.2f, advanced=%d, stalled=%d, gates=%v\n",
				chapterNum, closureReport.ClosureScore,
				len(closureReport.PlotThreadsAdvanced),
				len(closureReport.PlotThreadsStalled),
				closureReport.QualityGatePassed)
		}
		qualityReport := p.EvaluateChapterQuality(ctx, chapterNum, text, closureReport)
		if err := p.storeChapterQualityReport(ctx, input.TaskID, qualityReport); err != nil {
			fmt.Printf("  ⚠ quality report ch%02d: %v\n", chapterNum, err)
		}
	}

	// Produce knowledge writes from chapter definition
	var writes []fsm.KnowledgeWrite

	// Use UpdateKnowledgeFromChapter if we have chapter definitions
	if len(p.chaptersDef) > 0 && chapterNum > 0 && chapterNum <= len(p.chaptersDef) {
		ch := p.chaptersDef[chapterNum-1]
		kw := UpdateKnowledgeFromChapter(ch)
		for _, w := range kw {
			writes = append(writes, fsm.KnowledgeWrite{
				EntityType: w.EntityType,
				EntityID:   w.EntityID,
				Payload:    w.Payload,
			})
		}

		// Evaluate narrative goal drift based on chapter scentLevel
		driftWrites := EvaluateNarrativeGoalDrift(chapterNum, ch.ScentLevel)
		for _, w := range driftWrites {
			writes = append(writes, fsm.KnowledgeWrite{
				EntityType: w.EntityType,
				EntityID:   w.EntityID,
				Payload:    w.Payload,
			})
		}
	}

	// Always add chapter completion record
	writes = append(writes, fsm.KnowledgeWrite{
		EntityType: EntityPlotThread,
		EntityID:   fmt.Sprintf("chapter_%04d", chapterNum),
		Payload:    []byte(fmt.Sprintf(`{"chapter":%d,"words":%d,"completed":true}`, chapterNum, wordCount)),
	})

	newCtx := mergeContext(input.PluginContext, map[string]interface{}{
		"last_chapter":       chapterNum,
		"last_chapter_words": wordCount,
	})

	// 因果链回检：正文是否违反了水下世界的因果一致性
	auditErr := p.auditCausalChain(ctx, chapterNum, text)
	if auditErr != nil {
		fmt.Printf("  ⚠ causal audit ch%02d: %v\n", chapterNum, auditErr)
	}

	// P1: 叙事指标收集
	if p.worldEngineDB != "" && p.worldEngineProject != "" {
		worldID := "zhongyaowei"
		povIDs := p.povForChapter(chapterNum)
		povChar := ""
		if len(povIDs) > 0 {
			povChar = povIDs[0]
		}

		// 因果密度报告
		density, err := p.weProvider.RunDensityReport(ctx, worldID)
		if err == nil && density != nil {
			p.lastDensityReport = density
		}

		// 叙事选择分析（当前Viewport）
		if povChar != "" {
			viewport, err := p.runNarrativeSelectCLI(ctx, povChar, chapterNum)
			if err == nil && viewport != nil {
				p.lastViewport = viewport
			}

			// 实体投影（当前角色状态）
			projection, err := p.weProvider.RunEntityProjection(ctx, povChar, chapterNum)
			if err == nil && projection != nil {
				p.lastProjection = projection
			}
		}

		// 叙事目标状态
		goals, err := p.weProvider.RunGoalList(ctx, worldID)
		if err == nil && goals != nil {
			p.lastGoalStatuses = goals
		}
	}

	return fsm.HookOutput{
		Success:          true,
		NewPluginContext: newCtx,
		KnowledgeWrites:  writes,
	}, nil
}

// --- Legacy chapter generation ---

func generateChapter(num, words int) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Chapter %d\n\n", num))

	paragraphs := words / 100
	sentences := []string{
		"The sky stretched endlessly above, a canvas of deepening blue.",
		"Time moved differently here, each moment stretching like warm taffy.",
		"She paused at the threshold, heart racing with anticipation.",
		"The old library held secrets that whispered through dusty shelves.",
		"Morning light filtered through the curtains, painting golden patterns.",
		"He had waited years for this moment, and now it felt surreal.",
		"The city never truly slept; it only dreamed in neon and shadow.",
		"A gentle breeze carried the scent of approaching rain.",
		"Memories flooded back, unbidden and overwhelming.",
		"The path ahead was uncertain, but the first step was clear.",
	}

	for i := 0; i < paragraphs; i++ {
		sb.WriteString(sentences[rand.Intn(len(sentences))])
		sb.WriteString(" ")
		sb.WriteString(sentences[rand.Intn(len(sentences))])
		sb.WriteString(" ")
		sb.WriteString(sentences[rand.Intn(len(sentences))])
		sb.WriteString("\n\n")
	}

	return sb.String()
}

// injectPreviousChaptersIntoLLM populates the APILLM's PreviousChapters field
// with the full text of chapters N-2 and N-1 (truncation handled in doGenerate).
// This enables style/tone continuity across chapters. No-op for non-APILLM backends
// and for chapter 1.
func (p *Plugin) injectPreviousChaptersIntoLLM(n int) {
	if n <= 1 {
		return
	}
	apiLLM, ok := p.llm.(*APILLM)
	if !ok {
		return
	}
	var prev []ChapterContext
	start := n - 2
	if start < 1 {
		start = 1
	}
	for i := start; i < n; i++ {
		idx := i - 1
		if idx < len(p.chapters) {
			prev = append(prev, ChapterContext{Number: i, Text: p.chapters[idx]})
		}
	}
	apiLLM.PreviousChapters = prev
}

// withWETimeout returns a context with the configured World Engine timeout.
// Defaults to 120s if p.weTimeout is zero.
func (p *Plugin) withWETimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	timeout := p.weTimeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return context.WithTimeout(ctx, timeout)
}

// --- Utility funcs ---

func parseChapterNum(state string) int {
	// Try "ch02" format first
	var n int
	if _, err := fmt.Sscanf(state, "ch%02d", &n); err == nil && n > 0 {
		return n
	}
	// Fall back to "batch_0001" format
	fmt.Sscanf(state, "batch_%04d", &n)
	return n
}

func wordSplit(s string) []string {
	count := 0
	for _, r := range s {
		if r != ' ' && r != '\n' && r != '\t' {
			count++
		}
	}
	return make([]string, count)
}

// countFailedResults returns the count of failed validation outputs.
// isBlockingSeverity returns true when a validation failure should
// trigger a generation retry. Only quality.Error is blocking.
// quality.Warn and quality.Info are advisory — they are recorded in
// quality reports and revision plans but do not block chapter generation.
func isBlockingSeverity(s quality.ValidationSeverity) bool {
	return s == quality.Error || s == quality.Critical || s == quality.Blocker
}

func countFailedResults(results []quality.ValidationOutput) int {
	count := 0
	for _, r := range results {
		if !r.Passed {
			count++
		}
	}
	return count
}

func hasCriticalOrBlocker(results []quality.ValidationOutput) bool {
	for _, r := range results {
		if !r.Passed && (r.Severity == quality.Critical || r.Severity == quality.Blocker) {
			return true
		}
	}
	return false
}

func criticalOrBlockerResults(results []quality.ValidationOutput) []quality.ValidationOutput {
	var filtered []quality.ValidationOutput
	for _, r := range results {
		if !r.Passed && (r.Severity == quality.Critical || r.Severity == quality.Blocker) {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func logBlockerResults(chapterNum int, results []quality.ValidationOutput) {
	for _, r := range criticalOrBlockerResults(results) {
		fmt.Printf("  ⛔ ch%02d blocker: severity=%s message=%s details=%v\n",
			chapterNum, r.Severity.String(), r.Message, r.Details)
	}
}

func writeBlockerDiagnostics(ctx map[string]interface{}, chapterNum int, results []quality.ValidationOutput, bestSafeText string) {
	if ctx == nil {
		return
	}
	blockers := criticalOrBlockerResults(results)
	if len(blockers) == 0 {
		return
	}
	ctx["novel_blocker_chapter"] = chapterNum
	ctx["novel_blocker_best_safe_available"] = bestSafeText != ""
	if bestSafeText != "" {
		ctx["novel_blocker_best_safe_text"] = bestSafeText
	}
	if b, err := json.Marshal(blockers); err == nil {
		ctx["novel_blocker_results_json"] = string(b)
	}
}

func mergeContext(base map[string]interface{}, add map[string]interface{}) map[string]interface{} {
	if base == nil {
		base = make(map[string]interface{})
	}
	out := make(map[string]interface{}, len(base)+len(add))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range add {
		out[k] = v
	}
	return out
}

// configureWorldEngineCommand sets the working directory and cache env for a World Engine CLI command.
func (p *Plugin) configureWorldEngineCommand(cmd *exec.Cmd) {
	cmd.Dir = p.worldEngineProject
	// Only set UV_CACHE_DIR when explicitly configured; otherwise let uv use its default.
	// Writing to world-engine/.cache/uv causes sandbox permission errors in tests.
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
