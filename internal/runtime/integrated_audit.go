package runtime

import (
	"context"
	"fmt"

	"github.com/odyssey-ai/odyssey/internal/audit"
)

// === Audit Logging ===

func (r *IntegratedRuntime) initAudit() {
	r.auditor = audit.NewAsyncAuditor(audit.NewMemoryStore(), r.config.AuditQueueSize)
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
