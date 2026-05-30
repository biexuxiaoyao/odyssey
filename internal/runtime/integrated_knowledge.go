package runtime

import (
	"context"
	"fmt"

	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/knowledge"
)

// === Knowledge Layer ===

func (r *IntegratedRuntime) initKnowledge() {
	// Create knowledge store backed by the main store
	// In production, this would be a separate store
	r.knowledge = knowledge.NewManager(knowledge.NewMemoryStore())
}

func (r *IntegratedRuntime) CreateKnowledgeSnapshot(ctx context.Context, taskID string, writes []knowledge.Write) (*knowledge.Version, error) {
	if !r.config.EnableKnowledge {
		return nil, nil
	}

	// Get current knowledge version for this task
	var currentVersion string
	if latest, err := r.knowledge.GetLatestVersion(ctx, taskID); err == nil {
		currentVersion = latest.ID
	}

	req := knowledge.WriteRequest{
		TaskID:         taskID,
		PluginID:       "", // Set by caller
		CurrentVersion: currentVersion,
		Writes:         writes,
	}

	schema := r.config.KnowledgeSchema
	if schema == nil {
		schema = &knowledge.Schema{Version: "1.0"}
	}

	version, err := r.knowledge.CreateSnapshot(ctx, req, *schema)
	if err != nil {
		return nil, err
	}

	// Record audit
	if r.auditor != nil {
		_ = r.auditor.LogActionWithTask(ctx, audit.ActionKnowledgeWrite, "system", fmt.Sprintf("knowledge:%s", version.ID), taskID, nil, map[string]interface{}{
			"version_id":  version.ID,
			"write_count": len(writes),
		})
	}

	// Record metric
	if r.metrics != nil {
		r.metrics.GetOrCreateCounter("knowledge_snapshots_created").Inc(nil)
	}

	return version, nil
}

func (r *IntegratedRuntime) GetKnowledgeSnapshot(ctx context.Context, versionID string) (*knowledge.Snapshot, error) {
	if !r.config.EnableKnowledge {
		return nil, nil
	}
	return r.knowledge.GetSnapshot(ctx, versionID)
}

func (r *IntegratedRuntime) NewKnowledgeContext(versionID string) *knowledge.KnowledgeContext {
	return r.knowledge.NewKnowledgeContext(versionID, true)
}

func (r *IntegratedRuntime) GetLatestKnowledgeVersion(ctx context.Context, taskID string) (*knowledge.Version, error) {
	if !r.config.EnableKnowledge {
		return nil, nil
	}
	version, err := r.knowledge.GetLatestVersion(ctx, taskID)
	if err != nil {
		return nil, err
	}
	return &version, nil
}

func (r *IntegratedRuntime) GetKnowledgeManager() *knowledge.Manager {
	return r.knowledge
}

// ApplyKnowledgeWrites is a convenience wrapper that delegates to CreateKnowledgeSnapshot.
// Deprecated: callers should use CreateKnowledgeSnapshot directly.
func (r *IntegratedRuntime) ApplyKnowledgeWrites(ctx context.Context, taskID string, writes []knowledge.Write) (*knowledge.Version, error) {
	if !r.config.EnableKnowledge || len(writes) == 0 {
		return nil, nil
	}
	return r.CreateKnowledgeSnapshot(ctx, taskID, writes)
}
