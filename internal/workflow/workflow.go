package workflow

import (
	"time"
)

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
