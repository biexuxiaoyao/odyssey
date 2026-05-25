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
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`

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

// ResolveDependencies returns registered packs in dependency-safe activation
// order. Packs with no dependencies preserve the registry's current List order.
//
// The resolver performs a depth-first topological sort over the pack registry
// and detects dependency cycles using a three-color mark set:
// unvisited, in-progress, and done. Required dependencies must be present in
// the registry; optional missing dependencies are skipped.
func ResolveDependencies(registry *Registry) ([]Pack, error) {
	if registry == nil {
		registry = DefaultRegistry()
	}

	packs := registry.List()
	if len(packs) == 0 {
		return packs, nil
	}

	hasDependencies := false
	for _, p := range packs {
		if p == nil {
			continue
		}
		if len(p.Manifest().Dependencies) > 0 {
			hasDependencies = true
			break
		}
	}
	if !hasDependencies {
		return packs, nil
	}

	type visitMark int
	const (
		unvisited visitMark = iota
		inProgress
		done
	)

	marks := make(map[string]visitMark, len(packs))
	ordered := make([]Pack, 0, len(packs))
	stack := make([]string, 0, len(packs))

	var visit func(Pack) error
	visit = func(p Pack) error {
		if p == nil {
			return nil
		}

		manifest := p.Manifest()
		id := manifest.ID
		switch marks[id] {
		case done:
			return nil
		case inProgress:
			return fmt.Errorf("pack dependency cycle detected: %s", formatCycle(stack, id))
		}

		marks[id] = inProgress
		stack = append(stack, id)
		defer func() {
			stack = stack[:len(stack)-1]
		}()

		for _, dep := range manifest.Dependencies {
			if dep.ID == "" {
				continue
			}
			depPack := registry.Lookup(dep.ID)
			if depPack == nil {
				if dep.Required {
					return fmt.Errorf("pack %q requires missing dependency %q", id, dep.ID)
				}
				continue
			}
			if err := visit(depPack); err != nil {
				return err
			}
		}

		marks[id] = done
		ordered = append(ordered, p)
		return nil
	}

	for _, p := range packs {
		if err := visit(p); err != nil {
			return nil, err
		}
	}

	return ordered, nil
}

func formatCycle(stack []string, id string) string {
	for i, stackID := range stack {
		if stackID == id {
			cycle := append(append([]string{}, stack[i:]...), id)
			return joinPackIDs(cycle)
		}
	}
	cycle := append(append([]string{}, stack...), id)
	return joinPackIDs(cycle)
}

func joinPackIDs(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	result := ids[0]
	for _, id := range ids[1:] {
		result += " -> " + id
	}
	return result
}
