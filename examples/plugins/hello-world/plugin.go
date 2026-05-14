package hello

import (
	"context"
	"fmt"

	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/plugins"
)

const PluginID = "example.hello-world"

type Plugin struct{}

func NewPlugin() Plugin {
	plugin := Plugin{}
	plugins.Register(plugin)
	return plugin
}

func (Plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          PluginID,
		Name:        "Hello World",
		Version:     "0.1.0",
		Description: "Minimal Odyssey plugin used to validate the runtime skeleton.",
	}
}

func (Plugin) Definition() fsm.Definition {
	return fsm.Definition{
		InitialState: "created",
		States:       []string{"created", "running", "validated", "completed"},
		Transitions: []fsm.Transition{
			{From: "created", To: "running", Trigger: "start"},
			{From: "running", To: "validated", Trigger: "validate"},
			{From: "validated", To: "completed", Trigger: "complete"},
		},
	}
}

func (Plugin) Execute(_ context.Context, ctx plugins.ExecutionContext) error {
	if ctx.Input["fail_at"] == ctx.State {
		return fmt.Errorf("hello-world plugin failed at state %s", ctx.State)
	}
	return nil
}
