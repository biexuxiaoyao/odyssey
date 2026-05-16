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

type Engine struct {
	store   Store
	clock   func() time.Time
	taskSvc TaskStatusReader
	ids     IDGenerator
}

type TaskStatusReader interface {
	GetTaskStatus(ctx context.Context, taskID string) (runtime.TaskStatus, error)
}

func NewEngine(store Store, taskSvc TaskStatusReader) *Engine {
	return &Engine{
		store:   store,
		clock:   time.Now,
		taskSvc: taskSvc,
		ids:     store,
	}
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
		hasReviewBlock := false
		for _, edge := range graph.UpstreamEdges(taskID) {
			if edge.Type == EdgeReviewBlocks {
				hasReviewBlock = true
				break
			}
		}
		if hasReviewBlock {
			result.BlockedTasks = append(result.BlockedTasks, taskID)
		} else {
			result.FreeTasks = append(result.FreeTasks, taskID)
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
		if !seen[edge.FromTaskID] {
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
