package pack

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/odyssey-ai/odyssey/internal/plugins"
)

// Registry manages registered packs. It is the Pack-level equivalent of
// plugins.registry, operating alongside it without replacing it.
type Registry struct {
	mu    sync.RWMutex
	packs map[string]Pack
}

var defaultRegistry = NewRegistry()

// DefaultRegistry returns the process-wide pack registry. It coexists with
// plugins.registry and is intended for packs registered during package init.
func DefaultRegistry() *Registry {
	return defaultRegistry
}

// Register adds a pack to the process-wide pack registry.
func Register(pack Pack) error {
	return defaultRegistry.Register(pack)
}

// Lookup returns a pack from the process-wide pack registry by ID, or nil.
func Lookup(id string) Pack {
	return defaultRegistry.Lookup(id)
}

// List returns a snapshot of all packs in the process-wide pack registry.
func List() []Pack {
	return defaultRegistry.List()
}

// NewRegistry creates an empty pack registry.
func NewRegistry() *Registry {
	return &Registry{
		packs: make(map[string]Pack),
	}
}

// Register adds a pack to the registry after validating its manifest.
func (r *Registry) Register(pack Pack) error {
	m := pack.Manifest()
	if err := m.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.packs[m.ID]; exists {
		return fmt.Errorf("pack %q is already registered", m.ID)
	}
	r.packs[m.ID] = pack
	return nil
}

// Lookup returns a registered pack by ID, or nil.
func (r *Registry) Lookup(id string) Pack {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.packs[id]
}

// List returns snapshot of all registered packs.
func (r *Registry) List() []Pack {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]Pack, 0, len(r.packs))
	for _, p := range r.packs {
		result = append(result, p)
	}
	return result
}

// Count returns the number of registered packs.
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.packs)
}

// Remove removes a pack from the registry by ID. No-op if not found.
func (r *Registry) Remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.packs, id)
}

// Loader discovers and loads packs from manifests and directories.
type Loader struct {
	registry *Registry
}

// NewLoader creates a Loader backed by the given registry.
func NewLoader(registry *Registry) *Loader {
	return &Loader{registry: registry}
}

// LoadManifest creates and registers a Pack from an explicit manifest and
// Plugin. The manifest is validated before registration. The shim lifecycle
// hooks are no-ops; use NewPluginPack for custom hooks.
func (l *Loader) LoadManifest(manifest PackManifest, plugin plugins.Plugin) (*PluginPack, error) {
	if err := manifest.Validate(); err != nil {
		return nil, err
	}
	pack := NewPluginPack(plugin, manifest)
	if err := l.registry.Register(pack); err != nil {
		return nil, err
	}
	return pack, nil
}

// LoadManifestBytes loads a Pack from raw JSON manifest bytes and an
// optional Plugin. If plugin is nil, the loaded Pack has a nil Plugin
// reference (suitable for meta-packs or configuration-only packs).
func (l *Loader) LoadManifestBytes(data []byte, plugin plugins.Plugin) (*PluginPack, error) {
	var manifest PackManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parsing pack manifest: %w", err)
	}
	return l.LoadManifest(manifest, plugin)
}

// LoadDirectory loads a pack manifest from a directory containing pack.json.
// The optional plugin parameter provides the backing Plugin; if nil, the
// manifest is loaded for metadata purposes only.
//
// The pack.json file must be valid JSON conforming to PackManifest.
func (l *Loader) LoadDirectory(dir string, plugin plugins.Plugin) (*PluginPack, error) {
	manifestPath := filepath.Join(dir, "pack.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("reading pack manifest from %q: %w", manifestPath, err)
	}
	return l.LoadManifestBytes(data, plugin)
}

// ActivatePack runs the full lifecycle (Init → Validate → Activate) for a
// registered pack. Returns the LifecycleRunner for subsequent shutdown.
func ActivatePack(ctx context.Context, pack Pack) (*LifecycleRunner, error) {
	runner := NewLifecycleRunner(pack)
	if err := runner.RunAll(ctx); err != nil {
		return runner, err
	}
	return runner, nil
}

// DeactivatePack runs Deactivate on a pack via its LifecycleRunner.
func DeactivatePack(ctx context.Context, runner *LifecycleRunner) error {
	return runner.Shutdown(ctx)
}
