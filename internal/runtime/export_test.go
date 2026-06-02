package runtime

import (
	"context"

	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/quality"
)

func (r *Runtime) ExecutePluginForTest(ctx context.Context, task Task, plugin plugins.Plugin, execCtx plugins.ExecutionContext) error {
	return r.executePlugin(ctx, task, plugin, execCtx)
}

// HighestFailedSeverity exposes highestFailedSeverity for testing.
func HighestFailedSeverity(results []quality.ValidatorResult) quality.ValidationSeverity {
	return highestFailedSeverity(results)
}

// QualityRuntimeForTest exposes the quality runtime for testing.
func (r *IntegratedRuntime) QualityRuntimeForTest() *quality.MemoryQualityRuntime {
	return r.quality
}
