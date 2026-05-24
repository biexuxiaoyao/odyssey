package pack

import (
	"context"

	"github.com/odyssey-ai/odyssey/internal/plugins"
)

// PluginPack adapts an existing plugins.Plugin to the Pack interface.
//
// This is the compatibility shim — it ensures existing plugin and domain
// logic runs unchanged while satisfying the Pack contract. All lifecycle
// hooks are no-ops by default; override via NewPluginPack when custom
// Init/Validate/Activate/Deactivate behavior is needed.
type PluginPack struct {
	plugin   plugins.Plugin
	manifest PackManifest
}

// NewPluginPack creates a Pack that wraps an existing Plugin with the
// given manifest. Lifecycle hooks are no-ops.
func NewPluginPack(plugin plugins.Plugin, manifest PackManifest) *PluginPack {
	return &PluginPack{
		plugin:   plugin,
		manifest: manifest,
	}
}

// NewPluginPackShim creates a Pack from a Plugin with automatic manifest
// derivation from the plugin's own Manifest. This is the zero-config
// compatibility layer — all lifecycle hooks are no-ops.
func NewPluginPackShim(plugin plugins.Plugin) *PluginPack {
	pm := plugin.Manifest()
	manifest := PackManifest{
		ID:      pm.ID,
		Name:    pm.Name,
		Version: pm.Version,
	}
	if pm.Description != "" {
		manifest.Description = pm.Description
	}
	return NewPluginPack(plugin, manifest)
}

// Manifest returns the pack manifest.
func (p *PluginPack) Manifest() PackManifest { return p.manifest }

// Plugin returns the wrapped Plugin.
func (p *PluginPack) Plugin() plugins.Plugin { return p.plugin }

// Init is a no-op lifecycle hook. Override by constructing via NewPluginPack
// with a custom manifest.
func (p *PluginPack) Init(_ context.Context) error { return nil }

// Validate is a no-op lifecycle hook.
func (p *PluginPack) Validate(_ context.Context) error { return nil }

// Activate is a no-op lifecycle hook.
func (p *PluginPack) Activate(_ context.Context) error { return nil }

// Deactivate is a no-op lifecycle hook.
func (p *PluginPack) Deactivate(_ context.Context) error { return nil }
