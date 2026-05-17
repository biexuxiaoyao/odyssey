package artifact

import (
	"context"
	"time"
)

type ArtifactType string

const (
	TypeJSON      ArtifactType = "json"
	TypeDocument  ArtifactType = "document"
	TypeCodePatch ArtifactType = "code_patch"
	TypeImage     ArtifactType = "image"
	TypeAudio     ArtifactType = "audio"
	TypeVideo     ArtifactType = "video"
	TypeBinary    ArtifactType = "binary"
	TypeOther     ArtifactType = "other"
)

type Artifact struct {
	ID         string                 `json:"id"`
	TaskID     string                 `json:"taskId"`
	WorkflowID string                 `json:"workflowId,omitempty"`
	Type       ArtifactType           `json:"type"`
	Name       string                 `json:"name"`
	Path       string                 `json:"path"`
	Checksum   string                 `json:"checksum,omitempty"`
	SizeBytes  int64                  `json:"sizeBytes,omitempty"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
	CreatedAt  time.Time              `json:"createdAt"`
}

type CreateRequest struct {
	TaskID     string                 `json:"taskId"`
	WorkflowID string                 `json:"workflowId,omitempty"`
	Type       ArtifactType           `json:"type"`
	Name       string                 `json:"name"`
	Path       string                 `json:"path"`
	Checksum   string                 `json:"checksum,omitempty"`
	SizeBytes  int64                  `json:"sizeBytes,omitempty"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
}

type Store interface {
	NewID() string
	Create(ctx context.Context, artifact Artifact) error
	GetByID(ctx context.Context, id string) (Artifact, error)
	ListByTask(ctx context.Context, taskID string) ([]Artifact, error)
	ListByWorkflow(ctx context.Context, workflowID string) ([]Artifact, error)
	Delete(ctx context.Context, id string) error
}
