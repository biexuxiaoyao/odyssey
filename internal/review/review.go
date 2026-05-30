package review

import (
	"context"
	"time"
)

// ReviewScope captures the exact artifact/knowledge version that a review
// was conducted against. When the scope matches the current task state,
// the review is considered authoritative and does not require re-review.
// An empty ReviewScope means "scope not tracked" — falls back to legacy
// timestamp-based staleness detection.
type ReviewScope struct {
	ArtifactHash      string `json:"artifactHash,omitempty"`      // hash of the reviewed artifact content
	KnowledgeVersionID string `json:"knowledgeVersionId,omitempty"` // knowledge version at review time
}

type ReviewStatus string

const (
	StatusRequested     ReviewStatus = "requested"
	StatusApproved      ReviewStatus = "approved"
	StatusRejected      ReviewStatus = "rejected"
	StatusNeedsRevision ReviewStatus = "needs_revision"
	StatusExpired       ReviewStatus = "expired"
	StatusCancelled     ReviewStatus = "cancelled"
)

type Review struct {
	ID          string            `json:"id"`
	TaskID      string            `json:"taskId"`
	WorkflowID  string            `json:"workflowId,omitempty"`
	Status      ReviewStatus      `json:"status"`
	Reviewer    string            `json:"reviewer,omitempty"`
	Reason      string            `json:"reason,omitempty"`
	Target      string            `json:"target,omitempty"`
	RequestedBy string            `json:"requestedBy"`
	RequestedAt time.Time         `json:"requestedAt"`
	ResolvedAt  *time.Time        `json:"resolvedAt,omitempty"`
	ResolvedBy  string            `json:"resolvedBy,omitempty"`
	Resolution  string            `json:"resolution,omitempty"`
	Scope       ReviewScope       `json:"scope,omitempty"`    // artifact/knowledge scope for authority check
	Metadata    map[string]string `json:"metadata,omitempty"`
}

type RequestReviewRequest struct {
	TaskID      string            `json:"taskId"`
	WorkflowID  string            `json:"workflowId,omitempty"`
	RequestedBy string            `json:"requestedBy"`
	Reason      string            `json:"reason,omitempty"`
	Target      string            `json:"target,omitempty"`
	Scope       ReviewScope       `json:"scope,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

type ResolveReviewRequest struct {
	Reviewer   string            `json:"reviewer"`
	Resolution string            `json:"resolution,omitempty"`
	Scope      ReviewScope       `json:"scope,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

type Store interface {
	NewID() string
	Create(ctx context.Context, review Review) error
	GetByID(ctx context.Context, id string) (Review, error)
	ListByTask(ctx context.Context, taskID string) ([]Review, error)
	ListByWorkflow(ctx context.Context, workflowID string) ([]Review, error)
	ListPending(ctx context.Context) ([]Review, error)
	Update(ctx context.Context, review Review) error
}
