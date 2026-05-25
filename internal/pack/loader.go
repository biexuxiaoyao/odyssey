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
	mu           sync.RWMutex
	packs        map[string]Pack
	packOrder    []string
	pluginToPack map[string]string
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

// LookupByPluginID returns a pack from the process-wide pack registry by the
// wrapped plugin ID, or nil if no registered pack wraps that plugin.
func LookupByPluginID(pluginID string) Pack {
	return defaultRegistry.LookupByPluginID(pluginID)
}

// PluginForPack returns the plugin wrapped by the pack with the given ID, or nil.
func PluginForPack(packID string) plugins.Plugin {
	return defaultRegistry.PluginForPack(packID)
}

// List returns a snapshot of all packs in the process-wide pack registry.
func List() []Pack {
	return defaultRegistry.List()
}

// NewRegistry creates an empty pack registry.
func NewRegistry() *Registry {
	return &Registry{
		packs:        make(map[string]Pack),
		packOrder:    make([]string, 0),
		pluginToPack: make(map[string]string),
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
	if r.packs == nil {
		r.packs = make(map[string]Pack)
	}
	if r.pluginToPack == nil {
		r.pluginToPack = make(map[string]string)
	}
	if _, exists := r.packs[m.ID]; exists {
		return fmt.Errorf("pack %q is already registered", m.ID)
	}
	if plugin := pack.Plugin(); plugin != nil {
		pluginID := plugin.Manifest().ID
		if pluginID != "" {
			if existingPackID, exists := r.pluginToPack[pluginID]; exists {
				return fmt.Errorf("plugin %q is already wrapped by pack %q", pluginID, existingPackID)
			}
			r.pluginToPack[pluginID] = m.ID
		}
	}
	r.packs[m.ID] = pack
	r.packOrder = append(r.packOrder, m.ID)
	return nil
}

// Lookup returns a registered pack by ID, or nil.
func (r *Registry) Lookup(id string) Pack {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.packs[id]
}

// LookupByPluginID returns a registered pack by wrapped plugin ID, or nil.
func (r *Registry) LookupByPluginID(pluginID string) Pack {
	r.mu.RLock()
	defer r.mu.RUnlock()
	packID, ok := r.pluginToPack[pluginID]
	if !ok {
		return nil
	}
	return r.packs[packID]
}

// PluginForPack returns the plugin wrapped by the pack with the given ID, or nil.
func (r *Registry) PluginForPack(packID string) plugins.Plugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p := r.packs[packID]
	if p == nil {
		return nil
	}
	return p.Plugin()
}

// List returns snapshot of all registered packs in registration order.
func (r *Registry) List() []Pack {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]Pack, 0, len(r.packs))
	seen := make(map[string]struct{}, len(r.packs))
	for _, id := range r.packOrder {
		p := r.packs[id]
		if p == nil {
			continue
		}
		result = append(result, p)
		seen[id] = struct{}{}
	}
	// Include packs registered before packOrder existed, if any.
	for id, p := range r.packs {
		if _, ok := seen[id]; ok {
			continue
		}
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
	if p := r.packs[id]; p != nil {
		if plugin := p.Plugin(); plugin != nil {
			delete(r.pluginToPack, plugin.Manifest().ID)
		}
	}
	delete(r.packs, id)
	for i, packID := range r.packOrder {
		if packID == id {
			r.packOrder = append(r.packOrder[:i], r.packOrder[i+1:]...)
			break
		}
	}
}

// Loader discovers and loads packs from manifests and directories.
type Loader struct {
	registry *Registry
}

// NewLoader creates a Loader backed by the given registry.
func NewLoader(registry *Registry) *Loader {
	if registry == nil {
		registry = DefaultRegistry()
	}
	return &Loader{registry: registry}
}

// ParseManifestBytes parses and validates a pack manifest from raw JSON.
func ParseManifestBytes(data []byte) (PackManifest, error) {
	var manifest PackManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return PackManifest{}, fmt.Errorf("parsing pack manifest: %w", err)
	}
	if err := manifest.Validate(); err != nil {
		return PackManifest{}, err
	}
	return manifest, nil
}

// ReadManifestFile reads and validates a pack manifest from a pack.json file.
func ReadManifestFile(path string) (PackManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return PackManifest{}, fmt.Errorf("reading pack manifest from %q: %w", path, err)
	}
	return ParseManifestBytes(data)
}

// ReadManifestPath reads a pack manifest from either a pack.json file or a
// directory containing pack.json.
func ReadManifestPath(path string) (PackManifest, error) {
	info, err := os.Stat(path)
	if err != nil {
		return PackManifest{}, fmt.Errorf("stat pack manifest path %q: %w", path, err)
	}
	if info.IsDir() {
		path = filepath.Join(path, "pack.json")
	}
	return ReadManifestFile(path)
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
	manifest, err := ParseManifestBytes(data)
	if err != nil {
		return nil, err
	}
	return l.LoadManifest(manifest, plugin)
}

// LoadManifestFile loads a Pack from a pack.json file.
func (l *Loader) LoadManifestFile(path string, plugin plugins.Plugin) (*PluginPack, error) {
	manifest, err := ReadManifestFile(path)
	if err != nil {
		return nil, err
	}
	return l.LoadManifest(manifest, plugin)
}

// LoadDirectory loads a pack manifest from a directory containing pack.json.
// The optional plugin parameter provides the backing Plugin; if nil, the
// manifest is loaded for metadata purposes only.
//
// The pack.json file must be valid JSON conforming to PackManifest.
func (l *Loader) LoadDirectory(dir string, plugin plugins.Plugin) (*PluginPack, error) {
	return l.LoadManifestFile(filepath.Join(dir, "pack.json"), plugin)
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
