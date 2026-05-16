package runtime

import (
	"context"

	"github.com/odyssey-ai/odyssey/internal/idempotency"
)

func (r *IntegratedRuntime) initSideEffects() {
	store := idempotency.NewMemorySideEffectStore()
	r.sideEffects = idempotency.NewSideEffectManager(store)
}

func (r *IntegratedRuntime) GetSideEffectManager() *idempotency.SideEffectManager {
	return r.sideEffects
}

func (r *IntegratedRuntime) ListSideEffectsForTask(ctx context.Context, taskID string) ([]idempotency.SideEffect, error) {
	if !r.config.EnableSideEffects {
		return nil, nil
	}
	return r.sideEffects.GetSideEffectsForRecovery(ctx, taskID)
}

// RecordSideEffect records an external side effect.
func (r *IntegratedRuntime) RecordSideEffect(ctx context.Context, invocationKey, taskID string, req idempotency.SideEffectRequest) (*idempotency.SideEffect, error) {
	if !r.config.EnableSideEffects {
		return nil, nil
	}
	return r.sideEffects.RecordSideEffect(ctx, invocationKey, taskID, req)
}

// ExecuteWithSideEffect executes an operation with side effect tracking.
func (r *IntegratedRuntime) ExecuteWithSideEffect(ctx context.Context, invocationKey, taskID string, req idempotency.SideEffectRequest, operation func() ([]byte, string, error)) ([]byte, string, error) {
	if !r.config.EnableSideEffects {
		return operation()
	}

	envelope := idempotency.NewSideEffectEnvelope(r.sideEffects)
	return envelope.Execute(ctx, invocationKey, taskID, req, operation)
}
