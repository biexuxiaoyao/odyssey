package workflow

import (
	"time"

	"github.com/odyssey-ai/odyssey/internal/runtime"
)

// TaskInfo holds the task-level information needed for review gate decisions.
// It is returned by TaskStatusReader implementations.
//
// ArtifactHash and KnowledgeVersionID carry the current task's scope,
// which IsBlockedByReview compares against the review's scope to determine
// whether an approval is still authoritative.
type TaskInfo struct {
	Status            runtime.TaskStatus
	UpdatedAt         time.Time
	ArtifactHash      string // current artifact content hash; empty = not tracked
	KnowledgeVersionID string // current knowledge version; empty = not tracked
}

// ReviewScopeInfo carries the scope against which a review was conducted.
// When the current artifact hash and knowledge version match the review scope,
// the approval is authoritative regardless of timestamps.
type ReviewScopeInfo struct {
	ArtifactHash      string // hash of the reviewed artifact; empty = not tracked
	KnowledgeVersionID string // knowledge version at review time; empty = not tracked
}

// ReviewStatus holds review result info returned by ReviewStatusReader.
// If Status is empty, no review was found.
type ReviewStatus struct {
	Status     string     // "approved", "requested", "rejected", "needs_revision"
	ResolvedAt *time.Time // nil if not yet resolved
}

// IsBlockedByReview is the review gate check with optional scope-based
// authority detection. It returns true if the task should remain blocked.
//
// When scope info (reviewArtifactHash, reviewKnowledgeVersionID) is provided
// and matches the current task scope (taskArtifactHash, taskKnowledgeVersionID),
// the approval is considered authoritative even if timestamps suggest staleness.
// This tightens the legacy timestamp-only check to avoid over-blocking.
//
// If no scope info is provided (empty strings), the function falls back to
// the conservative timestamp-based check: task updated after review = stale.
func IsBlockedByReview(status string, reviewResolvedAt *time.Time, taskUpdatedAt time.Time,
	taskArtifactHash, taskKnowledgeVersionID string,
	reviewArtifactHash, reviewKnowledgeVersionID string) bool {
	switch status {
	case "":
		return true // no review found = blocked
	case "approved":
		// ── Scope-based authority check ──
		// When the review was conducted against specific artifact/knowledge scope,
		// and the current task scope matches exactly, the approval is authoritative
		// regardless of timestamps. This prevents over-blocking after e.g. a
		// process restart that updates UpdatedAt but does not change content.
		if reviewArtifactHash != "" && taskArtifactHash == reviewArtifactHash {
			return false // content unchanged, approval still valid
		}
		if reviewKnowledgeVersionID != "" && taskKnowledgeVersionID == reviewKnowledgeVersionID {
			return false // knowledge unchanged, approval still valid
		}
		if reviewResolvedAt == nil {
			return false // approved without timestamp — trust the status (legacy)
		}
		// Conservative fallback: if the task was updated after the review was
		// resolved, the approval may be stale (task re-executed after approval).
		return taskUpdatedAt.After(*reviewResolvedAt)
	case "requested", "rejected", "needs_revision", "expired", "cancelled":
		return true
	default:
		return true // unknown status = blocked
	}
}

type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusBlocked   Status = "blocked"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
	StatusCanceled  Status = "canceled"
)

type Workflow struct {
	ID          string                 `json:"id"`
	TemplateID  string                 `json:"templateId"`
	Status      Status                 `json:"status"`
	RootTaskIDs []string               `json:"rootTaskIds"`
	CreatedBy   string                 `json:"createdBy"`
	CreatedAt   time.Time              `json:"createdAt"`
	UpdatedAt   time.Time              `json:"updatedAt"`
	Context     map[string]interface{} `json:"context,omitempty"`
}

type EdgeType string

const (
	EdgeDependsOn    EdgeType = "depends_on"
	EdgeProducesFor  EdgeType = "produces_for"
	EdgeReviewBlocks EdgeType = "review_blocks"
	EdgeFallbackTo   EdgeType = "fallback_to"
)

type Edge struct {
	ID         string    `json:"id"`
	WorkflowID string    `json:"workflowId"`
	FromTaskID string    `json:"fromTaskId"`
	ToTaskID   string    `json:"toTaskId"`
	Type       EdgeType  `json:"type"`
	CreatedAt  time.Time `json:"createdAt"`
}

type TaskGraph struct {
	WorkflowID string `json:"workflowId"`
	Edges      []Edge `json:"edges"`
}

func (g *TaskGraph) UpstreamEdges(taskID string) []Edge {
	var result []Edge
	for _, e := range g.Edges {
		if e.ToTaskID == taskID {
			result = append(result, e)
		}
	}
	return result
}

func (g *TaskGraph) DownstreamEdges(taskID string) []Edge {
	var result []Edge
	for _, e := range g.Edges {
		if e.FromTaskID == taskID {
			result = append(result, e)
		}
	}
	return result
}

func (g *TaskGraph) Dependencies(taskID string) []string {
	var deps []string
	for _, e := range g.Edges {
		if e.ToTaskID == taskID && e.Type == EdgeDependsOn {
			deps = append(deps, e.FromTaskID)
		}
	}
	return deps
}

func (g *TaskGraph) FallbackTargets(taskID string) []string {
	var targets []string
	for _, e := range g.Edges {
		if e.FromTaskID == taskID && e.Type == EdgeFallbackTo {
			targets = append(targets, e.ToTaskID)
		}
	}
	return targets
}

type Progress struct {
	WorkflowID    string  `json:"workflowId"`
	TotalTasks    int     `json:"totalTasks"`
	PendingTasks  int     `json:"pendingTasks"`
	RunningTasks  int     `json:"runningTasks"`
	CompletedTasks int    `json:"completedTasks"`
	FailedTasks   int     `json:"failedTasks"`
	BlockedTasks  int     `json:"blockedTasks"`
	PercentDone   float64 `json:"percentDone"`
}
