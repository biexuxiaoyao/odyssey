package runtime

import (
	"context"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// === Quality Gates ===

func (r *IntegratedRuntime) initQualityGates() {
	r.quality = quality.NewMemoryQualityRuntime()
}

// RegisterValidator registers a quality validator
func (r *IntegratedRuntime) RegisterValidator(v quality.Validator) error {
	return r.quality.RegisterValidator(v)
}

// EvaluatePreTransition evaluates the pre-transition quality gate
func (r *IntegratedRuntime) EvaluatePreTransition(ctx context.Context, taskID, state string) (quality.GateResult, error) {
	if !r.config.EnableQualityGate {
		return quality.GateResult{Passed: true}, nil
	}

	input := quality.ValidationInput{
		TaskID: taskID,
		State:  state,
	}

	return r.quality.EvaluateGate(ctx, r.config.PreTransitionGate, input)
}

// EvaluatePostTransition evaluates the post-transition quality gate
func (r *IntegratedRuntime) EvaluatePostTransition(ctx context.Context, taskID, state string) (quality.GateResult, error) {
	if !r.config.EnableQualityGate {
		return quality.GateResult{Passed: true}, nil
	}

	input := quality.ValidationInput{
		TaskID: taskID,
		State:  state,
	}

	return r.quality.EvaluateGate(ctx, r.config.PostTransitionGate, input)
}
