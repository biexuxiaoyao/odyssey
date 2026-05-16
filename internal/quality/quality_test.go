package quality_test

import (
	"context"
	"errors"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// testValidator implements Validator for testing
type testValidator struct {
	name     string
	passed   bool
	score    float64
	weight   float64
	severity quality.ValidationSeverity
	err      error
}

func (v *testValidator) Name() string {
	return v.name
}

func (v *testValidator) Validate(ctx context.Context, input quality.ValidationInput) (quality.ValidationOutput, error) {
	if v.err != nil {
		return quality.ValidationOutput{}, v.err
	}
	return quality.ValidationOutput{
		Passed:   v.passed,
		Score:    v.score,
		Weight:   v.weight,
		Severity: v.severity,
		Message:  v.name + " result",
	}, nil
}

// TestQualityGate_AllPass verifies all validators pass
func TestQualityGate_AllPass(t *testing.T) {
	ctx := context.Background()
	runtime := quality.NewMemoryQualityRuntime()

	runtime.RegisterValidator(&testValidator{
		name:     "validator-1",
		passed:   true,
		score:    100,
		weight:   1.0,
		severity: quality.Info,
	})
	runtime.RegisterValidator(&testValidator{
		name:     "validator-2",
		passed:   true,
		score:    90,
		weight:   1.0,
		severity: quality.Info,
	})

	runtime.RegisterGate(quality.QualityGate{
		Name:          "test-gate",
		Validators:    []string{"validator-1", "validator-2"},
		ExecutionMode: quality.Sequential,
		Thresholds: quality.GateThresholds{
			MinScore:    60,
			MinPassRate: 1.0,
		},
	})

	result, err := runtime.EvaluateGate(ctx, "test-gate", quality.ValidationInput{
		TaskID: "task-1",
		State:  "running",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Passed {
		t.Error("expected gate to pass")
	}
	if result.WeightedScore < 95 {
		t.Errorf("expected high score, got %f", result.WeightedScore)
	}
}

// TestQualityGate_BelowThreshold verifies below threshold failure
func TestQualityGate_BelowThreshold(t *testing.T) {
	ctx := context.Background()
	runtime := quality.NewMemoryQualityRuntime()

	runtime.RegisterValidator(&testValidator{
		name:     "low-score",
		passed:   true,
		score:    50,
		weight:   1.0,
		severity: quality.Info,
	})

	runtime.RegisterGate(quality.QualityGate{
		Name:          "strict-gate",
		Validators:    []string{"low-score"},
		ExecutionMode: quality.Sequential,
		Thresholds: quality.GateThresholds{
			MinScore:    60,
			MinPassRate: 1.0,
		},
	})

	result, err := runtime.EvaluateGate(ctx, "strict-gate", quality.ValidationInput{
		TaskID: "task-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Passed {
		t.Error("expected gate to fail (below min score)")
	}
}

// TestQualityGate_PartialPass verifies partial pass rate
func TestQualityGate_PartialPass(t *testing.T) {
	ctx := context.Background()
	runtime := quality.NewMemoryQualityRuntime()

	runtime.RegisterValidator(&testValidator{
		name:     "pass-validator",
		passed:   true,
		score:    100,
		weight:   1.0,
		severity: quality.Info,
	})
	runtime.RegisterValidator(&testValidator{
		name:     "fail-validator",
		passed:   false,
		score:    0,
		weight:   1.0,
		severity: quality.Warn,
	})

	runtime.RegisterGate(quality.GateThresholds{
		Name:          "partial-gate",
		Validators:    []string{"pass-validator", "fail-validator"},
		ExecutionMode: quality.Sequential,
		Thresholds: quality.GateThresholds{
			MinScore:    50,
			MinPassRate: 1.0, // Requires 100% pass
		},
	})

	result, err := runtime.EvaluateGate(ctx, "partial-gate", quality.ValidationInput{
		TaskID: "task-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Passed {
		t.Error("expected gate to fail (one validator failed)")
	}
	if result.PassRate != 0.5 {
		t.Errorf("expected 50%% pass rate, got %f", result.PassRate)
	}
}

// TestQualityGate_CriticalFailure verifies critical failure handling
func TestQualityGate_CriticalFailure(t *testing.T) {
	ctx := context.Background()
	runtime := quality.NewMemoryQualityRuntime()

	runtime.RegisterValidator(&testValidator{
		name:     "critical-check",
		passed:   false,
		score:    0,
		weight:   1.0,
		severity: quality.Critical,
	})

	runtime.RegisterGate(quality.GateThresholds{
		Name:          "critical-gate",
		Validators:    []string{"critical-check"},
		ExecutionMode: quality.Sequential,
		Thresholds: quality.GateThresholds{
			MinScore:               0,
			MinPassRate:            0,
			CriticalFailureAllowed: false,
		},
	})

	result, err := runtime.EvaluateGate(ctx, "critical-gate", quality.ValidationInput{
		TaskID: "task-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Passed {
		t.Error("expected critical failure to fail gate")
	}
}

// TestQualityGate_FailureActionRetry verifies retry action
func TestQualityGate_FailureActionRetry(t *testing.T) {
	ctx := context.Background()
	runtime := quality.NewMemoryQualityRuntime()

	runtime.RegisterValidator(&testValidator{
		name:     "flaky-check",
		passed:   false,
		score:    30,
		weight:   1.0,
		severity: quality.Warn,
	})

	runtime.RegisterGate(quality.QualityGate{
		Name:          "retry-gate",
		Validators:    []string{"flaky-check"},
		ExecutionMode: quality.Sequential,
		Thresholds: quality.GateThresholds{
			MinScore:    60,
			MinPassRate: 1.0,
		},
		FailureActions: []quality.FailureAction{
			{
				OnSeverity: quality.Warn,
				Action:     quality.Retry,
				MaxRetries: 3,
				Message:    "Retry recommended",
			},
		},
	})

	result, err := runtime.EvaluateGate(ctx, "retry-gate", quality.ValidationInput{
		TaskID: "task-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.FailureAction == nil {
		t.Fatal("expected failure action")
	}
	if result.FailureAction.Action != quality.Retry {
		t.Errorf("expected retry action, got %s", result.FailureAction.Action)
	}
}

// TestQualityGate_ParallelExecution verifies parallel execution
func TestQualityGate_ParallelExecution(t *testing.T) {
	ctx := context.Background()
	runtime := quality.NewMemoryQualityRuntime()

	runtime.RegisterValidator(&testValidator{
		name:     "validator-a",
		passed:   true,
		score:    100,
		weight:   1.0,
		severity: quality.Info,
	})
	runtime.RegisterValidator(&testValidator{
		name:     "validator-b",
		passed:   true,
		score:    80,
		weight:   1.0,
		severity: quality.Info,
	})

	runtime.RegisterGate(quality.QualityGate{
		Name:          "parallel-gate",
		Validators:    []string{"validator-a", "validator-b"},
		ExecutionMode: quality.Parallel,
		Thresholds: quality.GateThresholds{
			MinScore:    60,
			MinPassRate: 1.0,
		},
	})

	result, err := runtime.EvaluateGate(ctx, "parallel-gate", quality.ValidationInput{
		TaskID: "task-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Passed {
		t.Error("expected parallel gate to pass")
	}
	if len(result.ValidatorResults) != 2 {
		t.Errorf("expected 2 results, got %d", len(result.ValidatorResults))
	}
}

// TestQualityGate_ValidatorError verifies error handling
func TestQualityGate_ValidatorError(t *testing.T) {
	ctx := context.Background()
	runtime := quality.NewMemoryQualityRuntime()

	runtime.RegisterValidator(&testValidator{
		name: "error-validator",
		err:  errors.New("validation error"),
	})

	runtime.RegisterGate(quality.QualityGate{
		Name:          "error-gate",
		Validators:    []string{"error-validator"},
		ExecutionMode: quality.Sequential,
		Thresholds: quality.GateThresholds{
			MinScore:    0,
			MinPassRate: 0,
		},
	})

	result, err := runtime.EvaluateGate(ctx, "error-gate", quality.ValidationInput{
		TaskID: "task-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Passed {
		t.Error("expected gate to fail due to error")
	}
	if len(result.ValidatorResults) != 1 || result.ValidatorResults[0].Error == nil {
		t.Error("expected validator error")
	}
}

// TestQualityGate_UnknownGate verifies unknown gate handling
func TestQualityGate_UnknownGate(t *testing.T) {
	ctx := context.Background()
	runtime := quality.NewMemoryQualityRuntime()

	_, err := runtime.EvaluateGate(ctx, "nonexistent-gate", quality.ValidationInput{
		TaskID: "task-1",
	})
	if err == nil {
		t.Error("expected error for unknown gate")
	}
}

// TestQualityGate_UnknownValidator verifies unknown validator handling
func TestQualityGate_UnknownValidator(t *testing.T) {
	ctx := context.Background()
	runtime := quality.NewMemoryQualityRuntime()

	runtime.RegisterValidator(&testValidator{
		name:     "known-validator",
		passed:   true,
		score:    100,
		weight:   1.0,
		severity: quality.Info,
	})

	runtime.RegisterGate(quality.QualityGate{
		Name:          "mixed-gate",
		Validators:    []string{"known-validator", "unknown-validator"},
		ExecutionMode: quality.Sequential,
		Thresholds: quality.GateThresholds{
			MinScore:    60,
			MinPassRate: 1.0,
		},
	})

	result, err := runtime.EvaluateGate(ctx, "mixed-gate", quality.ValidationInput{
		TaskID: "task-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Should still evaluate known validator
	if len(result.ValidatorResults) < 1 {
		t.Error("expected at least 1 result")
	}
}
