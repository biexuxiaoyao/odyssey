package runtime

import (
	"context"
	"fmt"
	"time"

	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/events"
)

func (r *IntegratedRuntime) initArtifacts() {
	if !r.config.EnableArtifacts {
		return
	}
	if r.artifactStore == nil {
		r.artifactStore = artifact.NewMemoryStore()
	}
}

func (r *IntegratedRuntime) GetArtifactStore() artifact.Store {
	return r.artifactStore
}

func (r *IntegratedRuntime) CreateArtifact(ctx context.Context, req artifact.CreateRequest) (artifact.Artifact, error) {
	if r.artifactStore == nil {
		return artifact.Artifact{}, fmt.Errorf("artifact store not initialized")
	}

	a := artifact.Artifact{
		ID:         r.artifactStore.NewID(),
		TaskID:     req.TaskID,
		WorkflowID: req.WorkflowID,
		Type:       req.Type,
		Name:       req.Name,
		Path:       req.Path,
		Checksum:   req.Checksum,
		SizeBytes:  req.SizeBytes,
		Metadata:   req.Metadata,
		CreatedAt:  time.Now().UTC(),
	}
	if a.Metadata == nil {
		a.Metadata = make(map[string]interface{})
	}

	if err := r.artifactStore.Create(ctx, a); err != nil {
		return artifact.Artifact{}, err
	}

	r.emitArtifactEvent(a)

	return a, nil
}

func (r *IntegratedRuntime) ListArtifactsForTask(ctx context.Context, taskID string) ([]artifact.Artifact, error) {
	if r.artifactStore == nil {
		return nil, nil
	}
	return r.artifactStore.ListByTask(ctx, taskID)
}

func (r *IntegratedRuntime) ListArtifactsForWorkflow(ctx context.Context, workflowID string) ([]artifact.Artifact, error) {
	if r.artifactStore == nil {
		return nil, nil
	}
	return r.artifactStore.ListByWorkflow(ctx, workflowID)
}

func (r *IntegratedRuntime) GetArtifactByID(ctx context.Context, id string) (artifact.Artifact, error) {
	if r.artifactStore == nil {
		return artifact.Artifact{}, fmt.Errorf("artifact store not initialized")
	}
	return r.artifactStore.GetByID(ctx, id)
}

func (r *IntegratedRuntime) emitArtifactEvent(a artifact.Artifact) {
	payload := map[string]string{
		"artifactId": a.ID,
		"taskId":     a.TaskID,
		"type":       string(a.Type),
		"name":       a.Name,
	}
	if a.Checksum != "" {
		payload["checksum"] = a.Checksum
	}
	if a.WorkflowID != "" {
		payload["workflowId"] = a.WorkflowID
	}

	r.GetStore().AppendEvent(context.Background(), r.newEvent(context.Background(), a.TaskID, events.ArtifactCreated, payload))
}
