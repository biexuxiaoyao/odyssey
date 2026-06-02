// Package mediapack defines the V2 MediaPack contract for content-generation
// pipelines. It is intentionally separate from internal/pack to avoid
// conflicting with the existing lifecycle Pack interface.
//
// A MediaPack represents a self-contained content-generation unit that can
// fetch data, render artifacts, run quality checks, and handle revisions.
package mediapack

import (
	"context"
	"time"
)

// DataSource describes where and how to fetch input data for a MediaPack.
// It is intentionally generic — no chapter/character/novel hardcoding.
type DataSource struct {
	// ID uniquely identifies this data source within a pipeline run.
	ID string `json:"id"`

	// Kind classifies the source type (e.g. "event-log", "summary-db", "api").
	Kind string `json:"kind"`

	// Labels carry optional key-value metadata for routing and filtering.
	Labels map[string]string `json:"labels,omitempty"`

	// RawConfig carries source-specific configuration as opaque bytes.
	RawConfig []byte `json:"raw_config,omitempty"`
}

// DataItem is a single piece of data fetched from a DataSource.
type DataItem struct {
	// SourceID links back to the DataSource that produced this item.
	SourceID string `json:"source_id"`

	// Payload is the raw content.
	Payload []byte `json:"payload"`

	// ContentType hints at the payload format (e.g. "text/plain", "application/json").
	ContentType string `json:"content_type,omitempty"`

	// FetchedAt records when this item was retrieved.
	FetchedAt time.Time `json:"fetched_at"`
}

// Artifact is the rendered output of a MediaPack.
type Artifact struct {
	// ID uniquely identifies this artifact version.
	ID string `json:"id"`

	// Kind classifies the artifact type (e.g. "outline", "script", "storyboard").
	Kind string `json:"kind"`

	// Version is a monotonically increasing revision number.
	Version int `json:"version"`

	// Content is the rendered output.
	Content []byte `json:"content"`

	// ContentType hints at the format (e.g. "text/markdown", "application/json").
	ContentType string `json:"content_type,omitempty"`

	// RenderedAt records when this artifact was produced.
	RenderedAt time.Time `json:"rendered_at"`

	// Metadata carries optional key-value annotations.
	Metadata map[string]string `json:"metadata,omitempty"`
}

// Severity classifies the importance of a quality finding.
type Severity string

const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// QualityFinding is a single issue discovered during quality checks.
type QualityFinding struct {
	// ID uniquely identifies this finding.
	ID string `json:"id"`

	// CheckName identifies which check produced this finding.
	CheckName string `json:"check_name"`

	// Severity indicates how serious the finding is.
	Severity Severity `json:"severity"`

	// Message describes the finding in human-readable form.
	Message string `json:"message"`

	// Detail carries optional structured detail (JSON).
	Detail []byte `json:"detail,omitempty"`
}

// RevisionAction describes what kind of revision to apply.
type RevisionAction string

const (
	RevisionActionRewrite RevisionAction = "rewrite"
	RevisionActionAppend  RevisionAction = "append"
	RevisionActionReplace RevisionAction = "replace"
	RevisionActionDelete  RevisionAction = "delete"
)

// RevisionHandler is a named function that can revise an Artifact based on
// quality findings. Implementations should be idempotent.
type RevisionHandler struct {
	// Name uniquely identifies this handler.
	Name string `json:"name"`

	// Action describes what kind of revision this handler performs.
	Action RevisionAction `json:"action"`

	// Apply executes the revision. It receives the current artifact and the
	// quality findings that triggered the revision, and returns the revised
	// artifact or an error.
	Apply func(ctx context.Context, current Artifact, findings []QualityFinding) (Artifact, error)
}

// ConvergenceCriteria defines when the revision loop should stop.
type ConvergenceCriteria struct {
	// MaxRounds is the maximum number of revision rounds before giving up.
	// Zero means no limit (caller must enforce externally).
	MaxRounds int `json:"max_rounds"`

	// MaxSeverity is the highest severity that is tolerated. Findings at or
	// above this severity will block convergence.
	MaxSeverity Severity `json:"max_severity"`

	// MinPassRate is the minimum fraction of checks that must pass (0.0–1.0).
	MinPassRate float64 `json:"min_pass_rate"`
}

// MediaPack defines the V2 content-generation contract. It is intentionally
// separate from the lifecycle pack.Pack interface to avoid semantic conflicts.
//
// Implementations should be self-contained: given a DataSource, a MediaPack
// fetches data, renders an Artifact, checks quality, and optionally revises
// until convergence criteria are met.
type MediaPack interface {
	// Name returns the human-readable name of this pack.
	Name() string

	// Version returns the semantic version of this pack.
	Version() string

	// FetchData retrieves data items from the given data source.
	FetchData(ctx context.Context, source DataSource) ([]DataItem, error)

	// Render produces an Artifact from the fetched data items.
	Render(ctx context.Context, items []DataItem) (Artifact, error)

	// QualityChecks runs all quality checks against the artifact and returns
	// any findings.
	QualityChecks(ctx context.Context, artifact Artifact) ([]QualityFinding, error)

	// RevisionHandlers returns the ordered list of revision handlers available
	// for this pack. The caller iterates through them based on findings.
	RevisionHandlers() []RevisionHandler

	// ConvergenceCriteria returns the criteria that determine when the
	// revision loop has converged.
	ConvergenceCriteria() ConvergenceCriteria
}
