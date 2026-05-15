package runtime

import (
	"context"
	"fmt"

	"github.com/odyssey-ai/odyssey/internal/audit"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
)

// === Audit Logging ===

func (r *IntegratedRuntime) initAudit() {
	r.auditor = audit.NewAuditor(audit.NewMemoryStore())
}

// GetAuditor returns the auditor
func (r *IntegratedRuntime) GetAuditor() *audit.Auditor {
	return r.auditor
}

// LogTaskAction logs a task-related audit entry
func (r *IntegratedRuntime) LogTaskAction(ctx context.Context, action audit.Action, actor, taskID string, before, after map[string]interface{}) error {
	if !r.config.EnableAudit || r.auditor == nil {
		return nil
	}
	return r.auditor.LogActionWithTask(ctx, action, actor, fmt.Sprintf("task:%s", taskID), taskID, before, after)
}

// LogTaskFailure logs a failed task action
func (r *IntegratedRuntime) LogTaskFailure(ctx context.Context, action audit.Action, actor, taskID, errorMsg string) error {
	if !r.config.EnableAudit || r.auditor == nil {
		return nil
	}
	return r.auditor.LogFailure(ctx, action, actor, fmt.Sprintf("task:%s", taskID), errorMsg)
}

// === Side Effects ===

func (r *IntegratedRuntime) initSideEffects() {
	store := idempotency.NewMemorySideEffectStore()
	r.sideEffects = idempotency.NewSideEffectManager(store)
}

// GetSideEffectManager returns the side effect manager
func (r *IntegratedRuntime) GetSideEffectManager() *idempotency.SideEffectManager {
	return r.sideEffects
}

// RecordSideEffect records an external side effect
func (r *IntegratedRuntime) RecordSideEffect(ctx context.Context, invocationKey, taskID string, req idempotency.SideEffectRequest) (*idempotency.SideEffect, error) {
	if !r.config.EnableSideEffects {
		return nil, nil
	}
	return r.sideEffects.RecordSideEffect(ctx, invocationKey, taskID, req)
}

// ExecuteWithSideEffect executes an operation with side effect tracking
func (r *IntegratedRuntime) ExecuteWithSideEffect(ctx context.Context, invocationKey, taskID string, req idempotency.SideEffectRequest, operation func() ([]byte, string, error)) ([]byte, string, error) {
	if !r.config.EnableSideEffects {
		return operation()
	}

	envelope := idempotency.NewSideEffectEnvelope(r.sideEffects)
	return envelope.Execute(ctx, invocationKey, taskID, req, operation)
}
