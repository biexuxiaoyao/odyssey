package runtime

import (
	"context"
	"fmt"
	"time"

	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/review"
)

func (r *IntegratedRuntime) initReviews() {
	if !r.config.EnableReviews {
		return
	}
	if r.reviewStore == nil {
		r.reviewStore = review.NewMemoryStore()
	}
}

func (r *IntegratedRuntime) GetReviewStore() review.Store {
	return r.reviewStore
}

func (r *IntegratedRuntime) RequestReview(ctx context.Context, req review.RequestReviewRequest) (review.Review, error) {
	if r.reviewStore == nil {
		return review.Review{}, fmt.Errorf("review store not initialized")
	}

	now := time.Now().UTC()
	rev := review.Review{
		ID:          r.reviewStore.NewID(),
		TaskID:      req.TaskID,
		WorkflowID:  req.WorkflowID,
		Status:      review.StatusRequested,
		RequestedBy: req.RequestedBy,
		Reason:      req.Reason,
		Target:      req.Target,
		RequestedAt: now,
		Metadata:    req.Metadata,
	}
	if rev.Metadata == nil {
		rev.Metadata = make(map[string]string)
	}

	if err := r.reviewStore.Create(ctx, rev); err != nil {
		return review.Review{}, err
	}

	r.emitReviewEvent(rev, events.ReviewRequested)

	return rev, nil
}

func (r *IntegratedRuntime) ApproveReview(ctx context.Context, reviewID string, req review.ResolveReviewRequest) (review.Review, error) {
	if r.reviewStore == nil {
		return review.Review{}, fmt.Errorf("review store not initialized")
	}

	rev, err := r.reviewStore.GetByID(ctx, reviewID)
	if err != nil {
		return review.Review{}, err
	}
	if rev.Status != review.StatusRequested {
		return review.Review{}, fmt.Errorf("review %q is not in requested state (current: %s)", reviewID, rev.Status)
	}

	now := time.Now().UTC()
	rev.Status = review.StatusApproved
	rev.ResolvedAt = &now
	rev.ResolvedBy = req.Reviewer
	rev.Resolution = req.Resolution
	if req.Metadata != nil {
		for k, v := range req.Metadata {
			rev.Metadata[k] = v
		}
	}

	if err := r.reviewStore.Update(ctx, rev); err != nil {
		return review.Review{}, err
	}

	r.emitReviewEvent(rev, events.ReviewApproved)

	return rev, nil
}

func (r *IntegratedRuntime) RejectReview(ctx context.Context, reviewID string, req review.ResolveReviewRequest) (review.Review, error) {
	if r.reviewStore == nil {
		return review.Review{}, fmt.Errorf("review store not initialized")
	}

	rev, err := r.reviewStore.GetByID(ctx, reviewID)
	if err != nil {
		return review.Review{}, err
	}
	if rev.Status != review.StatusRequested {
		return review.Review{}, fmt.Errorf("review %q is not in requested state (current: %s)", reviewID, rev.Status)
	}

	now := time.Now().UTC()
	rev.Status = review.StatusRejected
	rev.ResolvedAt = &now
	rev.ResolvedBy = req.Reviewer
	rev.Resolution = req.Resolution
	if req.Metadata != nil {
		for k, v := range req.Metadata {
			rev.Metadata[k] = v
		}
	}

	if err := r.reviewStore.Update(ctx, rev); err != nil {
		return review.Review{}, err
	}

	r.emitReviewEvent(rev, events.ReviewRejected)

	return rev, nil
}

func (r *IntegratedRuntime) ListReviewsForTask(ctx context.Context, taskID string) ([]review.Review, error) {
	if r.reviewStore == nil {
		return nil, nil
	}
	return r.reviewStore.ListByTask(ctx, taskID)
}

func (r *IntegratedRuntime) ListPendingReviews(ctx context.Context) ([]review.Review, error) {
	if r.reviewStore == nil {
		return nil, nil
	}
	return r.reviewStore.ListPending(ctx)
}

func (r *IntegratedRuntime) emitReviewEvent(rev review.Review, eventType events.Type) {
	payload := map[string]string{
		"reviewId":    rev.ID,
		"taskId":      rev.TaskID,
		"requestedBy": rev.RequestedBy,
	}
	if rev.WorkflowID != "" {
		payload["workflowId"] = rev.WorkflowID
	}
	if rev.Reason != "" {
		payload["reason"] = rev.Reason
	}
	if rev.ResolvedBy != "" {
		payload["resolvedBy"] = rev.ResolvedBy
	}
	if rev.Resolution != "" {
		payload["resolution"] = rev.Resolution
	}

	evt := events.New(rev.TaskID, eventType, payload)
	r.GetStore().AppendEvent(context.Background(), evt)
}
