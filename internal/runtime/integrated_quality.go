package runtime

import (
	"context"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// === Quality Gates ===

func (r *IntegratedRuntime) initQualityGates() {
	r.quality = quality.NewMemoryQualityRuntime()

	// Apply user-configured thresholds (non-zero overrides built-in defaults)
	if r.config.PreGateMinScore > 0 || r.config.PreGateMinPassRate > 0 {
		if gate, ok := r.quality.GetGate(r.config.PreTransitionGate); ok {
			if r.config.PreGateMinScore > 0 {
				gate.Thresholds.MinScore = r.config.PreGateMinScore
			}
			if r.config.PreGateMinPassRate > 0 {
				gate.Thresholds.MinPassRate = r.config.PreGateMinPassRate
			}
			_ = r.quality.UpsertGate(gate)
		}
	}
	if r.config.PostGateMinScore > 0 || r.config.PostGateMinPassRate > 0 {
		if gate, ok := r.quality.GetGate(r.config.PostTransitionGate); ok {
			if r.config.PostGateMinScore > 0 {
				gate.Thresholds.MinScore = r.config.PostGateMinScore
			}
			if r.config.PostGateMinPassRate > 0 {
				gate.Thresholds.MinPassRate = r.config.PostGateMinPassRate
			}
			_ = r.quality.UpsertGate(gate)
		}
	}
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

// QualityRuntime returns the underlying quality runtime for targeted gate
// customization by production entrypoints that need non-default policies.
func (r *IntegratedRuntime) QualityRuntime() *quality.MemoryQualityRuntime {
	return r.quality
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
