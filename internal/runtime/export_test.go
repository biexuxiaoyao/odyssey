package runtime

import (
	"context"

	"github.com/odyssey-ai/odyssey/internal/plugins"
)

func (r *Runtime) ExecutePluginForTest(ctx context.Context, task Task, plugin plugins.Plugin, execCtx plugins.ExecutionContext) error {
	return r.executePlugin(ctx, task, plugin, execCtx)
}
