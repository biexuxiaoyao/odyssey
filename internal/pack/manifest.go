// Package pack defines the Pack distribution and lifecycle contract for Odyssey.
//
// A Pack wraps a Plugin with an enriched manifest (dependencies, domain,
// entry points) and lifecycle hooks (Init/Validate/Activate/Deactivate).
// The compatibility shim PluginPack adapts existing plugins.Plugin instances
// without changing the Plugin interface or core runtime semantics.
package pack

import "fmt"

// PackDependency describes a dependency on another pack.
type PackDependency struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Required bool   `json:"required,omitempty"`
}

// PackManifest describes a pack's identity, requirements, and entry points.
// It extends the minimal plugins.Manifest with domain metadata, dependency
// declarations, and host version constraints.
type PackManifest struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Version        string            `json:"version"`
	Description    string            `json:"description,omitempty"`

	// Domain identifies the functional domain (e.g. "novel", "hello").
	// Used for routing, discovery, and domain-level quality gates.
	Domain string `json:"domain,omitempty"`

	// EntryPoints lists FSM states that serve as valid task entry points.
	EntryPoints []string `json:"entry_points,omitempty"`

	// Dependencies lists other packs this pack depends on.
	Dependencies []PackDependency `json:"dependencies,omitempty"`

	// Host version constraints for runtime compatibility checking.
	MinHostVersion string `json:"min_host_version,omitempty"`
	MaxHostVersion string `json:"max_host_version,omitempty"`
}

// Validate checks required fields per the Pack contract.
func (m PackManifest) Validate() error {
	if m.ID == "" {
		return fmt.Errorf("pack ID is required")
	}
	if m.Name == "" {
		return fmt.Errorf("pack name is required for %q", m.ID)
	}
	if m.Version == "" {
		return fmt.Errorf("pack version is required for %q", m.ID)
	}
	return nil
}

// DependencyIDs returns the IDs of all declared dependencies.
func (m PackManifest) DependencyIDs() []string {
	ids := make([]string, len(m.Dependencies))
	for i, d := range m.Dependencies {
		ids[i] = d.ID
	}
	return ids
}
