package adapter

import (
	"context"
	"encoding/json"
)

// WorldEngineProvider 是 Novel Domain Pack 对 World Engine 的依赖抽象。
// 核心 novel plugin 只通过此接口与 WE 交互，不直接调用 CLI。
// 当 WE 不可用时（测试/非小说场景），使用 NoopWorldEngineProvider。
type WorldEngineProvider interface {
	Initialize(ctx context.Context) (*WorldInitResult, error)
	QueryForbiddenFacts(ctx context.Context, characterIDs []string) ([]ForbiddenFact, error)
	QueryWorldSnapshot(ctx context.Context, chapterNum int, povIDs []string) (*WorldSnapshot, error)
	CommitUnderwaterEvents(ctx context.Context, events []map[string]interface{}) error
	GenerateNPCTimeline(ctx context.Context, chapterNum int) (*NPCTimelineResult, error)
	QueryCognitiveContext(ctx context.Context, povIDs []string, chapterNum int) string
	RunFlashbackCandidates(ctx context.Context, chapterNum int) string
	RunDreamContext(ctx context.Context, chapterNum int) string
	RunChapterHealthCheck(ctx context.Context, chapterNum int) string
	GenerateCorrections(ctx context.Context, auditJSON string) string
	RunNovelClosureCheck(ctx context.Context) ([]ClosureFinding, error)
	RunFinalAudit(ctx context.Context) (*WEAuditResult, error)
	// P1 CLI 桥接
	RunNPCDecision(ctx context.Context, npcID string, tick int, worldID string) (*NPCDecisionResult, error)
	RunFourthWallStatus(ctx context.Context, mode string) (*FourthWallStatus, error)
	RunDensityReport(ctx context.Context, worldID string) (*DensityReport, error)
	RunGoalList(ctx context.Context, worldID string) ([]GoalStatus, error)
	RunEntityProjection(ctx context.Context, entityID string, tick int) (*EntityProjectionResult, error)
	RunEvalP1_5(ctx context.Context, runs int, world string) (json.RawMessage, error)
}

// ═══════════════════════════════════════════════════════════════
// 数据模型（从 world_engine.go / world_engine_p1.go 复制，去掉 world 前缀）
// ═══════════════════════════════════════════════════════════════

// ForbiddenFact represents a forbidden knowledge fact with its source character.
type ForbiddenFact struct {
	FactID      string
	Statement   string
	Sensitivity string
	ActorID     string // World Engine character ID for whom this fact is forbidden
}

// WorldInitResult holds the result of initializing the World Engine.
// Renamed from worldEngineInitResult (was private).
type WorldInitResult struct {
	OK             bool     `json:"ok"`
	Missing        []string `json:"missing"`
	WorldID        string   `json:"world_id"`
	EventCount     int      `json:"event_count"`
	RequiredCount  int      `json:"required_count"`
	Ch01AnchorIDs  []string `json:"ch01_anchor_ids"`
	RootIDs        []string `json:"root_ids"`
	HeadHash       string   `json:"head_hash"`
	InitializedNow bool
}

// WorldSnapshot holds the full world state snapshot for a given chapter.
// Renamed from worldSnapshotResult (was private).
type WorldSnapshot struct {
	WorldID         string   `json:"world_id"`
	Chapter         int      `json:"chapter"`
	POVCharacterIDs []string `json:"pov_character_ids"`
	KnownFacts      []string `json:"known_facts"`
	ForbiddenFacts  []struct {
		FactID      string `json:"fact_id"`
		Statement   string `json:"statement"`
		Sensitivity string `json:"sensitivity"`
		ActorID     string `json:"actor_id"`
	} `json:"forbidden_facts"`
	RecentUnderwater []string `json:"recent_underwater"`
	// RefinedUnderwater holds the refined (deduped, narrative-tagged) events.
	RefinedUnderwater []string `json:"refined_underwater"`
	// ChangeSummary holds the world-state change summary for change-grain chapters.
	ChangeSummary []string `json:"change_summary"`
	CharacterStates  []struct {
		CharacterID       string   `json:"character_id"`
		Name              string   `json:"name"`
		Role              string   `json:"role"`
		KnownFactCount    int      `json:"known_fact_count"`
		LastActiveTick    int      `json:"last_active_tick"`
		MedicalCondition  string   `json:"medical_condition"`
		MedicalStatus     string   `json:"medical_status"`
		SensoryAnchor     string   `json:"sensory_anchor"`
		CoreBeliefs       []string `json:"core_beliefs"`
		PersonalityTraits []string `json:"personality_traits"`
	} `json:"character_states"`
	OpenPlotThreads []struct {
		Title             string `json:"title"`
		ThreadID          string `json:"thread_id"`
		Status            string `json:"status"`
		IntroducedChapter int    `json:"introduced_chapter"`
		ResolvedChapter   int    `json:"resolved_chapter"`
		Description       string `json:"description"`
		EvidenceCount     int    `json:"evidence_count"`
	} `json:"open_plot_threads"`
	RelevantObjects []struct {
		Name                 string `json:"name"`
		Description          string `json:"description"`
		TrajectoryType       string `json:"trajectory_type"`
		CurrentHolder        string `json:"current_holder"`
		FirstAppearedChapter int    `json:"first_appeared_chapter"`
		LastSeenChapter      int    `json:"last_seen_chapter"`
		Status               string `json:"status"`
		Significance         string `json:"significance"`
	} `json:"relevant_objects"`
	EventLogTail []struct {
		EventID             string   `json:"event_id"`
		Type                string   `json:"type"`
		SourceType          string   `json:"source_type"`
		Tick                int      `json:"tick"`
		SequenceNo          int      `json:"sequence_no"`
		Summary             string   `json:"summary"`
		ActorIDs            []string `json:"actor_ids"`
		HasUnderwaterTraces bool     `json:"has_underwater_traces"`
	} `json:"event_log_tail"`
	OpenConsequences     []string `json:"open_consequences"`
	EventCount           int      `json:"event_count"`
	WorldInitialized     bool     `json:"world_initialized"`
	InitializationIssues []string `json:"initialization_issues"`
	// P6: Physics constraints from physics_rules.py (temp/season/scent/spatial/calendar)
	PhysicsConstraints []struct {
		Rule       string `json:"rule"`
		Constraint string `json:"constraint"`
		Priority   string `json:"priority"`
	} `json:"physics_constraints"`
	// H1-H4: Health constraints from health_tracker.py
	HealthConstraints []struct {
		Rule       string `json:"rule"`
		Constraint string `json:"constraint"`
		Priority   string `json:"priority"`
	} `json:"health_constraints"`
	// S1-S4: Scent constraints from scent_log.py (浓度/断裂点/类型/触发阈值)
	ScentConstraints []struct {
		Rule       string `json:"rule"`
		Constraint string `json:"constraint"`
		Priority   string `json:"priority"`
	} `json:"scent_constraints"`
	// ST1-ST4: Spatial constraints from spatial_state.py (位置/可见/地点状态/一致性)
	SpatialConstraints []struct {
		Rule       string `json:"rule"`
		Constraint string `json:"constraint"`
		Priority   string `json:"priority"`
	} `json:"spatial_constraints"`
	// EC1-EC4: Economy constraints from economic_state.py
	EconomyConstraints []struct {
		Rule       string `json:"rule"`
		Constraint string `json:"constraint"`
		Priority   string `json:"priority"`
	} `json:"economy_constraints"`
}

// NPCTimelineResult holds the parsed output from npc_timeline_cli.py.
// Renamed from npcTimelineResult (was private).
type NPCTimelineResult struct {
	WorldID         string                   `json:"world_id"`
	Tick            int                      `json:"tick"`
	NpcEvents       []map[string]interface{} `json:"npc_events"`
	CharacterStates map[string]interface{}   `json:"character_states"`
	Gaps            []map[string]interface{} `json:"gaps"`
}

// ClosureFinding is a single finding from the novel closure check.
// Renamed from NovelClosureFinding to drop the novel prefix.
type ClosureFinding struct {
	Severity    string `json:"severity"` // "error", "warn", "info"
	Description string `json:"description"`
	Chapter     int    `json:"chapter,omitempty"`
}

// WEAuditResult is the result of a full World Engine audit.
// Maps to world_full_audit.py output.
type WEAuditResult struct {
	OK            bool            `json:"ok"`
	WorldID       string          `json:"world_id"`
	Status        string          `json:"status"`
	InputHash     string          `json:"input_hash"`
	EventHeadHash string          `json:"event_head_hash"`
	HealthReport  json.RawMessage `json:"health_report,omitempty"`
	ChapterAudit  json.RawMessage `json:"chapter_audit,omitempty"`
	CriticalCount int             `json:"critical_count"`
	WarningCount  int             `json:"warning_count"`
	InfoCount     int             `json:"info_count"`
}

// ═══════════════════════════════════════════════════════════════
// P1 / P1.5 数据模型（from world_engine_p1.go）
// ═══════════════════════════════════════════════════════════════

// NPCDecisionResult holds the output of `world-engine npc decide`.
type NPCDecisionResult struct {
	NpcID              string          `json:"npc_id"`
	Decision           json.RawMessage `json:"decision"`
	ConstraintsApplied int             `json:"constraints_applied"`
	Violations         []string        `json:"constraint_violations"`
	Attempts           int             `json:"attempts"`
}

// FourthWallStatus holds the output of `world-engine fourth-wall status`.
type FourthWallStatus struct {
	Mode          string `json:"mode"`
	SeedsInjected int    `json:"seeds_injected"`
	ZoneBlurs     int    `json:"zone_blurs"`
}

// DensityReport holds the output of `world-engine density report`.
type DensityReport struct {
	WorldDensity    float64 `json:"world_density_ratio"`
	PayoffRate      float64 `json:"payoff_rate"`
	WorldHealth     string  `json:"world_health"`
	NarrativeHealth string  `json:"narrative_health"`
}

// EntityProjectionResult holds the output of `world-engine project character`.
type EntityProjectionResult struct {
	EntityID      string `json:"entity_id"`
	CurrentMood   string `json:"current_mood"`
	Location      string `json:"current_location"`
	LastEventTick int    `json:"last_event_tick"`
}

// GoalStatus holds a single goal from `world-engine goal list-goals`.
type GoalStatus struct {
	GoalID      string `json:"goal_id"`
	Description string `json:"description"`
	Status      string `json:"status"`
	DriftCount  int    `json:"drift_count"`
}
