package plugins

import (
	"context"
	"sync"

	"github.com/odyssey-ai/odyssey/internal/fsm"
)

// Manifest describes a plugin's identity.
type Manifest struct {
	ID          string
	Name        string
	Version     string
	Description string
}

// ArtifactRef is a lightweight reference to an artifact, safe for plugin-facing
// contexts. It avoids importing the full artifact package into the plugin contract.
type ArtifactRef struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	TaskID string `json:"taskId"`
}

// ReviewRef is a lightweight reference to a review decision, safe for plugin-facing
// contexts. It avoids importing the full review package into the plugin contract.
type ReviewRef struct {
	ID     string `json:"id"`
	TaskID string `json:"taskId"`
	Status string `json:"status"` // "requested", "approved", "rejected", etc.
}

// ArtifactClient is a minimal query interface for artifacts in plugin execution
// context. Implementations live in the runtime layer.
type ArtifactClient interface {
	ListByTask(ctx context.Context, taskID string) ([]ArtifactRef, error)
}

// ArtifactWriter extends ArtifactClient with the ability to create artifacts.
// Plugins that need to produce output artifacts should use this interface.
type ArtifactWriter interface {
	ArtifactClient
	CreateArtifact(ctx context.Context, name, mediaType string, data []byte) (ArtifactRef, error)
}

// ReviewClient is a minimal query interface for reviews in plugin execution
// context. Implementations live in the runtime layer.
type ReviewClient interface {
	ListByTask(ctx context.Context, taskID string) ([]ReviewRef, error)
}

// nilArtifactClient is a safe default that returns empty results.
type nilArtifactClient struct{}

func (nilArtifactClient) ListByTask(_ context.Context, _ string) ([]ArtifactRef, error) {
	return nil, nil
}

// nilReviewClient is a safe default that returns empty results.
type nilReviewClient struct{}

func (nilReviewClient) ListByTask(_ context.Context, _ string) ([]ReviewRef, error) {
	return nil, nil
}

// ExecutionContext is the runtime contract visible to every plugin execution.
// It carries workflow-aware context, artifact/review clients, and task state.
// All fields may be zero-valued when the runtime does not have the information;
// plugins should handle nil clients gracefully.
type ExecutionContext struct {
	WorkflowID string
	TaskID     string
	State      string
	Input      map[string]string
	TaskContext map[string]interface{}
	Artifacts  ArtifactClient
	Reviews    ReviewClient
}

// EnsureDefaults populates nil clients with safe no-op implementations so that
// plugins never need to nil-check the client fields.
func (ec *ExecutionContext) EnsureDefaults() {
	if ec.Artifacts == nil {
		ec.Artifacts = nilArtifactClient{}
	}
	if ec.Reviews == nil {
		ec.Reviews = nilReviewClient{}
	}
}

type Plugin interface {
	Manifest() Manifest
	Definition() fsm.Definition
	Execute(context.Context, ExecutionContext) error
}

var registry = struct {
	sync.RWMutex
	plugins map[string]Plugin
}{
	plugins: map[string]Plugin{},
}

func Register(plugin Plugin) {
	if plugin == nil {
		return
	}
	registry.Lock()
	defer registry.Unlock()
	registry.plugins[plugin.Manifest().ID] = plugin
}

func Lookup(id string) Plugin {
	registry.RLock()
	defer registry.RUnlock()
	return registry.plugins[id]
}
