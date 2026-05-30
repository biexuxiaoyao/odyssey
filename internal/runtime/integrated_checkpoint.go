package runtime

import (
	"context"

	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/checkpoint"
)

// CreateCheckpointWithKnowledge creates a checkpoint including knowledge version.
func (r *IntegratedRuntime) CreateCheckpointWithKnowledge(ctx context.Context, taskID, state string, knowledgeVersionID string) (*checkpoint.Checkpoint, error) {
	cp, err := r.newCheckpointWithTaskID(ctx, taskID, checkpoint.AfterTransition, state)
	if err != nil {
		return nil, err
	}

	if r.config.EnableKnowledge && knowledgeVersionID != "" {
		cp.KnowledgeVersion = knowledgeVersionID
	}

	if err := r.checkpoints.CreateCheckpoint(ctx, cp); err != nil {
		return nil, err
	}

	r.RecordCheckpointCreated()
	r.LogTaskAction(ctx, audit.ActionCheckpointCreate, "system", taskID, nil, map[string]interface{}{
		"checkpoint_id":     cp.ID,
		"state":             state,
		"knowledge_version": knowledgeVersionID,
	})

	return &cp, nil
}
