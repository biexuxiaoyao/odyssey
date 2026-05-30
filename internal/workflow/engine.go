package workflow

import (
	"context"
	"fmt"
	"time"

	"github.com/odyssey-ai/odyssey/internal/runtime"
)

type CreateWorkflowRequest struct {
	TemplateID  string                 `json:"templateId"`
	RootTaskIDs []string               `json:"rootTaskIds"`
	CreatedBy   string                 `json:"createdBy"`
	Context     map[string]interface{} `json:"context,omitempty"`
}

type AddEdgeRequest struct {
	FromTaskID string  `json:"fromTaskId"`
	ToTaskID   string  `json:"toTaskId"`
	Type       EdgeType `json:"type"`
}

type IDGenerator interface {
	NewID(prefix string) string
}

// ReviewStatusInfo carries the full review status data returned by ReviewStatusReader.
type ReviewStatusInfo struct {
	Status     string     // "approved", "requested", etc.; empty = no review
	ResolvedAt *time.Time // nil if not yet resolved
	ArtifactHash      string // hash of the reviewed artifact; empty = not tracked
	KnowledgeVersionID string // knowledge version at review time; empty = not tracked
}

// ReviewStatusReader is a minimal interface for reading review status,
// used by the engine to determine if review_blocks edges are blocking.
// Implementations live outside the workflow package (e.g., runtime, CLI).
type ReviewStatusReader interface {
	// LatestReviewStatus returns status, resolved-at, and scope info
	// for the most recent review of a task. Returns ("", nil, ...) if
	// no review exists.
	LatestReviewStatus(ctx context.Context, taskID string) (string, *time.Time, string, string, error)
}

type Engine struct {
	store     Store
	clock     func() time.Time
	taskSvc   TaskStatusReader
	reviewSvc ReviewStatusReader
	ids       IDGenerator
}

type TaskStatusReader interface {
	GetTaskStatus(ctx context.Context, taskID string) (runtime.TaskStatus, error)
	// GetTaskInfo returns extended task information including UpdatedAt.
	// This is used by the review gate to detect stale approvals.
	GetTaskInfo(ctx context.Context, taskID string) (TaskInfo, error)
}

// NewEngine creates a workflow engine. reviewSvc is optional; if nil,
// ResolveReviewBlocks will only check edge existence (legacy behavior).
func NewEngine(store Store, taskSvc TaskStatusReader, reviewSvc ...ReviewStatusReader) *Engine {
	e := &Engine{
		store:   store,
		clock:   time.Now,
		taskSvc: taskSvc,
		ids:     store,
	}
	if len(reviewSvc) > 0 && reviewSvc[0] != nil {
		e.reviewSvc = reviewSvc[0]
	}
	return e
}

func (e *Engine) CreateWorkflow(ctx context.Context, req CreateWorkflowRequest) (Workflow, error) {
	now := e.clock()
	wf := Workflow{
		ID:          e.ids.NewID("wf"),
		TemplateID:  req.TemplateID,
		Status:      StatusPending,
		RootTaskIDs: req.RootTaskIDs,
		CreatedBy:   req.CreatedBy,
		CreatedAt:   now,
		UpdatedAt:   now,
		Context:     req.Context,
	}
	if wf.Context == nil {
		wf.Context = make(map[string]interface{})
	}
	if err := e.store.CreateWorkflow(ctx, wf); err != nil {
		return Workflow{}, err
	}
	return wf, nil
}

func (e *Engine) GetWorkflow(ctx context.Context, id string) (Workflow, error) {
	return e.store.GetWorkflow(ctx, id)
}

func (e *Engine) ListWorkflows(ctx context.Context) ([]Workflow, error) {
	return e.store.ListWorkflows(ctx)
}

func (e *Engine) AddEdge(ctx context.Context, workflowID string, req AddEdgeRequest) (Edge, error) {
	now := e.clock()
	edge := Edge{
		ID:         e.ids.NewID("edge"),
		WorkflowID: workflowID,
		FromTaskID: req.FromTaskID,
		ToTaskID:   req.ToTaskID,
		Type:       req.Type,
		CreatedAt:  now,
	}
	if err := e.store.AddEdge(ctx, edge); err != nil {
		return Edge{}, err
	}
	return edge, nil
}

func (e *Engine) GetGraph(ctx context.Context, workflowID string) (TaskGraph, error) {
	return e.store.GetGraph(ctx, workflowID)
}

func (e *Engine) ComputeProgress(ctx context.Context, workflowID string) (Progress, error) {
	wf, err := e.store.GetWorkflow(ctx, workflowID)
	if err != nil {
		return Progress{}, err
	}

	graph, err := e.store.GetGraph(ctx, workflowID)
	if err != nil {
		return Progress{}, err
	}

	taskIDs := collectTaskIDs(wf, graph)
	progress := Progress{
		WorkflowID: workflowID,
		TotalTasks: len(taskIDs),
	}

	for _, taskID := range taskIDs {
		status, err := e.taskSvc.GetTaskStatus(ctx, taskID)
		if err != nil {
			progress.PendingTasks++
			continue
		}
		switch status {
		case runtime.TaskStatusPending:
			progress.PendingTasks++
		case runtime.TaskStatusRunning:
			progress.RunningTasks++
		case runtime.TaskStatusDone:
			progress.CompletedTasks++
		case runtime.TaskStatusFailed:
			progress.FailedTasks++
		case runtime.TaskStatusPaused:
			progress.BlockedTasks++
		default:
			progress.PendingTasks++
		}
	}

	if progress.TotalTasks > 0 {
		progress.PercentDone = float64(progress.CompletedTasks) / float64(progress.TotalTasks) * 100
	}

	return progress, nil
}

func (e *Engine) IsUnblocked(ctx context.Context, workflowID string, taskID string) (bool, error) {
	graph, err := e.store.GetGraph(ctx, workflowID)
	if err != nil {
		return false, err
	}

	deps := graph.Dependencies(taskID)
	if len(deps) == 0 {
		return true, nil
	}

	for _, depID := range deps {
		status, err := e.taskSvc.GetTaskStatus(ctx, depID)
		if err != nil {
			return false, nil
		}
		if status != runtime.TaskStatusDone {
			return false, nil
		}
	}
	return true, nil
}

type UnblockResult struct {
	NewlyUnblocked []string
	StillBlocked   []string
}

func (e *Engine) ResolveUnblockedTasks(ctx context.Context, workflowID string) (*UnblockResult, error) {
	graph, err := e.store.GetGraph(ctx, workflowID)
	if err != nil {
		return nil, err
	}

	wf, err := e.store.GetWorkflow(ctx, workflowID)
	if err != nil {
		return nil, err
	}

	taskIDs := collectTaskIDs(wf, graph)
	result := &UnblockResult{}

	for _, taskID := range taskIDs {
		deps := graph.Dependencies(taskID)
		if len(deps) == 0 {
			continue
		}

		status, err := e.taskSvc.GetTaskStatus(ctx, taskID)
		if err != nil {
			result.StillBlocked = append(result.StillBlocked, taskID)
			continue
		}

		if status != runtime.TaskStatusPending {
			continue
		}

		allDone := true
		for _, depID := range deps {
			depStatus, err := e.taskSvc.GetTaskStatus(ctx, depID)
			if err != nil || depStatus != runtime.TaskStatusDone {
				allDone = false
				break
			}
		}

		if allDone {
			result.NewlyUnblocked = append(result.NewlyUnblocked, taskID)
		} else {
			result.StillBlocked = append(result.StillBlocked, taskID)
		}
	}

	return result, nil
}

type ReviewBlockResult struct {
	BlockedTasks []string
	FreeTasks    []string
}

// ReviewBlockInfo gives a per-task snapshot of review block status for CLI visibility.
type ReviewBlockInfo struct {
	TaskID       string `json:"taskId"`
	ReviewStatus string `json:"reviewStatus,omitempty"` // empty means no review found
	Blocked      bool   `json:"blocked"`
	BlockedReason string `json:"blockedReason,omitempty"`
}

// GetReviewBlockInfo returns review block details for every task that has a
// review_blocks edge upstream.
func (e *Engine) GetReviewBlockInfo(ctx context.Context, workflowID string) ([]ReviewBlockInfo, error) {
	graph, err := e.store.GetGraph(ctx, workflowID)
	if err != nil {
		return nil, err
	}

	wf, err := e.store.GetWorkflow(ctx, workflowID)
	if err != nil {
		return nil, err
	}

	taskIDs := collectTaskIDs(wf, graph)
	var info []ReviewBlockInfo

	for _, taskID := range taskIDs {
		hasReviewEdge := false
		for _, edge := range graph.UpstreamEdges(taskID) {
			if edge.Type == EdgeReviewBlocks {
				hasReviewEdge = true
				break
			}
		}
		if !hasReviewEdge {
			continue
		}

		entry := ReviewBlockInfo{TaskID: taskID}
		if e.reviewSvc != nil {
			status, resolvedAt, artHash, kvID, err := e.reviewSvc.LatestReviewStatus(ctx, taskID)
			if err != nil || status == "" {
				entry.ReviewStatus = status
				entry.Blocked = true
				entry.BlockedReason = "no review found"
			} else {
				entry.ReviewStatus = status

				// Get task info for scope-based staleness check.
				taskUpdatedAt := time.Time{}
				taskArtHash := ""
				taskKvID := ""
				if taskInfo, tiErr := e.taskSvc.GetTaskInfo(ctx, taskID); tiErr == nil {
					taskUpdatedAt = taskInfo.UpdatedAt
					taskArtHash = taskInfo.ArtifactHash
					taskKvID = taskInfo.KnowledgeVersionID
				}

				blocked := IsBlockedByReview(status, resolvedAt, taskUpdatedAt, taskArtHash, taskKvID, artHash, kvID)
				entry.Blocked = blocked
				if blocked {
					if status == "approved" && resolvedAt != nil && taskUpdatedAt.After(*resolvedAt) {
						entry.BlockedReason = "stale approval (task updated after review)"
					} else {
						entry.BlockedReason = fmt.Sprintf("review status: %s", status)
					}
				}
			}
		} else {
			entry.Blocked = true
			entry.BlockedReason = "review_blocks edge (no review reader)"
		}
		info = append(info, entry)
	}

	return info, nil
}

// ProgressReviewBlockSummary is attached to Progress for CLI visibility.
type ProgressReviewBlockSummary struct {
	ReviewBlocked int `json:"reviewBlocked"`
	AwaitingReview int `json:"awaitingReview"` // review requested but not yet approved/rejected
}

// ComputeProgressReviewBlocks extends ComputeProgress with review block counts.
func (e *Engine) ComputeProgressReviewBlocks(ctx context.Context, workflowID string) (Progress, *ProgressReviewBlockSummary, error) {
	progress, err := e.ComputeProgress(ctx, workflowID)
	if err != nil {
		return Progress{}, nil, err
	}

	summary := &ProgressReviewBlockSummary{}
	if e.reviewSvc == nil {
		return progress, summary, nil
	}

	info, err := e.GetReviewBlockInfo(ctx, workflowID)
	if err != nil {
		return progress, summary, nil // non-fatal: still return progress
	}

	for _, ri := range info {
		if ri.Blocked {
			summary.ReviewBlocked++
		}
		if ri.ReviewStatus == "requested" {
			summary.AwaitingReview++
		}
	}

	return progress, summary, nil
}

// ResolveReviewBlocks determines which tasks are blocked by review edges.
// When a ReviewStatusReader is configured, it reads the actual latest review
// status using the conservative IsBlockedByReview gate which considers stale
// approvals (task updated after review approved). Without a reader, it falls
// back to edge existence (legacy behavior — all tasks with review edges are
// blocked).
func (e *Engine) ResolveReviewBlocks(ctx context.Context, workflowID string) (*ReviewBlockResult, error) {
	graph, err := e.store.GetGraph(ctx, workflowID)
	if err != nil {
		return nil, err
	}

	wf, err := e.store.GetWorkflow(ctx, workflowID)
	if err != nil {
		return nil, err
	}

	taskIDs := collectTaskIDs(wf, graph)
	result := &ReviewBlockResult{}

	for _, taskID := range taskIDs {
		hasReviewEdge := false
		for _, edge := range graph.UpstreamEdges(taskID) {
			if edge.Type == EdgeReviewBlocks {
				hasReviewEdge = true
				break
			}
		}
		if !hasReviewEdge {
			result.FreeTasks = append(result.FreeTasks, taskID)
			continue
		}

		// With a review status reader, query the actual review state.
		if e.reviewSvc != nil {
			status, resolvedAt, artHash, kvID, err := e.reviewSvc.LatestReviewStatus(ctx, taskID)
			if err != nil || status == "" {
				// No review found or error — treat as blocked.
				result.BlockedTasks = append(result.BlockedTasks, taskID)
				continue
			}

			// Get task info for scope-based staleness check.
			taskUpdatedAt := time.Time{}
			taskArtHash := ""
			taskKvID := ""
			if taskInfo, tiErr := e.taskSvc.GetTaskInfo(ctx, taskID); tiErr == nil {
				taskUpdatedAt = taskInfo.UpdatedAt
				taskArtHash = taskInfo.ArtifactHash
				taskKvID = taskInfo.KnowledgeVersionID
			}

			if IsBlockedByReview(status, resolvedAt, taskUpdatedAt, taskArtHash, taskKvID, artHash, kvID) {
				result.BlockedTasks = append(result.BlockedTasks, taskID)
			} else {
				result.FreeTasks = append(result.FreeTasks, taskID)
			}
		} else {
			// Legacy mode: edge existence = blocked.
			result.BlockedTasks = append(result.BlockedTasks, taskID)
		}
	}

	return result, nil
}

func (e *Engine) UpdateWorkflowStatus(ctx context.Context, workflowID string) (Workflow, error) {
	progress, err := e.ComputeProgress(ctx, workflowID)
	if err != nil {
		return Workflow{}, err
	}

	wf, err := e.store.GetWorkflow(ctx, workflowID)
	if err != nil {
		return Workflow{}, err
	}

	newStatus := wf.Status
	switch {
	case progress.FailedTasks > 0:
		newStatus = StatusFailed
	case progress.CompletedTasks == progress.TotalTasks && progress.TotalTasks > 0:
		newStatus = StatusCompleted
	case progress.RunningTasks > 0:
		newStatus = StatusRunning
	case progress.BlockedTasks > 0:
		newStatus = StatusBlocked
	default:
		newStatus = StatusPending
	}

	// ── Review gate integration ──
	// When a ReviewStatusReader is configured, check whether any task
	// with a review_blocks edge is not approved. If so, the workflow
	// is blocked regardless of task-progress status.
	// This does not override terminal statuses (failed/completed).
	if e.reviewSvc != nil && newStatus != StatusFailed && newStatus != StatusCompleted {
		reviewResult, err := e.ResolveReviewBlocks(ctx, workflowID)
		if err == nil && len(reviewResult.BlockedTasks) > 0 {
			newStatus = StatusBlocked
		}
	}

	if newStatus != wf.Status {
		wf.Status = newStatus
		wf.UpdatedAt = e.clock()
		if err := e.store.UpdateWorkflow(ctx, wf); err != nil {
			return Workflow{}, err
		}
	}

	return wf, nil
}

func (e *Engine) FallbackTargets(ctx context.Context, workflowID string, taskID string) ([]string, error) {
	graph, err := e.store.GetGraph(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	return graph.FallbackTargets(taskID), nil
}

func collectTaskIDs(wf Workflow, graph TaskGraph) []string {
	seen := make(map[string]bool)
	var result []string

	for _, id := range wf.RootTaskIDs {
		if !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}

	for _, edge := range graph.Edges {
		// review_blocks edges may use a synthetic review node as FromTaskID.
		// That node is not an executable workflow task and should not affect
		// progress/status aggregation.
		if edge.Type != EdgeReviewBlocks && !seen[edge.FromTaskID] {
			seen[edge.FromTaskID] = true
			result = append(result, edge.FromTaskID)
		}
		if !seen[edge.ToTaskID] {
			seen[edge.ToTaskID] = true
			result = append(result, edge.ToTaskID)
		}
	}

	if len(result) == 0 {
		return []string{}
	}
	return result
}

func (e *Engine) DeleteWorkflow(ctx context.Context, id string) error {
	return e.store.DeleteWorkflow(ctx, id)
}

func (e *Engine) RemoveEdge(ctx context.Context, edgeID string) error {
	return e.store.RemoveEdge(ctx, edgeID)
}

func (e *Engine) ValidateGraph(ctx context.Context, workflowID string) error {
	graph, err := e.store.GetGraph(ctx, workflowID)
	if err != nil {
		return err
	}

	visited := make(map[string]bool)
	var visit func(taskID string) error
	visit = func(taskID string) error {
		if visited[taskID] {
			return fmt.Errorf("cycle detected at task %q", taskID)
		}
		visited[taskID] = true
		for _, edge := range graph.DownstreamEdges(taskID) {
			if edge.Type == EdgeDependsOn {
				if err := visit(edge.ToTaskID); err != nil {
					return err
				}
			}
		}
		delete(visited, taskID)
		return nil
	}

	wf, err := e.store.GetWorkflow(ctx, workflowID)
	if err != nil {
		return err
	}
	for _, id := range wf.RootTaskIDs {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}
