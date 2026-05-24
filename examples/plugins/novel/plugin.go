package novel

import noveldomain "github.com/odyssey-ai/odyssey/internal/domain/novel"

// NewPlugin 委托给 internal/domain/novel 领域包
var NewPlugin = noveldomain.NewPlugin

// PluginID 委托给 internal/domain/novel 领域包
var PluginID = noveldomain.PluginID

// NewPluginWithConfig 委托给 internal/domain/novel
var NewPluginWithConfig = noveldomain.NewPluginWithConfig

// Config 委托给 internal/domain/novel
type Config = noveldomain.Config

// Plugin 委托给 internal/domain/novel
type Plugin = noveldomain.Plugin

// AllChapters 委托给 internal/domain/novel
var AllChapters = noveldomain.AllChapters

// BuildChapterPrompt 委托给 internal/domain/novel
var BuildChapterPrompt = noveldomain.BuildChapterPrompt

// NewClaudeCodeLLM 委托给 internal/domain/novel
var NewClaudeCodeLLM = noveldomain.NewClaudeCodeLLM

// TotalWords 委托给 internal/domain/novel
var TotalWords = noveldomain.TotalWords

// BatchCount 委托给 internal/domain/novel
var BatchCount = noveldomain.BatchCount

// NovelQualityReport 委托给 internal/domain/novel
type NovelQualityReport = noveldomain.NovelQualityReport

// ChapterQualityReport 委托给 internal/domain/novel
type ChapterQualityReport = noveldomain.ChapterQualityReport

// QualityRecommendation 委托给 internal/domain/novel
type QualityRecommendation = noveldomain.QualityRecommendation

// FinalAuditIssueCounts 委托给 internal/domain/novel
type FinalAuditIssueCounts = noveldomain.FinalAuditIssueCounts

// AudienceAffectiveReport 委托给 internal/domain/novel
type AudienceAffectiveReport = noveldomain.AudienceAffectiveReport

// AudienceAffectiveQuality 委托给 internal/domain/novel
type AudienceAffectiveQuality = noveldomain.AudienceAffectiveQuality

// ReleaseReadinessReview 委托给 internal/domain/novel
type ReleaseReadinessReview = noveldomain.ReleaseReadinessReview

// RelationshipArcReview 委托给 internal/domain/novel
type RelationshipArcReview = noveldomain.RelationshipArcReview

// RelationshipBeatReport 委托给 internal/domain/novel
type RelationshipBeatReport = noveldomain.RelationshipBeatReport

// StyleConsistencyReview 委托给 internal/domain/novel
type StyleConsistencyReview = noveldomain.StyleConsistencyReview

// StyleConsistencyReport 委托给 internal/domain/novel
type StyleConsistencyReport = noveldomain.StyleConsistencyReport

// MotifContinuityReview 委托给 internal/domain/novel
type MotifContinuityReview = noveldomain.MotifContinuityReview

// MotifReport 委托给 internal/domain/novel
type MotifReport = noveldomain.MotifReport

// ChapterMotifReport 委托给 internal/domain/novel
type ChapterMotifReport = noveldomain.ChapterMotifReport

// MotifCoverageCell 委托给 internal/domain/novel
type MotifCoverageCell = noveldomain.MotifCoverageCell

// MotifArcPoint 委托给 internal/domain/novel
type MotifArcPoint = noveldomain.MotifArcPoint

// StructuralReview 委托给 internal/domain/novel
type StructuralReview = noveldomain.StructuralReview

// ChapterStructureReport 委托给 internal/domain/novel
type ChapterStructureReport = noveldomain.ChapterStructureReport

// StructuralActPoint 委托给 internal/domain/novel
type StructuralActPoint = noveldomain.StructuralActPoint

// StructuralStagePoint 委托给 internal/domain/novel
type StructuralStagePoint = noveldomain.StructuralStagePoint

// CharacterArcReview 委托给 internal/domain/novel
type CharacterArcReview = noveldomain.CharacterArcReview

// CharacterArcReport 委托给 internal/domain/novel
type CharacterArcReport = noveldomain.CharacterArcReport

// CharacterBeatReport 委托给 internal/domain/novel
type CharacterBeatReport = noveldomain.CharacterBeatReport

// CharacterGrowthPoint 委托给 internal/domain/novel
type CharacterGrowthPoint = noveldomain.CharacterGrowthPoint

// ForeshadowPayoffReview 委托给 internal/domain/novel
type ForeshadowPayoffReview = noveldomain.ForeshadowPayoffReview

// ForeshadowPayoffItem 委托给 internal/domain/novel
type ForeshadowPayoffItem = noveldomain.ForeshadowPayoffItem

// ForeshadowPayoffPoint 委托给 internal/domain/novel
type ForeshadowPayoffPoint = noveldomain.ForeshadowPayoffPoint

// PacingReview 委托给 internal/domain/novel
type PacingReview = noveldomain.PacingReview

// ChapterPacingReport 委托给 internal/domain/novel
type ChapterPacingReport = noveldomain.ChapterPacingReport

// PacingStreak 委托给 internal/domain/novel
type PacingStreak = noveldomain.PacingStreak

// RevisionPlan 委托给 internal/domain/novel
type RevisionPlan = noveldomain.RevisionPlan

// RevisionRound 委托给 internal/domain/novel
type RevisionRound = noveldomain.RevisionRound

// RevisionTask 委托给 internal/domain/novel
type RevisionTask = noveldomain.RevisionTask

// RevisionCategoryRank 委托给 internal/domain/novel
type RevisionCategoryRank = noveldomain.RevisionCategoryRank

// ChapterRepairBrief 委托给 internal/domain/novel
type ChapterRepairBrief = noveldomain.ChapterRepairBrief

// ChapterRiskSnapshot 委托给 internal/domain/novel
type ChapterRiskSnapshot = noveldomain.ChapterRiskSnapshot

// RevisionBaselineDiff 委托给 internal/domain/novel
type RevisionBaselineDiff = noveldomain.RevisionBaselineDiff

// RevisionRepairPackage 委托给 internal/domain/novel
type RevisionRepairPackage = noveldomain.RevisionRepairPackage

// WeakChapterRepairOrder 委托给 internal/domain/novel
type WeakChapterRepairOrder = noveldomain.WeakChapterRepairOrder

// WeakChapterRepairItem 委托给 internal/domain/novel
type WeakChapterRepairItem = noveldomain.WeakChapterRepairItem

// RevisionPromptBundle 委托给 internal/domain/novel
type RevisionPromptBundle = noveldomain.RevisionPromptBundle

// PostRevisionBaselineDiff 委托给 internal/domain/novel
type PostRevisionBaselineDiff = noveldomain.PostRevisionBaselineDiff

// SoftGateTarget 委托给 internal/domain/novel
type SoftGateTarget = noveldomain.SoftGateTarget

// SoftGateTargetMetric 委托给 internal/domain/novel
type SoftGateTargetMetric = noveldomain.SoftGateTargetMetric

// BuildPostRevisionBaselineDiff 委托给 internal/domain/novel
var BuildPostRevisionBaselineDiff = noveldomain.BuildPostRevisionBaselineDiff

// ChapterValidator 委托给 internal/domain/novel
type ChapterValidator = noveldomain.ChapterValidator
