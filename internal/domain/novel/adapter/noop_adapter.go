package adapter

import (
	"context"
	"encoding/json"
)

// NoopWorldEngineProvider 是 WorldEngineProvider 的空实现，
// 所有方法返回 nil/零值。用于测试和非小说场景。
type NoopWorldEngineProvider struct{}

func (n *NoopWorldEngineProvider) Initialize(ctx context.Context) (*WorldInitResult, error) {
	return nil, nil
}

func (n *NoopWorldEngineProvider) QueryForbiddenFacts(ctx context.Context, characterIDs []string) ([]ForbiddenFact, error) {
	return nil, nil
}

func (n *NoopWorldEngineProvider) QueryWorldSnapshot(ctx context.Context, chapterNum int, povIDs []string) (*WorldSnapshot, error) {
	return nil, nil
}

func (n *NoopWorldEngineProvider) CommitUnderwaterEvents(ctx context.Context, events []map[string]interface{}) error {
	return nil
}

func (n *NoopWorldEngineProvider) GenerateNPCTimeline(ctx context.Context, chapterNum int) (*NPCTimelineResult, error) {
	return nil, nil
}

func (n *NoopWorldEngineProvider) QueryCognitiveContext(ctx context.Context, povIDs []string, chapterNum int) string {
	return ""
}

func (n *NoopWorldEngineProvider) RunFlashbackCandidates(ctx context.Context, chapterNum int) string {
	return ""
}

func (n *NoopWorldEngineProvider) RunDreamContext(ctx context.Context, chapterNum int) string {
	return ""
}

func (n *NoopWorldEngineProvider) RunChapterHealthCheck(ctx context.Context, chapterNum int) string {
	return ""
}

func (n *NoopWorldEngineProvider) GenerateCorrections(ctx context.Context, auditJSON string) string {
	return ""
}

func (n *NoopWorldEngineProvider) RunNovelClosureCheck(ctx context.Context) ([]ClosureFinding, error) {
	return nil, nil
}

func (n *NoopWorldEngineProvider) RunFinalAudit(ctx context.Context) (*WEAuditResult, error) {
	return nil, nil
}

// ── P1 methods ──

func (n *NoopWorldEngineProvider) RunNPCDecision(ctx context.Context, npcID string, tick int, worldID string) (*NPCDecisionResult, error) {
	return nil, nil
}

func (n *NoopWorldEngineProvider) RunFourthWallStatus(ctx context.Context, mode string) (*FourthWallStatus, error) {
	return nil, nil
}

func (n *NoopWorldEngineProvider) RunDensityReport(ctx context.Context, worldID string) (*DensityReport, error) {
	return nil, nil
}

func (n *NoopWorldEngineProvider) RunGoalList(ctx context.Context, worldID string) ([]GoalStatus, error) {
	return nil, nil
}

func (n *NoopWorldEngineProvider) RunEntityProjection(ctx context.Context, entityID string, tick int) (*EntityProjectionResult, error) {
	return nil, nil
}

func (n *NoopWorldEngineProvider) RunEvalP1_5(ctx context.Context, runs int, world string) (json.RawMessage, error) {
	return nil, nil
}
