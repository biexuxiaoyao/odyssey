package plugins

import (
	"context"
	"sync"

	"github.com/odyssey-ai/odyssey/internal/fsm"
)

type Manifest struct {
	ID          string
	Name        string
	Version     string
	Description string
}

type ExecutionContext struct {
	TaskID string
	State  string
	Input  map[string]string
}

type Plugin interface {
	Manifest() Manifest
	Definition() fsm.Definition
	Execute(context.Context, ExecutionContext) error
}

var registry = struct {
	sync.RWMutex
	plugins map[string]Plugin
}{
	plugins: map[string]Plugin{},
}

func Register(plugin Plugin) {
	if plugin == nil {
		return
	}
	registry.Lock()
	defer registry.Unlock()
	registry.plugins[plugin.Manifest().ID] = plugin
}

func Lookup(id string) Plugin {
	registry.RLock()
	defer registry.RUnlock()
	return registry.plugins[id]
}
