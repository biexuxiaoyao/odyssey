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
	if err := r.quality.RegisterValidator(v); err != nil {
		return err
	}
	for _, gateName := range []string{r.config.PreTransitionGate, r.config.PostTransitionGate} {
		if gateName == "" {
			continue
		}
		if gate, ok := r.quality.GetGate(gateName); ok {
			gate.Validators = append(gate.Validators, v.Name())
			_ = r.quality.UpsertGate(gate)
		}
	}
	return nil
}

// ListValidators returns the names of all registered validators.
func (r *IntegratedRuntime) ListValidators() []string {
	return r.quality.ListValidators()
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
